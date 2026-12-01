# Entry points for developers and release packaging. Every binary is built by
# scripts/build.sh, which embeds the Linux windlock the container runs; plain
# go build or go install would leave it out.

PREFIX ?= $(HOME)/.local
RELEASE_PLATFORMS ?= darwin/arm64 darwin/amd64 linux/arm64 linux/amd64

export VERSION
export RELEASE_PLATFORMS

.PHONY: build test vet fmt-check check install release publish clean

build:
	scripts/build.sh

test:
	go test ./...

vet:
	go vet ./...

fmt-check:
	@out=$$(gofmt -l .); \
	if [ -n "$$out" ]; then echo "gofmt needed on:"; echo "$$out"; exit 1; fi

check: fmt-check vet test

install: build
	install -d "$(PREFIX)/bin"
	install -m 0755 bin/windlock "$(PREFIX)/bin/windlock"
	@echo "installed $(PREFIX)/bin/windlock"

release:
	scripts/release.sh

publish:
	@if [ -z "$(VERSION)" ]; then echo "usage: make publish VERSION=v0.1.0"; exit 1; fi
	scripts/release.sh --publish "$(VERSION)"

clean:
	rm -rf bin dist internal/linuxbin/bin/windlock-linux-*
