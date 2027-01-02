#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
tag=${1:?Usage: scripts/package.sh vMAJOR.MINOR.PATCH [output-directory]}
output=${2:-dist-release}
if [[ $tag != v* ]]; then
  printf 'Invalid release tag: %s\n' "$tag" >&2
  exit 2
fi
go run -mod=readonly ./cmd/appbox-version "$tag" >/dev/null
mkdir -p "$output"
output=$(cd "$output" && pwd)
stage=$(mktemp -d "$output/.package.XXXXXX")
trap 'rm -rf "$stage"' EXIT

pnpm -C web install --frozen-lockfile
pnpm -C web build

assets=()
for platform in linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64; do
  os=${platform%/*}
  arch=${platform#*/}
  name="sun-appbox-$tag-$os-$arch"
  dir="$stage/$name"
  mkdir -p "$dir/web"
  cp -R web/dist "$dir/web/dist"
  cp LICENSE TRADEMARKS.md README.md "$dir/"
  mkdir -p "$dir/conf"
  cp internal/config/templates/default.yaml "$dir/conf/config.example.yaml"
  cp internal/config/templates/default.yaml "$dir/conf/config.yaml"
  binary=sun-appbox
  if [[ $os == windows ]]; then
    binary+=.exe
    cp scripts/start.cmd "$dir/start.cmd"
  else
    cp scripts/start.sh "$dir/start.sh"
  fi
  printf 'Building %s\n' "$platform"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -mod=readonly -trimpath -ldflags="-s -w -X sun-appbox/internal/version.BuildTag=$tag" -o "$dir/$binary" ./cmd/sun-appbox
  (cd "$stage" && zip -q -r "$name.zip" "$name")
  rm -rf "$dir"
  assets+=("$name.zip")
done
(
  cd "$stage"
  if command -v sha256sum >/dev/null; then
    sha256sum "${assets[@]}"
  else
    shasum -a 256 "${assets[@]}"
  fi
) > "$stage/SHA256SUMS-$tag.txt"
for asset in "${assets[@]}" "SHA256SUMS-$tag.txt"; do
  mv "$stage/$asset" "$output/$asset"
done
printf 'Release packages: %s\n' "$output"
