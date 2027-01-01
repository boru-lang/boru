.PHONY: all brand-audit build install test test-race test-32bit test-module test-modcache test-release commit-gate test-ts test-ts-core test-ts-parser test-ts-parser-package vet fmt fmt-docs lint vuln tidy updates-check bench clean cover cover-gate cover-profile cover-check cover-html cover-html-open \
        spec-gen spec-test crossdiff parser-crossdiff parser-parity cover-gate-core cover-gate-check cover-gate-parser \
        fuzz \
        publish release release-rehearsal tags \
        viz viz-tools viz-clean viz-index \
        viz-callvis viz-callgraph viz-goda viz-godepgraph \
        viz-gomod viz-golds viz-plantuml viz-list viz-modgraph

# Top-level Makefile for the whole boru codebase.
#
# The repo is a collection of Go modules:
#
#   core/go        — the interpreter kernel (values, types, dispatch, the step loop)
#   parser/go      — boru source text -> []core.Value (jsonic grammar); depends
#                    on core alone, and nothing depends on it but the layers above
#   check/go       — the static check pass over core (analysis, carriers, diagnostics)
#   basic/go       — the base language layer (fundamental words +
#                    predefined content types; depends on core and parser only)
#   pure/go        — the pure words, which compute and change nothing
#                    (arithmetic, Boolean, comparison, bytes, errors,
#                    sort, unify, function values, make and unpack so
#                    far; depends on the kernel only)
#   pure/format/go — the formats a value is read from and written as
#                    (json, csv, yaml, xml and the other tabnas kinds,
#                    and the emitter); pure, over the kernel, pure/go
#                    and the tabnas readers
#   pure/query/go  — the query languages behind `mini` (regexp, glob,
#                    jq, JSONPath, XPath and the others:
#                    boru:minilang); pure, over the kernel, pure/go and
#                    the query libraries
#   host/go        — the engine a Go program embeds boru with: an engine
#                    built from options (sets, modules, streams, limits,
#                    the static check), words of the host's own declared
#                    in a line, data bound in, and one error type; over
#                    the kernel (core, parser, check) and nothing else
#   host/term/go   — the terminal a REPL built on host reads at: a line
#                    editor with a history and completion, the answer
#                    for colour, and Ctrl-C for the line that is
#                    running; over host/go and chzyer/readline
#   praxis/go      — effects: so far the permissions model (policy) and
#                    the capability implementations (capabilities); the
#                    words that act on the world come here from lang by
#                    slices. Over the parser, fsnotify, x/sys and x/term
#   praxis/sqlite/go — the SQLite table store, opened on first use, that
#                    boru:io's table reads go to, and boru:query, the words
#                    that query it; over the kernel, pure/go, praxis/go and
#                    modernc.org/sqlite (no C toolchain)
#   praxis/sdk/go  — the API words: list, create, load, update and remove
#                    over an SDK entity (and a table or record type), and
#                    boru:net's prepare and direct, on voxgig/udk SDKs made
#                    from the models a host points it at; over the kernel,
#                    pure/go, praxis/go and voxgig/udk
#   lang/go        — the language layer (native_* words, modules, the Boru API)
#   cmd/go         — the boru CLI command
#   examples/go    — a CLI on each tier, 0 to 5, and tier 2 at a
#                    terminal: the code of the guide "Building a CLI on
#                    boru" (examples/README.md); not published
#   calc/go        — small calculator built directly on core (learning example)
#   wpg            — wasm playground (wasm build + serve)
#   test/go        — shared TSV spec-runner scaffolding and the langspec gates
#   test/specfix   — the spec fixture words the corpus runners share
#   test/solardemo — standalone HTTP fixture used by API tests
#
# Each module has its own go.mod and a focused Makefile. The targets
# here fan out across the set so the whole codebase can be built,
# tested, visualised, and coverage-tracked from one place.

# Order matters for `make test`: core must build before basic, basic
# before lang, etc.
MODULES := core/go check/go parser/go basic/go pure/go pure/format/go pure/query/go host/go host/term/go praxis/go praxis/sqlite/go praxis/sdk/go lang/go cmd/go examples/go calc/go wpg test/go test/specfix test/solardemo

# The modules a release tags, each after the ones it requires: the one list
# of them. scripts/release.sh reads it from the commit it releases and
# refuses a list out of order, or a module that requires a sibling the list
# does not hold; a new published module is a word on this line. Their tests
# must pass where a consumer has the module — from a module cache, with
# nothing of the repository around it (`make test-modcache`).
PUBLISHED_MODULES := core/go parser/go check/go basic/go pure/go pure/format/go pure/query/go host/go host/term/go praxis/go praxis/sqlite/go praxis/sdk/go lang/go cmd/go

all: test

# ---- boru CLI binary ----------------------------------------------------
#
# The `boru` CLI lives in cmd/go and has its own Makefile that handles
# the LDFLAGS/version stamping and the bin/boru layout. These targets
# delegate so the binary can be built from the repo root:
#
#   make build    -> cmd/go/bin/boru
#   make install  -> $GOBIN/boru

build:
	$(MAKE) -C cmd/go build

install:
	$(MAKE) -C cmd/go install

# ---- generated syntax-combination spec ---------------------------------
#
# Regenerate the two committed spec files under test/go/specgen/:
#   syntax-matrix.tsv          — the exhaustive matrix of every boru token
#                                sequence up to length 4 over a fixed
#                                alphabet, with the canonical interpreter
#                                result (or stable error class) for each.
#   syntax-matrix-passing.tsv  — the subset of those rows that pass both
#                                pipelines (interpret + check), derived
#                                from the full matrix.
#
# They are the frozen contract their sibling syntax_matrix_test.go checks
# the interpreter and the checker against; rerun this after any
# deliberate change to the alphabet or to evaluation semantics, then
# review the diff.

spec-gen:
	cd test/go && go run ./specgen -max 4 -out ./specgen/syntax-matrix.tsv
	cd test/go && go run ./specgen -extract -in ./specgen/syntax-matrix.tsv -out ./specgen/syntax-matrix-passing.tsv
	cd test/go && go run ./specgen -frontier \
	  -passing ./specgen/syntax-matrix-passing.tsv \
	  -check-out ./specgen/syntax-matrix-fail-check.tsv \
	  -runtime-out ./specgen/syntax-matrix-fail-runtime.tsv
	cd test/go && go run ./specgen -extract -max 3 -in ./specgen/syntax-matrix.tsv -out ./specgen/syntax-matrix-len123-passing.tsv
	cd test/go && go run ./specgen -frontier -max 3 \
	  -passing ./specgen/syntax-matrix-passing.tsv \
	  -check-out ./specgen/syntax-matrix-len123-fail-check.tsv \
	  -runtime-out ./specgen/syntax-matrix-len123-fail-runtime.tsv
	cd test/go && go run ./specgen -extend5 \
	  -passing ./specgen/syntax-matrix-passing.tsv \
	  -len123 ./specgen/syntax-matrix-len123-passing.tsv \
	  -pass-out ./specgen/syntax-matrix-len5-passing.tsv \
	  -check-out ./specgen/syntax-matrix-len5-fail-check.tsv \
	  -runtime-out ./specgen/syntax-matrix-len5-fail-runtime.tsv

# spec-test runs the generated-matrix replay suite. It is gated behind the
# `specgen` build tag so it is EXCLUDED from `make test` (the matrix-replay
# tests re-execute the interpreter and checker over tens of thousands
# of rows — ~2.5 min sampled on ten cores — which is too slow for the
# normal unit run). Set SPECGEN_FULL=1 to verify every row of every file
# exhaustively (~15 min on ten cores; the daily build runs it in six
# SPECGEN_SHARD slices); the default samples the large length-5 buckets. A longer test
# timeout is supplied because the exhaustive mode exceeds the 10-min default.
spec-test:
	cd test/go && go test -count=1 -tags specgen -timeout 40m ./specgen/

# ---- per-module fan-out -------------------------------------------------

# -count=1, on every go test of every lane — here, in the modules' own
# Makefiles, in scripts/ and in the workflows: the tests are run, never
# answered from the go command's test cache. The cache knows a test by its
# binary, the environment it read and the files it opened inside its own
# module, and by nothing else. A module's spec corpus is beside the module
# here (core/spec beside core/go, lang/spec beside test/go), and the tests
# of documents, scripts and workflows read those from the root: with a
# spec row, a script or a document changed and the Go code not, a lane
# answered "ok (cached)" — by the result from before the change. CI
# restores each job's build cache, results and all, from the job's last
# run, so a job passed that way too.
# test/go/docexamples/testcache_test.go fails a lane without the flag. A
# go test typed by hand has no such guard: after an edit to a spec file, a
# script or a document, pass -count=1 there too.

# The per-module timeout is a CEILING for the slowest package on the
# slowest supported machine, not a target: test/go's langspec corpus
# lanes (differential + twin-regime + oracle + sandbox + property) now
# measure ~16-20 min on a 2-core container — 990s one run, a 1207s
# timeout the next — so 20m flapped on wall-clock variance alone. Raise
# it if a corpus lane addition pushes the slowest package within ~25%
# of the cap again; never tune a lane down to fit the cap.
test:
	@set -e; for m in $(MODULES); do \
	  echo "==> test $$m"; \
	  ( cd $$m && go test -count=1 -timeout 35m ./... ); \
	done

# ---- two lanes, shards, and CI parity -----------------------------------
#
# test/go/langspec is 22 of a 30-minute `make test`, and its gates carry
# two numbers each (test/go/langspec/lanes_test.go): a REGRESSION ceiling,
# asserted by default and what blocks, and an END STATE the DIRECTION lane
# asserts (BORU_DIRECTION_GATES=1) — red by design until the design's
# end state is reached. So:
#
#   make commit-gate             the pre-commit gate, three minutes or less
#                                on what the change touched
#   make test-modules            every module's tests except langspec and
#                                the release scripts' tests
#   make test-module M=d         one module (ONLY=root|rest splits it)
#   make test-release            the release scripts' tests
#   make test-langspec SHARD=n   one langspec shard (shards.tsv; the CI
#                                matrix runs them in parallel; each shard's
#                                gates append to BORU_GATE_SUMMARY and CI
#                                renders the table from the shards)
#   make test-direction          the direction lane, writing GATE_STATUS.md
#   make gate-status             refresh GATE_STATUS.md without asserting,
#                                and print it with the sentinel census
#   make ci-local                exactly what CI runs (scripts/ci-steps.sh)
#
# Iterating on ONE family: BORU_SPEC_FILES=callbacks.tsv restricts every
# corpus walk to the named spec files (comma-separated names or globs) —
# the gates over one file run in seconds. The corpus-wide counts are
# reported, not asserted, under the filter; every per-row verdict still
# asserts, so a regression in the family fails the filtered run.
LANGSPEC_DIR := test/go/langspec
DIRECTION_TESTS := TestCheckTypeSoundness

langspec-shard-count:
	@awk -F'\t' '!/^#/ && NF==2 {if ($$1+0 > n) n = $$1+0} END {print n+0}' $(LANGSPEC_DIR)/shards.tsv

test-modules:
	@set -e; for m in $(MODULES); do $(MAKE) --no-print-directory test-module M=$$m; done

# One module's tests. ONLY=root runs its root package alone and ONLY=rest
# every other package — the split CI uses for lang/go, whose root package
# is as long as everything else in the module together. test/go never
# includes the langspec corpus here (that is test-langspec), nor the
# release scripts' tests (test-release).
test-module:
	@test -n "$(M)" || { echo "usage: make test-module M=<dir> [ONLY=root|rest]"; exit 2; }
	@echo "==> test $(M) $(ONLY)"
	@$(if $(COVER),mkdir -p $(COVER_CI_DIR) &&) cd $(M) && case "$(ONLY)" in \
	  root) go test -count=1 -timeout 35m $(call cover_ci_flags,$(subst /,_,$(M)).root) . ;; \
	  rest) go test -count=1 -timeout 35m $(call cover_ci_flags,$(subst /,_,$(M)).rest) $$(go list ./... | grep -v "^$$(go list .)$$") ;; \
	  *) if [ "$(M)" = "test/go" ]; then go test -count=1 -timeout 35m $(call cover_ci_flags,$(subst /,_,$(M))) $$(go list ./... | grep -v -e '/langspec$$' -e '/release$$'); else go test -count=1 -timeout 35m $(call cover_ci_flags,$(subst /,_,$(M))) ./...; fi ;; \
	esac

# The release scripts' tests (test/go/release): scripts/release.sh and the
# two beside it, run on a made-up repository with the real go command and
# git, release after release — longer than every other package of test/go
# together. So they are a lane of their own, in CI and in the commit gate,
# which runs them when the scripts or the tests changed. (-count=1, as on
# every lane's go test — the note at `test` says why — is what this lane
# cannot do without: the scripts are outside the tests' module, so a
# changed script with unchanged tests was answered "(cached)".)
test-release:
	@echo "==> test-release"
	@cd test/go && go test -count=1 -timeout 35m ./release/

test-langspec:
	@test -n "$(SHARD)" || { echo "usage: make test-langspec SHARD=n   (n in 1..$$($(MAKE) -s langspec-shard-count))"; exit 2; }
	@re="^($$(awk -F'\t' -v s='$(SHARD)' '!/^#/ && $$1==s {printf "%s%s", sep, $$2; sep="|"}' $(LANGSPEC_DIR)/shards.tsv))$$"; \
	  [ "$$re" != '^()$$' ] || { echo "no tests in shard $(SHARD)"; exit 2; }; \
	  echo "==> test-langspec shard $(SHARD): $$re"; \
	  $(if $(COVER),mkdir -p $(COVER_CI_DIR) &&) cd test/go && go test -count=1 -timeout 35m $(call cover_ci_flags,test_go.langspec-$(SHARD)) ./langspec/ -run "$$re"

test-direction:
	@rm -f $(LANGSPEC_DIR)/GATE_STATUS.md
	cd test/go && BORU_DIRECTION_GATES=1 BORU_GATE_SUMMARY=$(abspath $(LANGSPEC_DIR))/GATE_STATUS.md go test -count=1 -timeout 35m ./langspec/ -run '^($(DIRECTION_TESTS))$$'

gate-status:
	@rm -f $(LANGSPEC_DIR)/GATE_STATUS.md
	@echo "==> gate-status: running the direction tests in report mode (a few minutes)"
	@cd test/go && BORU_GATE_SUMMARY=$(abspath $(LANGSPEC_DIR))/GATE_STATUS.md go test -count=1 -timeout 35m ./langspec/ -run '^($(DIRECTION_TESTS))$$' > /dev/null || true
	@sort -o $(LANGSPEC_DIR)/GATE_STATUS.md $(LANGSPEC_DIR)/GATE_STATUS.md
	@scripts/ci-steps.sh gate-table $(LANGSPEC_DIR)/GATE_STATUS.md
	@$(MAKE) --no-print-directory status-static

status-static:
	@cd test/go && go test -count=1 ./sentinelgate/ -run 'TestSentinelGate$$' -v 2>&1 | grep -E "sites|markers" | sed 's/^ *//' || true

ci-local:
	scripts/ci-steps.sh all

# The pre-commit gate: three minutes or less, on what the change touched
# (scripts/commit-gate.sh says exactly what runs). ci-local is the full
# gate, CI runs it in parallel jobs under the same three-minute ceiling.
commit-gate:
	scripts/commit-gate.sh

# test-race is the data-race gate (design/TEST-SEAMS.10.md). `make test` does
# NOT run under -race — the detector inflates CPU/alloc ~5-10x, which breaks
# the perf/alloc-ceiling tests and would make the whole suite too slow. So the
# race lane runs -race -short: -short skips the perf gates (they guard
# testing.Short()), while every concurrency test — anything spawning goroutines
# or forking a registry — runs under the detector.
#
# RACE_MODULES run their WHOLE package tree under -race, so a NEW concurrency
# test is covered automatically with no hand-maintained name list (the gap that
# let the ForkConcurrent cf.Reg race reach CI). test/go/langspec is left out:
# its corpus walks are single-threaded per row (race adds no value) and time
# out under the detector.
RACE_MODULES := core/go check/go parser/go basic/go pure/go pure/format/go pure/query/go host/go host/term/go praxis/go praxis/sqlite/go praxis/sdk/go lang/go
test-race:
	@set -e; for m in $(RACE_MODULES); do \
	  echo "==> test-race $$m"; \
	  ( cd $$m && go test -count=1 -race -short -timeout 25m ./... ); \
	done

# The kernel's modules on 32-bit platforms (design/CLI-BASE-LAYER.0.md §8):
# each one's tests compile for linux/386 and linux/arm (go vet compiles
# them), and run as linux/386 binaries, which an amd64 Linux host runs as
# they are. A program answers the same on every platform, and an int of 32
# bits is where it would not: a count, an index or a size past 2^31. The
# two architectures vet side by side, then the tests run. praxis/sdk/go,
# and lang/go with it, joins once its dependencies build for 32 bits:
# voxgig/udk, behind the API words, reaches voxgig/struct's clamp, which
# does not.
KERNEL_32_MODULES := core/go parser/go check/go basic/go pure/go pure/format/go pure/query/go host/go host/term/go praxis/go praxis/sqlite/go calc/go
test-32bit:
	@set -e; for m in $(KERNEL_32_MODULES); do \
	  echo "==> test-32bit $$m"; \
	  ( cd $$m && GOOS=linux GOARCH=386 go vet -copylocks=false ./... ) & p386=$$!; \
	  ( cd $$m && GOOS=linux GOARCH=arm go vet -copylocks=false ./... ) & parm=$$!; \
	  wait $$p386; wait $$parm; \
	  ( cd $$m && GOOS=linux GOARCH=386 go test -count=1 -timeout 10m ./... ); \
	done

# vet and lint run in every module in parallel (scripts/each-module.sh;
# JOBS=1 for the sequential form): golangci-lint over the thirteen modules
# took 127 s in sequence on CI, under 10 s four at a time with a warm cache.
# golangci-lint takes a lock per user unless --allow-parallel-runners: a
# second copy exits ("parallel golangci-lint is running"), so without the
# flag every module but one failed the parallel pass and each-module.sh's
# retry relinted them one at a time — the "parallel" lint was sequential.
#
# vet runs WITHOUT copylocks: core.Value carries a zero-size noCopy marker,
# so copylocks reports every by-value copy of a Value. Those copies are the
# no-copy ratchet's to count (vet-copies below), and so is a copy of any
# other lock; .golangci.yml turns govet's copylocks off to match.
JOBS ?= $(shell nproc 2>/dev/null || echo 4)
vet:
	@scripts/each-module.sh -j $(JOBS) go vet -copylocks=false ./...

# The no-copy ratchet (design/VALUE-NO-COPY.0.md, phase 0): per go.work
# module, the non-test copies of a core.Value that copylocks reports and the
# bulk copies of a []core.Value (copy, variadic append) that
# tools/vetcopies's bulkcopy analyzer reports, each held to its ceiling in
# tools/vetcopies/ceilings.tsv. UPDATE=1 lowers the ceilings to the current
# counts; nothing raises one but a hand edit naming its exceptions row.
.PHONY: vet-copies
vet-copies:
	@scripts/vet-copies.sh

# The purity gate (design/CLI-BASE-LAYER.0.md §3.3; ADR-017): every module
# under pure/ computes and changes nothing. First the gate's own tests,
# whose fixtures hold each refusal and whose scan of core/go holds its list
# of the kernel's refused names complete; then the gate over pure/ —
# requirements, imports, the import closure on four platforms with cgo on,
# and the calls analyser run as go vet's vet tool; then the tier programs
# and the tier examples (test/go/tiergate), built with cgo on, which must
# come out static.
.PHONY: purity-gate
purity-gate:
	cd tools/puritygate && go test -count=1 ./...
	cd tools/puritygate && go run . -root ../..
	cd test/go && go test -count=1 ./tiergate/

fmt:
	@set -e; for m in $(MODULES); do \
	  echo "==> fmt $$m"; \
	  ( cd $$m && gofmt -w . ); \
	done

# fmt-docs applies `boru fmt` to the user-facing docs whose ```boru fenced
# blocks are pinned fmt-clean by test/go/docexamples (DOC_FILES mirrors
# its docFiles list). `boru fmt` rewrites only the fences and
# <!-- borufmt --> regions, leaving the prose untouched — run this when
# the fmt-clean gate flags a drifted block, or after editing examples.
DOC_FILES := README.md REFERENCE.md TUTORIAL.md HOWTO.md EXPLANATION.md
fmt-docs:
	@echo "==> fmt-docs $(DOC_FILES)"
	@cd cmd/go && go run ./boru fmt $(addprefix ../../,$(DOC_FILES))

lint:
	@scripts/each-module.sh -j $(JOBS) golangci-lint run --allow-parallel-runners ./...

# brand-audit — inventory every place the product name is baked in, split
# by what breaks if it changes underneath existing data (design/WIRE-IDENTITY.0.md).
# A report, not a gate; the hard gates are the golden fixtures and identifier
# test in cmd/go/internal/wire.
brand-audit:
	@./scripts/brand-audit.sh

# test-modcache — the published modules' tests, from a module cache: each
# module's zip built for HEAD, served by a file:// proxy, tested from a
# scratch module (scripts/test-modcache.sh is the definition, and says why).
#   make test-modcache                      every published module
#   make test-modcache M="core/go basic/go" these
test-modcache:
	@scripts/test-modcache.sh $(if $(M),-m "$(M)")

# tiers — the tier examples (examples/go) and the published libraries on
# every platform boru supports: the examples' tests, each example built for
# each platform, and every library compiled for each platform it builds for
# (scripts/tiers.sh is the definition, and names the platforms and what
# does not build where).
#   make tiers                    every group
#   make tiers G="native other"   these groups
.PHONY: tiers
tiers:
	@scripts/tiers.sh $(G)

# vuln — the vulnerability gate: govulncheck over every module, each on its
# own go.mod. A module that reaches a known vulnerability in a dependency
# fails; one reached in the standard library is listed (its fix is the Go
# release a binary is built with). scripts/vuln.sh is the definition.
vuln:
	@scripts/vuln.sh

# tidy — every module's go.mod and go.sum as `go mod tidy` writes them,
# each module on its own go.mod and after the modules it requires. It is
# what a dependency update that left a module behind needs: run it on the
# update's branch. updates-check is the check, and CI's `updates` step: the
# same tidiness, and the update bot's configuration against go.work.
# scripts/updates.sh is the definition.
tidy:
	@scripts/updates.sh tidy

updates-check:
	@scripts/updates.sh bot-check
	@scripts/updates.sh tidy-check

# ---- performance baseline ----------------------------------------------
#
# Run the performance-baseline benchmark suites: kernel primitives, the
# tape and flat-program recording (core/go), parser shapes (parser/go),
# dispatch shapes + word families + check cost (lang/go). Compare
# before/after an engine change with benchstat:
#
#   make bench > after.txt     # (and once on the base commit > before.txt)
#   benchstat before.txt after.txt
#
# BENCH_TIME tunes -benchtime (default 1s per benchmark). The
# deterministic regression *gates* (allocation ceilings) run in the
# normal `make test`, in lang/go.
BENCH_TIME ?= 1s

# ---- performance register (bench/register/README.md) -------------------
# Records, never gates: runs the suites, derives the host id, and APPENDS
# to bench/register/{hosts,measurements}.jsonl. The rows are committed —
# a stage's before/after pair is part of its deliverable.
.PHONY: bench-register
bench-register:
	@BORU=$(CURDIR)/cmd/go/bin/boru bench/register/run.sh $(BENCH_TIME)

bench:
	@echo "==> bench core/go (kernel primitives, tape, flat-program recording)"
	cd core/go && go test -run '^$$' -bench 'BenchmarkKernel|BenchmarkTape|BenchmarkFlatProgramRecording' -benchmem -benchtime $(BENCH_TIME) .
	@echo "==> bench parser/go (parse shapes)"
	cd parser/go && go test -run '^$$' -bench 'BenchmarkParse' -benchmem -benchtime $(BENCH_TIME) .
	@echo "==> bench lang/go (dispatch, exec, words, check)"
	cd lang/go && go test -run '^$$' -bench 'BenchmarkInterpBaseline|BenchmarkParens|BenchmarkPerf' -benchmem -benchtime $(BENCH_TIME) .

# ---- TypeScript engine port (eng/ts) -----------------------------------
#
# @boru-lang/eng mirrors the Go kernel and must stay row-for-row green on
# the SAME eng/spec/*.tsv corpus as the Go engspec runner. Runs the
# typechecker then the node:test suite (Node >= 24, type-stripping).
# The line-coverage threshold is the TS half of the standalone-parity
# ratchet (design/ENG-COVERAGE-PARITY.0.md; Go statements ≡ TS lines,
# both measured by the engine's OWN suite): raise TS_GATE_LINES as
# coverage grows towards the 100% target; never lower it.
#
# The denominator is SOURCE ONLY. node:test instruments every file it loads,
# which includes the *.test.ts files themselves; counting those made the gate
# measure its own test code. That is not the Go metric — `go test -coverpkg`
# never counts _test.go statements — so the parity equivalence (Go statements
# ≡ TS lines) only holds with the exclusion below.
#
# RE-BASED 97 -> 96 when the exclusion landed, for the same reason the
# kernel's standalone floor re-based at the four-piece cut: the measurement UNIVERSE
# changed, so the old number is not comparable. Measured both ways on the same
# commit: 97.06% with test files counted (which is what let the 97 floor pass),
# 96.80% source-only. The floor tracks the source-only figure from here and
# ratchets up as before — never down.
# RE-BASED 96 -> 97 when --test-coverage-include landed, and this one was a
# CORRECTNESS fix, not just a denominator change. @boru-lang/core (and now
# @boru-lang/parser) are `file:` dependencies, which npm installs as symlinks;
# node resolves through the symlink to the real path, so node:test was
# instrumenting core/ts's and parser/ts's sources and folding them into eng's
# figure. That is precisely the cross-suite coverage the standalone gates exist
# to forbid — the TS analogue of measuring core/go's statements from another
# module's suite. --test-coverage-include='src/**' scopes the gate to eng/ts's OWN
# source, the same universe `go test -coverpkg` gives the Go half.
#
# Measured both ways on the same commit: 90.00% with the symlinked deps folded
# in, 97.25% eng-only. The floor tracks the eng-only figure from here.
#
# UNIVERSE CHANGED, floor unchanged, when the compiled lane left (2026-11-27,
# design/COMPILER-LANE-REMOVAL.0.md §4). The engine has one execution path,
# the interpreter: emit.ts, lower.ts, bytecode.ts, vm.ts and compile.ts are
# gone. They were 1322 of the package's source lines and almost all covered,
# so the figure is now over what remains, the check piece and the corpus
# fixtures. Measured across the removal: 97.22% before, 96.19% with the
# five files deleted and nothing else done, 97.27% once the one arm that had
# lost its only test was pinned and the fixture arms the corpus never reaches
# were probed. 97 held, so there was no re-base.
TS_GATE_LINES ?= 97
test-ts:
	@echo "==> typecheck eng/ts"
	cd eng/ts && npx tsc
	@echo "==> test eng/ts (source line-coverage floor $(TS_GATE_LINES)%)"
	cd eng/ts && node --test --experimental-strip-types --no-warnings \
	  --experimental-test-coverage --test-coverage-lines=$(TS_GATE_LINES) \
	  --test-coverage-exclude='**/*.test.ts' \
	  --test-coverage-include='src/**' \
	  'src/**/*.test.ts'

# ---- TypeScript interpreter core (core/ts) -----------------------------
#
# @boru-lang/core is the TS twin of the core/go module — values, types,
# signatures, matching, the registry, and the step loop, with NO check pass,
# NO compiler, NO parser and no dependencies at all (core/go at least needs
# apd; the TS core needs nothing). It is the fourth gate in the standalone
# set, the direct counterpart of `make cover-gate-core`:
#
#   cover-gate-core    core/go by its own suite   floor 100
#   test-ts-core       core/ts by its own suite   floor $(TS_CORE_GATE_LINES)
#
# Same source-only denominator as test-ts, and the same ratchet discipline:
# raise the floor in the change that raises coverage, never lower it.
#
# The no-upward-imports rule (core/go/CLAUDE.md) is what makes this gate
# meaningful, and it is STRUCTURALLY enforced here rather than by convention:
# core/ts has no dependency on @boru-lang/eng, so a core file that reached
# for the check pass would fail to resolve. The check piece reaches core only
# through the seam table core owns — AnalysisImpl (analysis-hooks.ts) — with
# NAMED inactive defaults pinned by a core-side test, exactly as core/go
# requires. core/ts owns a second seam table, EmitRecorder (emit-recorder.ts),
# with its own pinned inactive default: eng/ts's compiled lane implemented it
# until that lane was removed on 2026-11-27, and nothing outside core/ts's own
# tests installs a recorder now.
# Floor 62, RE-BASED DOWN from the stage-1 71 — read the reason before
# treating this as a regression, because it is the opposite of one.
#
# node:test only instruments files a test actually loads. At stage 1 the suite
# loaded seven of core/ts's seventeen files (the seam tables, canon, type,
# signature and their dependencies), so 71.76% was 71.76% *of those seven*.
# The core/spec corpus loads the whole package — engine, match, resolve, make,
# sugar, coretype, check-state — and those arrive largely uncovered, so the
# honest figure over the FULL core surface is 62.06%.
#
# Same re-base as the kernel's standalone floor at the four-piece cut and TS_GATE_LINES at
# the source-only correction: the measurement universe changed, so the old
# number is not comparable to the new one. Nothing became less tested — the
# denominator got honest. From here the ratchet only rises, and the corpus is
# the instrument: rows added to core/spec lift both engines at once.
#
# Current per-file, worst first: engine 68, match 85, resolve 96, value 96,
# registry 97, coretype 94, canon 99 — the corpus is what moved them, and
# rows added to core/spec lift both engines at once.
TS_CORE_GATE_LINES ?= 99
test-ts-core:
	@echo "==> typecheck core/ts"
	cd core/ts && npx tsc
	@echo "==> test core/ts (source line-coverage floor $(TS_CORE_GATE_LINES)%)"
	cd core/ts && node --test --experimental-strip-types --no-warnings \
	  --experimental-test-coverage --test-coverage-lines=$(TS_CORE_GATE_LINES) \
	  --test-coverage-exclude='**/*.test.ts' \
	  --test-coverage-include='src/**' \
	  'src/**/*.test.ts'

# ---- TypeScript parser (parser/ts) -------------------------------------
#
# @boru-lang/parser is the TS twin of the parser/go module — source text to
# Value[], the front end and nothing else. Cut out of eng/ts/src/parser so the
# TS side mirrors the Go module graph: a leaf over @boru-lang/core that the
# engine depends on, rather than a directory inside the engine.
#
# It is the fifth gate in the standalone set:
#
#   cover-gate-parser  parser/go by its own suite   floor 100
#   test-ts-parser     parser/ts by its own suite   floor $(TS_PARSER_GATE_LINES)
#
# Same source-only, own-module denominator as the other two, and the same
# ratchet discipline: raise the floor in the change that raises coverage,
# never lower it. parser/go's gate has sat at 100 since the module was cut
# (parser/go/CLAUDE.md: a leaf over core has no other suite that could be
# covering it), and on 2026-08-08 parser/ts reached it too — the two halves
# of the module are now gated identically.
TS_PARSER_GATE_LINES ?= 100
TS_PARSER_GATE_BRANCHES ?= 100
TS_PARSER_GATE_FUNCTIONS ?= 100
test-ts-parser:
	@echo "==> typecheck parser/ts"
	cd parser/ts && npm run typecheck
	@echo "==> test parser/ts (source coverage: lines $(TS_PARSER_GATE_LINES)%, branches $(TS_PARSER_GATE_BRANCHES)%, functions $(TS_PARSER_GATE_FUNCTIONS)%)"
	cd parser/ts && node --test --experimental-strip-types --no-warnings \
	  --experimental-test-coverage --test-coverage-lines=$(TS_PARSER_GATE_LINES) \
	  --test-coverage-branches=$(TS_PARSER_GATE_BRANCHES) \
	  --test-coverage-functions=$(TS_PARSER_GATE_FUNCTIONS) \
	  --test-coverage-exclude='**/*.test.ts' \
	  --test-coverage-exclude='src/streamdump.ts' \
	  --test-coverage-include='src/**' \
	  'src/**/*.test.ts'

# ---- TypeScript base layer (basic/ts) ----------------------------------
#
# @boru-lang/basic is the TS twin of the basic/go module. It is the sixth
# gate in the standalone set:
#
#   cover-gate-core    core/go by its own suite     floor 100
#   test-ts-core       core/ts by its own suite     floor $(TS_CORE_GATE_LINES)
#   cover-gate-parser  parser/go by its own suite   floor 100
#   test-ts-parser     parser/ts by its own suite   floor $(TS_PARSER_GATE_LINES)
#   cover-gate         basic/go via the merged gate floor 100
#   test-ts-basic      basic/ts by its own suite    floor $(TS_BASIC_GATE_LINES)
#
# The floor starts at 100 rather than on a ratchet, and can: the module is
# being built increment by increment against basic/spec, so every line that
# exists is a line the shared corpus already reaches. It is a ratchet in
# the other direction — the floor holds while the SURFACE grows, so a new
# word cannot land without corpus rows that exercise it.
TS_BASIC_GATE_LINES ?= 100
test-ts-basic:
	@echo "==> typecheck basic/ts"
	cd basic/ts && npx tsc
	@echo "==> test basic/ts (source line-coverage floor $(TS_BASIC_GATE_LINES)%)"
	cd basic/ts && node --test --experimental-strip-types --no-warnings \
	  --experimental-test-coverage --test-coverage-lines=$(TS_BASIC_GATE_LINES) \
	  --test-coverage-exclude='**/*.test.ts' \
	  --test-coverage-include='src/**' \
	  'src/**/*.test.ts'

# ---- cross-engine differential -----------------------------------------
#
# Run the shared corpus (eng/spec value mode + eng/spec/check check mode)
# through BOTH the Go kernel and the TS engine and diff the two result streams
# row-by-row. This target drives the Go half (it execs the TS dumper
# eng/ts/src/crossdump.ts); the TS half is the mirror (eng/ts/src/crossdiff.test.ts
# execs the Go dumper) and runs under `make test-ts`. Reports agreements,
# error-code differences, and functionality gaps; hard-fails only on a true
# divergence (both engines produce a value but the values differ). Requires `node`.
crossdiff:
	@echo "==> cross-engine differential (Go kernel vs TS engine; value + check)"
	cd test/go && go test -count=1 ./engspec/ -run TestCrossEngineDifferential -v

# ---- parser-level cross-engine differential -----------------------------
#
# The PARSER twins, diffed row-for-row over eng/spec. Both dumpers have
# existed since the TS port — parser/go/streamdump_test.go and
# parser/ts/src/streamdump.ts, each emitting `<file>:<line> OK|ERR <render>`
# — and NOTHING ever ran the comparison. With STREAMDUMP_FILE unset the Go
# side dumps to a temp dir and discards it, so the corpus only proved every
# row parses.
#
# That gap is not covered by `crossdiff` above: it compares the two ENGINES
# and hard-fails only when both produce a value and the values differ, so a
# parser-level render difference that still evaluates alike is invisible to
# it. Three real defects were living in that blind spot — a disjunction
# rendering as the literal '[object Object]', the None type literal
# rendering as the none value, and every type literal rendering by full path
# instead of leaf name (design/legacy/TS-PARITY-AUDIT.0.ignore).
#
# parser/spec is the curated contract; this is the breadth sweep over the
# 1765 rows of eng/spec that the contract does not enumerate.
parser-crossdiff:
	@echo "==> parser differential (parser/go vs parser/ts over eng/spec)"
	@mkdir -p "$(abspath $(COVER_DIR))"
	@cd parser/go && STREAMDUMP_FILE="$(abspath $(COVER_DIR))/go-streams.tsv" \
	  go test -count=1 -run TestStreamDump >/dev/null
	@cd parser/ts && npm run --silent streamdump \
	  > "$(abspath $(COVER_DIR))/ts-streams.tsv"
	@diff -u "$(abspath $(COVER_DIR))/go-streams.tsv" "$(abspath $(COVER_DIR))/ts-streams.tsv" \
	  && echo "==> parser-crossdiff: IDENTICAL ($$(wc -l < "$(abspath $(COVER_DIR))/go-streams.tsv") rows)" \
	  || { echo "==> parser-crossdiff FAILED: the parser twins disagree (see the diff above)"; exit 1; }

# A tarball-level check, not another source-tree test: package both TS leaves,
# install them in a clean temporary consumer, and import with plain Node. Node
# refuses to strip TypeScript inside node_modules, so this proves the shipped
# entry points are built JavaScript and the parser's grammar asset is present.
test-ts-parser-package:
	@echo "==> clean-install parser/ts package smoke"
	node scripts/parser-package-smoke.mjs

# One named gate for the complete parser twin contract. CI installs the TS
# dependencies first, then runs both standalone 100% coverage gates plus the
# independent broad differential over eng/spec. The legs run as recipe
# lines, not prerequisites, so they stay SEQUENTIAL under `make -j`: three
# of them delete and rebuild core/ts/dist while the others import it, and
# running them concurrently races the rmSync/tsc rebuild against a test
# process mid-import.
parser-parity:
	$(MAKE) cover-gate-parser
	$(MAKE) test-ts-parser
	$(MAKE) test-ts-parser-package
	$(MAKE) parser-crossdiff

# ---- property fuzz -------------------------------------------------------
#
# TestPropertyRobustness generates random programs over the spec alphabet
# and asserts the interpreter never fails internally on one (no panic, no
# internal_error). Its default run is lean and deterministic; this cranks
# the seed and iteration budget (override on the command line).
#   make fuzz                            # the cranked default below
#   make fuzz FUZZ_SEEDS=40 FUZZ_ITERS=20000
FUZZ_SEEDS ?= 20
FUZZ_ITERS ?= 5000
fuzz:
	@echo "==> property fuzz ($(FUZZ_SEEDS) seeds x $(FUZZ_ITERS) iters)"
	cd test/go && BORU_FUZZ_SEEDS=$(FUZZ_SEEDS) BORU_FUZZ_ITERS=$(FUZZ_ITERS) \
	  go test -count=1 ./langspec/ -run 'TestPropertyRobustness' -timeout 60m -v
	@echo "==> property fuzz: PASSED"

# fuzz-daily — the daily build's fuzz run, locally: both property fuzzers at
# 20 seeds x 5000 programs and the survival lane at 20 seeds x 50,
# from today's seed base, the findings and the report in fuzz-out/
# (scripts/fuzz-daily.sh; AGENTS.md "Daily fuzz findings" says how to act
# on one). BORU_FUZZ_SEED_BASE=<base> replays a day; BORU_FUZZ_SEEDS,
# BORU_FUZZ_ITERS and BORU_SURVIVAL_ITERS change the budget.
.PHONY: fuzz-daily
fuzz-daily:
	@scripts/fuzz-daily.sh fuzz-out

clean:
	@set -e; for m in $(MODULES); do \
	  echo "==> clean $$m"; \
	  ( cd $$m && go clean -testcache ); \
	done
	rm -rf $(VIZ_DIR) $(COVER_DIR)

# ---- publishing --------------------------------------------------------
#
# The release is `make release` (scripts/release.sh; RELEASING.md is the
# guide): every module of PUBLISHED_MODULES, in that order, at the next
# patch after its last tag (RELEASE_VERSIONS names another). For each it
# makes a commit on top of the commit released — the sibling `replace`
# lines dropped, each sibling required at the version this release gives
# it, `go mod tidy` — and tags it <module>/vX.Y.Z; the `release` branch
# moves to the last of them; main takes them as history and keeps its own
# files. All of it is built in a scratch repository and checked there
# (scripts/release-verify.sh, from outside the repository as a user is:
# the CLI installed from its tag; every module fetched at its tag, with
# its LICENSE, and built by a module that requires it alone; examples/go
# built and run on the modules as published), and only then pushed, in
# one atomic push. The run also says what changed in each module's API
# since the release before — a report, which stops nothing (RELEASING.md,
# "What changed in the API").
#
#   make release                the release, from HEAD, after `make test`
#   DRY_RUN=1 make release      all of it but the push
#   make release-rehearsal      the release of HEAD, push included, to a
#                               scratch remote on this machine — what CI
#                               runs on every pull request
#
# The Release workflow (.github/workflows/release.yml) is how a release is
# cut: it runs the same script on a commit CI and the daily build passed.
# After the push it runs the check once more, on what GitHub serves, and
# asks the public proxy and the checksum database for every module
# (RELEASE_PUBLIC=1 scripts/release-verify.sh).
#
# There is one way to publish. (Each of basic/go, lang/go and cmd/go once
# had a `publish` target of its own. It pinned the module on main, left its
# `replace` lines in — `go install` refuses a command tagged that way —
# and pushed a tag as soon as it was made.)
#
# After a release:
#   go install github.com/boru-lang/boru/cmd/go/boru@latest     # the boru CLI
#   go get     github.com/boru-lang/boru/host/go@latest         # a library, by its module path

publish:
	@echo "make publish: the release is 'make release' (scripts/release.sh; RELEASING.md)"; exit 2

release:
	@scripts/release.sh

release-rehearsal:
	@scripts/release-rehearsal.sh

# Show recent tags for every published module (newest first).
tags:
	@for m in $(PUBLISHED_MODULES); do \
	  echo "==> $$m"; git tag -l "$$m/v*" --sort=-version:refname | head; \
	done

# ---- coverage ----------------------------------------------------------
#
# Per-module coverage profiles land in $(COVER_DIR)/<module>.out. The
# `cover` target prints each module's totals plus an aggregate. The HTML
# variants render one report per module under $(COVER_DIR)/html/.

COVER_DIR := coverage

# cover-gate enforces ADR-008: 100% Go unit coverage of all reachable
# statements, at all times. Every module's tests run with -coverpkg
# spanning the whole repo (so a statement counts as covered when ANY
# suite reaches it — lang's tests legitimately cover core, the spec corpus
# covers both), the per-module profiles are merged block-by-block by
# test/go/covergate, and the gate fails below GATE_FLOOR. The sole
# exclusions are provably-unreachable defensive guards, each marked with a
# //covergate:allow <reason> comment on its opening line (covergate reads
# them from source via -root); the gate fails if such a guard becomes
# covered (graduate it) or its pragma goes stale. Seam conventions for
# reaching the hard edges are in design/TEST-SEAMS.10.md; the exclusion
# policy is in design/COVERAGE-ALLOWLIST.10.md and ADR-008.
#
# The per-module runs carry an explicit -timeout because coverage
# instrumentation slows the corpus suites well past go test's 10m default —
# `make test` already passes 20m for the same reason, and without it here the
# gate fails at the MODULE step (not the threshold check) on a loaded machine,
# which reads as a coverage failure and is not one.
#
# The gate runs in SMALLER STEPS, individually addressable for iteration:
#
#   make cover-profile             profile every module (the slow loop)
#   make cover-profile m=core/go   refresh ONE module's .xout profile
#   make cover-check               analysis only, over the .xout files
#                                  already in $(COVER_DIR) (fast)
#   make cover-gate                full re-profile + check — the
#                                  authoritative ADR-008 gate
#
# After a change confined to one module's tests, `make cover-profile
# m=<module> cover-check` re-verifies in that module's time instead of the
# whole loop. CAVEAT: cover-check merges the current modules' profiles on disk, so
# mixing vintages is only sound while the measured files' line numbers are
# unchanged since the older profiles were written (coverage blocks are
# keyed by position); after edits to covered source, re-profile every
# module whose suites reach it — when in doubt, run the full cover-gate.
GATE_FLOOR ?= 100
GATE_PKGS := github.com/boru-lang/boru/...
COVER_MODS = $(if $(m),$(m),$(MODULES))
# cover-profile is TOLERANT and CACHED. Tolerant: a red module no longer
# aborts the loop — every module is profiled, the failures are listed at
# the end, and the exit is non-zero, so one red suite does not hide the
# coverage verdict of the others. Cached: a module whose sources
# and in-repo dependencies are unchanged since its last successful profile
# (scripts/cover-key.sh, a digest over the dependency closure's tracked
# blobs plus any working-tree edits) reuses its .xout; COVER_FRESH=1
# re-profiles everything. The saving lands on documentation-only and
# leaf-module changes — a change in core/go still re-profiles every module
# above it, which is inherent.
cover-profile:
	@mkdir -p $(COVER_DIR)
	@for f in $(COVER_DIR)/*.xout; do [ -e "$$f" ] || continue; \
	  case " $(foreach m,$(MODULES),$(subst /,_,$(m)).xout) " in *" $$(basename $$f) "*) ;; \
	  *) echo "==> cover-profile: dropping $$f — its module is no longer in MODULES"; rm -f "$$f" "$$f.key" "$$f.log";; esac; done
	@t0=$$(date +%s); n=0; total=$$(echo "$(COVER_MODS)" | wc -w); failed=""; \
	for m in $(COVER_MODS); do \
	  n=$$((n + 1)); tm=$$(date +%s); \
	  out="$(abspath $(COVER_DIR))/$$(echo $$m | tr '/' '_').xout"; \
	  key=$$(scripts/cover-key.sh $$m); \
	  if [ -z "$(COVER_FRESH)" ] && [ -s "$$out" ] && [ "$$(cat $$out.key 2>/dev/null)" = "$$key" ]; then \
	    echo "==> cover-profile $$m [$$n/$$total] CACHED (sources and dependencies unchanged since the last profile; COVER_FRESH=1 to redo)"; \
	    continue; \
	  fi; \
	  echo "==> cover-profile $$m [$$n/$$total, $$((100 * (n - 1) / total))% done, $$((tm - t0))s elapsed]"; \
	  rm -f "$$out.key"; \
	  if ( cd $$m && go test -count=1 -timeout 45m -coverpkg="$(GATE_PKGS)" -coverprofile=$$out ./... > "$$out.log" 2>&1 ); then \
	    echo "$$key" > "$$out.key"; \
	  else \
	    echo "==> cover-profile $$m FAILED — last lines of $$out.log:"; tail -40 "$$out.log"; failed="$$failed $$m"; \
	  fi; \
	  te=$$(date +%s); \
	  echo "    $$m profiled in $$((te - tm))s [$$((100 * n / total))% done, $$((te - t0))s elapsed]"; \
	done; \
	if [ -n "$$failed" ]; then echo "==> cover-profile: FAILED modules:$$failed (every module was profiled; their .xout files are the failed runs')"; exit 1; fi

# The profiles the merged check reads: one per CURRENT module, those that
# exist. A profile a retired module left behind (compiler_go.xout and
# eng_go.xout after the compiled lane's removal) names sources the tree no
# longer has and would abort covergate, so it is neither read here nor
# kept by cover-profile.
COVER_XOUTS = $(wildcard $(foreach m,$(MODULES),$(COVER_DIR)/$(subst /,_,$(m)).xout))

cover-check:
	@echo "==> [cover-check] START — analysing the current modules' profiles in $(abspath $(COVER_DIR)) against floor $(GATE_FLOOR)%"
	@[ -n "$(COVER_XOUTS)" ] || { echo "==> [cover-check] no profile for any current module in $(COVER_DIR) — run make cover-profile first"; exit 1; }
	@cd test/go && go run ./covergate -threshold $(GATE_FLOOR) -root $(CURDIR) $(abspath $(COVER_XOUTS)) \
	  || { echo "==> [cover-check] FAILED — below the $(GATE_FLOOR)% floor (see the uncovered blocks named above)"; exit 1; }
	@echo "==> [cover-check] PASS"

# COVER=1 makes CI's test jobs the merged gate's profile run: test-module and
# test-langspec add cover-profile's flags and write one profile per call to
# $(COVER_CI_DIR) — <module>[.root|.rest].xout, test_go.langspec-<n>.xout —
# and cover-check-ci merges whatever profiles are there. Together the jobs
# run every test cover-profile runs (the langspec shards partition the
# corpus: TestLangspecShardsPartition), so the verdict is the merged gate's,
# on every pull request. A profile that never arrives can only LOWER the
# merged coverage, so a lost job fails the check; it cannot pass it.
.PHONY: cover-check-ci
COVER_CI_DIR = $(abspath $(COVER_DIR))/ci
cover_ci_flags = $(if $(COVER),-coverpkg=$(GATE_PKGS) -coverprofile=$(COVER_CI_DIR)/$(1).xout)
cover-check-ci:
	@ls $(COVER_CI_DIR)/*.xout > /dev/null 2>&1 || { echo "==> [cover-check-ci] no profiles in $(COVER_CI_DIR)"; exit 1; }
	@echo "==> [cover-check-ci] merging $$(ls $(COVER_CI_DIR)/*.xout | wc -l | tr -d ' ') profiles against floor $(GATE_FLOOR)%"
	@cd test/go && go run ./covergate -threshold $(GATE_FLOOR) -root $(CURDIR) $(COVER_CI_DIR)/*.xout \
	  || { echo "==> [cover-check-ci] FAILED — below the $(GATE_FLOOR)% floor (see the uncovered blocks named above)"; exit 1; }
	@echo "==> [cover-check-ci] PASS"

# cover-gate announces each STAGE's start and finish on its own line, so a
# CI log or a scrollback tells you which stage you are in — and, on a
# failure, which stage failed — without reading the interleaved per-module
# chatter. The stages are the same two addressable targets documented
# above; naming them here is presentation, not a second mechanism.
cover-gate:
	@echo "==> [cover-gate] START — 2 stages: profile, then check (floor $(GATE_FLOOR)%)"
	@t0=$$(date +%s); \
	  echo "==> [cover-gate] stage 1/2: cover-profile ($(words $(MODULES)) modules)"; \
	  red=0; $(MAKE) --no-print-directory cover-profile \
	    || { echo "==> [cover-gate] stage 1/2 (cover-profile) had a RED module after $$(($$(date +%s) - t0))s — running the check anyway, then failing"; red=1; }; \
	  echo "==> [cover-gate] stage 1/2 cover-profile DONE in $$(($$(date +%s) - t0))s"; \
	  t1=$$(date +%s); \
	  echo "==> [cover-gate] stage 2/2: cover-check"; \
	  $(MAKE) --no-print-directory cover-check \
	    || { echo "==> [cover-gate] FAILED at stage 2/2 (cover-check) after $$(($$(date +%s) - t1))s"; exit 1; }; \
	  echo "==> [cover-gate] stage 2/2 cover-check DONE in $$(($$(date +%s) - t1))s"; \
	  [ "$$red" = 0 ] || { echo "==> [cover-gate] FAILED: a module's suite was red (see stage 1/2)"; exit 1; }; \
	  echo "==> [cover-gate] ALL STAGES PASSED in $$(($$(date +%s) - t0))s"

# cover-gate-core — the CORE kernel's own gate (design/legacy/ENG-FOUR-PIECE.0.ignore
# Stage 5): core/go profiled by ITS OWN suite alone. The floor is a
# RATCHET towards 100%: raise it as core-standalone coverage grows;
# never lower it. The profile uses the .engout extension so the merged
# gate's cover-check (which reads the current modules' .xout profiles) never merges a
# stale standalone profile — the two gates run on different schedules,
# and a stale profile carrying old line addresses would poison the merged
# view with phantom uncovered blocks after any source edit.
CORE_GATE_FLOOR ?= 100
cover-gate-core:
	@mkdir -p $(COVER_DIR)
	@rm -f $(COVER_DIR)/core_standalone.engout
	@echo "==> [cover-gate-core] START — stage 1/2: profile core/go by its own suite (floor $(CORE_GATE_FLOOR)%)"
	@t0=$$(date +%s); ( cd core/go && go test -count=1 -timeout 25m \
	  -coverpkg=github.com/boru-lang/boru/core/go/... \
	  -coverprofile=$(abspath $(COVER_DIR))/core_standalone.engout ./... > $(abspath $(COVER_DIR))/core_standalone.log 2>&1 ) \
	  || { echo "==> [cover-gate-core] FAILED at stage 1/2 (test run):"; tail -30 $(abspath $(COVER_DIR))/core_standalone.log; exit 1; }; \
	  echo "==> [cover-gate-core] stage 1/2 profile DONE in $$(($$(date +%s) - t0))s"
	@echo "==> [cover-gate-core] stage 2/2: check against floor $(CORE_GATE_FLOOR)%"
	@cd test/go && go run ./covergate -threshold $(CORE_GATE_FLOOR) -root $(CURDIR) $(abspath $(COVER_DIR))/core_standalone.engout \
	  || { echo "==> [cover-gate-core] FAILED at stage 2/2 — below the $(CORE_GATE_FLOOR)% floor"; exit 1; }
	@echo "==> [cover-gate-core] ALL STAGES PASSED (floor $(CORE_GATE_FLOOR)%)"

# cover-gate-check — the standalone gate for the check pass
# (design/legacy/ENG-FOUR-PIECE.0.ignore Stage 6), the twin of
# cover-gate-core: the module profiled by ITS OWN suite alone. The floor
# is a RATCHET toward 100 — raise it in the same change that raises
# coverage, never lower it. The merged repo-wide ADR-008 gate (make
# cover-gate) stays the 100% contract; this measures how much the piece
# proves on its own.
#
# CHECK_GATE_FLOOR was RE-BASED at the 2026-08-08 carrier-lattice move
# (ADR-013's third amendment), on exactly the precedent the kernel's
# standalone floor set at the Stage 4 cut: the measurement universe changed, so the
# pre-move floor is not comparable to the post-move one.
#
# What happened is worth spelling out, because the number went DOWN and
# that normally means a regression. It does not here. 492 statements left
# check for core (the join lattice, the body runners, guard narrowing,
# the carrier constructors, dead-overload detection), and their tests
# went with them — a MOVE, not a copy, so the merged ADR-008 gate is
# unaffected and not one covered statement was lost. But those 492 were
# better covered by check's own suite than check's average (377/492 =
# 77%, against 56% overall), so removing them lowered the RATIO:
#
#     before   1499/2672 = 56.1%
#     after    1122/2180 = 51.5%     (= (1499-377)/(2672-492))
#
# Re-basing rather than buying the difference back with ~130 statements
# of unrelated new check tests is the honest read: padding the gate to
# preserve a number that is measuring a different set of statements would
# make the ratchet a fiction. From 51 it ratchets UP as before — raise it
# in the same change that raises coverage, and never lower it again
# without a comparable structural reason recorded here.
CHECK_GATE_FLOOR ?= 100

# cover-gate-parser — the parser's own gate. The parser is a LEAF over core
# (it uses 109 core symbols and nothing else from the repo), which is what
# makes a 100% standalone floor reasonable here from day one rather than as a
# ratchet: there is no other module's suite that could be covering it, and no
# seam whose far side lives elsewhere. Same .engout-family isolation as the
# other standalone gates so the merged cover-check never merges a stale
# profile.
PARSER_GATE_FLOOR ?= 100
cover-gate-parser:
	@mkdir -p $(COVER_DIR)
	@rm -f $(COVER_DIR)/parser_standalone.engout
	@echo "==> cover-gate-parser (standalone, floor $(PARSER_GATE_FLOOR)%)"
	@( cd parser/go && go test -count=1 -timeout 25m \
	  -coverpkg=github.com/boru-lang/boru/parser/go/... \
	  -coverprofile=$(abspath $(COVER_DIR))/parser_standalone.engout ./... > $(abspath $(COVER_DIR))/parser_standalone.log 2>&1 ) \
	  || { echo "==> cover-gate-parser test run FAILED:"; tail -30 $(abspath $(COVER_DIR))/parser_standalone.log; exit 1; }
	@cd test/go && go run ./covergate -threshold $(PARSER_GATE_FLOOR) -root $(CURDIR) $(abspath $(COVER_DIR))/parser_standalone.engout

cover-gate-check:
	@mkdir -p $(COVER_DIR)
	@rm -f $(COVER_DIR)/check_standalone.engout
	@echo "==> cover-gate-check (standalone, floor $(CHECK_GATE_FLOOR)%)"
	@( cd check/go && go test -count=1 -timeout 25m \
	  -coverpkg=github.com/boru-lang/boru/check/go/... \
	  -coverprofile=$(abspath $(COVER_DIR))/check_standalone.engout ./... > $(abspath $(COVER_DIR))/check_standalone.log 2>&1 ) \
	  || { echo "==> cover-gate-check test run FAILED:"; tail -30 $(abspath $(COVER_DIR))/check_standalone.log; exit 1; }
	@cd test/go && go run ./covergate -threshold $(CHECK_GATE_FLOOR) -root $(CURDIR) $(abspath $(COVER_DIR))/check_standalone.engout

cover:
	@mkdir -p $(COVER_DIR)
	@set -e; for m in $(MODULES); do \
	  echo "==> cover $$m"; \
	  out="$(abspath $(COVER_DIR))/$$(echo $$m | tr '/' '_').out"; \
	  ( cd $$m && go test -count=1 -coverprofile=$$out ./... ); \
	  ( cd $$m && go tool cover -func=$$out 2>/dev/null | tail -1 ) \
	    > "$(abspath $(COVER_DIR))/$$(echo $$m | tr '/' '_').total" 2>/dev/null || true; \
	done
	@echo
	@echo "==> per-module totals:"
	@for f in $(COVER_DIR)/*.out; do \
	  name=$$(basename $$f .out); \
	  total_file="$$(dirname $$f)/$$name.total"; \
	  if [ -s "$$total_file" ]; then \
	    total=$$(awk '/^total:/ {print $$3}' "$$total_file"); \
	  else total=N/A; fi; \
	  printf "  %-20s %s\n" "$$name" "$$total"; \
	done

cover-html: cover
	@mkdir -p $(COVER_DIR)/html
	@set -e; for m in $(MODULES); do \
	  name=$$(echo $$m | tr '/' '_'); \
	  f="$(abspath $(COVER_DIR))/$$name.out"; \
	  out="$(abspath $(COVER_DIR))/html/$$name.html"; \
	  [ -f "$$f" ] || continue; \
	  ( cd $$m && go tool cover -html=$$f -o $$out ) || true; \
	done
	@{ \
	  printf '<!doctype html>\n<html><head><meta charset="utf-8"><title>boru coverage</title>'; \
	  printf '<style>body{font:14px system-ui;margin:2em;max-width:1000px}h1{margin-bottom:.4em}'; \
	  printf 'table{border-collapse:collapse;margin-top:1em}td,th{border:1px solid #ddd;padding:6px 12px;text-align:left}'; \
	  printf 'a{color:#06c;text-decoration:none}a:hover{text-decoration:underline}</style></head><body>'; \
	  printf '<h1>boru coverage</h1>'; \
	  printf '<p>Generated %s</p>' "$$(date '+%Y-%m-%d %H:%M:%S')"; \
	  printf '<table><tr><th>Module</th><th>Coverage</th><th>Report</th></tr>'; \
	  for f in $(COVER_DIR)/*.out; do \
	    name=$$(basename $$f .out); \
	    total_file="$$(dirname $$f)/$$name.total"; \
	    if [ -s "$$total_file" ]; then \
	      total=$$(awk '/^total:/ {print $$3}' "$$total_file"); \
	    else total=N/A; fi; \
	    printf '<tr><td>%s</td><td>%s</td><td><a href="html/%s.html">view</a></td></tr>' "$$name" "$$total" "$$name"; \
	  done; \
	  printf '</table></body></html>'; \
	} > $(COVER_DIR)/index.html
	@echo "==> wrote $(COVER_DIR)/index.html"

# Open the combined coverage report. Tries `open` (macOS) then `xdg-open`.
cover-html-open: cover-html
	@(open $(COVER_DIR)/index.html 2>/dev/null || xdg-open $(COVER_DIR)/index.html 2>/dev/null || \
	  echo "open $(COVER_DIR)/index.html manually")

# ---- visualisation ----------------------------------------------------
#
# All viz output lands under $(VIZ_DIR)/<module>/. The viz targets run
# each Go-tool variant against every module so the whole codebase can be
# reviewed from one place. A top-level $(VIZ_DIR)/index.html aggregates
# every per-module index.html.

VIZ_DIR := viz

# Resolve GOBIN (where `go install` drops binaries). Honors $GOBIN, then
# $GOPATH/bin. Using absolute paths means we don't depend on $PATH.
GOBIN := $(shell go env GOBIN)
ifeq ($(GOBIN),)
GOBIN := $(shell go env GOPATH)/bin
endif

CALLVIS    := $(GOBIN)/go-callvis
CALLGRAPH  := $(GOBIN)/callgraph
GODA       := $(GOBIN)/goda
GODEPGRAPH := $(GOBIN)/godepgraph
GOMOD      := $(GOBIN)/gomod
GOLDS      := $(GOBIN)/golds
GOPLANTUML := $(GOBIN)/goplantuml

# PlantUML renders the goplantuml-generated .puml to SVG. It's a Java jar,
# fetched once into ~/.cache/boru-viz and cached.
PLANTUML_JAR := $(HOME)/.cache/boru-viz/plantuml.jar
PLANTUML_URL := https://github.com/plantuml/plantuml/releases/latest/download/plantuml.jar

$(CALLVIS):
	go install github.com/ofabry/go-callvis@latest
$(CALLGRAPH):
	go install golang.org/x/tools/cmd/callgraph@latest
$(GODA):
	go install github.com/loov/goda@latest
$(GODEPGRAPH):
	go install github.com/kisielk/godepgraph@latest
$(GOMOD):
	go install github.com/Helcaraxan/gomod@latest
$(GOLDS):
	go install go101.org/golds@latest
$(GOPLANTUML):
	go install github.com/jfeliu007/goplantuml/cmd/goplantuml@latest
$(PLANTUML_JAR):
	@mkdir -p $(dir $(PLANTUML_JAR))
	curl -fsSL $(PLANTUML_URL) -o $(PLANTUML_JAR)

# Install every viz tool up front. Individual viz targets install on demand.
viz-tools: $(CALLVIS) $(CALLGRAPH) $(GODA) $(GODEPGRAPH) $(GOMOD) $(GOLDS) $(GOPLANTUML) $(PLANTUML_JAR)

# Per-module viz output directory.
mod_viz_dir = $(VIZ_DIR)/$(subst /,_,$1)

# Static call-graph (`-algo static`). Cluster + per-package detail SVGs.
# See VIZ-CALLGRAPH.md (if present) for the full pipeline; the awk
# functions are shared with the per-package split.
define CALLGRAPH_AWK_FUNCS
function pkg_of(name,    s, i, last_slash, dot_pos) {
  s = name; sub(/^\(\*?/, "", s); last_slash = 0;
  for (i = 1; i <= length(s); i++) if (substr(s, i, 1) == "/") last_slash = i;
  dot_pos = index(substr(s, last_slash + 1), ".");
  if (dot_pos == 0) return s;
  return substr(s, 1, last_slash + dot_pos - 1);
}
function leaf_of(name,    pkg, idx, p_len) {
  pkg = pkg_of(name); p_len = length(pkg) + 1;
  idx = index(name, pkg); if (idx == 0) return name;
  return substr(name, 1, idx - 1) substr(name, idx + p_len);
}
function pkg_leaf(p,    i, last_slash) {
  last_slash = 0;
  for (i = 1; i <= length(p); i++) if (substr(p, i, 1) == "/") last_slash = i;
  return (last_slash == 0) ? p : substr(p, last_slash + 1);
}
function is_exported(name,    leaf, t, j) {
  leaf = leaf_of(name);
  if (substr(leaf, 1, 1) == "(") {
    t = (substr(leaf, 2, 1) == "*") ? substr(leaf, 3) : substr(leaf, 2);
    if (substr(t, 1, 1) !~ /[A-Z]/) return 0;
    j = index(t, ").");
    if (j == 0) return 0;
    leaf = substr(t, j + 2);
  }
  return substr(leaf, 1, 1) ~ /[A-Z]/;
}
endef
export CALLGRAPH_AWK_FUNCS

define CALLGRAPH_MAIN_AWK
$(CALLGRAPH_AWK_FUNCS)
/^digraph/ || /^}/ { next }
{
  n_nodes = 0; copy = $$0;
  while (match(copy, /"[^"]+"/)) {
    name = substr(copy, RSTART + 1, RLENGTH - 2);
    n_nodes++; ln[n_nodes] = name;
    copy = substr(copy, RSTART + RLENGTH);
  }
  for (i = 1; i <= n_nodes; i++) {
    name = ln[i];
    if (!(name in seen) && is_exported(name)) {
      seen[name] = 1; p = pkg_of(name);
      pkgs[p] = pkgs[p] "    \"" name "\" [label=\"" leaf_of(name) "\" href=\"pkg_" pkg_leaf(p) ".svg\"];\n";
    }
  }
  if (/->/ && n_nodes == 2 && is_exported(ln[1]) && is_exported(ln[2])) {
    edges[++bn] = $$0;
  }
}
END {
  print "digraph callgraph {";
  print "  graph [compound=true, splines=true, rankdir=LR];";
  print "  node  [shape=box, fontsize=9, style=filled, fillcolor=\"#f8f8f8\"];";
  print "  edge  [color=\"#888\", arrowsize=0.6];";
  ci = 0;
  for (p in pkgs) {
    ci++;
    printf "  subgraph cluster_%d {\n    label=\"%s\";\n    style=\"rounded,filled\"; color=\"#bbb\"; fillcolor=\"#fafafa\";\n    href=\"pkg_%s.svg\";\n%s  }\n", ci, p, pkg_leaf(p), pkgs[p];
  }
  for (i = 1; i <= bn; i++) print "  " edges[i];
  print "}";
}
endef
export CALLGRAPH_MAIN_AWK

define CALLGRAPH_PERPKG_AWK
$(CALLGRAPH_AWK_FUNCS)
/^digraph/ || /^}/ { next }
{
  n_nodes = 0; copy = $$0;
  while (match(copy, /"[^"]+"/)) {
    name = substr(copy, RSTART + 1, RLENGTH - 2);
    n_nodes++; ln[n_nodes] = name;
    copy = substr(copy, RSTART + RLENGTH);
  }
  for (i = 1; i <= n_nodes; i++) {
    name = ln[i];
    if (!(name in seen)) {
      seen[name] = 1; p = pkg_of(name);
      pkg_nodes[p] = pkg_nodes[p] "    \"" name "\" [label=\"" leaf_of(name) "\"];\n";
    }
  }
  if (/->/ && n_nodes == 2 && pkg_of(ln[1]) == pkg_of(ln[2])) {
    p = pkg_of(ln[1]);
    pkg_edges[p] = pkg_edges[p] "  " $$0 "\n";
  }
}
END {
  for (p in pkg_nodes) {
    out = out_dir "/pkg_" pkg_leaf(p) ".dot";
    print "digraph pkg {" > out;
    print "  graph [splines=true, rankdir=LR, labelloc=t];" > out;
    print "  label=\"" p "\";" > out;
    print "  node  [shape=box, fontsize=9, style=filled, fillcolor=\"#f8f8f8\"];" > out;
    print "  edge  [color=\"#888\", arrowsize=0.6];" > out;
    printf "%s", pkg_nodes[p] > out;
    if (p in pkg_edges) printf "%s", pkg_edges[p] > out;
    print "}" > out;
    close(out);
  }
}
endef
export CALLGRAPH_PERPKG_AWK

CALLGRAPH_LAYOUT ?= dot

viz-callgraph: $(CALLGRAPH)
	@set -e; for m in $(MODULES); do \
	  d=$(VIZ_DIR)/$$(echo $$m | tr '/' '_'); \
	  mkdir -p $$d; rm -f $$d/pkg_*.dot $$d/pkg_*.svg; \
	  mod=$$(cd $$m && go list -m); \
	  echo "==> callgraph $$m ($$mod)"; \
	  ( cd $$m && $(CALLGRAPH) -algo static -format=graphviz ./... ) > $$d/callgraph.full.dot || \
	    { echo "  (callgraph skipped for $$m)"; continue; }; \
	  awk -v m="$$mod" ' \
	    { n = gsub(m, "&") } \
	    /^digraph/ || /^}/ { print; next } \
	    /->/ && n >= 2 { print; next } \
	    !/->/ && n >= 1 { print } \
	  ' $$d/callgraph.full.dot > $$d/callgraph.filtered.dot; \
	  awk "$$CALLGRAPH_MAIN_AWK" $$d/callgraph.filtered.dot > $$d/callgraph.dot; \
	  awk -v out_dir=$$d "$$CALLGRAPH_PERPKG_AWK" $$d/callgraph.filtered.dot; \
	  for f in $$d/callgraph.dot $$d/pkg_*.dot; do \
	    [ -f "$$f" ] || continue; \
	    $(CALLGRAPH_LAYOUT) -Tsvg "$$f" -o "$${f%.dot}.svg" 2>/dev/null || echo "  (dot missing for $$f)"; \
	  done; \
	done

viz-goda: $(GODA)
	@set -e; for m in $(MODULES); do \
	  d=$(VIZ_DIR)/$$(echo $$m | tr '/' '_'); mkdir -p $$d; \
	  echo "==> goda $$m"; \
	  ( cd $$m && $(GODA) graph ./... ) > $$d/goda.dot || continue; \
	  dot -Tsvg $$d/goda.dot -o $$d/goda.svg 2>/dev/null || true; \
	done

viz-godepgraph: $(GODEPGRAPH)
	@set -e; for m in $(MODULES); do \
	  d=$(VIZ_DIR)/$$(echo $$m | tr '/' '_'); mkdir -p $$d; \
	  mod=$$(cd $$m && go list -m); \
	  echo "==> godepgraph $$m ($$mod)"; \
	  ( cd $$m && $(GODEPGRAPH) -s $$mod ) > $$d/godepgraph.dot || continue; \
	  dot -Tsvg $$d/godepgraph.dot -o $$d/godepgraph.svg 2>/dev/null || true; \
	done

viz-gomod: $(GOMOD)
	@set -e; for m in $(MODULES); do \
	  d=$(VIZ_DIR)/$$(echo $$m | tr '/' '_'); mkdir -p $$d; \
	  echo "==> gomod $$m"; \
	  ( cd $$m && $(GOMOD) graph ) > $$d/gomod.dot || continue; \
	  dot -Tsvg $$d/gomod.dot -o $$d/gomod.svg 2>/dev/null || true; \
	done

viz-plantuml: $(GOPLANTUML) $(PLANTUML_JAR)
	@set -e; for m in $(MODULES); do \
	  d=$(VIZ_DIR)/$$(echo $$m | tr '/' '_'); mkdir -p $$d; \
	  echo "==> plantuml $$m"; \
	  ( cd $$m && $(GOPLANTUML) -recursive \
	    -show-aggregations -show-compositions -show-implementations \
	    -show-aliases -show-connection-labels \
	    -aggregate-private-members . ) > $$d/uml.puml 2>/dev/null || continue; \
	  java -jar $(PLANTUML_JAR) -tsvg -o $$(realpath $$d) $$d/uml.puml 2>/dev/null || true; \
	done

viz-list:
	@set -e; for m in $(MODULES); do \
	  d=$(VIZ_DIR)/$$(echo $$m | tr '/' '_'); mkdir -p $$d; \
	  ( cd $$m && go list -deps -json ./... ) > $$d/deps.json; \
	done

viz-modgraph:
	@set -e; for m in $(MODULES); do \
	  d=$(VIZ_DIR)/$$(echo $$m | tr '/' '_'); mkdir -p $$d; \
	  ( cd $$m && go mod graph ) > $$d/mod.graph; \
	done

# Build a top-level index.html that embeds every SVG under $(VIZ_DIR).
# SVGs are inlined (stripped of their XML prolog) and wired through
# svg-pan-zoom for drag-pan + scroll-zoom inside their 80vh frames.
# A nav at the top groups SVGs by module.
viz-index:
	@mkdir -p $(VIZ_DIR)
	@{ \
	  printf '<!doctype html>\n<html><head><meta charset="utf-8">'; \
	  printf '<title>boru — code structure</title>'; \
	  printf '<style>'; \
	  printf 'body{font:14px system-ui;margin:2em;max-width:1400px;color:#222}'; \
	  printf 'h1{margin-bottom:.2em}'; \
	  printf 'h2{margin-top:2em;padding-top:1em;border-top:1px solid #ddd}'; \
	  printf 'h3{margin-top:1.5em;color:#555}'; \
	  printf 'nav{margin:1em 0}nav details{margin-bottom:.4em}nav a{display:inline-block;margin-right:1em}'; \
	  printf '.frame{height:80vh;border:1px solid #ddd;background:#fff;overflow:hidden;position:relative;touch-action:none}'; \
	  printf '.frame > svg{width:100%%;height:100%%;display:block;cursor:grab}'; \
	  printf '.frame > svg:active{cursor:grabbing}'; \
	  printf '.meta{color:#888;font-size:.9em}'; \
	  printf 'a{color:#06c}'; \
	  printf '</style>'; \
	  printf '<script src="https://cdn.jsdelivr.net/npm/svg-pan-zoom@3.6.1/dist/svg-pan-zoom.min.js"></script>'; \
	  printf '</head><body>'; \
	  printf '<h1>boru — code structure</h1>'; \
	  printf '<p class="meta">Generated %s · drag to pan, scroll/pinch to zoom, double-click to reset</p>' "$$(date '+%Y-%m-%d %H:%M:%S')"; \
	  printf '<nav>'; \
	  for d in $(VIZ_DIR)/*/; do \
	    [ -d "$$d" ] || continue; \
	    name=$$(basename $$d); \
	    printf '<details><summary>%s</summary>' "$$name"; \
	    for f in $$d*.svg; do \
	      [ -f "$$f" ] || continue; \
	      svg=$$(basename "$$f"); \
	      printf '<a href="#%s-%s">%s</a>' "$$name" "$$svg" "$$svg"; \
	    done; \
	    printf '</details>'; \
	  done; \
	  printf '</nav>'; \
	  for d in $(VIZ_DIR)/*/; do \
	    [ -d "$$d" ] || continue; \
	    name=$$(basename $$d); \
	    printf '<h2>%s</h2>' "$$name"; \
	    for f in $$d*.svg; do \
	      [ -f "$$f" ] || continue; \
	      svg=$$(basename "$$f"); \
	      printf '<section id="%s-%s"><h3><a href="%s">%s</a></h3><div class="frame">' "$$name" "$$svg" "$$f" "$$svg"; \
	      sed -n '/<svg/,$$p' "$$f"; \
	      printf '</div></section>'; \
	    done; \
	  done; \
	  printf '<script>'; \
	  printf 'window.addEventListener("load", function () {'; \
	  printf '  document.querySelectorAll(".frame > svg").forEach(function (svg) {'; \
	  printf '    svg.removeAttribute("width"); svg.removeAttribute("height");'; \
	  printf '    svg.setAttribute("width", "100%%"); svg.setAttribute("height", "100%%");'; \
	  printf '    var pz = svgPanZoom(svg, {zoomEnabled:true, controlIconsEnabled:true, fit:true, center:true, minZoom:0.05, maxZoom:50});'; \
	  printf '    svg.addEventListener("dblclick", function () { pz.reset(); });'; \
	  printf '  });'; \
	  printf '});'; \
	  printf '</script></body></html>'; \
	} > $(VIZ_DIR)/index.html
	@echo "Wrote $(VIZ_DIR)/index.html — open with: open $(VIZ_DIR)/index.html"

# Run every viz target that works for library modules (skips viz-callvis
# which needs a single main package, and viz-golds which blocks on a server).
viz: viz-callgraph viz-goda viz-godepgraph viz-gomod viz-plantuml viz-list viz-modgraph viz-index
	@echo "Wrote artifacts under $(VIZ_DIR)/"

viz-clean:
	rm -rf $(VIZ_DIR)

# Single-package interactive call viewer; needs CALLVIS_PKG pointing at
# a directory with a main package. Default: cmd/go.
CALLVIS_PKG ?= ./cmd/go
viz-callvis: $(CALLVIS)
	@mkdir -p $(VIZ_DIR)
	$(CALLVIS) -file $(VIZ_DIR)/callvis -format svg $(CALLVIS_PKG)

# Local code browser. Blocks; open http://localhost:56789 in a browser.
GOLDS_PKG ?= ./...
viz-golds: $(GOLDS)
	@cd lang && $(GOLDS) -port=56789 $(GOLDS_PKG)
