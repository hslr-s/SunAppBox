#!/bin/sh
set -eu

BIN=/usr/local/bin/sun-appbox

# Help and version never load configuration or touch files.
case "${1:-}" in
  -h|--help|-help|-V|--version|-version)
    exec "$BIN" "$@"
    ;;
esac

# Respect an explicit config path/directory or environment override.
for arg in "$@"; do
  case "$arg" in
    -c|-c=*|--config-dir|--config-dir=*|-config|-config=*|--config|--config=*)
      exec "$BIN" "$@"
      ;;
  esac
done
if [ -n "${APPBOX_CONFIG:-}" ] || [ -n "${APPBOX_CONFIG_DIR:-}" ]; then
  exec "$BIN" "$@"
fi

# Docker uses /data as its configuration directory, sharing the data volume.
# The binary generates /data/config.yaml and /data/config.example.yaml on start
# without overwriting existing files; read-only commands never write anything.
exec "$BIN" --config-dir /data "$@"
