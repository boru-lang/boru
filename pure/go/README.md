# boru pure

The pure words of [boru](https://github.com/boru-lang/boru): the words
that compute an answer from their arguments and change nothing outside the
run. So far, the arithmetic, Boolean, comparison and bytes words,
`raise` and the Error fields, `sort`, `unify`, the words over function
values (`valof`, `apply` and their kin), `make`, the structural
`unpack`, the type words (`refine`, `class`, `is`, `as`, `convert`,
`behave` and their kin), `inspect` and `canon`, the flex and XML words,
the storage and accessor words (`get`, `set`, `has` and their kin), the
array and map words (`each`, `fold`, `keys` and their kin), the list
words (`size`, `filter`, `join` and their kin), `quote`, `referent`,
`word` and `walk`, and, for a host that opts in to them, the macro words
(`macro`, `gensym`, `mini`, `parse`, `emit` and their kin). Its package
[help](https://pkg.go.dev/github.com/boru-lang/boru/pure/go/help) is
the documentation the words carry: each word's entry, the categories,
the module catalog and the renderers behind the language's `describe`;
its package
[modules](https://pkg.go.dev/github.com/boru-lang/boru/pure/go/modules)
holds eleven of the language's modules — `boru:array-util`,
`boru:bin-util`, `boru:fmt`, `boru:fn-util`, `boru:logic-util`,
`boru:math-util`, `boru:matrix-util`, `boru:report`, `boru:scry`,
`boru:string-util` and `boru:type-util` — which a host offers to a
program's `import`; and its
package
[formatter](https://pkg.go.dev/github.com/boru-lang/boru/pure/go/formatter)
is the source formatter behind `boru fmt` and `boru:fmt`. It also holds
the conversions between a value and Go data that the format readers and
writers ([format](https://pkg.go.dev/github.com/boru-lang/boru/pure/format/go)),
the query languages
([query](https://pkg.go.dev/github.com/boru-lang/boru/pure/query/go/modules)),
the struct words and a host's own words share.

```
go get github.com/boru-lang/boru/pure/go
```

The import path ends in `/go`, like the repository's other modules; the
package is `pure`. It depends on
[core](https://pkg.go.dev/github.com/boru-lang/boru/core/go),
[check](https://pkg.go.dev/github.com/boru-lang/boru/check/go) and
[parser](https://pkg.go.dev/github.com/boru-lang/boru/parser/go), with
which a host parses source, and on two libraries the kernel links
already: its decimal library,
[apd](https://pkg.go.dev/github.com/cockroachdb/apd/v3), and the data
types of the jsonic parser its parser is built on,
[jsonic](https://pkg.go.dev/github.com/tabnas/jsonic/go).

## The rule

Every word here computes from its arguments and the engine's state only.
None touches a file, an environment variable, the clock, a source of
randomness, a socket, a process, a terminal or a stream, or state shared
across the Go process. That holds for every word the module will ever
have: a word that has to act on the world belongs elsewhere.
`make purity-gate` holds the module to it — what it requires, what its
packages import and link, and what they call — on every pull request.

## Use

```go
r, err := core.NewRegistry()
if err != nil {
	return err
}
if err := pure.Register(r); err != nil {
	return err
}
// …the host's own words, registered as with core alone…
r.InitRootContext()
r.MarkReady()

program, err := parser.Parse(`(3 lt 5) and ("b" gt "a")`)
out, err := core.NewTop(r).Run(program)
// core.Canon(out) is "true"
```

The package's `Example` is this program, and `go test` runs it.

The words come in sets — `InstallAccessor` (`getr`, `dotr`, `has`),
`InstallArithmetic` (`add`, `sub`, `mul`, `div`, `mod`, `pow`,
`with-decimal`), `InstallArray` (`iota`, `range`, `take`, `shed`,
`reverse`, `each`, `for-each`, `fold`, `scan`, `outer`, `inner`),
`InstallBoolean` (`not`, `and`, `or`, `otherwise`,
`xor`, `any`, `all`), `InstallBytes` (`convert`, `slice` and `add` over
Bytes, and the binary frames: `Binary`, `BinarySpec`, `unpack`,
`unpack-prefix`), `InstallComparison` (`lt`, `gt`, `lte`, `gte`, `cmp`,
`tcmp`, `eq`, `neq`, `deq`, `between`), `InstallError` (`raise`, and
`get` and `dot` over an Error value), `InstallFlex` (`flex`, `node`,
`append`), `InstallInspect` (`inspect`, `canon`), `InstallList`
(`slice`, `stack`, `size`, `flatten`, `filter`, `join`, `push`, `pop`,
`unshift`, `shift`), `InstallMake` (`make`), `InstallMap` (`keys`,
`vals`), `InstallModule` (`module`, `import`, `export`), `InstallQuote`
(`quote`, `codequote`, `reach`, `referent`, `word`),
`InstallSort` (`sort`), `InstallStorage` (`get`, `dot`, `set`, `del`,
`context`), `InstallTypes` (`refine`, `class`, `enum`, `surface`,
`exposes`, `typeof`, `is`, `as`, `convert`, `tor`, `tand`, `tnot`,
`tany`, `tall`, `teq`, `tis`, `guard`, `base`, `pathof`, `istype`,
`behave`), `InstallUnify` (`unify`), `InstallUnpack` (`unpack` over a
Map, a record or a module), `InstallValof` (`valof`, `apply`, `rebind`,
`usurp`, `stack-args`, `force-arity`, `forward-args`), `InstallWalk`
(`walk`) and `InstallXml` (`xml-elem`, `xml-text`, `xml-attr`) — which
a host may install alone, together or in any order; `Register` installs
them all. One more, `InstallMacro` (`macro`, `unquote`, `splice`,
`macroexpand`, `gensym`, `mini`, `parse`, `emit`), is a host's to opt in
to, and `Register` leaves it out. The arithmetic set computes over the
numeric tower (Integer, BigInteger, BigDecimal, Float), and `add`
concatenates when one side is a String; when the registry is marked
ready, a finishing step gives the six words their arithmetic within a
type: String and Atom, Bytes, two Microns of one kind field by field,
and Boolean's, a defined error. A host that wants definitions, functions
and control as well installs
[basic](https://pkg.go.dev/github.com/boru-lang/boru/basic/go) beside
them.

## What a host should know

- **Linking.** The module requires no third-party module the kernel does
  not — apd and jsonic are the kernel's own — and links no network code, so a binary
  built on core, the parser and `pure` is statically linked even when
  cgo is on.
- **Bytes.** The module holds the Bytes type (`TBytes`, `NewBytes`,
  `AsBytes`), and importing it teaches the kernel's Go bridge the type:
  `core.FromNative` makes a `[]byte` a Bytes value and `core.ToNative` a
  Bytes value a `[]byte`, each a copy. `InstallBytes` brings the words
  over it: `convert Bytes "hi"` is a String's bytes, `slice 1 3 b` a
  range of them, and `unpack Header b` decodes a binary frame. A program
  defines a frame type with the type set's `refine`
  (`def Header (refine BinarySpec [layout])`) and makes a frame with
  `make`. A frame's sizes are counts: a size field holding a negative
  Integer is refused, a `bits` field reads as a non-negative Integer
  however wide it is, and `convert Bytes` packs no frame past
  `MaxStringResultBytes` (256 MiB).
- **Types.** The type set builds types — `refine`, `class`, `enum`,
  `surface` — and asks of them: `is`, `as`, `typeof`, `teq`, `tis` and
  the type algebra. A program names a type with basic's `def`, and
  `behave` gives a named type a capability of its own — an order, a
  canonical text, an equality, a size, a constructor — from a function
  the program writes with basic's `fn`; `convert` turns one scalar into
  another, and a Float into a BigDecimal at the accuracy it asks for.
- **inspect and canon.** `inspect` describes a word, a value or a type
  as a map — a word's kind and each signature's argument and return
  types, a value's type, a type's kind and its fields, alternatives,
  child, bounds or function shape: the data behind praxis's `describe`.
  `canon` writes a value as the boru source that reads back as it:
  `canon [1 'x']` is the String `[1 'x']`, and a value nested past the
  depth bound is refused. A value whose identity is a live container — a
  store, an array, an object instance, a function — still renders, but
  its source builds a new one.
- **make and the content types.** `make` builds a scalar from its text, a
  class or Resource instance, a record or a table, and the flexible
  containers. A Micron (`Pathon`, `Emailon`, a kind a program refines)
  is built by its kind's constructor, which basic's `content` package
  installs (`content.Install`): on a registry without it, `make`
  refuses a Micron kind as a target it cannot build.
- **Flexible containers.** `flex` copies a Map, a List or an Xml into
  its mutable twin — a FlexMap, a FlexList, a FlexXml — and `node`
  copies one back. `append 3 fl` adds to a FlexList in place and
  answers it, so calls chain; a plain Map or List appended is made
  flexible too, so the tree stays mutable throughout. A typed
  container (`[:Integer]`) keeps its element type across both copies
  and refuses a write that does not conform to it. `set` writes into
  one in place; the flex `push`, `pop`, `unshift` and `shift` are the
  whole language's, with its list words. `xml-elem`, `xml-text`
  and `xml-attr` read an Xml or a FlexXml: its child elements, the text
  of its subtree, an attribute.
- **Reading and writing.** `m get "a"` reads a key, an index or a
  field and answers none where it is absent; `getr` refuses the miss
  with `not_found`, and `has` answers whether the key is bound. `dot`
  and `dotr` take a bare word as the field's name, and the `.` and `!.`
  sugar lower to them (`m.a`, `m!.a`). `m set "b" 2` writes into a
  copy of a Map or a List, and in place into a flex node, a Store or a
  class instance; `del` removes a key where `set` writes one, and
  `context` is the innermost active context's Store. A Micron's
  properties read the same way, but their rows are its content
  kind's: the whole language adds them.
- **Lists and bodies.** `iota 3` is `[0 1 2]` and `range 1 4` is
  `[1 2 3]`; `take`, `shed` and `reverse` cut and turn a list.
  `each [mul 2] [1 2]` is `[2 4]` and `fold [add] [1 2 3] 0` is `6`:
  the body runs on the engine's own tape, one element at a time, and a
  failure names the element (`each: element 0: …`). `each`,
  `for-each`, `fold` and `scan` take a Map too and keep its keys, and
  `keys` and `vals` read a Map's keys and values in insertion order.
  The specialised array words — `shape`, `reshape`, `where`, `grade`
  and the rest — are `boru:array-util`'s, which no set installs: a
  program imports them from the module (see **Native modules**).
- **Modules.** `import module [export "M" {x: 1}]` binds `M.x`:
  `module` runs its body on a registry of its own and answers a
  module, `export` in a body publishes a namespace of the body's
  names, and `import` binds a module's namespaces — all of them, a
  renamed subset (`import [M N] mod`), or a module's one namespace
  under a new name (`import N/q module […]`). At the top level
  `export` is a no-op, so a file can run alone as well as be
  imported. What reaches outside the run is the host's, on the
  registry (`r.Modules`): `NewBody` makes the registry a module body
  runs on (and gives it what of the importer's it may reach, such as
  its output), `Resolver` answers a `boru:` module (`NativeResolver`
  makes one), and `Loader` (a `core.ModuleLoader`) finds and reads a
  module or a data file that a path or a bare name names — the whole
  language installs all three. On a registry without `NewBody`,
  `module` is refused with `module_error`; an import that needs a
  resolver or a loader the registry lacks is refused with
  `import_error`.
- **unpack and modules.** `unpack [a b] m`, `unpack all m` and
  `unpack {a: x} m` bind a Map's or a record's entries as words.
  `unpack 'boru:math-util'` binds a module's words without their
  namespace, and resolves the module through the registry's module
  resolver (`r.Modules.Resolver`), which the host installs. On a
  registry without one, `unpack` refuses the module.
- **Native modules.** A `NativeModule` is a module written in Go that
  a program imports by name: its builder registers its words on a
  registry of their own and exports them under one namespace, each
  with its documentation and examples. `NativeResolver` makes the
  resolver a host installs to offer some: as `r.Modules.Resolver`,
  `pure.NativeResolver(modules.MathUtil(), modules.LogicUtil())`
  offers two of the package `modules`' eleven, and
  `pure.NativeResolver(modules.All()...)` every one. Then
  `import "boru:math-util"  MathUtil.sqrt 16.0` is `4.0`, and a module
  the resolver does not hold is refused
  (`import: unknown native module: boru:io`); the package `modules`'
  `Example` is such a host. A host links the modules it names and no
  others. Each import builds its module afresh, and a module word that
  runs the program's code (`ArrayUtil.eachrank`'s body,
  `FnUtil.compose`'s functions) runs it on the importer's registry.
  The rest of the kit — `ModuleHome`, `WrapNative`, `Wrap`,
  `WrapTyped`, `BuildNative` — is a host's to build a module of its
  own with.
- **Macros, an opt-in set.** With `InstallMacro` a program writes code.
  `macro` builds a macro, a function whose operands arrive as the code
  written and whose answer is spliced where it was called:
  `def twice (macro [[e] [quote [unquote e add unquote e]]])  twice 5`
  is `10`. `unquote` and `splice` are its template's escapes, refused
  outside one; `macroexpand (twice 5)` is the expansion, `[5 add 5]`,
  not run; and `gensym` mints a name no program's collides with. `mini`,
  `parse` and `emit` expand to a call of a mini-language, a parser or an
  emitter: a kind a module exports into the namespace a program imports
  (`MiniLang`, `ParseLang`, `EmitLang` — the query module's
  `boru:minilang`, the whole language's `boru:parselang`, and the format
  module's `boru:emitlang`, bind them), or a
  fn value the program passes (`ParseLangFnSigWhy` and its kin are the
  shapes each word takes). A module that exports a mini-language kind
  may give `mini` a compile hook for it, on the importing registry
  (`core.Registry.SetMiniCompileHook`). A host that leaves the set out
  links none of its code.
- **Errors.** `raise "boom"` stops the run: `Run` returns a
  `*core.BoruError` with the code `user_error`, or the code the program
  names (`raise bad_input "expected a list"`, or a spec map whose other
  keys ride on the error's data). A program catches it with basic's `do`
  (`do [raise "boom"] error [dot message]` is `'boom'`), and the error
  set's `get` and `dot` read the caught value's fields.
- **Decimals.** BigDecimal arithmetic rounds to IEEE 754 decimal128, 34
  significant digits half-even, unless `with-decimal` sets the precision
  and rounding for a body: `with-decimal {precision: 5} [0d1.0 div 0d3.0]`
  is `0d0.33333`.
- **The same answers on 32 bits.** An index, a count or a size a program
  gives is tested as the Integer it is before it becomes a Go `int`, so a
  program answers the same where an `int` has 32 bits — `[10 20 30] has
  4294967296` is false there too — and `force-arity` takes no more
  arguments than a signature may declare (`core.MaxArgs`) or the
  function's own longest signature. The module's tests run as linux/386
  binaries in CI (`make test-32bit`), and the module builds, with cgo off,
  for linux on amd64, arm64, 386 and arm, darwin and windows on amd64 and
  arm64, freebsd/amd64, js/wasm and wasip1/wasm: CI compiles every package
  for each (`scripts/tiers.sh`).
- **Go data.** `ValueToAny` converts a value to the Go data a serialiser
  or a Go library takes — a number to a `float64`, a map to a
  `map[string]any`, a list to a `[]any`, an instance to its fields —
  `AnyToValue` converts a decoder's generic output back, and
  `JsonicToValue` converts what the kernel's jsonic parser gives, keeping
  a number's spelling: `42.0` stays a Float. A value or data nested past
  the depth bound converts to one marker for the whole of it, the refusal
  counted; the Strict forms refuse it with `evaluation_limit` instead,
  and a word whose answer is the conversion takes them. The On forms
  continue a walk the caller is making. `FirstCleanLine` is the headline
  of a decoder's diagnostic, its colour escapes taken out.
- **One registry per goroutine**, as with core: a registry is not safe
  for concurrent use, and two registries share nothing a run writes.

## Status

The module is filled by slices: the Boolean and comparison words came
first, the arithmetic words second, the bytes words and the binary
frames third, `raise` with the Error fields, `sort`, `unify` and the
function-value words fourth, `make` and the structural `unpack` fifth,
the type words with `behave` sixth, `inspect` and `canon` seventh, the
flex and XML words eighth, the storage and accessor words ninth, the
array and map words tenth, the list, quote and walk words eleventh, and
the macro words, which a host opts in to, twelfth, the
documentation library `help` thirteenth, the module mechanism
fourteenth, the native-module kit with seven of the utility modules
(package `modules`) fifteenth, and `boru:string-util` and `boru:fmt`,
with the source formatter (package `formatter`), sixteenth, the
conversions between a value and Go data, which the format, query and
struct words share, seventeenth, and `boru:report` and `boru:scry`
eighteenth. Unicode
normalisation needs `golang.org/x/text`, which this module does not
import: here `boru:string-util` has no `normalize` word and refuses a
`norm` option that asks for it, and a host that has a normaliser gives
it one (`modules.StringUtilWith`), as
[lang](https://pkg.go.dev/github.com/boru-lang/boru/lang/go) does with
the [format module](https://pkg.go.dev/github.com/boru-lang/boru/pure/format/go/normalize)'s.
Likewise `boru:scry` lists the modules a program may import only with
the list its host gives it (`modules.ScryWith`). The
words `help` and `describe`, which print, are
[praxis](https://pkg.go.dev/github.com/boru-lang/boru/praxis/go/describe)'s.
The module is at major version zero, and a
release may change its API. It needs Go 1.27 or newer.

MIT licensed; see [LICENSE](https://github.com/boru-lang/boru/blob/main/LICENSE).
