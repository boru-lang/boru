# boru as a base layer for command-line tools — plan

**Status:** open proposal, nothing here is built. Written 2026-12-02
against main at `e5b86f7`.

**Scope.** A Go program that builds *its own* command line on boru: it
links the engine as a library, registers its commands as words, and lets
its users type boru at it. `voxgig/sdkgen` generates such programs today,
against an old pin of a module path that no longer exists. The other
route — a CLI *written in boru* and packaged by `boru build` — is
`CLI-PROGRAMS.0.md` / `.1.md`; the two share the feature sets of §3 and
nothing else in this note.

**Evidence.** Every number was measured on this tree. Those marked † came
from two review sub-agents' scratch tools and were not re-run by hand;
the rest were. Appendix A says how to reproduce them.

---

## 0. The short version

Five things stand between this tree and "build your CLI on boru":

1. **Nothing is published.** No current module has a tag (the only tag
   in the repository is `eng/go/v0.0.1`, a path that is gone).
   `core/go` resolves by pseudo-version; `parser/go` does not resolve at
   all (its `go.mod` requires `core/go@v0.0.0` behind a `replace`). No
   module zip carries a licence.
2. **There are two sizes and a gap.** core + parser is 7 MB with no
   words; `lang.New()` is 36 MB over 46 linked modules with everything.
   The one step between, `basic`, adds definitions and control flow and
   has no arithmetic, comparison or string word — `if` has nothing to
   test.
3. **Embedding is a ritual, and the bridge loses data.** Six calls in
   the right order, then two more for every line; a Go map comes back in
   a different key order on each call; there is no JSON in or out; a run
   cannot be cancelled.
4. **A typed line can end the host's process.** Three programs do it
   (§2.4). The step limit does not bound a run. Printed values carry
   their escape sequences to the terminal.
5. **The toolchain is out of support.** Every `go.mod` says Go 1.24.7;
   the supported releases are 1.26 and 1.27. A full build on 1.24.7 has
   41 reachable known vulnerabilities, 40 of them the standard
   library's; on 1.27.4 it has one (`golang.org/x/text`).

The plan is two releases:

- **R1 — "publishable"** (`v0.1.0`). The tree as it is, made correct to
  depend on: licence, supported Go, the vulnerable dependency, the
  process-ending programs, the bridge, documentation, and a release
  check that builds a consumer from outside the repository. Then move
  sdkgen onto it.
- **R2 — "base layer"** (`v0.2.0`). The work this note is about: the
  pure-computation tier and feature sets (§3), an embedding API (§4), a
  REPL library (§5), run bounds and cancellation (§6), the dispatch cost
  (§7).

§1 lists what needs your ruling; R1 can start once D1, D2, D4 and D6
are settled, and nothing is tagged without a separate go-ahead. §11 is
the work, in order.

---

## 1. Decisions needed

Each has a recommendation; the plan below assumes it.

| # | Decision | Recommendation |
|---|---|---|
| D1 | One release or two | **Two.** R1 is small and unblocks sdkgen now; the split and the API can then change under `v0.x` without a consumer pinned to a commit hash. |
| D2 | Version numbers | **One number for all modules, starting at `v0.1.0`.** The script bumps each module's patch independently from `v0.0.1`; a consumer should be able to say "boru 0.1.0". Patch releases never break; a minor may, until `v1`. |
| D3 | How `lang` is broken up | **Two new modules and packages for the rest.** `std/go` holds the pure words and carries no third-party module beyond the kernel's; `host/go` holds the embedding API and the REPL. Everything else becomes feature-set packages *inside* `lang/go`, and a heavy family (SQLite first) is extracted into its own module only when a consumer needs it out of their `go.mod`. This adds a layer to ADR-013 (`core ← basic ← std ← lang ← cmd`), which needs your instruction to amend. Alternative: packages only, no new module for the pure words — cheaper to release, but the "no third-party code" guarantee is then a CI check rather than a `go.mod`. |
| D4 | Minimum Go | **`go 1.26.0` in every `go.mod`; CI on both supported releases, 1.26 and 1.27.** Every module's tests pass on 1.27.4 today (§9). |
| D5 | Behaviour changes that come with the hardening | Each is a language or API change and each has a register record: the parser refuses unclosed `[` `{` and backtick (NUR530); `FromNative` sorts keys and lifts by kind (NUR532); the run gets a budget no scope restarts (NUR529); `canon` escapes control characters (NUR531). **Accept all four**, the parser one in R2 with its corpus rows. |
| D6 | Process-ending programs | NUR528 is new; NUR498 and NUR527 are recorded and await a ruling. **Refuse with a boru error in all three, in R1.** |
| D7 | A shim for the old `eng/go` path | **No.** The old pseudo-version keeps resolving from the proxy; the one known consumer is ours to move. |
| D8 | Names | `std` and `host` are working names. `host` is the word the code already uses for the embedding program (`SetHostPolicy`, "hosts set it via `lang.Options`"). Alternatives: `prelude` or `pure` for the first, `kit` or `embed` for the second. |
| D9 | The REPL's line editor | **`golang.org/x/term`** (the Go team's; line editing, history, completion callback; needs only `x/sys`), behind an interface so it can be swapped. boru's own REPL uses `chzyer/readline` v1.5.1, last released in 2022. |

---

## 2. Where the tree stands

### 2.1 The one consumer

sdkgen's generated CLI pins `github.com/boru-lang/boru/eng/go` at a
pseudo-version from August. Ported to this tree it needs two import
paths (`eng/go` → `core/go`, `eng/go/parser` → `parser/go`) and three
edits (`v.Parent` is now a method). Twenty-four command lines then
behave as before, except that maps print their keys in a different
order from run to run (NUR532). The old pin also dragged `lib/pq` and
`tabnas/debug` into the consumer; the new modules do not.

### 2.2 The sizes there are today

A real `main` at each size, built with Go 1.24.7, cgo at its default:

| built from | binary | stripped | linked | third-party modules | whole-process start | words |
|---|---|---|---|---|---|---|
| core + parser, one host word | 7.1 MB | 4.8 MB | static | 4 (`apd`, tabnas ×3) | 3.9 ms | 0 |
| + `basic.Register` | 8.9 MB | 6.0 MB | **dynamic** | 4 | 5.9 ms | 39 |
| `lang.New()` | 36.3 MB | 25.1 MB | dynamic | 41 | 14.9 ms | 175† (530† signatures), 32† importable modules |
| the `boru` CLI | 43.1 MB | — | dynamic | — | 20.9 ms | the same |

`/bin/true` starts in 1.1 ms on the same machine and an empty Go
program in 1.2 ms. Where the rest goes:

- **Package initialisation, before `main` runs** (`GODEBUG=inittrace=1`):
  1.6 ms for core alone, of which **1.0 ms and 577 KB is
  `cockroachdb/apd`** building its tables and 0.5 ms core's own; 2.0 ms
  with `basic`; 4.8 ms over 133 packages for `lang` — `apd` 1.0,
  `tabnas/markdown` 0.6, `lang/native` 0.5, `aontu` 0.4, core 0.4,
  `lang/modules` 0.3, `gojq` 0.2.
- **Building the registry:** 18 µs for core, 0.55 ms more for `basic`.
  `lang.New()` takes 3.5–4.7 ms the first time and 2.0 ms after. Its
  profile is registration and nothing else: each append to a word
  re-sorts that word's whole signature list (41% of the samples), and
  the keyword forms of `def` are synthesised eagerly (31%). The SQLite
  store, the module resolver, the udk manager and the help hook do not
  register in it.
- **The first parse and evaluation:** 0.4–1.3 ms (the parser is built on
  first use).

`basic` turns the binary dynamic because its content types (`Emailon`,
`Ipon`, `Macon`, `Urlon`, …, `basic/go/micron.go`) import `net`,
`net/mail` and `net/url`, and `net` brings the cgo resolver: a CLI that
links `basic` is no longer a static binary unless its builder knows to
set `CGO_ENABLED=0`. `net/mail` and `net/url` are also where the five
reachable standard-library vulnerabilities of a 1.24.7 `basic` build
sit.

### 2.3 What each dependency family weighs

A program that does nothing but import the family, over an empty
program's 1.8 MB. Lower bounds, and not additive (they share the
runtime and each other):

| family | adds | modules linked | notes |
|---|---|---|---|
| `voxgig/udk` (the SDK entity words) | 8.8 MB | 2 | brings `net/http` and `crypto/tls`; `lang.New()` builds a udk manager on every construction |
| `modernc.org/sqlite` | 6.6 MB | 9 | a store is created on every `lang.New()` |
| `net/http` + `crypto/tls` alone | 2.8 MB | 0 | |
| `voxgig/model` | 2.6 MB | 9 | |
| `rjrodger/aontu` | 2.5 MB | 8 | |
| `gojq` + `ojg` + `xpath` | 2.3 MB | 4 | |
| the tabnas format parsers (13) | 2.0 MB | 16 | |
| tabnas `abnf` + `expr` | 1.9 MB | 6 | |
| `voxgig/struct` | 1.2 MB | 1 | five list words go through it (§3.4) |
| `x/text` (normalisation, two encodings) | 0.1 MB | 1 | |
| `lang/go/native` (the one package) | 25.4 MB | 39 (34 third-party) | nothing in it can be imported without all of it |

### 2.4 Defects found by this review

Reproduced by hand unless marked †. The first five are recorded in
`NUR.md`.

| | What | Where it bites a CLI |
|---|---|---|
| NUR528 | `def f fn [[n:Integer][Any][ do [ f n ] ]] f 1` ends the process: Go `fatal error: stack overflow`, exit 2, after 6 s. Seven other spellings of the same recursion get `evaluation_limit` or `tape_exhausted`. | one typed line kills the host; with NUR498 (a type-parameter bound) and NUR527 (a store written into itself: out of memory), three programs do |
| NUR529 | The step limit bounds a scope, not the run. With the limit at 100,000, `for [0 3000] [ print (for [0 10000] [ 5 drop ] 5) ] 7` runs some thousand times the limit (46 s) and finishes. | a host cannot bound a script; and a run takes no deadline and cannot be cancelled |
| NUR530 | `[1 [2 {a:3` parses as `[1 [2 {a:3}]]`; `(1 2` and `'abc` are errors. | a REPL cannot tell unfinished input from finished; a truncated script runs |
| NUR531 | `canon` and the value print write control characters raw: the ESC byte reaches the terminal, and `canon`'s output does not parse back. The JSON-like print is not JSON. | terminal escape injection from any outside data; no safe way to quote a string into source |
| NUR532 | `core.FromNative`: map keys in random order; `[]int`, `map[string]int`, structs and `json.Number` become *strings*; `uint64` wraps negative; never an error. | silent wrong data from host to script |
| — | Dispatch cost grows with the value stack: 8.6 µs a call with 100 values below it, 740 µs with 16,000 (16,000 calls: 11.8 s). `EffectiveResolved` walks back to the nearest open paren on every call. Open item 4 of `INTERPRETER-PERF-HANDOVER.0.md`. | scripts that build a result list go quadratic |
| — | After a host word panics inside a function body, the run returns `internal_error` and the function's parameter stays bound in the session. Under `core.New` (not `NewTop`) the panic reaches the host. | a REPL session is corrupt after one host bug |
| — | `core` reads `BORU_NO_STRICT_BARRIER` from the environment at package init; set, it changes how arguments bind, process-wide. | a user's environment changes the host CLI's grammar |
| — | The kernel writes tape-pressure warnings to `os.Stderr` (the registry's default `ErrOutput`). | a library printing under the host's own output |
| — | An unterminated 1 MB string produces a 4 MB error message; a source nested a million deep takes 5–6 s to refuse. | diagnostics a terminal cannot show |
| — | No 32-bit build: rank constants in `core/go/typetable.go` overflow `int` (linux/386, linux/arm). | no Raspberry-Pi-class or 386 CLI |
| — | Registration order fails silently: with the scalar defaults installed before the arithmetic words, `sub`…`pow` keep 1 of 6 signatures; with the keyword forms built early, `def` keeps 3 of 47; `r.Err()` is nil both times†. A file-imported module's registry carries every signature twice (`def`: 95)†. | the hazard any finer-grained registration must remove first |
| — | `lang.New()` with no policy allows everything, and always installs the OS file system and a SQLite store. | an embedder gets full ambient authority by default |

What the kernel gets right, and the plan keeps: `core`, `parser` and
`basic` make no file-system, network or subprocess call, and have no
`os.Exit`, no logging, no `unsafe` and no cgo of their own†; hostile
input (deep nesting, huge literals, control bytes,
invalid UTF-8, runaway loops) produced an error every time except the
cases above; one registry per goroutine is race-free† (0 reports under
`-race`; a shared registry gives 1,420†, as `fork.go` documents).

---

## 3. Feature sets and tiers

### 3.1 Three rules

1. **A feature set is a function** `func(*core.Registry) error` that
   installs its words, exported by the package that implements them. A
   host lists the sets it wants. Nothing else is linked.
2. **Packages follow features; modules follow dependencies.** A new
   package costs nothing to release. A new module costs a tag, a CI
   lane, a coverage floor and a place in the knowledge graph, so it is
   made only where it takes third-party code out of a consumer's
   `go.mod` or gives a tier a dependency list a reviewer can read.
3. **What is linked and what is allowed are separate.** Linking is
   decided at build time by the sets a host imports. `lang/go/policy`
   (which depends only on the parser) restricts words and modules at
   run time, per registry, at any tier — one binary can offer a
   locked-down mode.

### 3.2 The tiers

| tier | a host gets | sets | lives in | third-party code |
|---|---|---|---|---|
| 0 commands | literals, lists, maps, groups, its own words | — | `core`, `parser` (+ `host`) | `apd`, tabnas parser ×3 |
| 1 scripting | definitions, functions, generics, `if` `case` `for` `while` `do`, stack words | `basic` | `basic/go` | the same |
| 2 computation | arithmetic, comparison, logic, strings, lists, maps, access (`get` `dot` `set`), types and conversion, sorting | `std` | **`std/go`** (new) | the same — the guarantee of the tier |
| 3 data | formats (JSON, YAML, TOML, CSV, XML, …), struct utilities, query languages, encodings | `lang/…/format`, `struct`, `query`, `text` | `lang/go` | tabnas family, `voxgig/struct`, `gojq`, `ojg`, `xpath`, `x/text` |
| 4 system | files, environment, clock, processes, HTTP, SQLite, logging, modules from files | `lang/…/io`, `net`, `sqlite`, `process`, … | `lang/go` | the rest |
| 5 everything | today's `lang.New()` | all | `lang/go` | all |

Tiers are presets over sets, not a ladder a host must climb: a host may
take tier 0 plus the `math` and `compare` sets and nothing else.
Orthogonal to all of them: `check` (the static checker, core-only) and
`policy`.

Tiers 0–2 have **no ambient authority by construction**: the code that
opens a file or a socket is not in the binary. That is the property a
CLI builder is buying, and CI will assert it (§3.6).

### 3.3 The mechanism

A small addition to `core.Registry`:

- `Install(name, fn)` runs `fn` once per registry per name and records
  the name. A set installs its own prerequisites through it, so the
  order a host lists sets in does not matter.
- Finishing steps — the two real order constraints today, the scalar
  defaults on `add`…`pow` and the keyword forms of `def` — are
  registered as steps that run when the registry is marked ready, and
  again if a set is installed afterwards. A missing prerequisite becomes
  an error instead of dropped signatures.

This rests on something the inventory measured: `RegisterNativeFunc`
*appends* to an existing word and sorts by specificity, and over 300
random orderings of the other 36 registration steps every word's
signature list came out identical†. So `add` can be assembled from the
number set, the bytes set and the service set independently, and
`get`/`dot` from one set per receiver. Once-per-registry installation
also removes the doubled signatures in file-imported modules.

The 32 native modules (`boru:math-util`, `boru:io`, …) are a static map
that `lang.New` always installs whole, so every builder is linked. The
resolver becomes a list a host passes; `lang.New` passes all of them. A
module's words can be installed either way from the same table: flat
into the registry (`upper` as a bare word at tier 2) or behind `import`.

### 3.4 What moves where

From the inventory of `lang/go/native/register.go` (175 words†):

| goes to | groups (today's slice names) |
|---|---|
| `basic` (already there; split into sets) | stack, definition + const + keyword forms, generics, control. **Content types move to their own package and set**, so that `basic`'s root stops importing `net`, `net/mail` and `net/url`: tier 1 becomes static, and the parsers that carry the standard library's advisories are linked only by a host that asks for them. |
| `std` — pure, nearly closed at file level already† | math and scalar defaults; boolean; comparison; storage (`set del get dot context`); accessor; unpack; valof/apply; type words, `make`, `inspect`, `canon`, `unify`, `behave`; arrays; maps; sort; the list half of `Natives` (`size push pop flatten filter join walk quote word`); bytes; flex and xml nodes; `raise`; `print` (it writes only to the host's writer); macros as an opt-in set (they include run-time `parse`); help and describe (the `help` sub-package imports only core); and the words of `string-util`, `logic-util`, the bitwise words, `array-util`, `math-util` |
| `lang` sets | modules (`module import export`, file modules, the resolver); file info; processes; services; the SDK entity words (`list create load update remove`, on `voxgig/udk`), which today sit in the default registry beside the list words; patrun (until it is looked at: it may be pure); file I/O; formats; fetch/net/TLS; SQLite and query; log; time; env; tui; vault; test; report; debug; the parsing mini-languages |

Three things stand in the way of `std`, all inside `lang/go/native`:

- **It is one package** — 115 of its 125 files depend on its alias
  file†. The move is done by slices: each group moves to `std` and
  `native` keeps an alias for it, so `lang`'s own surface does not
  change while the work is in flight.
- **Shared word tables.** `get`/`dot` are one signature list with seven
  receivers (Store, Module, Class, SDK resource, Xml, Node, Micron).
  They split by receiver, which the append rule allows.
- **Five list words reach `voxgig/struct`** through a
  convert-to-Go-and-back helper (`pad`, `slice`, `flatten`, `join`,
  `filter`), and `normalize` reaches `x/text`. The five are
  reimplemented on values (they are small); `normalize` goes to a
  tier-3 `text` set — its package is where the one open vulnerability
  is.

### 3.5 Defaults for an embedder

`lang.New()` keeps its behaviour: every set, the OS file system, a
SQLite store, no policy. The embedding API (§4) starts from the other
end — no sets, output discarded, no capability — and a host adds what it
means to offer.

### 3.6 Acceptance

- `std/go/go.mod` requires only boru modules, `apd` and the tabnas
  parser family; a CI step asserts it from `go list -deps`.
- A tier-2 host is a static binary with cgo enabled, within 3 MB of
  tier 1, and starts in under 8 ms.
- `govulncheck` is clean at tiers 0–2 on every supported Go.
- The default registry is unchanged: the same words and, per word, the
  same ordered signature list before and after each slice (the
  inventory's comparison tool, kept as a test), and the whole langspec
  corpus passes.
- Each set installs alone with its declared prerequisites and passes
  its own spec rows.

---

## 4. The embedding API (`host`)

### 4.1 What it replaces

Today: `NewRegistry` → `RegisterNativeFunc` (a struct of a struct, with
a barrier position) → `Err` (first error only) → `SetParseFunc` (a field
nothing in the kernel reads†) → `InitRootContext` (not idempotent†) →
`MarkReady` → then per line `parser.Parse` and `core.NewTop(r).Run`,
`NewTop` and not `New` because only one of them contains panics. Then
`v.String()` to print, and `Render` on the error if it happens to be a
`*BoruError` — a handler's plain error and some parse errors are not†.

`lang.Boru` already hides this for the whole language. `host` is the
same idea at the bottom of the stack, usable at every tier, and
`lang.Boru` is rebuilt on it so that a builder who starts at tier 0 and
ends at tier 5 changes a list of sets and no call.

### 4.2 Shape

A sketch — the names are settled in the implementing change:

```go
eng, err := host.New(host.Options{
    Install: []host.Set{basic.Install, std.Install}, // tier 2
    Out:     os.Stdout,                              // where `print` goes; default: nowhere
    Limits:  host.Limits{Steps: 5_000_000, Depth: 2_000, SourceBytes: 1 << 20},
    Check:   true,                                   // static check before each run
})
eng.Command("load", host.Args(core.TString, core.TMap), func(c *host.Call) error { … })
eng.Bind("input", value)                             // host data as a named value
res, err := eng.Eval(ctx, strings.Join(os.Args[1:], " "))
```

The rules it holds to:

- **`context.Context` first.** Cancellation and deadlines reach the step
  loop (§6.3).
- **No ambient effect.** Nothing is read from the environment, nothing
  written to the process's streams, unless the host passed the stream.
- **One error type.** Every failure, the parser's included, is a
  `*core.BoruError` with a code; `errors.As` always works, `Unwrap`
  reaches a handler's own error and `context.Canceled`; `host.ExitCode`
  maps it to a process status.
- **A host word is declared in one line**, forward-form by default (the
  style rule for everything that is not an operator), with the
  optional-trailing-map pattern sdkgen writes by hand.
- **Not safe for concurrent use**, and said so: one engine per
  goroutine, which is measured race-free.

### 4.3 Data in and out

- **JSON.** `host.FromJSON` decodes a stream straight to values:
  key order kept, integers exact (no detour through `float64`), no
  intermediate `any` tree — today a 1.1 MB sample costs
  `json.Unmarshal` (21.6 ms) plus `FromNative` (20.6 ms and 290,000
  allocations). `host.ToJSON` writes strict JSON in key order,
  and is what a `--json` flag prints.
- **The Go bridge** (NUR532, in R1): sorted keys, slices and maps lifted
  by kind, `json.Number`, an error-returning variant for shapes with no
  boru value, a depth guard against cyclic Go data.
- **Printing.** One renderer for results with control characters
  escaped (NUR531), used by the REPL and available to hosts.

### 4.4 Arguments are data

sdkgen evaluates `strings.Join(os.Args[1:], " ")`. That is right for the
words a user types and wrong for the values a *script* passes:
`mycli load "name:'$NAME'"` is the SQL-injection pattern, and today
there is no correct way to quote `$NAME` (NUR531). The API provides
both halves: `host.Quote` (a literal that always reads back), and
binding — `Bind`, with a ready-made flag parser for
`--arg name=text`, `--json name=<json>` and `--file name=path` that a
host can adopt, in the manner of `jq --arg`. The guide's rule: text
from outside is bound, never spliced.

### 4.5 Acceptance

sdkgen's generated `main` and `words` fragments are rewritten on `host`
and lose the ritual; the same three example programs (tiers 0, 1, 2)
live in the repository, are built by CI, and are built again by the
release check from the published modules.

---

## 5. A REPL for the consumer's CLI

boru's own REPL (`cmd/go/internal/repl`) cannot be reused: it is
internal, and its package closure pulls 82 non-standard packages†
against 6 for core + parser. It also lacks what a consumer's REPL
needs: no multi-line input, no completion, no interrupt (by reading,
not exercised: Ctrl-C during an evaluation ends the process), each line
parsed twice†; and the HOWTO documents `:check` and `:trace on`, which
do not exist†.

Three layers, each usable without the next:

1. **`host.Session`** — what any long-lived front end needs, terminal or
   not. Definitions persist across lines; the value stack persists if
   the host asks (calc-style) or is shown and dropped; a line is a
   transaction — a failed line's definitions are rolled back
   (`Defs.SnapshotEntries` / `RestoreEntriesSnapshot` exist and are
   unused) and its frames unwound, the panic path included; `Cancel()`
   is callable from a signal handler; completion candidates come from
   the registry's names plus the host's meta-commands.
2. **`host/repl`** — the loop over an `io.Reader` and `io.Writer`:
   prompt and continuation prompt, meta-commands (`/help`, `/quit`,
   `/describe`, `/stack`, and the host's own), result and error
   rendering (the kernel's `BoruError.Render` already draws source
   excerpts), script-from-stdin with the same semantics, exit codes. No
   dependency; testable with a string and a buffer, as the current
   REPL's tests are.
3. **`host/term`** — the terminal: line editing, history in a file the
   host names (lines starting with a space are not recorded), tab
   completion, colour decided from `NO_COLOR` and whether the stream is
   a terminal, Ctrl-C wired to `Cancel()` during an evaluation and to
   "clear the line" at the prompt, Ctrl-D to leave. On `x/term` (D9).

Two kernel changes make it possible, both wanted for their own sake:

- **Unfinished input** (NUR530). The parser refuses an unclosed list,
  map or backtick string as it refuses an unclosed group, and every
  such refusal says the input *ended inside an open structure*. The
  REPL reads that as "show the continuation prompt".
- **Cancellation** (§6.3).

boru's own REPL then becomes a client of these layers with the full
registry, and the HOWTO is corrected.

---

## 6. The kernel: robustness and security

### 6.1 Who supplies the source

- The CLI's **user**, at the command line or the prompt. Trusted as
  themselves; what they are owed is that no line crashes, hangs or
  garbles the terminal.
- A **script** interpolating values it did not write. §4.4.
- **Data from outside** (a service's answer, a file) carried in values
  and printed. It must not reach the terminal as control sequences, and
  must never be evaluated — the bridge makes values, not source, and
  the API must make binding easier than formatting.
- A **file the CLI loads** (an rc file, an alias file). The host's
  decision; the guide says not to evaluate one found in the working
  directory without consent.
- At tiers 4–5, **scripts with capabilities**. `policy` exists for
  this and is implemented (`PERMISSIONS.10.md`); the gap is the default
  (§3.5).

### 6.2 No program ends the process (R1)

- NUR528: count nested body runs at the one place they all pass
  (`runPooledParts`) and refuse past a depth the Go stack is measured to
  hold, with `evaluation_limit`.
- NUR498 and NUR527: refuse the bound that reaches itself, and the
  store written into itself (both await your ruling on the verdict).
- The bridge refuses cyclic Go data instead of recursing.
- A **survival lane** in the daily fuzz: generators aimed at what the
  three known cases share — recursion through a body-running word, a
  structure that reaches itself — with each program run in a child
  process, so that a death is one finding and the run goes on. All
  three were found by reading and probing; none by the fuzzers.

### 6.3 Bounds a host can set (R2)

- **Steps for the run** (NUR529): the scopes stay; one count for the
  whole run is charged beside them and nothing restarts it. Unset by
  default, so existing programs are unaffected.
- **Depth**: the R1 guard, as an option.
- **Deadline and cancel**: `RunContext`. The step loop polls the
  context every thousand steps or so (a counter and a branch per step);
  sub-engines share it. This is also the only *time* bound — steps are
  not seconds (2.5 million a second here).
- **Source size** and **nesting**: a byte limit before parsing, and the
  nesting limit applied while lexing rather than after 5 s of work.
- **Diagnostics**: a source excerpt is capped per line and in total, and
  escaped.

### 6.4 Output (R2)

NUR531 in full: `canon` escapes every character the parser refuses; the
value print quotes as `canon` does; the JSON print writes JSON; error
excerpts escape control bytes.

### 6.5 Library manners (R2)

- The environment switch goes (its own comment says "transitional;
  slated for removal"), or becomes a registry option.
- Warnings go to a hook; the default for a registry a host builds is
  silence.
- The panic path unwinds as the error path does; `Parse` contains its
  own; the facade never exposes the uncontained constructor.
- `Err()` joins every registration error; `InitRootContext` is
  idempotent; the id seed is per registry rather than process-wide.
- The global type table is documented as init-time only, and
  `RegisterType` is guarded.

---

## 7. The kernel: performance

For a CLI the costs that matter are start-up, the per-command path, and
moving data across the bridge.

- **Dispatch** (the one real defect). Keep the position of the nearest
  open group as groups open and close, so that the resolved view is
  read rather than searched, and bound the forward-argument scans the
  same way. Target: the cost of a call does not depend on the stack
  below it — `echo 1 ;` × 16,000 at under 12 µs a call (from 740) —
  held by a benchmark with a ceiling.
- **Start-up** (§2.2 has the breakdown). Three separate costs:
  *registration* — sort a word's signatures once, when the registry is
  marked ready, instead of on every append, and build the keyword
  forms of `def` on first use; target: `lang.New()` under 1 ms from 2.0–4.7.
  *Package initialisation* — only not linking a package removes its
  share, which is what the tiers do (4.8 ms for `lang` against 1.6 for
  the kernel). *The kernel's own floor* — 1.0 ms of every boru process
  is `apd` building tables it may never use; propose lazy tables
  upstream, and look at core's own 0.5 ms. Target: a tier-0 process
  starts within 1.5 ms of an empty Go program (2.7 today).
- **The bridge.** §4.3. Target: JSON to values within 1.3× of
  `json.Unmarshal` alone; values to JSON within 1.5× of `json.Marshal`.
- **Parsing** runs at 2 MB/s and allocates some 340 bytes per source
  byte (1.0 MB of source: 564 ms, 337 MB). That is fine for command
  lines and wrong for data, and the answer for data is §4.4 — bind it,
  do not parse it. Parser throughput itself is tabnas's and is not on
  this plan's critical path (ADR-014: upstream first).

---

## 8. The modules as Go libraries

| | Today | Change |
|---|---|---|
| Licence | `LICENSE.md` at the root. The `go` command copies a root licence into a nested module's zip only when it is named exactly `LICENSE`; the `core/go` zip has none, so pkg.go.dev will show no documentation and licence scanners will flag every module. | Rename to `LICENSE`; the release check opens each published zip and asserts it is there. |
| Resolution | `replace` lines in every `go.mod` but core's; siblings required at `v0.0.0`. | The release script already strips and pins; R1 is the first run of it. |
| Versions | Independent patch bumps from `v0.0.1`; no way to ask for a minor. | One version for all modules, given to the script (D2). |
| Go version | `go 1.24.7`, out of support. | D4. No `toolchain` lines. |
| Documentation | No package comment on `core`, `parser` or `lang`; no `Example` function anywhere; no README in any module directory (pkg.go.dev shows the module's own). | Package comments; a README per published module; `Example` tests for the embedding path at each tier — compiled and run by CI, so they cannot rot. |
| Surface | `core`: 1,058 exported top-level names, 470 methods, 493 fields, one package, no `internal/`†. `basic`: 638, mostly re-exports†. | Not reduced in this plan. `host` is the supported surface; `core` is documented as the kernel, free to change under `v0`. The release workflow prints an API diff (`apidiff`) so a break is seen before the tag. |
| Tests from the module cache | `core/go` and `basic/go` tests read `../spec`, which is outside the module zip: `go test` of the dependency fails. | Corpus tests skip when the corpus is absent. |
| Linkage | tier 1 is dynamic (§2.2). | §3.4. |
| Platforms | kernel tiers build for linux, darwin, windows (amd64, arm64), freebsd, js/wasm and wasip1; nothing builds for 32-bit. | Fix the constants; a CI job cross-compiles the tier examples for the supported list, which the READMEs state. |
| Concurrency | stated only in `fork.go`'s comments. | In the package documentation, with the race test that backs it. |
| Import paths | `…/core/go` holds package `core` — unusual for Go, deliberate for a repository with a `ts` beside each `go`. | Kept. |
| Consuming between releases | after R1, `go.mod` files on main pin siblings to the last release, so a pseudo-version of one module does not bring matching siblings. | Documented: consume tags. |

---

## 9. Toolchain and dependencies

**Go.** The supported releases are 1.27 (1.27.4) and 1.26 (1.26.11).
On 1.27.4 every module's tests pass — core, parser, check, basic, the
13 packages of `lang`, the 41 of `cmd` — and core, parser, check and
basic build and vet clean on 1.26.11. CI takes its Go version from
`lang/go/go.mod`, so it builds with 1.24.7, and its vulnerability step
is advisory: what it finds is the standard library's, as its comment
says.

`govulncheck` on built binaries, database of 2026-11-24:

| binary | built with 1.24.7 | built with 1.26.11 or 1.27.4 |
|---|---|---|
| core + parser | 0 reachable | 0 |
| + basic | 5 (`net/mail`, `net/url`) | 0 |
| `lang.New()` | 41 (40 standard library, 1 `x/text`) | **1**: GO-2026-5970, `x/text`, an infinite loop in `unicode/norm` on invalid input; fixed in v0.39.0 (`lang` pins v0.21.0) |
| the `boru` CLI | 43 | 1, the same (it resolves `x/text` v0.30.0); 19 more in `x/crypto` v0.43.0 are required but not reached |

**Dependencies.** 73 of the workspace's 121 modules have newer
versions. In the order the plan takes them:

1. **R1, no behaviour risk:** `x/text` → v0.44.0 (the open
   vulnerability), `x/sys`, `x/term`, `x/net`, `x/crypto`; `gojq`,
   `ojg`, `xpath` (patch releases); `go mod tidy` (`creack/pty` is
   required by `lang` and imported by no non-test file).
2. **R2, its own change:** the tabnas family the parser stands on —
   `jsonic` v0.6.2 → v0.7.12, `parser` v0.8.3 → v0.12.21, `json`
   v0.5.2 → v0.5.20. The parser module is gated at 100% coverage with a
   full corpus, which is the judge; parse throughput is measured before
   and after.
3. **R2:** `modernc.org/sqlite` v1.46.1 → v1.64.0; the voxgig family
   (`aontu` v0.1.6 → v0.76.3, `struct` v0.1.2 → v0.3.1, `model`,
   `udk`), whose version distance says API change.
4. **After R2, `cmd` only:** the charmbracelet libraries are deprecated
   in favour of `charm.land/*/v2` — a migration, not a bump.

`apd` v3.2.3, the kernel's only dependency, is current.

**Staying current.** There is no Dependabot or Renovate configuration.
Add grouped weekly update PRs, make the vulnerability step blocking
once R1's toolchain change lands, and run it on a schedule against the
last release as well as main.

---

## 10. The releases

### 10.1 R1 — `v0.1.0`

Contents: items R1-1 to R1-8 of §11. Then:

1. Dry run of the release workflow (its default).
2. The gate needs the commit to have passed CI on main **and** the
   daily build; the daily last passed on `4e30f89`, so either wait a
   night or dispatch it on the chosen commit.
3. Release; the script tags the six modules in dependency order, moves
   the `release` branch, merges back into main.
4. The new library check (R1-8) runs from outside the repository
   against the tags.
5. GitHub release with notes: the module list, the Go floor, the
   breaking changes of D5/D6 that landed.

Nothing in steps 1–5 is done without your go-ahead: tags and the proxy's
copies of them are permanent.

### 10.2 After R1 — sdkgen

`Main_go-cli.ts`: the pinned `eng/go` pseudo-version and its hand-kept
`go.sum` lines become requirements on `core/go` and `parser/go`
`v0.1.0`; the generated `go.mod` says `go 1.26`; two import paths and
three `Parent()` calls change in the fragments. The patch is ready to
write; this session has read-only access to that repository.

### 10.3 R2 — `v0.2.0`

Contents: the K, S, H and T items of §11. sdkgen then moves to `host`:
the ritual, its REPL (`bufio.Scanner` with `/help` and `/quit`) and its
output formatting are replaced by the library's.

### 10.4 The release machinery

- The module list becomes data (one ordered list) so that `std` and
  `host` join by a line each; the version is an argument.
- `release-verify.sh` installs only the CLI today. It gains a library
  lane: in an empty directory with `GOWORK=off`, `go get` every module
  at the tag, build and run the tier examples, open each module zip for
  `LICENSE`, run `go vet` and `govulncheck`.
- An API diff against the previous tag is printed into the workflow
  summary.

---

## 11. The work, in order

Every kernel behaviour change carries its lanes with it, as the
repository requires: the `core/spec` corpus, the `core/ts` port, the
Lean model where it states the behaviour, the register record it
closes. New modules join the coverage gate (ADR-008), the commit gate,
`go.work` and the knowledge graph.

**R1**

| | Change | Done when |
|---|---|---|
| R1-1 | Root `LICENSE` | every published zip contains it |
| R1-2 | `go 1.26.0`; CI on 1.26 and 1.27; vulnerability step blocking | CI green on both; the step fails on a reachable finding |
| R1-3 | Dependency pass 1 (§9) | `govulncheck` on the `boru` binary: 0 reachable |
| R1-4 | The bridge (NUR532) | the record's table gives lists, maps and numbers, or an error; 200 calls, one key order |
| R1-5 | Process-ending programs (NUR528, NUR498, NUR527) and the survival lane | each of the three is a boru error; the lane runs daily |
| R1-6 | Package comments, module READMEs, `Example` tests, the concurrency paragraph | pkg.go.dev renders each module; examples run in CI |
| R1-7 | Corpus tests skip outside the repository | `go test` of each module from the module cache passes |
| R1-8 | Release machinery (§10.4) | a dry run prints six modules at one version; the library lane passes against a local proxy |
| R1-9 | Cut `v0.1.0` | on your go-ahead |
| R1-10 | sdkgen onto `v0.1.0` | its generated CLI builds with no pseudo-version |

**R2 — kernel**

| | Change | Done when |
|---|---|---|
| K-1 | `Registry.Install` and finishing steps (§3.3); signatures sorted once, at ready | shuffled registration gives identical signature lists or an error; a file module's registry has each signature once; `lang.New()` under 1 ms |
| K-2 | Run-wide step budget; depth as an option (NUR529) | the record's last line is `evaluation_limit` when the budget is set |
| K-3 | `RunContext`: cancel and deadline | a cancelled 10-second loop returns within 10 ms; measured cost on the step benchmark under 2% |
| K-4 | Dispatch cost independent of stack depth (§7) | the 16,000-call benchmark under its ceiling |
| K-5 | `canon`, print and JSON escaping; capped, escaped diagnostics (NUR531) | every string reads back from `canon`; no output byte below U+0020 but newline and tab |
| K-6 | The parser refuses unclosed structures and marks unfinished input; one error type from `Parse` (NUR530) | the five rows of the record are refusals carrying the mark |
| K-7 | Library manners (§6.5) | no environment read, no write to a stream the host did not pass; a session survives a panicking host word |
| K-8 | 32-bit build | the tier examples cross-compile for linux/386 and linux/arm |
| K-9 | The start-up floor: lazy tables in `apd` (proposed upstream), core's own initialisation | a tier-0 process starts within 1.5 ms of an empty Go program |

**R2 — the split**

| | Change | Done when |
|---|---|---|
| S-1 | `basic` as sets; content types in their own package | a tier-1 binary is static with cgo on |
| S-2 | `std/go`: the pure groups, moved by slices behind `native` aliases; the five list words on values | §3.6 |
| S-3 | `lang` as set packages; the module resolver from a list; the SQLite store opened on first use | `lang.New()` unchanged by the signature comparison and the corpus |
| S-4 | Tier examples and a builder's guide ("Building a CLI on boru") | built by CI for every supported platform |

**R2 — host**

| | Change | Done when |
|---|---|---|
| H-1 | `host/go`: engine, options, limits, commands, binds, `Eval(ctx)` | the tier examples use nothing from `core` but values and types |
| H-2 | JSON in and out | exact integers and key order on a round trip; the targets of §7 |
| H-3 | `Session`, `host/repl` | a failed line leaves no definition behind; scripted-session tests |
| H-4 | `host/term` | multi-line entry, history, completion, Ctrl-C returns to the prompt |
| H-5 | `lang.Boru` and boru's own REPL on `host`; HOWTO corrected | the existing REPL tests pass against the new loop |

**R2 — dependencies and release**

| | Change | Done when |
|---|---|---|
| T-1 | tabnas upgrade under the parser | corpus and coverage gate green; throughput not worse |
| T-2 | SQLite and the voxgig family | lang's suites green |
| T-3 | Update automation; scheduled vulnerability run | first grouped PR opened by the bot |
| R2 | Cut `v0.2.0`; sdkgen onto `host` | on your go-ahead |

Later, on demand: SQLite (then formats, the SDK words) into modules of
their own; the charm v2 migration in `cmd`.

---

## 12. Risks, and what this leaves out

- **The size of S-2.** `native` is 42,000 lines in one package. The
  slices, the aliases and the signature comparison are there so that it
  can stop after any slice with the tree releasable.
- **The parser change is a language change.** Three corpus rows and the
  template rows flip from a value to a refusal; a script that relied on
  a missing bracket being supplied stops parsing.
- **Three lanes per kernel change.** Go, TypeScript and Lean must agree
  on K-2, K-5 and K-6. That is where the schedule will stretch.
- **A second step count** must not slow the loop; K-3 and K-2 share
  one counter and one benchmark.
- **Left out:** the `boru build` route and `boru:cli`
  (`CLI-PROGRAMS`); shrinking `core`'s exported surface; vanity import
  paths; a C or WebAssembly-component packaging of the engine; Windows
  console polish beyond what `x/term` gives.

---

## Appendix A — reproducing the numbers

All outside the repository, each a small `main` with `replace` lines to
this tree and `GOWORK=off`.

- **Sizes, linkage, start-up (§2.2):** `go build`, `go build
  -ldflags='-s -w'`, `ldd`; start-up is the median of 200 runs of the
  binary on `echo 1`, against `/bin/true`. Package initialisation is
  `GODEBUG=inittrace=1` on a program that only imports the tier;
  construction is a CPU profile of 400 calls of `lang.New()`.
- **Family weights (§2.3):** one `main` per family holding only blank
  imports; `go list -deps` for the module count.
- **Defects (§2.4):** the programs are quoted in the table and in
  NUR528–532; the step-limit cases set `Registry.StepLimit = 100000`,
  or `boru --options steps:100000`.
- **Dispatch (§2.4, §7):** `echo 1 ;` repeated N times, `echo` a host
  word of one forward argument that returns it; CPU profile of N =
  16,000.
- **Bridge and parser (§4.3, §7):** `testing.B` over 10,000 records
  (1.1 MB of JSON) and 1.0 MB of boru text.
- **Vulnerabilities (§9):** `govulncheck -mode binary` on each binary,
  built with each toolchain, against a local copy of the Go
  vulnerability database (the service is not reachable from the build
  environment). Source mode silently reports nothing when the scanner
  is older than the toolchain; binary mode is the one to trust.
- **Go 1.27:** `GOTOOLCHAIN=go1.27.4 go test ./...` in each module.
- **Updates:** `go list -m -u all` over the workspace.
