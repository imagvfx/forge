#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")" && pwd)"
cd "$root"

go test ./...
go build -o cmd/forge/forge ./cmd/forge

if systemctl --user is-active --quiet forge.service; then
	systemctl --user restart forge.service
else
	systemctl --user start forge.service
fi
