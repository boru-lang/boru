# pure/format/go — Formats CLAUDE.md

The `format` module (`github.com/boru-lang/boru/pure/format/go`, package
`format`) holds the formats boru reads a value from and writes a value
as: the readers, the writers, and the format registry's defaults; and,
in packages under it, the family's native modules — `boru:emitlang` and
`boru:parselang` (`modules`), and `boru:parse` (`grammar`) — and the
Unicode normaliser a host gives `boru:string-util` (`normalize`). It is the first
module of the `pure` family past `pure/go` itself, and sits below `lang`:

```
core/go, parser/go, check/go  ←  pure/go  ←  pure/format/go  ←  lang/go  ←  cmd/go
```

## It is pure (ADR-017)

The module keeps [pure/go/CLAUDE.md](../../go/CLAUDE.md)'s rule, and
`make purity-gate` checks it the same way. The one difference is its row
in `tools/puritygate/families.tsv`, which names the third-party modules
it may require and import: the tabnas readers, one module for each kind,
`multisource`; the parser engine and the ABNF reader `boru:parse` builds
a grammar's parser with (`tabnas/parser`, `tabnas/abnf`, which brings
`tabnas/bnf`), which only `grammar` imports; and `golang.org/x/text`,
which only `normalize` imports (its `unicode/norm`). A new reader's module goes into `go.mod` and into
that row together: the gate refuses a requirement, or an import, the row
does not name.

A reader takes the document's text and a writer answers text. Nothing
here opens a file or a stream. What reaches outside the run is the
host's: a jsonic document's `@"path"` references go to the
`JsonicFormat.Resolver` the host gives, and with none, nothing is
resolved. lang keeps the host's side — `lang/go/native/format.go` (the
formats capability, `RegisterFormat`, and the resolver each read binds
over the reading run's file access) — and `lang/go/native/format_shim.go` aliases this package's
names under lang's spellings. The `aontu` parse kind is lang's for the
same reason: aontu reads an include from the disk itself, so lang adds it
to `boru:parselang` as a host kind (`ParseLangWith`;
`lang/go/modules/parselang_aontu.go`), and refuses an include unless the
run's file access is unrestricted (NUR560).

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
- `modules/` — the native modules over the readers and the writers, each
  a `pure.NativeModule` a host offers through `pure.NativeResolver`
  (`All` lists them; each module's docs and examples are in its
  `docs_<name>.go`):
  - `boru:emitlang` (`EmitLang`, `emitlang.go`), with `NewEmitLangFn`,
    which makes a host's writer an emitter a program can name;
  - `boru:parselang` (`ParseLang`, `parselang.go`), the kinds behind the
    `parse` word: the tabnas readers' (`TabnasKinds`), and after them the
    kinds a host adds (`ParseLangWith` and `ParseKind`). `NewParseLangFn`
    and `NewFormatParserFn` make a host's parser, or a reader's decoder,
    a parser value a program passes to `parse`; `parselang_value.go`
    holds the value form and the check pass's fold of a pure parse.
- `grammar/` — `boru:parse` (`Parse`, `parse.go`; docs in
  `docs_parse.go`), which builds a parser from a grammar a program gives
  — ABNF text, rules, tokens, matchers and actions — on the tabnas parser
  engine. It is a package of its own so that only a host that offers it
  links the ABNF reader, whose packages build tables at start. Its
  `ParseGrammar` type is the module's own (`boru:parse` owns the anchor),
  so a program cannot extend a built-in word such as `size` on it
  (`extend_owner`).
- `internal/parsesrc/` — the source resolution every parser shares
  (`Shell`, `Resolve`: a String, or a `{src:…}` map), so that `modules`
  and `grammar` resolve a source alike and neither imports the other.
  Keep it so: code both need goes here, never into one of them, or a
  host that offers one links the other.

  lang offers the modules as it offers pure's
  (`lang/go/modules/modules.go`, `pureModules`: `fmtmods.All()` and
  `grammar.Parse()`; its `boru:parselang` is `ParseLangWith` its aontu
  kind), and re-exports `NewEmitLangFn`, `EmitLangSpec`,
  `NewParseLangFn`, `NewFormatParserFn`, `ParseLangSpec` and `ParseLang`
  (the handler type) in `lang/go/boru.go`.
- `normalize/` — `Unicode`, the normaliser over `x/text/unicode/norm`
  that `pure/go/modules.StringUtilWith` takes. It is a package of its own
  so that only a host that offers normalisation links the tables.

## Rules that bite

- **No package variable, nothing built at init.** Every table is built
  by the function that answers it (`DefaultFormats`, `TabnasKinds`,
  `EmitKinds`; a module's exports and docs by its `Build`, `Docs` and
  `Examples`), so a host may change what it gets.
  `TestNoPackageVariables` (`vars_test.go`) refuses a package-level
  `var` and an `init` function in each of the module's packages; a new
  package joins its list. State a module keeps is its home's: the count that names each parser
  `Parse.parser` makes lives in the closure `parseParserHandlerFor`
  builds for one import's home, so two registries share none.
- **The kinds' order is pinned.** `TabnasKinds` is `ParseLang.kinds`'
  order (lang/spec/module-parselang.tsv §3), with a host's kinds after
  them (lang's `aontu`), and `EmitKinds` is `EmitLang.kinds`'
  (lang/spec/module-emitlang.tsv): a new kind goes at the end.
- **Depth.** A walk over a value or over decoded data runs on
  `core.ValueWalk`'s count, and data nested past `core.MaxValueDepth` is
  refused with `evaluation_limit`, never left to overflow the Go stack;
  `depth_test.go` holds each reader and writer to it.
- **Concurrency.** Every reader and writer may run on several goroutines
  at once, but for yaml (NUR556): `tabnas_concurrency_test.go` parses
  each other kind on eight goroutines and holds every answer to the one a
  parse alone gives. The yaml kind joins it when boru consumes the fixed
  release.
- **A module's tests run on pure.** `modules`' and `grammar`'s tests
  build their registry the way a pure host does (`newTestRegistry`:
  pure's sets, its macro words, and the package's modules through the
  resolver — `grammar`'s adds `modules.ParseLang()` for the test that
  binds a parser to a kind's name), so the whole language's words are
  not there: `def`, `fn` and `if` are basic's, and `fnpred` is the
  language's. A test binds a name from Go instead — `bindValue`, and
  `bindFn`, which builds a fn value with `fnValue` (`core.ParseFnDef`
  and `core.NewFunction`) — and makes a predicate type with
  `core.InstallType` and `core.MarkPredicateFn`. Each package's tests may
  import the other package, since neither package imports the other.
- **Docs and spec rows are checked here too.** `modules`'
  `TestDocsAndExamples` holds every export of `All()` and
  `grammar.Parse()` to its docs and runnable examples, as pure's modules
  are held (`pure/go/modules`), and `TestSpecRows` runs
  `lang/spec/module-emitlang.tsv`, `module-parse.tsv` and
  `module-parselang.tsv` on a registry that offers all three
  (`specRegistry`): a row that needs a word, a
  module or a sugar the whole language holds is counted as answered
  elsewhere (`boundElsewhere`, `resolvedElsewhere`, `sugarElsewhere`), a
  row that names a kind the language adds (`hostKindRow`) is the
  language's, and every other row must pass. `fromrepo_test.go`
  is one of the copies `test/go/docexamples` holds identical; change
  them together.
- **Coverage.** The module's own tests cover every reachable statement
  (ADR-008); `make cover-gate` checks it, and the few `//covergate:allow`
  guards carry their proof.
