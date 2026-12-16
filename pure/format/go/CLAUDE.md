# pure/format/go — Formats CLAUDE.md

The `format` module (`github.com/boru-lang/boru/pure/format/go`, package
`format`) holds the formats boru reads a value from and writes a value
as: the readers, the writers, and the format registry's defaults; and,
in two packages under it, `boru:emitlang` (`modules`) and the Unicode
normaliser a host gives `boru:string-util` (`normalize`). It is the first
module of the `pure` family past `pure/go` itself, and sits below `lang`:

```
core/go, parser/go, check/go  ←  pure/go  ←  pure/format/go  ←  lang/go  ←  cmd/go
```

## It is pure (ADR-017)

The module keeps [pure/go/CLAUDE.md](../../go/CLAUDE.md)'s rule, and
`make purity-gate` checks it the same way. The one difference is its row
in `tools/puritygate/families.tsv`, which names the third-party modules
it may require and import: the tabnas readers, one module for each kind,
`multisource`, and `golang.org/x/text`, which only `normalize` imports
(its `unicode/norm`). A new reader's module goes into `go.mod` and into
that row together: the gate refuses a requirement, or an import, the row
does not name.

A reader takes the document's text and a writer answers text. Nothing
here opens a file or a stream. What reaches outside the run is the
host's: a jsonic document's `@"path"` references go to the
`JsonicFormat.Resolver` the host gives, and with none, nothing is
resolved. lang keeps the host's side — `lang/go/native/format.go` (the
formats capability, `RegisterFormat`, the resolver through the file
capability) — and `lang/go/native/format_shim.go` aliases this package's
names under lang's spellings.

## What lives here

- `format.go` — `Format`, `DecodeOpter`, `ReadOnlyFormat`; the formats
  that read and write (text, lines, json, jsonic, csv, tsv);
  `TabnasFormat`, which makes a tabnas reader a read-only `Format`;
  `DefaultFormats` and `DefaultExtensions`.
- `tabnas.go` — `TabnasKinds`: each tabnas reader's parse and the
  conversion of what it answers into a value; `OptsToMap`.
- `emit.go` — the one walk-based emitter every writer is a profile of
  (`classifyNode`); `EmitKinds`, `NaturalEmitKind`, `EmitOptsSchema`,
  `EmitAutoOptsSchema`, `EncodeJSON` and the emit error codes.
- `walk.go` — the readers' and writers' walks, on the kernel's depth
  count.
- `doc.go`, `README.md`, `example_test.go` — the package comment, the
  module's page, and the `Example` that page shows.
- `modules/` — the family's native modules, each a `pure.NativeModule` a
  host offers through `pure.NativeResolver` (`All` lists them). For now
  that is `boru:emitlang` (`EmitLang`, `emitlang.go`; its docs and
  examples in `docs_emitlang.go`), with `NewEmitLangFn`, which makes a
  host's writer an emitter a program can name. lang offers it as it
  offers pure's modules (`lang/go/modules/modules.go`, `pureModules`),
  and re-exports `NewEmitLangFn` and `EmitLangSpec` in `lang/go/boru.go`.
- `normalize/` — `Unicode`, the normaliser over `x/text/unicode/norm`
  that `pure/go/modules.StringUtilWith` takes. It is a package of its own
  so that only a host that offers normalisation links the tables.

## Rules that bite

- **No package variable, nothing built at init.** Every table is built
  by the function that answers it (`DefaultFormats`, `TabnasKinds`,
  `EmitKinds`; a module's exports and docs by its `Build`, `Docs` and
  `Examples`), so a host may change what it gets.
  `TestNoPackageVariables` (`vars_test.go`) refuses a package-level
  `var` and an `init` function in the module's three packages.
- **The kinds' order is pinned.** `TabnasKinds` is `ParseLang.kinds`'
  order (lang/spec/module-parselang.tsv §3) and `EmitKinds` is
  `EmitLang.kinds`' (lang/spec/module-emitlang.tsv): a new kind goes at
  the end.
- **Depth.** A walk over a value or over decoded data runs on
  `core.ValueWalk`'s count, and data nested past `core.MaxValueDepth` is
  refused with `evaluation_limit`, never left to overflow the Go stack;
  `depth_test.go` holds each reader and writer to it.
- **Concurrency.** Every reader and writer may run on several goroutines
  at once, but for yaml (NUR556): `tabnas_concurrency_test.go` parses
  each other kind on eight goroutines and holds every answer to the one a
  parse alone gives. The yaml kind joins it when boru consumes the fixed
  release.
- **A module's tests run on pure.** `modules`' tests build their
  registry the way a pure host does (`newTestRegistry`: pure's sets, its
  macro words, and `All()` through the resolver), so the whole
  language's words are not there: `def` and `fn` are basic's. A test
  binds a name from Go instead — `bindValue`, and `bindFn`, which builds
  a fn value with `core.ParseFnDef` and `core.NewFunction`.
- **Docs and spec rows are checked here too.** `TestDocsAndExamples`
  holds every export to its docs and runnable examples, as pure's
  modules are held (`pure/go/modules`), and `TestSpecRows` runs
  `lang/spec/module-emitlang.tsv` on this registry: a row that needs a
  word the whole language holds is counted as answered elsewhere
  (`boundElsewhere`), and every other row must pass. `fromrepo_test.go`
  is one of the copies `test/go/docexamples` holds identical; change
  them together.
- **Coverage.** The module's own tests cover every reachable statement
  (ADR-008); `make cover-gate` checks it, and the few `//covergate:allow`
  guards carry their proof.
