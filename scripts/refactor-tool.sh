#!/usr/bin/env bash
# Builds the refactor-tool helper once per source version, then runs it.
# The binary is cached outside the plugin directory so plugin updates and
# hook/Bash invocations all share one build.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SRC="$ROOT/tool"
CACHE="${XDG_CACHE_HOME:-$HOME/.cache}/go-refactor"

if ! command -v go >/dev/null 2>&1; then
  echo "go-refactor: the Go toolchain is required (https://go.dev/dl/)" >&2
  exit 1
fi

sum="$(cat "$SRC"/go.mod "$SRC"/*.go | cksum | cut -d' ' -f1)"
BIN="$CACHE/refactor-tool-$sum"

if [[ ! -x "$BIN" ]]; then
  mkdir -p "$CACHE"
  tmp="$(mktemp "$CACHE/.build.XXXXXX")"
  if ! (cd "$SRC" && GOWORK=off GOFLAGS='' CGO_ENABLED=0 go build -o "$tmp" .) >&2; then
    rm -f "$tmp"
    echo "go-refactor: failed to build helper from $SRC" >&2
    exit 1
  fi
  mv -f "$tmp" "$BIN" # atomic, so concurrent hooks never see a partial binary
fi

exec "$BIN" "$@"
