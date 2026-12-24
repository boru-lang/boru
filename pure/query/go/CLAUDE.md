# pure/query/go — Query languages CLAUDE.md

The `query` module (`github.com/boru-lang/boru/pure/query/go`, package
`modules`) holds the query languages boru runs behind `mini`:
`boru:minilang`, whose kinds are regular expressions, globs, jq,
JSONPath, XPath over an Xml value and over a structure, maths formulas,
the hex and binary Bytes literals, the Micron literals and brainfuck; and
`NewMiniLangFn`, which makes a host's own mini-language a function value.
It is a module of the `pure` family beside `pure/format/go`, and sits
below `lang`:

```
core/go, parser/go, check/go  ←  pure/go  ←  pure/query/go  ←  lang/go  ←  cmd/go
```

## It is pure (ADR-017)

The module keeps [pure/go/CLAUDE.md](../../go/CLAUDE.md)'s rule, and
`make purity-gate` checks it the same way. Its row in
`tools/puritygate/families.tsv` names the third-party modules it may
require and import: gojq (with timefmt-go, which gojq requires), ojg,
antchfx/xpath, tabnas/expr, and the kernel's jsonic, which math imports.
A new query library goes into `go.mod` and into that row together: the
gate refuses a requirement, or an import, the row does not name.

What a kind would read from the machine is the host's
(`MiniLangHost`): the Micron grammar (`Micron`), which links `net/mail`,
and jq's clock and time zone (`Jq`: `now`, `localtime`, `strflocaltime`,
and a `strptime` whose format names a zone). A nil field withholds what
it answers, with `capability_not_installed` and a hint naming the field.
lang gives everything (`lang/go/modules/minilang_host.go`): basic's
`content.MicronFromString`, and gojq's own functions, run as gojq
queries, so the whole language answers as it did. A jq filter's `env`
and `$ENV` are empty, and `input`, `inputs`, `import` and `include` are
refused, whatever the host gives (`jq.go`).

## What lives here

- `modules.go` — the package comment; `MiniLangHost`, `JqHost`,
  `MiniLang`, `MiniLangWith` and `All`.
- `minilang.go` — the module's build (`miniBuild`, one `miniLang` per
  import with its caches and its jq compiler): the kind exports, the
  named types of the filter kinds' partials (Re, Gex, Jp, Jq, Xp, Sp),
  `run-re`, `kinds`, and the `register`, `register-compiled` and
  `micron` tombstones; the re, hb, bb and micron handlers and re's
  compile hook.
- `gex.go`, `math.go`, `bf.go`, `sp.go`, `query.go` (jp and jq), `jq.go`
  (the compiler, its withheld functions, `strptime`'s zone test) — one
  file per kind or family of kinds.
- `cache.go` — `compiledCache`, the per-import cache of compiled
  patterns, capped at `cacheCap` (512) sources.
- `langvalue.go` — `MiniLangSpec` and `NewMiniLangFn`; lang re-exports
  both in `lang/go/boru.go`.
- `docs.go` — the exports' docs and examples (`miniDocs`,
  `miniExamples`); a withheld feature's entry says so.
- `README.md`, `example_test.go` — the module's page, and the examples
  it shows.

## Rules that bite

- **No package variable, nothing built at init.** The module's exports,
  docs and examples are built by `Build`, `Docs` and `Examples`, and every
  import builds its own `miniLang`. `TestNoPackageVariables`
  (`vars_test.go`) refuses a package-level `var` and an `init` function.
- **The kinds' order is pinned.** `MiniLang.kinds` answers the exports'
  order (lang/spec/module-minilang.tsv): a new kind goes at the end.
- **The sugar comes with the word.** `+re/…/` reads as a `mini` call
  wherever pure's macro set is installed: `pure.InstallMacro` binds the
  mini sugar role to the word it installs, as each set binds the roles of
  its own words. The tests' registry installs it.
- **Depth.** The subjects of jp and jq, and the trees sp and xp mirror
  theirs into, are walked on `core.ValueWalk`'s count; data nested past
  `core.MaxValueDepth`, or a value that holds itself, is refused with
  `evaluation_limit` (`depth_test.go`).
- **Concurrency.** The runs of one import share its caches and its jq
  compiler on several goroutines at once: `compiledCache` holds its lock
  while a source compiles (`cache_test.go`), and the compiler is
  immutable once built (`TestJqCompilerShared`).
- **A module's tests run on pure.** The tests build their registry the
  way a pure host does (`newTestRegistry`: pure's sets, its macro words,
  the mini sugar, and `All()` through the resolver), so the whole
  language's words are not there: `def` and `fn` are basic's. A test
  binds a name from Go instead — `bindValue`, and `bindFn`. A test that
  needs what the host gives builds the module with `fullTestHost()`.
- **Docs and spec rows are checked here too.** `TestDocsAndExamples`
  holds every function export to its docs and runnable examples, for the
  module with nothing from its host and with everything, and
  `TestSpecRows` runs `lang/spec/module-minilang.tsv` on this registry:
  a row that needs a word, a module or a sugar the whole language holds
  is counted as answered elsewhere, a row that reads what the host
  withholds is counted so, and every other row must pass.
  `fromrepo_test.go` is one of the copies `test/go/docexamples` holds
  identical; change them together.
- **Coverage.** The module's own tests cover every reachable statement
  (ADR-008); `make cover-gate` checks it, and the few `//covergate:allow`
  guards carry their proof.
