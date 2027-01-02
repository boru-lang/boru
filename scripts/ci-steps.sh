#!/usr/bin/env bash
# scripts/ci-steps.sh — the ONE definition of the CI steps.
#
# .github/workflows/ci.yml calls this script for every step it runs, and
# `make ci-local` runs the same steps in the same order on a developer's
# machine, so the two cannot drift: a step that exists in CI exists here,
# and running `make ci-local` before a push is running CI. (The pre-commit
# checklist in CLAUDE.md used to miss CI steps — kg verify,
# lint-assertions, parser-parity, cover-gate-core, the race gates — and
# two red builds in one batch came from that gap.)
#
# Usage: scripts/ci-steps.sh <step> [arg…]
#   build-cli            build cmd/go/bin/boru
#   kg-verify            the committed knowledge graph matches the tree
#   kg-test              the knowledge-graph pipeline's own targets (make
#                        -C kg check test): every pipeline file and suite
#                        type-checks, and the nine suites pass — the real
#                        graph built end to end is most of its two minutes
#   updates              a dependency update stays mergeable
#                        (scripts/updates.sh): the update bot's
#                        configuration names every module of the
#                        workspace, and every go.mod and go.sum is tidy
#   vet | lint-assertions | lint
#   lint-hosts           the host-specific filesystem and terminal code
#                        (lang/go/native, praxis/go/capabilities, and
#                        host/term/go) linted for darwin and windows,
#                        which no ubuntu job compiles otherwise
#   vet-copies           the no-copy ratchet: every module's copies of a
#                        core.Value against tools/vetcopies/ceilings.tsv
#   purity-gate          the purity gate (make purity-gate): every module
#                        under pure/ computes and changes nothing
#   test-module D [ONLY] one module's tests (ONLY=root: its root package
#                        alone; ONLY=rest: every other package); test/go
#                        never includes the langspec corpus, nor the
#                        release scripts' tests
#   test-modules-core    the small modules in one go (everything but
#                        lang/go, cmd/go, test/go)
#   test-modules         every module's tests except test/go/langspec
#                        and test/go/release
#   test-modcache-core   the small published modules' tests from a module
#                        cache (scripts/test-modcache.sh): each one's zip
#                        built for HEAD and tested as a consumer has it,
#                        with nothing of the repository around it
#   release-rehearsal    the release of HEAD, rehearsed
#                        (scripts/release-rehearsal.sh): scripts/release.sh
#                        pins, tags and pushes every published module to a
#                        scratch remote on this machine, and the release is
#                        checked from that remote as after a release — the
#                        CLI installed, every module fetched and built, the
#                        examples run (scripts/release-verify.sh)
#   test-release         the release scripts' tests (make test-release):
#                        the three scripts on a made-up repository
#   test-langspec N      langspec shard N of $(make langspec-shard-count)
#   test-langspec-all    every langspec shard in sequence, refreshing
#                        test/go/langspec/GATE_STATUS.md
#   gate-table F…        render the gate table from the rows the shards
#                        appended (BORU_GATE_SUMMARY files)
#   parser-parity | cover-gate-core | race-gates | wasm
#   test-32bit           the kernel's modules on 32-bit platforms: their
#                        tests built for linux/386 and linux/arm, and run
#                        as linux/386 binaries (make test-32bit)
#   tiers [GROUP…]       the tier examples (scripts/tiers.sh): their tests,
#                        each example built for every platform boru
#                        supports, and the published libraries compiled
#                        for each platform they build for; CI runs the
#                        groups as three legs
#   cover-check-ci       the merged ADR-008 gate over the profiles the test
#                        jobs wrote under COVER=1 (coverage/ci/*.xout)
#   vuln                 the vulnerability gate (scripts/vuln.sh): fails when
#                        a module reaches a known vulnerability in a
#                        dependency; the standard library's are listed
#   vuln-release DIR     the same gate over another checkout — the last
#                        release's, for the release watch
#                        (.github/workflows/release-watch.yml) — and over
#                        the modules that checkout publishes (its
#                        Makefile's PUBLISHED_MODULES): they are the
#                        release
#   vuln-commit COMMIT   the same gate over a commit of this repository:
#                        its own files, written out for the scan — the
#                        commit the Release workflow is about to release
#                        (.github/workflows/release.yml)
#   release-ref [REF]    prints `ref=REF` when the remote has that branch
#                        or tag (default `release`, the last release) and
#                        `ref=` when there is no release yet: the release
#                        watch's "is there a release to scan". A REF that
#                        was asked for and is not there fails
#   spec                 the Lean specification of the kernel: its lattice
#                        matches core/go, the model and theorems build, and
#                        the model answers core/spec (make -C spec check).
#                        Needs a Lean toolchain; without one it fails in CI
#                        and is skipped, loudly, anywhere else
#   direction-gates      the direction lane as a job of its own — the
#                        local form; CI renders the same table from the
#                        shards (gate-table) and has no such job
#   all                  the whole sequence, as `make ci-local`
#
# The daily build's steps (.github/workflows/daily.yml), too long for a PR:
#   race-modules         make test-race: every RACE_MODULES package under -race
#   syntax-matrix        make spec-test with SPECGEN_FULL=1: every row of
#                        every generated syntax-matrix file
#   ts-suites            the TypeScript twins no PR runs (core, basic, the
#                        engine port) and the cross-engine differential
#   full-suite           every module's tests on this host, langspec too —
#                        plain go test, as the Windows runner has no make
#   test-modcache        every published module's tests from a module cache:
#                        test-modcache-core and lang/go and cmd/go, minutes
set -euo pipefail
cd "$(dirname "$0")/.."

step=${1:-}
[ -n "$step" ] || { sed -n '/^set -euo pipefail$/q;2,$p' "$0"; exit 2; }
shift || true

run() { echo "==> [ci] $*"; "$@"; }

gate_status=test/go/langspec/GATE_STATUS.md

case "$step" in
  build-cli)        run make -C cmd/go build ;;
  # RE-ACTIVATED 2026-09-28 after the failures that had taken it off on
  # 2026-09-20 were fixed; the pipeline runs on the interpreter.
  kg-verify)        run make -C kg verify ;;
  # The pipeline's own targets, as its Makefile has them. The corpus runs
  # eight of the nine suites too (test/go/langspec, TestRealProgramsRun);
  # the ninth — codegraph_test, the real graph built end to end — is too
  # slow for a shard, ran nowhere, and was six cases stale by 2026-12-26;
  # and `make -C kg test` itself had failed at its first import since the
  # day a plain run began to resolve a script's imports against the
  # script's own directory. A target nothing runs rots, so this is a step,
  # and a job (ci.yml: kg).
  kg-test)          run make -C kg check test ;;
  vet)              run make vet ;;
  lint-assertions)  run make -C lang/go lint-assertions ;;
  lint)             run make lint ;;
  lint-hosts)
    # Each package is <module dir>:<package>, linted from its own module.
    # The six runs go side by side, as the module lint does; each one's
    # output prints once all are done. Of the terminal module's Windows
    # file (host/term/go) the daily build's full-suite runs what needs no
    # console; the editor at a console is run by no test, and this lint,
    # vet under GOOS=windows and the tiers job's build are what read it.
    logdir=$(mktemp -d); pids=""; logs=""
    for target_os in darwin windows; do
      for pkg in lang/go:./native praxis/go:./capabilities host/term/go:.; do
        mod=${pkg%%:*} pkgpath=${pkg#*:}
        log="$logdir/$target_os-$(echo "$mod" | tr / -).log"; logs="$logs $log"
        ( echo "==> [ci] GOOS=$target_os golangci-lint run $pkgpath ($mod)"
          cd "$mod" && GOOS=$target_os golangci-lint run --allow-parallel-runners "$pkgpath"
        ) > "$log" 2>&1 &
        pids="$pids $!"
      done
    done
    rc=0
    for p in $pids; do wait "$p" || rc=1; done
    for log in $logs; do cat "$log"; done
    rm -rf "$logdir"
    exit $rc ;;
  vet-copies)       run make vet-copies ;;
  purity-gate)      run make purity-gate ;;
  test-module)      run make test-module M="${1:?module dir}" ONLY="${2:-}" ;;
  test-modules-core)
    for m in core/go check/go parser/go basic/go pure/go pure/format/go pure/query/go host/go host/term/go praxis/go praxis/sqlite/go praxis/sdk/go calc/go wpg test/specfix test/solardemo; do
      run make test-module M="$m"
    done ;;
  test-modules)     run make test-modules ;;
  test-modcache-core) run scripts/test-modcache.sh -m "core/go parser/go check/go basic/go pure/go pure/format/go pure/query/go host/go host/term/go praxis/go praxis/sqlite/go praxis/sdk/go" ;;
  test-modcache)    run scripts/test-modcache.sh ;;
  release-rehearsal) run scripts/release-rehearsal.sh ;;
  test-release)     run make test-release ;;
  test-langspec)    run make test-langspec SHARD="${1:?shard number}" ;;
  test-langspec-all)
    n=$(make -s langspec-shard-count)
    rm -f "$gate_status"
    for i in $(seq 1 "$n"); do BORU_GATE_SUMMARY="$PWD/$gate_status" run make test-langspec SHARD="$i"; done
    sort -o "$gate_status" "$gate_status"
    "$0" gate-table "$gate_status" ;;
  gate-table)
    # The table the direction job used to render: every gate's live value
    # against both of its numbers, from the rows every shard appended.
    # Sorted by gate name so the table (and the committed GATE_STATUS.md)
    # reads the same whichever shard, worker or test wrote a row first.
    rows=$(cat "$@" 2>/dev/null | sort -u || true)
    echo "## Langspec gates"
    echo
    echo "Every gate's live value against its END STATE (the design's number) and its REGRESSION ceiling (the last merged value, which the langspec shards assert). An **open** row is debt the design still carries, not this change's regression; a **REGRESSION** row failed its shard. This is the direction lane's table, rendered from the regression shards themselves (\`make test-direction\` is the local form of the lane; see test/go/langspec/lanes_test.go)."
    echo
    echo "| gate | live | end state | regression ceiling | status | measures |"
    echo "|---|---:|---:|---:|---|---|"
    if [ -n "$rows" ]; then echo "$rows"; else echo "| (no gate ran) | | | | | |"; fi
    echo
    echo "$(echo "$rows" | grep -c '| open' || true) open, $(echo "$rows" | grep -c '| at end state' || true) at end state, $(echo "$rows" | grep -c '| ratchet tightened' || true) tightened, $(echo "$rows" | grep -c '| REGRESSION' || true) regressions" ;;
  parser-parity)    run make parser-parity ;;
  cover-gate-core)  run make cover-gate-core ;;
  cover-check-ci)   run make cover-check-ci ;;
  race-gates)
    # `make test` does not run under -race. Two registries unifying on two
    # goroutines: the registry-armed unify once kept a package-global
    # stack (the test walks' parallel rows found it). One registry per
    # goroutine is the kernel's concurrency promise to a host (core's
    # package comment), and TestOneRegistryPerGoroutine holds it to that.
    # host makes the same promise of its engines (its package comment):
    # one engine per goroutine, as many as a host likes, and
    # TestOneEnginePerGoroutine holds it to that. A session's Cancel is
    # the one call another goroutine may make while a line runs — a signal
    # handler's — and the TestCancel tests make it.
    ( cd core/go && run go test -count=1 . -run 'TestUnifyRegistryArmedConcurrentNoRace|TestOneRegistryPerGoroutine' -race )
    ( cd host/go && run go test -count=1 . -run 'TestOneEnginePerGoroutine|TestCancel' -race ) ;;
  wasm)             run make -C wpg wasm ;;
  test-32bit)       run make test-32bit ;;
  tiers)            run scripts/tiers.sh "$@" ;;
  spec)
    if command -v "${LAKE:-lake}" >/dev/null 2>&1; then
      run make -C spec check
    elif [ -n "${CI:-}" ]; then
      echo "==> [ci] spec: no Lean toolchain on PATH (lake) — the spec job must install one" >&2
      exit 1
    else
      echo "==> [ci] spec: SKIPPED — no Lean toolchain on PATH (see spec/README.md); CI runs it"
    fi ;;
  vuln)             run make vuln ;;
  # A release is the modules it publishes, and the watch answers for what
  # somebody has installed: those, by the checkout's own list. Its other
  # modules — the examples, the tests, the playground — are not a release's,
  # and on the release branch they cannot be scanned at all: each still
  # replaces its siblings with the directories beside it, whose go.mod files
  # now require one another at the release's versions, so it does not load
  # on its own go.mod ("updates to go.mod needed"), and a scan that does not
  # run fails the gate. The daily build scans them, on main. A checkout
  # that lists no published module is refused, not scanned by another list:
  # that would pass or fail for modules nobody was asking about.
  vuln-release)
    dir=${1:?the checkout to scan}
    [ -f "$dir/Makefile" ] || { echo "ci-steps: $dir has no Makefile: not a checkout of a release" >&2; exit 1; }
    published=$(sed -n 's/^PUBLISHED_MODULES := //p' "$dir/Makefile")
    [ -n "$published" ] || { echo "ci-steps: $dir/Makefile lists no PUBLISHED_MODULES: nothing there is a release to scan" >&2; exit 1; }
    run env VULN_ROOT="$dir" scripts/vuln.sh -m "$published" ;;
  # The commit's files, and not the checkout's: a release is of a commit
  # main may have moved past, and its modules are the ones that commit's
  # Makefile lists. They are written out to a directory of the run's own,
  # which goes with it.
  vuln-commit)
    commit=${1:?the commit to scan}
    tree=$(mktemp -d "${TMPDIR:-/tmp}/boru-vuln-commit.XXXXXX")
    trap 'rm -rf -- "$tree"' EXIT
    git archive "$commit" | tar -xf - -C "$tree"
    run env VULN_ROOT="$tree" scripts/vuln.sh ;;
  # The line a workflow step's output takes: `ref=<name>` when the remote
  # has the branch or tag. With none asked for, the last release — and
  # `ref=` with a notice while there is none. A name that was asked for
  # and is not there is a mistake, and fails. So does a remote that could
  # not be asked: "no such ref" is git's exit 2 and nothing else — a
  # network or an access failure read as "no release yet" would pass,
  # every day, having scanned nothing. The name is asked for whole
  # (refs/heads/<name>, refs/tags/<name>): a bare name would also match a
  # branch that merely ends in it. RELEASE_REMOTE is the remote to ask
  # (default origin; a test names a repository of its own).
  release-ref)
    ref=${1:-release}
    case "$ref" in
      -*|*[!A-Za-z0-9._/-]*) echo "ci-steps: '$ref' is not a branch or tag name" >&2; exit 2 ;;
    esac
    asked=0
    said=$(git ls-remote --exit-code -- "${RELEASE_REMOTE:-origin}" "refs/heads/$ref" "refs/tags/$ref" 2>&1 > /dev/null) || asked=$?
    case "$asked" in
      0)
        echo "==> [ci] scanning '$ref'" >&2
        echo "ref=$ref" ;;
      2)
        if [ -n "${1:-}" ]; then
          echo "ci-steps: the remote has no branch or tag '$ref'" >&2
          exit 1
        fi
        echo "==> [ci] the remote has no '$ref' branch: nothing is released yet, and there is nothing to scan" >&2
        [ -z "${GITHUB_ACTIONS:-}" ] || echo "::notice title=Release watch::no '$ref' branch — nothing is released yet, nothing to scan" >&2
        echo "ref=" ;;
      *)
        echo "ci-steps: the remote could not be asked for '$ref' (git ls-remote: exit $asked): nothing was scanned" >&2
        [ -z "$said" ] || printf '%s\n' "$said" | sed 's/^/    /' >&2
        exit 1 ;;
    esac ;;
  # A dependency update stays mergeable: the update bot's configuration
  # names every module of the workspace, and every go.mod and go.sum is
  # tidy (scripts/updates.sh says why each matters).
  updates)
    run scripts/updates.sh bot-check
    run scripts/updates.sh tidy-check ;;
  direction-gates)  run make test-direction || echo "==> [ci] the direction lane is red by design until the debt is paid; its table is the output" ;;
  race-modules)     run make test-race ;;
  syntax-matrix)    SPECGEN_FULL=1 run make spec-test ;;
  ts-suites)
    # The packages link each other with file: dependencies that resolve
    # through dist/, so install all four, then build parser/ts — its
    # prebuild builds core/ts first. Every suite runs whatever an earlier
    # one did; the step fails if any did. BORU_CROSSDIFF_REQUIRED turns the
    # differential's skip (no TS engine) into a failure: here it must run.
    for d in core/ts parser/ts basic/ts eng/ts; do run npm ci --prefix "$d" --no-audit --no-fund; done
    ( cd parser/ts && run npm run build )
    rc=0
    for t in test-ts-core test-ts-basic test-ts; do run make "$t" || rc=1; done
    BORU_CROSSDIFF_REQUIRED=1 run make crossdiff || rc=1
    exit $rc ;;
  full-suite)
    rc=0
    for m in $(sed -n 's/^MODULES := //p' Makefile); do
      echo "==> [ci] go test $m"
      ( cd "$m" && go test -count=1 -timeout 40m ./... ) || rc=1
    done
    exit $rc ;;
  all)
    for s in build-cli kg-verify kg-test updates vet vet-copies purity-gate lint-assertions lint lint-hosts test-modules test-modcache-core release-rehearsal test-release test-langspec-all parser-parity cover-gate-core race-gates test-32bit tiers wasm vuln spec; do
      "$0" "$s"
    done
    echo "==> [ci] every CI step ran" ;;
  *) echo "scripts/ci-steps.sh: unknown step '$step'" >&2; exit 2 ;;
esac
