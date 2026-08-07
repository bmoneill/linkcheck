package main

import (
	"net/url"
	"regexp"
	"strings"
)

// tagRe matches opening tags of the elements we care about, capturing their
// attribute string so we can pull an href/src out of it.
var tagRe = regexp.MustCompile(`(?is)<(a|link|img|script)\b([^>]*)>`)

// attrRe matches an href or src attribute within a tag's attribute string,
// handling double-quoted, single-quoted, and unquoted values.
var attrRe = regexp.MustCompile(`(?is)\b(?:href|src)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)

// extractLinks pulls every href/src found in body, resolves each one against
// pageURL, and returns the resulting absolute http(s) URLs with fragments
// stripped. Duplicates are removed.
func extractLinks(body []byte, pageURL *url.URL) []*url.URL {
	var links []*url.URL
	seen := make(map[string]bool)

	for _, tagMatch := range tagRe.FindAllSubmatch(body, -1) {
		attrs := tagMatch[2]
		am := attrRe.FindSubmatch(attrs)
		if am == nil {
			continue
		}

		var raw string
		switch {
		case len(am[1]) > 0:
			raw = string(am[1])
		case len(am[2]) > 0:
			raw = string(am[2])
		default:
			raw = string(am[3])
		}
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}

		parsed, err := url.Parse(raw)
		if err != nil {
			continue
		}

		resolved := pageURL.ResolveReference(parsed)
		if resolved.Scheme != "http" && resolved.Scheme != "https" {
			continue
		}
		resolved.Fragment = ""

		key := resolved.String()
		if seen[key] {
			continue
		}
		seen[key] = true
		links = append(links, resolved)
	}

	return links
}
