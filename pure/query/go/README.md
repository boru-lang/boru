# boru query languages

The query languages [boru](https://github.com/boru-lang/boru) runs behind
its `mini` word: `boru:minilang`, the native module whose kinds a program
names — regular expressions (`re`), globs (`gex`), jq (`jq`), JSONPath
(`jp`), XPath over an Xml value (`xp`) and over a structure (`sp`), maths
formulas (`math`), the hex and binary Bytes literals (`hb`, `bb`), the
Micron literals (`micron`, `m`) and brainfuck (`bf`) — and
`NewMiniLangFn`, which makes a host's own mini-language a function value
a program can name.

```
go get github.com/boru-lang/boru/pure/query/go
```

The import path ends in `/go`, like the repository's other modules; its
package is `modules`
(`github.com/boru-lang/boru/pure/query/go/modules`). It depends on
[core](https://pkg.go.dev/github.com/boru-lang/boru/core/go),
[check](https://pkg.go.dev/github.com/boru-lang/boru/check/go) and
[pure](https://pkg.go.dev/github.com/boru-lang/boru/pure/go) (and
[parser](https://pkg.go.dev/github.com/boru-lang/boru/parser/go) for its
tests), and on the query libraries:
[gojq](https://pkg.go.dev/github.com/itchyny/gojq) for jq,
[ojg](https://pkg.go.dev/github.com/ohler55/ojg/jp) for JSONPath,
[xpath](https://pkg.go.dev/github.com/antchfx/xpath) for XPath, and
[tabnas/expr](https://pkg.go.dev/github.com/tabnas/expr/go) for the
formulas.

## The rule

The module is pure, as [pure](https://pkg.go.dev/github.com/boru-lang/boru/pure/go)
is: what it does, it computes from its arguments. It opens no file and
reads no stream, and touches no environment variable, clock, socket,
process or terminal. What the kinds would read from the machine is the
host's to give: jq's clock and time zone, and the grammar of the Micron
literals. A host that gives none has them refused. `make purity-gate`
holds the module to that — what it requires, what its package imports
and links, and what it calls — on every pull request.

## Use

```go
r.Modules.Resolver = pure.NativeResolver(modules.MiniLang())
// import "boru:minilang"  ('a1b22c333' mini re '[0-9]+').lst.m   answers '333'
// import "boru:minilang"  'report.txt' +gex/*.txt/              answers 'report.txt'
// import "boru:minilang"  [1 2 3] mini jq 'map(. * 10)'         answers [[10 20 30]]
```

The registry is a pure host's: pure's sets and its macro words
(`pure.InstallMacro`), which hold `mini` and bind its literal sugar.
`MiniLang.kinds` lists the
kinds, and a kind the module does not hold is refused
(`mini_unknown_lang`). The package's `Example` is this program, and
`go test` runs it.

### What a host gives it

`modules.MiniLangWith(host)` is `boru:minilang` with what a pure module
cannot know, in a `MiniLangHost`:

- **`Micron`** reads a Micron literal's source — `+m:alice@example.com` —
  as a Micron value: an e-mail address, a URL or a path.
  [lang](https://pkg.go.dev/github.com/boru-lang/boru/lang/go) gives
  basic's merged grammar (`content.MicronFromString`), which links
  `net/mail`, as no pure module may.
- **`Jq`** answers the jq functions that read the machine: `now`,
  `localtime`, `strflocaltime`, and a `strptime` whose format names a
  time zone. lang gives gojq's own, on the machine's clock and zone; a
  test gives a fixed clock (`ExampleMiniLangWith`).

A field left nil withholds what it answers: the kind, or the jq
function, is refused with `capability_not_installed`, and the error's
hint names the field to set. `modules.MiniLang()` gives nothing, and
`modules.All()` lists the family's modules. jq's other functions are
pure, and gojq answers them as it always has.

A host's own mini-language is a function value: `modules.NewMiniLangFn`
makes one over a Go handler, which takes the source and the options as
a built-in kind does, and `mini` takes it in a kind's place once a name
holds it. `ExampleNewMiniLangFn` shows one.

## What a host should know

- **The sugar comes with the word.** The literal `+re/[a-z]+/` is a sugar
  for `mini`, which pure's macro set binds as it installs the word
  (`pure.InstallMacro`). A host without the macro set has the literal
  refused (`sugar_unbound`), as it has `mini` refused.
- **A jq filter reads its input and nothing else.** Its `env` and `$ENV`
  are empty, and `input`, `inputs`, `import` and `include` are refused,
  whatever its host gives.
- **Caches.** Each import builds the module afresh, over a home registry
  of its own (`pure.ModuleHome`), with caches of its own of the patterns
  it compiles — `re`'s, `gex`'s, and the XPath expressions of `xp` and
  `sp`. A `mini` call in a loop compiles its pattern once. A cache holds
  at most 512 sources and empties when full, so a program that builds
  ever-new patterns from its input holds no more than that; a pattern
  that fails to compile is not kept.
- **Depth.** The subjects of `jp` and `jq`, and the trees `sp` and `xp`
  mirror theirs into, are walked on the kernel's count: data nested past
  `core.MaxValueDepth`, or a value that holds itself, is refused with
  `evaluation_limit`, never left to overflow the Go stack.
- **Goroutines.** The package keeps no state: it has no package variable
  and builds nothing at init. The runs of one import may share its
  caches on several goroutines at once; a source compiles once however
  many runs ask for it.
- **Linking.** Nothing the module links reaches the network or cgo, so a
  binary built on it is statically linked even when cgo is on. gojq
  imports `net/url`, for its `@uri` format, which only parses. Added to
  the tier-3 host — the kernel, basic, pure and the formats
  (linux/amd64) — offering `boru:minilang` adds about 2 MB to a
  stripped binary and about 0.26 ms to its start, most of it gojq's
  package initialisation.

## Status

The module holds `boru:minilang`, which came from lang's modules package.
lang offers it with a `MiniLangHost` that gives everything, so the whole
language's MiniLang answers as it did. `boru:query`, the query words over
the SQLite table store, is not here: it goes to the store's module,
praxis/sqlite/go (design/CLI-BASE-LAYER.0.md §3.6). The module is at major
version zero, and a release may change its API. It needs Go 1.27 or newer.
It builds, with cgo off, for linux on amd64, arm64, 386 and arm, darwin
and windows on amd64 and arm64, freebsd/amd64, js/wasm and wasip1/wasm,
and runs its tests as linux/386 binaries as well; CI compiles every
package for each platform (`scripts/tiers.sh`).

MIT licensed; see [LICENSE](https://github.com/boru-lang/boru/blob/main/LICENSE).
