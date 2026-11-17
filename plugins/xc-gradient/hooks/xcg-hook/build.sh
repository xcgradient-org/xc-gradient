#!/bin/sh
# build.sh <scripts folder>: the hook program for every computer the plugin supports, where
# scripts/xcg-hook finds it: <os>-<arch>/xcg-hook, and xcg-hook.exe, which Windows runs for
# scripts/xcg-hook itself. The same source and Go give the same bytes (no cgo, paths or build ID).
set -eu
src=$(cd "$(dirname "$0")" && pwd)
out=$(mkdir -p "$1" && cd "$1" && pwd)
build() {
    (cd "$src" && CGO_ENABLED=0 GOOS=$1 GOARCH=$2 go build -trimpath -buildvcs=false \
        -ldflags='-s -w -buildid=' -o "$out/$3" .)
}
build darwin arm64 darwin-arm64/xcg-hook
build darwin amd64 darwin-x64/xcg-hook
build linux amd64 linux-x64/xcg-hook
build linux arm64 linux-arm64/xcg-hook
build windows amd64 xcg-hook.exe
