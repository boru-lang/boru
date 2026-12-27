.PHONY: test vet fmt lint vuln lint-assertions clean tags

# This module (github.com/boru-lang/boru/basic/go) is the boru base
# language layer: the fundamental words (stack, definition, control,
# type-generics) and the predefined global content types (the
# Scalar/Time family, Resource/Entity), registered against the core
# kernel. It depends on the sibling core/go and parser/go modules ONLY
# (ADR-013); the full word library lives one layer up in lang/go.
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

vuln:
	govulncheck ./...

# Fail if any non-test runtime handler uses a single-value .Data.(Type)
# assertion (panics on mismatch). Two-value (v, ok := ...) is safe.
# Mirrors lang/go's lint-assertions over this module's word files.
lint-assertions:
	@echo "Checking for unsafe .Data().(Type) assertions in runtime handlers..."
	@HITS=$$(find . -name '*.go' ! -name '*_test.go' \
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

# List recent basic/go tags (newest first).
tags:
	@git -C ../.. tag -l 'basic/go/v*' --sort=-version:refname
