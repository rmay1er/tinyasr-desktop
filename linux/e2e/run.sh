#!/bin/sh
# Builds the app and runs the GNOME test, both with a cap on memory.
# Pass --extension to test the GNOME extension.
# Logs and screenshots go to a new folder, printed at the end.
set -e
cd "$(dirname "$0")/../.."
PATH="$PATH:$(go env GOPATH)/bin"
capped() { max=$1; shift; systemd-run --user --scope -q -p MemoryMax="$max" -p MemorySwapMax=0 nice -n 10 env GOMAXPROCS=3 GOMEMLIMIT=900MiB "$@"; }
out=$(mktemp -d -t tinyasr-e2e-XXXXXX)
capped 1500M mygo build -platform "linux/$(go env GOARCH)" > "$out/build.log" 2>&1 || { tail -30 "$out/build.log"; exit 1; }
code=0
capped 1700M python3 linux/e2e/gnome.py --keep "$out" "$@" || code=$?
echo "logs and screenshots: $out"
exit $code
