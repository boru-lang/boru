.PHONY: build run install vet fmt test lint vuln clean tags

# This module (github.com/boru-lang/boru/cmd/go) is the boru command-line
# tool. The CLI implementation lives in this directory as a library
# (package `boru`); the thin `main` package that produces the `boru`
# binary lives at ./boru so `go install` picks the right binary name.
# The language library lives in ../../lang/go and the kernel pieces in
# ../../core/go, ../../check/go, ../../parser/go and ../../basic/go (all
# wired in via replace directives in go.mod).

BINARY := bin/boru
VERSION := 0.1.0-dev
LDFLAGS := -ldflags "-X github.com/boru-lang/boru/cmd/go.Version=$(VERSION)"
CMD := ./boru

build:
	go build $(LDFLAGS) -o $(BINARY) $(CMD)

run: build
	./$(BINARY)

install:
	go install $(LDFLAGS) $(CMD)

test:
	go test -count=1 ./...

vet:
	go vet -copylocks=false ./...

fmt:
	gofmt -w .

# golangci-lint (config: ../../.golangci.yml) and govulncheck.
lint:
	golangci-lint run ./...

vuln:
	govulncheck ./...

clean:
	rm -rf bin/
	go clean -testcache

# This module is released with the others, by `make release` at the
# repository's root (scripts/release.sh; RELEASING.md).

# List recent cmd/go tags (newest first).
tags:
	@git -C ../.. tag -l 'cmd/go/v*' --sort=-version:refname
