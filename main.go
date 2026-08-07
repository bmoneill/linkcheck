// Command linkcheck crawls a website starting at a given URL, following
// links within that URL's path (and its subdirectories), and reports any
// links that return a 4xx or 5xx HTTP status code.
//
// Example:
//
//	linkcheck example.com
//	linkcheck example.com/docs
package main

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
)

func main() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [flags] <url>\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Crawls <url> and every page under its path, reporting any links\n")
		fmt.Fprintf(os.Stderr, "that return a 4xx or 5xx HTTP status code.\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
	}

	concurrency := flag.Int("concurrency", 10, "number of concurrent requests")
	timeout := flag.Duration("timeout", 15*time.Second, "per-request timeout")
	verbose := flag.Bool("v", false, "log every URL as it is checked, to stderr")
	checkExternal := flag.Bool("check-external", false, "also check the status of links outside the base URL's path (never crawled)")
	summary := flag.Bool("summary", true, "print a summary of the results (default true)")
	flag.Parse()

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}

	base, err := normalizeURL(flag.Arg(0))
	if err != nil {
		fmt.Fprintf(os.Stderr, "linkcheck: invalid URL %q: %v\n", flag.Arg(0), err)
		os.Exit(2)
	}

	crawler := NewCrawler(base, Options{
		Concurrency:   *concurrency,
		Timeout:       *timeout,
		Verbose:       *verbose,
		CheckExternal: *checkExternal,
	})

	results := crawler.Run()

	broken := 0
	for _, r := range results {
		if !r.Broken() {
			continue
		}
		broken++

		if r.Err != nil {
			if r.FoundOn == "" {
				fmt.Printf("[ERROR] %s  (%v)\n", r.URL, r.Err)
			} else {
				fmt.Printf("[ERROR] %s  (%v)  (linked from %s)\n", r.URL, r.Err, r.FoundOn)
			}
			continue
		}

		if r.FoundOn == "" {
			fmt.Printf("[%d] %s\n", r.Status, r.URL)
		} else {
			fmt.Printf("[%d] %s  (linked from %s)\n", r.Status, r.URL, r.FoundOn)
		}
	}

	if *summary {
		fmt.Printf("\nChecked %d URL(s), found %d broken link(s).\n", len(results), broken)
	}

	if broken > 0 {
		os.Exit(1)
	}
}

// normalizeURL parses the user-supplied argument into a *url.URL, defaulting
// to https:// when no scheme is given and ensuring the path is non-empty.
func normalizeURL(raw string) (*url.URL, error) {
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}

	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Host == "" {
		return nil, fmt.Errorf("missing host")
	}
	if u.Path == "" {
		u.Path = "/"
	}
	u.Fragment = ""

	return u, nil
}
