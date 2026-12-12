#!/usr/bin/env bash
# Usage: serve.sh <dir> <user> <port> [db]
# Starts ./forge in <dir> as a dev server signed in as <user>, waits until it
# answers, and prints its pid.
set -eu
cd "$1"
./forge -addr "127.0.0.1:$3" -insecure -dev -dev-user "$2" -db "${4:-main.db}" </dev/null >/dev/null 2>&1 &
pid=$!
for _ in $(seq 100); do
	curl -fs -o /dev/null "http://127.0.0.1:$3/" && break
	sleep 0.2
done
echo $pid
