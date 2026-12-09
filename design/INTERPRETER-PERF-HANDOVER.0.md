# Handover: interpreter performance and the Value no-copy policy (2026-10-09)

This page is for whoever picks up the interpreter's performance work or
the Value no-copy policy. The session it hands over ran from 2026-10-08 to
2026-10-09: it merged three PRs (#452, #532, #533), filed issues #530 and
#531, and ended with a review of a new policy that changed no code. The
project-wide current-state page is SESSION-HANDOVER.0.md; this page holds
only what this session knows that the code, the PRs and the issues do not.

Everything the session left in scratch space is saved under
[handover/interpreter-perf/](handover/interpreter-perf/): the four copy
inventories, two experiment patches, nine probe corpora with their
outputs on main, and the sources of every scratch benchmark and harness.
Its README says how to use each.

## 2026-10-17: the dispatch-cost session

This section is the newest state of the performance work; the sections
after it are the 2026-10-09 handover, still current where they are not
marked done here.

With the compiler lane gone (2026-10-16), the tiered-execution design,
which promoted hot fn bodies to the bytecode VM, had nothing to promote
to. It is retired to
[legacy/INTERPRETER-TIERED-EXECUTION.0.ignore](legacy/INTERPRETER-TIERED-EXECUTION.0.ignore).
The interpreter line's plan is now the one in this section: make the
interpreter's own dispatch cheaper, measured at every step.

### What landed

One commit each, in order:

| commit | change |
|---|---|
| Pool configured parsers; add a parse-free interpreter benchmark | `parser.Parse` built its whole grammar (≈ 86% of a parse) on every call; it now reuses configured parsers from a pool (a jsonic instance parses sequentially, never concurrently; nested parses take their own). `BenchmarkInterpExec` runs each program from tokens parsed once, and `bench/register` records it beside `BenchmarkInterpBaseline`. |
| Make token-kind checks and builtin ConformsTo call-free | `IsWord`, `IsForward`, … are one pointer comparison plus the builtin node's interval label (`parentIs`); `ConformsTo` between two labelled builtin nodes is an interval test. |
| Classify an Integer or Float operand by identity | `numLeaf` (#530's first item) checks the two canonical leaves by pointer before the conformance chain. The other #530 items were in the removed VM. |
| Keep Lookup's answer across value redefinitions; reuse a fn value's install form | `Lookup`'s cache keyed on the name's generation, which every `def` moves, and its miss copied the name's whole stack, so a loop redefining a variable it passes to a fn was quadratic in the loop count. The cache now keys on a dispatch generation that only fn-binding changes move. Binding a fn value under a parameter name reuses the install form compiled for that function, name and registry (the handover's "re-installing a Function parameter" item); an anonymous aggregate stamps its own fallback so references share one signature list. |
| Reuse the matcher's per-dispatch scratch | the plan walk's viable set (an engine buffer stack), the resolved-index map (only the top `maxSigArgs` values are indexed), the deferred candidate's positions, the forward rearrangement's indices and `execMatch`'s sorted positions no longer allocate. The alloc ceilings came down by the drop. |
| Plan dispatches from memory; keep a re-bound fn's aggregate | `core/go/dispatch_plan.go`: for a word whose signatures all match by tag, `PlanMatch`'s answer is a pure function of what its scans read, and the run-time aggregate remembers it by that description. A re-bound fn's aggregate is kept on its identity, so a parameter's plans survive the call. |

`BenchmarkInterpExec`, base (`4e6db387b` plus the `hof2k` row) against
the last commit, interleaved runs on one quiet 4-core box (`n=6`):

| benchmark | time | allocs/op |
|---|---|---|
| arith_chain64 | 339 → 222 µs (−34%) | 710 → 332 |
| compare_loop | 1217 → 920 µs (−24%) | 3632 → 2232 |
| if_scalar | 2.28 → 1.91 ms (−16%) | 6235 → 3839 |
| if_listcond | 2.35 → 2.06 ms (−12%) | 6835 → 5037 |
| for_tight | 2.70 → 1.80 ms (−33%) | 5633 → 3435 |
| each_list | 443 → 365 µs (−18%) | 1037 → 638 |
| fold_int | 299 → 210 µs (−30%) | 656 → 457 |
| map_get | 4.28 → 1.75 ms (−59%) | 5032 → 3432 |
| string_join | 2.36 → 2.17 ms (−8%) | 16190 → 15990 |
| recursion_nontail | 4.55 → 3.46 ms (−24%) | 10474 → 6878 |
| recursion_tail | 25.2 → 18.4 ms (−27%) | 59040 → 35040 |
| do_body | 507 → 450 µs (−11%) | 1631 → 1131 |
| fib20 | 427 → 340 ms (−20%) | 1018k → 624k |
| loopsum20k | 522 → 386 ms (−26%) | 652k → 432k |
| nestloop150 | 572 → 398 ms (−30%) | 602k → 422k |
| hof2k | 349 → 72 ms (−79%) | 245k → 116k |
| **geomean** | **−31.8%** | **−35.8%** (bytes −36.8%) |

`hof2k`'s base figure is not one number: the base was quadratic in the
accumulated stack depth, and the harness re-runs a program on one
registry, so it grows with the run count. Run once from a fresh CLI
(startup ≈ 22 ms included), the loop at 2000 iterations took 167 → 105 ms
and at 10000 iterations 1.66 s → 0.45 s. The parse-inclusive
`BenchmarkInterpBaseline` gained about 45% from the parser pool alone,
before any of the rest.

### How to measure and verify

- Read a dispatch change against `BenchmarkInterpExec`, not
  `BenchmarkInterpBaseline`. Interleave the two binaries' runs
  (`-test.count 1` six times each); back-to-back runs on this box drift by
  more than most of these effects.
- **Never benchmark beside a test run.** One comparison taken while the
  verification suites ran read +18% slower for a change that measured −14%
  on an idle machine.
- The plan cache's soundness check is an overlay, not code: a copy of
  `dispatch_plan.go` whose hit branch also runs `PlanMatch` and panics on
  any difference (`go test -overlay=…`). It ran over the full langspec
  corpus and the lang, basic, cmd and check suites with no difference. Run
  it again after any change to `CollectCandidateScan` or `PlanMatch`: a new
  thing the scan reads must enter the key. Under the overlay
  `TestInterpAllocCeilings` fails by design, since every hit plans twice.

### The dispatch-cost plan: what is left

Ranked by measured cost, from a CPU profile of the dispatch-heavy rows and
an allocation profile of the whole corpus at the last commit:

1. **Words that cannot plan from memory.** `def` has pattern and keyword
   slots (45k unplanned dispatches in `nestloop150`, the bulk of the 13% of
   CPU `PlanMatch` still takes). A keyword slot needs the token's NAME in
   the key; a literal-value pattern (`def fact[0]`) needs the value.
   A fn value dispatched through `execFnDefLiteral` has no plan store yet.
2. **The phase-1 plan walk** (`CollectForward` without its group
   evaluations, about 11% of CPU) reads the same window the plan key
   describes. For a plannable word, one walk could serve both.
3. **The Forward marker's arrival.** Every parked forward allocates its
   marker, and every arrival a new one (`setCoPayload`), because a marker
   that takes a new state takes a new datum: about 22% of the bytes
   allocated. Advancing it in place needs a proof that the tape cell is the
   marker's only holder, or the arrival count kept in the engine rather
   than the payload.
4. **Token-kind checks** are still 12% of CPU (`parentIs`), now spread over
   backward walks: `EffectiveResolved` copies every resolved value in scope
   on each dispatch, although the match reads only the top `maxSigArgs`;
   `strandedForwardError`, `hasPendingForwardFormArg` and the tape's
   forward count each walk too. *Done* (`dispatch`,
   [CLI-BASE-LAYER.0.md](CLI-BASE-LAYER.0.md) §7): the match reads the top
   `maxSigArgs` values only (`resolvedTop`), and those scans skip their
   walk while the tape holds no Forward. `echo 1 ;` × 16,000 went from
   725 µs a call to 1.7; `parentIs` is still a fifth of that benchmark's
   CPU, now in the per-step kind checks (`stepToken`, the collectors)
   rather than in walks that grow with the stack.
5. **Smaller items:** `stepWord`'s per-dispatch `Args` slice (4.5% of
   bytes; a scratch buffer needs an audit that no handler retains its
   `args`), the per-run tape floor (1024 cells per `Run`, 13% of the corpus's
   bytes, nearly all of it in the short programs), and `join`, which spends most of its time in
   `voxgig/struct`'s `Join` compiling three regular expressions per element
   per call — an upstream fix.

## State at stop

- **Main is at `6780a6030`** (#533), and CI is green on it (run 2065).
  The PR's last run needed one re-run of a platform job that died
  downloading a module from `proxy.golang.org` before any test ran.
- **No open PR, no unpushed work.** Every local branch's commits are on
  a remote branch, there are no stashes, and the working tree was clean.
- **Open on GitHub:** issues #530 and #531, and the Codex P1 review thread
  on the merged PR #532 (decision 6 below).
- **The no-copy policy is reviewed, not started.** No code changed for it.

## What landed

| PR | squash on main | what it did | measured |
|---|---|---|---|
| #452 | `23e123516` | Preserve wire compatibility and fix portability failures (opened before this session; reviewed, updated and merged here): merged 250 commits of main into it, fixed three of four Codex findings (keychain round-trip check, Windows mmap flush, binary goldens), restored the shipped scrypt cost for the golden tests; adds CI's `lint-current` job and the native platform matrix | — |
| #532 | `571a8a77d` | Interpreter fn-call paths: `CallBoru` on a pooled sub-engine; the leaf fast path for fn values and module fns (bodies naming no binding word skip the def-table snapshots; the rule sees a binding word through an alias); a fn frame closes with its `DefCleanup` marker alone instead of a `__pa` word and an `undef` per param (NUR385 resolved); a pooled tape's reload clears only the previous program's cells and keeps the fresh-tape ceiling; a fn value's dispatch form compiles once per identity. Added `BenchmarkFnKinds`. Recorded NUR384 and U15 | twelve fn kinds −41% geomean, interpreter lane |
| #533 | `6780a6030` | Loops, container literals and tail body runs on the tape: `ForCont` became `core.Loop` with debugging annotations; natives drive loops through a `LoopDriver` whose iterations are sealed regions of the caller's tape (`each`, `for-each`, `fold`, `scan`, `outer`, `inner`, `eachrank`, `foldaxis`, `filter`'s quotation form, the map forms); pending list and map literals, members, computed keys and interpolation holes run as one-iteration regions; `core.CallRegion` returns a native's last body run as a region (`case`, the compiled lane's `__arm`); pooled call loops; a literal of scalars is its own value. Also bumped CI's `lint-current` to golangci-lint v2.14.0 and answered six Codex findings (recorder, stack view, breakpoints, ascription, void groups, pool retention) | scalar literals 20–26% faster; `each` over 100 elements 1936 → 1242 allocs/op, `fold` 1415 → 721 |

The design of the tape work is in the kernel guide, `core/go/CLAUDE.md`,
sections "Loops on the tape (one protocol)" (drivers, call regions, the
pool, what observers see) and "Container literals are sealed regions of
the tape" (the hold rule for per-dispatch scratch state, the stepless
rule). Read the hold rule before adding any per-dispatch field to the
engine: a region stepping inside a dispatch must set it aside.

### What still runs on a sub-engine, and why

Sub-engines are now the exception on the interpreter lane. Measured after
#533, `each [mul 2] xs`, `fold`, `for-each`, `filter [gt 2]`, a map body,
a same-module fn value, a lambda literal, a closure and nested bodies all
run with zero sub-engine entries. These still use one:

- **The callback seam's contract**: a `=>` lambda over a map (`each`,
  `fold`, `scan`, `for-each`) and `filter`'s Function form run one
  `CallBoru` per element, because a `break` inside such a lambda stops at
  the lambda boundary and the return count is trimmed, and tests pin both
  (decision 7).
- **Registry boundaries**: a fn value applied across a module boundary
  runs on its defining registry through `CallBoru`.
- **Bodies that are not a native's last act**: `do` (traps the error),
  `case` predicates and the scrutinee body (the last value decides),
  `with-precision` (context teardown after the body), FnUtil and the
  macro dispatch.
- **Go modules that loop or read a body's result**: `Test.check-prop`,
  `Rand.list-of`, `StructUtil.walk`, `Tui.run`, the parse matchers,
  service, codec, sockets, logging.
- **Analysis mode** (the check pass's recorder brackets read the sub-run's
  flags), tapeless engines, and the VM's islands.

Each needs its own tape construct to move: a trap region for `do`, a
registry-switch frame for cross-module calls, and a decision on the
callback contract.

## The open thread: the Value no-copy policy

On 2026-10-09 the maintainer set this policy: *"Value structures should
never need to be copied. They can be modified in situ as needed by any
stage, but copying is forbidden."* The session was asked to review its
impact, plan the refactor and estimate the performance effect, without
changing code. The review is four documents:

- [VALUE-NO-COPY.0.md](VALUE-NO-COPY.0.md) — the review: verdict, where
  copies happen, the seven hazard classes in-situ writes would hit, the
  design the plan converges on, the six-phase plan, the decisions, the
  estimate.
- [VALUE-NO-COPY-EXCEPTIONS.0.md](VALUE-NO-COPY-EXCEPTIONS.0.md) — every
  copy allowed to remain, with its invariant and expiry phase.
- [VALUE-NO-COPY-MEASUREMENTS.0.md](VALUE-NO-COPY-MEASUREMENTS.0.md) —
  sizes, profiles, vet copy counts, the synthetic representation
  benchmark and the receiver experiment.
- The four inventories in
  [handover/interpreter-perf/inventory/](handover/interpreter-perf/inventory/).

The findings in one paragraph: struct copy and zero routines are 23–25% of
CPU on both lanes, so the copies are worth attacking; `go vet` with a
zero-size marker counts 15,235 copies of a single `Value` in non-test
code, and the bulk copies of `[]Value` it cannot see come on top. But "modify in
situ" is only sound once per-occurrence state (position, quoted, eval,
ascription, check-mode tags, names) moves out of the shared value into
the slot that holds it, and lists and maps have value semantics today, so
in-situ writes there would change the language. A pointer representation
with a heap allocation per value measured about 2.7× slower than today on
a copy-dominated loop; only arena allocation or a smaller by-value header
wins. The plan therefore does the semantic work first and decides the
representation on phase 3's numbers.

**Where to start.** Phases 0 to 2 depend on no decision and can start now:

1. Phase 0: apply `patches/vet-nocopy-marker.patch`, take copylocks out
   of the ordinary vet and golangci-lint lanes (which the marker would
   otherwise fail), and add a `make vet-copies` ratchet over every
   `go.work` module with ceilings from the measurements note §3, plus a
   small analyzer for the bulk copies copylocks cannot see.
2. Phase 1: apply `patches/pointer-receivers.patch` (11% geomean on
   Stage6), fix the 105 test call sites listed beside it, then move the
   step loop, the matcher and the VM run loop to pointer reads as the
   review's §6 lists.
3. Phase 2: delete the redundant copies (class E of the exceptions list).

Use the probe corpora and the langspec gates as the oracle for every
phase, and `compare.py` from the handover README for every timing. Phase
3 onward waited on decisions 1 to 5, which were made on 2026-10-12.

**Relation to the issues.** Issue #531 recorded the `Value` copy cost on
2026-10-08 and proposed "borrow for reads, shrink the header, split Value
from Type", on the premise that the header is a per-occurrence datum. The
plan keeps the first two steps (borrowing for reads is phase 1, and the
header shrinks in phase 3), leaves the third as decision 5, and replaces
the premise: the occurrence's facets move to the slot, and the value
itself becomes shared and immutable once published. Issue #530 (the native `add` call protocol)
is independent of the policy and still open.

## Decisions waiting on the maintainer

> **2026-10-12:** decisions 1 to 5 are made, and §7 of
> [VALUE-NO-COPY.0.md](VALUE-NO-COPY.0.md) records each answer: a new
> container sharing its elements is construction, lists and maps keep
> value semantics, phase 4 is decided on phase 3's numbers, the
> sanctioned copies are approved as written, and `type Type = Value`
> stays. Decisions 6 and 7 are still open.
>
> **2026-10-12, later:** phases 0 to 2 have landed; §9 of the review
> records each with its numbers.
>
> **2026-10-13:** phase 3 has landed too (header 104 → 64 bytes, the
> occurrence state the holder's, `NodeOf` for `CanonicalType`, the
> recorder keyed on the holder, a token run copied once; anchors 0.809 of
> phase 2, 0.615 of phase 0). Decision 3 — phase 4 — now has its numbers
> in §9.
>
> **2026-10-15:** decision 3 is made (go) and phase 4 has landed: a
> `Value` is a 24-byte handle over a shared, never-copied `Datum`, zero
> copies in every module; anchors 0.920 of phase 3 (interpreter 0.987,
> compiled 0.846). §9 of
> [VALUE-NO-COPY.0.md](VALUE-NO-COPY.0.md) has the detail and what is
> left. Decisions 6 and 7 are still open.

From the no-copy review (its §7 has the detail and a recommendation for
each):

1. Is constructing a new container that shares its elements a "copy"?
   The plan assumes not.
2. Lists and maps: keep value semantics (by construction, sharing
   elements) or mutate in place like flex containers?
3. Is phase 4, the pointer representation, required, or is a ~40-byte
   immutable header passed by value an acceptable end state?
4. Approve or amend the sanctioned exceptions list.
5. Keep `type Type = Value` with a node-reference literal, or split
   `Type` from `Value`.

Carried from the merged PRs:

6. **The leaf rule's call-time hole** (Codex P1 on #532, thread still
   open). A binding word handed to a leaf body through a `Function`
   parameter leaks its binding past the call on every interpreter path,
   and has since the speed plan. Measured on main:
   `def h fn [[b:Function n:Integer][Integer][b y 2 n]]  h def/v 1  y`
   answers `[1 2]` interpreted, while the compiled lane's check pass
   refuses it with "undefined word: y". Recorded as U16 in
   legacy/COMPILABLE-SUBSET.ignore §5, the ledger the register's scope ruling assigns
   a refusal to. Options: a run-time rule (a snapshot taken
   lazily at the first install inside a leaf frame, touching the fn
   baseline, the bind twin ledger and the eager tail-call teardown); accept
   it as a documented property of the leaf fast path; or treat
   `Function`-typed params as frame state, which slows higher-order user
   fns on the named path. The probe shapes are in the handover README.
7. **The callback seam's contract.** Moving the `=>` lambda forms over
   maps and `filter`'s Function form onto the tape means deciding whether
   a `break` inside the lambda still stops at the lambda boundary and the
   return count is still trimmed.

## Follow-ups found and not done

- **Issue #530's fixes**: a pointer-identity fast path in `numLeaf`
  (*done 2026-10-17*), the `screenResults` label built only on the error
  path, `stampFnResultPos` skipped when the declared return cannot be a
  Function, a single-value return for natives (*the last three were the
  VM's, removed with it*); and, longer term, intrinsic lowering of strict
  scalar `add`, `lt`, `eq` (about 7× on the add itself).
- **Re-installing a `Function` parameter on every call.** *Done
  2026-10-17*: the install form and the parameter's dispatch aggregate are
  both kept on the function's identity (see the section above).
- **User-defined higher-order words are ~5× slower than the natives**
  (`mysum inc/v xs 0 0`, 45–51 ms, against 6–9 ms for the native words
  over 500 elements). About half is forward paren-group evaluation and
  dispatch matching (#530, #531 territory); a boru prelude for the
  collection words waits on that.
- **Inlining user fns into compiled units** (assessed, not built): sound
  under the existing memo if recursive, `args`-reading, dyn-scope,
  fit-island and module-gated bodies are excluded; ceiling about 45% on
  call-heavy code and 5–10% on the real suites.
- **Found by the no-copy inventories, each to reproduce before acting**:
  - `check/go/check_fnbody.go:646` calls `CloneValue` "for a fresh ID",
    but `CloneValue` returns a Function unchanged, so the carrier shares
    the residual's ID.
  - Pooled engines do not clear `resolvedScratch`, `loopTokens`,
    `peScratch` or `excludeScratch` on release
    (`core/go/engine_pool.go:642-670`), so they pin values across reuses.
  - `resolveAtomReferents` (`core/go/engine.go:1616-1633`) recurses into
    nested lists of the program it was given and stamps their atoms in
    place through the shared element arrays, so a program run twice may
    see the first run's referents.
  - `ResolveWordsDeep` rebuilds both `Unify` operands on every call, even
    when nothing resolves (`core/go/resolve.go:75-155`).
- **The committed gate table is stale.** `test/go/langspec/GATE_STATUS.md`
  was last refreshed by #529; #532 and #533 moved the interpreter-entry
  census (a literal is no longer an entry). `make gate-status`
  regenerates it.

## Answers given during the session

Kept here because they exist nowhere else.

- **Are defs immutable?** No. A def is a per-name shadow stack (`def x 1
  def x 2 x` is 2, `undef x` gives 1 back); a second `def f fn` with the
  same signature replaces, a different one stacks an overload; closures
  capture params and fn-locals but read module scope live (NUR097); the
  compiler honours live rebinding through per-call-site memo keys and
  dependency snapshots, and the design rejected world ages.
- **What does a native `add` cost, compiled?** About 550 ns and 1.5
  allocations: a quarter is `numLeaf`'s three `ConformsTo` chains per
  operand, a fifth the result slice, the rest the VM's protocol and
  `Value` copies. Filed as #530 with the per-piece table.
- **Why classify operands the checker already proved?** One overload,
  `[Number Number]`, covers the numeric tower and the handler picks the
  leaf; the handler is lane-agnostic, so the checker's proof never reaches
  it; and refinements keep their own tag, so pointer identity alone would
  misclassify `def Pos (refine Integer)`.
- **Why not pass `Value` by reference?** The answer on 2026-10-08 was
  that the header carries per-occurrence facets set on copies; filed as
  #531. The policy of 2026-10-09 reverses the direction, and the review
  reconciles the two by moving the facets to the slot.
- **Can a user-written `myeach` inline its callback?** Yes, it always
  could: a user fn returns tokens that splice onto the tape. A Go word
  that runs its body inside its handler could not, which is what the
  `LoopDriver` protocol (#533) fixed for the collection words.
- **Sub-engines versus handlers on the tape.** Three options were
  weighed: the `for` model generalised (chosen and built), handlers that
  edit the tape (which converge on the same re-entry marker), and a boru
  prelude (right eventually, a 5× regression today).

## Things that will cost a day if re-learned

- **Run gates alone.** On the 4-core box the commit gate ran 380 s
  against its 180 s ceiling, and the `lang` root suite 253 s against
  150–180 s, when suites ran beside it. `TestVariationDifferential`'s
  30-second per-variant budget timed out on `for 2 [import "boru:sift" …]`
  under five concurrent gate runs; alone it finishes in under 2 s
  (`probes/sift-differential.txt`). A timeout under load is not a hang.
- **The commit gate's lint stage** sometimes fails with "parallel
  golangci-lint is running"; the gate retries each module alone, and a
  standalone `make lint` is the check.
- **The commit gate does not run every CI lane.** CI's arity-keyed-site
  gate, which the commit gate does not run, flagged two `len(...)`
  comparisons on a cache key, and CI's `cover-gate-core` found a
  statement the local runs had not covered. Run `make ci-local` and
  `make cover-gate-core` before pushing a change to the kernel.
- **CI's `lint-current` job tracks `go-version: stable`.** Go 1.27.2
  (2026-10-09) writes export data v5, which golangci-lint v2.13.2's
  x/tools could not read; v2.14.0 fixed it. The next Go release can break
  it the same way; the fix is a newer linter, not the diff.
- **A platform job dying in "Build and start the CLI"** on a
  `proxy.golang.org` stream error is infrastructure; one re-run is the
  remedy.
- **A merge conflict stops CI entirely.** After main moved, PR #532's
  branch conflicted in `kg/out/graph.*` and GitHub created no CI runs for
  its pushes until main was merged in and `make -C kg graph` regenerated
  the bundle.
- **GitHub access can drop mid-session** (`git push` fails with "could
  not read Username for https://github.com"; the GitHub tools say the
  account is not connected). Reconnecting at claude.ai/connect-github
  restores both; reload the GitHub tool schemas afterwards. The session's
  git proxy also refuses branch deletion.
- **`pkill -f 'go test'` kills the calling shell**, whose own command line
  matches the pattern.
- **Tape-ceiling warnings in test output are not a regression**; main
  prints them too. Compare against a stash that includes untracked files
  (`git stash -u`), or a new file is silently left in the "before" tree.
- **A pooled object's release must follow the splice of its results.**
  Clearing a pooled Loop's results inside `Finish` zeroed the very slice
  being spliced ("undefined stack entry at position N").

## Leftovers

Remote branches whose content is on main, so deletable at will:
`perf/interp-fn-call-paths` (#532), `perf/sealed-literals` (#533) and
`fix/preserve-wire-format-compatibility` (#452), each with a tip whose tree
is identical to its squash commit's, and `perf/tape-loops`, an ancestor of
`perf/sealed-literals`. `wf-push-probe` holds
one probe commit adding two lines to one file, from testing push
permission; it was never meant to merge. The session's git proxy refused
the deletion when it was tried on `wf-push-probe`.
