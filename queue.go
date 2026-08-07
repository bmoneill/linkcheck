package main

// taskQueue is a simple unbounded FIFO queue built on channels. It lets
// worker goroutines enqueue new work (discovered links) while other workers
// are concurrently dequeuing, without risking a deadlock from a fixed-size
// buffered channel filling up.
type taskQueue struct {
	in  chan task
	out chan task
}

func newTaskQueue() *taskQueue {
	q := &taskQueue{
		in:  make(chan task),
		out: make(chan task),
	}
	go q.run()
	return q
}

func (q *taskQueue) run() {
	var pending []task
	defer close(q.out)

	for {
		if len(pending) == 0 {
			t, ok := <-q.in
			if !ok {
				return
			}
			pending = append(pending, t)
			continue
		}

		select {
		case t, ok := <-q.in:
			if !ok {
				for _, p := range pending {
					q.out <- p
				}
				return
			}
			pending = append(pending, t)
		case q.out <- pending[0]:
			pending = pending[1:]
		}
	}
}

// push enqueues a task. It must not be called after close.
func (q *taskQueue) push(t task) {
	q.in <- t
}

// close signals that no more tasks will be pushed. Once all pending tasks
// have been drained through Tasks(), that channel closes too.
func (q *taskQueue) close() {
	close(q.in)
}

// tasks returns the channel workers should range over to receive tasks.
func (q *taskQueue) tasks() <-chan task {
	return q.out
}
