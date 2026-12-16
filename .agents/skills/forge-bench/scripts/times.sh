#!/usr/bin/env bash
# Usage: times.sh <port> <tag> <outdir> <path>...
# Fetches each page three times, prints the times and the entry count, and
# saves the last response as <outdir>/<tag>-<n>.html for comparison.
set -u
port=$1 tag=$2 out=$3
shift 3
jar=$(mktemp)
curl -fs -c "$jar" -b "$jar" -o /dev/null -X POST "http://127.0.0.1:$port/login"
n=0
for path in "$@"; do
	n=$((n + 1))
	f="$out/$tag-$n.html"
	ts=""
	for _ in 1 2 3; do
		ts="$ts $(curl -s -c "$jar" -b "$jar" -o "$f" -w '%{time_total}' "http://127.0.0.1:$port$path")"
	done
	echo "$tag $n$ts entries $(grep -o 'class="entry ' "$f" | wc -l) $path"
done
rm -f "$jar"
