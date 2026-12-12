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

if systemctl --user is-active --quiet forge.service; then
	systemctl --user restart forge.service
else
	systemctl --user start forge.service
fi

IFS=: read -r _ port _ <<< "${FORGE_ADDR:-0.0.0.0:80}"
cookie="$(mktemp)"
trap 'rm -f "$cookie"' EXIT

ok=0
for _ in $(seq 1 25); do
	if systemctl --user is-active --quiet forge.service &&
		curl -fs -L -c "$cookie" -b "$cookie" -o /dev/null "http://127.0.0.1:${port}/"; then
		ok=1
		break
	fi
	sleep 0.2
done

if [ "$ok" -ne 1 ] || ! systemctl --user is-active --quiet forge.service; then
	systemctl --user status forge.service --no-pager >&2 || true
	journalctl --user -u forge.service -n 30 --no-pager >&2 || true
	exit 1
fi
echo "forge is running on port ${port}"
