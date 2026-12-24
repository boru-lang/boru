# boru format

The formats [boru](https://github.com/boru-lang/boru) reads a value from
and writes a value as: the readers, which turn a document's text into
values; the writers, which turn a value into text; and the table of
formats by name that a host offers its words. Text, lines, json, jsonic,
csv and tsv read and write. The readers of the tabnas parser family add
ini, json5, jsonc, toml, yaml, xml, zon, markdown and feed, which only
read. The writers are json, jsonic, yaml, csv, tsv, toml, ini and xml.
Three packages under it give a program what a host offers over them:
`modules`, which holds `boru:emitlang` and `boru:parselang`, the native
modules that give the `emit` and `parse` words their kinds; `grammar`,
which holds `boru:parse`, the native module that builds a parser from a
grammar a program gives; and `normalize`, the Unicode normaliser a host
gives `boru:string-util`.

```
go get github.com/boru-lang/boru/pure/format/go
```

The import path ends in `/go`, like the repository's other modules; the
package is `format`. It depends on
[core](https://pkg.go.dev/github.com/boru-lang/boru/core/go),
[parser](https://pkg.go.dev/github.com/boru-lang/boru/parser/go),
[check](https://pkg.go.dev/github.com/boru-lang/boru/check/go) and
[pure](https://pkg.go.dev/github.com/boru-lang/boru/pure/go), and on the
tabnas readers, a module for each kind, with
[multisource](https://pkg.go.dev/github.com/tabnas/multisource/go), through
which a jsonic document reaches the other sources its host gives it. The
`grammar` package adds the tabnas
[ABNF reader](https://pkg.go.dev/github.com/tabnas/abnf/go), with the
[BNF](https://pkg.go.dev/github.com/tabnas/bnf/go) module it requires, and
the `normalize` package
[golang.org/x/text](https://pkg.go.dev/golang.org/x/text/unicode/norm)'s
normalisation tables; only a host that imports each links what it adds.

## The rule

The module is pure, as [pure](https://pkg.go.dev/github.com/boru-lang/boru/pure/go)
is: what it does, it computes from its arguments. It opens no file and
reads no stream, and touches no environment variable, clock, socket,
process or terminal. A host reads a document's text, hands it in, and
writes out the text it gets back. `make purity-gate` holds the module to
that — what it requires, what its packages import and link, and what they
call — on every pull request.

## Use

```go
formats := format.DefaultFormats()
vals, err := formats["toml"].Decode("[server]\nhost = \"example.org\"\nports = [80, 443]\n")
// core.Canon(vals) is "{server:{host:'example.org' ports:[80 443]}}"

for _, k := range format.EmitKinds() {
	if k.Name == "json" {
		out, err := k.Encode(vals[0], map[string]any{"pretty": true})
		// out is the document as indented JSON
	}
}
```

The package's `Example` is this program, and `go test` runs it.

### The emit module

`modules.EmitLang()` is `boru:emitlang` as a native module, and
`modules.All()` lists the package's modules, `boru:emitlang` and
`boru:parselang`. A host built on pure offers one through its resolver,
beside pure's macro words, which hold `emit`:

```go
r.Modules.Resolver = pure.NativeResolver(modules.EmitLang())
// import "boru:emitlang"  emit json {a:1 b:[2 3]}   answers '{"a":1,"b":[2,3]}'
// import "boru:emitlang"  emit [1 2 3]              answers '[1,2,3]', its natural kind
```

`EmitLang.kinds` lists the kinds, and a kind the module does not hold is
refused (`emit_unknown_lang`). A host's own writer is a function value:
`modules.NewEmitLangFn` makes one over a Go handler, and `emit` takes it
in a kind's place once a name holds it. The package's `Example` and
`ExampleNewEmitLangFn` show both.

### The parse modules

`modules.ParseLang()` is `boru:parselang`: a parser for each tabnas
reader, which pure's `parse` word, also a macro word, reaches by kind.

```go
r.Modules.Resolver = pure.NativeResolver(modules.ParseLang())
// import "boru:parselang"  parse json '{"a":[1,2]}'   answers {a:[1 2]}
// import "boru:parselang"  parse toml 'x = 1'         answers {x:1}
```

`ParseLang.kinds` lists the kinds, and a kind the module does not hold is
refused (`parse_unknown_lang`). A source is a String or a `{src:…}` map.
`modules.ParseLangWith(kinds...)` is the module with a host's own kinds
after the readers', each a `modules.ParseKind` with the summary and
examples `describe` shows: the language adds aontu this way. A host's own
parser can also be a function value, which `parse` takes in a kind's
place once a name holds it and which needs no import:
`modules.NewParseLangFn` makes one over a Go handler, and
`modules.NewFormatParserFn` over a `Format`. `ExampleParseLang` and
`ExampleNewParseLangFn` show both.

`grammar.Parse()` is `boru:parse`, which builds a parser from a grammar a
program gives: ABNF text, declarative rules, fixed tokens, lexer matchers,
and the actions that say what a match answers. `Parse.parser` makes the
grammar a parser value, which `parse` takes in a kind's place:

```go
r.Modules.Resolver = pure.NativeResolver(grammar.Parse(), modules.ParseLang())
// import "boru:parse"  Parse.grammar               mints a grammar; bind it to g
// Parse.abnf g 'op = "inc" / "dec"' {start:'op'}   gives it its syntax
// parse (Parse.parser g) 'dec'                     answers {kids:[] rule:'op' src:'dec'}
```

It is a package of its own so that only a host that offers it links the
ABNF reader, which builds its tables when the program starts. Package
grammar's `ExampleParse` is this program.

### The normaliser

`normalize.Unicode(form, s)` puts `s` in the Unicode normalisation form
`form` names — `"NFC"`, `"NFD"`, `"NFKC"` or `"NFKD"` — and answers `s`
unchanged for any other name. It is the normaliser
`pure/go/modules.StringUtilWith` takes, and a host that offers it gives
`boru:string-util` its `normalize` word and the `norm` options:

```go
r.Modules.Resolver = pure.NativeResolver(puremods.StringUtilWith(normalize.Unicode))
```

## What a host should know

- **Read-only formats.** The tabnas readers only read. Each says so
  (`ReadOnlyFormat`), so a writer can refuse one without running it, as
  lang's `write` refuses an explicit read-only format, and its `Encode`
  answers an error `IsReadOnlyFormatErr` recognises. A value is written
  through one of `EmitKinds`: `NaturalEmitKind` names the one a value's
  type calls for (a table is csv, an Xml is xml, a map, a list or a
  scalar is json), and `EmitOptsSchema` the options each reads —
  `{pretty indent}` for json, jsonic and yaml, `{separation}` for csv,
  `{pretty}` for xml, and none for tsv, toml and ini.
- **Options.** A format that takes options implements `DecodeOpter`, and
  `OptsToMap` turns a program's options value into the map it reads. The
  kinds built on the jsonic plugins — json5, jsonc, csv, xml, markdown and
  feed — read them (`{field: {separation: ';'}}` for csv); json, jsonic,
  yaml, toml, zon and ini ignore them for now.
- **What reaches outside is the host's.** A jsonic document's `@"path"`
  references are resolved by the `JsonicFormat` Resolver the host gives
  it. `DefaultFormats`' jsonic has none, so it resolves no reference and
  reads nothing but the text it is given;
  [lang](https://pkg.go.dev/github.com/boru-lang/boru/lang/go) gives each
  read one over the file access of the run that reads — its policy, a
  mount, an in-memory file system — so an include is read as the document
  that names it was.
- **The table is the host's.** `DefaultFormats` and `DefaultExtensions`
  build a new map on each call, which a host may change. lang keeps one
  per registry, adds a host's own formats to it (`RegisterFormat`), and
  reads a file whose extension it does not map as text.
- **Depth.** A document is as deep as its text, so the readers and the
  writers walk nested data on the kernel's count: data nested past
  `core.MaxValueDepth` is refused with `evaluation_limit`, never left to
  overflow the Go stack. `EncodeJSON` names, in that refusal, the word
  whose answer the text is.
- **Goroutines.** The package keeps no state: it has no package variable
  and builds nothing at init. Its readers and writers may run on several
  goroutines at once, but for the yaml reader. The tabnas yaml module
  shares one parser across the process, so two yaml reads at once race
  ([NUR556](https://github.com/boru-lang/boru/blob/main/NUR.md#nur556)),
  and a host that reads yaml on several goroutines serialises those reads
  until boru consumes the fixed release.
- **Linking.** Nothing the module links reaches the network or cgo, so a
  binary built on it is statically linked even when cgo is on. Added to
  a host of the kernel, basic and pure (linux/amd64), the module adds
  about 1.8 MB to a stripped binary and about 0.7 ms to its start, most
  of it the markdown reader's package initialisation. A host links
  `modules`, `grammar` and `normalize` only when it imports them.
  Offering `boru:emitlang` adds about 36 KB to a stripped binary,
  `boru:parselang` about 36 KB more, and the normaliser about 112 KB on
  top of `boru:string-util`'s own 132 KB; none changes the start by a
  measurable amount. `boru:parse` adds about 830 KB, the ABNF reader and
  the grammar builder, and about 0.1 ms to the start, the ABNF and BNF
  readers' tables; a host that offers only the other modules links none
  of it.

## Status

The module holds the readers, the writers and the format registry's
defaults, which came from lang's native package, and `boru:emitlang`,
`boru:parselang`, `boru:parse` and the normaliser, which came from lang's
modules and native packages. The words that read and write a file through
a format are lang's, `read` and `write`, as is the aontu parse kind, whose
reader reads an include from the disk. The module is at major version
zero, and a release may change its API. It needs Go 1.27 or newer. It
builds, with cgo off, for linux on amd64, arm64, 386 and arm, darwin and
windows on amd64 and arm64, freebsd/amd64, js/wasm and wasip1/wasm, and
runs its tests as linux/386 binaries as well; CI compiles every package
for each platform (`scripts/tiers.sh`).

MIT licensed; see [LICENSE](https://github.com/boru-lang/boru/blob/main/LICENSE).
