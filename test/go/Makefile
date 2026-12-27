.PHONY: test vet fmt lint vuln clean

# This module (github.com/boru-lang/boru/test/go) is the shared TSV
# spec-runner scaffolding used by the kernel and lang's spec tests.

test:
	go test -count=1 ./...

vet:
	go vet -copylocks=false ./...

fmt:
	gofmt -w .

# golangci-lint (config: ../../.golangci.yml, found by walking up).
lint:
	golangci-lint run ./...

vuln:
	govulncheck ./...

clean:
	go clean -testcache
