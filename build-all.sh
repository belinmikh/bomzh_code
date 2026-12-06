#!/bin/sh
# Build binaries for all supported platforms into bin/.
set -e
cd "$(dirname "$0")"
mkdir -p bin

build() {
	goos="$1"
	goarch="$2"
	ext="$3"
	echo "=== $goos/$goarch ==="
	GOOS="$goos" GOARCH="$goarch" go build -trimpath -ldflags "-s -w" \
		-o "bin/bomzh-$goos-$goarch$ext" ./cmd/bomzh
}

build linux amd64 ""
build linux arm64 ""
build darwin amd64 ""
build darwin arm64 ""
build windows amd64 ".exe"

echo "=== done: bin/ ==="
ls -l bin
