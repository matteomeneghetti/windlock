#!/bin/sh
# Builds bin/windlock for GOOS/GOARCH (default: this machine). Outside Linux it
# first builds the Linux windlock for the same CPU, which the binary embeds
# and runs inside the container. VERSION overrides the version from git.
set -eu
cd "$(dirname "$0")/.."
goos=${GOOS:-$(go env GOOS)}
goarch=${GOARCH:-$(go env GOARCH)}
version=${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
ldflags="-s -w -X main.version=$version"
cleanup() { rm -f internal/linuxbin/bin/windlock-linux-*; }
trap cleanup EXIT INT TERM
cleanup
if [ "$goos" != linux ]; then
	CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" go build -trimpath -ldflags "$ldflags" \
		-o "internal/linuxbin/bin/windlock-linux-$goarch" ./cmd/windlock
fi
out=${OUT:-bin/windlock}
if [ "$goos" = windows ]; then
	out=$out.exe
fi
# Build static binaries on Linux so release executables do not depend on the
# build host's glibc version.
if [ "$goos" = linux ]; then
	CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build -trimpath -ldflags "$ldflags" -o "$out" ./cmd/windlock
else
	GOOS=$goos GOARCH=$goarch go build -trimpath -ldflags "$ldflags" -o "$out" ./cmd/windlock
fi
echo "built $out ($version)"
