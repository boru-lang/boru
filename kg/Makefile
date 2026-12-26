# Makefile for the kg/ knowledge-graph pipeline.
#
# Everything runs FROM THIS DIRECTORY: the paths the pipeline reads
# (../go.work, project/…, fixtures/…, out/…) resolve against the working
# directory, and so do the relative imports of a suite run by `boru
# test`. The `boru` binary comes from cmd/go (make -C ../cmd/go build).

BORU ?= ../cmd/go/bin/boru

# `graph` and `test` each go over a minute without a line: the graph is
# built by one program that prints when it is done, and one suite builds
# the same graph end to end. They run through this, which says on stderr
# every 20 s that the target still runs and for how long (AGENTS.md,
# "Transient tasks report progress"). HEARTBEAT=<seconds> sets the
# interval, 0 turns it off.
BEAT ?= ../scripts/with-heartbeat.sh

.PHONY: all build check fmt test graph verify

all: fmt check test graph verify

# Ensure the boru binary exists.
build:
	$(MAKE) -C ../cmd/go build

# Static type-check every pipeline module and every test.
# --base . : a suite under tests/ imports the pipeline from its PARENT,
# spelled `import "./util.boru"` — relative to the working directory,
# which is where `boru test` resolves a suite's imports (the `test`
# target below, and the corpus's TestRealProgramsRun). `boru check
# tests/x.boru` alone resolves them against tests/, where the import
# silently finds nothing and every KgX word comes back undefined (28
# phantom errors per test file). The flag anchors the check where the
# suite runs.
check:
	@for f in *.boru tests/*.boru; do \
	  echo "check $$f"; \
	  $(BORU) check --base . $$f || exit 1; \
	done

# Canonical formatting, in place.
#
# Part of `all` so the sources cannot drift out of canonical form: the
# formatter is idempotent, so once they are canonical this is a no-op on
# the tree and `make all` leaves nothing to commit.
#
# This target was a guarded no-op until 2026-07-29. It was disabled because
# `boru fmt` corrupted template interpolations (`hi ${name}` re-parsed the
# `${expr}` hole as a map literal) and because formatting these sources took
# ~10 minutes. Both are fixed: the formatter scans backtick literals
# verbatim (pure/go/formatter/format.go scanBacktick / scanInterpHole), and
# emitNode is memoised, which took kg/validate.boru from 53s to 40ms — the
# whole kg tree now formats in well under a second.
fmt:
	@for f in *.boru tests/*.boru; do \
	  $(BORU) fmt $$f || exit 1; \
	done

# Run the whole kg test suite: every tests/*_test.boru, each with its
# report, then one total. Non-zero when a case failed or a suite did not
# run to its end.
#
# `boru test`, not `boru tests/x_test.boru`. A plain run resolves a
# script's relative imports against the SCRIPT'S directory, where these
# suites' `./util.boru` is not; `boru test` resolves them against the
# working directory. This target ran each file plainly until 2026-12-26
# — written when a plain run still resolved against the working
# directory — and from the day that changed it failed at the first
# import of the first file.
test:
	$(BEAT) "kg test" $(BORU) test tests

# Rebuild the committed project knowledge graph
# (out/graph.json + .sql + .md).
graph:
	$(BEAT) "kg graph" $(BORU) main.boru

# Is the COMMITTED graph still true of this working tree? Recomputes a
# content digest of every input — go.work, the project candidate file
# and each document it cites, whole; of each go.mod the module path and
# the requires on sibling modules; and the tree's module and package
# list — and compares it with the digest stored in out/graph.json. Exits
# non-zero when they differ, so this can gate a commit.
#
# This is the check the `generated_at` stamp cannot do: that stamp is
# pinned to a constant so rebuilds stay byte-identical, which makes it
# useless as a freshness signal and actively misleading as one.
verify:
	$(BORU) verify.boru
