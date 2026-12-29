#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
output=${1:-bin}
mkdir -p "$output"
output=$(cd "$output" && pwd)
pnpm -C web install --frozen-lockfile
pnpm -C web build

binary=sun-appbox
if [[ $(go env GOOS) == windows ]]; then binary+=.exe; fi
CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags='-s -w' -o "$output/$binary" ./cmd/sun-appbox
printf 'Backend: %s\nFrontend: %s\n' "$output/$binary" "$PWD/web/dist"
