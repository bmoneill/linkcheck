package main

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"
)

const (
	userAgent   = "linkcheck/1.0 (+https://github.com/; dead link checker)"
	maxBodySize = 5 << 20 // 5 MiB, plenty for HTML pages
)

// Options configures a Crawler's behavior.
type Options struct {
	Concurrency   int
	Timeout       time.Duration
	Verbose       bool
	CheckExternal bool // check status of out-of-scope links too (never crawled)
}

type taskKind int

const (
	kindPage taskKind = iota // fetch, check status, and parse for more links
	kindLink                 // fetch/HEAD and check status only
)

type task struct {
	kind    taskKind
	url     *url.URL
	foundOn string // URL of the page that linked to this one; "" for the root
}

// LinkResult records the outcome of checking a single URL.
type LinkResult struct {
	URL     string
	FoundOn string
	Status  int   // HTTP status code, or 0 if err is set
	Err     error // set on network/transport failures
}

// Broken reports whether this result should be surfaced to the user.
func (r LinkResult) Broken() bool {
	return r.Err != nil || r.Status >= 400
}

// StatusLabel renders the status for display.
func (r LinkResult) StatusLabel() string {
	if r.Err != nil {
		return "ERROR"
	}
	return fmt.Sprintf("%d", r.Status)
}

// Crawler crawls a site starting at base, restricted to base's host and
// path prefix, reporting broken (4xx/5xx) links.
type Crawler struct {
	base   *url.URL
	opts   Options
	client *http.Client
	queue  *taskQueue
	wg     sync.WaitGroup

	mu      sync.Mutex
	checked map[string]bool
	results []LinkResult
}

// NewCrawler builds a Crawler rooted at base.
func NewCrawler(base *url.URL, opts Options) *Crawler {
	if opts.Concurrency <= 0 {
		opts.Concurrency = 10
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 15 * time.Second
	}

	return &Crawler{
		base: base,
		opts: opts,
		client: &http.Client{
			Timeout: opts.Timeout,
		},
		queue:   newTaskQueue(),
		checked: make(map[string]bool),
	}
}

// Run crawls the site to completion and returns every checked result.
func (c *Crawler) Run() []LinkResult {
	for i := 0; i < c.opts.Concurrency; i++ {
		go c.worker()
	}

	// Mark the start URL as checked so links back to it don't fetch it again.
	c.checked[canonicalKey(c.base)] = true
	c.enqueue(task{kind: kindPage, url: c.base})

	c.wg.Wait()
	c.queue.close()

	return c.results
}

func (c *Crawler) worker() {
	for t := range c.queue.tasks() {
		switch t.kind {
		case kindPage:
			c.processPage(t)
		case kindLink:
			c.processLink(t)
		}
		c.wg.Done()
	}
}

// enqueue schedules a task, marking the WaitGroup so Run knows to wait for
// it. Must be called before the corresponding wg.Done().
func (c *Crawler) enqueue(t task) {
	c.wg.Add(1)
	go c.queue.push(t)
}

// tryEnqueue de-duplicates on the URL before scheduling a task for it.
// Returns true if a new task was scheduled.
func (c *Crawler) tryEnqueue(u *url.URL, foundOn string) {
	key := canonicalKey(u)

	c.mu.Lock()
	if c.checked[key] {
		c.mu.Unlock()
		return
	}
	c.checked[key] = true
	c.mu.Unlock()

	if isInScope(c.base, u) {
		c.enqueue(task{kind: kindPage, url: u, foundOn: foundOn})
		return
	}

	if c.opts.CheckExternal {
		c.enqueue(task{kind: kindLink, url: u, foundOn: foundOn})
	}
}

func (c *Crawler) processPage(t task) {
	if c.opts.Verbose {
		fmt.Fprintf(os.Stderr, "crawling %s\n", t.url)
	}

	status, contentType, body, finalURL, err := c.getWithBody(t.url)
	c.record(LinkResult{URL: t.url.String(), FoundOn: t.foundOn, Status: status, Err: err})

	if err != nil || status >= 400 || !isHTML(contentType, body) {
		return
	}

	// Resolve relative links against the final URL (after any redirects),
	// since that's the actual document base the server returned the body
	// for. Otherwise a redirect from e.g. "/test" to "/test/" would cause
	// relative links like "test2" to resolve to "/test2" instead of the
	// intended "/test/test2".
	if finalURL == nil {
		finalURL = t.url
	}

	for _, link := range extractLinks(body, finalURL) {
		c.tryEnqueue(link, t.url.String())
	}
}

func (c *Crawler) processLink(t task) {
	if c.opts.Verbose {
		fmt.Fprintf(os.Stderr, "checking %s\n", t.url)
	}

	status, err := c.checkStatus(t.url)
	c.record(LinkResult{URL: t.url.String(), FoundOn: t.foundOn, Status: status, Err: err})
}

func (c *Crawler) record(r LinkResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.results = append(c.results, r)
}

// getWithBody issues a GET request and returns the status, content type,
// (capped) response body, and the final URL of the response (which may
// differ from u if the request was redirected).
func (c *Crawler) getWithBody(u *url.URL) (status int, contentType string, body []byte, finalURL *url.URL, err error) {
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return 0, "", nil, nil, err
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.client.Do(req)
	if err != nil {
		return 0, "", nil, nil, err
	}
	defer resp.Body.Close()

	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize))
	if err != nil {
		return resp.StatusCode, resp.Header.Get("Content-Type"), nil, resp.Request.URL, err
	}

	return resp.StatusCode, resp.Header.Get("Content-Type"), b, resp.Request.URL, nil
}

// checkStatus checks a URL's status without needing its body, preferring
// HEAD but falling back to GET if the server doesn't support HEAD.
func (c *Crawler) checkStatus(u *url.URL) (int, error) {
	status, err := c.doRequest(http.MethodHead, u)
	if err != nil {
		return c.doRequest(http.MethodGet, u)
	}
	if status == http.StatusMethodNotAllowed || status == http.StatusNotImplemented {
		return c.doRequest(http.MethodGet, u)
	}
	return status, nil
}

func (c *Crawler) doRequest(method string, u *url.URL) (int, error) {
	req, err := http.NewRequest(method, u.String(), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	return resp.StatusCode, nil
}

// isHTML decides whether a response body should be parsed for links, based
// first on the declared Content-Type and falling back to content sniffing
// if the header is missing or unhelpful.
func isHTML(contentType string, body []byte) bool {
	if contentType != "" {
		if mediaType, _, err := mime.ParseMediaType(contentType); err == nil {
			return mediaType == "text/html" || mediaType == "application/xhtml+xml"
		}
	}

	sniffLen := len(body)
	if sniffLen > 512 {
		sniffLen = 512
	}
	detected := http.DetectContentType(body[:sniffLen])
	return detected == "text/html; charset=utf-8" || detected == "text/html"
}
