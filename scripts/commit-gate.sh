#!/usr/bin/env bash
# scripts/commit-gate.sh — the pre-commit gate: three minutes or less.
#
# `make commit-gate`. What runs is decided by what the change touched, so
# the gate stays under three minutes on a four-core machine while CI
# (.github/workflows/ci.yml, the same ceiling per job) runs everything in
# parallel and `make ci-local` runs everything in sequence:
#
#   always              gofmt on the changed Go files; vet and golangci-lint
#                       on the touched modules, in parallel
#                       (scripts/each-module.sh), and the no-copy ratchet
#                       on them (scripts/vet-copies.sh; every module when
#                       the ratchet itself changed)
#   lang/go touched     the assertion lint
#   pure/, the gate,    the purity gate (make purity-gate)
#   core/go, host/go,
#   host/term/go,
#   go.work, the tier
#   gate or the tier
#   examples touched
#   a Go module touched its unit tests — every package of a small module;
#                       for lang/go and cmd/go the changed packages only
#                       (their full suites are CI's, and lang/go's root
#                       package alone is 75 s)
#   an engine module,   the langspec gates over the SMOKE corpus: a fixed
#   test/go/langspec,   sample of spec files spanning the families, plus
#   test/specfix or a   every spec file the change touched, under
#   spec file touched   BORU_SPEC_FILES — every per-row verdict (a wrong
#                       answer, a check false positive, a type-soundness
#                       violation) asserts; the corpus-wide counts report
#   a release script    the release scripts' tests (make test-release):
#   or their tests      the three scripts on a made-up repository, a
#   touched             minute and more, beside the two runs above
#   docs, Makefile,     the knowledge graph against the tree
#   scripts, kg, CI,    (make -C kg verify, which needs the CLI built)
#   a go.mod touched
#   kg's own code       the pipeline's suite (make -C kg check test):
#   touched             a minute and a half, most of it the real graph
#                       built end to end
#   a go.mod, a go.sum, the update bot's configuration names go.work's
#   go.work or the      modules, and every go.mod and go.sum is tidy
#   update bot's file   (scripts/updates.sh)
#   touched
#
# The gate says where it is as it runs: each lane's name as it starts, and
# a line every 20 seconds (COMMIT_GATE_HEARTBEAT) through any stretch in
# which a lane, or the test runs, would otherwise say nothing.
#
# "Touched" is the working tree against HEAD (staged, unstaged and
# untracked files); on a clean tree, HEAD against its merge base with
# origin/main, so the gate also answers "is this branch ready to push".
# COMMIT_GATE_ALL=1 runs every lane whatever changed. COMMIT_GATE_PLAN=1
# runs none: it prints the lanes the gate would run for this change, a
# `would run:` line each (test/go/docexamples/commitgate_test.go holds
# "every lane" to its word that way). Each lane prints its
# time; the total is checked against the ceiling and a breach is a
# warning, not a failure — the ceiling is the gate's own contract to keep,
# and the fix is in this script or in the tests it runs, never in
# skipping a lane.
set -uo pipefail
cd "$(dirname "$0")/.."

ceiling=${COMMIT_GATE_CEILING:-180}
engine_modules="core/go check/go parser/go basic/go pure/go pure/format/go pure/query/go praxis/go praxis/sqlite/go praxis/sdk/go lang/go"
# The smoke corpus: about a tenth of the rows, one file per family that
# has bitten — callbacks and fn values, code bodies, each/fold, modules,
# user types, dispatch, generics, control, and the core corpus.
smoke_files="callbacks.tsv,code-bodies.tsv,each-variants.tsv,module-composition.tsv,fn-value.tsv,higher-order.tsv,control.tsv,user-types.tsv,edge-dispatch-1.tsv,generics.tsv,corpus-core.tsv"
# Corpus tests that do not walk the spec files (they generate, fuzz or
# transform their own programs, or read real programs) and are slow: the
# smoke skips them, the shards run them.
smoke_skip='TestPropertyRobustness|TestRealProgramsRun|TestCheckRunFalsePositive|TestEveryWordOverADeepValue|TestSurvival'

modules=$(sed -n 's/^MODULES := //p' Makefile)
t0=$(date +%s)
failed=0
lanes=()

# The gate's heartbeat (AGENTS.md, "Transient tasks report progress"): a
# line on stderr every COMMIT_GATE_HEARTBEAT seconds (20) while something
# runs that may say nothing for longer — a lane whose tool is quiet until
# it ends, the two test runs that write to their logs. Without it a
# healthy run and a hung one look the same for a minute and more. The
# sleep keeps none of this script's output open: killed mid-sleep it would
# otherwise hold a pipe the caller is reading to its end. And the loop
# looks for this script ($$) before every line, so a gate killed outright
# is not followed by "still running" for good.
beat=""
beat_start() { # beat_start <what is running>
  local what=$1 s
  s=$(date +%s)
  ( while sleep "${COMMIT_GATE_HEARTBEAT:-20}" > /dev/null 2>&1 && kill -0 $$ 2> /dev/null; do
      echo "    … $what: still running, $(( $(date +%s) - s ))s elapsed" >&2
    done ) &
  beat=$!
}
beat_stop() {
  [ -z "$beat" ] || { kill "$beat" 2> /dev/null; wait "$beat" 2> /dev/null; }
  beat=""
}

plan() { [ "${COMMIT_GATE_PLAN:-}" = 1 ]; }

lane() { # lane <name> <command…> — runs it, records the time and the verdict
  local name=$1; shift
  if plan; then echo "==> [commit-gate] would run: $name"; return 0; fi
  local s=$(date +%s) rc=0
  echo "==> [commit-gate] $name"
  beat_start "$name"
  "$@" || rc=$?
  beat_stop
  if [ "$rc" = 0 ]; then
    lanes+=("$name: ok in $(( $(date +%s) - s ))s")
  else
    failed=1
    lanes+=("$name: FAILED in $(( $(date +%s) - s ))s")
  fi
}

# ---- what changed ---------------------------------------------------------
changed=$( { git diff --name-only HEAD -- 2>/dev/null; git ls-files --others --exclude-standard; } | sort -u )
scope="the working tree against HEAD"
if [ -z "$changed" ]; then
  base=$(git merge-base HEAD origin/main 2>/dev/null || git merge-base HEAD main 2>/dev/null || true)
  if [ -n "$base" ]; then
    changed=$(git diff --name-only "$base" HEAD)
    scope="HEAD against its merge base with main ($(git rev-parse --short "$base"))"
  fi
fi
if [ "${COMMIT_GATE_ALL:-}" = "1" ]; then
  changed=$(git ls-files)
  scope="everything (COMMIT_GATE_ALL=1)"
fi
echo "==> [commit-gate] scope: $scope — $(echo "$changed" | grep -c . || true) files"

# touches <pattern> — a changed file's path matches. From a here-string,
# never `echo "$changed" | grep -q`: grep -q leaves at its first match, and
# with a list longer than a pipe holds (64 KB, some 1,900 of this
# repository's paths) the echo is then killed mid-write — which under
# pipefail reads as "no match". A change that long skipped lanes without
# a word: under COMMIT_GATE_ALL=1 the gate ran six to nine of the twenty
# modules, and neither the purity gate nor the graph's check.
touches() { grep -q "$1" <<< "$changed"; }

touched_modules=""
for m in $modules; do
  if touches "^$m/"; then touched_modules="$touched_modules $m"; fi
done
go_files=$(echo "$changed" | grep '\.go$' || true)
# A spec file the change deleted is not walked: BORU_SPEC_FILES refuses a
# name that selects no file.
spec_touched=$(echo "$changed" | sed -n 's#^lang/spec/\([^/]*\.tsv\)$#\1#p' \
  | while read -r f; do if [ -f "lang/spec/$f" ]; then echo "$f"; fi; done | paste -sd, - || true)
smoke=0
for m in $engine_modules test/specfix; do
  case " $touched_modules " in *" $m "*) smoke=1 ;; esac
done
if touches '^test/go/langspec/\|^lang/spec/'; then smoke=1; fi
# The release scripts, the heartbeat they speak through, and their tests.
release=0
if touches '^scripts/release\.sh$\|^scripts/release-verify\.sh$\|^scripts/release-rehearsal\.sh$\|^scripts/with-heartbeat\.sh$\|^test/go/release/'; then release=1; fi
docs=0
if touches '\.md$\|^Makefile$\|^kg/\|^scripts/\|^\.github/\|^go\.work\|go\.mod$'; then docs=1; fi
# The pipeline's own code: its modules and tests, its fixtures, its Makefile.
# The project file and the built graph are its data, and verify reads them.
updates=0
if touches 'go\.mod$\|go\.sum$\|^go\.work$\|^\.github/dependabot\.yml$\|^scripts/updates\.sh$'; then updates=1; fi
kg_code=0
if touches '^kg/[^/]*\.boru$\|^kg/tests/\|^kg/fixtures/\|^kg/Makefile$'; then kg_code=1; fi

# ---- fmt, vet, lint ---------------------------------------------------------
if [ -n "$go_files" ]; then
  fmt_check() {
    local bad
    bad=$(echo "$go_files" | while read -r f; do [ -f "$f" ] && gofmt -l "$f"; done)
    [ -z "$bad" ] || { echo "not gofmt-clean (run make fmt):"; echo "$bad"; return 1; }
  }
  lane "gofmt on $(echo "$go_files" | grep -c .) changed Go files" fmt_check
fi
if [ -n "$touched_modules" ]; then
  lane "vet ($touched_modules )" scripts/each-module.sh -m "$touched_modules" go vet -copylocks=false ./...
  if plan || command -v golangci-lint > /dev/null; then
    lane "golangci-lint ($touched_modules )" scripts/each-module.sh -m "$touched_modules" golangci-lint run --allow-parallel-runners ./...
  else
    failed=1; lanes+=("golangci-lint: MISSING — go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0")
  fi
  case " $touched_modules " in *" lang/go "*) lane "lint-assertions" make -s -C lang/go lint-assertions ;; esac
fi
# The no-copy ratchet on the touched modules, or on every module when the
# ratchet itself (its tool, its ceilings, its script) changed.
if touches '^tools/vetcopies/\|^scripts/vet-copies\.sh$\|^go\.work$'; then
  lane "vet-copies (every module)" scripts/vet-copies.sh
elif [ -n "$touched_modules" ]; then
  lane "vet-copies ($touched_modules )" scripts/vet-copies.sh -m "$(echo $touched_modules)"
fi
# The purity gate, when a pure module, the gate, the kernel whose names it
# refuses, the engine the tier gate holds to the kernel, the terminal it
# holds to the line editor, the workspace, the tier programs or the tier
# examples changed.
if touches '^pure/\|^tools/puritygate/\|^core/go/\|^host/go/\|^host/term/go/\|^go\.work$\|^test/go/tiergate/\|^examples/go/'; then
  lane "purity gate" make -s purity-gate
fi

# ---- unit tests of what changed, the smoke corpus, the release scripts' tests,
# ---- side by side -------------------------------------------------------------
tmp=$(mktemp -d); trap 'beat_stop; rm -rf "$tmp"' EXIT

unit_tests() {
  local rc=0
  for m in $touched_modules; do
    local pkgs="./..."
    case "$m" in
      lang/go|cmd/go)
        if ! touches "^$m/go\.mod$"; then
          pkgs=$(echo "$changed" | grep "^$m/.*\.go$" | xargs -r -n1 dirname | sort -u | sed "s#^$m#.#" | paste -sd' ' -)
          [ -n "$pkgs" ] || continue
        fi ;;
    esac
    echo "==> [commit-gate] go test $m: $pkgs"
    if [ "$m" = "test/go" ]; then
      # The corpus is the smoke's, and the release scripts' tests are a
      # run of their own: they are longer than the module's other packages
      # together, and are for a change to the scripts or to them.
      ( cd "$m" && go test -count=1 -timeout 10m $(go list ./... | grep -v -e '/langspec$' -e '/release$') ) || rc=1
    else
      ( cd "$m" && go test -count=1 -timeout 10m $pkgs ) || rc=1
    fi
  done
  return $rc
}

smoke_run() {
  local files=$smoke_files
  [ -z "$spec_touched" ] || files="$files,$spec_touched"
  echo "==> [commit-gate] langspec smoke over $files (skipping $smoke_skip)"
  ( cd test/go && BORU_SPEC_FILES="$files" go test -count=1 -timeout 10m ./langspec/ -skip "$smoke_skip" )
}

release_tests() {
  echo "==> [commit-gate] the release scripts' tests"
  make -s test-release
}

# Each writes to its log, shown when all are in: they would interleave
# otherwise. The heartbeat speaks for them meanwhile. The wait names the
# jobs — a bare `wait` would wait for the heartbeat too, which never ends.
runs=()
if plan; then
  [ -z "$touched_modules" ] || echo "==> [commit-gate] would run: unit tests ($touched_modules )"
  [ "$smoke" != 1 ] || echo "==> [commit-gate] would run: langspec smoke"
  [ "$release" != 1 ] || echo "==> [commit-gate] would run: release tests"
else
  if [ -n "$touched_modules" ]; then
    ( unit_tests > "$tmp/unit.log" 2>&1; echo $? > "$tmp/unit.rc" ) &
    runs+=($!)
  fi
  if [ "$smoke" = 1 ]; then
    ( smoke_run > "$tmp/smoke.log" 2>&1; echo $? > "$tmp/smoke.rc" ) &
    runs+=($!)
  fi
  if [ "$release" = 1 ]; then
    ( release_tests > "$tmp/release.log" 2>&1; echo $? > "$tmp/release.rc" ) &
    runs+=($!)
  fi
fi
s=$(date +%s)
if [ ${#runs[@]} -gt 0 ]; then
  beat_start "the test runs"
  wait "${runs[@]}"
  beat_stop
fi
if [ -f "$tmp/unit.rc" ]; then
  cat "$tmp/unit.log"
  if [ "$(cat "$tmp/unit.rc")" = 0 ]; then lanes+=("unit tests: ok in $(( $(date +%s) - s ))s"); else failed=1; lanes+=("unit tests: FAILED in $(( $(date +%s) - s ))s"); fi
fi
if [ -f "$tmp/smoke.rc" ]; then
  cat "$tmp/smoke.log"
  if [ "$(cat "$tmp/smoke.rc")" = 0 ]; then lanes+=("langspec smoke: ok in $(( $(date +%s) - s ))s"); else failed=1; lanes+=("langspec smoke: FAILED in $(( $(date +%s) - s ))s"); fi
fi
if [ -f "$tmp/release.rc" ]; then
  cat "$tmp/release.log"
  if [ "$(cat "$tmp/release.rc")" = 0 ]; then lanes+=("release tests: ok in $(( $(date +%s) - s ))s"); else failed=1; lanes+=("release tests: FAILED in $(( $(date +%s) - s ))s"); fi
fi

# ---- dependency updates -----------------------------------------------------
if [ "$updates" = 1 ]; then
  # The lane's heartbeat speaks for the tidy check; its own is off.
  updates_check() { scripts/updates.sh bot-check && HEARTBEAT=0 scripts/updates.sh tidy-check; }
  lane "updates: the bot's module list, tidy go.mod and go.sum" updates_check
fi

# ---- the knowledge graph ------------------------------------------------------
# Re-activated 2026-09-28 with the CI step of the same name (scripts/ci-steps.sh).
if [ "$docs" = 1 ]; then
  kg_verify() { make -s -C cmd/go build && make -s -C kg verify; }
  lane "kg verify" kg_verify
fi
if [ "$kg_code" = 1 ]; then
  # The pipeline's own targets. Every suite's report goes to the log, shown
  # only if the lane fails; what shows as it runs is each file checked and
  # each suite started, counted against the two lists. One suite builds
  # the real graph and is most of the lane's time: the lane's heartbeat
  # speaks through it (and the target's own is off, HEARTBEAT=0, so the
  # two do not both speak).
  kg_test() {
    local total rc line n=0
    total=$(( $(ls kg/*.boru kg/tests/*.boru | wc -l) + $(ls kg/tests/*_test.boru | wc -l) ))
    make -s -C cmd/go build || return 1
    # A shell loop, not awk: an awk reading a pipe may take its input a
    # block at a time (mawk does), and every line would show at the end.
    HEARTBEAT=0 make -s -C kg check test 2>&1 | tee "$tmp/kg-test.log" | while IFS= read -r line; do
      case "$line" in
        "check "*|"# tests/"*) n=$((n + 1)); echo "    [$n/$total, $((n * 100 / total))%] $line" ;;
      esac
    done
    rc=${PIPESTATUS[0]}
    [ "$rc" = 0 ] || { tail -40 "$tmp/kg-test.log"; return 1; }
  }
  lane "kg check and tests" kg_test
fi

# ---- the verdict ---------------------------------------------------------------
if plan; then
  echo "==> [commit-gate] a plan only (COMMIT_GATE_PLAN=1): nothing was run"
  exit 0
fi
total=$(( $(date +%s) - t0 ))
echo
echo "==> [commit-gate] lanes:"
for l in "${lanes[@]:-}"; do [ -n "$l" ] && echo "    $l"; done
if [ $failed -ne 0 ]; then
  echo "==> [commit-gate] FAILED in ${total}s"
  exit 1
fi
if [ "$total" -gt "$ceiling" ]; then
  echo "==> [commit-gate] passed in ${total}s — OVER the ${ceiling}s ceiling: the gate's contract is three minutes; find what grew (the lane times above) and fix it there, not by skipping a lane"
else
  echo "==> [commit-gate] passed in ${total}s (ceiling ${ceiling}s)"
fi
