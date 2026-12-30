package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync"
	"testing"
)

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()

	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestCheckStatusHEADAndGETFallback(t *testing.T) {
	cases := []struct {
		name        string
		headStatus  int // 0 means drop the connection
		wantStatus  int
		wantMethods []string
	}{
		{"HEAD succeeds", http.StatusOK, http.StatusOK, []string{"HEAD"}},
		{"HEAD not found", http.StatusNotFound, http.StatusNotFound, []string{"HEAD"}},
		{"method not allowed", http.StatusMethodNotAllowed, http.StatusOK, []string{"HEAD", "GET"}},
		{"not implemented", http.StatusNotImplemented, http.StatusOK, []string{"HEAD", "GET"}},
		{"transport error", 0, http.StatusOK, []string{"HEAD", "GET"}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var mu sync.Mutex
			var methods []string

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				methods = append(methods, r.Method)
				mu.Unlock()

				if r.Method != http.MethodHead {
					return // 200
				}
				if c.headStatus == 0 {
					panic(http.ErrAbortHandler)
				}
				w.WriteHeader(c.headStatus)
			}))
			defer srv.Close()

			u := mustParse(t, srv.URL)
			status, err := NewCrawler(u, Options{}).checkStatus(u)
			if err != nil {
				t.Fatal(err)
			}
			if status != c.wantStatus {
				t.Errorf("status = %d, want %d", status, c.wantStatus)
			}

			mu.Lock()
			defer mu.Unlock()
			if !reflect.DeepEqual(methods, c.wantMethods) {
				t.Errorf("methods = %v, want %v", methods, c.wantMethods)
			}
		})
	}
}

func TestCrawlerChecksExternalLinksWithoutCrawlingThem(t *testing.T) {
	external := newSite(t, map[string]string{"/page": `<a href="/deeper">not followed</a>`})
	srv := newSite(t, map[string]string{
		"/docs": `<a href="` + external.URL + `/page">ok</a><a href="` + external.URL + `/gone">bad</a>`,
	})

	c := NewCrawler(mustParse(t, srv.URL+"/docs"), Options{CheckExternal: true})

	got := map[string]int{}
	for _, r := range c.Run() {
		got[r.URL] = r.Status
	}

	want := map[string]int{
		srv.URL + "/docs":      http.StatusOK,
		external.URL + "/page": http.StatusOK,
		external.URL + "/gone": http.StatusNotFound,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("results = %v, want %v", got, want)
	}
}

func TestCrawlerChecksEachLinkOnce(t *testing.T) {
	srv := newSite(t, map[string]string{
		"/docs":   `<a href="/docs/a">a</a><a href="/docs/b">b</a>`,
		"/docs/a": `<a href="/docs/b">b</a><a href="/docs/b#top">b again</a>`,
		"/docs/b": `<a href="/docs/a">a</a>`,
	})

	results := NewCrawler(mustParse(t, srv.URL+"/docs"), Options{}).Run()

	count := map[string]int{}
	for _, r := range results {
		count[r.URL]++
	}
	want := map[string]int{srv.URL + "/docs": 1, srv.URL + "/docs/a": 1, srv.URL + "/docs/b": 1}
	if !reflect.DeepEqual(count, want) {
		t.Errorf("check counts = %v, want %v", count, want)
	}
}

func TestExtractLinksTagsAndQuoting(t *testing.T) {
	body := []byte(`
		<A HREF='single'>x</A>
		<a href=unquoted>x</a>
		<link rel="stylesheet" href="style.css">
		<img src="logo.png">
		<script src="app.js"></script>
		<a href="  spaced  ">x</a>
		<a href="single#section">duplicate once the fragment is stripped</a>
		<a href="">empty</a>
		<a name="anchor">no href</a>
		<a href="javascript:void(0)">js</a>
		<a href="tel:+15555550100">tel</a>
		<a href="//cdn.example.org/lib.js">protocol-relative</a>
	`)

	var got []string
	for _, l := range extractLinks(body, mustParse(t, "https://example.com/dir/")) {
		got = append(got, l.String())
	}

	want := []string{
		"https://example.com/dir/single",
		"https://example.com/dir/unquoted",
		"https://example.com/dir/style.css",
		"https://example.com/dir/logo.png",
		"https://example.com/dir/app.js",
		"https://example.com/dir/spaced",
		"https://cdn.example.org/lib.js",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("links = %v, want %v", got, want)
	}
}

func TestIsHTML(t *testing.T) {
	cases := []struct {
		name        string
		contentType string
		body        string
		want        bool
	}{
		{"html", "text/html; charset=utf-8", "", true},
		{"xhtml", "application/xhtml+xml", "", true},
		{"declared type wins over body", "text/plain", "<html></html>", false},
		{"sniffed html", "", "<!DOCTYPE html><html></html>", true},
		{"sniffed text", "", "plain text", false},
		{"unparseable type falls back to sniffing", ";;;", "<html></html>", true},
	}

	for _, c := range cases {
		if got := isHTML(c.contentType, []byte(c.body)); got != c.want {
			t.Errorf("%s: isHTML(%q, %q) = %v, want %v", c.name, c.contentType, c.body, got, c.want)
		}
	}
}
