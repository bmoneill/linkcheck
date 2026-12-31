package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
)

func newTestServer(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><body>
			<a href="/test">test section</a>
			<a href="/missing">broken root link</a>
			<a href="/other">other top-level page</a>
		</body></html>`))
	})

	mux.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><body>
			<a href="/test/anothertest">nested page</a>
			<a href="/test/broken">broken nested link</a>
			<a href="/">back to home</a>
		</body></html>`))
	})

	mux.HandleFunc("/test/anothertest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><body>no links here</body></html>`))
	})

	mux.HandleFunc("/test/broken", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	})

	mux.HandleFunc("/missing", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	})

	mux.HandleFunc("/other", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><body>top level, out of scope from /test</body></html>`))
	})

	mux.HandleFunc("/server-error", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})

	return httptest.NewServer(mux)
}

func TestCrawlerScopedToSubpath(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	base, err := url.Parse(srv.URL + "/test")
	if err != nil {
		t.Fatal(err)
	}

	c := NewCrawler(base, Options{Concurrency: 4})
	results := c.Run()

	visited := map[string]int{}
	for _, r := range results {
		visited[strings.TrimPrefix(r.URL, srv.URL)] = r.Status
	}

	// In-scope pages should be checked.
	for _, path := range []string{"/test", "/test/anothertest", "/test/broken"} {
		if _, ok := visited[path]; !ok {
			t.Errorf("expected %s to be checked, but it wasn't; visited=%v", path, visited)
		}
	}

	// Out-of-scope root should NOT be crawled/checked by default.
	if _, ok := visited["/"]; ok {
		t.Errorf("expected / to be out of scope and not checked, but it was")
	}

	// The broken nested link should be reported as 404.
	if status, ok := visited["/test/broken"]; !ok || status != http.StatusNotFound {
		t.Errorf("expected /test/broken to be 404, got %v (ok=%v)", status, ok)
	}
}

func TestCrawlerFullSiteFindsBrokenLinks(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	base, err := url.Parse(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}

	c := NewCrawler(base, Options{Concurrency: 4})
	results := c.Run()

	var broken []string
	for _, r := range results {
		if r.Broken() {
			broken = append(broken, strings.TrimPrefix(r.URL, srv.URL))
		}
	}
	sort.Strings(broken)

	want := []string{"/missing", "/test/broken"}
	if len(broken) != len(want) {
		t.Fatalf("got broken=%v, want=%v", broken, want)
	}
	for i := range want {
		if broken[i] != want[i] {
			t.Fatalf("got broken=%v, want=%v", broken, want)
		}
	}
}

func TestCrawlerResolvesRelativeLinksAgainstFinalURLAfterRedirect(t *testing.T) {
	mux := http.NewServeMux()

	// /test redirects to /test/, whose body contains a relative link that
	// should resolve against /test/ (the final URL), not /test.
	mux.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/test/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/test/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><body><a href="test2">relative link</a></body></html>`))
	})
	mux.HandleFunc("/test/test2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><body>ok</body></html>`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	base, err := url.Parse(srv.URL + "/test")
	if err != nil {
		t.Fatal(err)
	}

	c := NewCrawler(base, Options{Concurrency: 4})
	results := c.Run()

	visited := map[string]int{}
	for _, r := range results {
		visited[strings.TrimPrefix(r.URL, srv.URL)] = r.Status
	}

	if _, ok := visited["/test/test2"]; !ok {
		t.Errorf("expected /test/test2 to be checked (relative link resolved against final URL after redirect), but it wasn't; visited=%v", visited)
	}
	if _, ok := visited["/test2"]; ok {
		t.Errorf("did not expect /test2 to be checked; relative link should resolve against the redirected URL, not the original request URL")
	}
}

func TestCrawlerFetchesStartPageOnce(t *testing.T) {
	var startHits atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			startHits.Add(1)
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><body><a href="/">self</a><a href="/a">a</a></body></html>`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	base, err := url.Parse(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}

	results := NewCrawler(base, Options{Concurrency: 4}).Run()

	if got := startHits.Load(); got != 1 {
		t.Errorf("start page fetched %d times, want 1", got)
	}
	if len(results) != 2 {
		t.Errorf("got %d results, want 2: %v", len(results), results)
	}
}

func TestExtractLinksResolvesRelativeURLs(t *testing.T) {
	page, _ := url.Parse("https://example.com/test/")
	body := []byte(`
		<a href="anothertest">rel</a>
		<a href="/absolute">abs</a>
		<a href="https://other.com/x">ext</a>
		<a href="mailto:foo@example.com">mail</a>
		<a href="#frag">frag only</a>
	`)

	links := extractLinks(body, page)
	got := map[string]bool{}
	for _, l := range links {
		got[l.String()] = true
	}

	for _, want := range []string{
		"https://example.com/test/anothertest",
		"https://example.com/absolute",
		"https://other.com/x",
	} {
		if !got[want] {
			t.Errorf("expected extracted links to include %s; got %v", want, got)
		}
	}
	if got["mailto:foo@example.com"] {
		t.Errorf("mailto link should have been filtered out")
	}
}

func TestIsInScope(t *testing.T) {
	base, _ := url.Parse("https://example.com/test")

	cases := []struct {
		target string
		want   bool
	}{
		{"https://example.com/test", true},
		{"https://example.com/test/anothertest", true},
		{"https://example.com/test/", true},
		{"https://example.com/test2", false},
		{"https://example.com/", false},
		{"https://other.com/test/anothertest", false},
	}

	for _, c := range cases {
		target, err := url.Parse(c.target)
		if err != nil {
			t.Fatal(err)
		}
		if got := isInScope(base, target); got != c.want {
			t.Errorf("isInScope(%s, %s) = %v, want %v", base, c.target, got, c.want)
		}
	}
}
