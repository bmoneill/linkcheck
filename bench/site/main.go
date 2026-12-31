// Command site serves the fixed website that bench/run.sh crawls.
//
// Page i links to pages 10i+1 to 10i+10 (a tree rooted at page 0, served at
// "/"), to page i+1 and back to "/". Every page also references the same
// stylesheet, script and image, and every 100th page has one dead link.
//
// GET /_stats returns "<distinct URLs> <requests> <connections>" since the
// previous call, so the benchmark can check that both crawlers did the same work.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	connections atomic.Int64

	mu       sync.Mutex
	requests int
	seen     = map[string]bool{}
)

func main() {
	pages := flag.Int("pages", 1000, "number of HTML pages")
	latency := flag.Duration("latency", 0, "delay before each response")
	flag.Parse()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("http://%s/\n", listener.Addr())

	server := &http.Server{
		Handler: handler(*pages, *latency),
		ConnState: func(_ net.Conn, state http.ConnState) {
			if state == http.StateNew {
				connections.Add(1)
			}
		},
	}
	log.Fatal(server.Serve(listener))
}

func handler(pages int, latency time.Duration) http.Handler {
	assets := map[string]string{
		"/static/style.css": "text/css",
		"/static/app.js":    "text/javascript",
		"/static/logo.png":  "image/png",
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_stats" {
			// The connection asking for the stats is not part of the crawl.
			w.Header().Set("Connection", "close")
			mu.Lock()
			defer mu.Unlock()
			fmt.Fprintf(w, "%d %d %d\n", len(seen), requests, connections.Swap(0)-1)
			requests, seen = 0, map[string]bool{}
			return
		}

		mu.Lock()
		requests++
		seen[r.URL.Path] = true
		mu.Unlock()
		time.Sleep(latency)

		if contentType, ok := assets[r.URL.Path]; ok {
			w.Header().Set("Content-Type", contentType)
			return
		}

		i := 0
		if r.URL.Path != "/" {
			n, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/page/"))
			if err != nil || n <= 0 || n >= pages {
				http.NotFound(w, r)
				return
			}
			i = n
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(page(i, pages)))
	})
}

func page(i, pages int) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<!DOCTYPE html><html><head><title>Page %d</title>`, i)
	b.WriteString(`<link rel="stylesheet" href="/static/style.css"><script src="/static/app.js"></script>`)
	b.WriteString(`</head><body><img src="/static/logo.png" alt="logo"><a href="/">Home</a>`)

	link := func(n int) {
		if n > 0 && n < pages {
			fmt.Fprintf(&b, `<a href="/page/%d">Page %d</a>`, n, n)
		}
	}
	for child := 10*i + 1; child <= 10*i+10; child++ {
		link(child)
	}
	link(i + 1)

	if i%100 == 0 {
		fmt.Fprintf(&b, `<a href="/missing/%d">Missing</a>`, i)
	}
	b.WriteString(strings.Repeat("<p>Lorem ipsum dolor sit amet, consectetur adipiscing elit.</p>", 20))
	b.WriteString(`</body></html>`)
	return b.String()
}
