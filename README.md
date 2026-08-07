<div align="center">
    <h1><b>linkcheck</b></h1>
    <h4>A dead link crawler for websites</h4>
    <a href="https://github.com/bmoneill/linkcheck/actions/workflows/go.yml">
      <img src="https://github.com/bmoneill/linkcheck/actions/workflows/go.yml/badge.svg?branch=main" alt="CI Status" />
    </a>
</div>

## Table of Contents

- [Features](#features)
- [Usage](#usage)
  - [Flags](#flags)
  - [Alerts](#alerts)
- [Installation](#installation)
- [Bugs](#bugs)
- [License](#license)

## Features

- [x]

## Usage

```shell
linkcheck [flags] <url>
```

### Flags

- `-check-external`: Check status of external links (never crawled)
- `-concurrency int`: Number of concurrent requests (default 10)
- `-timeout duration`: Timeout for requests (default 5s)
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
result="$(linkcheck -summary false -check-external https://example.com)"

[ ! -z "$result" ] && echo "$result" | sendmail
```

```cron
0 * * * * /usr/local/bin/linkcheck-cron.sh
```

## Installation

```shell
go install github.com/bmoneill/linkcheck@latest
$GOPATH/bin/sreader
```

## Bugs

If you find a bug, submit an issue, PR, or email me with a description and/or patch.

## License

Copyright (c) 2026 Ben O'Neill <ben@oneill.sh>. This work is released under
the terms of the MIT License. See [LICENSE](LICENSE) for the license terms.
