#!/usr/bin/env sh
set -eu

cd "$(dirname "$0")"
export APPBOX_ADDR="${APPBOX_ADDR:-127.0.0.1:8300}"
export APPBOX_WEB_DIR="${APPBOX_WEB_DIR:-web/dist}"
export APPBOX_DATA="${APPBOX_DATA:-data}"
export GIN_MODE="${GIN_MODE:-release}"
exec ./sun-appbox "$@"
