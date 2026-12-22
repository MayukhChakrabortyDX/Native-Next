#!/usr/bin/env bash
set -euo pipefail

# Stage Microsoft TypeScript-Go (tsgo) AST/checker module into .tsgo/ (gitignored)
# and copy scripts/tsshim.go.tmpl -> .tsgo/shim/tsshim.go.
# Runs `go mod download` from /tmp so the local `replace => ./.tsgo` in go.mod
# does not fail on a fresh checkout where .tsgo/ does not exist yet.

REPO_ROOT="$(pwd)"
DST="${REPO_ROOT}/.tsgo"
TSGO_VER="$(awk '/github\.com\/microsoft\/TypeScript\/tsc v/{print $2; exit}' "${REPO_ROOT}/go.mod")"

if [ -z "$TSGO_VER" ]; then
  echo "error: could not find github.com/microsoft/TypeScript/tsc version in go.mod" >&2
  exit 1
fi

if [ ! -f "$DST/go.mod" ]; then
  echo "Downloading github.com/microsoft/TypeScript/tsc@${TSGO_VER} ..."
  MOD_DIR="$(cd /tmp && GOWORK=off go mod download -json "github.com/microsoft/TypeScript/tsc@${TSGO_VER}" | sed -n 's/^[[:space:]]*"Dir":[[:space:]]*"\(.*\)",\?$/\1/p')"
  if [ -z "$MOD_DIR" ] || [ ! -d "$MOD_DIR" ]; then
    echo "error: failed to locate downloaded tsgo module directory" >&2
    exit 1
  fi
  echo "Staging official TypeScript/tsc module into .tsgo/ ..."
  mkdir -p "$DST"
  cp "$MOD_DIR/go.mod" "$DST/go.mod"
  cp "$MOD_DIR/go.sum" "$DST/go.sum"
  cp -R "$MOD_DIR/internal" "$DST/internal"
  chmod -R u+w "$DST"
fi

mkdir -p "$DST/shim"
cp "${REPO_ROOT}/scripts/tsshim.go.tmpl" "$DST/shim/tsshim.go"
echo "Official TypeScript/tsc shim ready at .tsgo/shim/tsshim.go"
