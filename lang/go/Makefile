.PHONY: test vet fmt lint vuln lint-assertions clean publish tags

# This module (github.com/boru-lang/boru/lang/go) is the boru language
# library. The boru CLI lives in the sibling cmd/go module — build it
# with `make -C ../../cmd/go build`. The web playground (wasm + serve)
# lives in ../../wpg.
#
# This Makefile runs targets for this module only. Use the top-level
# Makefile at ../../Makefile to fan out across all modules.

test:
	go test ./...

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

# Publish a new tagged release.
#   make publish V=0.1.0                                                # every sibling pinned to v0.1.0 too
#   make publish V=0.1.0 CORE=0.1.0 CHECK=0.1.0 PARSER=0.1.0 BASIC=0.1.0 PURE=0.1.0 FORMAT=0.1.0 QUERY=0.1.0 PRAXIS=0.1.0 SQLITE=0.1.0 SDK=0.1.0  # explicit sibling versions
#
# Updates the `require github.com/boru-lang/boru/core/go`, `…/check/go`,
# `…/parser/go`, `…/basic/go`, `…/pure/go`, `…/pure/format/go`,
# `…/pure/query/go`, `…/praxis/go`, `…/praxis/sqlite/go` and `…/praxis/sdk/go` lines to the pinned sibling versions
# (so consumers resolve real tags), commits,
# tags `lang/go/v$(V)`, pushes. The `replace` directives keep local
# development resolving to the in-tree siblings regardless of the require
# versions.
publish: test
	@test -n "$(V)" || (echo "Usage: make publish V=x.y.z [CORE=x.y.z] [CHECK=x.y.z] [PARSER=x.y.z] [BASIC=x.y.z] [PURE=x.y.z] [FORMAT=x.y.z] [QUERY=x.y.z] [PRAXIS=x.y.z] [SQLITE=x.y.z] [SDK=x.y.z]" && exit 1)
	@CORE_VER=$${CORE:-$(V)}; CHECK_VER=$${CHECK:-$(V)}; PARSER_VER=$${PARSER:-$(V)}; BASIC_VER=$${BASIC:-$(V)}; PURE_VER=$${PURE:-$(V)}; FORMAT_VER=$${FORMAT:-$(V)}; QUERY_VER=$${QUERY:-$(V)}; PRAXIS_VER=$${PRAXIS:-$(V)}; SQLITE_VER=$${SQLITE:-$(V)}; SDK_VER=$${SDK:-$(V)}; \
	  perl -i -pe 's{(github\.com/boru-lang/boru/core/go) v\S+}{$$1 v'$$CORE_VER'}' go.mod; \
	  perl -i -pe 's{(github\.com/boru-lang/boru/check/go) v\S+}{$$1 v'$$CHECK_VER'}' go.mod; \
	  perl -i -pe 's{(github\.com/boru-lang/boru/parser/go) v\S+}{$$1 v'$$PARSER_VER'}' go.mod; \
	  perl -i -pe 's{(github\.com/boru-lang/boru/basic/go) v\S+}{$$1 v'$$BASIC_VER'}' go.mod; \
	  perl -i -pe 's{(github\.com/boru-lang/boru/pure/go) v\S+}{$$1 v'$$PURE_VER'}' go.mod; \
	  perl -i -pe 's{(github\.com/boru-lang/boru/pure/format/go) v\S+}{$$1 v'$$FORMAT_VER'}' go.mod; \
	  perl -i -pe 's{(github\.com/boru-lang/boru/pure/query/go) v\S+}{$$1 v'$$QUERY_VER'}' go.mod; \
	  perl -i -pe 's{(github\.com/boru-lang/boru/praxis/go) v\S+}{$$1 v'$$PRAXIS_VER'}' go.mod; \
	  perl -i -pe 's{(github\.com/boru-lang/boru/praxis/sqlite/go) v\S+}{$$1 v'$$SQLITE_VER'}' go.mod; \
	  perl -i -pe 's{(github\.com/boru-lang/boru/praxis/sdk/go) v\S+}{$$1 v'$$SDK_VER'}' go.mod; \
	  cd ../.. && git add lang/go/go.mod && \
	  (git diff --cached --quiet || git commit -m "lang/go: v$(V) (core/go v'$$CORE_VER', check/go v'$$CHECK_VER', parser/go v'$$PARSER_VER', basic/go v'$$BASIC_VER', pure/go v'$$PURE_VER', pure/format/go v'$$FORMAT_VER', pure/query/go v'$$QUERY_VER', praxis/go v'$$PRAXIS_VER', praxis/sqlite/go v'$$SQLITE_VER', praxis/sdk/go v'$$SDK_VER')") && \
	  git tag lang/go/v$(V) && \
	  git push origin main lang/go/v$(V)
	@if command -v gh >/dev/null 2>&1; then \
		cd ../.. && gh release create lang/go/v$(V) --title "lang/go v$(V)" --notes "boru language layer v$(V)"; \
	fi

# List recent lang/go tags (newest first).
tags:
	@git -C ../.. tag -l 'lang/go/v*' --sort=-version:refname
