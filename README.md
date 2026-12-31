<div align="center">
    <h1><b>linkcheck</b></h1>
    <h4>A dead link crawler</h4>
    <a href="https://coveralls.io/github/bmoneill/linkcheck?branch=main"><img src="https://coveralls.io/repos/github/bmoneill/linkcheck/badge.svg?branch=main" alt="Coverage Status"></a>
</div>

## Table of Contents

- [Features](#features)
- [Usage](#usage)
  - [Flags](#flags)
  - [Alerts](#alerts)
- [Installation](#installation)
- [Benchmark](#benchmark)
- [Bugs](#bugs)
- [License](#license)

## Features

- [x] Crawls every page on the start URL's host, under its path
- [x] Reports `4xx` and `5xx` responses and network errors, with the linking page
- [x] Checks `a`, `link`, `img` and `script` URLs
- [x] Optionally checks external links without crawling them
- [x] Concurrent requests, with a configurable limit and per-request timeout
- [x] Exits with status 1 when broken links are found

## Usage

```shell
linkcheck [flags] <url>
```

### Flags

- `-check-external`: Check status of external links (never crawled)
- `-concurrency int`: Number of concurrent requests (default 10)
- `-timeout duration`: Timeout for requests (default 15s)
- `-v`: Log every URL to `stderr` as it is checked
- `-summary`: Print a summary of dead links at the end of the run (default true)

By default, linkcheck will check any URL's that are on the same domain as the
URL parameter. If you want to check external links, use the `-check-external` flag.
Any `4xx` or `5xx` status codes will be reported as dead links.

### Alerts

linkcheck can be run using a cronjob to alert you via email when a dead link is
found. You can then pipe the output to a file and use a tool like `sendmail` to
send an email when a dead link is found. For example:

```shell
#!/bin/sh
# /usr/local/bin/linkcheck-cron.sh

# will be empty if no dead links are found
result="$(linkcheck -summary=false -check-external https://example.com)"

[ ! -z "$result" ] && echo "$result" | sendmail
```

```cron
0 * * * * /usr/local/bin/linkcheck-cron.sh
```

## Installation

```shell
go install github.com/bmoneill/linkcheck@latest
"$(go env GOPATH)/bin/linkcheck" <url>
```

## Benchmark

Time to crawl a local site of 1,000 pages (1,013 unique URLs, 10 of them dead),
compared with [muffet](https://github.com/raviqqe/muffet) v2.11.15. Both tools
are limited to 10 concurrent requests. Each figure is the median wall-clock time
of 10 runs, with the range in parentheses.

| Server delay per request | linkcheck              | muffet                 |
|--------------------------|------------------------|------------------------|
| none                     | 0.031s (0.030–0.035s)  | 0.051s (0.047–0.054s)  |
| 20ms                     | 2.306s (2.272–2.337s)  | 2.399s (2.352–2.498s)  |

Measured on 2026-12-31 with an Apple A18 Pro (6 cores, 8 GB) and Go 1.26.5, on
a machine that was not otherwise idle.

With no delay the difference is mostly each tool's own overhead. With a 20ms
delay, waiting on the server accounts for at least 2s of either time. The tools
also behave differently on the wire: linkcheck made 1,014 requests (it fetches
the start page twice) over roughly 400–500 connections, while muffet made 1,013
requests, each on a new connection. Real sites add network latency and TLS, so
do not expect these ratios there.

To reproduce (needs Go and curl; downloads muffet on the first run):

```shell
bench/run.sh
```

## Bugs

If you find a bug, submit an issue, PR, or email me with a description and/or patch.

## License

Copyright (c) 2026 Ben O'Neill <ben@oneill.sh>. This work is released under
the terms of the MIT License. See [LICENSE](LICENSE) for the license terms.
