#!/usr/bin/env bash
set -euo pipefail

image=${1:?Usage: scripts/check-image.sh IMAGE}
cid=$(docker run -d --rm -p 127.0.0.1::8300 "$image")
trap 'docker stop "$cid" >/dev/null 2>&1 || true' EXIT
addr=$(docker port "$cid" 8300/tcp)
base="http://$addr"
for ((i=0; i<30; i++)); do
  if curl -fsS "$base/api/health" >/dev/null 2>&1; then break; fi
  sleep 1
done
curl -fsS "$base/api/health" >/dev/null
html=$(curl -fsS "$base/")
asset=$(printf '%s\n' "$html" | sed -n 's/.*src="\(\/assets\/[^"]*\.js\)".*/\1/p' | head -n 1)
test -n "$asset"
curl -fsS "$base$asset" >/dev/null
docker exec "$cid" sh -ec 'test "$(id -u)" = 10001 && test -s /data/auth.sqlite'
printf 'Image health, frontend assets and non-root database startup OK\n'
