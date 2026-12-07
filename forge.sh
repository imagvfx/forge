#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")" && pwd)"
cd "$root"

if [ -f "$root/forge.env" ]; then
	set -a
	. "$root/forge.env"
	set +a
fi

go test ./...
go build -o cmd/forge/forge ./cmd/forge

if pkill -x forge 2>/dev/null; then
	while pgrep -x forge >/dev/null 2>&1; do
		sleep 0.1
	done
fi

args=(-insecure)
if [ -n "${FORGE_ADDR:-}" ]; then
	args+=(-addr "$FORGE_ADDR")
fi
if [ -n "${FORGE_DEV_USER:-}" ]; then
	args+=(-dev)
fi

cd "$root/cmd/forge"
exec ./forge "${args[@]}" "$@"
