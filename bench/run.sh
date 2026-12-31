#!/usr/bin/env bash
# Times linkcheck against muffet crawling the same local site (bench/site).
#
# Usage: bench/run.sh
#
# Environment: RUNS (timed runs per tool, default 10), PAGES (default 1000),
# CONCURRENCY (default 10), LATENCIES (server delays, default "0ms 20ms").
#
# Needs go and curl. The first run downloads muffet through the Go module proxy.
set -euo pipefail

MUFFET_VERSION=v2.11.15
RUNS=${RUNS:-10}
PAGES=${PAGES:-1000}
CONCURRENCY=${CONCURRENCY:-10}
LATENCIES=${LATENCIES:-"0ms 20ms"}

cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
server_pid=
cleanup() {
	[ -z "$server_pid" ] || kill "$server_pid" 2>/dev/null || true
	rm -rf "$tmp"
}
trap cleanup EXIT

go build -o "$tmp/linkcheck" .
go build -o "$tmp/site" ./bench/site
GOBIN=$tmp go install "github.com/raviqqe/muffet/v2@$MUFFET_VERSION"

# 1000 pages + 3 assets + one dead link per 100 pages
expected=$((PAGES + 3 + (PAGES + 99) / 100))

crawl() { # tool url
	case $1 in
	linkcheck) "$tmp/linkcheck" -concurrency "$CONCURRENCY" "$2" ;;
	muffet) "$tmp/muffet" --max-connections="$CONCURRENCY" \
		--max-connections-per-host="$CONCURRENCY" --timeout=15 "$2" ;;
	esac
}

# Runs one crawl, leaving its wall-clock time in $seconds and the requests and
# connections it made in $requests and $conns. Fails unless it requested every
# URL on the site.
measure() { # tool url
	local status=0 distinct TIMEFORMAT=%3R
	{ time crawl "$1" "$2" >"$tmp/$1.out" 2>&1 || status=$?; } 2>"$tmp/time"
	seconds=$(<"$tmp/time")
	read -r distinct requests conns < <(curl -sS "${2}_stats")
	# Both tools exit 1 when they find the dead links.
	if [ "$status" -ne 1 ] || [ "$distinct" -ne "$expected" ]; then
		echo "$1: exit $status, $distinct distinct URLs (want exit 1, $expected)" >&2
		tail "$tmp/$1.out" >&2
		exit 1
	fi
}

summarize() { # file of "seconds requests connections" lines
	sort -n "$1" | awk '{ t[NR] = $1; r += $2; c += $3 }
		END {
			median = (t[int((NR + 1) / 2)] + t[int(NR / 2) + 1]) / 2
			printf "median %.3fs  min %.3fs  max %.3fs  mean requests %d  mean connections %d\n", median, t[1], t[NR], r / NR, c / NR
		}'
}

echo "$(go version | awk '{print $3, $4}'), muffet $MUFFET_VERSION"
echo "$PAGES pages, $expected URLs, concurrency $CONCURRENCY, $RUNS runs each"

for latency in $LATENCIES; do
	rm -f "$tmp/url" # so the wait below cannot see the previous server's URL
	"$tmp/site" -pages "$PAGES" -latency "$latency" >"$tmp/url" &
	server_pid=$!
	until [ -s "$tmp/url" ]; do
		kill -0 "$server_pid" || exit 1
		sleep 0.1
	done
	url=$(<"$tmp/url")

	rm -f "$tmp"/*.times
	for tool in linkcheck muffet; do measure "$tool" "$url"; done # warm-up
	for ((i = 0; i < RUNS; i++)); do
		# Alternate so that drift in machine load affects both tools alike.
		for tool in linkcheck muffet; do
			measure "$tool" "$url"
			echo "$seconds $requests $conns" >>"$tmp/$tool.times"
		done
	done

	echo
	echo "latency $latency"
	for tool in linkcheck muffet; do
		printf '  %-10s %s\n' "$tool" "$(summarize "$tmp/$tool.times")"
	done

	kill "$server_pid"
	wait "$server_pid" 2>/dev/null || true
	server_pid=
done
