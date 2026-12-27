.PHONY: test vet fmt lint vuln lint-assertions clean tags

# This module (github.com/boru-lang/boru/lang/go) is the boru language
# library. The boru CLI lives in the sibling cmd/go module — build it
# with `make -C ../../cmd/go build`. The web playground (wasm + serve)
# lives in ../../wpg.
#
# This Makefile runs targets for this module only. Use the top-level
# Makefile at ../../Makefile to fan out across all modules.

test:
	go test -count=1 ./...

vet:
	go vet -copylocks=false ./...

fmt:
	gofmt -w .

# golangci-lint (config: ../../.golangci.yml, found by walking up).
lint:
	golangci-lint run ./...

# Known-vulnerability scan (reachability-aware).
# Install: go install golang.org/x/vuln/cmd/govulncheck@latest
vuln:
	govulncheck ./...

# Fail if any non-test runtime handler uses a single-value .Data.(Type)
# assertion (panics on mismatch). Two-value (v, ok := ...) is safe.
# Scans native/native_*.go (the language-layer primitives, post engine→native
# consolidation in May 2026).
lint-assertions:
	@echo "Checking for unsafe .Data().(Type) assertions in runtime handlers..."
	@HITS=$$(find native -name 'native_*.go' ! -name '*_test.go' \
		-exec grep -Hn '\.Data\(()\)\?\.(' {} \; \
		| grep -v ',.*:=' | grep -v '\.(type)' \
		| grep -v '// lint:allow-assert'); \
	if [ -n "$$HITS" ]; then \
		echo "FAIL: unsafe .Data().(Type) assertions found:"; \
		echo "$$HITS"; \
		echo "Use the two-value form: v, ok := x.Data().(Type)"; \
		exit 1; \
	fi
	@echo "OK: no unsafe assertions found"

clean:
	go clean -testcache

# This module is released with the others, by `make release` at the
# repository's root (scripts/release.sh; RELEASING.md).

# List recent lang/go tags (newest first).
tags:
	@git -C ../.. tag -l 'lang/go/v*' --sort=-version:refname
