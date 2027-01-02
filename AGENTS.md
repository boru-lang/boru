# AGENTS.md — agent guide to the boru repository

**boru** is a concatenative, strongly-typed query language implemented in
Go: programs are sequences of *words* that transform a *stack*. The
reference implementation ships as a single `boru` binary (REPL, type
checker, formatter, LSP, registry client, vault, supervisor). New to the
repo? Skim [README.md](README.md) first.

This file is a **router**. It points you at the right documentation and
tools for the task in front of you; it does not duplicate them. Read the
linked source — it is authoritative, this page is just the index.

> **The repo as data — the project knowledge graph.** The repository
> ships a map of itself: Go modules and packages, documents, tools, and
> core concepts, every relation backed by evidence. Structure comes from
> **code** — `go.work` and every `go.mod`, quoting the actual `require`
> lines, so `depends_on` is directed and cannot drift from the build;
> the rest comes from quoted passages in the docs.
>
> **To orient, read [`kg/out/graph.md`](kg/out/graph.md)** — a few
> hundred lines, module dependency view first ("what does `lang/go`
> depend on, and what depends on it?"). The full bundle is
> [`kg/out/graph.json`](kg/out/graph.json): the machine contract, ~115 KB,
> not something to read whole. Query either with `kg/queries.boru`
> (`modules`, `code-unit-by-path`, `dependencies-of`, `dependents-of`, …).
>
> The code half refreshes itself. **If your PR changes the repository's
> documentation set, update
> [`kg/project/boru-project.jsonic`](kg/project/boru-project.jsonic);
> either way rebuild with `make -C kg graph`** so the committed graph
> stays current (the build is deterministic — unchanged input, unchanged
> bytes). `make -C kg verify` tells you whether it is current without
> rebuilding, and names the inputs that moved: the `generated_at` stamp
> is pinned and is NOT a freshness signal, the input digest is.
>
> **The kg gate is active.** The `kg-verify` CI step and the commit-gate
> lane both run it — a change to a digested input needs the rebuilt graph
> committed. What is digested is what the graph reads: a cited document
> whole, but of a `go.mod` only its module path and its requirements on
> sibling modules, so a third-party version bump is no change to the
> graph ([kg/README.md](kg/README.md), *Freshness*). The pipeline's own
> suite is the `kg-test` step (`make -C kg check test`). (The verify
> step and lane were off from 2026-09-20 to 2026-09-28 while the
> then-compiled pipeline failed; the compiler lane has since been removed
> and the pipeline runs on the interpreter.)


## First: let the tool document itself (`boru describe` / `boru help`)

Before grepping source or guessing a word's signature, **ask the binary**.
The `boru` CLI documents both the language and itself, and that output is
generated from the *live engine* — signatures, precedence, type lattice,
and worked examples are the real ones the runtime uses, so they cannot
drift from the code the way prose can. Each worked example carries the
engine's own answer: a stack render, `(no value)` when the example leaves
the stack empty, or `error [boru/<code>]` when the engine refuses it.
`lang/go/test/help_examples_test.go` re-runs every **generated** example
against a fresh engine and fails on any mismatch, so those results are
gated, not asserted. Two scopes to know:

- **Hand-authored examples** (a word's `help.Entry.Examples`) are curated
  prose and are NOT re-run — `TestHandAuthoredExamplesWin` only checks
  that they are the ones rendered. Treat them as reviewed documentation,
  not as gated output.
- **Placeholders** (`;# ...`) survive only where the generator cannot
  evaluate an example — chiefly words implemented in a loadable module,
  which it evaluates on a registry that has not imported it. Every such
  site is tracked in a ratchet keyed by `word | expression`, and both a
  NEW placeholder and a STALE entry fail the build.

For "what does this word do / what are its signatures / which module is it
in", `boru describe` is the source of truth; reach for it first.

Run it without building anything:

```bash
cd cmd/go && go run ./boru <args>      # e.g. go run ./boru describe add
```

or build the binary once and call it directly:

```bash
cd cmd/go && make build               # → cmd/go/bin/boru
./bin/boru describe add
```

There are **two** discovery systems.

### `boru describe` — the *language* (words, categories, modules)

| Command | Shows |
|---------|-------|
| `boru describe` | A categorised guide: every built-in word grouped by category, then the loadable modules. Start here. |
| `boru describe <word>` | One word in full: summary, precedence, all signatures, worked examples, notes. e.g. `boru describe add` |
| `boru describe <category>` | The words in one category. e.g. `boru describe math` (categories: math, compare, boolean, binary, string, stack, storage, control, type, query, io, help) |
| `boru describe boru:<module>` | A module's summary and the words it exports. e.g. `boru describe boru:type-util` |
| `boru describe boru:<module>:<word>` | One exported word of a module, with provenance. e.g. `boru describe boru:type-util:tpartial` |

If the name isn't a known word/category/module, `describe` tries to **load
it as a module** (installed package or `./file.boru`) and document that. So
`boru describe ./mylib.boru` works too.

### `boru help` — the *CLI* (subcommands and their flags)

| Command | Shows |
|---------|-------|
| `boru help` | An introduction plus every subcommand (run, do, check, fmt, vault, lsp, serve, …). |
| `boru help <subcommand>` | One subcommand's summary; then run `boru <subcommand> -h` for its full flag set. e.g. `boru help vault` |

Rule of thumb: **`help` = the tool, `describe` = the language.**

### In the REPL

`boru repl` (or just `boru` with no args). The same two systems are at the
prompt, plus REPL meta-commands:

- Words: `describe` and `help` are ordinary boru words. An argument that
  contains `:` or `.` (a module ref or a dotted export) is source syntax,
  so quote it: `describe "boru:type-util"`, `describe "boru:type-util:tpartial"`.
- Meta-commands (lines starting with `/`): `/describe [name]` (takes its
  argument raw — no quoting), `/help` (overview + the meta-command list),
  `/stack [n]`, `/quit`.

Full REPL reference: [CLI.md → REPL meta-commands](CLI.md#repl-meta-commands).


## Task router — where to read

| If you want to … | Read |
|------------------|------|
| Learn boru step by step | [TUTORIAL.md](TUTORIAL.md) |
| A recipe for a specific task | [HOWTO.md](HOWTO.md) |
| The precise behaviour of a syntax form, type, or word | [REFERENCE.md](REFERENCE.md) — or `boru describe <word>` for one word |
| Know which of several equivalent spellings to write | [STYLE-GUIDE.md](STYLE-GUIDE.md) — house style, and what `boru fmt` does and does not enforce |
| Understand *why* boru is designed the way it is | [EXPLANATION.md](EXPLANATION.md) |
| Drive the `boru` binary (every subcommand, REPL) | [CLI.md](CLI.md) |
| Build a CLI of your own on boru from Go — choose a tier, add host words, give it a REPL, run a program you did not write | [examples/README.md](examples/README.md) — the code is `examples/go/`, a CLI on each tier; the engine it is built on is [host/go](host/go/README.md), and the terminal its REPL reads at is [host/term/go](host/term/go/README.md) |
| The key architectural decisions and their rationale | [ADR.md](ADR.md) |
| The recorded non-uniformities of the language and their verdicts | [NUR.md](NUR.md) |
| The formal semantics | [FORMAL-SPEC.md](FORMAL-SPEC.md) |
| The executable language spec (the rows tests run against) | [`lang/spec/*.tsv`](lang/spec/) |
| The kernel stated in Lean — a machine-checked, executable description of `core/go` | [`spec/README.md`](spec/README.md); what it covers: [`spec/COVERAGE.md`](spec/COVERAGE.md) |
| See the repository itself as a graph (modules, packages, docs, concepts, evidence) | [`kg/out/graph.md`](kg/out/graph.md) to read, [`kg/out/graph.json`](kg/out/graph.json) to query — guide: [kg/README.md](kg/README.md) |
| Know what a Go module depends on, or what depends on it | [`kg/out/graph.md`](kg/out/graph.md) §Code units — read from `go.work` + `go.mod`, not from prose |


## Build, test, verify

From the repo root, the **commit gate** — three minutes or less, on what
the change touched — before every commit:

```bash
make commit-gate
```

It runs gofmt, vet and golangci-lint on the touched modules (in parallel),
the no-copy ratchet on them (`make vet-copies`, whose per-module ceilings
only go down), the touched modules' unit tests (for `lang/go` and `cmd/go`
the changed packages only — their full suites are CI's), the langspec gates
over a smoke corpus plus every spec file the change touched, the release
scripts' tests (`make test-release`) when a release script or those tests
changed, the knowledge graph when docs, tooling or a `go.mod` changed (with the
graph pipeline's own suite when its code did), and the dependency-update
check when a `go.mod`, a `go.sum` or `go.work` did (below, *Dependency
updates*); `scripts/commit-gate.sh` is the definition and prints each
lane's time against the ceiling. Before a
push, `make ci-local` runs exactly the steps CI runs, in CI's order
(`scripts/ci-steps.sh` is the one definition both share); CI runs the same
steps as parallel jobs, each under the same three-minute ceiling, and
renders the gate table into every run's summary from the langspec shards.
Two switches make iteration fast:
`BORU_SPEC_FILES=callbacks.tsv,fold-*.tsv` restricts every corpus walk in
`test/go/langspec` to the named spec files (the gates over one family
run in seconds; every per-row verdict still asserts, so a regression in
that family fails the filtered run), and
`BORU_DIRECTION_GATES=1` arms the direction lane — the gates against their
END STATE, red by design until the design's end state is reached (`make
test-direction`; the default lane asserts only the regression ceilings and
is what blocks). `make gate-status` prints every gate's live value against
both numbers.

Every lane — a Makefile target, a script, a workflow step — runs `go test`
with `-count=1`: the tests are run, never answered from the go command's
test cache. The cache knows a test by its binary, the environment it read
and the files it opened *inside its own module*, and by nothing else. A
module's spec corpus is beside the module here (`core/spec` beside
`core/go`, `lang/spec` beside `test/go`), and the tests of documents,
scripts and workflows read those from the root. So after an edit to a spec
file, a script or a document, a cached `ok` is the answer from before the
edit. `test/go/docexamples/testcache_test.go` fails a lane that runs `go
test` without the flag. **A `go test` typed by hand has no such guard:
after such an edit, pass `-count=1`.**

```bash
cd test/go && BORU_SPEC_FILES=arithmetic.tsv go test -count=1 ./langspec/ -run 'TestSpecProd$'
```

`make cover-gate` enforces **ADR-008**: 100% unit-test coverage of every
reachable Go statement, the sole exclusions being provably-unreachable
guards carrying a proof-carrying `//covergate:allow <reason>` comment on the
guard's opening line (`design/COVERAGE-ALLOWLIST.10.md`). CI checks it on
every pull request: the test jobs write coverage profiles as they run
(`COVER=1`), and the `coverage` job merges them against the floor, so a
statement a PR leaves uncovered fails that PR. `cover-gate.yml` re-profiles
every module from scratch nightly as the backstop. Locally the full form is
`make cover-gate` (cached per module, about half an hour cold);
`make commit-gate` does not run it.

The published modules (`PUBLISHED_MODULES` in the Makefile) are also
tested as whoever requires one has it. `make test-modcache` builds each
module's zip for HEAD, serves it from a local proxy and runs its tests from
a module cache: the module's own directory, read-only, and nothing of the
repository around it (`scripts/test-modcache.sh` is the definition). CI
runs the four small modules on every pull request and all of them in the
daily build, which a release waits for. So a test that reads a file the
repository keeps **outside its module's directory** — the spec corpus
beside the module, another module's fixture, a document — asks for the
path through `fromRepo` (`fromrepo_test.go`, one copy per test package;
copy a neighbour's and set `repoRoot`). The test is then skipped where the
repository is not around the module, and fails — never skips — where it
is. A test that writes beside its sources writes to `t.TempDir()` instead.

CI on a pull request runs on Linux only. The platform regressions on
macOS and Windows run once a day in the daily build (`daily.yml`), so a
change to host-specific filesystem, terminal or credential code should
run it on its branch before merging: `gh workflow run daily.yml --ref
<branch>`.

### Daily fuzz findings

The daily build runs the two property fuzzers in `test/go/langspec`
(`TestPropertyRobustness`, `TestCheckRunFalsePositive`) at 20 seeds ×
5000 programs each, and the survival lane (`TestSurvival`) at 20 seeds ×
50 programs, from seeds that change every day
(`BORU_FUZZ_SEED_BASE`, the UTC date × 100). The survival lane runs each
program in a child process, which ends itself once it holds more than
4 GiB. Its findings are programs that crash the process, get it killed by
the system, pass that memory ceiling, stop answering for a minute, or hit
an internal error. `make fuzz-daily` is the same run locally. The report
lists each finding with its shrunk program, the engine's message and the
command that regenerates it. It is in the run's summary and its
`fuzz-report` artifact. Every finding is also filed as a `fuzz` issue, one
per distinct shrunk program; a later run that finds the same program adds
a comment. To act on one:

1. Reproduce it with the command in the issue. The same seed and
   iteration regenerate the same program; a survival finding runs alone
   (`BORU_SURVIVAL_REPLAY=<seed>:<iteration>`).
2. Pin the shrunk program as a regression test that fails today, with its
   negative pair: a `lang/spec/*.tsv` row in its family, or a Go test
   beside the construct.
3. Fix the engine. The PR that turns the pin green closes the issue
   (`Fixes #n`).

A green day never closes a fuzz issue: tomorrow's seeds generate
different programs, so only the fix closes it. Separately, each scheduled
workflow keeps one `ci-health` issue ("Daily build is failing", "Merged
coverage gate is failing", "Release watch is failing"). It opens while
the workflow is red on `main` and closes itself when the workflow is green
again. To check the issue plumbing end to end, run `gh workflow run
daily.yml -f selftest=true`.

A job of the daily build that ends `cancelled` after fifteen minutes with
no step run was never given a runner: GitHub's record of it has
`runner_id` 0 and no steps (`gh api
repos/boru-lang/boru/actions/jobs/<job id>`). It happened to a macOS job
in nine of the twenty-one runs from 2026-12-05 to 2026-12-25. Nothing of
the repository ran, so there is nothing to fix: run the run's failed jobs
again, once (`gh run rerun <run id> --failed`), and the run concludes as
they do. That is for a job that never ran: one that ran and failed has a
cause, and running it again does not find it.

Faster, scoped iteration:

```bash
cd lang/go && go test ./native/ -run TestSomething -v
cd cmd/go  && make build        # builds cmd/go/bin/boru
cd wpg     && make wasm          # builds the docs/ wasm playground
```

### Dependency updates

An update bot (`.github/dependabot.yml`) opens grouped pull requests on
Monday mornings. The Go modules' third-party requirements come in four
groups — `golang-x`, `tabnas`, `charm` (the terminal libraries), and
`go-modules` for the rest — and the GitHub Actions the workflows use in a
fifth. A version is not proposed in its first week. Every third-party
module stands at one version across the workspace, so one pull request
raises a group's requirements in every module that names them, directly
or indirectly.

The bot is given the workspace's modules in dependency order, a module
after every module it requires, and updates each with the ones before it
already changed. `scripts/updates.sh bot-sync` writes that list from
`go.work`: run it after adding, removing or moving a module. CI's
`updates` step and the commit gate fail while the list and `go.work`
disagree, and a `go.mod` beside the workspace fails
`TestEveryGoModuleIsUpdatedOrExcused` until it is in `go.work` or named
in that test with its reason.

When one of the bot's pull requests is red:

- **The `updates` step says a module is not tidy.** The update left that
  module behind; the step prints which, and the lines that differ. Run
  `make tidy` on the pull request's branch and commit what it changes.
  `make updates-check` is the same check locally.
- **A build or a test fails.** The new version changed something the
  code, or a test, stood on. Fix it on the branch; or fix `main` first
  and bring the branch up to date with it.
- **To hold a dependency back**, name it under `ignore:` in the bot's
  file with the reason. That list is what the bot leaves alone today: the
  aontu and voxgig modules (held with the SDK work), the parts of
  `modernc.org/sqlite` that move only with it, and new major lines of the
  terminal libraries. Lifting a hold is deleting its line.

The knowledge graph does not go stale on an update: its freshness check
reads a `go.mod`'s module path and sibling requirements, nothing else.
The bot does not update the npm packages.

Nor does it see the two tools CI takes from other projects' releases:
the lint tool (the `lint-version` input of `.github/actions/setup`) and
elan, which fetches the Lean toolchain (the URL in the `spec` job of
`ci.yml`). Raising one is a change by hand in two places — the version
where it is named, and its files' checksums in
`scripts/pinned-checksums.txt`. CI fetches a release's file only through
`scripts/fetch-pinned.sh`, which fetches nothing that list does not hold
and keeps nothing but the file listed. `TestWhatCIFetchesIsPinned` fails
while a version and the list disagree, and
`TestCIFetchesOnlyThroughThePinnedFetch` fails a workflow or a script
that fetches a file any other way.

A vulnerability does not wait for Monday. The gate (`make vuln`) blocks
every pull request and runs over `main` in the daily build. The last
release has its own watch, `release-watch.yml`: every day it scans the
`release` branch with today's gate — the modules that release publishes,
which are what somebody has installed; its other modules do not load on
that branch, and are the daily build's, on `main`. A release cannot be
changed, so its health issue asks for a release that carries the fix; and
it is a workflow of its own because a release waits for a green daily
build, which a vulnerable last release must not hold back. `gh workflow
run release-watch.yml -f ref=release` runs the scan by hand, and reports
nothing.

### Transient tasks report progress

Every transient task — a corpus walk, a coverage run, a generator, a
sweep, a benchmark, a script an agent starts and waits on — produces
status output while it runs, even if minimal, **at least every 30
seconds**, and gives a **percentage-complete estimate** whenever one can
be made (rows walked of the total, files done of the list, the phase
reached of the phases known). A task that goes quiet for longer than
that is indistinguishable from one that has hung, and the person or
agent watching it has to guess whether to wait or kill it. When the work
has no natural unit to count, print the phase and the elapsed time; when
it runs under `go test`, log through `t.Logf` under `-v` (the langspec
gates print their per-gate lines this way) or write a progress line to
stderr. This applies to new tools and to the tasks an agent runs by hand:
a long command an agent backgrounds still owes the log it watches a
heartbeat.

A command that prints only at its end is run through
`scripts/with-heartbeat.sh <label> <command…>`, which says on stderr
every 20 seconds that it still runs and for how long, and passes the
command's output and status through (`make -C kg graph` and `make -C kg
test` do, each over a minute of one program computing). The commit gate
keeps its own, through every lane.


## Working in the code — module deep guides

The detailed, **must-read** conventions live next to the code they govern.
Read the relevant one before changing that module:

| Area | Guide |
|------|-------|
| Engine kernel — types, values, signatures, matching, the step loop | [core/go/CLAUDE.md](core/go/CLAUDE.md) |
| Type checker — the analysis pass, carriers, check-mode diagnostics | [check/go/CLAUDE.md](check/go/CLAUDE.md) |
| Base language layer — fundamental words, predefined content types | [basic/go/CLAUDE.md](basic/go/CLAUDE.md) |
| Pure words — the words that compute and change nothing, and the purity gate | [pure/go/CLAUDE.md](pure/go/CLAUDE.md) |
| Formats — the readers, the writers, the format registry's defaults, `boru:emitlang`, `boru:parselang`, `boru:parse` and the Unicode normaliser | [pure/format/go/CLAUDE.md](pure/format/go/CLAUDE.md) |
| Query languages — `boru:minilang`, the kinds `mini` runs (regexp, glob, jq, JSONPath, XPath and the others), and what a host gives them | [pure/query/go/CLAUDE.md](pure/query/go/CLAUDE.md) |
| Effects — the permissions model (`policy`) and the capability implementations (`capabilities`): files, environment, terminal probe, clock, HTTP and TLS; the capability slots and their accessors (the root package, `praxis`); the terminal toolkit's core (`tuikit`), the strict stack form and the shrinker (`stackform`, `modules/test/shrink`), the debug server (`debugserve`); the first words: `print` (`output`) and `__folder` and `__file` (`fileinfo`); the first native modules, `boru:rand` (`modules/rand`), `boru:time-util` (`modules/timeutil`), `boru:log` (`modules/log`) and `boru:io`, the file, stream and environment words (`modules/io`); the process model's words — processes, services and Patrun (`process`); `boru:net`, with fetch, the sockets, the codecs and TLS (`modules/net`); `boru:tui` and `boru:vault`, over the terminal and the vault a host registers (`modules/tui`, `modules/vault`); `boru:vm`, a program's source run in a sandbox, on a registry the host builds under the sandbox's policy (`modules/vm`); `boru:debug`, the debugging and introspection words, the modules it lists and the registry it disassembles on lent by the host (`modules/debug`); the loader of the modules a file holds, which `import` finds, reads and runs a file through (`loader`); the `help` and `describe` words, with the examples computed for a word defined after startup and the members a value of a type answers (`describe`); the scaffold of a native module written in boru, whose body runs on a home the host builds (`bodymod`), and the modules built on it, `boru:cli`, `boru:sift` and `boru:vault-tui` (`modules/cli`, `modules/sift`, `modules/vaulttui`), `boru:test`, the test and property-test runner with its assertions and coverage (`modules/test`), and `boru:repl`, the socket REPL, whose body imports `boru:net` and `boru:vm` (`modules/repl`) | [praxis/go/CLAUDE.md](praxis/go/CLAUDE.md) |
| The SQLite table store — the store a read of a table fills and `boru:query` reads, opened on first use, and the slot a host installs it in | [praxis/sqlite/go/CLAUDE.md](praxis/sqlite/go/CLAUDE.md) |
| The API words — `list`, `create`, `load`, `update` and `remove` over an SDK entity (and over a table or a record type), `boru:net`'s `prepare` and `direct`, and the SDKs, bound to the run, they reach a service through; `boru:model`, which builds a service's system model | [praxis/sdk/go/CLAUDE.md](praxis/sdk/go/CLAUDE.md) |
| The parser — source text to kernel values, and the never-invent-names rule | [parser/go/CLAUDE.md](parser/go/CLAUDE.md) |
| The embedding layer — the engine a Go program embeds boru with: the one recipe every registry is built by, the twin registry the static check runs on, the one error type made at the boundary, the session whose line is a transaction, and the REPL loop over it | [host/go/CLAUDE.md](host/go/CLAUDE.md) |
| The terminal — the line editor a host's REPL reads with, over chzyer/readline: what the library does that the module works round, the history file the module owns, the platforms, and the tests that drive it through a pseudo-terminal | [host/term/go/CLAUDE.md](host/term/go/CLAUDE.md) |
| Language layer — native words, modules, registry, the language as a host engine takes it, and the host's side of the capabilities | [lang/go/CLAUDE.md](lang/go/CLAUDE.md) |

A few rules from those guides that bite hardest when missed:

- **Never** add an entry to `ADR.md` unless a maintainer explicitly says so;
  design discussion is captured in `design/*.md`, not the ADR.
- **Record every non-uniformity in [NUR.md](NUR.md)** the moment one
  surfaces — in code review, in a design, or while coding and debugging.
  Recording is mandatory and needs no maintainer instruction; the
  *allowed* verdict does. A **Pending** record does NOT block the PR —
  it may stay open across many merges. The register's job is that a
  divergence is never lost or silently baselined.
- **Pair every positive test with a negative one** — assert what must be
  *rejected*, not just what passes.
- **Panics are forbidden** outside annotated init-time type registration;
  return errors instead.
- **Argument order is ONE rule, at every arity.** A call binds its
  arguments in signature order: matching fills positions from the
  **forward stack** (the tokens after the word, in written order) up to
  the signature's barrier, then fills the rest from the **value stack**
  in reverse (top of stack first). Two-argument words are **not** a
  special case and there is **no "swap form"** — that phrasing is a
  legacy misunderstanding; if you find it in a doc, fix the doc. Two
  consequences: all operands on the value stack gives Forth order, and
  all operands written forward gives written order — which for a
  non-commutative word reads backwards (`sub 1 3` is `2`, because `sub`
  computes `args[1] - args[0]`).
- **Infix form is the idiom for infix operators**: write `1 add 2`,
  `10 sub 3`, `n lte 1` — one operand on the stack, one forward — for
  every two-argument word common convention reads as an operator (`add`,
  `sub`, `mul`, `div`, `mod`, `pow`, `and`, `or`, `lt`, `lte`, `gt`,
  `gte`, `eq`, `neq`). Everything else takes forward form `f a b c`.
  Mind the operand order when converting: `sub 10 3` is `-7` while
  `10 sub 3` is `7` ([STYLE-GUIDE.md](STYLE-GUIDE.md) §S2).
- **Fewest square brackets in a signature**: `fn x:Integer Integer [body]`,
  not the five longer spellings of the same thing
  ([STYLE-GUIDE.md](STYLE-GUIDE.md) §S1). `boru fmt` only collapses the
  fully canonical form, so this one is on you (NUR088).


## Repository layout

| Path | What it is |
|------|------------|
| `cmd/go/` | The `boru` CLI / REPL (and the `help`/`describe` plumbing). |
| `lang/go/` | The language layer: public `lang` API + the `native` word library + loadable `modules`. Its registries are built by `host/go`'s engine, from the three pieces a host's CLI takes it in (`lang.Sets`, `lang.Grant`, `lang.Modules`). |
| `basic/go/` | The base language layer: fundamental words (stack, definition, control, type-generics) + predefined content types. Depends on core+parser only — not check, which it reaches through core-owned seams (ADR-013). |
| `pure/go/` | The pure words: the words that compute an answer and change nothing outside the run (arithmetic, Boolean, comparison, bytes, errors, sort, unify, function values, make, unpack, the type words, inspect, canon, the flex and XML words, the storage and accessor words, and the array and map words so far). Depends on the kernel only; `make purity-gate` holds it to the rule (ADR-017). |
| `pure/format/go/` | The formats: the readers a value is read from (text, lines, json, jsonic, csv, tsv, and the tabnas family's ini, json5, jsonc, toml, yaml, xml, zon, markdown and feed), the writers it is written as, and the format registry's defaults; `boru:emitlang` and `boru:parselang` (package `modules`), `boru:parse` (package `grammar`, over the tabnas ABNF reader) and the Unicode normaliser a host gives `boru:string-util` (package `normalize`, over `x/text`). Pure, over the kernel, `pure/go` and the tabnas readers; lang keeps the host's side, and adds the aontu parse kind. |
| `pure/query/go/` | The query languages: `boru:minilang` (package `modules`), the kinds `mini` runs — regular expressions, globs, jq, JSONPath, XPath over an Xml value and over a structure, formulas, the hex and binary Bytes literals, the Micron literals and brainfuck. Pure, over the kernel, `pure/go` and the query libraries (gojq, ojg, xpath, tabnas/expr); what it withholds — the Micron reader and jq's clock and time zone — a host gives it, as lang does. |
| `praxis/go/` | Effects: the permissions model (package `policy`: profiles, the built-in ones, compiling and composing them) and the capability implementations a host hands its runs (package `capabilities`: the file system — the operating system's, in memory, overlaid, a ZIP archive — the environment, the terminal probe, the clock, HTTP and TLS, the debugger's hooks), with the slots on a registry that hold them and the functions a host installs them by and a word reaches them through (the root package `praxis`); the terminal toolkit's core that `boru:tui` draws with (package `tuikit`: the backend a terminal implements, frames, layout, the widget renderer, a terminal in memory); and the machinery of two of its modules: a program in strict stack order with `boru:test`'s shrinker over it (packages `stackform` and `modules/test/shrink`), and the server and client `boru debug` attaches through (package `debugserve`); and its first words, each set in a package that imports only the kernel, so a host takes it without the rest: `print` (package `output`) and the source-location words `__folder` and `__file` (package `fileinfo`); and its first native modules, `boru:rand` (package `modules/rand`, over the kernel and pure's native-module kit, its seed the host's) `boru:time-util` (package `modules/timeutil`, over the kernel, the checker, basic's content types and pure's kit, its clock the host's) and `boru:log` (package `modules/log`, over the kernel, basic's content types, the permissions model and pure's kit, its clock and its sinks the host's); and `boru:io`, the file, stream and environment words (package `modules/io`, over the root package's slots, the capabilities, the permissions model, the checker, basic, pure's kit and `pure/format`'s formats); and the process model's words — processes, services and the Patrun table they route through (package `process`, over the kernel, the checker, basic and its content types, the root package and the permissions model); and `boru:net`, with fetch, the sockets, the codecs and TLS (package `modules/net`, over the root package's slots, the capabilities, the permissions model, the process model, the checker, basic and its content types and pure's kit, the client identities a program names the host's); and `boru:tui` and `boru:vault` (packages `modules/tui` and `modules/vault`, over the root package's policy, the permissions model, boru:net's gate and TLS identities, the checker, basic and pure's kit — `boru:tui` also over `tuikit` and the process model — the terminal and the vault a host registers); and `boru:vm` (package `modules/vm`, over the root package's policy, the permissions model, the checker and pure's kit, the registry each sandbox runs on the host's); and the loader of the modules a file holds, the two hooks of the kernel's module registry the module words leave to the host (package `loader`, over the root package's slots, the capabilities, the permissions model, `boru:io`'s read and formats, pure and `pure/format`; the registry a module body runs on the host's); and the `help` and `describe` words (package `describe`, over the root package, the capabilities, the loader, pure and its `help`); and the scaffold of a native module written in boru (package `bodymod`, over the kernel alone, the language a body runs on the host's) with the three modules on it, `boru:cli`, `boru:sift` and `boru:vault-tui` (packages `modules/cli`, `modules/sift` and `modules/vaulttui`, over the kernel, `bodymod` and pure's kit, the modules their bodies import offered by the host); and `boru:test`, a body on the same scaffold with its test words in Go (package `modules/test`, over the kernel, the checker, `bodymod`, pure's kit, `boru:rand`, `stackform` and the shrinker, the registry its shrinker replays a generator on the host's); and `boru:repl`, the socket REPL, a body on the same scaffold (package `modules/repl`, over the kernel, `bodymod` and pure's kit, its body importing `boru:net` and `boru:vm`); and `boru:debug`, the debugging and introspection words (package `modules/debug`, over the root package's slots, the capabilities, the checker, `describe`, `stackform` and pure's kit, the modules it lists and the registry it disassembles on the host's). Over the kernel, the parser, `pure` (the help index), `pure/format`, `fsnotify`, `x/sys`, `x/term` and `x/text`. No pure module may require it (`make purity-gate`), and no package of it links SQLite or udk (`test/go/tiergate`). |
| `praxis/sqlite/go/` | The SQLite table store (package `sqlite`): the store a read of a table (`boru:io`) fills and `boru:query`'s words read, its database opened on first use and closed by `Close` or once nothing holds the store; `Install`, `HostStore` and `SetHostStore` over praxis's slot `CapSQLite`. Over the kernel, praxis's root and `modernc.org/sqlite`, pure Go (sql.js under js/wasm). |
| `praxis/sdk/go/` | The API words (package `sdk`): `list`, `create`, `load`, `update` and `remove` over an SDK entity, an API descriptor, a table or a record type, installed as the set `praxis/sdk`, and `prepare` and `direct`, which `boru:net` takes from its host (`NetWords`); the SDKs the words make, which read their models through the run's files and send their requests through `boru:net`; `SetRegistry` and `SetSDK` over the kernel's `Manager` and `SDKCache` slots. Over the kernel, the checker, pure, praxis's root and `boru:net`, and voxgig/udk; not built for 32-bit platforms (voxgig/struct). Its package `model` is `boru:model`, which builds a service's system model with voxgig/model and aontu, over the kernel, pure and praxis's root; it links no udk, and builds for 32-bit platforms. |
| `host/go/` | The embedding layer (package `host`): the `Engine` a Go program embeds boru with — built from options (the sets of words, the modules, the streams, the limits, the static check), with the host's own words declared in a line each (`Command`), data bound in (`Bind`), source run under a context (`Eval`), and every failure one error type (`*core.BoruError`; `Report`, `ErrorText`, `ExitCode`); and the `Session` a host talks to it with a line at a time, each line a transaction. Package `repl` is the loop over a session: prompts, `/` commands, a script from a pipe, exit statuses, over a reader and a writer. Links the kernel — core, parser, check — and nothing else, which `test/go/tiergate` holds for both packages. |
| `host/term/go/` | The terminal (package `term`): the line editor a REPL built on `host` reads with — editing keys, a history kept in a file the host names, completion from the loop — with the answer for colour (`Color`) and Ctrl-C passed to the line that is running (`Interrupts`). An `Editor` for package `repl`, over `host/go` and chzyer/readline and nothing else, which `test/go/tiergate` holds; a module of its own so that a CLI with no REPL links no line editor. Builds for every platform, with no terminal behind it where the editor has none (js, wasip1). Its tests drive the editor through a pseudo-terminal on Linux; the daily build runs those that need no terminal (the history file) on macOS and Windows; the editor at a Windows console is compiled and linted, and no test runs it. |
| `check/go/` | The type-checker module: the analysis pass, carriers, and check-mode diagnostics. Builds on core alone. |
| `core/go/` | The interpreter kernel: values, types, matching, the step loop — the one execution path. Standalone (apd only); every other module builds on it. |
| `parser/go/` | The parser module: boru source text → `[]core.Value` (tabnas/jsonic lexer + the embedded declarative grammar). Depends on core alone. |
| `lang/spec/` | The executable language spec (TSV files). |
| `spec/` | The Lean specification of the kernel: `core/go` as total Lean functions, checked against `core/spec` and against `core/go` itself (`make -C spec check`). The core only — nothing above it. |
| `calc/go/` | A small calculator built on `core` + `parser` (learning example). |
| `examples/go/` | A CLI on each tier, 0 to 5, from the kernel alone to the whole language — the code of [examples/README.md](examples/README.md), "Building a CLI on boru". Every one is built on `host/go`; `tier2 --repl` is a REPL on its loop, and `terminal` is that REPL at a terminal, with the editor of `host/term/go`. Tested; tiers 0 to 3 are held static by `test/go/tiergate`; built for every platform by `make tiers`; not published. |
| `wpg/` | The wasm web playground. |
| `test/` | Shared TSV spec-runner scaffolding and HTTP fixtures. |
| `kg/` | The project knowledge graph: an evidence-backed boru pipeline and its generated bundle. |
| `utils/` | A coreutils subset written in boru — real programs that prove the CLI story (argv, exit codes, streams, baked permissions). |
| `design/` | Internal design notes and proposals (historical record). |
