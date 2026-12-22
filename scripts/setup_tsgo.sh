#!/usr/bin/env bash
set -euo pipefail

# Stage Microsoft TypeScript-Go (tsgo) AST/checker module into .tsgo/ (gitignored)
# and copy scripts/tsshim.go.tmpl -> .tsgo/shim/tsshim.go.
MOD_DIR="$(go list -m -f '{{.Dir}}' github.com/microsoft/TypeScript/tsc)"
DST="$(pwd)/.tsgo"

if [ ! -f "$DST/go.mod" ]; then
  echo "Staging official TypeScript/tsc module into .tsgo/ ..."
  mkdir -p "$DST"
  cp "$MOD_DIR/go.mod" "$DST/go.mod"
  cp "$MOD_DIR/go.sum" "$DST/go.sum"
  cp -R "$MOD_DIR/internal" "$DST/internal"
fi

mkdir -p "$DST/shim"
cp "scripts/tsshim.go.tmpl" "$DST/shim/tsshim.go"
echo "Official TypeScript/tsc shim ready at .tsgo/shim/tsshim.go"
