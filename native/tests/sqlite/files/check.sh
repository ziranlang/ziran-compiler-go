#!/usr/bin/env bash
# Each process reads the other driver's committed file after the writer exits.
set -euo pipefail
cd "$(dirname "$0")/../../.."
export ZIRAN_ROOT="$(cd ../../../../.. && pwd)"
export SQLITE_HOME="${SQLITE_HOME:-$ZIRAN_ROOT/modules/sqlite/build/linux}"
export LD_LIBRARY_PATH="$SQLITE_HOME/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/go" "$work/zx"
(cd tests/sqlite && CGO_ENABLED=1 go build -mod=readonly -o "$work/reference" ./files)
go run . -root "$PWD" -o "$work/files.c" tests/sqlite/files
"$ZIRAN_ROOT/build/ziran-compile-c99" build "$work/files.c" -o "$work/files.zx"
TMPDIR="$work/go" SQLITE_TEST_DIR="$work/go" SQLITE_TEST_WRITE=1 "$work/reference" > "$work/go-write"
TMPDIR="$work/zx" ZIRAN_GO_HOST_TMPDIR="$work/zx" \
  SQLITE_TEST_DIR="$work/zx" SQLITE_TEST_WRITE=1 "$ZIRAN_ROOT/ziran" run "$work/files.zx" > "$work/zx-write"
SQLITE_TEST_DIR="$work/zx" SQLITE_TEST_WRITE=0 "$work/reference" > "$work/go-read"
SQLITE_TEST_DIR="$work/go" SQLITE_TEST_WRITE=0 "$ZIRAN_ROOT/ziran" run "$work/files.zx" > "$work/zx-read"
test ! -e "$work/go/missing.db"
test ! -e "$work/zx/missing.db"
diff -u "$work/go-write" "$work/zx-write"
diff -u "$work/go-read" "$work/zx-read"
test "$(ls -A "$work/go")" = store.db
test "$(ls -A "$work/zx")" = store.db
