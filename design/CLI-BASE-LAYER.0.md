# boru as a base layer for command-line tools — plan

**Status:** ruled on 2026-12-03 and 2026-12-17 (§1) and in progress as
delivery `cli-base-0`. Written 2026-12-02 against main at `e5b86f7`.
Released on 2027-01-02: fourteen modules, each at `v0.0.1` (§10);
sdkgen's pull request is open on them (ruling 14, §10). Nothing more is
tagged or released without a separate go-ahead.

**Scope.** A Go program that builds *its own* command line on boru: it
links the engine as a library, registers its commands as words, and lets
its users type boru at it. `voxgig/sdkgen` generates such programs today,
against an old pin of a module path that no longer exists. The other
route — a CLI *written in boru* and packaged by `boru build` — is
`CLI-PROGRAMS.0.md` / `.1.md`; the two share the modules of §3 and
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

The plan, as ruled, is **one release**, made when the base layer is
finished:

- **Correct to depend on:** the licence, Go 1.27, the vulnerable
  dependency, the three process-ending programs, the bridge, the
  documentation, and a release check that builds a consumer from outside
  the repository.
- **`lang` divided by effect** (§3): `pure` — words with no side
  effects, on the kernel's dependencies alone — and `praxis` — the words
  that act on the outside world — each with its heavier families as
  modules of their own; `lang` stays as the umbrella that installs
  everything.
- **`host`** (§4, §5): an embedding API and a REPL library, so that a
  consumer writes a list of feature sets and no ritual.
- **A kernel a host can bound** (§6, §7): a budget for the run,
  cancellation, escaped output, a dispatch cost that does not grow with
  the stack.

Then every module is tagged once, and sdkgen moves onto the tags.
§1 records the rulings; §11 is the work, in order, one pull request per
item.

---

## 1. The rulings

Ruled by the maintainer on 2026-12-03 (1–15) and 2026-12-17 (16–18).
The first draft of this note recommended otherwise on 1, 2, 3, 5, 8 and
13; the text below follows the rulings.

| # | Question | Ruling |
|---|---|---|
| 1 | One release or two | **One.** Every tag waits until the base layer is finished; sdkgen stays on its old pin until then. |
| 2 | Version numbers | **Independent per module.** The release script's rule stands: each module takes the next patch after its own latest tag, the first being `v0.0.1`. |
| 3 | Minimum Go | **Go 1.27.** |
| 4 | Process-ending programs | **Refuse all three with a boru error:** NUR528 (recursion through `do`), NUR498 (a type-parameter bound that reaches itself), NUR527 (a store written into itself). |
| 5 | How `lang` is broken up | **New modules, now** — the heavy families included, rather than packages inside `lang` that wait for a consumer to ask. |
| 6 | Behaviour changes that come with the hardening | **All four accepted:** the parser refuses an unclosed `[`, `{` or backtick string and marks unfinished input (NUR530); `FromNative` sorts keys and lifts by kind, with a variant that returns an error (NUR532); the run gets a step budget no scope restarts, unset by default (NUR529); `canon`, the value print and the JSON print escape control characters (NUR531). |
| 7 | A shim for the old `eng/go` path | **None.** |
| 8 | Names | **`pure`** — "this component must always be pure and have no side effects" — and **`praxis`** — "having the ability to execute side effects and change the external world". The embedding API is **`host`**. |
| 9 | What `praxis` is | **The effectful words.** `pure` and `praxis` divide the language's words by effect; the embedding API and the REPL are a third piece. |
| 10 | What `pure` may depend on | **The kernel's dependencies only.** An effect-free family that needs third-party code is a module of its own, held to the same no-side-effects rule. |
| 11 | Where the family modules live | **By effect:** `pure/go`, `pure/format/go`, `pure/query/go`; `praxis/go`, `praxis/sqlite/go`, `praxis/sdk/go`. (`pure/struct/go` was dropped by ruling 16.) |
| 12 | Architecture decision records | **Amend ADR-013 and add a purity ADR** when the modules land. |
| 13 | The REPL's line editor | **`chzyer/readline`.** |
| 14 | sdkgen | Built locally against the working tree as each stage's acceptance test, with nothing pushed; **one pull request after the release**. |
| 15 | Delivery | **One pull request per work item, merged when CI is green.** Work stops only for a ruling. Tags and the release wait for an explicit go-ahead. |
| 16 | `boru:struct-util` | **Removed from boru**, with no module to replace it: the language's own words cover its uses. |
| 17 | `aontu`'s `@"path"` include, which reads a file past the file capability and the policy | **Refused, unless the run's file access is unrestricted.** |
| 18 | A module's words installed flat into the registry (§3.5) | **The ability is removed:** a module's words are reached through `import`. |

---

## 2. Where the tree stands

### 2.1 The one consumer

sdkgen's generated CLI pins `github.com/boru-lang/boru/eng/go` at a
pseudo-version from August. Ported to this tree it needs two import
paths (`eng/go` → `core/go`, `eng/go/parser` → `parser/go`) and three
edits (`v.Parent` is now a method). Twenty-four command lines then
behave as before, except that maps print their keys in a different
order from run to run (NUR532). The old pin's hand-kept `go.sum` names
`lib/pq` and `tabnas/debug`. No build of the consumer fetched or linked
either, and a tidy `go.sum` for the new modules names them still
(§10, **sdkgen**).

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
| `voxgig/struct` | 1.2 MB | 1 | five list words go through it (§3.6) |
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

## 3. The modules

### 3.1 Four rules

1. **A feature set is a function** `func(*core.Registry) error` that
   installs its words, exported by the package that implements them. A
   host lists the sets it wants. Nothing else is linked.
2. **Words are divided by effect.** A word that can read or change
   anything outside the engine is in a `praxis` module; every other
   word is in a `pure` module. `pure` is the invariant (§3.3). A set
   whose purity is not shown starts in `praxis` and moves when it
   passes the gate.
3. **Modules follow dependencies.** `pure/go` and `host/go` carry no
   third-party module beyond the kernel's. A family that needs
   third-party code is a module of its own, under the effect it belongs
   to, so that a consumer's `go.mod` lists what its tier uses and
   nothing more.
4. **What is linked and what is allowed are separate.** Linking is
   decided at build time by the sets a host imports. `policy` restricts
   words and modules at run time, per registry, at any tier — one
   binary can offer a locked-down mode.

### 3.2 The module map

Fourteen published modules, in dependency order. Bold is new.

| module | holds | third-party code |
|---|---|---|
| `core/go`, `parser/go`, `check/go` | the kernel: values, matching and the step loop; source text to values; the static checker | `apd`; tabnas `jsonic`, `parser`, `json` |
| `basic/go` | definitions, functions, generics, control flow, stack words; the content types, in a package of their own | the same |
| **`pure/go`** | arithmetic, comparison, logic, strings, lists, maps, access (`get` `dot` `set`), types and conversion, sorting, bytes, nodes, the module mechanism | the same — the guarantee of the module |
| **`pure/format/go`** | the format readers and writers (JSON, YAML, TOML, CSV, XML, INI, Markdown, …), grammar-driven parsing, text normalisation | the tabnas format family, `x/text`; `aontu` once it takes an include's resolver from its caller (until then its kind is the language's) |
| **`pure/query/go`** | query and expression languages over values: jq, JSONPath, XPath, the mini-languages | `gojq`, `ojg`, `xpath`, tabnas `expr` |
| **`praxis/go`** | output (`print`), files, environment, clock, randomness, processes and services, network and TLS, logging, terminal UI, vault, debugging; the capability implementations and `policy` | `fsnotify`, `x/sys`, `x/term`, `x/text` |
| **`praxis/sqlite/go`** | the SQLite store and its words | `modernc.org/sqlite` and its eight |
| **`praxis/sdk/go`** | the SDK entity words (`list` `create` `load` `update` `remove`), the API words `prepare` and `direct` that the language adds to `boru:net`, and `boru:model` | `voxgig/udk`, `voxgig/model` |
| **`host/go`** | the embedding API, `Session`, the REPL loop (§4, §5) | the kernel's |
| **`host/term/go`** | the terminal line editor for the REPL | `chzyer/readline` |
| `lang/go` | the umbrella: `lang.New()` installs every set, as today | all of the above |
| `cmd/go` | the `boru` CLI | all, and the terminal libraries |

`host/term/go` is a module by rule 3: the line editor is third-party
code, and a CLI that only evaluates its arguments must not acquire it.
The table is the intent; a set's final place is decided by the gate
when its slice is cut (§3.6), and each slice's pull request records it.

### 3.3 The purity rule and its gate

**The rule.** A word in a `pure` module computes from its arguments and
the engine's own state, and changes nothing but the engine's own state.
It does not read or write a file, an environment variable, a clock, a
random source, a socket, a process, a terminal or any other stream, nor
any state of the Go process that engines share. Run twice on the same
input, it gives the same result.

What follows from it, and is not obvious:

- **`print` is not pure.** It writes to a stream, the host's. It is a
  `praxis` set of its own, so a tier-2 host that wants scripts to print
  installs that one set; without it, results come back to the host as
  values.
- **Random numbers and the clock are not pure**, so `boru:rand` and
  `boru:time-util` are `praxis`. Calendar arithmetic on a given
  timestamp is pure and can be split out later.
- **A format that can include other files** (`aontu`, tabnas
  `multisource`) is pure only with includes refused or resolved through
  a function the host passes; the file-backed resolver is `praxis`'s.
- **The module mechanism is pure** (`module`, `import`, `export` over a
  resolver, a loader and a body registry the host passes); loading a
  module from a file is `praxis`.
- **Stores are engine state.** `set` and `del` change a value inside
  the engine and nothing outside it; they are pure in this sense.
- **A third-party library may act on its own** — a jq implementation
  has `env` and `now`. A pure family withholds such functions when it
  calls the library, and its tests show them refused.

**The gate** runs in CI on every pull request and locally as
`make purity-gate`. There is no list of exempted sets: a set that
cannot pass is a `praxis` set.

1. *Requirements.* Each `go.mod` under `pure/` requires only the
   modules on its list — for `pure/go`, the boru kernel modules and no
   third-party module the kernel does not already require; for a
   family, its named third-party modules besides.
2. *Imports.* Every non-test package under `pure/` imports directly
   only from an allowlist: boru's kernel and pure packages, the
   third-party packages its module's row in
   `tools/puritygate/families.tsv` names (a family's own; for
   `pure/go`, the kernel's decimal library), and the standard-library
   packages that cannot act (`strings`, `math`, `sort`, `unicode`, …;
   not `os`, `net`, `time`, `math/rand`, `os/exec`, `syscall`,
   `runtime`, `unsafe`, `log`, `path/filepath`). The transitive
   closure links none of `net`, `net/http`, `os/exec`, `os/signal`,
   `database/sql`, `crypto/tls`, `plugin`, and no cgo.
3. *Calls.* An analyser, in the manner of `tools/vetcopies`, refuses in
   those packages any reference to the registry's output streams or to
   a capability interface, any call that writes to the process's own
   streams (`fmt.Print…`, the built-in `print`), and any write to a
   package-level variable after initialisation. The one allowed form
   of shared state is a cache that cannot change a result, marked and
   proven where it stands, as the coverage allowlist does.
4. *The binaries.* The tier-2 and tier-3 examples (§3.4) are built
   with cgo at its default and must come out static.

The kernel modules are not under this gate — `core` holds the stream
the host passes, and that is what a `praxis` set writes to — but they
keep what §2.4 measured: no file-system, network or subprocess call.

### 3.4 The tiers

Presets over sets, not a ladder a host must climb: a host may take
tier 0 plus pure's arithmetic and comparison sets (`InstallArithmetic`,
`InstallComparison`) and nothing else.

| tier | a host gets | from | third-party code linked |
|---|---|---|---|
| 0 commands | literals, lists, maps, groups, its own words | `core`, `parser` (+ `host`) | `apd`, tabnas parser ×3 |
| 1 scripting | definitions, functions, generics, `if` `case` `for` `while` `do`, stack words | `basic` | the same |
| 2 computation | arithmetic, comparison, logic, strings, lists, maps, access, types and conversion, sorting | `pure` | the same |
| 3 data | formats, query languages | `pure/format`, `pure/query` | the family each one names |
| 4 system | output, files, environment, clock, processes, network, logging; SQLite; SDK entities | `praxis`, `praxis/sqlite`, `praxis/sdk` | the same again |
| 5 everything | today's `lang.New()` | `lang` | all |

Orthogonal to all of them: `check` (the static checker, core-only) and
`policy`.

Tiers 0–3 have **no ambient authority by construction**: the code that
opens a file or a socket is not in the binary. That is the property a
CLI builder is buying, and the gate of §3.3 asserts it.

Done (`tiers`): `examples/go` holds a CLI on each tier, 0 to 5, and
[examples/README.md](../examples/README.md), "Building a CLI on boru",
walks through them; the tier gate builds the examples of tiers 0 to 3.

### 3.5 The mechanism

A small addition to `core.Registry`:

- `Install(name, fn)` runs `fn` once per registry per name and records
  the name. A set installs its own prerequisites through it, so the
  order a host lists sets in does not matter.
- Finishing steps — the two real order constraints today, the scalar
  defaults on `add`…`pow` and the keyword forms of `def` — are
  registered as steps that run when the registry is marked ready, and
  again if a set is installed afterwards. A missing prerequisite becomes
  an error instead of dropped signatures.

Done (`install`). `Install`, `Installed` and `AddFinisher` are on
`core.Registry` (`core/go/install.go`), and `MarkReady` runs the steps.
The language is 33 named sets (`langSets` in
`lang/go/native/register.go`, basic's four and its content set among
them), and the two
steps are the scalar defaults (`pure/scalar-op-defaults`) and def's
keyword forms (`basic/def-keyword-forms`). Each is handed its record of
what it has done on the registry — the registry keeps it, and a fork
takes a copy — so a run after a later set adds only what is new, and a
`gen` chain waits for `gen`. def's record holds each constructor
signature it has mirrored, by argument tuple (`core.SigTupleKey`), so an
overload a later set adds to a constructor gets its forms too. Defaults for a word that is not registered
are a registration error. A word's list is kept in order as its
signatures arrive, each placed after the ones it does not sort before by
a binary search. That is the order a stable sort of the whole list gives
(`TestPlacementIsAStableSort`), and unlike a sort at ready it holds at
every moment, before ready too. Shuffled sets, with the registry marked
ready part-way, give the canonical table
(`TestLangSetsInstallInAnyOrder`); a module's registry holds each
signature once (`def`: 47). `lang.New()` takes 0.61–0.77 ms where it
took 2.65–2.79 ms, in 550 KB and 2,669 allocations where it took
2.36 MB and 5,507 (`BenchmarkPerfNew`).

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
module's words are reached only through `import`.

Done (`umbrella`). `lang` installs the sets and defines none of its
own: its last, a Micron's rows of the storage and accessor words, is
the content set's (`basic/go/content/micron_access.go`). Each set binds
the sugar roles of the words it defines — basic's definitions `=>`, its
generics `Name<T>` and a parameter's default, pure's function-value set
the modifiers `/u /s /f /N`, its macro set the mini-language literal —
so a host that installs a set has its syntax, and one that leaves it
out has that syntax refused (`sugar_unbound`). The default registry's
signatures are as they were, line for line. The 31 modules are a list,
`modules.All` in `lang/go/modules`, in name order (`Names` is its
names), that `Resolve` answers through `pure.NativeResolver`; the run's
`modules` policy, which lang applied in its resolver, is praxis's gate
(`praxis.PolicyResolver`), which any host puts in front of its own list
and which refuses an import before the module is built. A host that
offers fewer modules gives its registry that resolver over a list of
its own, from the families' (`All` in `pure/go/modules`,
`pure/format/go/modules` and `pure/query/go/modules`) and praxis's
constructors; `host`'s options will take the list. The resolver and the
names are made on the first import, not when the package initialises:
`lang/go/modules`' initialisation allocates 704 bytes in 15 allocations
where it allocated 95,312 in 679, and `boru -e 1` starts in 8.25 ms
where it took 8.63 (medians of 200 interleaved runs).

Done (`flat-install`). This section planned a second way in, from the
same table: a module's words installed flat into the registry (`upper`
as a bare word at tier 2). Ruling 18 removed it before it was built. No
host API installs a module's words flat: `import` binds the module's
namespaces, and merges into a word the importing registry already has
the signatures the module adds to it (a word extension,
design/OPEN-WORDS.0.md §2.4).

### 3.6 What moves where

From the inventory of `lang/go/native/register.go` (175 words†) and of
the native modules in `lang/go/modules`:

| goes to | groups (today's slice and module names) |
|---|---|
| `basic` (already there; split into sets) | stack, definition + const + keyword forms, generics, control. **Content types move to their own package and set**, so that `basic`'s root stops importing `net`, `net/mail` and `net/url`: tier 1 becomes static, and the parsers that carry the standard library's advisories are linked only by a host that asks for them. |
| `pure/go` — nearly closed at file level already† | math and scalar defaults; boolean; comparison; storage (`set del get dot context`); accessor; unpack; valof/apply; type words, `make`, `inspect`, `canon`, `unify`, `behave`; arrays; maps; sort; the list half of `Natives` (`size push pop flatten filter join walk quote word`); bytes; flex and xml nodes; `raise`; macros as an opt-in set (they include run-time `parse`); the documentation the words carry (the `help` sub-package, which imports only core; the words `help` and `describe`, which print it, go with `print`); the module mechanism; and the modules `string-util` (less `normalize`), `logic-util`, `bin-util`, `array-util`, `math-util`, `matrix-util`, `type-util`, `fn-util`, `fmt`, `report` and `scry`, these two decided at slice 17 (neither acts on the world; the modules a program may import are the host's, so `scry` lists them only with the list its host gives it) |
| `pure/format/go` | the format words and their registry, the tabnas readers and writers, `boru:parse` (in a package of its own), `parselang` and `emitlang`, `normalize`; `aontu`'s kind once aontu takes an include's resolver from its caller (until then it stays the language's, ruling 17) |
| `pure/query/go` | `boru:minilang` |
| removed (ruling 16) | `boru:struct-util` and the struct-backed words |
| `praxis/go` | `print`, with `help` and `describe`; `boru:io`, file I/O, file info and the capability implementations; environment; `boru:time-util`; `boru:rand`; processes, services and patrun; fetch, `boru:net` and TLS; `boru:log`; `boru:tui` and `vault-tui`; `boru:vault`; `boru:debug`, `vm`, `repl`, `test`; the file loader of modules; `policy`; `boru:cli` and `sift`, decided at slice 14 (cli acts on the world, and sift's tests run a body written with basic's words), with the scaffold of the modules written in boru (`bodymod`) |
| `praxis/sqlite/go` | the SQLite store and its query words, `boru:query` |
| `praxis/sdk/go` | the SDK entity words, with their forms over a table and a record type, and `prepare` and `direct`, the API words the language adds to `boru:net` (`HostWords`), done in `praxis-sdk`'s first slice; and `boru:model`, its package `model`, done in the second |

Done for `basic` (`basic-sets`). The words are four sets
(`InstallStack`, `InstallDefinitions`, `InstallGenerics`,
`InstallControl`; `basic.Register` installs them), and the content types
are the package `basic/go/content` and a set of their own
(`content.Install`, `basic/content`), which `lang` lists among its sets
and `basic.Register` does not install. A binary of the kernel, the
parser and the words links no network code: built with cgo on, it is
static, 9.4 MB (6.4 stripped) where it was 10.2 (6.9) and dynamic, and
it starts in 4.2–4.6 ms where it took 5.4–6.0 (an empty Go program
1.6–1.7 ms on the same machine). `test/go/tiergate` builds tier 0 and
tier 1 with cgo on, reads their ELF headers and runs them, and holds a
binary with the content types to dynamic linking, so the gate is seen
to see what it keeps out.

Done for `pure`, slice 1. The module `pure/go` holds the Boolean and
comparison words as two sets (`InstallBoolean`, `pure/boolean`;
`InstallComparison`, `pure/comparison`; `pure.Register` installs both),
which `lang` lists where its own two were; `boru:logic-util` builds its
connectives with `pure.BooleanConnective`, and no `native` alias was
needed. Each set installs alone and passes the rows of its corpus files
that use only the kernel's words and its own. The gate of §3.3 is
`tools/puritygate` (`make purity-gate`, a CI job, a commit-gate lane),
and ADR-017 states the rule. `test/go/tiergate` adds the tier-2 program:
built with cgo on it is static, 10.3 MB (7.0 stripped) against tier 1's
9.9 (6.7), and it starts in 4.1–4.5 ms as tier 1 does (an empty Go
program 1.5–1.6 ms).

Done for `pure`, slice 2. The arithmetic words are pure's third set
(`InstallArithmetic`, `pure/arithmetic`: `add`, `sub`, `mul`, `div`,
`mod`, `pow` and `with-decimal`), with the numeric tower they compute on
and the finishing step that gives the six words their arithmetic within
a type (`pure/scalar-op-defaults`). The Bytes type came with them from
`basic/go/content`, since those defaults concatenate and compare it, and
the Go bridge's `[]byte` conversion with it; the Bytes words stayed in
`lang` until slice 3, and `lang` re-exports the type and the math
builders under their old names (`pure_shim.go`). The calendar arithmetic stays with
`boru:time-util` in `lang` (`native_temporal_arith.go`; since `praxis`'
slice 6, `praxis/go/modules/timeutil/arith.go`), beside the
types it computes on. `pure/go` imports the kernel's decimal library
directly: its row in `tools/puritygate/families.tsv` names it, and the
module still requires nothing the kernel does not. Two reads of apd's
package-level context through a pointer method, which the gate refuses,
became copies (`decimalWith`). The set passes the rows of its corpus
files that use only the kernel's words and pure's, and the tier-2
program computes with it: static, 10.6 MB (7.2 stripped) against tier
1's 9.9 (6.7), starting in 3.7–3.9 ms as tier 1 does (an empty Go
program 1.3–1.5 ms).

Done for `pure`, slice 3. The bytes words are pure's fourth set
(`InstallBytes`, `pure/bytes`): `convert` between Bytes and a String or
a List of byte values, `slice` and `add` over Bytes, and the binary
frames — the membership types `Binary` and `BinarySpec`, the
constructor `refine BinarySpec [layout]` reaches, `convert Bytes` over a
frame, `unpack` and `unpack-prefix` (`pure/go/bytes_words.go`, from
`lang/go/native/native_bytes.go` and `installIdeals`). A program still
defines a frame type with `lang`'s `refine` and makes a frame with its
`make`, which move with the type words; pure's tests build frame types
in Go. `lang/spec/bytes.tsv` is the set's corpus file: pure runs its
rows but the frames' and the five that use the language's `size` and
`is`, and the whole language runs them all. `convert` and `slice` are shared words — the
set holds their Bytes signatures, the language the rest — so the other
sets' files pass over a row refused for want of a signature only the
language holds. The tier-2 program converts through Bytes: static,
10.7 MB (7.3 stripped) against tier 1's 9.9 (6.7), and on the same
trivial program it starts in 3.7–3.9 ms, as slice 2's tier-2 binary
does (3.8–4.0 ms in the same interleaved runs), 0.2–0.3 ms after tier 1
(3.5–3.7 ms; an empty Go program 1.3–1.4 ms).

Done for `pure`, slice 4. Four sets came over whole: `InstallError`
(`pure/error`: `raise`, and `get` and `dot` over an Error value),
`InstallSort` (`pure/sort`: `sort`), `InstallUnify` (`pure/unify`:
`unify`) and `InstallValof` (`pure/valof`: `valof`, `apply`, `rebind`,
and `usurp`, `stack-args`, `force-arity` and `forward-args`), from
`native_error_raise.go`, `native_sort.go`, `native_unify.go` and
`native_valof.go`. `get` and `dot` are shared words now, as `convert`
and `slice` are: the error set holds their Error signatures and the
language the other receivers. sort's order is exported
(`pure.SortOrder`, with `RetainElem`), since the language's `grade`,
`sortby` and ArrayUtil's sorts order by it, and `lang` aliases both.
The sets pass the rows of their corpus files (`error.tsv`, `valof.tsv`,
`apply.tsv`, `usurp.tsv`, `reach.tsv` and five more) that use only the
kernel's words and pure's; a row that names a word by name (`usurp if`)
or uses a sugar no pure set binds reaches elsewhere. The type words,
`make`, `behave` and the structural `unpack` wait for a slice of their
own: they call basic's definition and generic-type helpers (`DefName`,
`InstallAndRecordDef`, `GenWrapSchema`, `GenUnsupported`) and the content
package's Micron check, and `pure` may not import `basic` (ADR-013's
amendment), so those helpers move below `pure` first. The tier-2 program
now sorts and applies as well: static, 10.8 MB (7.4 stripped) against
tier 1's 9.9 (6.7), and on the same trivial program it starts in
3.7–4.0 ms, as slice 3's tier-2 binary does in the same interleaved runs
(tier 1 3.5–3.7 ms; an empty Go program 1.3–1.4 ms).

Done for `pure`, slice 5. The helpers that stood in the way went down
to the kernel, not to a new layer: `core.DefName`,
`core.InstallAndRecordDef` (`core_helpers.go`), `core.GenWrapSchema`
and `core.GenUnsupported` (`generics_instantiate.go`), with `basic`
aliasing them under their old names. The content package's Micron check
is reached through the kind that claims the target instead of by
import: an Ideal gains `CheckInstantiate`, its constructor's check-mode
mirror, `core.CheckIdealInstantiate` runs the claiming Ideal's, and the
Micron Ideal's is `CheckMicronConstruction`. Then two sets came over
whole: `InstallMake` (`pure/make`: `make`, from `native_make.go`) and
`InstallUnpack` (`pure/unpack`: the structural `unpack`, from
`native_unpack.go`). On a registry without basic's content set, `make`
refuses a Micron kind, whose constructor is content's; `unpack`'s
module forms resolve through the registry's module resolver, which the
host installs (`lang` installs its loader), and are refused without
one. pure's spec test passes over a row that makes a Micron or unpacks
a module, as it does a row that reaches a word from elsewhere, and now
runs `unpack.tsv` too. The tier-2 program unpacks and makes as well:
static, 11.0 MB (7.5 stripped) against tier 1's 9.9 (6.7), and on the
same trivial program it starts in 4.3–5.0 ms, as slice 4's tier-2
binary does in the same interleaved runs (4.0–5.1 ms; tier 1
3.8–4.4 ms; an empty Go program 1.3–1.7 ms). The type words, `behave`
and `installIdeals` are the next slice; what they took from `basic`
(`DefName`, `GenWrapSchema`, `GenUnsupported`) is the kernel's now.

Done for `pure`, slice 6. The type words are pure's eleventh set
(`InstallTypes`, `pure/types`): `refine`, `class`, `enum` and `surface`,
which build types; `typeof`, `is` and `as`; `exposes`; the type algebra
(`tor`, `tand`, `tnot`, `tany`, `tall`), `teq` and `tis`; `guard`,
`base` and `pathof`; `convert`; and `behave` (`pure/go/types.go`,
`object_record.go`, `surface.go` and `behave.go`, from `native_type.go`,
`native_object_record.go`, `native_surface.go` and `native_behave.go`).
The set gives the kernel's Object, Record and Table Ideals the
constructors `refine` reaches, which `lang` installed as a set of its
own (`lang/ideals`). `convert` is wholly pure's now — the bytes set
holds its Bytes signatures and the type set the rest — so it is no
longer a shared word. `tpartial` stays out of the set: `lang`'s
`boru:type-util` exports it from `pure.TPartialNatives`. `lang` aliases
the three things it still calls by their old names (`renderSpec`,
`nodifyHandler`, `TPartialModuleNatives`). The unit tests split along
the move: pure's build their types and functions in Go, since a program
there has no `def` or `fn`, and a test whose program defines a type with
them stays in `lang`, reaching the moved Behaviors through the kernel's
interfaces (`core.StrictFormatter`, `core.TypeBehavior`) instead of
pure's unexported types. pure's spec test now runs `as.tsv`,
`class.tsv`, `record.tsv`, `surface.tsv`, `user-types.tsv` and the
first two edge-type files too. The tier-2 program asks `is` as well:
static, 11.4 MB (7.8 stripped) against tier 1's 9.9 (6.7), and on the
same trivial program it starts in 4.1–4.4 ms, as slice 5's tier-2
binary does in the same interleaved runs (4.0–5.0 ms; tier 1
3.9–4.1 ms; an empty Go program 1.4–1.6 ms).

Done for `pure`, slice 7. `inspect` and `canon` are pure's twelfth set
(`InstallInspect`, `pure/inspect`; `pure/go/inspect.go`, from
`native_inspect.go`). `inspect` names each signature's return types
through `SigReturnNames`, which `lang`'s `describe` calls too, so the
two cannot disagree; the function and the inference behind it — the
per-word table and the rules for the arithmetic, unary-math, comparison
and boolean words, which name a builtin's returns more closely than its
declaration does, or where it declares none — came with it
(`pure/go/sigreturns.go`, from `native_help.go`), and `lang` aliases the
two names it calls. pure's spec test now runs `canon.tsv`, `flex.tsv`,
`weak-flex.tsv`, `word-splice.tsv` and two edge-quote files too: 1,459
rows on pure alone, against 1,369. The tier-2 program asks `canon` as
well: static, 11.4 MB (7.8 stripped), 57 KB more stripped than slice
6's, and on the same trivial program it starts in 4.0–4.5 ms, as slice
6's tier-2 binary does in the same interleaved runs (4.1–4.5 ms; tier 1
3.7–4.1 ms; an empty Go program 1.2–1.4 ms).

Done for `pure`, slice 8. The flex and XML words are pure's thirteenth
and fourteenth sets: `InstallFlex` (`pure/flex`: `flex`, `node` and
`append`; `pure/go/flex.go`, from `native_flex.go`) and `InstallXml`
(`pure/xml`: `xml-elem`, `xml-text` and `xml-attr`; `pure/go/xml.go`,
from `native_xml.go`). The write rules of a typed or weak container
came with them (`pure/go/writes.go`, from `native_storage.go`): a write
into a `[:T]` or `{:T}` container must conform, and tags a container
written into it (`AdoptTyped`); the check pass reports the write the
run refuses (`CheckTypedWrite`, `WeakValueMirror`) and records what a
FlexList's grow words add to its shape (`FlexListShapeWrite`,
`FlexGrowReturns`). `append` shares them with `lang`'s `set`,
`setpath`, `push`, `unshift` and `insert-at`, and `lang` aliases the
six names it calls; the in-place `set` and the flex `push`, `pop`,
`unshift` and `shift` stay with its storage and list words. The move
found that six words that copy a value (`flex`, `node` and `append`,
and `lang`'s `set`, `push` and `unshift`) did not refuse a value nested
past the depth bound as a walk does: all but `set` into a plain
container wrapped `evaluation_limit` in their own code. Each now
refuses it as every walk does (`CopyRefusal`), and 21 rows of
`edge-containers-2.tsv` pin it. pure's spec test now runs
`xml.tsv` and two more edge-container files too, and 77 rows of
`flex.tsv` where it ran 24, now that `append` is here: 1,570 rows on
pure alone, against 1,459. The tier-2 program asks `flex`, `append`,
`node` and `xml-text` as well: static, 11.5 MB (7.9 stripped), 52 KB
more stripped than slice 7's, and on the same trivial program it starts
in 4.2–4.7 ms, as slice 7's tier-2 binary does in the same interleaved
runs (4.1–4.9 ms; tier 1 3.7–4.4 ms; an empty Go program 1.2–1.7 ms).

Done for `pure`, slice 9. The storage and accessor words are pure's
fifteenth and sixteenth sets: `InstallStorage` (`pure/storage`: `get`,
`dot`, `set`, `del` and `context`; `pure/go/storage.go`, from
`native_storage.go`) and `InstallAccessor` (`pure/accessor`: `getr`,
`dotr` and `has`; `pure/go/accessor.go`, from `native_accessor.go`).
What they read over a module namespace and over the Module descriptor
its `$module` names came with them (`pure/go/module_fields.go`, from
`native_module_types.go`); what binds a namespace stays `lang`'s. The
one signature table split by receiver, as the append rule allows: a
Micron's rows are its content kind's, so `lang` adds them beside pure's
(`micronNatives`), and since no Micron row ties with another
receiver's, the words keep one order whichever set installs first — the
default registry has the same words with the same signatures in the
same order. The kernel took `LookupResourceTypeByName` from `basic`,
which pure may not import, with a test of its own. `lang` aliases the
six names its other words share with the storage words — `merge` and
`inject` re-tag a rebuilt container, a copy's check residual keeps its
element type, and help and the macro words read a namespace's fields —
and drops the four the move left without a caller. pure's spec test now
runs `accessor.tsv` and `storage.tsv` too, with the containers' edge
cases of writing and reading (`edge-containers-2.tsv`,
`edge-containers-3.tsv`), and the rows of the files it already ran that
use these words: 1,744 rows on pure alone, against 1,570. The tier-2
program asks `get`, `set`, `del`, `getr` and `has` as well: static,
11.8 MB (8.1 stripped), 215 KB more stripped than slice 8's. On the same
trivial program it starts in 4.0–4.4 ms, where slice 8's tier-2 binary
starts in 3.9–4.1 ms in the same interleaved runs (tier 1 3.5–3.8 ms; an
empty Go program 1.2–1.5 ms). Of the 0.2 ms between them (the median of
16 paired rounds), pure's package init, whose tables grow from 34 KB to
74 KB, and registering the two sets take 0.12 ms; the rest falls outside
the package inits and `main`, in a binary 281 KB larger. The tier stays
well inside §3.8's 8 ms.

Done for `pure`, slice 10. The array and map words are pure's
seventeenth and eighteenth sets: `InstallArray` (`pure/array`: `iota`,
`range`, `take`, `shed` and `reverse`, and the words that run a body over
a list — `each`, `for-each`, `fold`, `scan`, `outer` and `inner`;
`pure/go/array.go`, from `native_array.go`) and `InstallMap`
(`pure/map`: `keys` and `vals`). `each`, `for-each`, `fold` and `scan`
take a Map too, and keep its shape; those forms came with them
(`pure/go/map_iter.go`, from `native_map_iter.go`), and so did the loop
drivers that run a body one element at a time on the engine's tape
(`pure/go/loop_drivers.go`). The specialised array words — `shape`,
`reshape`, `where`, `grade` and the rest — came as a table, not a set:
`boru:array-util` registers them into its own registry, as before
(`ArrayModuleNatives`). `filter`'s driver stayed `lang`'s until `filter`
moved with the list words, in slice 11. `lang`
aliases the four names its other words share with the moved ones —
`boru:array-util`'s table, the check model of a body `boru:rand` runs
many times, the quotation body `walk` runs at each node, and `wordErr`,
which names the word a body failed in and passes a value past the depth
bound's refusal up as it is — and drops the three names the move left
without a caller. pure's spec test now runs `list.tsv`, `map.tsv`,
`higher-order.tsv`, `each-variants.tsv`, `code-bodies.tsv` and
`edge-forward-1.tsv` too, and the rows of the files it already ran that
use these words: 2,074 rows on pure alone, against 1,744. The moved
tests now run as linux/386 binaries too (`make test-32bit` runs pure's),
and there they found that the array words made a count, an index or a
dimension an `int` before testing it: where an `int` has 32 bits,
`reshape [2^62 4] []` passed the cap as `[0 4]`, and `take 4294967296
[10 20 30]` answered `[]`. They test the Integer as it is now, and
`take` and `shed`, which negated a negative count, no longer end the run
with `internal_error` given the least Integer, on any platform. Code
earlier slices moved narrowed the same way, and a follow-up fixed it on
its own: `get`, `getr`, `has` and `set` test a list's index — a List's,
a FlexList's, a WeakFlexList's — and the Bytes `slice` its bounds as the
Integers they are; `force-arity` takes no more arguments than a
signature may declare (`core.MaxArgs`) or the function's own longest
signature, where it built a wrapper of whatever arity it was given — the
greatest Integer ended the run with `internal_error` on a 64-bit
platform, and a large one short of it would take the process's memory;
and a binary frame's sizes are Integers too: a negative size field is
refused where it read as the rest of the buffer, a frame packs to no
more than `MaxStringResultBytes` where a pad sized 2^31 bits built
268 MB a bit at a time, and a `bits` field past the Integer range is
refused where a 64-bit one with its top bit set read as -1. The tier-2 program asks `fold`, `each`, `iota`, `range`,
`reverse` and `keys` as well: static, 12.1 MB (8.3 stripped), 222 KB more stripped than slice
9's. It is now 2.1 MB larger than tier 1, of the 3 MB §3.8 allows, so
the slices still to come need watching against that bound. On the same
trivial program it starts in 4.7–5.5 ms, where slice 9's tier-2 binary
starts in 4.7–5.4 ms in the same interleaved runs (tier 1 4.0–4.8 ms; an
empty Go program 1.5–1.7 ms — the machine ran slower than for slice 9's
numbers); the median of 16 paired rounds puts slice 10 0.08 ms behind
slice 9. The tier stays inside §3.8's 8 ms.

Done for `pure`, slice 11. The list half of `Natives` is pure's
nineteenth, twentieth and twenty-first sets: `InstallList` (`pure/list`:
`slice`, `stack`, `size`, `flatten`, `filter`, `join`, and `push`,
`pop`, `unshift` and `shift`; `pure/go/list.go`, `listops.go` and
`filter.go`, from the `Natives` table and its files, `filter`'s driver
among them), `InstallQuote` (`pure/quote`: `quote`, `codequote`, `reach`
and `word`; `pure/go/quote.go`) and `InstallWalk` (`pure/walk`: `walk`;
`pure/go/walk.go`, from `walk_core.go`); `istype` joined the type set.
`lang`'s `Natives` now holds only the SDK entity words (`list`,
`create`, `load`, `update`, `remove`), which go to `praxis/sdk`. Four of
the five words that reached `voxgig/struct` through a round trip to Go
data are rewritten on values — `slice` over a list, `flatten`, `join`
and `filter`'s Function form; `pad` goes with the string words — and the
round trip had changed what they answer. `flatten` and `filter` gave an
atom, an XML value, a reach and an Emailon back as strings, a class
instance as a plain map, a Float `1.0` as the Integer `1`, an Integer
past 2^53 rounded, `none` as the type literal `None`, and a map with its
keys sorted; they keep each element as it is now. `join` merged a
one-byte separator's runs with a regular expression that skipped every
other run (`join "x" ["axxbxxc"]` answered `'axbxxc'`) and wrote `${2}`
into the text for `$`; it merges every run.
`slice 0 9223372036854775807 [1 2 3]` overflowed a float and answered
`[]`, and on a 32-bit platform `stack` narrowed its count before testing
it, so `1 4294967297 stack` collected one value; each tests the Integer
as it is. `flatten`'s refusals carry a code (`flatten_error`) where they
were plain Go errors. `lang/spec/list-words.tsv` pins each answer that
changed, and the row of `fold-map-filter.tsv` that pinned a filtered
class instance as a plain map now pins the instance. The open defect the
file noted beside it is gone with the round trip: `each` with an `Item`
lambda over `filter`'s answer took none of the plain maps, so `fold`
failed, and a row now pins the composition's total. One real program
depended on them: the knowledge graph's records keep the field order the
program builds them in, where `flatten` sorted it (`kg/out/graph.json`),
and a rule's confidence is `1.0` in `kg/out/graph.sql`, where it was
`1`; and since a bundle now holds the `none` its source wrote, which
JSON reads back as `None`, the round-trip test compares the bundle it
reads from its file with `deq`, as it compares the in-memory one. `lang`
aliases the two names its encoders share with `walk` — `emit` and
`write` run on walk's view of a value (`ChildrenOf`, `WalkEntry`) — and
drops the seven the move left without a caller, four of them core
names it re-exported. pure's spec test now runs `list-words.tsv`,
`codequote.tsv`, `edge-quote-2.tsv`, `corpus-core.tsv`,
`corpus-structures.tsv`, `bytecode-combinations.tsv`,
`edge-dispatch-3.tsv`, `edge-errors-2.tsv` and `edge-forward-2.tsv` too:
2,544 rows on pure alone, against 2,077. The tier-2 program asks `size`,
`flatten`, `join`, `filter`, `push`, `walk`, `quote` and `istype` as
well: static, 12,299,003 bytes (8,462,496 stripped), 114,688 more
stripped than slice 10's. It is 2,409,474 bytes larger than tier 1 — 2.3
MB of the 3 MB (3 × 2^20 bytes) §3.8 allows — which leaves 0.7 MB for
the macros, help and describe, the module mechanism and the util
modules. On the same trivial program it starts in 4.0–4.6 ms, where
slice 10's tier-2 binary starts in 4.0–4.4 ms in the same interleaved
runs (tier 1 3.3–3.8 ms; an empty Go program 1.2–1.4 ms); the median of
16 paired rounds puts slice 11 0.08 ms behind slice 10. The tier stays
inside §3.8's 8 ms.

Done for `pure`, slice 12. The macro words are pure's twenty-second set,
and the first of its sets a host opts in to: `InstallMacro`
(`pure/macro`: `macro`, `unquote`, `splice`, `macroexpand`, `gensym`,
`mini`, `parse` and `emit`; `pure/go/macro.go`, from `native_macro.go`),
which `pure.Register` leaves out and `lang` lists among its sets. A
language in which a program writes code is a host's to offer, and a host
that does not call `InstallMacro` links none of the set's code: the
set's table is built by a function when the set is installed, where a
package variable, built at init, kept every handler linked. Three things
the words keep between calls moved into the kernel first. The check
pass's table of the names bound to a computed fn's carrier, and the
compile hook the module that exports a mini-language kind gives `mini`
for it, lived in the host's capability store, which a pure word may not
read; the first is now the registry's own (`core.CheckFnCarrierBind`),
the second its module registry's (`Registry.SetMiniCompileHook`). The
count that names each partial function a `mini` expansion builds was a
package variable written at run time, a data race between engines; it is
now the registry's (`Registry.NextMiniPartial`), as `gensym`'s count is.
So a partial's name counts the registry's partials — a program's first
is `mini-re#1` however many the process built before it, where the CLI
printed `mini-re#3` for one whose check pass had built two — and nothing
compares partials by name. `mini`, `parse` and `emit` find a kind in the
`MiniLang`, `ParseLang` or `EmitLang` namespace a program imports, which
`lang`'s `boru:minilang`, `boru:parselang` and `boru:emitlang` bind and
pure only reads (`pure/go/module_fields.go`), or take a fn value of the
kind's shape, whose contracts pure now holds (`ParseLangFnSigWhy` and
its kin). Since a host may now give `mini` a hook that fails, through the
kernel's public method, the guard over a failing hook is a tested path
and leaves the coverage allowlist. `lang` drops the alias the move left
without a caller. pure's spec test runs `macro.tsv` too, with the opt-in
set installed beside `Register`'s: 2,552 rows on pure alone, against
2,544 — the file's other rows mostly `def` a macro, and `def` is
`basic`'s. The tier-2 program opts in to the set and runs a macro and
`gensym`: static, 12,399,908 bytes (8,540,320 stripped), 77,824 more
stripped than slice 11's; a tier-2 program that does not opt in is the
size of slice 11's. It is 2,515,759 bytes larger than tier 1, which
leaves 0.6 MB of §3.8's 3 MB for help and describe, the module mechanism
and the util modules. On the same trivial program it starts in 4.3–4.6
ms, as slice 11's tier-2 binary does in the same interleaved runs (tier
1 3.6–3.8 ms; an empty Go program 1.2–1.4 ms); the median of 16 paired
rounds puts slice 12 0.05 ms behind slice 11. The tier stays inside
§3.8's 8 ms.

Done for `pure`, slice 13. The documentation the words carry is pure's:
the package `pure/go/help` (from `lang/go/native/help`) holds each
word's entry, the categories, the module catalog, the overview and the
renderers `describe`, the CLI and the language server use, and imports
only the kernel. The words that print it stay in `lang`: `help` and
`describe` write to the run's output, and `describe` loads a module to
describe it and runs a word's examples on the live engine, so they go to
`praxis` with `print` (§3.6's table says so now). The package filled its
map of entries from `init` functions through a helper, a write the gate
refuses, since it judges a function by its body wherever it is called
from; each file now holds a list of its entries, and one initialiser
indexes them. The 251 entries are the same: a dump of every entry, the
example table, the categories and the catalog is byte-identical before
and after. Two defects were fixed first. The results of the examples
`describe` runs for a word defined after startup were memoised in a
package variable, keyed by expression and shared by every engine in the
process: one engine showed another's result for a word of the same
name, a redefinition kept the old result, and two engines describing at
once raced. They are now the registry's (`Registry.HelpExamples` and
`NoteHelpExamples`), and a new definition drops them; an example whose
result documents nothing, such as an `undefined_word` from a word not
yet defined, is not kept, so the next describe evaluates it again. And
`lang` noted such words through a hook bound to the registry that set
it, which a fork inherits, so `await` branches that define functions
wrote their parent's notes from their own goroutines; the kernel now
takes the note in the registry that registers the word
(`Registry.EnableHelpNotes`), and a fork takes a copy. The test that
keeps every hand-written example in `fmt`'s form moved to the
formatter's tests, which pure does not import. The package's own tests
cover all of it, and a guard the coverage allowlist held unreachable, an
example two signatures share, is a tested path. A tier-2 program does
not link the package: static, 12,403,785 bytes (8,544,872 stripped),
4,096 more stripped than slice 12's for the kernel's new methods, and
2,519,279 bytes larger than tier 1, which leaves 0.6 MB of §3.8's 3 MB
for the module mechanism and the util modules. It starts in 3.8–4.1 ms,
as main's tier-2 binary does in the same interleaved runs (tier 1
3.0–3.5 ms; an empty Go program 1.1–1.2 ms), and two runs of 16 paired
rounds put it 0.06 ms either side of main's. The tier stays inside
§3.8's 8 ms.

Done for `pure`, slice 14. The module mechanism is pure's twenty-third
set: `InstallModule` (`pure/module`: `module`, `import` and `export`;
`pure/go/module.go` and `module_import.go`, from
`native_module_module.go` and `native_misc.go`). What it needs from
outside the run the host gives it on the kernel's module registry:
beside the resolver that answers a `boru:` module, `NewBody` builds the
registry a module body runs on, and `Loader` (a `core.ModuleLoader`)
finds and reads a module or a data file that a path or a bare name
names, since finding and reading a file is an effect. `lang` gives both
to every registry it builds: `newModuleBody` hands a body the
importer's file operations, formats, capabilities and policy, as
before, and its streams and the hooks that observe its run (the
coverage hook, the warnings, the ID stream), discarding its output
when the importer models its effects. Those were the module words' to
copy until the purity gate refused them in pure: a pure word reaches
neither the host's streams nor its services. `fileLoader` keeps the
lookup of a file or a bare name, the refusals of an import cycle
(NUR537) and of nesting past the bound, and the data files. On a
registry without them, `module` is refused with
`module_error`, and an import that needs one with `import_error`; a
`boru:` import without a resolver, which answered a Go error with no
code, carries `import_error` too. `lang`'s copies of
`NewModuleNamespace` and `asModuleDesc` go, since pure and the kernel
hold them, and a word table that had to be filled at init to break a
cycle through the module handlers is a plain literal again. pure's own
tests cover the two files whole, on a fake loader and resolver, and its
spec test runs the four module files too: 2,609 rows on pure alone,
against 2,552 — 46 in the four files, and 11 in `accessor.tsv` and
`compare-restrict.tsv` that import a module. The tier-2 program gives a
module body a registry of the words it has and imports an inline
module: static, 12,499,929 bytes (8,614,504 stripped), 69,632 more
stripped than slice 13's, and 2,614,911 bytes larger than tier 1, which
leaves 0.5 MB of §3.8's 3 MB for the util modules. It starts in
4.1–4.9 ms, as main's tier-2 binary does in the same interleaved runs
(4.1–5.5 ms; tier 1 3.4–4.2 ms; an empty Go program 1.1–1.5 ms), and
in six runs of 16 paired rounds its median was 0.02–0.07 ms above
main's. The tier stays inside §3.8's 8 ms.

Done for `pure`, slice 15. The native-module kit and seven of the
utility modules are pure's. The kit (`pure/go/native_module.go`, from
the helpers `lang/go/modules` built its modules with) is how a module
written in Go is made: `NativeModule` names a module, its builder and
its words' documentation and examples; `Resolve` builds it for an
importer and stamps each export with where it came from, its docs and
its examples; and `NativeResolver` is the resolver a host installs on
`r.Modules` to offer the modules it names (§3.5), refusing any other
with the text lang gave (`import: unknown native module: boru:io`). The
scaffold a builder is made of — a home registry of the module's words
and nothing else, the export wrappers, the descriptor — is the kit's
too. The seven modules that need nothing but the kernel moved whole into
the package `pure/go/modules`, with the tests that need no more than
pure: `boru:array-util`, `boru:bin-util`, `boru:fn-util`,
`boru:logic-util`, `boru:math-util`, `boru:matrix-util` and
`boru:type-util`. `lang`'s resolver answers them from `modules.All()`
beside its own, so the default registry is unchanged and every import
and `describe` answers as before. Each module is a function, not a
package variable, and so is every table it builds — its words, its
exports, its docs and examples — and pure's own `ArrayModuleNatives` and
`TPartialNatives`: a variable built by calls is built at init and keeps
linked every handler it reaches, so a host that offered one module
linked all seven. Now a host links the modules it names and no others,
and `TestNoPackageVariables` keeps it so. The docs-and-examples ratchet
lang held for these modules is pure's (`TestDocsAndExamples`), and
lang's aliases for the moved code that nothing called are gone. The
seven came under pure's rule for an Integer a program gives — it is
tested as the `int64` it is before it becomes an `int` — and `make
test-32bit` showed the matrix words breaking it: a test of their size
check could not pass 2^40 where an `int` has 32 bits, because they made
a size, an index or a shape an `int` first, so there 2^32 wrapped to 0
and `MatrixUtil.row m 4294967296` answered row 0. They test each as the
Integer it is now, against its bounds or the element cap — each
dimension, and their product — which also refuses what slipped past on
every platform: a size past the cap beside a 0, a product past it
(`mat-mul`'s, and `create`'s rows by columns) and a shape whose element
count wrapped, through which a program could end the run with
`internal_error` or the process out of memory. `make MatrixUtil.Tensor`
reads the shape of nested lists down their first sub-lists and holds it
to the cap before it reads a number: lists that hold one sub-list many
times over cost a handle a place, and were flattened until the process
ran out of memory. `scalb` holds its exponent to ±4096, past which no
answer changes, before it makes it an `int`, and answers NaN for a NaN
one: Go leaves a float past an `int`'s range to the platform, and `1.0
MathUtil.scalb 1e300` was 0.0 on amd64. pure's spec test runs the
modules' own files and `corpus-modules.tsv` with `modules.All()` behind
the resolver: 3,081 rows on pure alone, against 2,609 — 251 in the seven
modules' own files, 87 in `corpus-modules.tsv`, and 134 in 18 files
whose rows import one of the seven. pure's own coverage is 100% (9,324
statements; 34 allowlisted). The tier-2 program offers two of the
modules, `boru:math-util` and `boru:logic-util`, and imports both:
static, 12,533,663 bytes (8,642,216 stripped), 27,712 more stripped than
slice 14's, and 2,648,645 bytes larger than tier 1, which leaves 497,083
bytes of §3.8's 3 MB. Without them it would be 142,800 bytes smaller
than slice 14's, which linked the array module's words and `tpartial`
whether a host offered their modules or not. A module costs what it
links: `boru:logic-util` 34,422 bytes, `boru:fn-util` 83,544,
`boru:bin-util` 112,752, `boru:type-util` 115,473, `boru:math-util`
162,240, `boru:array-util` 205,397 and `boru:matrix-util` 214,171; all
seven 796,458 (610,752 stripped). So a tier-2 host that offers all seven
is 3,268,569 bytes larger than tier 1, 122,841 past §3.8's 3 MB, though
inside it stripped (2,385,456): whether the bound holds such a host, and
the string modules to come, is open. The tier-2 program starts in
3.3–4.1 ms, as main's tier-2 binary does in the same interleaved runs
(3.4–4.3 ms; tier 1 2.7–3.6 ms; an empty Go program 1.0–1.4 ms), and two
runs of 16 paired rounds put it 0.10 ms and 0.14 ms below main's; with
all seven modules, 3.6–4.0 ms, 0.14 ms below. The tier stays inside
§3.8's 8 ms. A module's words are not installed flat into a registry:
ruling 18 removed that (§3.5).

Done for `pure`, slice 16. `boru:string-util` and `boru:fmt` are
pure's, with the source formatter (`pure/go/formatter`, from
`lang/go/formatter`) that `boru:fmt`, `boru fmt`, the language server
and the web playground share; it needs the parser's token stream and
nothing else. `boru:fmt` moved whole (`modules.Fmt`). `boru:string-util`
moved without what pure may not hold: its Unicode normalisation reaches
`golang.org/x/text`, which is no kernel dependency (ruling 10). A host
gives the module a normaliser — `modules.StringUtilWith(norm)`, where
`norm` puts text in the form a program names — and `lang` gives it
`native.NormalizeUnicode` (since `pure-format` part 2a,
`normalize.Unicode`), over `x/text`, so the default registry is
unchanged: `normalize` and every `norm` option answer as before, and
`describe` shows the same pages. Built without one
(`modules.StringUtil()`, which `All` holds), the module has no
`normalize` word, and a `norm` option that asks for normalisation is
refused with `string_option_error` and a hint that names the host, where
`{norm:false}` runs; `normalize` itself goes to `pure/format` with
`x/text` (§3.6). The last of the five words that reached
`voxgig/struct`, `pad`, is rewritten on values: a value that is not a
string pads as boru spells it — the text `concat` joins it by — where
the round trip padded its JSON. So a list pads as `[1 2]`, not `[1,2]`;
a map keeps its order and quotes its strings (`{a:'x' b:1}`, not
`{a:x,b:1}`); an Integer past 2^53 keeps every digit; a type literal
pads as its name, not as the empty text; `none` in a list is `none`, not
`null`; and markup is not escaped (`['<a>']`, not `[\u003ca\u003e]`).
A negative width is refused for a value as it was for a string, where
the round trip padded on the left; a width past the cap on one string is
refused before anything is built, where `pad 1000000000 42` did not end;
and a list that holds itself is refused. `lang/spec/string.tsv` pins
each. The formatter built one thing at init, the 64 KiB run of spaces
every pad slices, and under the modules package it would have been built
in every host that imports the package for any module; it is built on
the first pad now, and a test holds the package to calling no function
at init. What it still builds there, two small maps, the linker drops
from a binary that never reads them; a host that offers `boru:fmt`
builds them at start, 840 bytes in six allocations. pure's spec test
runs `string.tsv`, `module-string.tsv` and `module-fmt.tsv` too, and
passes over a row that asks for normalisation as the host's: 3,288 rows
on pure alone, against 3,081. pure's own coverage is 100% (11,756
statements; 37 allowlisted). The tier-2 program offers what it did and
is the size it was, stripped (8,642,216 bytes); unstripped it is
2,653,188 bytes larger than tier 1, which leaves 492,540 bytes of §3.8's
3 MB. `boru:string-util` costs a host that offers it 217,703 bytes and
`boru:fmt` 296,450 (159,776 and 213,024 stripped); all nine modules
1,252,085 (938,496 stripped). So a tier-2 host that offers all nine is
3,724,196 bytes larger than tier 1, 578,468 past §3.8's 3 MB, and
2,713,200 stripped, inside it; whether the bound holds such a host is
still open. The tier-2 program starts in 3.8–4.7 ms, the median of 16
rounds in each of eight runs, as main's does in the same runs (3.6–4.3
ms; tier 1 3.3–3.7 ms; an empty Go program 1.1–1.4 ms). Paired rounds
put it 0.00–0.20 ms above main's, where a byte-identical copy of main's
binary measures −0.01 to +0.13 ms from it, so the difference is inside
what the measure can tell apart. It runs the same package
initialisations as main's, and the formatter's, which does nothing. With
all nine modules, it starts in 3.7–4.1 ms. The tier stays inside §3.8's
8 ms.

Done for `pure`, slice 17. `boru:report` and `boru:scry` are pure's
(`modules.Report`, `modules.Scry`), from `lang/go/modules`: the first
half of praxis's slice 17, whose inventory left the two to the purity
gate. Neither acts on the world. Report's four words render what they
are given as the String the caller prints or composes; scry's read the
registry of the program that calls them. One word was the host's:
`Scry.modules` lists the native modules a program may import, and only
the host knows them. So a host gives scry the list —
`modules.ScryWith(names)`, where `names` answers the bare names — and
`lang` gives it the names of its own modules
(`lang/go/modules/scry_host.go`), so the default registry is unchanged:
`Scry.modules` lists what it listed, and `describe` shows the same
pages. Built without one (`modules.Scry()`, which `All` holds), the
module has the six other words, as `boru:string-util` built without a
normaliser has no `normalize`. The seven words are made by one value,
`modules.SelfKnowledge` — the prefix of their registered names, the
namespace their errors name, the code of a word they cannot find, and
the host's list — and `boru:debug`'s frozen copies (NUR063) are made by
the same value with `boru:debug`'s names, so the two still cannot fork;
`boru:debug` itself stays `lang`'s until the slice's second half takes
it to praxis. The code scry raises for a word it cannot find,
`scry_unknown_word`, is now in the enumeration of codes (`lang`'s list,
where pure's other codes are): it never was, because `lang` passed it in
an unexported field the docexamples gate does not read, and
`SelfKnowledge`'s field is exported. pure's spec test runs
`module-report.tsv` and `module-scry.tsv` too, and passes over a row
that names `Scry.modules` as the host's: 3,309 rows on pure alone,
against 3,288, four of them rows of `corpus-modules.tsv` that import the
two modules. pure's own coverage is 100% (11,061 statements; 37
allowlisted), and the tree has 11 statements more (`lang` 224 fewer,
pure 235 more). The tier programs link what they linked: tiers 0 and 1
and the content program are main's byte for byte, and tier 2, tier 3 and
the praxis program, which import pure's modules package, link main's
symbols and are main's size stripped; unstripped they are 40, 472 and
128 bytes smaller, in the debugging information of a package whose files
changed. `boru:report` costs a host that offers it 51,505 bytes and
`boru:scry` 43,406 (36,864 and 32,768 stripped), the two 95,975 (69,632
stripped). So a tier-2 host that offers all eleven of the package's
modules is 3,826,613 bytes larger than tier 1, 680,885 past §3.8's 3 MB,
and 2,781,184 stripped, inside it; with main's nine, 3,719,374 and
2,703,360. The command-line program is 7,735 bytes larger, one page
(4,096 bytes) stripped.

Begun for `pure-format`, part 1a. The conversions between a value and
Go data are pure's (`pure/go/godata.go`, from `lang/go/native`):
`ValueToAny`, through which the struct words, jsonify's projection, the
query words and the SDK words hand a value to Go code; `AnyToValue`,
through which the tabnas readers' output and the query words' results
come back; `JsonicToValue`, which keeps a parsed number's spelling for
`read` and `StructUtil.parse`; each with a strict form and a form that
continues a walk its caller is making (`ValueToAnyOn`, and
`AnyToValueOn`, which is new: the XML reader's fallback continues its
walk with it); and `FirstCleanLine`, the headline of a decoder's
diagnostic. The format module, the struct words and the query words to
come each need them, and pure is the one module below all three.
`FirstCleanLine` takes the colour escapes out with a scan, where `lang`
compiled a regular expression when it loaded, so pure compiles nothing
at start. pure reads the jsonic parser's data types, so its row in the
purity gate's family list (`tools/puritygate/families.tsv`) names
`github.com/tabnas/jsonic/go`, which the kernel's parser requires
already: the tier-2 program links the packages it linked and is the size
it was, stripped (8,597,064 bytes, built with `-trimpath` beside main's),
and tier 1, built without Go's version-control stamp (`-buildvcs=false`),
is main's byte for byte. `lang` keeps each name its struct
words and modules call as an alias (`native/pure_shim.go`), and its own
walks take pure's conversions as steps, so the default registry is
unchanged; the names nothing called — `ValueToAny`, `valueToAny`,
`tabnasAnyToValue` and `sortedMapKeys` in `lang` — are gone. pure's own
coverage is 100% (11,925 statements; 37 allowlisted). The `pure/format`
module itself — the readers, the writers and the format registry's
defaults — is part 1b, and `boru:parse`, `boru:parselang`,
`boru:emitlang` and `normalize` are part 2.

Done for `pure-format`, part 1b. The formats are a module,
`pure/format/go` (package `format`), moved from `lang/go/native`: the
six formats that read and write — text, lines, json, jsonic, csv and
tsv — and the twelve readers of the tabnas family (`TabnasKinds`), the
nine the six leave out joining the table as read-only formats; the eight
writers (`EmitKinds`) and the one walk-based emitter they are profiles
of; and the format registry's defaults (`DefaultFormats`,
`DefaultExtensions`). It requires core, parser and pure, and passes the
purity gate: its row in the family list names the tabnas readers'
modules, the two they bring in (`directive` and `hoover`), and
`multisource`, through which a jsonic document reaches the other sources
the host's resolver gives it; nothing it links reaches the network. It
keeps no state: each table is built by the function that answers it, on
each call, so a host that never reads a format builds nothing for it,
and a test refuses a package variable or an `init` function. `lang`
keeps the host's side — the formats capability, `RegisterFormat`, the
jsonic reader's resolver through the file capability — and an alias for
each name its files and modules call (`native/format_shim.go`); the
names nothing outside the native package called (`TextFormat`,
`JSONFormat`, `LinesFormat`, `CSVFormat`, `TSVFormat`, `TabnasFormat`,
`TabnasKind`, `EmitKind`, `IsReadOnlyFormatErr`) are the format
package's alone. The signature comparison is main's (709 lines). The
module's own coverage is 100% (732 statements; 5 allowlisted), and its
tests run as linux/386 binaries in the 32-bit job. The release script
publishes it after pure: its patterns for a module's path took one
element before `/go`, and take any number now. The tier gate holds a
tier-3 program — tier 2 and the formats, which a host offers through
words of its own — static with cgo on, as §3.3 asks, and tiers 1 and 2
are main's byte for byte. The formats add 2,559,977 bytes to tier 2
(1,784,992 stripped), and 0.74 ms to its start, the median of 16 paired
rounds (tier 3 starts in 3.8–4.4 ms, tier 2 in 3.1–3.7): most of it is
the markdown reader's package initialisation (0.47 ms, 348,176 bytes),
and the format package initialises nothing.

Done for `pure-format`, part 2a. `boru:emitlang` and the Unicode
normaliser are the format module's, each in a package of its own under
it, so a host links either only when it imports it. Package `modules`
holds `boru:emitlang` as a native module (`modules.EmitLang`; `All`
lists the family's modules), moved from `lang/go/modules`, with
`NewEmitLangFn`, which makes a host's writer an emitter a program can
name; `lang` offers the module beside pure's nine (`pureModules`) and
keeps `NewEmitLangFn` and `EmitLangSpec` as aliases in its root
package. The names `lang/go/native` aliased for the emitter alone
(`EmitKinds`, `EmitOptsSchema`, `EmitAutoOptsSchema`,
`NaturalEmitKind`, `EmitErrorCode`, `EmitKindNames`, and core's
`IsOptionsType`) had no caller left once it moved, and are gone: the
module calls the format package and core by their own names. Package
`normalize` holds `Unicode`, the normaliser over
`golang.org/x/text/unicode/norm`, moved from `lang/go/native`
(`NormalizeUnicode`), which `lang` gives `boru:string-util`
(`StringUtilWith(normalize.Unicode)`). The module now requires check,
whose dry-pass wrap the module's `register` keeps, and `x/text`, which
the family's row in the purity gate's list names and only `normalize`
imports. The module's tests moved with it and run on pure's sets, where
`def` and `fn` are not words, so a test binds a name from Go; the docs
ratchet holds the module's exports as it holds pure's modules, and
`lang/spec/module-emitlang.tsv` runs on the family: 43 of its 53 rows
pass there, and the other 10 use a word the whole language holds. The
default registry is unchanged — the signature comparison is main's (709
lines), and `describe` shows the same pages — and the module's own
coverage is 100% (873 statements; 9 allowlisted). The tier-3 program
now offers `boru:emitlang` and `boru:string-util` with the normaliser,
and is static with cgo on; tiers 0–2 are main's byte for byte. Offering
both adds 286,720 bytes to tier 3, stripped (386,070 unstripped):
36,864 for `boru:emitlang`, 135,168 for `boru:string-util` itself, and
114,688 more for the normaliser's tables. The start does not move: the
median of 8 paired rounds is 0.08 ms faster than main's tier 3, within
the rounds' spread (−0.15 to +0.26 ms). `boru:parse` and
`boru:parselang` are part 2b.

Done for `pure-format`, aontu's include (ruling 17). aontu reads an
include, `@"path"`, itself, with `os.ReadFile`, past the run's file
operations, and offers no hook through which they could answer: an
include read the disk under a policy that denied reads, a mount, an
in-memory file system or no file capability, and `boru check` read one
to fold a literal `parse aontu` (NUR560). `parse aontu` and `boru:model`
now refuse a source with an `@` in it unless the run's file access is
unrestricted — the operating system's file operations, with no policy,
no mount and no `__sys.fs` `mem` or `overlay`
(`native.AontuIncludeRefusal`, praxis's `AontuIncludeRefusal` since
`praxis-sdk`'s second slice) — with `permission_denied`, or
`capability_not_installed` when no file capability is installed. Any
`@` counts, since a test that read the grammar could read it wrong; one
inside an aontu string can be written `\u0040`. The check pass refuses
every include, so its fold falls back to the dynamic type and reads no
file. `boru:model` decides when the model is made, as it takes its file
operations, because a watched model rebuilds on a goroutine that must
not read the registry; it reports the refusal among the build's errors,
and reads a relative include against the model's base without changing
the process's working directory, where voxgig's resolver changed it for
every goroutine. What remains is NUR560's: a module body that `boru
check` runs reads an include from the disk, not through the overlay
that holds the body's writes, and the refusal reaches past an include,
to any `@` and to any policy, `trusted` too. Both go when aontu takes
the resolver for an include from its caller, and the include reads
through the run's file operations.

Done for `pure-format`, part 2b. `boru:parselang` and `boru:parse` are
the format module's. Package `modules` holds `boru:parselang`
(`modules.ParseLang`, which `All` now lists beside `boru:emitlang`),
moved from `lang/go/modules`, with `NewParseLangFn` and
`NewFormatParserFn`, which make a host's parser, or a format's reader, a
parser a program can name. Its kinds are the tabnas readers'; a host
adds its own after them with `ParseLangWith`, each a `ParseKind` that
brings its own `describe` page. aontu is such a kind: it reads an
include from the disk itself, past anything a host could pass it (ruling
17, NUR560), so it stays the language's
(`lang/go/modules/parselang_aontu.go`) until aontu takes the resolver
for an include from its caller. `lang` offers `ParseLangWith` its aontu
kind, so the default registry's kinds, and their order, are main's.
`boru:parse`, which builds a parser from an ABNF grammar, has a package
of its own, `grammar` (`grammar.Parse`), because the abnf and bnf
packages it imports build their tables when the program starts: a host
that does not offer the module does not link them. The two modules read
a parser's source (a String, or a `{src:…}` map) through one internal
package, `parsesrc`. `lang` keeps its names as aliases (`ParseLang`, now
the family's `ParseHandler`, `ParseLangSpec`, `NewParseLangFn` and
`NewFormatParserFn`), and its `go.mod` no longer requires tabnas's
`abnf` and `parser` directly. Two things a program can see differ from
main, both because the module is built on a home of its own:
`ParseGrammar` is the module's type, so `extend_owner` refuses extending
a built-in word such as `size` on it, where main allowed it as it allows
any type the program mints; and the count that names a parser's inner
word, `parse-parser-N`, is the home's, so it starts at 1 on each
registry, where main's was one count across the process, written without
a lock. The modules' tests moved with them and run on pure's sets;
`lang/spec/module-parse.tsv` runs on the family (2 of its 34 rows pass
there, and the other 32 reach a word the whole language holds), and so
does `module-parselang.tsv` (32 of 74; 24 reach such a word, import
another of the language's modules or write the lambda's `=>`, and 18
name the aontu kind, which only the language offers). The default
registry is unchanged — the signature comparison is main's (709 lines),
and `describe` shows the same pages — and the family's own coverage is
100% (1,882 statements; 11 allowlisted). The tier-3 program offers both
modules, which add 884,736 bytes to it, stripped (1,162,500 unstripped):
36,864 for `boru:parselang` and 847,872 for `boru:parse`. A host that
offers neither links neither: main's tier-3 program, built on this tree,
links the same symbols at the same size. abnf and bnf initialise in 0.08
to 0.12 ms (48,024 bytes in 576 allocations), and the start moves by
0.16 ms, the median of 32 paired rounds, within the rounds' spread (−1.4
to +0.8 ms).

Done for `pure-query`, part 2. The query languages are a module,
`pure/query/go`, whose package `modules` holds `boru:minilang`
(`modules.MiniLang`; `All` lists the family's modules), moved from
`lang/go/modules` with `NewMiniLangFn` and `MiniLangSpec`, which `lang`
keeps as aliases in its root package. `boru:query` is not here: its
words read a SQLite store, and it goes with the store to
`praxis/sqlite/go`. What a pure module cannot know it asks its host for
(`MiniLangWith`, `MiniLangHost`): the grammar of the Micron literals,
which links `net/mail`, and the jq functions that read the machine —
`now`, `localtime`, `strflocaltime`, and a `strptime` whose format names
a time zone. A host that gives none has them refused, with
`capability_not_installed` and a hint that names the field to set;
`lang` gives basic's Micron reader and gojq's own functions
(`modules/minilang_host.go`), so the whole language answers as it did.
A jq filter's `env` and `$ENV` stay empty, and `input`, `inputs`,
`import` and `include` stay refused. The compiled patterns of `re`,
`gex`, `xp` and `sp` were held in maps the whole process shared, without
bound; each import now builds the module afresh, with caches of its own
that hold at most 512 sources each, and its home registry is
`pure.ModuleHome`, where it was a whole default registry. The type
exports' docs (`Re`, `Gex`, `Jp`, `Jq`, `Xp`, `Sp`), which `describe`
never showed — a native module's docs reach its function exports only —
are `MiniLangWith`'s Go doc now. The module's tests moved with it and
run on pure's sets, with the mini sugar bound as a host binds it:
`lang/spec/module-minilang.tsv` runs on the family, where 129 of its 195
rows pass, 54 use a word, a module or a sugar the whole language holds,
and 12 read what a host that gives nothing withholds. The default
registry is unchanged — the signature comparison is main's (709 lines),
and `describe` shows the same pages — and the module's own coverage is
100% (1,346 statements; 5 allowlisted). The tier-3 program now offers
`boru:minilang`, with nothing from its host, and binds the mini sugar;
it is static with cgo on, and tiers 0–2 are main's byte for byte. The
module adds 2,011,136 bytes to tier 3, stripped (2,715,256 unstripped):
gojq, ojg, xpath and tabnas/expr, and gojq's `net/url`, which only
parses. It adds about 0.26 ms to the start — the median of three
interleaved rounds of 300 runs, against a tier 2 that moved by none —
most of it gojq's package initialisation.

Done for `pure-struct`, part 0. The struct words, `walk`'s results and
the SDK words converted a Go library's result back to a value with a walk
of `lang`'s own, a second copy of pure's that refused a Go type it did
not know where pure's gives the type's string form. That walk is pure's
now: `pure.AnyToValueExact` is pure's walk in an exact mode, which
refuses an unknown Go type, naming the first one met, and refuses data
nested past the bound with `evaluation_limit`. `lang` calls it by the
name the walk had (`anyToValue`), so every word answers as it did, and
only the unknown type's message, which nothing pins, reads differently.
The move of `boru:struct-util` itself is part 1.

Ruling 16 replaced part 1: `boru:struct-util` is removed from boru, not
moved (item `struct-removal`). Its words — voxgig/struct's `merge`,
`getpath`, `setpath`, `clone`, `walk`, `transform`, `inject`,
`validate`, `jsonify`, `reify`, `parse` and the rest — have no module
to replace them: a path is `get`, `set` and a dotted reach (a nested
write is a `set` at each level), JSON text is `emit json` and
`parse json`, an instance from a map is `make`, and a tree walk is the
core `walk`. The kg pipeline, which called the module, uses those words
now, and every id in the graph is the same: kg
writes the canonical text it hashes itself (`kg/identifiers.boru`),
byte for byte as jsonify wrote it. Three error codes go with the words
(`merge_error`, `reify_error`, `setpath_error`), and so do the two
helpers in pure that only `merge` called. `voxgig/struct` stays in the
build as an indirect requirement: `voxgig/udk`, behind the SDK words,
requires it, so `lang` still does not build for 32-bit targets.

Done for `praxis`, slice 1. The module `praxis/go` exists, and holds
what the effectful words stand on: the permissions model a host confines
a program with (`praxis/go/policy`, with its seven built-in profiles)
and the capabilities a host hands a run (`praxis/go/capabilities`): the
file systems — the real one, the in-memory one, the overlay and the zip
— the environment, the terminal probe, the clock, the HTTP transport
with its TLS configuration and identities, and the debugger's step
control. Both packages moved from `lang/go` whole, and no forwarding
package is left behind: the 149 files in `lang`, `cmd` and `test` that
imported either one import it from `praxis/go` now, and `lang` keeps the
names a host uses from its root package (`lang.Policy`, `lang.FileOps`,
`lang.Clock`, `lang.HTTPOps` and the rest), aliases as they were. No
word moved, so the default registry is unchanged — the signature
comparison is main's (709 lines), and `describe` shows the same pages.
The module requires the parser, which reads a profile, and `fsnotify`,
`x/sys` and `x/term`; `lang` reaches `fsnotify` only through it now. The
kernel asks the installed policy through interfaces of its own, so
`core` does not require the module, and the purity gate refuses a pure
module that does. The packages' tests moved with them, and the TLS and
HTTP configuration, the environment and the terminal probe, which only
`lang`'s tests reached, have tests here now, among them a mutual-TLS
handshake between the client's half and the server's; the module's own
coverage is 100% (2,137 statements; 1 allowlisted). It builds for linux,
darwin, windows, freebsd, js/wasm and wasip1; its tests run as linux/386
binaries (`make test-32bit`) and under the race detector, and the
platform workflow runs the lock and memory-map tests at their new path.
The words follow it in the slices after this one.

Done for `praxis`, slice 2. Four more packages moved from `lang/go`
whole: the machinery of three modules that are to follow them here. They
are the core of the terminal toolkit that `boru:tui` draws with
(`praxis/go/tuikit`, on the standard library alone), a program in strict
stack order with `boru:test`'s shrinker over it (`praxis/go/stackform`
and `praxis/go/modules/test/shrink`, over the kernel), and the server
and client that `boru debug` attaches through (`praxis/go/debugserve`).
The debug server named its registry through `lang/go/native`'s aliases;
it names the kernel's now (`*core.Registry`) and lists the words from
`pure/go/help`'s index as before, so the module requires the kernel and
`pure`. The 33 files in `lang`, `cmd` and `wpg` that imported one of the
four import it from `praxis/go`, and no forwarding package is left
behind. No word moved: the signature comparison is main's (709 lines),
and `describe` shows the same pages. The tests moved with the packages.
Those that ran a program on `lang`'s registry run on one of the kernel,
`basic` and `pure` — the stack form's equivalence suite among them, with
the `=>` sugar bound to `basic`'s `afn` as `lang` binds it. The debug
client's stepping verbs, the server's gate on routes mounted from
outside, a refused transport and the virtual terminal's cursor, which
only `cmd`'s tests reached, have tests here now. The module's own
coverage is 100% (3,570 statements; 2 allowlisted).

Found by the inventory for `praxis`' third slice, and fixed on its own: a
jsonic include read past the run's file access (NUR561). A jsonic
document's include, `@"path"`, is read by the resolver its format holds,
and the registry's jsonic format held one over the operating system's
file operations: `setup` built it from them before the policy wrapped
them, and the rewire `SetHostFileOps` ran had nothing to rewire, as the
formats did not exist yet. Under a policy that let a run read only
`allowed/**`, a document there came back with the secret it included,
though reading the secret itself was refused; under `sandbox`, a
document read from stdin did the same; under `__sys.fs` `mem`, an include
read the disk, not memory; and a module body, which shares its
importer's format table, read through the same resolver. Now nothing on
the table holds file access: a read gives a jsonic format with no
resolver one over the reading registry's `EffectiveFileOps`, for that
read alone (`native.readingFormat`) — the policy-wrapped file
operations, a mount, `__sys.fs` `mem` or `overlay`, the overlay in which
`boru check` models a module body's writes — and a refused include reads
as not found (`multisource_not_found`). A format a host installed with a
resolver of its own keeps it. The binding is per read, not per registry,
because module bodies and forks share the table. It also takes the
formats out of `SetHostFileOps`, which the third slice moves to
`praxis`.

Found while proving that fix, and fixed on its own: a rule over paths was
matched against the path as written (NUR562). `**` matches `..` as
readily as a name, so under `allow read where path ["allowed/**"]` a run
read `allowed/../secret` — the file beside `allowed/` — directly, by an
absolute path and through a jsonic include, while `./allowed/x`, which is
under `allowed/`, was refused; and past a symbolic link the operating
system walked `..` from the link's target, so the file read was not even
the one the path named. An import admitted by `module ["./vetted/**"]`
ran `./vetted/../evil.boru`. Now the evaluator matches a `fileops`
check's `path` and `to` in clean form (`policy.CleanPath`: `.` and `..`
resolved lexically, separators collapsed, `/`), the file operations'
wrapper checks that path and hands the operation the same one, a
symbolic link's `to` is the file it points at from the link's directory,
and a file module is named by its ref cleaned, keeping a leading `./`,
for the import's check, its subscope and its exports' gates. The
cleaning is lexical: a link under an allowed directory still leads where
it points.

Done for `praxis`, slice 3. The slots a registry holds the capabilities
in, with the functions a host installs them by and a word reaches them
through, moved from `lang/go/native` to the package `praxis` at the
module's root: the keys of the file system (with the three layers made
on first use: in memory, an overlay, and the overlay in which
`boru check` models a module body's writes), the policy, the clock, the
environment, the terminal probe, the HTTP transport, the debugger's
hooks and the script's arguments, and their accessors
(`capabilities.go`); the policy's wrapper of the file system
(`permissioned_fileops.go`) and the stub that answers when a policy
uninstalls it (`notinstalled_fileops.go`); `FileAccessUnrestricted`, the
condition aontu's include is allowed on; and the adapter that gives a
gate's refusal its code (`policy_error.go`). Three names are exported
that were not, because `native` reaches them from outside: the stub
(`NotInstalledFileOps`), which the aontu guard recognises, and the
stub's error (`*NotInstalledError`) and the adapter
(`PolicyRefusalCoded`), from which the file words build their errors.
`native` keeps the old names — eleven constants and twenty-one one-line
functions in `praxis_shim.go`, as it keeps pure's — so no caller in
`lang`, `cmd` or a host changed. The slots of the families still in
`lang` keep their keys there (`native/capabilities.go`: the formats and
their extensions, SQLite, the log sinks, the TLS identities and
transports, and the buffered standard input) and move with their
families. No word moved: the signature comparison is main's (709
lines). The codes the adapter attaches are registered by `lang`, as
before; the error-code gate finds the site that attaches them in
`praxis/go`. The comments that moved had named two functions that no
longer exist (a fall-back to the interpreter and a rewrap pass) and
called a refusal a compile failure; they say what the code does now, and
describe the `lang` functions they cite (the fetch check, the reader's
resolver, the module loader's walk) rather than name them. The tests
moved with the code and run on the kernel's registry alone. Every method
of the stub fails with its error; every method of the wrapper is refused
before the file system is reached and checks the operation it will do;
and every arm of every accessor is taken: the program's `__sys.fs`
switches, a check's modelled writes, each case in which file access is
or is not unrestricted, the environment as the `read-only` profile
filters it, and each capability uninstalled. The module's own coverage
is 100% (3,872 statements; 2 allowlisted).

Done for `praxis`, slice 4. The first words moved: `print`, to the
package `output` (`output.InstallPrint`, the set `praxis/print`), and
the source-location words `__folder` and `__file`, to the package
`fileinfo` (`fileinfo.Install`, the set `praxis/file-info`). The
inventory had put both sets in the root package. They are in leaf
packages instead, because the root links the capability
implementations, and through them `net`, `net/http`, `crypto/tls` and,
with cgo on, the C library: 219 packages where `output` needs 110, the
kernel's. A tier-2 host that wants its scripts to print installs that
one set (§3.3), and must not link the network with it. Each leaf
imports the kernel alone (`fileinfo` also `path/filepath`). The tier
gate has a sixth program, `withprint`: tier 2 with the two sets and the
process's standard output as the run's, statically linked with cgo on
for this machine, linux/amd64, darwin/arm64 and windows/amd64, and
printing its greeting through `print`. With the root package linked as
well, the gate fails and names the path through `capabilities` to
`net`. `lang` installs the two sets at the positions in `langSets` that
`lang/print` and `lang/file-info` had. The set names changed; nothing
reads them (`Installed` is asked only of `pure/arithmetic` and
`basic/definitions`). No word changed: the signature comparison is
main's (709 lines). The nine print tests and the file-info test moved
with the words and run on the kernel's registry. New tests cover:
- a second install, which adds no second signature;
- a value past the depth bound, refused with nothing written;
- a registry without the set, where `print` is an undefined word;
- relative and absolute file paths, built with `filepath` so the test
  holds on Windows;
- the handlers with no registry;
- an example for each package.

The two packages' own coverage is 100%. The citations of the old files
— NUR020's evidence, `lang`'s guide, the log module's design note and
two comments — name the new ones.

Done for `praxis`, slice 5. `boru:rand` moved to the leaf package
`modules/rand`, the first of praxis's native modules. It is built on
pure's kit (`pure.NativeModule`, `pure.ModuleHome`, `pure.Wrap`) and
imports the kernel, pure and the standard library, and nothing of
praxis's root. Its seed is the host's to say:
- `Module` seeds the generator a registry's import builds from the wall
  clock.
- `ModuleWith` takes the seed from a function of the importing registry.
  `lang` passes the run's clock, as before, so the spec rows that pin what
  an unseeded program draws under the runner's fixed clock are unchanged.

A module that read a clock slot itself would have to import the root.
The homes the module's words run on are natives-only registries now, not
whole language registries: one for an import and one for each
`Rand.with-seed` instance. On the CLI, 2,000 `Rand.with-seed` calls
took 1.96–2.08 s on main and take 0.13–0.14 s. A bare `import
"boru:rand"` took 24–31 ms against the CLI's 19–21 ms start. It now
takes 18–20 ms, inside the start's own spread. `Instance` and `Natives`
serve `boru:test`:
- check-prop binds `r` to an `Instance`;
- the shrinker replays a generator's stack form on a language registry
  with the `Natives` under their dispatch names.

`BuildSeededRandRegistry`, which builds that registry, stays in `lang`
until `test` moves. In `lang`, rand leaves the table of `lang`'s own
modules for the table of the layers below it (`layerModules`, named
`pureModules` until now). `InstallRandExports` goes through the shim
pure's modules use. `rand_error` is still registered by `lang`, and the
error-code gate finds its minting sites under `praxis/go`. No word
changed: the signature comparison is main's. `rand-with-seed` is
registered on the import's home, where it had a registry of its own, so
`lang`'s seam test of that registry is gone with it.

The 23 tests moved with the code. They run on a registry of the kernel,
`basic` and `pure`, and a seam over the home (`newHome`) drives the
failure arms. New tests cover:
- a module whose home fails, refused at its import;
- the seed asked once per importing registry, and a later import there
  binding the same generator;
- the dispatch names;
- a stepless generator body;
- a `break` that escapes `Rand.map-from`;
- the check-mode models of NUR330;
- the docs-and-examples ratchet;
- an example.

The package's own coverage is 100% (146 statements, none allowlisted).
The tier gate's `withprint` program is renamed `withpraxis`. It offers
`boru:rand` beside tier 2's modules and draws a seeded value, statically
linked on the four platforms. If the module imports the root, the gate
fails and names the path through `capabilities` to `net`. The citations
of the old files in four design notes and five comments name the new
package.

Done for `praxis`, slice 6. `boru:time-util` moved to the leaf package
`modules/timeutil`, with the words it holds: the constructors,
accessors, comparisons, formatting and zones (`words.go`); the `add`,
`sub`, `div` and `mod` overloads an import transplants onto the bare
words (`arith.go`); and `now` and the words that wait — `sleep`,
`timeout`, `interval`, `await` and `cancel` (`async.go`, `await.go`).
It is built on pure's kit, as `boru:rand` is, and imports the kernel,
the checker (for `await`'s check-mode model), basic's content types and
pure, and nothing of praxis's root. Its clock is the host's:
- `Module` reads the wall clock.
- `ModuleWith` takes a function of the registry a word runs on. `lang`
  passes the run's clock, as before, so the spec runner's fixed clock
  still fixes what `TimeUtil.now`, `now-local`, `today` and `today-utc`
  answer.

The slice's first commit is a fix. `TimeUtil.elapsed` measured to the
wall clock while `now` read the run's: under the spec runner's clock
(2021-01-01), `TimeUtil.elapsed TimeUtil.now` answered 52,360 hours. It
now measures to the run's clock. On the CLI that is the wall clock, so
nothing changes there. Three rows of `lang/spec/module-time.tsv` pin it
under the fixed clock, and the row that took 1700000000 as a past
Instant takes 1600000000, which is before that clock.

The module's home is a natives-only registry (`pure.ModuleHome`), not
the whole language registry it was. On the CLI a bare `import
"boru:time-util"` took 18.8 ms (median of 25) against an empty
program's 15.0 ms. It now takes 14.9 ms against 14.9. The types the
module owns — TimeOfDay, the durations, Timezone, Timeout and Interval —
are still minted at each import from the importing registry's counter.
A body that `await`, `timeout` or `interval` runs still goes on a fork
of the importing program's registry.

The module is not for the static tiers yet. Its temporal types are
basic's content package's. That package validates its structured
scalars (Email, URL, IP) with `net`, which brings in the C library when
cgo is on: the tier gate's `withcontent` case. So `withpraxis` does not
offer the module. The gate holds it another way. A third check keeps
every leaf of praxis — `output`, `fileinfo`, `modules/rand` and
`modules/timeutil` — from importing the root package or `capabilities`
on the four platforms, and names the chain when one does. With the root
imported into `modules/timeutil`, it fails on all four. Moving the
temporal types out of content, into a package that links no network
code, would let `withpraxis` offer the module. That is a follow-up.

In `lang`, time-util leaves the table of `lang`'s own modules for
`layerModules`. `InstallTimeExports` goes through the shim pure's
modules use, which transplants the overloads as the import does.
`lang`'s test harnesses register the waiting words bare, through
`timeutil.AsyncNatives`. The codes the module raises are still
registered by `lang`. Fourteen aliases in `lang/go/native` lost their
last caller and are gone. No word changed: the signature comparison is
main's (709 lines).

The 145 tests moved with the code, six of them renamed. They run on a
registry of the kernel, `basic` and `pure` that offers the module. New
tests cover:
- every row of `module-time.tsv` (139), on that registry under the
  spec clock;
- `elapsed` under a fixed clock;
- `await` refusing a shared container in each of its four modes, and
  finding one through a function's captures and through its body; its
  literal words are not opaque;
- `await`'s check-mode diagnostic for an unknown mode, and its return
  models;
- a `sleep` that ends with the run's context;
- the docs-and-examples ratchet, which `lang`'s no longer covers for
  this module;
- an example.

`lang` keeps a test that the module it offers reads the run's clock. The
package's own coverage is 100% (767 statements; 2 allowlisted). The
citations of the moved code in five design notes, NUR545, `lang`'s guide
and five comments name the new package.

Done for `praxis`, slice 7. `boru:log` moved to the leaf package
`modules/log`, with the code it holds: the levels, records, emission
and the words that set them (`words.go`); named loggers (`logger.go`);
spans (`span.go`); the counter, gauge and histogram instruments
(`metrics.go`); the sinks and the host's seam (`sinks.go`); the builder
(`log.go`); and the describe text (`docs.go`). It is built on pure's
kit, as `boru:rand` and `boru:time-util` are, and imports the kernel,
praxis's policy package, basic's content types (a record's timestamp is
a DateTime) and pure, and nothing of praxis's root. Its clock is the
host's, as time-util's is:
- `Module` reads the wall clock.
- `ModuleWith` takes a function of the registry a word runs on. `lang`
  passes the run's clock, which is the clock main's words read, so the
  spec runner's fixed clock still stamps every record, span and
  measurement.

The slot that holds the sinks is the package's: `CapSinks`, under the
same key (`engine.logsinks`), with `HostSinks`, `SetHostSinks` and
`RegisterHostSink`. The Go names lost their `Log` prefix with the move
(`SinkRegistry`, `SinkSpec`, `Record`, `Level`). `lang/go/native`'s
names for them are gone, as slice 6's aliases went. Nothing outside
`lang`'s `native` and `modules` packages used them, and `lang`'s root
package never offered them. The module's gates read the kernel's policy
slot (`core.CapPolicy`) themselves. What `log:emit` denies — a record,
a span's start or end, a measurement — is dropped. A sink that
`log:install` denies is refused with `log_error`. `SetHostSinks`
empties the slot under a policy that does not install the `log` scope.
All three are main's behaviour.

The module's home is a natives-only registry (`pure.ModuleHome`), and so
is each logger's, span's and instrument's. On main every one of them was
a whole language registry. Medians of 25 runs on the CLI, main against
the branch, in two rounds:
- an empty program: 16.8 and 16.1 ms against 14.5 and 15.4;
- a bare `import "boru:log"`: 19.0 and 21.1 ms against 15.8 and 17.4;
- 100 loggers, each logging once: 140.6 and 149.9 ms against 27.5 and
  31.2, so a logger cost about 1.2 ms on main;
- 100 `Log.with-span` bodies: 25.7 and 28.9 ms against 22.3 and 23.6.

The module is not for the static tiers yet, for time-util's reason: a
record's timestamp is one of basic's content types, and that package
links `net`. So `withpraxis` does not offer it. The tier gate's leaf
check holds `modules/log` with the other four leaves. With the root
imported into `modules/log`, it fails on all four platforms and names
both chains, to the root package and to `capabilities`. Every tier
program is main's byte for byte (`tier0` to `tier3`, `withpraxis`,
`withcontent`). The CLI grows by 6,597 bytes, 12,288 stripped.

In `lang`, log leaves the table of `lang`'s own modules for
`layerModules`: `modules/log_host.go` offers `ModuleWith` with the run's
clock. `InstallLogExports` goes through the shim pure's modules use. The
codes the module raises are still registered by `lang`. No word changed:
the signature comparison is main's (709 lines).

Six of the module's describe examples were wrong. `Log.with` and
`Log.span` were shown with a body, which neither runs; `Log.with-span`
with a placeholder; and the three instruments with a value, which none
records. `Log.with` answers a logger, `Log.span` a span that `finish` or
`Log.end-span` ends, and each instrument a value whose `add` or `record`
takes the measurement; the examples now show that. A new test runs every
example of the module and fails if any is refused.
`checkLogInstall`'s last statement carried a `//covergate:allow` that
called it unreachable. A policy that allows the install reaches it, and
a test now does.

The 61 tests moved. 47 went into the package under their own names,
and two stayed in `lang`, since they need its check pass and its
install shim.
The twelve seam tests became eight: the seven that made a home's
registry fail are three, one per kind of home, and the install-policy
test checks a denying policy as well as an allowing one. The test of
the slot's nil registry moved with the slot. New tests cover:
- every row of `module-log.tsv` (50), on a registry of the kernel,
  `basic` and `pure` that offers the module, under the spec clock;
- the wall clock under `Module` and a host's clock under `ModuleWith`;
- the module's home refused;
- the docs-and-examples ratchet, which `lang`'s no longer covers for
  this module, and the examples run;
- an example.

`lang` keeps a test that the module it offers reads the run's clock. The
package's own coverage is 100% (697 statements; 1 allowlisted). The
citations of the moved code in the module's design note,
`MODULE-SECURITY.0.md`, `STDLIB-ALLOCATION.0.md`, `module-log.tsv`,
`lang`'s and praxis's guides, `AGENTS.md` and the READMEs name the new
package.

Done for `praxis`, slice 8. `boru:io`, with the file, stream and
environment words, moved to the package `modules/io`, with the code it
holds:
- `IO.read` and `IO.write`, their decoding and encoding, text encodings
  and positioned writes (`readwrite.go`, `fileio.go`, `encoding.go`,
  `binary.go`);
- the file-system words and the Pathon `list` and `remove` an import
  adds to the bare words (`fs.go`, `folder.go`, `temp.go`);
- File handles, advisory locks, memory maps, mounts and watches
  (`handle.go`, `close.go`, `lock.go`, `mmap.go`, `mount.go`,
  `mount_handle.go`, `watch.go`);
- the standard streams and line reads (`stream.go`, `lines.go`);
- every native (`words.go`), the module's types (`filetype.go` and the
  files above), the builder (`io.go`), the host's side of the formats
  (`formats.go`, `slots.go`) and the describe text (`docs.go`).

It is built on pure's kit, as the other modules are. Unlike them it
imports praxis's root package: its words reach the file system, the
environment, the script's arguments and the terminal probe through the
slots there. It imports the kernel, the checker (its words' check-mode
return models), basic, the root package with `capabilities` and
`policy`, pure, and `pure/format`. So praxis now requires `pure/format`,
for the formats a read decodes with, and `x/text`, for the text
encodings a read or a write may name.

The slots of the format registry, the extension map and the buffered
standard input are the package's, under main's keys (`CapFormats`,
`CapExtensions`, `CapStdinLines`), with `HostFormats`, `SetHostFormats`,
`HostExtensions`, `SetHostExtensions`, `RegisterFormat` and
`InstallStdinLines`. `lang/go/native` names them in `io_shim.go`.
`MakeFileOpsResolver`, the jsonic reader's include resolver over a file
system, is the package's too. The SQLite store's key, `CapSQLite`,
moved to praxis's root. A read that decodes a table stores it in the
host's table store, which `modules/io` reaches through an interface of
one method, so it links no SQLite. The store and its accessors stay in
`lang`. `SetHostSQLite` given a nil store now empties the slot: a nil
store held there would read as a store through that interface, and a
read would call it.

Twenty-six exported names leave `lang`:
- `modules.BuildIOModule`;
- in `native`, the module's natives (`IOModuleNativeFuncs`,
  `IOModuleTypes`, `IOWordExtensions`), the minting and constructors of
  its six types (`MintStreamKind`, `NewStreamKind` and their kin for
  FileType, Watcher, File, Lock and Mmap), its resource records
  (`FileHandleInfo`, `LockInfo`, `MmapInfo`, `WatcherInfo`) and
  `MakeFileOpsResolver`;
- five aliases of `pure/format`'s names that lost their last caller
  (`DecodeOpter`, `JsonicFormat`, `ReadOnlyFormat`, `TabnasKinds`,
  `TabnasParser`).

Nothing outside `lang` used them, and its root package never offered
them; `lang`'s tests that did now take the natives from `io.Natives`.

The module's home is a natives-only registry (`pure.ModuleHome`). On
main each import built a whole default language registry. Medians of
25 runs on the CLI, main against the branch, in two rounds:
- an empty program: 16.9 and 16.2 ms against 16.9 and 16.3;
- a bare `import "boru:io"`: 21.5 and 21.3 ms against 17.7 and 18.0;
- a JSON document written to memory and read back: 24.2 and 24.1 ms
  against 21.3 and 21.8;
- a `stat` and an `env`: 22.2 and 22.5 ms against 18.6 and 18.2.

The module is not for the static tiers. It links the root package, and
with it the capability implementations and the network code, so the
tier gate's leaf check does not hold it. Every tier program is main's
byte for byte (`tier0` to `tier3`, `withpraxis`, `withcontent`). The CLI
grows by 16,104 bytes, 4,096 stripped.

In `lang`, io leaves the table of `lang`'s own modules for
`layerModules`. `InstallIOExports` goes through the shim pure's modules
use, so it transplants the Pathon `list` and `remove` as an import does.
The codes the module raises are still registered by `lang`. No word
changed: the signature comparison is main's (709 lines). The CLI answers
as main's does on 250 programs over the module: its describe pages, its
denials under the built-in profiles and its spec rows. The only
difference is the describe examples fixed below.

Three of the module's describe examples were wrong, and a new test runs
every example and fails if any is refused:
- `IO.open` was shown with the mode `"r"`, which it refuses
  (`open: unknown mode "r"`); it takes `read`.
- `IO.seek h 0 "end"` seeks to the start and leaves `"end"` on the
  stack. The end is `{from:"end"}`.
- `IO.watch` was shown without the body it runs on each event, and the
  call matched no signature.

The 176 tests moved under their own names. They run on a registry built
as the language builds its own, as far as boru:io reads it:
- the kernel, basic with content's kinds, pure, and praxis's print and
  file-info words;
- the process's file system and streams;
- the formats' defaults;
- a resolver that offers the module.

New tests cover:
- every row of `module-io.tsv` (159), on that registry;
- the arms `lang`'s tests reached only through the language:
  - a refusal passed through as it is;
  - a table named from a slash path;
  - a stream's failure under `read-line`;
  - `is-tty` asking the probe about the stream's own endpoint;
  - `env`, `env-all` and the script's arguments read from the host;
  - the format slots under a policy that uninstalls the `formats` scope;
  - a read decoded through the registry's file access, and one of a
    format the registry does not have;
  - a read given its options before its path;
  - the check pass's model of a write, which raises the handler's
    refusals of a read-only format and of an exclusive atomic write;
  - a write whose file operations fail;
  - the natives minting their types on the table they are given;
- the module's home refused;
- the docs-and-examples ratchet, which `lang`'s no longer covers for this
  module, and the examples run;
- two examples.

`lang` keeps three new tests:
- a read through the language stores the table in its SQLite store;
- a nil store empties the slot, and a read then stores the table nowhere;
- its colour check finds a terminal behind the kernel's writer wrapper.
  `lang` now has its own copy of the unwrapping.

The package's own coverage is 100% (1,705 statements; 1 allowlisted).
The citations of the moved code name the new package, in:
- six design notes;
- NUR.md;
- `module-io.tsv`;
- the guides of `lang`, praxis and `pure/format`;
- `AGENTS.md` and the READMEs;
- four comments in the kernel and basic, each kept to its old line count,
  so the tier programs keep main's line tables.

`FMT.10.md` named a core `format` word, which does not exist; it now
names `canon`.

Done for `praxis`, slice 9. The words of the process model moved to the
package `process`, as three sets:
- `InstallProcess` (`process.go`), the set `praxis/process`: `spawn`,
  `self`, `send`, `receive`, `register`, `whereis` and `unregister`;
- `InstallService` (`service.go`), the set `praxis/service`: `service`,
  `call`, `state-of`, `wrap`, and the `add` and `send` a service takes,
  with `prior` bound in a layered handler;
- `InstallPatrun` (`patrun.go`), the set `praxis/patrun`: `patrun`,
  `find`, `patterns`, and the `add` and `remove` a Patrun takes.

The trie under a Patrun, rjrodger/patrun vendored with its licence,
moved with them to `process/internal/patrun`. This section left patrun
to be decided at its slice. It could not go to `pure`: its type, like
Pid's and Service's, is basic's content package's (`types_handles.go`),
and pure does not import basic. If the handle types left the content
package, as S7b proposes for the temporal types, patrun alone could
pass the gate.

The package imports the kernel, the checker (a typed Patrun's check
models read a store's shape), basic and its content package, and the
root package with `policy`, through which `spawn` asks the policy's
`process` scope. It does not import pure. Like `modules/io` it is no
leaf and not for the static tiers, which it could not join in any case
while the content package links `net`. Every tier program is main's
byte for byte (`tier0` to `tier3`, `withpraxis`, `withcontent`). The
CLI is 8,492 bytes smaller, and the same size stripped.

The kernel keeps the runtime (`core/go/process.go`), and a Pid is its
`*core.Process`. The matcher and the service state still implement the
content package's `PatrunFormatter` and `ServiceFormatter`. `boru:net`
and `boru:tui`, still in `lang`, reach a service through five exported
names:
- `DispatchServiceValue`;
- `ServiceStateOf`;
- `ServiceRoutePatterns`;
- `ServiceCloser`;
- `NewRemoteServiceValue`, which wraps the dispatch a codec gives a
  remote endpoint.

`lang/go/native/register.go` installs the three sets where it did
before, so no word changed: the signature comparison is main's (709
lines).

Seven aliases in `lang/go/native/basic_shim.go` lost their last caller
and are gone, with `TPatrun`:
- `asPid`;
- `registerPatrunType`, `registerPidType` and `registerServiceType`;
- the three Behavior types.

Eight exported names leave `lang/go/native`, each under the same name
in `process`: `DispatchServiceValue`, `NewPatrun`,
`NewRemoteServiceValue`, `NewServiceValue`, `RemoteDispatch`,
`ServiceCloser`, `ServiceRoutePatterns` and `ServiceStateOf`. Nothing
outside `lang` used them, and its root package never offered them.

The 72 tests and the benchmark of `find` moved under their own names.
They run on a registry built from:
- the kernel;
- basic with content's kinds;
- pure and praxis's `print`;
- the three sets;
- the surface sugars, bound as the language binds them.

New tests cover:
- every row of `patrun.tsv` (27), plainly and in check mode;
- the process words through programs:
  - a counter process;
  - `receive` with and without a match;
  - `send` with `register` and `whereis`;
  - `spawn`'s options;
  - a `receive` that ends with the run's context;
- a service's handlers, its binding slots, a handler's test past the
  depth bound, `state-of`, and a call to a remote service;
- the check pass:
  - a typed Patrun's `add` of a value it can prove is not its type;
  - a `find` without a shape;
  - a service's `add` noting the slots it reads;
- three examples, one for each set.

The package's own coverage is 100% (1,018 statements; 3 allowlisted).
The citations of the moved code name the new package, in:
- seven design notes;
- the guides of `lang`, basic and praxis;
- `AGENTS.md` and the READMEs;
- comments in the kernel, basic and `lang`'s tests. Each kernel and
  basic comment keeps its old line count, so the tier programs keep
  main's line tables.

Two citations were already stale on main:
- `lang`'s guide cited `deepWalk` in a `lang` test that `pure/format`'s
  first slice moved; it now names `pure/format/go/depth_test.go`.
- `VALUE-NO-COPY-EXCEPTIONS.0.md`'s A2 row named a line four lines from
  `send`'s clone; it now names the clone's line in the new file.

Done for `praxis`, slice 10. Fetch, `boru:net` and TLS moved to the
package `modules/net`, with the code it holds:
- `Net.fetch`, with its Fetch, Request and Response types, minted at
  each import, and the accessor overloads an import gives the bare
  `dot`, `get`, `dotr`, `getr` and `has` (`fetch.go`, from
  `lang/go/native`);
- the sockets over the Socket and Listener handles (`socket.go`, from
  `lang/go/modules/net_socket.go`);
- the codecs, with the `listen` and `connect` that put a service on the
  wire (`codec.go`, from `net_codec.go`);
- the classifier that gives the sockets and fetch the same code for the
  same wire condition (`neterr.go`);
- the TLS options a fetch, a connect or a listen names, and the client
  identities and transports behind them (`tlsopts.go`, `tlsident.go`);
- the builder (`net.go`), the slots (`slots.go`) and the describe text
  (`docs.go`, from `docs_net.go`).

It is built on pure's kit, as the other modules are, and its home holds
its natives and nothing else. Like `modules/io` it imports praxis's root
package: a fetch reaches the host's HTTP access through
`EffectiveHTTPOps`, and every word asks the policy's `network` scope
through `HostPolicy`. It imports the kernel, the checker (its words'
check-mode models), basic and its content package, the root package
with `capabilities` and `policy`, `process` (a connected endpoint is a
remote Service) and pure. It is no leaf, and not for the static tiers.
Every tier program is main's byte for byte (`tier0` to `tier3`,
`withpraxis`, `withcontent`). The CLI grows by 12,799 bytes, 4,096
stripped.

The slots of the client identities and the transport cache are the
package's, under main's keys (`CapClientIdents`, `CapHTTPTransports`),
with `HostClientIdents`, `SetHostClientIdents`,
`RegisterClientIdentity` and `ResolveTransport`.

`prepare` and `direct`, the API words, stay in `lang`. They build a
request from an API descriptor and send it through the host's API SDK,
which is `lang`'s dependency, not the module's. `ModuleWith` takes words
of the host's own (`HostWords`: their natives, summaries and examples)
and adds them after `fetch`. `lang` offers the module with its two
(`lang/go/modules/net_host.go`), whose natives `native.APINatives`
gives (`native/api_natives.go`, which was `net_module.go`). They went
to `praxis/sdk/go` with the SDK entity words in `praxis-sdk`'s first
slice, which gives them to `ModuleWith` as `sdk.NetWords`. No word changed: the signature comparison is
main's (709 lines).

Twenty-three exported names leave `lang`:
- `modules.BuildNetModule`, `modules.TSocket` and `modules.TListener`;
- in `native`:
  - the module's natives and types: `NetModuleNatives`,
    `MintFetchTypes`, `FetchModuleTypes` and `FetchAccessorExtensions`;
  - the slots and their accessors: `CapClientIdents`,
    `CapHTTPTransports`, `HostClientIdents`, `SetHostClientIdents`,
    `RegisterClientIdentity` and `ResolveTransport`;
  - TLS: `ParseTLSOpts`, `ParseServerTLSOpts`, `CheckTLSPolicy`,
    `CheckServerTLSPolicy`, `TLSConfigForProfile`,
    `TLSServerConfigForProfile` and `TLSIdentityHandles`;
  - the classifier: `MapTransportErr`, `MapTransportErrAs` and
    `ContainsAny`.

Each is the package's under the same name, with three exceptions:
`Module` and `ModuleWith` take `BuildNetModule`'s place, the natives
are `FetchNatives`, and `ContainsAny`, which only the classifier used,
is unexported. `lang`'s root package offered none of them. Three of the
package's exported names are there for `boru:tui`, still in `lang`:
`CheckNetPolicy`, `RecvDeadline` and `JSONReady`. They were unexported
in `lang/go/modules`, and are to be looked at again when `boru:tui`
moves.

The 152 tests moved under their own names, two of them the NUR563
fix's. They run on a registry built from:
- the kernel;
- basic with content's kinds;
- pure and praxis's `print`;
- the process model's three sets;
- the surface sugars, bound as the language binds them.

New tests cover:
- every row of `module-net.tsv` but the two that call the language's
  API words (45 of 47), which the whole language runs;
- the build, when its home fails;
- every example the describe pages give;
- two examples: a host that offers the module, and one that adds words
  of its own;
- `ModuleWith`'s words, and its refusal of a word it cannot name;
- the HTTP codec's decoding of a JSON body and encoding of a request's
  headers;
- a Response converted to Go data, and `TLSIdentityHandles`.

In `lang`, `net_host_test.go` holds a test that the module the language
offers carries the API words, with the one test of the moved code that
was about `lang`'s own wiring. The vault identity tests, which called
the socket handlers, dial through a program now, against a TLS server
of their own; the moved tests drop the mutual-TLS helper that only they
used.

The package's own coverage is 100% (1,429 statements; 5 allowlisted).

A race test written for this slice found NUR563: a program's forks that
wrote the capability store while the engine read it ended the process.
It was fixed on its own first (§6.2).

One guard is the race lane's alone. A raw server's handler that runs on
a fork of its maker's registry, not of its home's, still answers right,
because a call crosses to the function's home. So the test of its scope
(`serveraw_scope_test.go`) still passes, and only under `-race` does it
report the 32 data races. The race lane runs in the daily workflow, not
on a pull request.

The arity gate's pin moved with the codec's one site that matches a
signature by its argument count (`codec.go`, ADR-016). No site changed
meaning.

The citations of the moved code name the new package, in:
- ten design notes;
- the guides of `lang` and praxis;
- `AGENTS.md` and the READMEs;
- comments in the kernel, basic, `lang` and `module-net.tsv`. Each
  kernel and basic comment keeps its old line count, so the tier
  programs keep main's line tables.

One comment in `socket.go` still told how a raw server's handler ran on
the compiler lane's VM (`RunUnit`, gone with the lane). It now says what
the call does, and `RELOAD-INVALIDATION.0.md`, which cited it, says
where it was.

Done for `praxis`, slice 11. `boru:tui` and `boru:vault` moved to the
packages `modules/tui` and `modules/vault`, with the code they hold:
- `boru:tui`, from `lang/go/modules`' `tui*.go` and `docs_tui.go`:
  - the Terminal handle, the raw words over it and the slot of the
    host's backend (`tui.go`);
  - the app runtime, `Tui.run` (`run.go`), and `Tui.serve`, which runs
    an app for viewers on the wire (`serve.go`);
  - the widget words (`widgets.go`), the text helpers (`utils.go`) and
    the words' check-mode models (`mirror.go`);
  - the describe text (`docs.go`);
- `boru:vault`, from `vault.go`, `vault_identity.go` and
  `docs_vault.go`:
  - its words and the slot of the host's backend (`vault.go`);
  - the vault identity, a TLS client credential a program can name but
    not read (`identity.go`);
  - the describe text (`docs.go`).

Each is built on pure's kit, as the other modules are, and its home
holds its natives and nothing else. On main both homes held the whole
language, but nothing ran there except the modules' own natives: an
app's `update` and `view` run on the registry that wrote them
(`core.FnHome`). `lang`'s module and app tests and the full corpus pass
on the new homes.

Neither package is a leaf. Each asks the policy through the root
package's `HostPolicy`, `boru:tui` in its `terminal` scope and
`boru:vault` in its `vault` scope, and each imports `modules/net`, which
imports the root. The imports:
- `modules/tui`: the kernel, the checker, basic and its content package
  (an app's Pid), the root package with `policy`, `process` (an app may
  name a service, whose handlers take its events), `modules/net`
  (`Tui.serve` listens under the `network` gate, gives a failed listen
  boru:net's codes and encodes what it sends as boru:net's JSON codec
  does), `tuikit` and pure;
- `modules/vault`: the kernel, the checker, basic, the root package with
  `capabilities` and `policy`, `modules/net` (a vault identity is a TLS
  client identity) and pure.

Neither is for the static tiers. `tier0`, `tier1` and `withcontent` are
main's byte for byte. `tier2`, `tier3` and `withpraxis` link the
checker, whose new `DeepKnownArgs` (below) changes its compiled package
and with it the build ID. Built without a build ID, they are main's byte
for byte too. The CLI grows by 33,346 bytes, 8,192 stripped.

The slots of the hosts' backends are the packages', under main's keys:
`tui.CapHost` (`engine.tui.host`) and `vault.CapHost`
(`engine.vault.host`). A module body runs on a registry of its own and
inherits the slots in `native.ModuleInheritedCaps`, which only the
language's loader reads. `lang` adds the two
(`lang/go/modules/tui_host.go`, `vault_host.go`), so an app loaded as a
file module draws on its importer's terminal and vault. The identity
hook is as it was: an `init` in `identity.go` names the vault identity
among the TLS handles boru:net accepts (`net.TLSIdentityHandles`).

`boru:vault-tui`, the vault's app, stays in `lang` until the
whole-language modules move. Its body is boru (`vault_tui.boru`), which
runs on a registry of the whole language (`native.Register`), and it
collects its exports as `boru:test` does (`resolveExport`). The
signature comparison is main's (709 lines), and the CLI answers as
main's on 303 `boru:tui` and `boru:vault` pages and programs.

Nine exported names leave `lang/go/modules`: `BuildTuiModule`,
`BuildVaultModule`, `RegisterHostTui`, `RegisterHostVault`, `TuiSpec`,
`VaultSpec`, `TTerminal`, `TVaultIdentity` and `VaultIdentityName`.
Each package's `Module`, `RegisterHost` and `Spec` take the places of
the first six. The other three keep their names in the packages, as do
the fixed type ids (5011, 5012). `lang`'s root package offered none of
them.

Six aliases in `native` lost their last caller with the move and are
gone: `DeepKnown`, `SetDynamic`, `TPid`, `TService`, `NewPid` and
`PidProcess`. The gate both modules' check-mode models share, which was
`concreteArgsGate` in `lang/go/modules`, is the checker's
`DeepKnownArgs`, beside `DeepConcreteOptionsAt`. It is named for what it
tests: every operand known all the way down, as its comment said.
`boru:tui` reads an app's functions with the kernel's `core.FnDefOf`.
It no longer uses `native.FnDefFromValue`, whose copy only a caller
that edits the definition needs.

`modules/tui` is another package, so the three names slice 10 exported
for it from `modules/net` stay exported: `CheckNetPolicy`,
`RecvDeadline` and `JSONReady`.

104 tests and 2 benchmarks moved under their own names: 99 tests and
both benchmarks from the modules' test files, and 5 tests from
`lang`'s tests of the depth bound. The tests run on a registry built
from:
- the kernel;
- basic with content's kinds;
- pure and praxis's `print`;
- the process model's three sets;
- the surface sugars, bound as the language binds them.

Its resolver offers the module, with `boru:math-util` for `boru:tui`
(the graduated todo app imports it) and `boru:net` for `boru:vault`.

New tests cover:
- every row of `module-tui.tsv` (80) and `module-vault.tsv` (65);
- `boru:tui`'s build, when its home fails;
- every export's provenance and summary, and the describe text: each
  entry names an export, and each example parses. The examples are not
  run, because they reach a terminal or a vault;
- four examples: a host that offers each module, and one that registers
  each backend;
- in `lang`, that both slots ride into a module body
  (`host_slots_test.go`).

The packages' own coverage is 100%: `modules/tui` 996 statements, with
the 12 in its eight guards allowlisted, and `modules/vault` 228, with
none. The citations of the moved code name the new packages, in:
- eight design notes and two example READMEs; the three that gave the
  old Go names (`TUI.0.md`, `VAULT-TUI-PORT.0.md` and `OS-KEYRING.0.md`)
  keep a note of them;
- the guides of `lang` and praxis;
- `AGENTS.md` and the READMEs;
- `module-tui.tsv`, `module-vault.tsv` and `vault_tui.boru`;
- the moved code's own comments.

Done for `praxis`, slice 12. The loader of the modules a file holds
moved to the package `loader` (`loader.go`), from
`lang/go/native/native_module_module.go`, which is gone. It is the two
hooks of the kernel's module registry that the module words leave to
their host (`pure`'s slice 14), since finding and reading a file is an
effect:
- `Modules.Loader` finds the module a path or a bare name names (a bare
  name under `.boru/`, from the working directory up; a folder by the
  `main` of the `.boru/boru.json` that `boru prep` writes in it, else
  its `index.boru`), runs a `.boru` file as a module with the resources
  that manifest lists, and reads a data file as `boru:io`'s `read`
  does. It refuses a file whose import is
  still in progress (`import_cycle`, NUR537), a chain of file imports
  past `MaxImportDepth` (`evaluation_limit`), and a file module the
  policy refuses, named by its clean ref (NUR079, NUR562);
- `Modules.NewBody` builds the registry a module body runs on and hands
  it its importer's file access and in-memory overlay, formats,
  extensions, policy, streams and observe hooks, and the capability
  slots its host names, discarding its output when the importer is
  being checked or models its effects.

What was `lang`'s in it is the host's, given through `Install(r, Host)`:
- `Host.NewRegistry` builds the registry a body runs on. `lang`'s
  builds the whole language, as before (`newSubRegistry`, which is
  `DefaultRegistry`). Without one, `Install` sets the loader alone: a
  module body is refused, as pure refuses it on a registry with no
  `NewBody`, and a data file is still read;
- `Host.Inherited` names the capability slots a body takes from its
  importer, read at each body. `lang`'s names
  `native.ModuleInheritedCaps`, which stays `lang`'s, with the slots its
  modules add at init (slice 11's terminal and vault).

`lang` installs it on every registry it builds (`Register`, with the
host in `lang/go/native/module_host.go`). Two exported names leave
`native`: `ResolveAnyModule`, which `describe` loads a module through
without binding its exports, is `loader.Resolve`, and `MaxImportDepth`
is `loader.MaxImportDepth`. Their callers — `describe` in `native` and
in the CLI, and the test of the nesting levels — name the new package.
One alias in `native` lost its last caller with the move and is gone:
`readFile` (`boru:io`'s `Read`).

The package is not a leaf. It imports the kernel, the root package with
`capabilities` and `policy` (a body's file access, the gate of a file
module's import), `modules/io` (a data file's read, and the slots of
the formats, the extensions and the buffered standard input a body
takes), pure (a body runs as the module words run one,
`RunModuleBodyCover`) and `pure/format` (the default extensions). No
tier program links it: `tier0` to `tier3`, `withpraxis` and
`withcontent` are main's byte for byte. The CLI is 24,438 bytes
smaller, and the same size stripped. The signature comparison is
main's (709 lines). The CLI was run beside main's on 2,625 programs
and pages: imports of files, bare names, module folders and data
files, with their refusals, each with and without the check and with
`modules.import` denied, most also under the `read-only` and `sandbox`
profiles and through `boru check`; `describe` of modules; and every
spec row that names `import`, `module`, `describe`, `__file` or
`__folder`. All but 10 answer as main's. Those 10 print a random
number or the clock, and differ between runs of main's own as well.

24 tests and 2 examples are the package's:
- 2 moved under their own names: `TestIsFilePathClassifiesImports` and
  `TestFileModuleKey`;
- 10 ported from `lang`'s tests of the moved code, renamed for what
  they test: the eight of `native_module_module_seam6c2_test.go`, and
  those of a file import with no parser and of a data file read
  directly;
- 12 new: a body's formats overlaid by its importer's, the slots the
  host names (a name added after `Install` is inherited), the
  importer's policy over a body (its file access wrapped once), the
  data-file and path helpers, a file module's refusals and its
  descriptor, the cycle and the depth, the policy's check of a file
  module's import, `Resolve` and `Install`;
- 2 examples: a host that gives a registry the loader, whose program
  imports a module and a data file, and `Resolve` finding a bare name.

They run on a registry built from the kernel, basic with content's
kinds, pure and praxis's `print`, `pure/format`'s formats and a file
system in memory. `lang` keeps its tests that import through
`lang.New()`, and gains three (`module_host_test.go`): `Register`
installs the loader, a body's registry that fails to build, and the
slots of `ModuleInheritedCaps`, read at each body.

The package's own coverage is 100%: 188 statements, none allowlisted.
The citations of the moved code name the new package, in:
- eight design notes. `FUNCTION-VALUE-SCOPE.0.md`, an audit of the
  commit it names, keeps its citations;
- the guides of `lang` and praxis;
- `AGENTS.md` and the READMEs;
- comments in the kernel's tests, pure, `lang` and the CLI. pure's
  comment keeps its old line count, so the tier programs keep main's
  line tables.

Done for `praxis`, slice 13. The words `help` and `describe` moved to
the package `describe`, with what they render with and the members a
value of a type answers, from four files of `lang/go/native`, which are
gone:
- `words.go`, from `native_misc.go`: the set `praxis/describe`
  (`Install`). `help` writes the overview to the registry's `Output`;
  `describe` writes the guide to the words by category and the modules,
  or, given a name (a String or an Atom; a bare word is quoted), that
  name's page, with the schema view of a class or a surface;
- `describe.go`, from `describe.go`: `Index` and `Name`, which write
  those pages to a writer the host gives. `Name` reads the registry's
  live state (an imported module, a class or a surface a program
  defined) and loads a name that is no word or category as a module,
  through `loader.Resolve`. Given no registry, the categories and the
  language's static entries still answer, and a module does not, where
  `DescribeName`, whose comment promised as much, read the missing
  registry and panicked;
- `help.go`, from `native_help.go`: `EnableDynamicHelp` and
  `FormatWordHelp`, the examples computed on the describing engine for
  a word defined after startup, and the readers of a word's signatures
  into `pure/go/help`'s `FuncInfo` (`BuildFuncInfo`,
  `BuildQualifiedFuncInfo`, `FnDefFromValue`, `FnDefFuncInfo`);
- `members.go`, from `members.go`: `MembersOfType` and
  `MicronLeafNames`, what may follow a value of a type after a `.`, for
  the language server's completion.

They are praxis's because they write to the registry's stream and load
modules (§3.3). `referent`, the third word of `native_misc.go`, only
reads the bindings, so it is pure's: the quote set's fifth word
(`InstallQuote`, `pure/go/quote.go`), beside `quote`, whose inverse it
is. It answers what `quote` recorded for an atom, which outlives a
binding of the name made since, or else what the name is bound to now;
an unbound name, and a value the Atom slot admits that holds no atom,
are refused with `referent_error`, as before.

The examples run as they did, hermetically: an example's output goes
nowhere, its input is empty, and a fresh in-memory file system holding
the files `a` to `e` is lent to it and taken back after it. The results
are the registry's, so a second page does not run the example again. A
new test pins each of these on a word that writes, reads its input and
reads a file.

`lang` installs the set on every registry it builds (`Register`), turns
the examples on for the language (`New`) and for a `boru:vm` sandbox,
and gives `Debug.explain` its page through `Name`. Eleven exported
names leave `native`, and their callers — `lang`, the CLI's `boru
describe`, the REPL's `/describe`, the language server's hover and
member completion, and `genhelp` — name the new package: `DescribeIndex`
and `DescribeName` are `describe.Index` and `describe.Name`, and
`BuildFuncInfo`, `BuildQualifiedFuncInfo`, `EnableDynamicHelp`,
`FnDefFromValue`, `FnDefFuncInfo`, `FormatWordHelp`, `Member`,
`MembersOfType` and `MicronLeafNames` keep their names. Eleven aliases
in `native` lost their last caller with the move and are gone: four in
`pure_shim.go`, `renderSpec`, `SigReturnNames`, `inferReturns` and
`moduleExportGet` (`lang`'s tests name `pure.ModuleExportGet`), and
seven of the kernel's names in `aliases.go`, `AsNegation`,
`AsSurfaceType`, `AtomReferent`, `IsClassType`, `IsNegation`,
`IsSurfaceType` and `TypeNameOf`, which only the moved files used.

The package is not a leaf. It imports the kernel, the root package with
`capabilities` (the file system an example is lent), `loader` (a module
a page names), pure (the returns it infers for a word, the specs it
renders, a module's exports) and `pure/go/help` (the documentation it
renders). No tier program links it. `tier0`, `tier1` and `withcontent`
are main's byte for byte; `tier2`, `tier3` and `withpraxis` take pure's
quote set, so they gain `referent` — 11,018, 4,322 and 1,802 bytes, its
handler their one new symbol — and `tier2` is now 2,651,398 bytes
larger than `tier1`. The CLI is 17,839 bytes larger, and 4,096 bytes
stripped. The signature comparison is main's (709 lines), and
`genhelp`'s output is unchanged. The CLI was run beside main's on 1,659
programs and pages: the index; the page of every name the default
registry binds; the 16 categories; the 31 modules, and each of their
615 exports, under both spellings; file modules, a bare name and
unknown names; 33 programs that call `help`, `describe` or `referent`,
each run as written, unchecked and through `boru check`; four REPL
sessions; and the 10 spec rows that name one of the three. All answer
as main's on the final tree. One of them prints two `unused_def`
warnings whose order varies from run to run, on main's CLI as on this
one, because the check pass emits them in the order of a Go map: an
earlier run of the comparison caught them in different orders.

44 tests and 2 examples are the package's:
- 31 moved with the code: the 26 of the six test files of the moved
  code, where the four that named `DescribeIndex` and `DescribeName`
  now name `Index` and `Name`, and the five of `fn_triple_test.go`
  that test a signature's display;
- 8 ported from `lang`'s tests of the words through the language,
  renamed for what they test: six of `native_misc_cov_test.go` and two
  of `misc_wave4_test.go`;
- 5 new: the set installs alone, each way of naming a word to
  `describe`, `Name` with no registry, the micron leaves the table has,
  and an example's hermetic run;
- 2 examples: a host that installs the set and describes a category,
  and `Name` writing a word's page.

They run on a registry built from the kernel, pure, basic with
content's kinds, praxis's `print`, the parser, pure's native modules
and the loader, with a file system in memory where a test needs one.
pure gains `TestReferent`, from `lang`'s three tests of the word, with
an atom a host builds, which carries no referent and is resolved when
`referent` runs. `lang` keeps `TestMicronLeafTableSync`, which checks
the members table against its property resolver.

The package's own coverage is 100%: 330 statements, none allowlisted.
The citations of the moved code name the new package, in:
- five design notes: `GO-MODULES.10.md`, `STRICT-FORWARD-BARRIER.0.md`,
  `DEBUG-MODULE.0.md`, `MODULE-CACHE.0.md` and `PROCESSES.0.md` (the
  last two cited code that had left `native_misc.go` before);
- the guides of `lang`, praxis and pure;
- `AGENTS.md` and the READMEs of praxis and pure;
- comments in the kernel, `boru:io`, `boru:time-util` and `lang`, and
  the arity gate's key.

Done for `praxis`, slice 14. The modules written in boru moved to
praxis, each a package of `praxis/go/modules` that carries its body, on
a scaffold of their own, the package `bodymod`:
- `bodymod` (`Module.Build`) builds a native module whose words are
  written in boru. The body is parsed once (by the parser as it is
  since `boru-on-host`, §4.6; by the first importer's parser until
  then), and run for each import on a
  registry of its own, its home, which takes the importer's streams, the
  hooks that observe its run, its parser, its base directory and its
  module configuration. The body's `export` calls make the module's
  namespaces, named by a String or an Atom; each value is resolved on
  the home, so a function the body exports runs there when it is
  called. The descriptor carries the home (`Src`), from which an import
  adopts the types the exports carry. A module may ask for three things
  more: `Cover` tags the home as the coverage source `boru:<name>` and
  registers the body as its text on the importer; `Inherit` gives the
  home the importer's capability slots the host names, before the
  language is installed, as the loader gives a file module's body; and
  `Natives` are words written in Go that the home has beside the
  language. The scaffold builds no language: the host lends one
  (`Host`) — the registry it builds for a program, the words it
  installs when the importer's module configuration has no `InitFunc`,
  and the slots a body may inherit. It imports only the kernel;
- `modules/cli`: `cli.boru`, with `cli.go` and `docs_cli.go`, from
  `lang/go/modules`; it asks for `Cover` and `Inherit`;
- `modules/sift`: `sift.boru`, with `sift.go` and `docs_sift.go`; it
  asks for `Cover`;
- `modules/vaulttui`: `vault_tui.boru`, with `vault_tui.go` and
  `docs_vault_tui.go`; it asks for `Cover` and `Inherit`.

Each package answers `Module(h bodymod.Host)`, a `pure.NativeModule`
with its documentation and examples, as pure's and praxis's native
modules do. `lang` lends the language (`modules/body_host.go`:
`bodyHost`, its default registry, `native.Register` and
`native.ModuleInheritedCaps`) and offers the three among its layer
modules, so `BuildCliModule`, `BuildSiftModule` and
`BuildVaultTuiModule` leave it. `boru:test` and `boru:repl` stay in
`lang` until their slices, but they are built on the scaffold now, on
the same host: `boru:test`'s body with its test API, written in Go, as
`Natives`, and `boru:repl`'s with nothing more. Five copies of the same
forty lines are one, and with them go `resolveExport` and
`resolveTestExport` (the scaffold's `resolve`, on the kernel's
`HomeExportedFn`), the seam `w9ParsePreamble`, and 28 of `lang`'s tests,
which drove each copy's arms; the scaffold's tests drive them once.

Four things differ from the copies, none of which a program sees:
- every descriptor carries the module's home, as `boru:test`'s did. The
  three modules and `boru:repl` export functions alone, which carry
  their home already, so an import has no type to adopt from it;
- every module's `export` takes an Atom namespace as well as a String,
  as `boru:test`'s did. The bodies name theirs with Strings;
- `boru:vault-tui`'s slots are inherited before the language is
  installed, as `boru:cli`'s were, not after. The language's `InitFunc`
  installs words on a home that has them already, and reads and writes
  no slot;
- `boru:cli`'s guard against a registry with no capability store is
  gone. Every registry the kernel builds has one.

`sift`'s words are pure: its body imports only `boru:string-util`,
`boru:array-util` and `boru:minilang`, and its package imports only the
kernel, pure and the scaffold. So the table above would put it in pure
(`pure` if it passes the gate). It is praxis's all the same. Its tests
run its body, which is written with basic's `def` and `fn`, as are the
scaffold's tests, and the purity gate lets a pure module require only
the kernel, other pure modules and the third-party code
`tools/puritygate/families.tsv` lists — not basic. `boru:cli` and
`boru:vault-tui` act on the world: their bodies import `boru:io`,
`boru:tui` and `boru:vault`. `bodymod` and `modules/sift` import no root
package, and the tier gate's leaf check now holds both from it on every
platform it builds for; `modules/cli` and `modules/vaulttui` import none
either, but a host offers them with the modules their bodies import,
which do.

No tier program links the moved packages, and all six are main's byte
for byte. The CLI is 2,897 bytes smaller, and 8,192 stripped. The
signature comparison is main's (709 lines), and `genhelp`'s output is
unchanged. The CLI was run beside main's on 856 programs and pages: the
index; the five modules built on the scaffold — the three, `boru:test`
and `boru:repl` — and their 48 exports, under both spellings; the 225
spec rows that import one of the five, each run, run unchecked
(`-no-check`) and checked alone (`boru check`); the twelve `utils`
programs, which are built on `boru:cli`, each checked, asked for
`--help`, given an unknown flag and run on a standard input, and nine
more runs with arguments; the eleven `utils` suites through `boru test`,
one by one and all at once with `-coverage`; and five REPL sessions,
each importing one of the five and describing it. All answer as main's.

The tests are the packages' own, on a language praxis assembles without
`lang` — the kernel, basic with content's kinds, pure and praxis's
`print`, with the parser:
- `bodymod`: 13 tests and an example, with a host that lends that
  language and one that cannot build a home. A function a module
  exports runs on its home; the descriptor; the importer's settings; the
  one parse; each refusal; the language from an `InitFunc`, from the
  host's `Install` or from neither; the inherited slots; `Cover`, and a
  coverage run that sees the body's rows as the body runs and as its
  functions run; `Natives`; the collector's refusal; `resolve`; and the
  module resolved by name like any other. The example builds a module
  `boru:calc` and calls `Calc.plus`. Each of 20 mutations of
  `bodymod.go` fails one of them;
- `modules/cli`, `modules/sift` and `modules/vaulttui`: 4 tests each.
  The module exports what its documentation names, each export carrying
  its provenance, its summary and its examples, each example parsing; a
  word or two answer as they do in `lang` (`Cli.parse` and
  `Cli.usage`, `Sift.families` and `Sift.parse`, `VaultTui.app`); its
  settings — `Cover`, and whether its home takes the importer's slots,
  `boru:vault-tui`'s the very terminal and vault the importer
  registered; and with no home to run in, the module is refused, naming
  itself. sift's tests stand in a small `boru:minilang` for
  `pure/query`'s, a module praxis does not require.

`lang` keeps the modules' corpus rows (`module-cli.tsv`,
`module-sift.tsv`, `module-vault-tui.tsv`), the vault app's tests,
`boru:cli`'s and `boru:sift`'s suites written in boru (`cli_test.boru`,
`sift_test.boru`) and their coverage gates, which now read the body
from the source the import registered (`CoverSource`), so they check
the text that ran. One new test, `TestBodyModulesRunOnTheLanguage`, checks that `lang` offers
the three on its host and that `boru:vault-tui`'s home reaches the
terminal and the vault the program registered.

The packages' own coverage is 100%: the scaffold's 66 statements, and
3, 4 and 4 in the three modules', none allowlisted. CI's coverage path
counts 69,563 statements in the tree, every one covered with 239
allowlisted as before: 111 fewer than main's 69,674. `lang/go` has 188
fewer (3,777): `cli.go` 35, `sift.go` 31, `vault_tui.go` 34, `repl.go`
28, `test.go` 57 and the seam's 3, and the documentation's 5, which
moved, less `body_host.go`'s 5. `praxis/go` has 77 more (11,476): the
scaffold's 66, the documentation's 5, and 2 for each `Module`.

The citations of the moved code name the new packages, in:
- five design notes, `BORU-VIZ.0.md`, `MODULE-VIEWS.0.md`,
  `VAULT-TUI-PORT.0.md`, `BORU-SHARP-EDGES.0.md` and `NUR-ARCHIVE.0.md`,
  and `NUR.md`;
- the guides of `lang` and praxis;
- `AGENTS.md`, the root README and praxis's, and `utils`' README;
- the headers of the three modules' spec files and of `sift_test.boru`,
  a row's description in `code-bodies.tsv`, a comment in the kernel and
  two in `lang`'s tests, and the list of
  the formatter's idempotent sources.

Done for `praxis`, slice 15. `boru:test` moved to praxis, in the package
`modules/test`, on the scaffold slice 14 built it on:
- `test.go`, `coverage.go` and `docs.go`, from `lang/go/modules`
  (`test.go`, `test_coverage.go` and `docs_testmod.go`). The body
  (`testBoruPreamble`) is boru: the record types a test is described by,
  and the spec runner. The words that keep the active run, catch a
  failure and time a case are written in Go and given to the home as
  `Natives`; the assertions keep their models for the check pass, from
  the checker;
- `Module(h bodymod.Host)` answers the module, a `pure.NativeModule`
  with its documentation and examples, as `boru:cli`'s does;
- a failing property's generator is replayed on a registry the host
  builds (`NewRegistry`), to which the package adds `boru:rand`'s words,
  seeded (`modules/rand`'s `Natives`). `BuildSeededRandRegistry`, which
  built it from `lang`'s default registry, leaves `lang` with the module,
  as slice 5's record had it; `lang`'s host builds that registry, so the
  shrinker replays where it did. The builder is an argument of the words
  that shrink, not a seam, so a test hands them one that fails; the two
  seams left — the seeded `boru:rand` instance and the stack form's
  evaluator — are the package's (`seams.go`);
- `ArmCoverageCollector` and `CoverageFor`, which `boru test --coverage`
  calls (`cmd/go/internal/test`), are the package's.

`lang` offers the module among the modules written in boru
(`bodyModules`, on `bodyHost`), so `BuildTestModule` leaves it, with
`langmisc_seam9.go`, which held the seams. `InstallTestExports`, which
`lang`'s tests call, builds it through the layer modules. `lang` still
registers the module's error codes (`assertion_failure`,
`check_prop_error`, `test_cover_no_source`, `test_cover_bad_source`),
as it does `boru:rand`'s, and the error-code gate finds their minting
sites under `praxis/go`.

The package imports the kernel, the checker, the scaffold, pure's kit,
`modules/rand`, `stackform` and the shrinker, and no root package: the
tier gate's leaf check now holds it from one on every platform it builds
for. Its body imports nothing — a property check binds a seeded
`boru:rand` generator to `r` itself — so a host of tier 2 or 3 that
lends the language takes it without praxis's effects.

Nothing a program sees changes. The moved code is `lang`'s but for its
wiring (the builder passed in, the seams' names) and three comments: the
package's own; the examples' note, which spoke of a "swap order" and now
says which position each operand binds; and `Module`'s, which names the
exports `Test` and `Assert`, as the body does. `NUR377` reproduces as
before: the scaffold, like the home `boru:test` built before slice 14,
does not adopt its importer's sequence of type IDs.

No tier program links the package, and all six are main's byte for
byte. The CLI is 10,882 bytes smaller, and the same size stripped. The
signature comparison is main's (709 lines), and `genhelp`'s output is
unchanged. The CLI was run beside main's on 862 programs and pages: the
index; the five modules on the scaffold — `boru:test`, `boru:cli`,
`boru:sift`, `boru:vault-tui` and `boru:repl` — and their 48 exports,
under both spellings; the 225 spec rows that import one of them, each
run, run unchecked (`-no-check`) and checked alone (`boru check`); the
twelve `utils` programs, each checked, asked for `--help`, given an
unknown flag and run on a standard input, and nine more runs with
arguments; the eleven `utils` suites through `boru test`, one by one,
all at once with `-coverage`, and all at once under a coverage floor
they meet and one they miss (`-coverage-min`); `boru:cli`'s and
`boru:sift`'s suites, one by one and together with `-coverage`; the HTML
report a coverage run writes, its 13 files compared byte for byte; and
five REPL sessions, each importing one of the five and describing it.
All answer as main's. `kg`'s nine suites import `boru:test` too, but
stop before their first test on main as here: run alone, a suite cannot
resolve the pipeline files it imports, and the check pass, which can,
refuses them.

The tests are the package's own, on a language praxis assembles without
`lang` — the kernel, basic with content's kinds, pure and praxis's
`print`, with the parser — and a host that lends it: 71 tests and an
example. 65 are `lang`'s, from twelve files. Six are new:
- the module exports what its documentation names, across `Test` and
  `Assert` with no name in both, each export carrying its provenance, its
  summary and its examples, each example parsing; and with no home to run
  in, it is refused, naming itself;
- every row of `module-test.tsv` (46), run as the corpus runs it, and the
  37 that are not refusals run in check mode, which refuses none;
- a shrink candidate whose property answers something other than a
  Boolean is no counterexample, so both reducers drop it — arms
  `lang/go/modules`' own tests never reached;
- a host that cannot build the replay registry has its refusal answered,
  and two replay registries of one seed draw alike.

The example makes the module on a host, runs a passing and a failing
case, and shrinks a failing property to 50, the least draw that is not
under 50. Of `lang`'s tests, one stays (`TestDebugStackWithNoRunIsEmpty`,
which is `boru:debug`'s), one moves to `report_test.go`
(`TestResultsThroughReport`, which needs `boru:report`, still `lang`'s),
and one goes: it drove the fallback to the host's `Install` when the
importer has no `InitFunc`, an arm that has been the scaffold's since
slice 14 and is tested there, `lang`'s half of it being the function
value `native.Register`. `lang` gains one,
`TestTestModuleReplaysOnTheLanguage`: `boru:test` on `lang`'s host
shrinks a failing property on a registry the host builds.
`TestBodyModulesRunOnTheLanguage` checks that `lang` offers it with the
other three.

Six of `lang/go/native`'s aliases had no caller but the moved code,
which names the kernel's own: `AsParenExpr` and `IsNone`, two functions
whose statements the coverage gate found unrun once the code had moved;
`InvokeBody`, `IsFlexList` and `ValuesEqualStrict`; and `NewFlexList`,
whose one caller was a helper of `lang`'s depth tests that only the
moved test used, the test taking a copy of its own. They are gone, with
the helper, as the aliases earlier slices left without a caller went.

The package's own coverage is 100%: 594 statements, none allowlisted.
CI's coverage path counts 69,564 statements in the tree, every one
covered with 239 allowlisted as before: one more than main's 69,563.
`lang/go` has 593 fewer (3,184): `test.go` 474, `test_coverage.go` 109,
the documentation's 2, the 6 of `BuildSeededRandRegistry` and the two
aliases' 2. `praxis/go` has 594 more (12,070): `test.go` 483 — 9 more
than in `lang`, the replay registry's 7 and `Module`'s 4 for
`BuildTestModule`'s 2 — `coverage.go` 109 and the documentation's 2.

The citations of the moved code name the new package, in:
- a design note, `VALUE-TRACING.0.md`, and `NUR.md`'s `NUR377`;
- the guides of `lang` and praxis;
- `AGENTS.md`, the root README and praxis's;
- the reasons the module-export coverage gate gives for `Test.cover`
  and `Test.coverage`, the tier gate's comment, and a moved test's note
  of the helpers it uses.

A comment in pure's tests that cited a file gone since pure's slice 10
names the one that tests `grade` and `sortby` at the bound.

Done for `praxis`, slice 16. `boru:vm` and `boru:repl` moved to praxis,
in the packages `modules/vm` and `modules/repl`:
- `vm.go`, `docs.go` and `seams.go` of `modules/vm`, from
  `lang/go/modules` (`vm.go`, `docs_vm.go`, and `modmisc_seam7a.go`,
  whose one seam, over the profiles' loader, the package keeps under a
  name of its own). `Module(h Host)` answers the module, a
  `pure.NativeModule` with its documentation and examples, its Go words
  on a home of their own (`pure.BuildNative`), as praxis's other native
  modules have theirs; `lang`'s home for them was a registry of its own
  language (`newModuleRegistry`);
- a sandbox runs on a registry its host builds. `Host.Sandbox` is given
  the policy the sandbox runs under — for a run, the one it is given
  composed with the importer's (`praxis.HostPolicy`); for `Vm.check`,
  the importer's own — and answers a registry of the language under it,
  offering the host's modules. The module readies it as `lang`'s code
  readied the one it built itself: the importer's parser, nested under
  the registry running the word, handed the hooks that observe the
  importer's run, marked ready (and refused if that leaves it with an
  error) and given its root context. A host that lends no sandbox has no
  module to offer: the import is refused, naming it;
- `repl.go` and `docs.go` of `modules/repl`, from `lang/go/modules`
  (`repl.go` and `docs_repl.go`). The module is written in boru, on the
  scaffold: `Module(h bodymod.Host)` answers it, as `boru:cli`'s does.
  Its body imports `boru:net` and `boru:vm`, so a host that offers it
  offers those two as well.

`lang` lends `boru:vm` the registry each sandbox runs on
(`vm_host.go`): `vmSandbox` builds the language under the policy as
`lang.New` builds a program's (`newDefaultRegistryWithPolicy`, which
puts the policy in before the capabilities it guards), offers `lang`'s
modules through `Resolve`, and notes each word registered for
`describe` — the three things `vm.go` did itself. `vm` joins the layer
modules (`layerModules`, through `vmModule`) and `repl` the modules
written in boru (`bodyModules`, on `bodyHost`), so `BuildVMModule` and
`BuildReplModule` leave `lang`, with `modmisc_seam7a.go` and
`vm_seam7_test.go`, which held the seam and its tests.

A sandbox's imports are its resolver's to admit. `lang`'s `Resolve`
holds each to the registry's policy (its `modules` scope), so the CLI's
sandboxes are held to theirs, as before. `pure.NativeResolver` reads no
policy: a host that gives a sandbox's registry one offers the sandbox
every module it names, whatever the sandbox's policy, and what those
modules' words may do is left to the checks the words make. `Host`'s
documentation, praxis's README and guide, and `MODULE-SECURITY.0.md`
say so. praxis has no resolver of its own that reads the policy; one
would let a host without `lang` hold a sandbox's imports to it.

`modules/vm` is no leaf: it reads the importer's policy through the
root (`HostPolicy`), and imports `policy`, the checker and pure besides
the kernel. `modules/repl` imports the kernel, the scaffold and pure,
and no root package, but its body imports `boru:net` and `boru:vm`, so
a host that offers it offers praxis's effects with it, as `boru:cli`
and `boru:vault-tui` do.

Nothing a program sees changes. The moved code is `lang`'s but for its
wiring (the host passed in, the seam's name) and its comments: the
packages' own and `Host`'s; the list of a run's steps, which still named
the subset check that the review of PR #99 replaced with composition,
and now names the composition, as `runInSubEngine`'s comment always
had; and `Vm.run-with`'s line, which listed its positions — the source,
then the policy — and now says how each binds, on the stack and written
after the word.

No tier program links either package, and all six are main's byte for
byte. The CLI is 11,908 bytes larger, and 4,096 stripped. The signature
comparison is main's (709 lines), and `genhelp`'s output is unchanged.
The CLI was run beside main's on 459 programs and pages: the index;
`boru:vm` and `boru:repl` and their ten exports, under both spellings;
the 44 spec rows that import one of them, each run, run unchecked
(`-no-check`) and checked alone (`boru check`); 37 programs that run
sandboxes, each run, checked alone, run under each of the five built-in
profiles (`-perms`) and run with `modules.import` denied — among them
sandboxes nested past their depth, a sandbox that asks to exit, a
function a sandbox answers called outside it, imports its profile
offers and refuses, each profile word, the check's findings and a
policy that is no map; the `wc` suite of `utils`, which runs a
program's core in a sandbox, through `boru test`, alone and with
`-coverage`; and four REPL sessions — one importing each module and
describing it, one serving a REPL and evaluating in it over the
network, and one calling a function a sandbox answered. All answer as
main's.

The tests are the packages' own, on a language praxis assembles without
`lang` — the kernel, basic with content's kinds, pure and praxis's
`print`, with the parser — and a host that lends it: 31 tests and an
example. 16 stand for 20 of `lang`'s, from four files, merging some:
the four on `Vm.check`'s findings are one, and the two on the profile
words one that checks each word loads its own profile. The 21st, a
sandbox's own policy refusing a word, is two of `module-vm.tsv`'s rows.
15 are new:
- each module exports what its documentation names, each export
  carrying its provenance, its summary and its examples, each example
  parsing; `boru:vm` with no sandbox, and `boru:repl` with no home, are
  refused, naming themselves;
- every row of `module-vm.tsv` (31) and `module-repl.tsv` (5), run as
  the corpus runs them, and the 23 of `module-vm.tsv` that are not
  refusals run in check mode, which refuses none;
- `Vm.run-with` binds the source first, in each of the three ways it
  can be written, and composes the policy it is given with the
  importer's;
- what the host's `Sandbox` refuses is the sandbox's refusal, a run's
  and a check's alike; the module readies the registry it is lent and
  hands it the importer's coverage and warning hooks;
- a sandbox cannot exit its host, and has a root context; an error it
  raises shows its source, as does one a function it answers raises when
  the importer calls it; and under a depth limit of one, sandboxes one
  after another each run.

The example makes the module on a host that builds each sandbox's
registry under its policy, runs a sandbox, runs one under a policy given
as data, and checks source that names a word nothing defines. The
module's code took 26 mutations, and 25 fail a test; the survivor, a
check's registry not given its source, changes nothing: nothing a check
defines outlives it, and an error it finds takes its position from the
engine's source.

`lang` keeps three of its tests: a sandbox that imports `boru:io` may
still not write, and its importer's denials — of a word, and of a path —
hold whatever the sandbox's own policy opens. They are tightened: a
write they are refused would land in a directory of their own, not the
source tree or `/tmp`; a run that is not refused fails the test where
it panicked; and each asks for the policy's refusal, where the third
accepted any error that named the path — as a read the policy let
through gives too, the file being absent. With the sandbox's registry
built without its policy, all three fail, where only the first did.
`lang` gains four: its sandbox imports `lang`'s modules under its
policy (the profile's, and the importer's composed with it), notes its
words for `describe`, and is refused where its registry cannot be built
— an arm `TestSeam6DBuilderRegistryInitError` drove before it moved;
and `TestReplOnLangsModules` serves and closes with `boru:repl` alone on
`lang`'s language. Each of four mutations of `vm_host.go` fails one.
`TestBodyModulesRunOnTheLanguage` checks that `lang` offers `boru:repl`
with the other four.

The packages' own coverage is 100%: 172 statements in `modules/vm` and
4 in `modules/repl`, none allowlisted. The tree has 12 statements more:
`lang/go` 164 fewer (3,020) — `vm.go`'s 169, `repl.go`'s 1 and the
documentation's 4, for `vm_host.go`'s 8 and the 2 of `vm` in
`layerModules` — and `praxis/go` 176 more (12,246): `vm.go` 170, one
more than in `lang`, `repl.go` 2 and the documentation's 4.

The citations of the moved code name the new packages, in:
- the guides of `lang` and praxis, praxis's README, `AGENTS.md` and the
  root README;
- `MODULE-SECURITY.0.md`, `PERMISSIONS.10.md`, `HOT-CODE-LOADING.0.md`
  and the apps README;
- `module-repl.tsv`'s header, and comments in `lang`'s module lists, its
  seams and a kernel test.

Done for `praxis`, slice 17. `boru:debug` moved to praxis, in the
package `modules/debug` — the slice's second half, whose first took
`boru:report` and `boru:scry` to pure:
- `debug.go`, `step.go`, `dashboard.go` and `docs.go`, from
  `lang/go/modules` (`debug.go`, `debug_step.go`, `debug_dashboard.go`
  and `docs_debug.go`). `Module(h Host)` answers the module, a
  `pure.NativeModule` with its documentation and examples, its Go words
  on a home of their own (`pure.BuildNative`); `lang`'s home for them
  was a whole default registry of its language (`newModuleRegistry`);
- two of its words need what only the host knows, and `Host` lends
  each. `Debug.modules` lists the native modules a program may import
  (`Host.ModuleNames`, asked at each call), as `Scry.modules` does.
  `Debug.disasm` compiles its body on a registry of the host's language
  (`Host.NewRegistry`) — the compile runs the body, so what it defines
  stays there — which the module nests under the registry running the
  word, marks ready, refusing it if that leaves it with an error, and
  gives its root context, as boru:vm readies a sandbox's; `lang`'s comes
  ready and is left as it is. A host that lends neither has a module of
  the 29 other words: the two are neither offered nor documented, and
  `Debug.disasm`'s example is not shown, as `boru:scry` built without a
  list has no `modules`;
- the stepping words pause at the controller the host installs, and
  `Debug.time` and `Debug.bench` read the run's clock, through the
  root's accessors (`praxis.EffectiveDebugOps`,
  `praxis.EffectiveClock`), which `lang` reached through aliases. Seven
  of the words are boru:scry's frozen copies (NUR063), made by the
  constructor boru:scry's are made by (`puremods.SelfKnowledge`), with
  `boru:debug`'s names and the host's list.

`lang` lends the module its modules' names and its default registry
(`debug_host.go`: `debugModule`, which reads `newDefaultRegistry` at
each call, so a test's seam still reaches it), so the default registry
is unchanged: `Debug.modules` lists what it listed and `Debug.disasm`
compiles where it compiled. `debug` joins the layer modules
(`layerModules`, through `debugModule`), `InstallDebugExports` installs
it as the other praxis modules are installed (`installModuleExports`),
and `BuildDebugModule`, `debugSelf` and the alias `native.SetQuoted`,
which only `debug.go` called, leave `lang`. The module's code,
`debug_error`, stays in `lang`'s list with the others.

`modules/debug` is no leaf: it reads the debugger's hooks and the run's
clock through the root, and imports `capabilities`, the checker
(`Debug.parse`'s check-mode model), `describe` (`Debug.explain`),
`stackform` (`Debug.disasm`) and pure besides the kernel.

One thing a program can see changes: `describe` shows `Debug.bench`'s
example as `Debug.bench [ 1 add 2 ] 1000`. It was
`Debug.bench 1000 [ 1 add 2 ]`, which no signature matches — the word
takes the body, then the count — and the new test that runs every
example found it. Otherwise the moved code is `lang`'s but for its
wiring (the host passed in, and the words built in groups so that the
two a host may not lend can be left out), the names it reaches the
kernel, the root and the checker by (`core.Value` where `lang` wrote
its alias `native.Value`, `praxis.EffectiveClock`,
`check.DryPassReturns`) and its comments.

No tier program links the package, and all six are main's byte for
byte. The CLI is 2,055 bytes larger, and 4,096 stripped. The signature
comparison is main's (709 lines). The CLI was run beside main's on 754
programs and pages: the index; `boru:debug` and its 31 exports, under
both spellings; `help` on four of the words; the 44 spec rows over the
module — `module-debug.tsv`'s 41 and the three elsewhere that import
it — each run, run unchecked (`-no-check`) and checked alone
(`boru check`); 69 programs over the words — taps, assertions, parses,
sizes and shapes, values that hold themselves, steps, times, traces,
profiles, watches, disassemblies (of a body that defines a word, of one
that names no word, of one that imports a module), stepped runs,
breakpoints and dashboards — each run, checked alone, run under each of
the five built-in profiles (`-perms`) and run with `modules.import`
denied; and a REPL session that imports the module, describes it, lists
the modules and disassembles a body. All answer as main's but for
`Debug.bench`'s two pages, which show the new example, and six runs of
`Debug.time` and `Debug.bench`, which report times.

The tests are the package's own, on a language praxis assembles without
`lang` — the kernel, basic with content's kinds, pure and praxis's
`print`, with the parser — and a host that lends its names and that
language: 68 tests and an example. 57 stand for 56 of `lang`'s and part
of a 57th, from five files: the 53 of `debug_test.go` and
`debug_seam6d_test.go`, a test each from two files that held only one,
and from `value_depth_walkers_test.go` the deps walk's at the bound and
the walk of `Debug.sizeof`, whose programs `lang` keeps. `lang`'s test
of the exports named them; the one that stands for it here checks them
in order, each export's provenance, summary and examples, that the
documentation names exactly the exports and that each example parses.
11 are new:
- each example runs as its commentary says (`Debug.todo`'s raising
  `not_implemented`), and the module builds its words on a home of its
  own;
- each of four hosts — lending both, either or neither — gets the words
  it lends and no more, in the exports, the documentation and the
  examples; `Debug.modules` lists the host's names, asking at each call;
- `Debug.disasm` compiles on the registry the host lends, a new one at
  each call; gives a registry its root context, which a body that reads
  `context` needs; takes a registry the host has readied; is refused
  with the host's error, whether the host cannot build the registry or
  the registry is left with an error; and counts its nesting with its
  caller's;
- every row of `module-debug.tsv` (41) runs as the corpus runs it, and
  the 33 that answer run in check mode too.

The example makes the module on a host that lends both, taps,
disassembles, lists the modules and counts steps. `debug.go` took ten
mutations and nine fail a test; the survivor, `Debug.disasm`'s trim of
a trailing newline, changes nothing: the stack form's printer ends with
an op's text — a word's name, a bracket, a quoted string or a literal's
own text — and no literal prints with one (none of the 74,477 values the
rows of the 132 spec files parse to, nested lists' elements among them).
`docs.go` took three, and all fail a test.

`lang` keeps what needs its modules: `Debug.modules` lists the
language's (`TestScryListsTheLanguagesModules`), and the scry tests
read the deprecated copies through the language's `boru:debug`. It
gains one test, `Debug.disasm` on the language, refused when its
registry cannot be built: `TestSeam6DInstallExportsRegistryInitError`
drove that failure at install, where the module no longer builds a
registry, so it comes at the call. `Install*Exports`'s happy-path test
installs `Debug` too. The helpers whose only callers moved are gone
(`handler_helpers_test.go`, and three of the depth tests').

The package's own coverage is 100%: 390 statements, none allowlisted.
The tree has 27 statements more. `lang/go` has 363 fewer: the moved
files' 361; 3 in `modules.go`, where `InstallDebugExports` hands its
work to `installModuleExports` (5 fewer) and `layerModules` adds the
module (2 more); and the alias `native.SetQuoted`, whose one caller was
`debug.go`'s and which the coverage gate found without one (1); for
`debug_host.go`'s 2. `praxis/go` has 390 more:
`debug.go` 258, 21 more than in `lang`, the host's two words offered and
the lent registry readied; `step.go` 74 and `dashboard.go` 48, as they
were; and the documentation's 10, 8 more, which leave out what the host
does not lend. The guard `installModuleExports` keeps for a build that
fails, allowlisted, names boru:debug among the modules it is called
with: its build fails only where theirs do.

With this slice praxis holds every group §3.6 gives it, and the item is
done. Of the words `lang` keeps, the next items take the SQLite store
and `boru:query` (`praxis-sqlite`) and the SDK words, `prepare`,
`direct` and `boru:model` (`praxis-sdk`); aontu's kind waits on aontu
(ruling 17), and a Micron's rows of the storage and accessor words stay
beside pure's (`micronNatives`, pure's slice 9).

The citations of the moved code name the new package, in:
- the guides of `lang`, pure and praxis, praxis's README, `AGENTS.md`
  and the root README;
- `DEBUG-MODULE.0.md`, `BORU-SCRY.0.md`, `MODULE-VIEWS.0.md`,
  `TUI.0.md`, `BORU-DEBUGGER.0.md` and `HOT-CODE-LOADING.0.md`;
- `module-debug.tsv`'s header, and comments in `lang`'s module lists
  and its tests.

Found while checking what the store's README for `praxis-sqlite`'s
first slice could claim, and fixed on its own: a cast's type went into
the SQL as written (NUR564). `select [[cast col type]]` mapped the
types it knew — `integer`, `float`, `string`, `boolean` and their
aliases — to their SQL types, and wrote any other name into the query
upper-cased, so a program ran statements of its own on the table store.
Under a profile that let it import `boru:query` and refused
`fileops.write`, `IO.write` was refused and `ATTACH DATABASE` created a
database file on disk all the same; the default run and the `full` and
`trusted` profiles reached it too, while the other built-in profiles
refuse `boru:query` or leave the store out. Now the type is one of
those few, and `select` refuses any other name before the query is
built (`cast: unknown type`). Every other part of the SQL the query
words write is a quoted name, a quoted literal, a formatted integer or
a keyword from a fixed list.

Done for `praxis-sqlite`, part 1. The table store is a module,
`praxis/sqlite/go`, whose package `sqlite` holds it, moved from
`lang/go/native` with its browser copy (`sqlite.go`, `sqlite_stub.go`).
`lang` installs it in every registry it builds (`sqlite.Install`, in
`DefaultRegistryWithPolicy`), and `HostSQLite`, which the query words
still call, forwards to the module's `HostStore`. The module imports the
kernel, and praxis's root for the slot's key and the policy, so praxis
requires nothing new. A host that offers praxis without the store links
no SQLite: for each of its platforms the tier gate reads the imports of
every praxis package and finds none that reaches `modernc.org/sqlite`,
while the store's module does (`TestPraxisLinksNoSQLite`). On
linux/amd64, added to a host that holds the kernel and praxis's root,
the store costs 3,817,472 bytes of a stripped binary and about 0.3 ms
of its start (0.29 ms, the median difference of 101 paired runs). Its
own code is 57,344 bytes of that; the rest is the driver and what it
links, most of it SQLite compiled to Go, and modernc's init functions
take about half the start.

Three exported names leave `lang`: `SQLiteStore`, `NewSQLiteStore` and
`SetHostSQLite`, which are the module's `Store`, `NewStore` and
`SetHostStore`. `HostSQLite` stays, and answers a `*sqlite.Store`. The
store changes in four ways as it moves:
- **It opens on first use.** `NewSQLiteStore` opened its database, and
  `lang.New()` called it, so every language a host built held a database,
  and `database/sql`'s goroutine for it, until the process ended: twenty
  languages, twenty goroutines. `NewStore` opens nothing. The store opens
  its database when it is first given a table or a query, so a language
  whose programs do neither opens none (`lang`'s
  `TestNewStartsNoDatabaseGoroutine`). `DefaultRegistryWithPolicy` can no
  longer fail on a store that will not open; its error arm, and the seam
  that reached it, are gone.
- **One connection, held.** Each connection to `:memory:` is a database
  of its own, and the store's database was a pool: a statement the pool
  ran on a second connection would have found none of the tables. The
  store now takes the database's one connection when it opens, and keeps
  it.
- **Closing.** `Close` forgets the tables too, and a closed store refuses
  every table and every query with `ErrClosed`. A store that nothing
  holds closes its database when it is collected, so a host that drops a
  language without closing its store leaves no goroutine behind.
- **Nothing attaches.** The store sets SQLite's limit on attached
  databases to 0 on its connection before first use. `ATTACH`, which
  opens the file it names and creates it if need be, and `VACUUM`, which
  writes through a database it attaches, fail with `too many attached
  databases`, whatever SQL reaches the store. NUR564 closed the one hole
  found in the SQL the query words write; this is the depth behind it,
  so a hole found later reaches the store's database and no further
  (`MODULE-SECURITY.0.md` §3.2). The limit is the connection's: modernc's
  connection hooks act on every connection in the process, a host's own
  databases among them, so none is used. Other statements run as given:
  `PRAGMA temp_store_directory`, which SQLite deprecates, still sets
  where every connection's temporary files go. In a browser, where the
  database lives in the page's memory, the limit is not set.

One defect moves as it was, on purpose. A record holds each field's type
as a type literal, and the store types the field's column, and reads it
back, by the literal's parent instead of the type it names. An Integer
field makes a `REAL` column and reads back as a Float; a Number or
Boolean field makes a `TEXT` one and reads back as a String. The query
words are written against this: a count, declared Integer, answers a
Float, and a Boolean in a condition is written as the text `'true'`.
Fixing the store alone would change what they answer, so the fix comes
with them in part 2. `TestAFieldTypeIsReadAsTheFieldValuesParent` holds
the store as it is, and the module's README, package comment and guide
say so.

The tests are the module's own: 32 tests and two examples. They stand
for the 31 that `lang` loses: two files whole (`sqlite_coverage_test.go`
and `sqlite_seam8_test.go`, 22 tests) and 9 from four others, one of
which drove the error arm `DefaultRegistryWithPolicy` no longer has. New
ones cover:
- the open on first use, the connection held, `Close` and `ErrClosed`,
  and the cleanup when the store is collected;
- the policy that empties the slot;
- the limit: five statements that would attach a database, refused one
  after another on one store, with no file made; and an open that fails
  after the database has opened, which leaves the store unopened and the
  database closed;
- an empty BLOB, which reads as the empty text: only NULL is None.

A `database/sql` driver that fails at a chosen step reaches each step's
error. Of 26 mutations of the module's code, 25 fail a test. The
survivor tests `s.db` where `DropTable` tests `s.conn`, and the store
sets the two together. `lang` keeps its test of a read that stores its
table (`io_table_store_test.go`), and gains the one that counts
goroutines. With `sqlite_coverage_test.go` gone, `lang/go/native`'s
tests build for a browser again (`GOOS=js GOARCH=wasm go vet ./native`).

The driver moves from modernc v1.46.1 to v1.64.0 (§9), SQLite with it
from 3.51.2 to 3.54.1, and every module that links it pins the libc it
names, v1.80.1. v1.46.1 left an earlier statement of a query active
when a later statement of the same query failed, and a `VACUUM` after
that failed with `SQL statements in progress` instead of reaching the
limit. v1.48.1 fixed it, with leaks and double frees on the same
multi-statement path, which the query words never take: they write one
statement at a time. The attach test now refuses its five statements on
one store, and on v1.46.1 it fails. v1.48.2 fixed the leaks of an open
that fails. v1.63.0 answers an empty BLOB as an empty `[]byte` rather
than a nil one; the store reads both as the empty text. Since v1.49.0
SQLite's `sqlite_dbpage` table, which reads and writes the database's
pages, is compiled in. The query words cannot name it, as they name only
tables the store created and `CREATE TABLE` refuses a name that starts
`sqlite_`; a host's own SQL can, as it can run any statement. The bump
adds 348,160 bytes to the store's cost, and its effect on the start is
inside the runs' spread (0.19 ms at v1.46.1, measured the same way).

The module's own coverage is 100%: 236 statements, two allowlisted
(`rows.Columns` and `rows.Scan`, each with its proof). The tree has 32
statements more. `lang/go/native` has 204 fewer: `sqlite.go`'s 192, 5 in
`capabilities.go`, whose two accessors are now one forwarder, 3 in
`setup.go`, which no longer fails on the store, and 4 in `sqlutil.go`,
whose `joinQuoted` only the store called.

The citations of the moved code name the new module, in:
- the module lists: `go.work`, the root and `lang` Makefiles, the CI
  steps, the commit gate, the release script and workflow,
  `RELEASING.md` and the copy ceilings;
- the guides of `lang` and praxis, the root `CLAUDE.md`, `AGENTS.md`,
  the root README, praxis's package comments and pure/query's README;
- `MODULE-SECURITY.0.md`, `RESOURCE-SAFETY.0.md`,
  `STDLIB-ALLOCATION.0.md` and `STDLIB-COVERAGE.10.md`.

The module has a README and a guide of its own. Part 2 moves
`boru:query` here.

Done for `praxis-sqlite`, part 2. `boru:query`, the words that query the
table store, is a package of the store's module, `praxis/sqlite/go/query`,
moved from `lang/go/native` (the words, the query builder and the SQL
they write) and `lang/go/modules` (the module's build and its pages).
`Module()` answers it as a native module built with pure's kit, and a
host offers it with `pure.NativeResolver` once it has installed the store
(`sqlite.Install`). The store's package does not import it, so a host can
take the store alone. `lang` offers the module in its list and installs
its exports as before: every word's signatures are main's (709 lines,
identical), and so is every page `describe` prints for it. The store
exports `QuoteIdent`, which the words quote every name with, and
`HostSQLite`, `lang`'s last forwarder to the store, is removed: a host
reads the store with `sqlite.HostStore`. `lang` drops `newModuleRegistry`
and `wordErr`, which only the words used. The store's docs said that a
query with no store refuses with `capability_not_installed`; it answers
the error value `query(error:SQLite store not initialized)` when its rows
are read, on main as here, and the docs now say so.

The defect part 1 moved as it was is put right, with the words that
leaned on it:
- **A field's column is typed for the type the field declares.**
  `sqlite.FieldType` answers that type: a type literal's own, and the
  parent only of a value that is not a literal. The store types a
  column, and reads its cells, by it, in both builds. An Integer field
  makes an `INTEGER` column and reads back Integers, a Float field a
  `REAL` column, and a Boolean field an `INTEGER` column of 1 and 0 that
  reads back as Booleans.
- **NULL reads back as `none`.** It read back as a None with nothing in
  it, which canon wrote as nothing (`place:`) and the table printer as an
  empty cell.
- **An aggregate answers in the type SQLite answers it in:** `count` an
  Integer, `avg` a Float, `sum` an Integer over Integers or Booleans and
  a Float over any other column, and `min` and `max` a value of their
  column's type. Over no rows, every aggregate but `count` answers
  `none`. Every aggregate was declared an Integer, which the defect read
  back as a Float.
- **A cast answers in the type it names,** so a cast to boolean answers
  Booleans. It answered in its SQL type, read back through the defect, so
  a cast to integer or to boolean answered Floats. `castType` gives both
  types from the one name, and the SQL type it writes is still one of its
  own few (NUR564).
- **A Boolean in a condition is the 1 or 0 the store keeps,** and so are
  the words `true` and `false`, which is how a clause list, not
  evaluated, carries them. Both were written as the text `'true'` or
  `'false'`, which no stored Boolean equals. A condition that means the
  text 'true' in a column of Strings names the String `'true'`.
- The record a query's rows are typed by, and the one `SourceRecord`
  answers without running the query, come from one function, so they
  agree.

What a program sees change: of the 417 answers the comparison with main
reads — the module's spec rows plain, without the check and in check
mode, its pages, and 50 programs over CSV tables under five policies and
in check mode — 16 differ, and each is one of these. A NULL cell prints
`none`; `count` prints 5, not 5.0; `min` and `max` of a CSV column print
its text, not a Float; a cast to integer prints 31, not 31.0, and a cast
to boolean `true`, not 31.0. A table read from CSV holds Strings, so its
columns still compare as text, as on main: `[a gt 28]` matches the text
`'4'`.

Found while verifying this part, and fixed in it: part 1's goroutine
tests, the store's and `lang`'s, counted `database/sql`'s goroutines
before and after building twenty registries. A database closed just
before the first count ends its goroutine when the scheduler gets to it,
so the second count could be the lower, and the test failed though
nothing had started; the store's failed so once under `go test ./...`.
They now collect the goroutines' ids, and fail on one the first count
had not seen.

The query package has 138 tests and an example. 128 came from `lang`
under their names, some changed for the fix; one is renamed
(`TestEncodeTabularMaterializer`, now `TestQueryBuilderIsAMaterializer`),
and the tests of the two type tables a cast read are one
(`TestCastType`), so `lang` has 131 fewer. New ones test the type of
each answer over tables typed in Go, which a spec row cannot build
(`types_test.go`), and a build whose home fails. The store's
`TestAFieldTypeIsReadAsTheFieldValuesParent`, which held the defect, is
`TestAFieldIsTypedForTheTypeItDeclares` and holds the fix, with
`TestFieldType` beside it. Of 11 mutations of the fix, 11 fail a test.

The module's own coverage is 100%: 1,141 statements, the query
package's 902, none allowlisted, and the store's 239, two allowlisted as
before. `lang/go/native` has 887 statements fewer and `lang/go/modules`
28; the tree has 10 fewer.

The citations of the moved code name the new package, in:
- the root Makefile, the release script, `RELEASING.md` and kg's test of
  the modules' requirements;
- the guides of `lang`, praxis and the store, and the store's README and
  package comment;
- `MODULE-SECURITY.0.md`, `RESOURCE-SAFETY.0.md` and `module-query.tsv`'s
  header.

With this part the store and its words are a module of their own;
`praxis-sdk` is next.

Found after part 2, by running the module's words against tables, and
fixed on its own: seven wrong answers, each there before the move too.
- **A query answers the same each time it is read.** A read put the
  tables the store did not hold into it for the run, and renamed the
  query's own joins and set operations to the temporary tables it
  dropped after, so a second read failed; the joined columns, their
  types looked up under the temporary names, read back as Strings. A
  read now works on a copy whose tables are named as the store holds
  them, and drops its temporary tables after it. A table the store
  holds already is read where it is, whatever name the program gives it.
- **A set operation reads its right-hand query whole:** its own
  columns, which it wrote as `*`, so a union of projected queries failed
  (union's own examples showed it), and its order and limit with it.
- **`from (query)` reads the query whole.** It took the query's source
  and dropped its clauses.
- **A condition takes a Float,** written as a REAL; it was refused. NaN
  and the infinities, which SQL has no literal for, are refused.
- **A parenthesised expression in a clause list runs,** as a group, and
  the clause reads what it leaves, so a subquery is a query in
  parentheses. None ran, so every subquery was refused.
- **`[x eq none]` asks IS NULL,** and `[x neq none]` IS NOT NULL. They
  wrote `= NULL`, which matches nothing.

A new test file reads each answer three times; each of 23 mutations of
the fixes fails a test.

Found by the inventory for `praxis-sdk`, and fixed on its own: the SDK
words went past the run's policy (NUR565). `list`, `load`, `create`,
`update` and `remove` on a `{kind: "api"}` descriptor, and `direct`, made
their SDK with udk's manager, which read the model from
`<registry>/local/<spec>.json` with `os.ReadFile` and sent each request
through `http.DefaultClient`. So the words read past the file policy and
sent past the network policy, and a request had neither the run's
context nor a timeout. Under the `sandbox` profile a bare
`list {kind: "api" spec: "nosuch" entity: "probe"}`, with nothing
imported, sent a request to `localhost:8901`, udk's default base; under
`-deny-global network`, `Net.direct` sent one and answered with the
server's reply; and under `-deny-global disk.read` a spec such as
`../../model` read a model from outside the registry, whose targets chose
the request's path. The host and port were always udk's base, which a
model cannot set. A run a host ended while an SDK word waited on the
server went on waiting: with a 200 ms deadline through `RunContext`, a
server that held a request for three seconds held the run for three.

Now the language makes each SDK itself (`sdk_bound.go`, in
`lang/go/native` then and in `praxis/sdk/go` since `praxis-sdk`'s first
slice).
It reads the model through the run's file operations — the policy, a
mount, `__sys.fs` `mem` or `overlay` — and a refused read refuses the
word; a model that is absent or not an object is an empty one, as it was.
The SDK's fetch sends each request through a new `Send` in `boru:net`,
which asks the network policy first, takes its transport from the host,
ends with the run's context and stops after 30 seconds, as `fetch` does.
A refusal is the word's own coded error — `permission_denied`,
`capability_not_installed`, `cancelled`, `timeout`, `transport`, and
`fetch_error` for a request that cannot be made — which a program can
catch by its code, where a failed `direct` failed with the internal
`direct: converting result: unsupported Go type *url.Error`, which has
no code. The run in the example above ends at its 200 ms deadline.
An SDK a host plants with `Boru.SetSDK` is the host's, and is not bound.
The model is no longer recorded in the manager, whose map udk writes
without a lock. Found with it: `fetch` read the URL that answered from
the response's request, which a host's transport need not set, and
panicked on a nil pointer when it was not; it now answers the URL it
asked.

Done for `praxis-sdk`, part 1. The API words are a module,
`praxis/sdk/go`, whose package `sdk` holds them, moved from
`lang/go/native`:
- the entity words, `list`, `create`, `load`, `update` and `remove`,
  with every form of each, over an SDK entity, an API descriptor, a
  table and a record type (`natives.go`, and a file for each word);
- `prepare` and `direct` (`prepare.go`, `direct.go`, `api_natives.go`);
- the SDK the words make for a spec, bound to the run (`sdk_bound.go`,
  NUR565), with the descriptor's checks and the cache an SDK is kept in
  (`sdk_helper.go`), and the conversion of a Map to the data an SDK is
  sent (`value_map.go`).

`Install` installs the entity words as the set `praxis/sdk`, which was
`lang/natives`. `NetWords` gives `prepare` and `direct`, with their
pages, to `boru:net`'s `ModuleWith`, so `boru:net` still links no udk.
`SetRegistry` points the SDKs at a registry directory, and `SetSDK`
plants a host's own SDK for a spec. The slots they write, the kernel's
`Manager` and `SDKCache`, stay in the kernel, which gives a fork a
cache of its own. `lang` installs the set in every registry it builds
(`native/register.go`), calls `SetRegistry` in `New`, and offers
`boru:net` with `NetWords` (`modules/net_host.go`); `Boru.SetSDK` and
the REPL's registry go through the module. No word changed: the
signature comparison is main's (709 lines). Nor did what a program
sees: of the 229 answers the comparison with main reads — the pages of
the five words and of `boru:net`, `prepare` and `direct`, the 11 spec
rows that call them plain, unchecked and in check mode, and 37 programs
over a local service at udk's base under the default policy, three
profiles and in check mode, with the requests the service got — none
differs.

The table and record forms move with the entity forms, though they are
computation on plain data: they are forms of the same five words, and a
word's forms are one table. So a host that leaves the module out has
none of the five words, over a table either. Three exported names leave
`lang/go/native`: `Natives`, the set's table, which is the module's own
and unexported now, installed by `Install`; and `APINatives` and
`ValidateAPIDescriptor`, the module's under the same names. `lang`'s
root package keeps `SetSDK`.

A host that offers praxis without the module links no udk: for each
platform the tier gate reads the imports of every praxis package and
finds none that reaches `github.com/voxgig/udk/go`, and checks that the
module still does, so that a gate that no longer saw udk would not pass
(`TestPraxisLinksNoUDK`; it and `TestPraxisLinksNoSQLite` are now one
helper). On linux/amd64, added to a host that holds the kernel, basic,
pure, praxis's file operations and `boru:net`, the module costs
2,015,232 bytes of a stripped binary (13,066,400 to 15,081,632) and
0.07 ms of its start (the medians of 300 interleaved runs, 3.67 and
3.74 ms). It does not build for a 32-bit
platform, where voxgig/struct v0.1.2's clamp overflows an `int`, so it
joins `lang` outside the 32-bit lane.

The tests are the module's own: 59 tests and two examples. 51 came from
`lang/go/native` under their names and one is renamed
(`TestW4ValueToMap`, now `TestValueToMap`), so `lang/go/native` has 52
fewer. The new ones run the words as programs reach them, on a registry
built as the language builds its own, with an SDK planted that records
what it is asked (`programs_test.go`): each entity word over an entity,
with options and without; `prepare` and `direct` through `boru:net`;
the table forms passing over a row that is not a map; a planted value
that is not an SDK; `SetRegistry`; `Install` run twice; and the pages
`NetWords` gives. The examples list an entity of a canned service, and
run `prepare` through `boru:net`. Writing them showed that udk answers
a list as empty unless the model's target says how to read the
response (`transform.res`), which the module's guide and README now
say.

The module's own coverage is 100%: 494 statements, none allowlisted.
`lang/go/native` has 490 statements fewer, and `lang`'s root package and
the REPL one each, where the two statements that made udk's manager are
one call to `SetRegistry`. Seven of the 490 were code that only the
moved files used, `native`'s walk type (`value_depth.go`) and the alias
`NewResourceInstance`, which the full run's lint and coverage found.
Two unexported names in `pure_shim.go` and two test helpers went with
them, and the kernel's guide and `lang`'s, which cited `value_depth.go`,
name the files the walks are in now.

The citations of the moved code name the new module, in:
- the module lists: `go.work`, the root and `lang` Makefiles, the CI
  steps, the commit gate, the release script and workflow,
  `RELEASING.md` and the copy ceilings;
- the guides of `lang` and praxis, the root `CLAUDE.md`, `AGENTS.md`,
  the root README and `lang`'s README;
- `MODULE-SECURITY.0.md`, and this plan's records of `boru:net`'s move
  and of NUR565.

The error-code census (`test/go/docexamples`) reads the module's source
too. The table forms attach `create_error`, `load_error` and
`update_error` there, which `lang` still registers, so a census that
did not read the module found no site for them.

The module has a README and a guide of its own. The next slice moves
`boru:model` here.

Done for `praxis-sdk`, part 2. `boru:model` is the module's package
`model` (`praxis/sdk/go/model`), moved from `lang/go/modules`
(`model.go` and `docs_model.go`). `model.Module()` is a
`pure.NativeModule` like the other layers' modules: its build makes a
home of its own (`pure.ModuleHome`), mints `Model` there, registers the
five words' natives and wraps them, and a host offers it with a
resolver (`pure.NativeResolver(model.Module())`). `lang` offers it
among the layers' modules (`layerModules`, `modules/modules.go`) and
builds no module of its own: the table of its own modules, the docs and
examples tables beside it (`docs.go`) and the helpers that wrapped
their words (`wrap.go`) are gone with the last of them.

The package links voxgig/model and aontu and not udk, and the module's
root package links neither, so a host may take the entity words without
the model builder or the model builder without udk. `lang`'s `go.mod`
requires voxgig/model indirectly now, and aontu still directly, for its
aontu kind. The module's `go.mod` requires aontu and voxgig/model, and
tabnas's `expr` at v0.6.4, the version the workspace builds with, where
the module's own requirements alone would choose v0.4.0.

The aontu include guard is praxis's (`praxis/go/aontu_include.go`:
`AontuIncludes`, `AontuIncludesRefused`, `AontuIncludeRefusal`), moved
from `lang/go/native` (`aontu.go`), so `parse aontu` and `boru:model`
share it without either importing the other; `native`'s forwarder of
`FileAccessUnrestricted` (`praxis_shim.go`), which only the guard
called, is gone, as are four aliases only `boru:model` used
(`AnyToValue`, `ValueToAnyStrict`, `MatchFnSigStrict` and
`NewSyncWriter`). The two calls into aontu that `aontu.go` also held
moved to their callers: `parse aontu`'s to `lang`'s aontu kind
(`modules/parselang_aontu.go`), and the model's, which reads an include
against the model's base, to the package (`aontuGenerate`).

Two things a program can see differ from main. `Model` is the module's
type, minted on its home, whose owner is `boru:model` where main's was
`program`, so `extend_owner` refuses extending a built-in word such as
`size` on it, as it does on `ParseGrammar` (`pure-format`'s part 2b);
main allowed it, in a run that skips the check, since the check refuses
the `def` that names the type (`def MT (typeof m)`) in both. And the
words' examples are new. Main's showed another API — a model defined
by its shape and an update function, an instance made with a state and
run over events — which `boru:model` has never had, and none of them
ran: the check refuses `Model.model {state: …}` with
`uncalled_function`. The examples now make a model of inline source or
of a file, build it once and read the result, read the unified model,
and watch it; a test runs each. Of the 151 answers the comparison with
main reads, 11 differ: the ten pages that show the five words'
examples, and the extension. The comparison reads the pages of
`boru:model`, `Model` and its five words, and 23 programs over a
fixture's model files — inline and file sources, a base, a dry run,
includes, actions that pass, fail, raise and run by step, a watch, and
the refusals — under the default policy, the `sandbox` profile, no
disk read, no disk write, in check mode and with the check skipped,
with the files each run writes. The signature comparison is main's (709
lines).

On linux/amd64, added to a host that holds the kernel, basic, pure and
praxis's file operations, the package costs 815,104 bytes of a stripped
binary (10,035,360 to 10,850,464) and 0.37 ms of its start (the medians
of 300 interleaved runs, 2.68 and 3.06 ms), nearly all of it aontu's
package initialisation (0.37 to 0.40 ms under `GODEBUG=inittrace=1`).
The package builds for a 32-bit platform and its tests pass there
(linux/386); the module, whose root package links udk, stays outside
the 32-bit lane.

The tests are the package's own: 27 tests and an example. 22 came from
`lang/go/modules`: the 17 `TestModelWave4…` tests, without `ModelWave4`
in their names; the include's three; and the two that refuse a value
past the depth bound, `TestModelNewRefusesArgsPastTheBound` and
`TestModelActionRefusesPastBound`, without `Model`. They run on a
registry of the kernel, basic, pure and praxis's file operations, with
the module offered through its resolver, not on the language. The new
ones check the exports and their signatures (`TestExports`), the type's
owner and id (`TestModelTypeIsTheModules`), a build whose home cannot
be made (`TestBuildFailsWithItsHome`), the docs and examples, the
ratchet that was `lang`'s `TestModuleExamples` (`TestDocsAndExamples`),
and that each example runs (`TestExamplesRun`); the example builds a
model of a file on an in-memory file system. Each of eight mutations of
the build fails a test. Three of the guard's four tests moved with it
to praxis; the fourth tested aontu's base directly, which
`TestModelIncludeAgainstBase` tests through a build. `lang` keeps its
tests of `boru:model` through the language (`test/model_test.go`), and
has a new one for its aontu kind: a relative include is read against
the working directory, and not found from another.

The package's own coverage is 100%: 280 statements, one allowlisted —
`build`'s check of registering the natives, whose names are fixed
literals, as boru:io's and boru:time-util's are. praxis's root package
has 12 statements more, the guard's; `lang/go/modules` has 299 fewer
and `lang/go/native` 15.

The citations of the moved code name the new package, in:
- the root README, `AGENTS.md` and `CLAUDE.md`;
- the guides of `lang`, praxis and the module, their READMEs, and the
  package comments of the module, of praxis and of `lang/go/modules`,
  which said it provided modules of "Go-implemented words and boru code
  definitions";
- `MODULE-SECURITY.0.md`, `NUR.md` (NUR560) and this plan's record of
  aontu's include.

With this part the module holds what §3.6 gives it. The next slice
updates the voxgig family it requires (§9, the third group of
updates): aontu, voxgig/model, and udk with voxgig/struct.

Three things stand in the way, all inside `lang/go/native`:

- **It is one package** — 115 of its 125 files depend on its alias
  file†. The move is done by slices: each group moves out and `native`
  keeps an alias for it, so `lang`'s own surface does not change while
  the work is in flight.
- **Shared word tables.** `get`/`dot` are one signature list with seven
  receivers (Store, Module, Class, SDK resource, Xml, Node, Micron).
  They split by receiver, which the append rule allows.
- **Five list words reach `voxgig/struct`** through a
  convert-to-Go-and-back helper (`pad`, `slice`, `flatten`, `join`,
  `filter`), and `normalize` reaches `x/text`. The five are
  reimplemented on values in `pure/go` (they are small); `normalize`
  goes to `pure/format` — its package is where the one open
  vulnerability is.

### 3.7 Defaults for an embedder

`lang.New()` keeps its behaviour: every set, the OS file system, a
SQLite store, no policy. The embedding API (§4) starts from the other
end — no sets, output discarded, no capability — and a host adds what it
means to offer.

### 3.8 Acceptance

- The purity gate (§3.3) passes for every module under `pure/`.
- A tier-2 host is a static binary with cgo enabled, within 3 MB of
  tier 1, and starts in under 8 ms.
- `govulncheck` is clean at tiers 0–3.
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

A sketch — the names are settled in the implementing change, and §4.6
has them as built:

```go
eng, err := host.New(host.Options{
    Install: []host.Set{basic.Install, pure.Install}, // tier 2
    Out:     os.Stdout,                               // where an output set writes; default: nowhere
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
- **The Go bridge** (NUR532): sorted keys, slices and maps lifted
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

### 4.6 As built

Done for `host`. The engine is a module, `host/go`, whose package `host`
is what a Go program embeds boru through. It links the kernel — `core`,
`parser` and `check` — and no other part of boru, so its third-party
code is the kernel's (§3.2, rule 3); `basic` and `pure` are in its
`go.mod` for its tests and its `Example`s alone. The names the sketch of
§4.2 left open are settled:

- `host.New(host.Options{…})` builds an `*Engine`. `Install` is the sets,
  each a `host.Set`: the installer every module already offers,
  `func(*host.Registry) error` (`basic.Register`, `pure.Register`), where
  `host.Registry` is the kernel's registry under the package's name.
  `Grant` is the sets that give a program what it may reach outside the
  run, installed before `Install` and on no module body's registry.
  `Modules` is the resolver of the modules `import` finds. `In`, `Out`
  and `Err` are the program's streams: with none passed, a program reads
  nothing and what it writes is discarded. `Limits` holds `Steps`,
  `Depth` and `SourceBytes`. `Check` has each source checked before it
  runs.
- `eng.Eval(ctx, src)` checks the source, if the engine checks, runs it,
  and returns the values it leaves, as `[]core.Value`.
  `eng.Check(ctx, src)` runs the check alone and returns its
  diagnostics, and `eng.Diagnostics()` gives the last check's, the
  warnings among them.
- `eng.Command(name, spec, handler)` declares a word of the host's own in
  one line. `host.Args(types…)` is its signature, in forward form:
  `.Returns(types…)` declares what it gives back, `.Quote(positions…)`
  takes an argument unevaluated, and `.Optional(position)` lets one
  argument be left out — the optional-trailing-map pattern, which is two
  signatures of one word. The handler takes a `*host.Call`: `Arg`,
  `Has`, `Return`, `Context`, `In`, `Out`, `ErrOut`, `Modelled`, `Name`
  and `Registry`.
- `eng.Bind(name, value)` makes host data a named value, which is never
  read as source, and `host.Quote(text)` is the literal that always reads
  back, for the rare source a host must put together from text (§4.4).
- `host.Report(w, err)` writes an error's report, escaped, and answers
  the process's status; `host.ErrorText` and `host.ExitCode` are its two
  halves. `host.ErrRefused` marks the error of a source the check
  refused. `host.BodyBuilder(r)` gives a loader of file modules the
  engine's way of building a body's registry.

**One recipe builds every registry.** The registry programs run on, the
one the check runs on, and the one of each module body are built by one
function, in one order: the streams (the program's registry only), the
module resolver, the builder of a body's registry and the parser, the
grants (not for a body), the sets, the words the host declared, the
limits, and then the registry's finishing steps and its `Err`. So a
module body has the words and the limits its importer has, and nothing a
grant would give it afresh: it has what its importer's loader hands down.
The parser is the engine's own, the kernel's under `SourceBytes`, and it
is how source is read on any of the three: a word that reads source
calls the registry's parser, and praxis's loader of module files is one.
So a module's file is read under the limit a program is. The first
version set no parser, and a host that installed that loader, as tier 4
does, had every import of a file refused (`import: parser not configured
for file import`); the review of the pull request found it.

**The check runs on a twin.** A check pass leaves what it defined, and
the modules it loaded, on the registry it ran on. So the engine checks on
a registry of its own, built as the program's is, at the first check — as
the `boru` command checks on a second `lang.New`. A source that passes
leaves its definitions on the twin, as its run leaves them on the
program's, and one that is refused, or whose check fails, is rolled back.
A rollback restores five things together: the definitions, the type table
with the count its identities are minted from, the contexts, the modules
loaded, and the type kinds a module's import registered. With the
definitions alone restored, a type the source declared stays registered,
and the next check of the same source fails (`type_error`: the name
"conflicts with an existing type name"). The last two go with the type
table. The kernel tells one type from another by an identity minted from
the count, and a module left loaded keeps, for its types, identities the
restored count gives out again. The next type a program defines is then
one type with one of the module's, to the check: it passes a value of the
one where the other is asked for, and the program fails part of the way
into its run. The first version restored the type table and left the
module loaded; the review of the pull request found it. A line's
transaction needs the same five (§5).

**What crosses to the twin goes by name.** The first version handed the
twin a bound value as it was, on the kernel's word that a check and a run
of one source mint the same identities. They do not, and cannot. A check
reads a function's body once, where the function is defined, and both
arms of a branch. A run mints a type each time it reaches one — never,
once, or on every turn of a loop — and stops where it fails. After a
program that makes a type inside a function, the next type defined has
one identity on the twin and another on the program's registry, and a
correct program over a bound value of it was refused (`no_signature`:
"got (Later); nearest [Later]"). Keeping the two registries in step was
tried four ways — setting the counts level, copying the program's
definitions to the twin, checking on a fork, one type table for both —
and each is unsound or runs a program's effects during a check. So
nothing reads an identity of one registry on the other. A name is what
the two share, and the two things that cross go by it. A value given to
`Bind` goes as follows.

- Data with no type of a program's in it — none, the kernel's scalars and
  types, and lists and maps of them — goes as it is.
- A type the program's registry has a name for goes as the twin's type of
  that name.
- Data a program gave such a type goes as the same data under the twin's
  type.
- Any other value goes as any value, and the check refuses no use of it
  as one: a function, a list that holds a value of a program's type, an
  instance of a class, a value of another engine.
- Any other type goes as some type, which `make` and `is` take.

The types in a `Command`'s `Spec` go the same way: a type a registry
minted as the twin's type of that name, and as `Any` where the twin has
none.

The third case is a real value on purpose. A stand-in known by its type
alone was tried first, and the kernel takes one at fewer slots than a
run takes the value: "a `Uid`" is refused at a slot typed `Integer gt 10`,
and at one typed by a predicate, where the run takes a `Uid` of fifty.
Each rule was measured against what the same program does unchecked,
over some two hundred pairs of a bound value and a use, until the check
refused none that runs; and each line of the rule is held by a test that
fails without it (48 changes of one line, none unnoticed). One limit
stays. A bound type with no name of its own — an anonymous refinement, a
union, a generic's instance, another engine's type — cannot stand where a
program asks which type it is: a function's signature over one fails the
check's pass ("invalid type"), and a slot for certain types only refuses
it. The limit is deterministic, and its remedy is a name, which a program
gives the type; closing it needs the kernel to carry a type from one
registry to another. `Bind` also refused a program's `None`, which has no
type above it; it takes it now, and refuses only what is no value at
all.

One gap is left to `session`: a source whose run fails part-way has left
all its definitions on the twin and only those it reached on the
program's registry. So a later source that uses one it did not reach
passes the check and fails as it runs. The transaction closes it, by
taking a failed source back on the two registries.

**What a declared word sees under a check.** In the program proper a
check calls no handler: what a word gives is its declared returns. In a
module body loaded during a check, the kernel runs the body with its
effects modelled. There a declared word's handler is called if the word
declares returns — `Call.Modelled()` tells it so, and it must then do
nothing outside the run — and is not called if it declares none. A body's
output is discarded under a check.

**One error type.** Every error `Eval` and `Check` return is a
`*core.BoruError`. The kernel's are returned as they are. A command's
plain Go error, and its handler's panic, is a `host_error`, the module's
one code of its own, and `Unwrap` reaches the handler's error. Another
word's plain error — some fifty sites of the kernel and the sets return
one, with no code and no position — becomes a `runtime_error` placed at
the word the run had reached, which is where a failed run's pointer
rests. A plain error that wraps a boru error, as `import module` wraps
its body's, is returned as that error: its code and its position, with
the wrapper's words in front. A source longer than `SourceBytes` is an
`evaluation_limit`. A source the check refuses is returned as the check's
first error, at its place, with a note that nothing was run and of how
many errors the check found, and `errors.Is(err, host.ErrRefused)` holds
for it. `New` returns a failing set's own error unchanged. `Command` and
`Bind` refuse a name that is no word's, a built-in's name, a nil handler
or type, and a position outside the signature. Two of the kernel's
errors still reach a host with no position, `evaluation_limit` and
`cancelled`, which the step loop raises, and their hints name the `boru`
command's flags; both are the kernel's to put right. So is the place of a
check's finding that lies in a module's file: the kernel's diagnostic has
a row and a column and names no file, so its report draws the program's
text at them, as the `boru` command's does.

**Nothing ambient.** The package reads nothing from the environment,
writes to no stream the host did not pass, and keeps no state outside an
engine. An engine is not safe for concurrent use, and says so; one
engine per goroutine runs under the race detector in CI
(`TestOneEnginePerGoroutine`).

**The examples.** Tiers 0 to 4 of `examples/go` are rewritten on the
engine, and the guide with them (`examples/README.md`): the six
`main.go` files are 87 to 170 lines, where they were 118 to 190. From the
kernel the five take `Value`, `TString`, `NewString` and `AsString`, and
the tier gate holds them to it. `TestTierExamplesAreBuiltOnHost` reads
the kernel's declarations for its types and for the functions that make
a value or read one, and refuses any other name of the kernel in an
example, and an import of the parser. `TestHostCarriesTheKernelAlone`
holds the module: its `go.mod` requires boru's modules and the kernel's
requirements and nothing else, and on each platform every package it
links is its own, the kernel's or a kernel requirement's. Each fails on
its mutation: an example that names `core.NewRegistry`, and a `host`
that imports `basic`. Tier 4's tests import a module from a file, and one
whose body writes, which its policy refuses. Tier 5 was `lang.New` then,
and moved to the engine with `boru-on-host` (its record is below).

**What it costs.** Stripped, for linux/amd64, tier 0 is 6,426,784 bytes
(6,074,528 before: the engine links the check, which an example on the
kernel and the parser alone did not), tier 1 7,028,896 (6,701,216),
tier 2 9,560,224 (9,486,496), tier 3 14,291,104 (14,221,472) and tier 4
17,457,312 (17,359,008); tier 5 is unchanged. A run of `greet "world"`,
the median of 500 interleaved runs, is 3.17 ms at tier 0 (3.06 before),
3.59 at tier 1 (3.29), 4.63 at tier 2 (3.95), 5.76 at tier 3 (5.11) and
9.73 at tier 4 (8.39). The examples now check each program before they
run it, which they did not: the check is 0.01 ms of a run at tier 0,
0.17 at tier 1 and 0.52 to 0.64 at tiers 2 to 4 — a second registry, and
a pass over the program. Tier 4 also has an interrupt end the run and not
the process, which is 0.41 ms of its start; tiers 0 to 3 leave the
interrupt to the operating system. A set is installed once for each
registry, so a set that is slow is slow twice: tier 4 loads its policy
once, outside its grant, because loading a profile takes 2 ms.

**Where it is listed.** The module is in `go.work`; in the Makefile's
lists, so the commit gate, the coverage gate, the vulnerability step,
the race lane and the 32-bit lane take it; in the release script, after
`pure/query/go`; in the no-copy ratchet, at zero; and in the knowledge
graph.

**Left to later items.** The flag parser of §4.4 and the JSON of §4.3
were `host-json`'s, whose record follows. `Session` and a line's
transaction are `session`'s. `lang.Boru` on the engine, tier 5 with it,
and the options the `boru` command needs that the engine had not — a
seed, the warnings' hook, the bound on the stack that nested runs hold —
were `boru-on-host`'s, and are done (below). sdkgen's generated `main`
and `words` are rewritten on the engine in `sdkgen`, after the release
(ruling 14), and the release check that builds the examples from the
published modules is `release-tools`'.

Done for `host-json`. Data crosses the boundary through five things of
the package, and none of them goes through source text.

- `host.FromJSON(r)` reads one JSON text from a stream as a value.
  `host.JSONValues(r)` gives the texts of a stream — lines of JSON, or
  texts run together — one at a time, each as soon as it is read, so a
  filter answers a line while its input is still open.
- `host.ToJSON(w, v)` writes a value as one line of strict JSON.
- `host.Print(w, values…)` writes values as the language writes them,
  one to a line: the renderer of §4.3.
- `host.Flags` is the flag parser of §4.4.

**The reader is the package's own.** It is a scanner over a buffer it
refills, which keeps no text behind the token it is in, and it makes
each value as it reads it: no tree of `any`, and no value for a token.
`encoding/json` was measured first, and is what the tests hold the
reader to. On every text of theirs, and on over 3 million a fuzzer made,
what the reader takes `encoding/json` takes, and the bridge makes the
same value of it; and what the reader refuses beyond `encoding/json` is
what it says it refuses. Decoding to an `any` and bridging takes twice the
reader's time, loses the order of a map's keys, and keeps the last of a
key written twice. A reader on its token stream takes 1.2 times as long
and allocates half as many values again. What ruled it out is what it
cannot be made to do: it replaces text that is not UTF-8, and half a
surrogate pair, with U+FFFD without a word, and it places an error by a
byte offset. (Go 1.27's `encoding/json` is the v2 implementation under
the old API; the figures are its.)

**What a text is read as.** An object is a Map with its keys in the
document's order, an array a List, a string a String, `true` and `false`
Booleans, `null` none. A number is what the Go bridge makes of the same
text as a `json.Number`, so the two ways in give one value: digits alone
are an Integer, exactly, and a BigInteger past the Integer range; a
number with a fraction or an exponent is a Float — or the Integer it is,
when it is whole and in the Integer range (`2.0` and `1e3` are `2` and
`1000`), which is the bridge's rule ("JSON's 1.0 is 1") and what
`parse json` answers.

**Strict.** Beyond the grammar of RFC 8259 the reader refuses what a
lenient one settles without a word: a key written twice in one object,
at the second; a string that is not UTF-8; an escape that is half a
surrogate pair; a number past a Float's range; anything after the text.
A byte order mark at the start is passed over. Text that is not JSON is
a `json_error`, the package's second code, with the row and the column
of the character, the column counted in characters.

**Two bounds.** A value inside more than `core.MaxValueDepth` (10,000)
containers is an `evaluation_limit`, and so is an integer of more than
10,000 digits: `big.Int.SetString` is quadratic, and an integer of a
million digits took 1.69 s to read. Neither is one of an engine's
`Limits`: the reader has no engine.

**The writer.** A Map is an object with its keys in the map's order, a
List an array, a String a string, a Boolean `true` or `false`, none
`null`. An Integer and a BigInteger are written in digits, in full. A
Float is written with the fewest digits that read back as it, in the
form JavaScript writes a number in, and with `.0` where that form has
neither a fraction nor an exponent — as boru writes one. A BigDecimal is
written exactly. An atom is a string of its name. A value of a type a
program made — a typed list or map, a newtype's value, a flexible
container — is written as the data it is. Where the bridge falls back on
a value's text, the writer refuses: a function, a type, a word, an XML
element; a Float or a BigDecimal that is no finite number; a String, a
key or an atom's name that is not UTF-8. The refusal is `unsupported`
and names the place (`at ["items"][2]`). A value nested past
`core.MaxValueDepth`, which one that holds itself is, is an
`evaluation_limit`. The text is built whole and written with one
`Write`, so a refusal writes nothing. A control character in a string is
written as an escape, DEL and U+0080 to U+009F among them, which JSON
would take raw and a terminal would act on: the same characters the
kernel's print escapes. The writer is not the kernel's JSON-like print
(`core.FormatValueJSON`), which is what `print` shows and is not JSON
for several kinds of value (NUR568 is one of them).

**A round trip.** An Integer of any size, a BigInteger, a String, a
Boolean, none, and a List or a Map of them with its keys in order, come
back from `FromJSON` as the value `ToJSON` was given
(`TestJSONRoundTripIsExact`; the fuzz target writes every text the
reader takes, and reads it back as the same value). What comes back as
something else is stated on `ToJSON`: a whole
Float in the Integer range as that Integer, a BigDecimal as the Float or
the Integer nearest it, an atom as a String, and a value of a program's
type as the kernel's.

**Printing.** `host.Print` writes each value's text (`Value.String`) on
a line of its own — a string quoted, and every character a terminal
would act on escaped — built whole and written once. The tier examples
print with it. `boru`'s own REPL shows a line's values through the loop
(§5.1): on one line with a space between, each as `host.Print` writes
it.

**The flags.** `host.Flags` reads `--arg name=text`, which binds a
String; `--json name=<json>`, the value the JSON is; `--file name=path`,
a file's text as a String; and `--json-file name=path`, a file's JSON.
The fourth is added to the three of §4.4: without it a host binds a
file's text and has the program parse it, which is the cost §7 warns
of, and rounds a large integer (NUR569).
`Parse(args)` takes its flags out of an argument list and returns the
rest in order — both spellings, `--arg n=v` and `--arg=n=v`; nothing
after a `--` is read — and `Bind(e)` binds what it read on an engine,
the later of two of one name winning. Each kind is also a `flag.Value`,
and a pflag `Value`, for a host with a flag package of its own, under
whatever name it registers it: a tool whose `--json` means "print JSON"
gives the binding flag another (jq's is `--argjson`). The package opens
no file. `--file` and `--json-file` are read through `Flags.ReadFile`,
which the host sets — `os.ReadFile`, or its own under a policy — and
with none set `Parse` leaves the two flags in the arguments it returns.
A refusal names its flag, and one in JSON carries the text and, from a
file, its path, so `host.Report` draws the line.

**The targets (§7).** On the sample of Appendix A as the package's
benchmarks build it — 10,000 records, 1.3 MB — on linux/amd64 with Go
1.27.5, the medians of runs made in one process: `FromJSON` 19 to 21 ms
(15.4 MB, 331,623 allocations), where `json.Unmarshal` into an `any`
takes 30 to 31 (7.5 MB, 270,538), and with the bridge after it 43
(21.0 MB, 492,153). That is 0.62 to 0.67 of `json.Unmarshal` alone,
against a target of 1.3, and half of what it replaces. `ToJSON` takes
6.8 to 7.3 ms (3.8 MB, an allocation for each map), where `json.Marshal`
of the `any` takes 9.5 to 11.5: 0.64 to 0.72, against a target of 1.5.
The machine moves each time by a fifth from run to run, and the ratios
by less. The benchmarks are the package's (`go test -run '^$' -bench
JSON -benchmem ./host/go`), and no gate holds a time. What a test holds
is what the times are made of: `TestJSONAllocations` fails if the reader
allocates more than 40 times a record (it makes 33, and a reader on the
token stream 50) or the writer more than twice.

**What it costs.** A program that uses none of it links none of it:
stripped, tiers 0 to 3 are 4 to 8 KB larger than before, for
`host.Print`, and tiers 4 and 5 are unchanged. A tier-0 program that
parses the flags, reads a stream and writes JSON is 57 KB larger than
one that prints. `apd`, which the kernel already links, is now named in
the module's `go.mod`: the writer asks a BigDecimal whether it is
finite.

**Found on the way.** A path with a numeric segment is refused as a map
literal member's value (NUR567). `print` shows a typed map that has
entries as empty (NUR568). The language's own readers of JSON, jsonic
and YAML round an integer past 2^53 (NUR569). `emit json` writes `NaN`
and `+Inf`, which are not JSON, and writes a big number, a whole Float
and a value that is not data otherwise than `host.ToJSON` does
(NUR570); one writer for both would live in the kernel, and which form
is the one is a ruling. The kernel's refusal of a word name shows a
character outside ASCII mangled, and its bridge to Go answers `0` for
the type `Integer gt 10`; both are the kernel's to put right.

**Left to later items.** `Session` and a line's transaction are
`session`'s. `lang.Boru` on the engine, tier 5 with it, and the options
the `boru` command needs that the engine had not were the first slice of
`boru-on-host`, whose record follows; `boru`'s REPL on the session and
the loop was its second, and is done (§5.1). sdkgen's generated `main` and `words` are
rewritten on the engine in `sdkgen`, after the release (ruling 14), and
the release check that builds the examples from the published modules
is `release-tools`'.

**`boru-on-host`, the language on the engine.** Done, as the item's
first slice. Every registry of the language's is built by an engine:
`lang.New` and `native.DefaultRegistry` call `host.New`, and a host that
wants the whole language calls it the same way. So a builder who starts
at tier 0 and ends at tier 5 changes a list of sets and no call (§4.1),
and there is one way a registry of boru's is built.

- **What the engine gained.** Five options the `boru` command has and
  the engine had not: `Options.Seed`, which makes the IDs a program sees
  repeat; `Options.Warn`, which hears the kernel's warnings;
  `Limits.Stack`, the stack the runs nested at once may hold;
  `Limits.ScopeSteps`, the steps one scope of a program may take; and
  `Limits.Tape`, the growth of a run's tape. Each is set on every
  registry the engine builds — the program's, the check's, a module
  body's — but the seed, which a body takes from its importer.
  `host.Built(r)` says whether an engine built a registry.
- **The language in three pieces.** `lang.Sets()` is the language's
  words as sets, in the order `lang` installed them, then the loader of
  the modules a file holds and the note that lets `describe` run the
  examples of a word registered later. `lang.Grant(p)` is what a program
  reaches outside the run: the policy first, then the process's files,
  the formats and extensions, the one reader over the input and the
  table store. `lang.Modules` resolves the 31 modules behind the policy
  gate. The environment, the script's arguments and the terminal's
  probe are in none of them, as they were in no default registry:
  `lang.New` grants them from its options, and a host from a set of its
  own.
- **A module's body.** Its registry is built by the engine that built
  its importer's (`host.BodyBuilder`), with a table store of its own,
  and the loader makes it its importer's (§6.6). One function builds it,
  `native.ModuleBody`, which the home of a module written in boru,
  `Debug.disasm`'s registry and boru:test's replay take too. So a body
  has the words a host declared (`eng.Command`), where it had the
  language alone. For a registry no engine built — a caller's own, with
  `native.Register` — a body is a default registry, as it was.
- **Tier 5** (`examples/go/tier5`) is tier 4 with the three pieces in
  place of its lists, in 134 lines. It checks a program before it runs
  it, ends a run on an interrupt and prints through `host.Print`, none
  of which it did, and its tests import a file's module that calls the
  host's own word. `TestTierExamplesAreBuiltOnHost` holds all six
  examples to the engine.

*What changes for a program.* The limits a host or a user sets hold in
a module's file. `lang.Options.Steps` and `lang.Options.Tape`
(`boru run --options steps:N`, `tape:…`) were set on the program's
registry alone, and a module body's registry had the kernel's defaults:
under `--options steps:1000` a scope of 1,200 steps ran to its end in an
imported file and in a function it exported, and under
`--options steps:100000000` a long loop in a module's function was
stopped at the default 10,000,000. Both now meet the limit given, as the
program's own top level does (the binaries of before and after, run on
one program each way). A default registry has a parser, the engine's:
an import of a file, `Vm.run`, `Debug.disasm` and a module written in
boru work on `native.DefaultRegistry()`, where they answered that no
parser was configured; every caller that ran source set one already,
and three tests that held the refusal now take the parser away first. A
provider handed to `DefaultRegistry` is a set, so its words are in a
module body. And `lang/go` requires `host/go`.

*Found in review and fixed here (NUR573).* A module of the language's
that is written in boru — `boru:cli`, `boru:repl`, `boru:sift`,
`boru:test`, `boru:vault-tui` — had its body parsed once for the process
by the parser of the registry that imported it first. An engine's parser
keeps the engine's limit on a source's size, so an engine with
`Limits.SourceBytes` below a body's size (they run from 2,067 to 48,501
bytes) refused the module, and the one parse held that refusal for every
engine the process built afterwards, a `lang.New` among them. The body
is the library's text and not a source a program hands over: `bodymod`
reads it with the parser as it is, as the formatter reads its embedded
stylesheet, and the limit holds for what a program brings — its own
source, and a module's file. `bodymod`'s
`TestBuildReadsTheBodyWhateverTheImportersParserRefuses` holds the
scaffold to it, and `lang`'s
`TestASourceLimitIsNotForTheLanguagesOwnModules` imports every module
the language offers under a limit of 64 bytes, in a process of its own.

*What it costs.* Stripped, for linux/amd64, `boru` is 33,816,736 bytes
(33,722,528 before) and tier 5 29,094,048 (28,991,648): the engine. A
run of `boru -e 1`, the median of 400 interleaved runs, is 12.33 ms
(12.57 before, which is no change: tier 4, which the slice does not
touch, read 12.39 and 12.51 in the same runs). Tier 5's `greet "world"`
is 14.67 ms (13.12 before), measured with two builds between them: on
the engine with neither the check nor the interrupt's watch it is 13.21,
so the construction costs what it did; with the watch, 13.61; and the
check, whose second registry is the whole language's, is the rest. Over
three such measurements the check was 1.1 to 1.4 ms and the whole
difference 1.5 to 1.9.

*Left to the second slice and after.* `boru`'s REPL on `host.Session`
and the loop was the second slice's, and is done (§5.1). A sandbox a
program makes
with `boru:vm` is still built by the language and not by the engine: it
has the language's words and none of a host's own. The SDK words'
manager is on the program's registry alone, so in a module's body an
API word answers that none is configured; that is as it was.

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
3. **`host/term`** — the terminal, a module of its own
   (`host/term/go`, §3.2): line editing, history in a file the host
   names (lines starting with a space are not recorded), tab
   completion, colour decided from `NO_COLOR` and whether the stream is
   a terminal, Ctrl-C wired to `Cancel()` during an evaluation and to
   "clear the line" at the prompt, Ctrl-D to leave. On
   `chzyer/readline` (ruling 13), which boru's own REPL already uses at
   v1.5.1; the editor sits behind a small interface, so a consumer can
   bring another.

Two kernel changes make it possible, both wanted for their own sake:

- **Unfinished input** (NUR530). The parser refuses an unclosed list,
  map or backtick string as it refuses an unclosed group, and every
  such refusal says the input *ended inside an open structure*. The
  REPL reads that as "show the continuation prompt".
- **Cancellation** (§6.3).

boru's own REPL then becomes a client of these layers with the full
registry, and the HOWTO is corrected. (Both are done: §5.1, "`boru`'s
own REPL".)

### 5.1 As built

**A rollback keeps the registry's type table (the first slice).** A
line's transaction undoes a line on the program's registry, as the
static check's rollback undoes a pass on its own (§4.6). Both take a
copy of the type table beforehand and, to undo, put the copy in the
table's place. The kernel's sandbox for a predicate did the same, for
every predicate a program ran. A copy counts on a counter of its own,
and every module a registry has loaded mints its type identities from
the counter of the table the registry had when it loaded them. So once
a predicate had run, a program and its modules counted apart, and the
next type each made had one identity: an instance of a class that a
module's function made at a call was an instance of an unrelated class
the program defined next (`inst is P` answered `true`), with the static
check or without it. `main` had it, and no rollback of the host's was
needed to reach it.

The kernel now restores a type table in place: `TypeTable.Restore` puts
the indexes back and leaves the table and its counter where they are.
The count is left where it stands, by the predicate sandbox and by the
host's rollback alike, so an identity is given out once: a value of a
type that was taken back, which a store or another process may still
hold, is never taken for a value of a type made later. The count
cannot be put back in any case. The counter is shared with tables
whose types stand — a predicate runs on a fork while the fork's maker
mints on the same counter — and the review of the change showed the
maker's next two types with one identity when the sandbox put the
count back. The spec has the program that showed the defect
(`lang/spec/module-instance.tsv` §7), and the kernel's tests hold the
table, its counter and the count in place
(`core/go/typetable_restore_test.go`).

**The session and the loop (the second slice).** Layers 1 and 2 are in
the `host/go` module: `host.Session`, and the package `host/go/repl`.
Both link what the module links, the kernel and the standard library,
and the tier gate now reads every package of the module, where it read
the one.

*The session.* `Engine.Session` starts one; an engine may have several,
which share its definitions and have a stack each. `Session.Eval` is
`Engine.Eval` as a transaction: one path evaluates for both
(`Engine.evaluate`), with one flag that says the line ran to its end,
and a line that did not — refused by the parser or the static check,
failed, cancelled, ended by a host word's panic or by its own request
to exit — is undone on the program's registry and on the registry the
static check runs on. That closes what `host` left open: after a
checked source whose run failed part-way, the check knew the
definitions the run had not reached, so a later use passed the check
and failed in the run. What a line did outside the engine is not
undone, and the documentation says so in those words: what it printed,
a file it wrote, a value it put in a store, a change made in place.

`KeepStack` keeps the stack between lines. The kept stack is given to
the next run as data, so the lines of a session leave what the same
lines leave as one program with `;` between them; a test compares the
two over seven cases, a function left on the stack and a type defined
on an earlier line among them. `Cancel` is callable from any goroutine
and ends the line in progress, which is undone like any other; it runs
under the race detector in CI. `Unfinished` is the parser's answer,
asked of the text and of the text with a line break after it: a string
in quotes left open is unfinished as the text stands, and no further
line can close it, since a string in quotes holds no line break.
`Complete` lists the names that
begin with a prefix and, after a dot, the members of what the name
holds; it offers only the keys a program can write after a dot, so
that a key of other text — one a terminal would act on — is not handed
to an editor. `Engine.Lookup` is the value a name holds. Neither runs
anything. The plan named none of the last three; the loop and an
editor's completion need them, and they are the engine's to answer.

*The loop.* `repl.New(session, options)` and `Loop.Run(ctx)`: a
prompt (`> `) and a second (`. `) while a structure is open, the
program evaluated when it closes, and what it left shown on one line.
The commands begin with `/`: `/help`, `/quit`, `/stack [n]` and
`/describe [name]`, and the host's own beside them, or in place of
one. `/describe` shows what the kernel knows of a name —
its signatures, its documentation and examples, escaped as a report
is; the richer descriptions are `lang`'s, and a host that has them
replaces the command. `Show` and `Report` replace how a result and an
error are written. With `Script` the loop writes no prompt and ends at
the first line that fails, with status 1, as a shell's script does;
at a prompt an error is reported and the loop goes on. The status is
otherwise 0, or the status a program asked to exit with. The loop
reads through `Editor`, an interface of one method, which is where the
terminal module goes; without one it reads lines from `In`. It listens
for no signal and has no state outside its value.

Four things were found by using it, and are fixed here.

- *A long structure took time that grew with the square of its
  length.* Whether a program is whole is the parser's to say, and
  saying it reads the program from its start: asked at every line, a
  list of 2,000 lines took 26 seconds to read and one of 8,000 nearly
  seven minutes. Past its first 31 lines the loop now counts brackets,
  a line at a time with the kernel's lexer, and asks the parser when
  they have closed: 8,000 lines of records take about two seconds. The
  count never answers for the parser — a test generates programs and
  requires the parser to refuse every text the count lets by — and it
  is used only while every line is plain, with no backtick, `<` or
  `/*`, which begin the structures that are not brackets. What it costs
  is the moment a mistake inside such a structure is reported.
- *A program left open was read without limit.* With the count, the
  parser was no longer asked while brackets were open, and the parser
  is where the engine's limit on a source's size is met. The loop now
  asks it again each time the program has doubled, which costs no more
  than reading the program twice, and a program that never closes is
  refused before it is twice the limit.
- *A program's own reads lost input.* The loop and a word that reads a
  line (`IO.read-line`) each buffered the one input, and the first to
  read took the other's lines. The loop now reads through a
  `*bufio.Reader` it is given as it is, so a host shares one between
  the engine and the loop.
- *An error in an earlier line's function was drawn on the wrong
  text.* The kernel pairs the position of the word that failed with
  the source that is running; a word in a function's body stands in
  the source that defined the function, so the report drew the current
  line with a mark past its end. The engine now gives such an error
  the text that declared the function (`Engine.sited`): when the word
  is not at its position in the running source, and exactly one
  declared function's source has it there, the report is drawn on that
  one; with none or two it keeps the position, draws no text and says
  why. The test that decides it — is the word at the position — was
  measured first: of the 1,342 errors the spec corpus's refusal rows
  raise through the whole language, 1,213 carry a position, a word and
  a text, and the word is at the position in every one. The kernel's
  pairing is unchanged; `boru`'s own REPL is on these layers now, and
  draws on the declaring line with them. A frame that carried its
  function's source would end it for every host.

*A host word that evaluates on its own engine.* The package comment
said a handler does not call back into the engine that is running it,
and nothing held a host to that. It may now, and the cases are
decided. As a program runs, the source a handler gives its engine runs
inside the run in progress: the kernel counts its steps and its nesting
with that run's, so the limits hold across it and an evaluation that
asks for itself is refused where the nesting limit stands. On a session
it is a line within the line — a transaction of its own, taken back
with the line it is in when that fails, the stack with it, and
`Cancel` ends both. During a static check an engine evaluates nothing.
A check calls a handler only as it loads a module, and one that
evaluated there began a second pass on the check's registry, which
ended the first: the rest of the program was then run where it was to
be checked, a host's own words with it. That evaluation is refused
now, and the check fails with the refusal.

*What it costs.* A session's line costs a snapshot of the registry
beforehand: about 35 microseconds with the pure words installed. The
loop adds 49 KB to a binary that has the engine. `tier2 --repl` is the
example: the tier 2 program with a loop over a session that keeps its
stack, a command of its own, and a script from a pipe, and the guide
has its transcript.

The review of the change found two more, in what the loop makes of a
read. A read that failed part-way through a line gave the loop the part
that had arrived, as a line, and the loop ran it: a program cut short.
Only the end of the input makes a line of what came before it now, and
any other failure ends the loop with status 1. And a loop whose context
ended while it waited for a line, which a host then woke by closing the
input, returned 0, as if the lines had run out: the loop looks at the
context after a read as well as before, and returns 1.

*Known limits, each documented where a host's author reads.* A read
that blocks is not ended by the context: `Run` returns when the line
is read. A line is read whole, whatever its length. A long program
with a template string, an XML literal, a type's arguments or a block
comment in it is put to the parser at every line. The lexer the count
uses is built at every call, which is nearly all of the two seconds
above; a lexer the parser kept would make it a tenth of a second.

**The terminal (the item `term`).** Layer 3 is in, as a module of its
own.

Done for `term`. The terminal is a module, `host/term/go`, whose package
`term` is the editor the loop reads with at a terminal. `term.New` makes
one — its options name the terminal's two ends and the history file —
and the loop reads its lines with it, has it keep what was entered, and
gives it the completion to ask. `term.Interrupts` has the interrupt a
terminal sends for Ctrl-C call a function, which a host makes
`Session.Cancel`; `term.Color` says whether a stream is to have colour,
from `NO_COLOR` and from whether the stream is a terminal that shows
it; `term.IsTerminal` is the answer for a stream of the host's own. The
module links the engine's module, the kernel under it and
`chzyer/readline` at v1.5.1 (ruling 13), and nothing else: a seventh
check of the tier gate holds it to that, as the fifth holds the engine
from the editor.

*What the loop and the engine gained.* The loop's `Editor` stays an
interface of one method. Two more are asked of an editor by its type,
so that a host's own editor can have either: `repl.Recorder`, which is
given each command and each whole program as it was entered, and
`repl.Completer`, which is given `Loop.Complete`. `repl.Options.Color`
has the loop report in colour. The report in colour is the engine's,
`host.ReportColor` and `host.ErrorTextColor`: it is the kernel's
renderer and needs no library, and what it quotes is escaped as the
plain report's is. Whether to use it is decided in the terminal module,
which is where a stream is looked at.

*The example is its own, and not `tier2 --repl`.* `chzyer/readline`
imports the standard library's `net` package, for a remote mode this
module does not use, and the tier gate holds tiers 0 to 3 to no `net`:
with it, a binary built with cgo on is not statically linked. So
`tier2 --repl` stays as it was, and `examples/go/terminal` is tier 2's
REPL with the editor: 124 lines, about 300 KB more than tier2, and
static with cgo off or with the `netgo` tag. The guide says what it
costs.

*What the plan left open, and how it was decided.*

- An editor is made only where there is a terminal at both ends: the
  input is one, and the output, where it is a file, is one. Elsewhere
  `New` answers `ErrNotTerminal`, which is no failure: the host's lines
  are a script then. A command whose output goes to a file writes no
  prompt into it.
- The module builds for every platform. Where the editor has no
  terminal — js/wasm and wasip1/wasm, for which readline does not
  compile — it has the same functions and `New` answers
  `ErrNotTerminal`, so a host needs no build tags of its own.
- The history file is the module's own to read and write, and not
  readline's. It is opened for appending and made with mode 0600, since
  what is typed at a prompt can be a secret (on Windows a file has no
  such mode, and the documents say so); read from its end, the last
  500 lines that can be recalled of its last 1 MiB; and cut in place
  when it holds more than twice the lines kept, or more than is read.
  A line with a control character is not recalled: a recalled line is
  drawn as it is, and the file is one anything can write to. A line
  that begins with a space is not kept (§5, layer 3), nor a blank line,
  nor a line entered twice running. A program of several lines is kept
  a line to a line.
- Ctrl-C at the prompt gives up the line being typed and the program
  it went on with. Ctrl-D on an empty line ends the input.
- Completion puts no space after a name, which can go on with a dot.
- On Windows an editor wants the process's console at both ends, since
  readline reads the console's key events whatever it is given, and
  colour wants a console that has virtual terminal processing on.

*What readline does that the module does not let it.* Six things, each
found by a test or by reading its source, and each worked round in the
module; they are upstream's to fix, and the module's guide lists what
to read again on a new version.

1. Its `Close` races with its own terminal goroutine when no line was
   read — about one run in a hundred under the race detector — and
   leaves a goroutine parked. The module has a close sequence of its
   own, after which nothing of readline's runs.
2. Ctrl-Z sends the stop signal to the process that started this one
   as well, and then waits to be told to go on; where nothing stops the
   process, it waits for good. The key is filtered out.
3. It installs one handler for the window-size signal for the whole
   process, which serves the editor made last and writes the width
   with no lock. The module has none installed, and asks the width as
   each line starts.
4. A terminal that reports no size has it divide by zero when it lists
   candidates. A width of none is taken as 80.
5. After the up arrow its history position stays at the line brought
   back, and the next line kept overwrites that one. The position is
   put back after every line.
6. Its history file is made with mode 0666, and an error from opening
   it is dropped. It is given no file.

*A defect of the session's, found by a hand run.* Tab after `Int`
offered nothing. `Session.Complete` listed the definitions, and a
type's name and the words for a constant are in no definition table. It
lists every name a bare word can be now — the list the kernel's hint
for an undefined word draws on — each once.

*A defect of the module's own, found by reading before it ran.* The
history file was cut through the file it is appended to. On Windows a
file opened for appending may add to the file and may not write in its
place, and Go's `File.Truncate` on it is refused: once a history passed
a thousand lines, or 1 MiB, no editor would have been made on Windows
again. No pull request's CI would have said so, being Linux; the daily
build would have, the day after the merge, since it runs every module's
tests on Windows. The cut is the platform's now — through the file on
Unix, by name on Windows — and the tests that cut a file are the ones
the daily build runs there. Two more were found on the way: the Windows
file asked a file for its descriptor outright, which the Unix file
takes care not to, and the two share one function now; and two tests
took the mode of a file they made from the process's mask, and failed
under `umask 077`.

*How it is tested.* The tests drive an editor through a
pseudo-terminal, on Linux: keys are written to the terminal's other
end, and what the editor draws is read from it. One runs the loop with
the editor in the test process, and the example's test runs the
example's `run` so; each sends itself the interrupt. Another runs the
test binary again as a host whose controlling terminal the
pseudo-terminal is, so that Ctrl-C is the terminal's own signal.
Between them they show the item's four: a program over several lines;
the history, brought back with the up arrow, and from its file by an
editor made later; a command completed with Tab, the names being the
loop's own tests'; and Ctrl-C ending a line that would not end, with
the prompt back and the session going on. The example was run by hand
as well, through a terminal, for the guide's transcript: a history
across two runs of the program, a name and a type completed, a real
Ctrl-C. The module's tests pass thirty times running under the race
detector, which is how the close race was found.

A pull request's CI is Linux, and the editor's tests are Linux's: a
pseudo-terminal is where they drive it. The daily build runs every
module's tests on macOS and on Windows runners, and of this module's
those are the ones that need no terminal: the history file — made,
read, cut and added to — and what the package answers for a file. The
editor at a Windows console is run by no test: it is compiled for every
Windows target, vetted and linted. The daily build was run on the
item's branch before it merged, as its workflow asks of terminal code.

*Known limits, each documented where a host's author reads.* A read
that `Close` ended is left at the terminal and takes what is typed
next, so an editor is closed when its loop is done, and not to
interrupt it. Keys typed ahead and unread at `Close` leave readline's
two goroutines parked. A terminal resized while a line is typed is
drawn for at its old width until the line is entered. Ctrl-Z at the
prompt does nothing. Ctrl-C with a list of candidates or a search open
leaves that first. Home and End work on terminals that send the short
sequences, and Ctrl-A and Ctrl-E on all. At a continuation prompt a
line that begins with a slash is completed as a command.

**`boru`'s own REPL (the second slice of `boru-on-host`).** The REPL of
the `boru` command (`cmd/go/internal/repl`) is a client of the three
layers, and holds only what is the command's own. Its engine is built by
`host.New` from the language's pieces — `lang.Sets()`, `lang.Grant` of
the policy it was started with, `lang.Modules` — and a grant of its own
after the language's: the process's environment and terminal probe,
which, given after the policy, are under it. It has one session, whose
line is a transaction; the loop of `host/go/repl`, with its
meta-commands as the loop's commands and a report of its own; and, at a
terminal, the editor of `host/term`. The package's own loop, its count
of open brackets, its history and its use of `chzyer/readline` are
gone: the command links the library through `host/term` and no longer
names it.

*What the command keeps.* The banner, the prompts (`>> ` and `.. `),
the meta-commands and what they print, and three rules the loop has
not, in an editor of the command's own between the loop and the
reader: the words `exit` and `quit` leave; an empty line says nothing,
paused or not; and while the service is paused a line is refused and an
open program dropped. A report is headed `parse error:` when the text
it is drawn on does not parse and `error:` otherwise, and is written
where results are. A line's values are shown as the loop shows them, on
one line with a space between, which is how the REPL showed them: the
plan had it print through `host.Print`, a value to a line, and what
that was for — a string shown with the characters a terminal would act
on escaped (NUR531) — is the value's own print in both. The static
check is off, as it was: a line is run, not checked first.

*What the loop gained.* `repl.Lines(in, out)` — the reader the loop
made for itself when it was given no editor — is exported. The
command's editor wraps it for a pipe and the terminal's editor at a
terminal, and the engine is given the same buffered reader, so that a
line that reads the input and the loop that reads the lines take turns
at one stream.

*What changed for the person at the prompt.* Each was decided here, and
each has a test.

- A line that fails leaves nothing behind: a definition it made before
  it failed is taken back, where it stayed.
- A line has the process's environment, under the policy; `IO.env`
  answered `None` for every name. A line that reads the input reads the
  session's — the lines after it — where the old loop had taken the
  input for itself.
- `boru repl`, `boru` with no source and `boru serve repl` take the
  permission flags, and `BORU_POLICY_FILE` and `BORU_POLICY` when none
  is given: the lines run under the policy a script's run is under. A
  policy that cannot be loaded ends the command with status 1 before
  the banner. The three give the session the command's error stream,
  for what a line writes there and for the kernel's warnings.
- Ctrl-C ends the line that is running, and the session goes on. At
  the prompt it gives up the line being typed, where it ended the
  session; Ctrl-D, `exit`, `quit` and a new `/quit` leave. Stopping the
  service ends a line that is running, which is reported as cancelled.
- An error in a function's body is drawn on the line that declared the
  function, not on the line that called it (above, the declaring
  source).
- Tab completes a meta-command and a name. A line that names no
  meta-command is answered by the loop (`no command /x: /help lists
  them`). A read that fails is reported, and ends the session.
- The history file is its owner's alone to read, and is written at a
  terminal only: the old loop wrote a pipe's lines to it, in a file
  made with the library's mode. A history file that cannot be opened
  costs a line of notice and not the session.
- A module that does not parse, imported at the prompt, is headed
  `parse error:` as a line that does not parse is; it was headed
  `error:`.

*How it is tested.* The item's acceptance is that the existing REPL
tests pass against the new loop. Of the package's 79 tests, 74 are
kept. Three of them assert something else, each with its reason beside
it: Ctrl-C at the main prompt, the failed line's definition, and the
text for a meta-command that is not one. Five went with what they
tested — the helper that counted brackets, the two of an adapter for
the library's reader, the failure of the library's constructor, and a
seam for the default registry — and what they stood for is tested in
the layers, or by a test that took their place. Twenty-two are new,
and four more in the packages of the other two commands: the input
shared with a line, the environment, the policy on each of the three
commands by flag and by the environment, the error stream, what is
recorded and what is completed, a failed read, a line ended by the
service's stop, and two that drive the REPL at a pseudo-terminal —
the editing keys, Tab, the second prompt, a report in colour, the
interrupt a terminal sends for Ctrl-C, which the test sends itself, on
a line that would not end, Ctrl-C at the prompt, Ctrl-D, and the
history file's content and mode. The package's suite covers every
statement of it. Seventy-five alterations of what the slice wrote —
the options the engine is given, the order of the two grants, the
editor's rules, the records, the commands, the reports, the flags of
the three commands — each failed a test; six did after a test was
added or the code removed, two of them being code with no effect (a
summary line the meta-commands' own `/help` never shows, and a guard
for an error with no text). Old and new were run side by side on the
same input from a pipe, and differ only as listed above.

*Known limits.* The REPL's reports go where its results go, from a
pipe too; the loop takes an error stream of its own for them
(`Options.Err`), which the command does not give. `boru` with no source
reads `-r` and the permission flags, and the run's other options —
`-s`, `-options`, `-color`, `-check` — do nothing for the REPL, as
before. The terminal's limits are the module's, above.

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
  (§3.7).

### 6.2 No program ends the process

- NUR528 (done): evaluation that nests is counted where it is entered
  — a nested run, a sealed literal region, an argument group, a group's
  re-run at its close — against two limits a host can set: the Go stack
  the four are estimated to hold, and the number of runs in progress (10,000, the depth the
  parser and the bridge already use). The entry past either is refused
  with `evaluation_limit`, as one error (`core/go/evalstack.go`). This
  plan first put the count at `runPooledParts` alone. Two measurements
  moved it: a literal and a group nest on the Go stack as a body does,
  and the larger cost of a nested body is its engine — a function that
  called itself through a `=>` callback ran the process out of memory
  with its stack a fraction full. The fourth was found after, with the
  tape's ceiling raised: at a group's close the frame of a call that
  completes there is closed from inside that close, so a function whose
  body is a usurped call completing at its frame's end nested one Go
  call a call, and ran to the end of the Go stack. The re-run is charged
  as the others are (`rerunStackCost`); under the default ceiling the
  tape is exhausted first.
- NUR527 (done): a store written into itself, or into a store it holds,
  is refused with `store_cycle` and nothing is written — the write whose
  copy-on-write climb never returned (ruling 4). The refusal is of that
  write alone, and it reads layers: the context reached as another layer
  than the one written is still written, holds itself from then on and
  loses its later writes. That is NUR539, found here and left for a
  ruling with NUR526, whose root it shares.
- NUR498 (done): a type parameter's bound that comes back to the
  parameter is refused where it is declared, with `bound_cycle`, before
  anything is attached (ruling 4). Two shapes. A bound that reaches the
  parameter with nothing in between — the parameter itself, a union with
  it, a complement of it, a named type that is one of these, another
  parameter bounded by one — is a question with no end, and the kernel
  overflowed its stack where the bound was asked. A bound that is a type
  under the parameter — a newtype of it — made the parameter its own
  ancestor, and the walk up never returned. A container, a record, a
  class or a function shape in between ends the reach, so
  `(T extends [:T])` is asked as it was (`core/go/generics.go`).
- NUR536 and NUR537 (done), found by probing around the first: the two
  levels that hold a registry of their own, a megabyte and more, so that
  the count of runs was gigabytes from stopping either. Each has a bound
  of its own now, kept on the count's stack and stated by the language
  layer (`core/go/nesting_levels.go`). A sandbox is counted while its
  program runs, and the one past the policy's `limits.maxSubEngineDepth`
  — the smallest on the way down, 8 where a policy sets none — is
  refused with `evaluation_limit`: the limit was declared, composed and
  shown, and read nowhere. A file whose import is still in progress is
  refused where it is met again, with `import_cycle` and the files round
  the cycle, and a chain of imports that is no cycle at the hundredth
  (`native.MaxImportDepth`, a constant: no host has asked to move it).
- Found with them, and fixed with them: `await` gave every branch a
  count that started at nothing, so a function that called itself from
  inside a branch was bounded by nothing at all — 3.7 GB at twenty
  thousand levels, and still going. A branch its maker waits for counts
  on from where the maker stands (`Registry.ForkNested`), the imports
  and sandboxes in progress with it — for as long as the maker waits: a
  branch `await` goes on without (modes `'first` and `'any`) is let go
  of (`Registry.ReleaseNested`) and counts from nothing, or it would go
  on counting an import that is over and be refused the file as a
  cycle. A timer's body, which runs when the call that set it is over,
  still starts from nothing. How many branches are alive side by side is
  not bounded: that is breadth, and the count is of depth.
- NUR535 (done), of the same item: a value nested very deep, or one
  that holds itself, ends the process in the Go functions that walk it.
  Nothing bounds a value where it is built — a loop wraps one a level
  deeper at every turn, a flexible container is written into itself — so
  it is bounded where it is WALKED: a walk counts the containers it is
  inside and refuses the value past `core.MaxValueDepth`, ten thousand,
  the parser's bound on source and the bridge's on Go data
  (`core/go/value_depth.go`). A refused walk stops whole — one marker
  per refused value would walk a value that holds itself twice for
  2^10000 steps — and the answer has two forms, by who reads it. A WORD
  raises `evaluation_limit`: `print`, `canon`, an interpolation, `deq`,
  `cmp`, `make`. Where a text is only shown — the result a tool prints,
  a value quoted in an error message, a log line — it is one marker for
  the whole value. The marker is never an identity: a cache or an
  intern name keyed by canon goes without the key instead. A walk to the
  bound holds up to 16 MB of Go stack, inside the ceiling of a 64-bit
  platform (1 GB) and of a 32-bit one (250 MB). In three steps: the
  kernel's walkers a value is handed to as data — the renderers and the
  printer of Go payloads, the equalities, the total order, the flex and
  node copiers, `ToNative`, the type test (done); the unifier, which
  walks a value and a type, and the words whose answer is a unification
  — `unify`, `is`, `tand`, `case`, a typed `def`, `make`'s field checks
  (done); and the walkers of the layers above the kernel, with the words
  and the unifier's sites that still answer over a refused walk —
  dispatch, a declared return, a typed container's write — and a test
  that runs every word over such a value in a child process (done). Two
  questions it left are records of their own: whether a flexible
  container may take a write of itself, which a store may not (NUR552,
  the maintainer's to rule), and the tests refused at the bound where
  what they read settles the answer (NUR553; each fails closed).
- The bridge refuses cyclic Go data instead of recursing (done, with
  the `bridge` item).
- A fault's attribution (done), which the survival lane's first runs
  found: a fault raised deep in a recursion names each loop, callback and
  word it leaves, and written as an error wrapping an error with its text,
  each level copied the text of every level inside it. A fault under
  16,000 nested `each` loops took 3.9 GB, and one under 32,000 ended the
  process. The levels are one error now (`core.Attribute`), which names
  the outermost 63 and elides the rest, as a unification's failure path
  does.
- A break or a continue raised deep in a recursion (done), which the
  lane's first runs found too. A signal raised under argument groups
  nested deep abandons them one at a time, and each abandon unwound from
  its group to the end of the tape; a loop left by a signal at every
  level of a recursion through it looked for its mark from the start of
  the tape. Each cost the square of the depth — four programs the lane
  wrote ran for a minute or more, or did not finish — and each is linear
  now: an abandon unwinds its group alone, and the mark is found back
  from the loop's move. A third cost was found on 2026-12-26, by
  running the lane again from earlier days' seeds: a signal that a loop
  takes inside an argument group. The group's loop found the group's
  end by counting from the group's open, and read its paren depth back
  from there after the resolution — two passes over the whole group for
  every signal, and a function that calls itself from inside one group
  keeps every level of the recursion in it. A loop going round on
  `continue` at the foot of 30,000 levels took 20 seconds over 1.2
  million steps and had not reached its limit of two million after 100;
  it reaches it in 1.3 seconds. The loop reads forward from the signal
  to the loop that takes it, and gives up the parens the signal left
  (`loopInGroup`).
- NUR571 (done), found the same way: a run ends where its tape runs
  out. An edit past the tape's ceiling is dropped, and the run is
  to end with `tape_exhausted` before it takes another step. The main
  loop and a sealed region's loop asked; the other three loops that
  step tokens — an argument group's, the steps after a call that
  completes at the end of the input, and a group's re-run at its close
  — stepped on over a tape that had lost an edit. A function that ran
  the tape out from inside a group answered `tape_exhausted` only once
  every level had unwound, the words after the lost call run on the
  way: 3.9 seconds under a ceiling of 147,000 cells, 28 under one of
  397,000 and 201 under the lane's 1,071,000, where the lane calls a
  minute a hang. Every loop asks now (`Engine.tapeSpent`): the same
  program ends in 0.28, 0.55 and 1.5 seconds, and the report stands
  where the tape ran out.
- NUR563 (done), found by a race test written for `praxis`' tenth
  slice: a program's forks — an `await` branch, a timer's body, a
  server's handler for a connection — share their maker's capability
  store, the engine reads the store at every word step (the policy
  gate), and words write it while the program runs. `IO.mount` and
  `IO.unmount` replace the file access; a first fetch with TLS options
  caches its transport; a holder made on first use — the in-memory file
  system, the test runner's records, the log's sinks — is stored by the
  first word to find its slot empty. The store was a plain Go map, so a
  fork that mounted while another stepped ended the process with
  `concurrent map read and map write`, which no `recover` catches; an
  eleven-line program did it on every run. The store copies on write
  now (`core/go/capability.go`): a writer takes a lock, changes a copy
  and publishes it whole, and a reader loads the map published last and
  takes no lock. The kernel's step-loop benchmark moved by 1.5% or less,
  inside the machine's noise. A holder made on first use is made with
  `core.CapOrStore`, which tests the slot and fills it in one step, so
  forks that ask at once share one holder, where each could have
  written into one of its own that the store then dropped. The two
  values those words change in place have locks of their own: the mount
  stack, under which a mount or an unmount is one step, and the
  transport cache. A fork still sees its maker's writes and its maker
  its own: a mount in one fork is a mount for its siblings too, as it
  was.
- A **survival lane** in the daily fuzz (done): generators aimed at
  what the known cases share — a recursion through one to three words
  that run a body, a type whose `behave` slots run an operation that runs
  a slot again, a value nested past the bound — with each program run in
  a child process, so that a death is one finding and the run goes on
  (`TestSurvival`). A crash, a kill by the system, memory past a child's
  ceiling, a hang or an internal error is a finding, filed as the
  property fuzzers' are. A PR runs 40 programs, and the daily build
  1,000 from that day's seeds. The cases above were found by reading
  and probing, and the last two by the lane's first runs; none by the
  property fuzzers.

  A child holds 4 GiB at most: it watches its own memory, and past the
  ceiling it names the program it is running and ends itself, which is
  the finding. The children ran under no limit until 2026-12-26, and
  from 2026-12-10 the daily build's lane reported nothing: sixteen runs
  in a row ended with the runner shut down under the job, four to ten
  minutes in, the lane's output still in a file. The generator wrote
  programs whose text doubles at every level (§6.3) — three of one
  day's thousand, each holding 10 GB within seventeen seconds — and
  two children share a runner of 16 GB. The script echoes each run's
  progress as it comes now, so a run that dies shows how far it had
  come. And the generator's template wrap drops its text where it
  handed it up a level: that shape asks for memory by a word's own
  definition, which nothing bounds (§6.3), so the lane leaves it out
  until something does. The lane was then run again from the seeds of
  the days it had reported nothing, which is how the last cost above
  and NUR571 were found.

### 6.3 Bounds a host can set

- **Steps for the run** (NUR529): the scopes stay; one count for the
  whole run is charged beside them and nothing restarts it. Unset by
  default, so existing programs are unaffected. Done in the Go kernel
  (`budget`): `Registry.SetRunStepLimit` (`core/go/run_meter.go`),
  `Options.Run.Steps` in `lang`, `--options run:steps:N` on the command
  line. The count is the nesting count's, so a registry nested in the run
  and a goroutine the run forks charge it, and a trap cannot go on past
  it. The host's check pass has a budget of its own and charges nothing
  to it; a check the program starts (`Vm.check`) is the program's work,
  and is charged. The corpus states the count in all three lanes:
  `runsteps N <program>` (`core/spec/steps.tsv`) runs a program on a run
  bounded at N steps, and core/go, core/ts (`Registry.setRunStepLimit`)
  and the Lean model (`Defs.withRunSteps`) agree on every row.
- **Depth**: the guard of §6.2. In the kernel it is
  `Registry.SetRunDepthLimit` and `SetEvalStackLimit`; with the budget it
  became an option, `Options.Run.Depth` and `Options.Run.Stack`
  (`--options run:depth:N`, `run:stack:N`).
- **Deadline and cancel**: `RunContext`. Done in the step loop
  (`cancel`, slice 1): `Engine.RunContext` in the kernel and `RunContext`
  in `lang` run a program under a `context.Context`. The run's meter —
  the count above, which a context alone also starts, with no limit —
  looks at the context every 1,024 steps, a mask and a branch on the
  count the loop already keeps; on the step benchmark the cost is below
  what the benchmark can measure. A registry nested in the run and a
  goroutine the run forks charge the same meter, so they stop with it. A
  cancelled run ends within a millisecond with `cancelled`, whose
  `Unwrap` reaches `context.Canceled` or `context.DeadlineExceeded`, and
  the cause a `context.WithCancelCause` gave. The stop is sticky: a trap
  that catches it is refused at its next step, a run whose context is
  done before it starts takes none, and a run looks at the context once
  more as it returns, so one that ends among its last few steps, or in a
  word's wait, still ends it. This is also the only *time*
  bound — steps are not seconds (2.5 million a second here). Done in
  the waits that take no step too (slice 2): `sleep`, a mailbox's
  receive and its backpressure (`Process.PopFrontContext`,
  `SendContext`), a terminal's next event and an app waiting for its
  next message end with the context, through `Registry.RunContext`,
  and stop the run through `Registry.RunCancelled`; a fork's work that
  starts after the end — a timer's callback, an interval's tick — looks
  before its first step, and an interval stops ticking. Done in the
  network's waits too (slice 3): `fetch` is made under the context, and
  a socket's dial and TLS handshake take it; an accept, a receive and a
  send, which cannot, are interrupted by a deadline in the past
  (`Registry.OnRunEnd`); a codec `call` closes its Endpoint, whose
  exchange the end left half done; and a server the run started —
  `serve-raw`, a codec service, `Tui.serve` waiting for its first
  viewer — closes when the context ends, its connections with it. Done
  in the two mini-languages a program can loop in for ever
  (`pure-query`, part 1), whose work is one step of the run: `mini jq`
  runs its filter under the context — gojq looks at it before each
  instruction, and at nothing under a context that cannot end — and
  `mini bf` looks at it every 65,536 steps, whatever step budget the
  program gave it. The looks make a filter's own work about a third
  slower under a context that can end, and a bf program's about a
  twentieth. A read of the program's input (`IO.read-line`) is not
  woken: it waits for its line, or for the input to end. The input is
  the kernel's `Registry.Input`, so a host that must end that wait
  gives a reader it can end (§4.2: no stream the host did not pass);
  `lang`, which reads the process's standard input, gains the setting
  with the `host` item.
- **Source size** and **nesting**: a byte limit before parsing, and the
  nesting limit applied while lexing rather than after 5 s of work.
- **Diagnostics**: a source excerpt is capped per line and in total, and
  escaped.
- **Memory** has no bound of its own. The tape's ceiling and the depth
  guard stop a recursion, but what a level holds depends on what it
  runs: a recursion through `each` and a lambda holds 800 MB when the
  default tape stops it, eight times as much as one through a quotation.
  And a program can ask for memory the square of a depth by a word's own
  definition: `flex` at every level of a recursion copies every level
  beneath it, 4.4 GB at 4,000 levels (the survival lane's first runs).
  Text doubles too: a template that renders a list holding the text of
  the level inside it quotes that text, and each level's quoting
  escapes the escapes of the level before — 534 bytes at 10 levels,
  524,330 at 20 and 33,554,486 at 26, so a gigabyte at 31, which no
  bound above stops. A host that must bound memory runs boru in a
  process of its own under the system's limit, where running past it
  ends that process alone.

### 6.4 Output

NUR531 in full: `canon` escapes every character the parser refuses; the
value print quotes as `canon` does; the JSON print writes JSON; error
excerpts escape control bytes.

### 6.5 Library manners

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

### 6.6 A policy holds wherever the program's code runs

NUR572 (done), found while `boru-on-host` was designed: the language
builds more registries than the program's own, and code of the
program's runs on four kinds of them — a module body's, the home of a
native module written in boru (`boru:cli`, `boru:sift`,
`boru:vault-tui`, `boru:test`, `boru:repl`), the one `Debug.disasm`
compiles its body on, and the one `boru:test` replays a failing
generator on. A host's promise that a program is refused something is
kept only if every one of them holds the program's policy and reaches
what the program reaches.

- One builder makes them all: `loader.Host.Body(parent)`, the kernel's
  `Modules.NewBody`, which `lang` now gives the three modules as well
  (`moduleBody`). The scaffold of a module written in boru and
  boru:debug take the importing registry (`bodymod.Host.NewRegistry`,
  `debug.Host.NewRegistry`), and boru:test's replay is built for it.
- The registry holds what its importer holds and no more. The host's
  registry is built before it has a policy, so it comes with a table
  store, formats and a reader over the input of its own; the builder
  removes each one the importer has not, so a capability a policy
  leaves out is left out there too. A table store the importer has
  stays the body's own.
- A module written in boru loads as the language's own code. The
  modules its body imports are its implementation, and the import gate
  admits them while the body loads (`praxis.LibraryLoad`, the bracket
  `bodymod.Host.Loading` runs round the load); the policy is on the
  home throughout, so the word gate, the gate on a module's exports
  and every capability's own gate hold during the load and after it. A
  program allowed to import `boru:repl` need not be allowed
  `boru:net`; what `Repl.serve` does is the program's doing, and is
  refused as `Net.listen` is.
- A home's module asks for the slots a host hands down to a module
  body — the environment, the script's arguments, a terminal, a vault —
  and a home that does not ask has none of them (`Inherit`). The one
  reader over the input is not asked for: a home reads its importer's
  input, so it reads through its importer's reader.
- The clock and the HTTP transport a host installs are the importer's
  too. A host freezes a run's time with the one (`SetClock`) and pins
  TLS, confines what a fetch reaches or stands in for the network with
  the other (`SetHTTPOps`); each sat on the program's registry alone,
  so a module body read the wall clock and fetched over the default
  transport. Every registry the builder makes takes both.

- A sandbox (`boru:vm`) is a registry a program's code runs on too,
  under a policy narrower than the program's, and its host builds it as
  it builds a program's: with file operations, streams, a clock and a
  transport of its own. A sandbox reaches what the program that runs it
  reaches, less what its policy leaves out. The module lends it what
  the registry running the word reaches, in place of what it was built
  with (`loader.Lend`): that registry's file access as it stands,
  wrapped under the sandbox's policy; its streams and the one reader
  over its input; its clock and HTTP transport; its formats; a table
  store only where it has one. So the file operations a host gives a
  program, a mount, a program's in-memory file system (`__sys.fs`) and
  the overlay a check models a module body's writes in are a sandbox's
  files; a sandbox prints where its caller prints, and a line it reads
  is its caller's next line. The environment, the script's arguments,
  the terminal probe and the terminal and vault hosts are not lent: a
  sandbox has of those what its host's builder installs, which in
  `lang` is none. `vm.Host.Sandbox` keeps its signature, so a host
  changes nothing.

A host on `host` has the same builder. It gives praxis's loader the
engine's registry for a module body (`host.BodyBuilder`, as tier 4 of
the examples does), and the loader's `Body` makes that registry its
importer's. The language is such a host since `boru-on-host` (§4.6): a
body's registry is built by the engine that built its importer's, so it
also has the engine's limits and the words its host declared.

---

## 7. The kernel: performance

For a CLI the costs that matter are start-up, the per-command path, and
moving data across the bridge.

- **Dispatch** (the one real defect). Keep the position of the nearest
  open group as groups open and close, so that the resolved view is
  read rather than searched, and bound the forward-argument scans the
  same way. Target: the cost of a call does not depend on the stack
  below it — `echo 1 ;` × 16,000 at under 12 µs a call (from 740) —
  held by a benchmark with a ceiling (done, `dispatch`: 1.7 µs a call,
  1.3× the cost at 1,000 calls). As built, the match reads the top of
  the resolved stack only, as deep as the word's widest signature, and
  the scans for a pending forward are skipped while the tape holds no
  Forward.
- **Start-up** (§2.2 has the breakdown). Three separate costs:
  *registration* — place each signature where it sorts as it arrives,
  instead of sorting the word's list on every append, and make the
  keyword forms of `def` in a finishing step (§3.5); target: `lang.New()`
  under 1 ms from 2.0–4.7 (done, `install`: 0.61–0.77 ms).
  *Package initialisation* — only not linking a package removes its
  share, which is what the tiers do (4.8 ms for `lang` against 1.6 for
  the kernel). *The kernel's own floor* — 1.0 ms of every boru process
  is `apd` building tables it may never use; propose lazy tables
  upstream, and look at core's own 0.5 ms. Target: a tier-0 process
  starts within 1.5 ms of an empty Go program (2.7 today). In part
  (`startup`): core's initialisation takes 0.14 ms (from 0.41) and 321
  allocations (from 5,599), its small integers built on first use and
  each builtin type one allocation; the parser's grammar is a Go
  literal compiled from `grammar.json`, so a process's first parse
  takes 0.38–0.43 ms (from 0.52–0.60); and a tier-0 process starts
  2.2–2.3 ms after an empty Go program — 1.2 with `apd`'s tables built
  on first use, the change proposed upstream, which is what meets the
  target. `test/go/startupgate` holds core's and the parser's
  initialisation to a ceiling of allocations.
- **The bridge.** §4.3. Target: JSON to values within 1.3× of
  `json.Unmarshal` alone; values to JSON within 1.5× of `json.Marshal`
  (done, `host-json`: 0.62 to 0.67× and 0.64 to 0.72×, §4.6; a test
  holds the allocations the times are made of).
- **Parsing** runs at 2 MB/s and allocates some 340 bytes per source
  byte (1.0 MB of source: 564 ms, 337 MB). That is fine for command
  lines and wrong for data, and the answer for data is §4.4 — bind it,
  do not parse it. Parser throughput itself is tabnas's and is not on
  this plan's critical path (ADR-014: upstream first). Since the
  `tabnas` upgrade a small program's parse costs about 34 µs, against
  18 before. tabnas now builds its index of each rule's alternates on
  every parse, a quarter of the parse's CPU; keeping the index on the
  parser instance is a change for upstream.

---

## 8. The modules as Go libraries

| | Today | Change |
|---|---|---|
| Licence | `LICENSE.md` at the root. The `go` command copies a root licence into a nested module's zip only when it is named exactly `LICENSE`; the `core/go` zip has none, so pkg.go.dev will show no documentation and licence scanners will flag every module. | Rename to `LICENSE`; the release check opens each published zip and asserts it is there. |
| Resolution | `replace` lines in every `go.mod` but core's; siblings required at `v0.0.0`. | Kept on main, where a module has to build against the sibling beside it. A release makes the published `go.mod` files as commits of its own, on top of the commit it releases — the sibling `replace` lines dropped, each sibling required at the version the release gives it — and the tags and the `release` branch hold them (§10). |
| Versions | Independent patch bumps from `v0.0.1`. | Kept (ruling 2). Each release's notes carry the table of module versions tagged together, and `lang`'s `go.mod` pins that set, so `go get` of the umbrella brings a consistent one. |
| Go version | `go 1.24.7`, out of support. | `go 1.27.0` (ruling 3). No `toolchain` lines. |
| Documentation | No package comment on `core`, `parser` or `lang`; no `Example` function anywhere; no README in any module directory (pkg.go.dev shows the module's own). | Package comments; a README per published module; `Example` tests for the embedding path at each tier — compiled and run by CI, so they cannot rot. Done for the modules that exist (`lib-docs`): `core`, `parser`, `basic`, `check` and `lang` have a package comment, a README and examples `go test` runs, the command has a README, and the top-level README says how to use the modules from Go. |
| Surface | `core`: 1,058 exported top-level names, 470 methods, 493 fields, one package, no `internal/`†. `basic`: 638, mostly re-exports†. | Not reduced in this plan. `host` is the supported surface; `core` is documented as the kernel, free to change under `v0`. The release workflow prints an API diff (`apidiff`) so a break is seen before the tag. |
| Tests from the module cache | Thirty-four tests, in every module but `check/go`, read what is outside the module zip — the spec corpus beside `core/go`, `parser/go` and `basic/go`, the example apps, a fixture of another module's — or build inside the module's own tree: `go test` of the dependency fails. | Such a test asks for its path through `fromRepo` and is skipped where the repository is not around the module (inside it, a missing path fails). `make test-modcache` runs each module's tests from a module cache: the small modules on every pull request, all of them in the daily build a release waits for. |
| Linkage | tier 1 is dynamic (§2.2). | §3.6. |
| Platforms | kernel tiers build for linux, darwin, windows (amd64, arm64), freebsd, js/wasm and wasip1; nothing builds for 32-bit. | Fix the constants; a CI job cross-compiles the tier examples for the supported list, which the READMEs state. Done for the kernel's modules (`32-bit`): they build for linux/386 and linux/arm, and their tests run as linux/386 binaries in CI (`make test-32bit`). Done (`tiers`): every published library builds, with cgo off, for linux on amd64, arm64, 386 and arm, darwin and windows on amd64 and arm64, freebsd/amd64, js/wasm and wasip1/wasm — but `praxis/sqlite` on wasip1/wasm, `praxis/sdk`'s root package on linux/386 and linux/arm, and `lang`, which requires both, on all three — and each module's README states its list; CI's `tiers` job (`scripts/tiers.sh`) links every tier example for every platform and compiles every package of every library for each one it builds for. |
| Concurrency | stated only in `fork.go`'s comments. | In the package documentation, with the race test that backs it. Done (`lib-docs`): `core` and `lang` say it, and `TestOneRegistryPerGoroutine` and `TestOneInstancePerGoroutine` back it under the race detector — the first in every pull request's race gate, the second in the daily race lane. |
| Import paths | `…/core/go` holds package `core` — unusual for Go, deliberate for a repository with a `ts` beside each `go`. | Kept, and followed by the new modules: `…/pure/go` holds package `pure`, `…/pure/format/go` package `format`. |
| Consuming between releases | on main a module requires its siblings at `v0.0.0`, which nobody tags (§10): `go get` of a module at a commit of main fails where the module requires a sibling, and `go install` refuses the command there for its `replace` lines. | Documented (`RELEASING.md`): consume tags; a commit between two releases is built from a checkout. |

---

## 9. Toolchain and dependencies

**Go.** The supported releases are 1.27 (1.27.4) and 1.26 (1.26.11).
The floor is **1.27** (ruling 3): every `go.mod` says `go 1.27.0`, CI
builds with the newest 1.27 patch release (one job stays on 1.27.0
itself, to keep the directive honest), and 1.28 joins CI when it
ships. On 1.27.4 every module's tests pass today — core, parser, check,
basic, the 13 packages of `lang`, the 41 of `cmd`. Most workflows take
their Go version from `lang/go/go.mod`, so they build with 1.24.7, and
CI's vulnerability step is advisory: what it finds is the standard
library's, as its comment says.

`govulncheck` on built binaries, database of 2026-11-24:

| binary | built with 1.24.7 | built with 1.26.11 or 1.27.4 |
|---|---|---|
| core + parser | 0 reachable | 0 |
| + basic | 5 (`net/mail`, `net/url`) | 0 |
| `lang.New()` | 41 (40 standard library, 1 `x/text`) | **1**: GO-2026-5970, `x/text`, an infinite loop in `unicode/norm` on invalid input; fixed in v0.39.0 (`lang` pins v0.21.0) |
| the `boru` CLI | 43 | 1, the same (it resolves `x/text` v0.30.0); 19 more in `x/crypto` v0.43.0 are required but not reached |

**Dependencies.** 73 of the workspace's 121 modules have newer
versions. In the order the plan takes them:

1. **First, no behaviour risk:** `x/text` → v0.44.0 (the open
   vulnerability; it goes with the toolchain change, whose blocking
   step it would otherwise fail), `x/sys`, `x/term`, `x/crypto`;
   `gojq`, `ojg`, `xpath` (patch releases); `go mod tidy`. Two things
   the pass found: no module requires `x/net` (it is in the graph
   through `x/crypto`, and nothing imports it), and `creack/pty` stays
   in `lang`, because a test of the terminal words imports it — it
   leaves with them when `praxis/go` is cut.
2. **Its own change (done, `tabnas`):** the tabnas family the parser
   stands on — `jsonic` v0.6.2 → v0.7.12, `parser` v0.8.3 → v0.12.22,
   `json` v0.5.2 → v0.5.21 — and the format family with it, each at its
   newest: `ini` v0.5.24, `yaml` v0.5.34, `toml` v0.5.23, `xml`
   v0.7.20, `markdown` v0.7.15, `multisource` v0.7.0 and the rest. It
   was brought forward for two defects in the old pins. Two `ini` parses
   at once ended the process. A 1 KB markdown document took 67 s and
   21 GB; a 23 KB one now takes about 55 ms. The parser corpus and its
   100% coverage were the judge; one grammar option keeps a quote ending
   a word (`Options.Ender`). Throughput:
   - a megabyte source parses at 2.27–2.46 MB/s, against 2.04–2.49
     before;
   - a small program's parse costs about 1.9× (18 µs → 34 µs), because
     tabnas builds its alternate index on every parse (§7);
   - the format kinds parse 11–28% slower and xml 67% slower, toml 35%
     faster.

   One defect stayed upstream, two yaml parses at once racing (NUR556).
   It is fixed there: `yaml` v0.5.35 keeps a parse's state on the parse's
   own context, and boru consumes that release (2026-12-25), so the yaml
   kind joined the concurrency tests of the other kinds.
3. **With their modules:** `modernc.org/sqlite` v1.46.1 → v1.64.0 as
   `praxis/sqlite` is cut (done, `praxis-sqlite`); the voxgig family
   (`aontu` v0.1.6 → v0.76.3, `model`, `udk`, and `struct` v0.1.2 →
   v0.3.1 with `udk`, which alone requires it now), whose version
   distance says API change, as their modules are cut.
4. **After the release, `cmd` only:** the charmbracelet libraries are
   deprecated in favour of `charm.land/*/v2` — a migration, not a bump.

`apd` v3.2.3, the kernel's only dependency, is current.
`chzyer/readline` v1.5.1 (ruling 13) is the newest there is, from 2022.

**Staying current.** There is no Dependabot or Renovate configuration.
Add grouped weekly update PRs, make the vulnerability step blocking
once the toolchain change lands, and run it on a schedule against the
last release as well as main. Blocking means a reachable finding in a
dependency fails the run: its fix is a `go.mod` here. One in the
standard library is listed and does not fail, because its fix is the Go
release a binary is built with; on the newest patch release that list
is empty, and one that stays says the line has gone out of support.

*As built, in two slices.* The vulnerability step has been blocking
since the toolchain change. What was left is the update PRs and the
schedule, and one thing in their way.

**Slice 1 (done): the knowledge graph no longer fails on an update that
cannot change it.** `kg-verify` compared a digest of every `go.mod`,
whole, so any dependency update — a bot's included — failed the check
until someone rebuilt a graph whose one difference was the digest
itself. The graph takes two things from a `go.mod`: the module path, and
the direct requirements on sibling modules (the lines its `depends_on`
edges quote). The digest now covers exactly those, one row per module
(`<go.mod facts: lang/go>`; `kg/README.md`, *Freshness*). Measured:
`x/sys` moved to a newer version in `lang/go` leaves the graph CURRENT
and a rebuild byte-identical; a sibling requirement repinned, or a
module renamed, reports STALE and names the row; a `go` line or a
comment changes nothing.

The pipeline's own targets came back with it. `make -C kg test` had
failed at its first import since a plain run began to resolve a
script's imports against the script's own directory, and the one suite
the corpus does not run — the graph built end to end, too slow for a
shard — was six cases stale, still asking about a module that is gone.
The target runs through `boru test`, that suite is written on
`parser/go`, and both are a CI job (`kg`, `scripts/ci-steps.sh
kg-test`).

Found on the way, and where each stands:

- `boru test` is the one command that reads a file and resolves its
  relative imports against the working directory, and it runs a suite
  without the static check a plain run makes first. Recorded as NUR574
  and not changed here: both in-repo suites and the corpus gate stand
  on that anchor today.
- `make -C utils check` checked each suite with the program it tests
  absent: the import found nothing under `tests/` and the check said
  nothing. Fixed (`--base .`); every suite still passes.
- `CLI.md` said that `run` and `debug` resolved imports against the
  working directory, and that `boru test` checks a suite. Corrected.

**Slice 2 (done): the bot, a tidy check, and the vulnerability gate on a
schedule.**

*The bot* is Dependabot (`.github/dependabot.yml`): a file in the
repository and nothing beside it — no app to install, no token to keep —
and it has the two things asked of it here, groups and a waiting period.
Each decision in that file rests on something measured, or read in the
bot's source:

- **Module directories, never the root.** In the directory that holds
  `go.work` the bot runs `go work sync`, which rewrites every `go.mod`
  to the highest version any module names. It is given the twenty-two
  module directories.
- **Indirect requirements too.** The workspace names 75 third-party
  modules, and each stands at one version wherever it appears — directly
  in one `go.mod`, indirectly in the modules above it. Raised only where
  it is direct, a requirement would leave every module above untidy.
- **In dependency order.** A group is one pull request across all the
  directories. The bot works through them in the order given, each with
  the files it has already changed in the ones before. So the list is in
  dependency order, a module after every module it requires
  (`scripts/updates.sh modules`), and the script writes it (`bot-sync`):
  CI fails while the list and `go.work` disagree, and a test fails for a
  `go.mod` that is neither in `go.work` nor named as an exception.
- **Four groups and a week's wait.** `golang-x`, `tabnas`, `charm` (the
  terminal libraries of `cmd/go`, which move and break together) and the
  rest; a version is proposed once it is seven days old. The GitHub
  Actions the workflows use are a fifth group.
- **Held back, each with its reason beside it in the file:** the voxgig
  family (group 3 above), the parts of `modernc.org/sqlite` that must
  match the version it was built against, and new major lines of the
  terminal libraries (group 4: a migration).
- **Not the npm packages.** The TypeScript packages hold the parser
  family at the line the Go modules have left, and no job builds
  `editors/`: an update there would be merged on no evidence.

*The tidy check* is `go mod tidy -diff` in every module, each on its own
`go.mod` (`scripts/updates.sh tidy-check`; CI's `updates` step; `make
updates-check`). It is what says that an update left a module behind,
and `make tidy` on the update's branch is the fix. All twenty-two
modules are tidy today; the check takes a second with the module cache
warm, and took eight with it empty. For the day it takes longer it names
each module as it reaches it, with how far down the list that is, and
runs under the heartbeat.

*The bot's first pull requests, ahead of time.* What it does was done
here by hand — per directory in the configured order, `go get` for each
requirement, then `go mod tidy` — against the newest release of each
module on 2026-12-26, the week's wait aside:

| group | requirements raised | modules changed |
|---|---|---|
| `golang-x` | 7 | 12 |
| `charm` | 6 | 1 (`cmd/go`) |
| `go-modules` | 7 (4 once `charm` has moved) | 7 |
| `tabnas` | none | — |

Each result is tidy and passes vet over every module, the builds of the
CLI and the playground, the no-copy and purity gates and the graph's
freshness check. All three together change 13 modules, and those
modules' tests pass (105 packages; the corpus is CI's). One test did
not pass at first. The table component in the `charm` group now puts
its cursor at -1 over no rows, and a test of the vault's table screen
expected 0. The screen now gives that answer itself: -1 for no row,
whatever the component's cursor says. A defect beside it is fixed with
it: a table reloaded while empty and then given rows had no row
selected, or marked, until an arrow key was pressed.

*The vulnerability gate on a schedule.* It already blocks every pull
request. A vulnerability is published on its own day, not on one
somebody pushes, so the gate now also runs over main in the daily build,
which a release waits for, and over the last release in a workflow of
its own (`release-watch.yml`): the `release` branch, scanned with
today's gate (`VULN_ROOT`). Its own workflow, because a daily job that
failed while the last release was vulnerable would hold back the very
release that fixes it. Its own advice in its health issue, because the
remedy is a release that carries the fix, not a change to the old one.
Until there is a release it reports that there is nothing to scan. Only
the remote's own answer counts as that: a remote that could not be asked
fails the run, with what git said. A release runs the gate once more,
over the commit it is about to tag, with that day's database (§10). What
the watch scans is the modules the release publishes: the first release
showed that the others do not load on its branch (§10).

*The commit gate ran less than it said.* Found with a shell linter over
this slice's scripts. The gate asked "did the change touch this" with
`echo "$changed" | grep -q`. `grep -q` leaves at its first match; when
the list of changed files is longer than a pipe holds — 64 KB, some
1,900 of this repository's paths — the `echo` is then killed mid-write,
and under `pipefail` that reads as no match. A change of ordinary size
was never affected. `COMMIT_GATE_ALL=1` was: it says it runs every
lane, and it ran six to nine of the twenty modules, not the same ones
from one run to the next, and neither the purity gate nor the graph's
freshness check — and passed. The gate now reads the list from a
here-string. `COMMIT_GATE_PLAN=1` prints the lanes it would run without
running them, and a test holds "every lane" to its word.

Not done here: Dependabot's alerts and its security updates are
repository settings, not files. The acceptance, the bot's first grouped
pull request, follows the merge: the bot reads its file from the
default branch.

**After slice 2: the two tools CI takes from other projects are
pinned.** Two jobs installed a tool by fetching its project's installer
script and running it: the lint tool's from its release tag, elan's from
its project's default branch, both from the raw-content host. On
2026-12-26 that host answered 503 for the step's whole retry window
three times, each time failing a job before anything of the repository
had run; slice 2's own pull request was one of them. Each tool now comes
from its release's own archive, through `scripts/fetch-pinned.sh`: a
file is fetched only if its URL is in `scripts/pinned-checksums.txt`,
and kept only if its sha256 is the one listed there. The lint tool is
also held in a cache keyed by its version, so that most jobs fetch
nothing, and is built from source through the Go proxy when its release
cannot be had (`scripts/install-lint.sh`). elan, pinned at the release
that was newest, was until now whichever release was newest on the day.
The update bot sees neither pin. Raising a version is a change by hand;
one test fails while a version and the list disagree, and another fails
a workflow or a script that fetches a file any other way.

---

## 10. The release

One release (ruling 1), of all fourteen modules, when §11 is done.

1. Dry run of the release workflow (its default).
2. The gate needs the commit to have passed CI on main **and** the
   daily build, so either wait a night after the last merge or dispatch
   the daily on the chosen commit. The vulnerability gate then runs
   over the commit once more, with the day's database.
3. Release: the script makes a commit and a tag for each module in
   dependency order — each at its own next version, which for every
   module is `v0.0.1` — runs the library check (below) on those tags,
   and then pushes the tags, the `release` branch and main in one push.
   main takes the release as history and keeps its own files.
4. The library check runs again, from outside the repository, on what
   GitHub serves. Then the public proxy and the checksum database are
   asked for every module, until they have it, and what they give is
   held to what the tags hold.
5. GitHub release with notes: the table of modules and versions, the Go
   floor, the behaviour changes of rulings 4 and 6.

Nothing in steps 1–5 is done without a go-ahead: tags and the proxy's
copies of them are permanent.

**The release machinery.**

- The module list becomes data — one ordered list — so that the nine
  new modules join by a line each; the per-module version rule is
  unchanged.
- `release-verify.sh` installed only the CLI. It gains a library lane:
  in an empty directory with `GOWORK=off`, `go get` every module at its
  tag, build and run the tier examples, open each module zip for
  `LICENSE`, run `go vet` and `govulncheck`. (Built as the item's
  second slice, below, which says where it departs from this.)
- An API diff against the previous tag is printed into the workflow
  summary. (Built as the item's fourth slice, below.)
- After the push, the public proxy and the checksum database are asked
  for every module. (Not in the plan as ruled: added with the item's
  third slice, below.)

**`release-tools`, the release itself.** Done, as the item's first
slice. A rehearsal of the script as it stood — the real repository, a
scratch remote — showed what the first release would have met. The
script pushed each tag as it made it, so a module that failed late left
the earlier ones tagged for good. And it merged the pins into main: on
that main the tidy check fails at once, because the modules that are
not published still replace their siblings, and the first change across
two modules fails on the dependent module's own `go.mod`, which then
names the released sibling and not the one beside it.

So main keeps its `go.mod` files — siblings at `v0.0.0`, replaced by the
directory beside them — and the pins are the release's own commits: one
a module on top of the commit released, each tagged, the `release`
branch at the last. main takes them by a merge that keeps its own files
(`-s ours`). Every tag is then among main's ancestors, so a later
commit's pseudo-version sorts after the release and the next release
finds the last one in its history; and no file of main changes, so the
merge cannot conflict whatever main has gained.

The release is built whole before any of it is pushed
(`scripts/release.sh`): in a scratch repository that borrows the
checkout's objects, with the `go` command reading this repository's
modules from the tags just made, into a module cache of the run's own —
a version that is never pushed is not left where a later build would
take it for the real one. `scripts/release-verify.sh` installs the CLI
from those tags, as a user does, and only then are the tags, the branch
and main pushed, in one atomic push. A dry run is all of it but that
push. The checkout's files, branches and tags are as they were, and a
suite run for the gate runs in the scratch tree, on the commit
released, with what it leaves there kept out of the release. A run ends
as its release did: a scratch directory that cannot be removed
afterwards is said, and is no failure of a release that was pushed.

The module list is the Makefile's `PUBLISHED_MODULES`, read from the
commit released, and a module's siblings are read from its `go.mod`.
The script refuses a list out of order, a module that requires a
sibling the list does not hold, a module whose path is not its
directory's, and a `go.mod` that would be published with a `replace` or
an `exclude`. A module's version is the patch after its last tag on the
remote; `RELEASE_VERSIONS` — the workflow's `versions` input — names
another, for a minor step or a first `1.0.0`.

`scripts/release-rehearsal.sh` is the release with its push, to a
scratch remote on the machine, then the install from that remote and a
look at what the remote holds. It releases any commit, so CI rehearses
the release of every pull request (the `release-rehearsal` job: 20 s on
four cores with a warm build cache, 47 s with a cold one): a `go.mod`
that cannot be pinned is found by the change that causes it, not on the
day of the release. The look is a second opinion — it reads each tagged
`go.mod` as text, where the release script asks the `go` command — and
finds what an install of the command cannot: a library tagged with a
`replace`, a tag that is not on the release branch, a module tagged
twice or not at all, a tag that is no module's, a main the release
changed. It looks at the tags the release made — the ones the remote
did not have before it — and not at each module's highest: a
pre-release tag of a commit of main's sorts above every release, and
the automated review of the slice showed the look taking one for the
release's.

`basic/go`, `lang/go` and `cmd/go` each had a `publish` target of its
own, a second way to release: it pinned the module on main, left its
`replace` lines in — `go install` refuses a command tagged so — and
pushed its tag at once. They are removed.

The scripts run in tests on a made-up repository of three modules, one
of which requires a module from elsewhere (`test/go/release`): fourteen
tests, and 134 alterations of the three scripts, one at a time, each
failed by a test. The tests release that repository over and over with
the real `go` command and git, which takes longer than every other
package of `test/go` together — 75 s on four cores — so they are a
package, a CI job (`test-release`) and a commit-gate lane of their own:
the gate runs them when a release script or the tests changed, and the
lanes that were there keep their times. The lane runs the tests every
time (`-count=1`), and a test holds it to that: the `go` command's test
cache does not see a file outside a test's own module change, and the
scripts are outside it, so a changed script would be answered by the
result of the old one. And they run the scripts with no heartbeat
(`HEARTBEAT=0`), but for the heartbeat's own test: they read the error
stream to its last byte, and at the default a "still running" line is
there or not by how fast the machine is — the review's other finding.

**`release-tools`, the library check.** Done, as the item's second
slice. The check a release must pass installed the command and nothing
else, and an install of the command does not show what a library's
user meets. A library tagged with a requirement on a sibling version
nobody tagged builds for nobody who requires it; the command installs
all the same, because it requires that sibling at its tag itself. So
`scripts/release-verify.sh` now holds a release to three things, each
from outside the repository — in a directory with no `go.mod` and no
workspace around it but what the check puts there (`GOWORK=off`):

- **The command**, installed by its version and run, as before.
- **Every module.** Fetched at its tag, and there with its `LICENSE`:
  the `go` command gives a module in a subdirectory the repository's,
  by that name alone, and pkg.go.dev shows no documentation for a
  module without one. Then required by a module that has nothing else
  — the library's own `go` line and the one requirement — and every
  package of it built there.
- **The examples.** `examples/go` as the release has it, each directory
  beside it replaced by the published module at the version the release
  gave it: every program built and linked, `go vet` over them, their
  tests. The examples are not published, and they are what a host is
  written after; an example that needs a sibling the release does not
  publish, or a `replace` or an `exclude` of its own, is refused, since
  a host has none of them.

A release is read from the command's tag, not from the `release`
branch: a module's version is its highest tag among the commits that
the command's tag has and the release before it has not. A release
tags every module, so each has one there; a module's tag from an
earlier release, or one made by hand on main since, is not taken for
this release's, and an older release is checked by naming its version.

Where it departs from the lane as planned above:

- **No `go get`.** A module is fetched with `go mod download` and then
  built from a `go.mod` the check writes, so what the consumer requires
  is known text and not what a `go get` made of it.
- **`govulncheck` is a step of the release, not of the check.** The
  check runs twice in a release and once in every pull request's
  rehearsal, where the gate already runs as a job of its own. What a
  release adds is the day: the commit passed the gate when CI ran on
  it, and a vulnerability published since would be tagged for good. So
  the Release workflow runs the gate over the commit about to be
  released, before anything is built (`scripts/ci-steps.sh
  vuln-commit`: the commit's own files written out and scanned as CI
  scans a checkout, each module on its own `go.mod`), in a dry run too.
  The pinned `go.mod` files select the same third-party versions as
  main's, and the release watch scans the `release` branch itself from
  the next day on.
- **The local proxy** is the machine's own download cache, named to the
  `go` command as a file proxy ahead of the public one, and it serves
  the third-party modules. This repository's modules are read from the
  release as built — or from GitHub once it is pushed — by the `go`
  command's own VCS code, with the public proxy and the checksum
  database left out for them: each fetches a version on its first
  request and may not have a tag just pushed. That they answer is the
  third slice's check.

Naming that download cache showed a defect both release scripts had:
its path went into the `GOPROXY` list as written. The list is cut at a
comma or a bar, and a URL's path ends at `?` or `#`, so on a machine
whose module cache sits in a directory with one of them in its name the
rest of the path was asked of the network as a host. The path is
percent-encoded now, and the tests keep their module cache in a
directory named with all of them.

The rehearsal runs the same check from its scratch remote, as the
workflow does from GitHub after a release, and its own look at the
remote now comes first: a tag that is wrong is said in the look's
words, before the `go` command is asked to fetch it. So every pull
request finds a library that does not build from its own tag and an
example that fails on the published modules. The rehearsal of the real
repository — fourteen modules — takes 37 s on four cores with a warm
build cache and 79 s with an empty one. `go vet` shares the build's
cache (`-trimpath`): without it each check compiled every dependency
of the examples again, 23 s a check.

The made-up repository of the tests gained its `examples/go`, and its
module from elsewhere now requires a module nobody can fetch: a
consumer written without the library's `go` line asks for it and
fails, which holds the check to writing that line. 223 alterations of
the scripts — 119 of the first slice's that still apply and 104 new —
are each failed by a test. The tests run with the public proxy
switched off, so a step that would ask a network for a module fails
there instead. The repositories of the tests share the machine's
build cache now, and the package runs in 26 s where it took 75.

**`release-tools`, the public routes.** Done, as the item's third
slice. Most people get a module through the public proxy, and the `go`
command holds what it gets there to the checksum database. The three
checks of the second slice read the repository itself, so a release
could pass them and still reach nobody as it is. `scripts/
release-verify.sh` has a fourth check, asked for with
`RELEASE_PUBLIC=1`, which the Release workflow runs after the push:

- **Every module is asked for**, as somebody asks who has set nothing:
  `go mod download` with the public proxy alone, the checksum database
  on, a module cache that holds nothing and no note of what the
  database said before — and with `GOENV=off`. The `go` command takes
  an empty variable for unset and then reads what `go env -w` wrote.
  So on a machine whose owner has marked this repository private,
  clearing `GOPRIVATE` in the environment is not enough: the `go`
  command would fetch from GitHub, past the proxy and the database,
  and the check would pass having asked neither. For the same reason
  the check takes one proxy and a database, where other than the `go`
  command's own are named: a list of proxies, `direct`, or a database
  that is `off` is refused.
- **Until they have it.** Each of the two fetches a version when it is
  first asked for, so the asking is also what brings the release to
  them; and the proxy may keep a "no such version" for half an hour
  where somebody asked before the tag was there. The check asks again
  every twenty seconds for what it was not given, for thirty-five
  minutes, and then fails with the `go` command's last answer. Each
  wait says why, in a line: what the `go` command was told of the
  first module it did not get. The release stands either way: it is
  pushed.
- **What they give is what the tags hold**, by the `go` command's two
  hashes of a module — of its files and of its `go.mod` — which the
  check takes when it fetches each module from the repository.
  Neither of the two takes other content for a version it has: a
  version that somebody asked for before its tag was moved, or made
  again, is served as it was then, to everybody, for good. The check
  does not wait for that to change. It says so at once — whether the
  proxy still gives the version as it was, or gives it as it is and
  the database refuses it.
- **From GitHub, too, the first three checks read into a module cache
  of the run's own**, as they did for a release on this machine. The
  machine's may hold a version already, from wherever it first came,
  and a check answered from there has read nothing — and it is what
  the tag holds that the public routes are compared with.
- **In the workflow**, the step that checks the release from GitHub
  asks for the public routes, after CI has been started on main: a
  proxy that is late does not leave main untested. The job's time
  limit went from 45 to 75 minutes, to hold the wait. The release's
  own check, before the push, and the rehearsal's never ask: nobody
  else can fetch a release that is on one machine, and the check
  refuses to be asked for one.

None of it can be tried on the real thing. The tags do not exist, and
a version once asked of the public proxy is there for good. The tests
stand in for both with one server on the machine: a module cache's
downloads given out as a proxy, and beneath it the checksum database
`golang.org/x/mod` has for its own tests, which reads a version from
that proxy when it is first asked for it and keeps what it read,
signing with a key made for the run. The made-up release is fetched
into that cache as the proxy would fetch it. A tag is then moved with
git, or a module held back for some askings, and the check runs
against it with the real `go` command. A run's clock is the test's
(`sleep` and `date` stood in), so thirty-five minutes take no time and
end on the second they should — and a script's run in a test has a
ceiling of five minutes by the real clock, so that a wait which is not
held fails its test, and does not sit silent for the package's whole
time. And every test of the release scripts now names a listener of
its own as the proxy of everything that leaves the machine: a test in
which a command reaches for a network fails, and says for what. One
test uses it to see which proxy the check asks when none is named.

What the check gives the `go` command was also tried by hand on the
real proxy, with a public module of somebody else's: it answers as the
stand-in does, both for a version it has and for one that does not
exist.

98 alterations of the scripts and the workflow are each failed by
a test. The package runs in 40 s.

Left for the fourth slice: the API diff. The notes of step 5 are
written by hand.

**`release-tools`, what changed in the API.** Done, as the item's
fourth slice. A release says, for each of its modules, what another
module can import of it against what it could at the release before:
on the Release workflow's page, below the versions, and printed where
a run has no page. A dry run has it too, which is where to read it
before the release is made.

- **With what.** `apidiff`, the Go team's tool
  (`golang.org/x/exp/cmd/apidiff`), at one version that the check
  names. It reads a module's exported names, in the packages that are
  not `internal`, from what the Go release in use writes of a compiled
  package, and lists the changes from one version to another under two
  headings: incompatible — a program built on the version before may
  not build — and compatible.
- **Built for the run**, by a scratch module that requires the tool
  and has nothing else, as the check builds a module it tries. (`go
  install` of a package at a version was not usable: it asks the proxy
  about the module even where the module cache has all of it, and so
  cannot run without a network — which the tests do.) No module of
  this repository requires the tool and no update bot sees its
  version. It is raised by hand, when a new Go line writes what the
  old tool cannot read; the tests run the real tool, and fail then.
- **The release before** is the one the check already reads a
  release's own commits against: the command's highest tag below this
  release, among its commits. A module's version there is its highest
  tag among that release's commits. A module with none is said to be
  new; one the release before was made from and this one is not, to be
  published no more.
- **The release, as built, now stands beside the tags the remote
  has.** To read the release before, the check that runs ahead of the
  push needs it in the scratch repository, which until now held this
  release alone — so that check took every release for a first one.
  `scripts/release.sh` now fetches the remote's tags of the published
  modules, and of the modules the last release was made from. They
  pass through the checkout under a name of the run's own
  (`refs/release-in`), cleared before the fetch and removed when the
  run ends; the checkout's tags and branches are still not touched.
- **A report, and no check.** The plan asked for a diff to be printed,
  and that is what this is: nothing in it stops a release, and no
  version is chosen by it — a module with an incompatible change goes
  out at the version it was given. Where the tool cannot be built, or
  a module cannot be fetched or read at one of its two versions, or
  the tool says what the check cannot count, the report says so, with
  what was said, and the release goes on. A report that could stop a
  release would make the release depend on a tool that reads one Go
  line's files; and the modules are at v0, where a change that breaks
  a build is allowed and a reader of the page is the judge of it.
  (Refusing an incompatible change at an unchanged minor version is a
  rule that could be built on this, once there is a v1.)
- **What it reads** is what the system it runs on builds — Linux, in
  the workflow — and a command's own package like any other.
- **In the workflow** the tool's modules come from the Go proxy, held
  to the checksum database, in the job that can push: as the
  vulnerability scanner's do, but at a version that is named.
- **By hand**, for a release that is out: `RELEASE_API_REPORT=<file>
  scripts/release-verify.sh vX.Y.Z` writes the same report after what
  the file holds. The rehearsal's second check asks for none.

The tests run the real tool on the made-up repository through three
releases: a name removed, a constant given another value, a field
removed, a name and a package added, an `internal` package changed
(and not reported), a module added, and then a release that changes no
API and no longer publishes a module. A stand-in for the tool covers
what the real one does not do on demand: a version that cannot be
fetched, a module it cannot read, a comparison that fails or says what
cannot be counted, and a tool that cannot be built. Two more cover the
release's side: names left under `refs/release-in` by a run that was
killed, and a lower version of the command on a line of history the
release is not made of. The tests fetch the tool's own modules, about
4 MB, where the machine's module cache does not have them: the one
thing in the package that comes from a network, and by the test
process, not by a script under test — every script's run still names
the listener that fails a test which reaches it.

It was tried on the real repository, too: three releases of the tree
to a scratch remote on one machine. The tool read all fourteen modules
at both versions; a release took 44 s where a first one, which
compares nothing, took 20 s. An exported function removed from the
kernel and a constant given another value were listed as incompatible,
a function added as compatible, and the thirteen other modules as
unchanged. A rehearsal in a checkout that held those releases' tags
was of the fourth, and listed what that one would change.

170 alterations of the scripts and the workflow are each failed by a
test. The package runs in 60 s.

The item's four slices are done. The notes of step 5 are written by
hand.

**After the item: a switch is 1 or 0.** The release script read
`DRY_RUN` as "1, or not", so `DRY_RUN=true make release` ran the suite
and then pushed the release. It now refuses a `DRY_RUN` or a
`RELEASE_GATED` that is neither `1` nor `0` — and an empty `DRY_RUN`
with them, which is what `DRY_RUN=$dry` gives where nothing set `dry` —
and a `RELEASE_REMOTE` that is set and empty, which was origin. Each is
refused before the remote is read. `scripts/scheduled-issues.sh`, whose
`DRY_RUN` stands before every write to the tracker, refuses the same.
17 alterations of the two checks are each failed by a test.

**And the commit released is main's head.** The push is made with the
workflow's token, which GitHub gives no permission to add or change a
workflow file; what it documents is that such a file needs none where
the same file is on another branch. A release changes no workflow
file, but its branch and its tags hold those of the commit released:
main's, until main changes one. A dry run pushes nothing, and so
cannot say what GitHub does with a commit whose workflow files are no
longer main's. Step 2 is therefore done on main's head, and that
commit is the one released (RELEASING.md, *Cutting a release*).

**The release: fourteen modules, each at `v0.0.1`** (2027-01-02, on the
go-ahead). From main's head, `79b3b6f`, which the daily build and a dry
run of the workflow had passed the evening before. The workflow passed
every step. GitHub took the push whole — the fourteen tags, the
`release` branch, and the merge back into main, whose files it leaves
as they were — so the refusal of the paragraph above is not met where
the commit released is main's head; what GitHub does with a commit
whose workflow files are no longer main's is still unseen. After the
push the check passed again on what GitHub serves, the public proxy and
the checksum database gave each of the fourteen as its tag holds it,
and CI passed on main's new head. And from a machine that had none of
it: `go install …/cmd/go/boru@v0.0.1` builds a `boru` that says
`boru 0.0.1`, and a program of one file on `host/go` — an engine, a
word of its own, and a line that calls it — builds on the modules as
the proxy gives them, and runs.

The release showed three things.

- *The watch could not scan it.* The release watch (§9) had been run
  over main, and never over a release. On the `release` branch a module
  that is published has its siblings at the release's versions and no
  `replace`. One that is not — the examples, the tests, the playground:
  six of the twenty — keeps main's `go.mod`: it requires its siblings
  at `v0.0.0` and replaces each with the directory beside it, whose
  `go.mod` now requires the others at `v0.0.1`. Such a module does not
  load there on its own `go.mod` (`go: updates to go.mod needed`), so
  its scan does not run, and a scan that does not run fails the gate.
  The first watch of the release failed, with the fourteen published
  modules clean. The watch answers for what somebody has installed, so
  it now scans the modules the checkout publishes, by the checkout's
  own `PUBLISHED_MODULES`, and refuses a checkout that lists none; the
  daily build scans the others, on main. Run from the fix over the
  `release` branch, it scanned the fourteen and found none that reaches
  a vulnerability. 11 alterations of the step are each failed by its
  test.
- *The documents still waited for it.* The README, the command's
  README, the tutorial, the CLI reference and the guide to building a
  CLI told a reader to build from a clone until the first release was
  tagged. They now say `go install` and `go get`.
- *A tag keeps the README of its day.* `cmd/go/v0.0.1` carries the
  command's README as the commit released had it, which says that
  `go install …@latest` does not work yet. The next release carries the
  one that says it does.

The page of step 5 is made by hand, on the tag `cmd/go/v0.0.1`: the
workflow pushes tags and makes no GitHub release (RELEASING.md, *After
a release*). Its notes are written: the table of modules and versions,
the Go floor, and what rulings 4, 6, 7 and 16 to 18 change for a
program and for a host.

**After the release: a rig's go command starts nothing.** The daily
build of the branch that holds this record failed once, on macOS: a
test of the release tests ended with its directory not empty. Under a
user with no telemetry of the day, the go command starts a child that
outlives it and writes the day's telemetry files under that user's
settings. A rig's user is new, and its home is in the directory the
test removes: a test that ends as its one go command does was removing
a directory something still wrote in. Removing a new home straight
after one go command, eighty times over, failed that way once, and the
home was written back after it seventy-nine times; with the go
command's telemetry off, neither happened in eighty. (Three directories
that earlier runs of these tests had left in a machine's temporary
directory held nothing but those files.) The rig now turns it off for
its user — inside the rig, on a machine that names a directory for its
user's settings too — and a test holds a rig's go command to leaving
that setting and nothing else: 5 alterations of the rig are each failed
by it. No other test gives a go command a home of its own.

**sdkgen** (ruling 14). Until the release, its generated Go CLI is
built against this working tree as the acceptance test of each stage,
and nothing is pushed there. After the release, one pull request:
`Main_go-cli.ts` requires the tagged modules instead of the pinned
`eng/go` pseudo-version and its hand-kept `go.sum` lines; the generated
`go.mod` says `go 1.27.0`; the `main` and `words` fragments are
rewritten on `host`, so the ritual, the REPL (`bufio.Scanner` with
`/help` and `/quit`) and the output formatting become the library's.

The local stage is done, and against more than `replace` lines: a
rehearsal's fourteen tags of this tree, `v0.0.1` each, read by the
build as a module proxy from a directory on the machine. The generated
`go.mod` is then the one the pull request will carry — no `replace` of
a boru module, no workspace over one, no pseudo-version — and the tags
never left the machine.

- **What is generated.** `go.mod` requires `host/go` and `core/go` and
  lists what they require: `check/go`, `parser/go`, apd and three
  tabnas modules. `go.sum` is what `go mod tidy` writes. A build from
  an empty module cache fetches those eight modules and no other. The
  binary is 19.6 MB where it was 20.0 MB, and an evaluation still
  takes about 10 ms from start to exit.
- **The port.** An engine with no options — the kernel's values, and no
  word but the SDK's — and one `Command` for each operation, its query
  the optional first argument. Values go through `host.Print` and
  errors through `host.Report`; the REPL is `host/go/repl` with the
  CLI's own `/help`. The variable a refusal names is read from the
  run's error, which unwraps to the SDK's.
- **What its users see change**, each in sdkgen's upgrade guide. An
  error is the engine's report — code, message, place — where it was
  one line, and in the REPL it goes to the error stream. A value prints
  escaped, and a map's keys sorted. An expression goes on over lines.
  `/stack` and `/describe` are new; the aliases of `/quit` and `/help`
  are gone. The Go floor is 1.27.
- **Checked by sdkgen's own tests.** Its six build-and-run tests of the
  Go CLI pass as they were written, and so does its pull-request
  suite, but for its list of the templates' hashes, which is written
  again for the four files the port changes. Two new tests hold the
  port: one on the requirements and their `go.sum` lines, and one that
  builds with no workspace — which is what refuses a `go` line below
  boru's, where a workspace written by the running Go lets it
  through — and then holds a session of the REPL. Seven alterations of
  the port are each failed by one of the two.
- **What it showed of `host`**, none of it in the way of the release. A
  host that adds to `/help` writes the loop's list of commands again,
  for want of an exported writer of it. There is one form of report,
  the full one, where a command line of one line would take a brief
  one. And an error that names its operation says it twice,
  `list: DemoSDK: list: …`, once the engine has named the word.
- **The pull request** is open, `voxgig/sdkgen#1112`: the port as one
  commit on sdkgen's main. The versions and the `go.sum` lines needed
  no change from the local stage. The rehearsal's modules hash as the
  release's do, so `go mod tidy`, against the public proxy and checksum
  database, writes the lines the generator already held. Run on that
  commit, from an empty module cache and against the public proxy:
  sdkgen's whole pull-request suite, 6,514 tests with none failing, and
  its lane for the Go CLI. Its checks on GitHub passed. They do not
  build a generated Go CLI: the lanes that do run on a push to sdkgen's
  main, and on whatever Go the runner image has, with no toolchain
  pinned — the `go 1.27.0` line needs that Go there, or a toolchain
  download. Merging it is sdkgen's to decide.

A tidy `go.sum` for the new modules names `lib/pq`, `tabnas/debug` and
`tabnas/support`, which the build neither fetches nor links: the `go`
command keeps the sums of what the tests of an imported package need —
apd's for the first, jsonic's for the other two — as it keeps
`basic/go` and `pure/go` for `host`'s. The old `go.sum` named the first
two as well (§2.1).

---

## 11. The work, in order

One pull request per item (ruling 15); an item cut in slices is one
pull request per slice. The first column is the item's task name.

Every kernel behaviour change carries its lanes with it, as the
repository requires: the `core/spec` corpus, the `core/ts` port, the
Lean model where it states the behaviour, the register record it
closes. New modules join the coverage gate (ADR-008), the commit gate,
`go.work`, the release list and the knowledge graph.

**Correct to depend on**

| | Change | Done when |
|---|---|---|
| `licence` | Root `LICENSE` | every module zip built from the tree contains it |
| `go-127` | `go 1.27.0` everywhere; CI on the newest 1.27; the vulnerability step blocking, and `x/text` raised to clear what it finds | CI green; the step fails on a reachable finding in a dependency |
| `deps-1` | Dependency pass 1 (§9) | `govulncheck` on the `boru` binary: 0 reachable |
| `corpus-skip` | Tests that read beyond their module skip outside the repository; the lane that tests each module from a module cache (§8) | `go test` of each module from a module cache passes |
| `bridge` | The Go bridge (NUR532) | the record's table gives lists, maps and numbers, or an error; 200 calls, one key order |
| `no-crash` | The process-ending programs — NUR528, NUR498, NUR527, and NUR535–537, which probing around the first found — and the survival lane. In slices: nested evaluation (NUR528, done); the store (NUR527, done); the bound (NUR498, done); sandboxes, imports and `await` branches (NUR536, NUR537, done); the value walkers (NUR535: the kernel's renderers, equalities, order and copiers, done; the unifier, done; the kernel's other walkers a first audit found, done; the kernel's cycles a sharper audit found, done; the check pass's, and the kernel's closure walks a third audit found, done; the base layer's and the language layer's conversions between a value and Go data, done; the language layer's other walkers, done; the Behaviors outside the kernel that read what a value holds — the Micron family and the Patrun, done; the modules' conversions of a value to the Go data they act on, a sandbox's policy among them, done; the modules' walkers, done; the formatter, done; the words whose answer is an order or an equality, done; the words whose answer is a union, done; a store's key a host hands the kernel, done; the sites where a unification is one test among others — a declared return, a typed container's write, a child class's field, `TypeUtil.merge` — and `is` over a container that holds itself, done; a dispatch's match, done; the engine's probes on the matcher, done; a callback's choice of its signature, done; the sweep of every word over such a value, done); a group's re-run at its close (NUR528's count, done); a fault's attribution, which the lane's first runs found (done); a break or a continue raised deep in a recursion, which they found too (done); forks that write the capability store while the engine reads it, which a race test of `praxis`' tenth slice found (NUR563, done); the lane (done) | each is a boru error; the lane runs daily |
| `lib-docs` | Package comments, module READMEs, `Example` tests, the concurrency paragraph — for the modules that exist (done), and with each new module as it lands | pkg.go.dev would render each module; examples run in CI |

**The kernel**

| | Change | Done when |
|---|---|---|
| `install` | `Registry.Install` and finishing steps (§3.5); each signature placed in order as it arrives (done) | shuffled registration gives identical signature lists or an error; a file module's registry has each signature once; `lang.New()` under 1 ms |
| `budget` | Run-wide step budget; depth as an option (NUR529). In slices: the count in the Go kernel, and the options (done); a corpus notation for the count, and the TypeScript and Lean lanes (done) | the record's last line is `evaluation_limit` when the budget is set |
| `cancel` | `RunContext`: cancel and deadline. In slices: the step loop looks at the context (done); the waits that take no step end with it (done); the network's waits end with it (done) | a cancelled 10-second loop returns within 10 ms; measured cost on the step benchmark under 2% |
| `dispatch` | Dispatch cost independent of stack depth (§7) | the 16,000-call benchmark under its ceiling |
| `escape` | `canon`, print and JSON escaping; capped, escaped diagnostics (NUR531). In slices: a string's control characters in `canon`, the value print and the JSON print (done); the diagnostics, escaped, each text held to 2,000 characters and a source line to a window of 160 columns (done); an atom's, a path's and an Error value's text in `canon` and the value print, and a `canon` spelling that reads back for every atom (done; NUR559 records the values whose `canon` does not read back: a micron, an Error value, a union); the XML and mini literals' (NUR557) | every string reads back from `canon`; no output byte below U+0020 but newline and tab |
| `unfinished` | The parser refuses unclosed structures and marks unfinished input; one error type from `Parse` (NUR530). In slices: the refusals and the mark, with the REPL's continuation prompt (done); one error type from `Parse` (done) | the five rows of the record are refusals carrying the mark |
| `manners` | Library manners (§6.5). In slices: the panic path unwinds as the error path does, and `Parse` contains its own (done; that the facade never exposes the uncontained constructor is `host`'s); the environment switch goes, warnings go to a hook, and a registry's streams are quiet until the host passes its own (done; `lang` keeps the process's streams and prints the warnings, §3.7); `Err` reports every registration error, `InitRootContext` makes the root context once, a seed gives a registry an ID stream of its own for the IDs a program sees (a value's identity stays on the shared stream, which nothing reseeds), and the global type table refuses a registration once a program has run (done) | no environment read, no write to a stream the host did not pass; a session survives a panicking host word; one seed shows a program the same pids, and seeding one registry moves no other's stream |
| `32-bit` | 32-bit build. For the kernel's modules (done): a type's rank, a word's argument count (`x/N`) and a value's size are `int64`, so a program answers the same where an `int` has 32 bits; `pick` and `roll` test their index as the Integer it is, and pure's words an index, a count or a size; a Number's size is exact for an Integer and saturates for a Float past the Integer range; and CI runs their tests as linux/386 binaries and builds them for linux/arm (`make test-32bit`). `lang` waits on a dependency that does not build for 32 bits (`voxgig/struct`'s clamp, which `voxgig/udk` requires for the SDK words); the tier examples joined it with `tiers` (done: tiers 0 to 4 are linked for linux/386 and linux/arm, and their tests run as linux/386 binaries; tier 5 is `lang`, and waits with it) | the tier examples cross-compile for linux/386 and linux/arm |
| `startup` | The start-up floor: core's own initialisation and the parser's first build (done: core's initialisation 0.14 ms from 0.41, the grammar a Go literal, and a gate on both packages' initialisation); lazy tables in `apd` (proposed upstream) | a tier-0 process starts within 1.5 ms of an empty Go program (2.2 with the done part; 1.2 with `apd`'s change too) |

**The split**

| | Change | Done when |
|---|---|---|
| `basic-sets` | `basic` as sets; content types in their own package (done: four sets of words, and the content types the package `basic/go/content` with a set of their own; `test/go/tiergate` holds tiers 0 and 1 static) | a tier-1 binary is static with cgo on |
| `pure` | `pure/go`, cut by slices behind `native` aliases; the five list words on values. The first slice carries the purity gate, the ADR-013 amendment and the purity ADR (ruling 12). In slices: the Boolean and comparison sets, with the gate, the tier-2 program, ADR-017 and the amendment (done); the arithmetic words, their scalar defaults and the Bytes type (done); the Bytes words and the binary frames (done); `raise` with the Error fields, `sort`, `unify` and the function-value words (done); `make` and the structural `unpack`, with the helpers they needed moved into the kernel (done); the type words, `behave` and the Ideals' constructors (done); `inspect` and `canon`, with the return-type inference `describe` shares (done); the flex and XML words, with the write rules of a typed or weak container that the storage words share (done); the storage and accessor words, with what they read over a module namespace (done); the array and map words, with the loop drivers and the array module's table (done); the list, quote and walk words, with four of the five words that reached `voxgig/struct` rewritten on values (done); the macro words, the first set a host opts in to, with the state they keep between calls moved into the kernel (done); the documentation library `help`, with the example results `describe` computes held per registry (done); the module mechanism, with what reaches outside the run — the registry a module body runs on, the loader of the modules a file holds — the host's to give (done); the native-module kit, with seven of the utility modules, each linked only when a host offers it (done); `boru:string-util` and `boru:fmt`, with the source formatter and the last of the five words on values, `pad`, the Unicode normaliser the host's to give (done); `boru:report` and `boru:scry`, the list of modules a program may import the host's to give (done) | §3.8 |
| `pure-format`, `pure-query` | The two effect-free families as modules (done: the formats, `boru:emitlang`, the normaliser, `boru:parselang` and `boru:parse`, whose ABNF reader only a host that offers it links; `boru:minilang`); `aontu`'s include refused unless the run's file access is unrestricted (ruling 17; done, with what remains in NUR560), its kind the language's until aontu takes an include's resolver from its caller | each passes the gate; `lang.New()` unchanged |
| `struct-removal` | `boru:struct-util` removed from boru (ruling 16; done) | no word, error code or test of the module is left; the graph's ids are unchanged |
| `flat-install` | A module's words installed only through `import` (ruling 18; done: the flat install was never built, and the plan no longer describes it) | no host can install a module's table flat into the registry |
| `praxis` | `praxis/go`, cut by slices; the capability implementations and `policy` move with it. In slices: the module, with `policy` and the capability implementations moved whole (done); the machinery of the terminal, the shrinker and the debug server — `tuikit`, `stackform`, `modules/test/shrink` and `debugserve` — moved whole (done); a jsonic include read through the reading run's own file access, a fix the third slice's inventory found (NUR561, done); a rule over paths matched against the clean path, and a file module named by its clean ref (NUR562, done); the capability slots and their accessors, the file system's policy wrapper and not-installed stub, and the refusal adapter, in the root package `praxis` (done); `print` and the source-location words, each a set in a leaf package that imports only the kernel — `output` and `fileinfo` — held static by the tier gate's `withpraxis` program (done); `boru:rand`, the first native module, in the leaf package `modules/rand` on pure's kit, its seed the host's, held static by the same program (done); `boru:time-util` and the elapsed fix, in the leaf package `modules/timeutil`, its clock the host's, held from the root by the tier gate's leaf check — static once its temporal types leave `basic/go/content`, which links `net` (done); `boru:log`, in the leaf package `modules/log`, its clock and its sinks the host's, its homes natives-only, held from the root by the same check (done); `boru:io`, with the file, stream and environment words, in `modules/io`, which reaches the file system, the environment and the terminal through the root's slots and owns the slots of the formats, their extensions and the buffered standard input, its home natives-only (done); the process model's words — processes, services and patrun, which went with them because its type is basic's content package's — in `process`, `spawn` asking the policy through the root (done); fetch, `boru:net` and TLS in `modules/net`, which reaches the network through the root's HTTP access and policy and owns the slots of the client identities and the transports, its home natives-only, the language's API words added through `HostWords` (done); `boru:tui` and `boru:vault` in `modules/tui` and `modules/vault`, their backends the host's in slots the packages own, `lang` adding the slots to those a module body inherits, their homes natives-only, `boru:vault-tui` left in `lang` until the whole-language modules move (done); the loader of the modules a file holds in `loader`, the registry a module body runs on and the slots it inherits the host's (done); `help` and `describe`, with the examples computed for a word defined after startup and the members a value of a type answers, in `describe`, and `referent`, which only reads the bindings, in pure's quote set (done); the scaffold of a module written in boru in `bodymod`, its language the host's, and `boru:cli`, `boru:sift` and `boru:vault-tui` on it in `modules/cli`, `modules/sift` and `modules/vaulttui` — sift's words are pure, but its tests run a body written with basic's words, which a pure module may not require (done); `boru:test` on the scaffold in `modules/test`, the registry its shrinker replays a failing generator on the host's, with `boru:rand`'s words seeded (done); `boru:vm` in `modules/vm`, the registry each sandbox runs on the host's, built under the policy the module gives it, and `boru:repl` on the scaffold in `modules/repl`, its body importing `boru:net` and `boru:vm` (done); `boru:debug` in `modules/debug`, the modules it lists and the registry it disassembles on the host's — the last of the groups §3.6 gives praxis (done) | `lang.New()` unchanged by the signature comparison and the corpus |
| `praxis-sqlite`, `praxis-sdk` | The two heavy families as modules; the SQLite store opened on first use. In slices: the store in `praxis/sqlite/go`, opened on first use, its one connection held, its database closed once nothing holds it, and no database attached to it (done); `boru:query` in `praxis/sqlite/go/query`, with the store's reading of a field type's parent, which its words leaned on, put right (done). Found on the way: a cast's type written into the SQL as the program spelled it, which a check of the store's README found (NUR564, done); goroutine tests that failed when a database closed before their count ended its goroutine during it (done); the SDK words' model read and requests, which went past the run's file and network policy and its context, which `praxis-sdk`'s inventory found (NUR565, done); the entity words, `prepare` and `direct` in `praxis/sdk/go`, a host that leaves it out linking no udk (done); `boru:model` in its package `model`, which links no udk, with the aontu include guard moved to praxis, so `lang` builds no module of its own (done) | a host without them links neither; `lang.New()` unchanged |
| `umbrella` | `lang` as the umbrella over the sets; the module resolver from a list (done: lang defines no set of its own and each set binds its own sugar; the 31 modules are a list behind praxis's policy gate, made on the first import) | `lang/go/native` holds no word of its own |
| `tiers` | Tier examples and a builder's guide ("Building a CLI on boru") (done: `examples/go`, a CLI on each tier, 0 to 5 — each one `main.go` of 118 to 190 lines with its tests at 100%, from 6.1 MB stripped at tier 0 to 29.0 MB at tier 5 — and the guide, `examples/README.md`, whose transcripts are the examples' own output; `test/go/tiergate` builds tiers 0 to 3 static with cgo on; CI's `tiers` job, in three legs of 76 to 89 s each from a cold cache, links every example for every platform, compiles every package of every published library for each platform it builds for, and runs the tests of tiers 0 to 4 as linux/386 binaries; each library's README states its platforms) | built by CI for every supported platform |

**host**

| | Change | Done when |
|---|---|---|
| `host` | `host/go`: engine, options, limits, commands, binds, `Eval(ctx)` (done, §4.6: the module links the kernel and nothing else; the static check runs on a registry of its own; every error is a `*core.BoruError` with a position where the run had one; tiers 0 to 4 of the examples are rewritten on it, and two checks of the tier gate hold the module to the kernel and the examples to the engine) | the tier examples use nothing from `core` but values and types |
| `host-json` | JSON in and out (done, §4.6: `host.FromJSON` and `host.JSONValues`, a reader of the package's own that is strict and places its refusals; `host.ToJSON`, which refuses what JSON cannot say; `host.Print`, which the tier examples now print with; and `host.Flags`, for `--arg`, `--json`, `--file` and `--json-file`, which opens no file itself) | exact integers and key order on a round trip; the targets of §7 |
| `session` | `Session` and `host/repl`. In slices: a rollback that keeps the registry's type table (done, §5.1); the session and the loop (done, §5.1: `host.Session`, whose line is a transaction on the program's registry and the static check's; the package `host/go/repl`, the loop over a reader and a writer; and `tier2 --repl`, the example) | a failed line leaves no definition behind; scripted-session tests |
| `term` | `host/term/go` on `chzyer/readline` (done, §5.1: the module, whose editor the loop reads with at a terminal, with the history file, completion, colour and Ctrl-C; the loop's `Recorder` and `Completer`; a seventh check of the tier gate; and `examples/go/terminal`, since the editor's library links `net` and tier 2 does not) | multi-line entry, history, completion, Ctrl-C returns to the prompt |
| `boru-on-host` | `lang.Boru` and boru's own REPL on `host`; HOWTO corrected. In slices: the language on the engine (done, §4.6: five options the engine had not; `lang.Sets`, `lang.Grant` and `lang.Modules`, from which `lang.New` and a host build the same registries; a module body built by its importer's engine; tier 5 on the engine, checked, with the tier gate holding all six examples); boru's REPL on `host.Session`, the loop and the terminal module (done, §5.1: the lines under the permission flags and the environment's policy on `boru repl`, `boru` with no source and `boru serve repl`; a line a transaction, with the process's environment and the session's input; Ctrl-C for the line that is running; the history its owner's alone; `repl.Lines` exported; the HOWTO's `:check`, `:trace on` and bare `trace` corrected) | the existing REPL tests pass against the new loop (74 of 79 kept, three asserting something else for a stated reason, five gone with the helpers they tested, 22 added) |

**Dependencies and release**

| | Change | Done when |
|---|---|---|
| `tabnas` | tabnas upgrade under the parser, and the format kinds with it (done) | corpus and coverage gate green; throughput not worse |
| `daily-build` | What failed the daily build from 2026-12-10 to 2026-12-25 (fixed). Five tests read Unix into Windows. Two failed every run they were in: a directory compared as the text `/work`, which the host writes `\work` there, and one send expected to wait, which Windows takes whole. Three failed now and then, in four of those runs: a timing of a thousand calls, shorter than the ticks a Windows program's clock moves by; a suite that opened its files under `/tmp` and did not make it, which on Windows is a `\tmp` that some other suite had to have made first; and a server's answer, lost when the server closed over input it had not read, which the system answers with a reset. The survival lane's children hold a ceiling of their own on memory, and the lane run again from those days' seeds found NUR571 and the cost of a signal inside a group (§6.2); the fuzz script echoes its progress, and the real-programs gate names the cases that failed. A macOS job that GitHub gave no runner ends `cancelled` after fifteen minutes with nothing run, in nine of the twenty-one runs from 2026-12-05: such a run's failed jobs are run again by hand (AGENTS.md) | the daily build's run on `main` concludes success |
| `updates` | Update automation; scheduled vulnerability run. In slices: the knowledge graph's freshness digest takes from a `go.mod` what the graph reads, and the pipeline's own targets run in CI (done, §9); the bot's configuration, a tidy check and the scheduled vulnerability runs (done, §9) | first grouped PR opened by the bot |
| `release-tools` | Release machinery (§10). In slices: the release itself — the module list as data, the release built and checked in a scratch repository and pushed whole, main left on its own `go.mod` files, and a rehearsal of it on every pull request (done); the library check — every module fetched at its tag with its `LICENSE` and built by a module that requires it alone, the examples built, vetted and tested on the published modules, the vulnerability gate over the commit on the day (done); the public routes — the public proxy and the checksum database asked for every module after the push, and held to what the tags hold (done); the API diff — what changed in each module's API since the release before, on the workflow's page: a report, which stops nothing (done) | a dry run prints fourteen modules; the library lane passes against a local proxy |
| `release` | Cut the release (done, §10: fourteen modules, each at `v0.0.1`, from main's head on 2027-01-02, on the go-ahead; the release watch scans the modules a release publishes, and the documents say `go install` and `go get`) | on a go-ahead |
| `sdkgen` | sdkgen onto the tags and `host` (§10: the port is built and tested on the released modules, and its pull request is open, `voxgig/sdkgen#1112`; merging it is sdkgen's to decide) | its generated CLI builds with no pseudo-version |

Later: the charm v2 migration in `cmd`.

---

## 12. Risks, and what this leaves out

- **The size of the split.** `native` is 42,000 lines in one package,
  and its words are spread over six new modules. The slices, the
  aliases and the signature comparison are there so that it can stop
  after any slice with the tree releasable.
- **Fourteen modules.** Each has a tag, a CI lane, a coverage floor and
  a place in the knowledge graph. The release list as data and the
  library lane are what keep that cost flat.
- **One release means a long wait.** Nothing is published until the
  last item; sdkgen stays on a pseudo-version of a path that is gone
  meanwhile, and the local build of ruling 14 is the only check that it
  still ports.
- **The parser change is a language change.** Three corpus rows and the
  template rows flip from a value to a refusal; a script that relied on
  a missing bracket being supplied stops parsing.
- **`print` leaves the default tier-2 set** (§3.3). A host must ask for
  it; the guide says so first (done: its first section, with the one set
  to install).
- **The line editor is unmaintained.** `chzyer/readline` last released
  in 2022. It is confined to one module behind an interface.
- **Three lanes per kernel change.** Go, TypeScript and Lean must agree
  on `budget`, `escape` and `unfinished`. That is where the schedule
  will stretch.
- **A second step count** must not slow the loop; `cancel` and `budget`
  share one counter and one benchmark.
- **Left out:** the `boru build` route and `boru:cli`
  (`CLI-PROGRAMS`); shrinking `core`'s exported surface; vanity import
  paths; a C or WebAssembly-component packaging of the engine; Windows
  console polish beyond what the line editor gives.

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
  (1.1 MB of JSON) and 1.0 MB of boru text. As built, the JSON
  benchmarks are the package's own, over 10,000 records of 1.3 MB:
  `go test -run '^$' -bench JSON -benchmem ./host/go`.
- **Vulnerabilities (§9):** `govulncheck -mode binary` on each binary,
  built with each toolchain, against a local copy of the Go
  vulnerability database (the service is not reachable from the build
  environment). Source mode silently reports nothing when the scanner
  is older than the toolchain; binary mode is the one to trust.
- **Go 1.27:** `GOTOOLCHAIN=go1.27.4 go test ./...` in each module.
- **Updates:** `go list -m -u all` over the workspace.
