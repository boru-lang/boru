# pure/go — Pure Words CLAUDE.md

The `pure` module (`github.com/boru-lang/boru/pure/go`, package `pure`)
holds boru's **pure words**: the words that compute an answer from their
arguments and change nothing outside the run. It sits beside `basic`,
below `lang`:

```
core/go  ←  pure/go  ←  lang/go  ←  cmd/go
check/go ↗
parser/go (tests only)
```

## The rule is the module's reason to exist (ADR-017)

A word here computes from its arguments and the engine's state only. It
touches no file, environment variable, clock, source of randomness,
socket, process, terminal or stream, and writes no state shared across
the Go process. There is no exemption: a set that cannot keep the rule is
an effectful set and goes to `praxis` (design/CLI-BASE-LAYER.0.md §3.3).

`make purity-gate` (`tools/puritygate`) checks every module under
`pure/`, on every pull request:

1. **Requirements** — its `go.mod` requires the kernel modules (`core`,
   `parser`, `check`), pure modules, and no third-party module the kernel
   does not already require; a family module adds the ones its row in
   `tools/puritygate/families.tsv` names.
2. **Imports** — each non-test Go file imports only the kernel's
   packages, pure packages, the third-party packages its module's row
   in `families.tsv` names (a family's own; for `pure/go`, the kernel's
   decimal library, `apd`), and the standard-library packages on the
   gate's list of those that cannot act (`allowedStd` in
   `tools/puritygate/imports.go`: no `os`, `time`, `math/rand`, `unsafe`,
   `runtime`, `log`, `path/filepath`, `net/…`). The import closure, read
   for this machine, linux/amd64, darwin/arm64 and windows/amd64 with cgo
   on, links no `net`, `net/http`, `os/exec`, `os/signal`,
   `database/sql`, `crypto/tls`, `plugin`, and no cgo.
3. **Calls** — an analyser, run as go vet's vet tool, refuses in non-test
   files what reaches the host (the registry's `Output`, `ErrOutput`,
   `Input`, `Warn`, `OnRegisterHook`, `Capabilities`, `Manager` and
   `SDKCache`, the capability store, and the kernel's functions that
   reach those for their caller); what reaches the process's streams or
   the clock (`fmt.Print…`, `fmt.Scan…`, the built-in `print` and
   `println`, `context`'s deadlines); and any write to a package-level
   variable after initialisation — an assignment, an increment, an
   element, field or slice of it, its address, `delete`/`clear`/`copy`
   into it, an `append` onto it, a pointer-receiver method on it, any
   method of a `sync` or `sync/atomic` value in it. The one shared
   state allowed is a cache
   that cannot change a result, marked on its declaration or the line
   above with `//puritygate:cache <why it cannot change a result>`; a
   mark without a reason, on no package-level variable, or on a variable
   nothing writes is refused. The gate's own tests hold its list of the
   kernel's refused names complete: a new kernel function that reaches
   the host for its caller is refused, or named as the engine's own.
4. **The binaries** — the tier-2 program in `test/go/tiergate` (kernel,
   parser, basic and pure, with two of pure's native modules) is built
   with cgo on, must come out static, and must be within 3 MB of
   tier 1. The tier-3 program (tier 2, the formats, `pure/format/go`,
   and the query languages, `pure/query/go`) must come out static too.

What the analyser cannot see — a write through a copy of a variable's
value held in a local, through a pointer passed on (to a function, or
as the receiver of a method of what the variable points to), or in a
function only `init` calls — the import list keeps small; review is
the rest of the gate.

If a change here seems to need any of these, the word is not pure: it
belongs in `praxis`, not in an exemption.

## What lives here

- `register.go` — `Register` and the sets: `InstallAccessor`
  (`pure/accessor`), `InstallArithmetic` (`pure/arithmetic`, with the
  finishing step `pure/scalar-op-defaults`), `InstallArray`
  (`pure/array`), `InstallBoolean`
  (`pure/boolean`), `InstallBytes` (`pure/bytes`), `InstallComparison`
  (`pure/comparison`), `InstallError` (`pure/error`), `InstallFlex`
  (`pure/flex`), `InstallInspect` (`pure/inspect`), `InstallList`
  (`pure/list`), `InstallMake` (`pure/make`), `InstallMap`
  (`pure/map`), `InstallModule` (`pure/module`), `InstallQuote`
  (`pure/quote`), `InstallSort`
  (`pure/sort`), `InstallStorage`
  (`pure/storage`), `InstallTypes` (`pure/types`), `InstallUnify`
  (`pure/unify`), `InstallUnpack` (`pure/unpack`), `InstallValof`
  (`pure/valof`), `InstallWalk` (`pure/walk`) and `InstallXml`
  (`pure/xml`); and `InstallMacro` (`pure/macro`), the set `Register`
  leaves out, which a host opts in to.
- `arithmetic.go` — `add`, `sub`, `mul`, `div`, `mod`, `pow` and
  `with-decimal`: the per-word numeric towers (`towerOps`), add's String
  concatenation, the check-mode mirrors of a fault, and `CheckedAddInt`
  / `CheckedSubInt`, which lang's calendar arithmetic uses.
- `numeric.go` — the tower's machinery: `numericBinaryHandler` and
  `towerApply`, the operand projections, the decimal contexts
  (`decimal128`, `decimalContext`), and the builders `boru:math-util`'s
  words are made with (`ApdUnaryNative`, `FloatUnaryBigNative`,
  `RoundToIntegralNative`; `modules/math.go`).
- `scalar_ops.go` — the finishing step: each scalar type's arithmetic
  within its type (the String and Atom occurrence package, Bytes,
  Boolean's defined error, a Micron field by field, Qion and Pathon),
  and `MaxStringResultBytes`, the cap on a string one word builds.
- `bytes.go` — the `Scalar/Bytes` type (`TBytes`, `NewBytes`,
  `AsBytes`, `BytesBehavior`) and the Go bridge's `[]byte` conversion,
  installed at package init.
- `bytes_words.go` — the bytes words (`convert`, `slice` and `add` over
  Bytes) and the binary frames: `defineBinaryTypes` (the membership
  types `Binary` and `BinarySpec`, and the constructor
  `refine BinarySpec [layout]` reaches), the layout reader
  (`readBitSegments`, which reads the layout's data and parses nothing;
  ADR-007), the bit codec, `convert Bytes` over a frame, `unpack` and
  `unpack-prefix`. A frame type is a sealed class carrying its layout
  (`core.ClassTypeInfo.BinaryLayout`); `refine`, which defines one, is
  the type set's, and `make` fills one (design/go-modules/BYTES.10.md
  §7). The tests build frame types in Go (`frames_test.go`).
- `boolean.go` — `not`, `and`, `or`, `otherwise`, `xor`, `any`, `all`,
  and `BooleanConnective`, which `boru:logic-util`
  (`modules/logic_natives.go`) uses to build `nand`, `nor`, `iff` and
  `xnor`.
- `compare.go` — `lt`, `gt`, `lte`, `gte`, `cmp`, `tcmp`, `eq`, `neq`,
  `deq` and `between`. The algorithms are the kernel's (`core.LtHandler`
  and the rest); the checker gives the ordering words their checked
  result types (`check.OrderingReturnsFn`).
- `make.go` — `make`'s six signatures over the kernel's handlers
  (`core_make.go`, `core_flex.go`) and their check-mode results: a
  class or Resource construction checked against its schema
  (`check.CheckMakeConstruction`); a scalar one through the kind that
  claims the target (`core.CheckIdealInstantiate`, which runs the
  claiming Ideal's `CheckInstantiate` — a Micron kind's is content's
  `CheckMicronConstruction`), with a `PureInstantiate` kind's
  construction over concrete data run at analysis time; and a node
  conversion's element tag carried as the runtime carries it. A Micron
  kind's constructor is content's, so on a pure-only registry `make`
  refuses one as unsupported.
- `raise.go` — `raise` (a message; a code and a message; a spec map,
  whose other keys ride on the Error value's data), the check-mode
  mirror that flags a raise on the top-level straight line
  (`raiseReturns`, `unconditional_raise`), and `get` and `dot` over an
  Error value (`errorFieldReturns`: `code` is an Atom or None, `message`
  a String, a payload key Any). `get`'s and `dot`'s other receivers are
  the storage set's (`storage.go`).
- `inspect.go` — `inspect` and `canon`. `inspect` answers a map that
  describes a word (its kind — native, defined or unknown — and each
  signature's argument and return type names), a value (its type) or a
  type (its kind and, by kind, its fields, alternatives, child, bounds
  or function shape): the machine-readable counterpart of praxis's
  `describe`. `canon` writes a value as the boru source that reads back
  as it (`core.CanonValueStrict`).
- `sigreturns.go` — `SigReturnNames`, a signature's return type names
  as `inspect` and praxis's `describe` show them: for a native,
  `InferReturns`' guess from the word's name and argument types (the
  per-word table `inferExact`, then the arithmetic, unary-math,
  comparison and boolean families) where it has one; otherwise the
  declared returns, a return's pattern where it carries one.
  Presentation only — dispatch never reads it.
- `flex.go` — `flex`, `node` and `append`. `flex` makes a deep mutable
  copy of a node (a Map becomes a FlexMap, a List a FlexList, an Xml a
  FlexXml) and `node` the deep immutable copy back; `append` adds one
  element, or a List's elements, to a FlexList, a WeakFlexList, a
  FlexXml or a WeakFlexXml in place, and answers the receiver so calls
  chain. A plain node appended is deep-flexed on the way in
  (`core.AdoptIntoFlex`), so a flex tree stays mutable throughout. In
  check mode `flex` of a concrete Map or List mints the shape that
  `set`, `get` and the grow words read and write
  (`check.MintFlexShapeCarrier`, `check.MintFlexListShapeCarrier`), and
  `flex` of a shaped FlexMap clones it. The in-place `set` is the
  storage set's (`storage.go`); the flex `push`, `pop`, `unshift` and
  `shift` are the list set's (`listops.go`).
- `writes.go` — the write rules of a typed or weak container, which the
  flex, storage and list words and the array module's `insert-at`
  share: `AdoptTyped` (a write into a `[:T]`/`{:T}`
  container must conform, and a container written into one is tagged in
  its turn; a flex child keeps its identity), `CheckTypedWrite` and
  `WeakValueMirror` (the check-mode twins of the runtime's type_error
  and weak_value_error), `FlexListShapeWrite` and `FlexGrowReturns` (a
  FlexList's grow words record what they add in its shape), and
  `CopyRefusal` (a word whose deep copy of a value fails — `flex`,
  `node`, `append`, `set`, `push` and `unshift`, and `flatten` and
  `filter`, which snapshot the flex values they keep — refuses a value
  nested past the depth bound with `evaluation_limit`, as every walk
  does, and any other failure with its own code).
- `xml.go` — `xml-elem` (an element's child elements, its text nodes
  left out), `xml-text` (the text of the whole subtree, in document
  order) and `xml-attr` (an attribute's value, by a String or an Atom
  name, or none), over an Xml or a FlexXml. An element's stored fields
  (`tag`, `attr`, `cren`) are read with `get` and `dot`, which are
  the storage set's.
- `types.go` — the type set's words (`typeNatives`): `refine`, the
  uniform type constructor (a bare subtype, a predicate base passed
  through, and through the Ideals a record, a table or a subclass, with
  `gen`'s schema wrap); `class`, `enum`, `typeof`, `is`, `as`,
  `convert` (between the scalar types, the Big leaves with Float's
  opt-in accuracy, an Ideal to a Map or a List), the type algebra
  (`tor`, `tand`, `tnot`, `tany`, `tall`), `teq`, `tis`, `guard`, `base`,
  `pathof` and `istype` (whether a value is, or holds, a type literal);
  and `installIdeals`, which gives the kernel's Object,
  Record and Table Ideals the constructors `refine` reaches. Its
  check-mode results (`asReturns`, `typeofReturns`, the fold of the
  list algebra) are the checker's carriers. `TPartialNatives` makes
  `tpartial`, which `boru:type-util` exports.
- `object_record.go` — the class and record handlers the `class` word
  and the Ideals' constructors call (`classHandler`,
  `objectWithParentHandler`, `recordHandler`, `parseObjectFields`).
- `surface.go` — `surface` and `exposes`: a surface's contract, and a
  type's declared conformance to it (`RenderSpec` spells a gap the way
  lang's help lists a surface's operations).
- `behave.go` — `behave`: the capability slots a type the program
  defines can fill with a function (`behaviors`: compare, canon, nodify,
  unify, truthy, deq, eq, size and make), the `userBehavior` wrapper
  that runs them over the Behavior the type had, and `behaveReturns`,
  which notes a make slot for the check pass.
- `sort.go` — `sort` over a List, and over a Map by value; `SortOrder`,
  the order it sorts by — the kernel's Comparer where the pair has one,
  the print order where it has none, and a refusal (`Err`) for a pair
  past the value-depth bound, where the print would be the marker —
  which the array module's `grade` and `sortby` order by too; and
  `RetainElem`, which keeps a container's `[:T]`/`{:T}` tag on one
  rebuilt from it.
- `unify.go` — `unify`, the kernel's `core.Unify` as a word, and its
  check-time fold when both operands are concrete and foldable
  (`unifyFoldReturns`, `unifyFoldable`, which answers no for a value
  past the depth bound).
- `unpack.go` — the structural `unpack`: the three selector forms over
  a Map or a record (`unpack [names] m`, `unpack all m`,
  `unpack {src: local} m`), each name bound through
  `core.InstallAndRecordDef` (strict on a missing key; a check-mode
  carrier, flagged when the source is proven), and the module forms
  (`unpack 'boru:mod'`, `unpack Export 'boru:mod'`), which resolve
  through `r.Modules.Resolver` — the host's (`NativeResolver`).
  The binary frames' `unpack` is the bytes set's (`bytes_words.go`).
- `valof.go` — `valof`, `apply` (a Function on its stack args, or a
  Reach on a receiver), `rebind`, and `usurp`, `stack-args`,
  `force-arity` and `forward-args`, the function-form companions of the
  `/u`, `/s`, `/N` and `/f` modifiers, each over a function value or a
  name. `apply` marks a 0-arg fn applied (`core.MarkApplied`) rather
  than calling it, so every arity dispatches down the one path
  (lang/go/CLAUDE.md, "Mark, do not call"); `valof` resolves through
  `core.ResolveRef`, the definition `/v` shares.
- `storage.go` — the storage set (`storageNatives`): `get` and `dot`
  (a key, an index or a field, none where it is absent; `dot` quotes a
  bare-word key, `get` evaluates it — `stripQuoteArgs`), `set` (into a
  copy of a Map or a List; in place into a flex node, a Store — copy
  on write — or a class instance), `del` (removes a key where `set`
  writes one) and `context` (the innermost active context's Store),
  over a Map, List or record, a class instance or a Resource, a Store,
  an Xml element, a Module descriptor and None. Its check-mode results
  thread the store shape (`contextReturns`, `setStoreReturnsFn`,
  `getStoreReturnsFn`, `delStoreReturnsFn`, `setFlexMapReturns`) and
  mirror the runtime's refusals (`setClassInstanceReturns`'s
  `sealed_field`). `TypedListResidual` and `TypedMapResidual` keep a
  tagged container's element tag on a copy's check-mode result. A
  Micron's property rows are not here: they are its content kind's,
  and lang adds them.
- `accessor.go` — the accessor set (`accessorNatives`): `getr` and
  `dotr`, the strict reads (`not_found` where `get` reads none; in check
  mode, a miss the store shape or a class schema proves —
  `getrNodeReturns`, `getrObjectReturns`), and `has`, which answers
  whether a key, an index or a field is bound and never raises.
- `module_fields.go` — what `get`, `dot`, `getr`, `dotr` and `has` read
  over a module namespace (the plain Map `import` binds, with the
  kernel's facet) and over the Module descriptor its `$module` names:
  the synthetic `$name` and `$module`, the module-flavored `not_found`,
  and the check-mode raw-export resolution (`moduleNSGetReturns`,
  `moduleNSGetrReturns`). `ModuleExportGet` is how lang's help reads a
  namespace's export, and `moduleNamespaceBound` and
  `moduleNamespaceExport` how the macro words find the kinds the
  `MiniLang`, `ParseLang` or `EmitLang` namespace a program imports
  exports.
- `array.go` — the array words, in two tables, each built by its
  function when called: the array set (`arrayNatives`) — `iota`,
  `range`, `take`, `shed`, `reverse`, and the words that run a body
  over a list, `each`, `for-each`, `fold`, `scan`, `outer` and `inner`
  — and `ArrayModuleNatives`, the specialised words (`shape`,
  `reshape`, `transpose`, `where`, `unique`, `grade`, `at`,
  `insert-at`, `remove-at`, `sortby`, `member`, `group`, `replicate`,
  `expand`, `compress`, `window`, `pairs`, `eachrank`, `foldaxis` and
  the rest), which no set installs: `boru:array-util`
  (`modules/array.go`) registers them into its own registry, and a
  host that offers no `boru:array-util` links none of them. The
  check-mode models of a body
  (`analyseHigherOrderBodyVals`; `AnalyseMultiRunBody`, which lang's
  `boru:rand` uses for a generator body it runs many times) and the
  ReturnsFns that keep a list's element type and length are here too.
- `map_iter.go` — the Map forms of `each`, `for-each`, `fold` and
  `scan` (a quotation body sees an entry's value, a lambda its KeyVal;
  the result keeps the map's keys), and the map set (`mapNatives`):
  `keys` and `vals`. `RunQuotationBody` runs a quotation body over
  given inputs (`walk` runs a hook with it), and `WordErr`
  wraps a body's error with the word's name, but passes a value past
  the depth bound's refusal up as it is.
- `loop_drivers.go` — the LoopDrivers of the collection words: a
  handler builds the driver and exits through `StartLoop`, and the
  engine runs one iteration at a time on the tape (or `DriveLoop`
  drives the same driver from Go). One driver defines a word's
  iteration order, result assembly and error texts (`each: element 0:
  …`) for both. `filter`'s driver is beside `filter`, in `filter.go`.
- `list.go` — the list set (`listNatives`): `slice` (a substring by
  character, or a sublist), `stack` (the stack's top values collected
  into a list), `size`, `flatten`, `filter` and `join`, with `push`,
  `pop`, `unshift` and `shift` in `listops.go` (a new List from a List,
  a FlexList changed in place). They work on the values they are given:
  nothing they answer has been through Go data and back, so `flatten`
  and `filter` keep an atom, a big Integer, a Float's `1.0`, `none`
  and a map's key order as they are.
- `filter.go` — `filter`'s three forms: a Function value called on
  each element or entry, a lens applied to each, and a quotation body
  run on each (its LoopDriver, `filterDriver`, is here too).
- `quote.go` — the quote set (`quoteNatives`): `quote` and `codequote`
  (a value held back from evaluation; a quoted word records what its
  name was bound to), `reach` (a lens over a receiver from a key list),
  `referent` (what a quoted word's name was bound to when it was
  quoted, or, for an atom that recorded nothing, what it is bound to
  now: it only reads the bindings, so it is pure, where `describe`,
  which writes, is praxis's) and `word` (a value that splices where it
  is referenced).
- `walk.go` — the walk set (`walkNatives`): `walk`, an iterative,
  visit-only traversal of any value, its hooks run on every node.
  `ChildrenOf` and `WalkEntry` are the node enumeration lang's emit
  words write a value through.
- `macro.go` — the macro set (`macroNatives`), which `Register` leaves
  out and a host installs with `InstallMacro`: `macro` (a function whose
  operands arrive as the code written; what it answers is spliced where
  it was called), `unquote` and `splice` (its template's escapes,
  refused outside one), `macroexpand`, `gensym`, and `mini`, `parse` and
  `emit`, which expand to a call of a kind the `MiniLang`, `ParseLang`
  or `EmitLang` namespace a program imports exports, or of a fn value of
  the kind's shape (`MiniLangFnSigWhy`, `ParseLangFnSigWhy`,
  `EmitLangFnSigWhy`; `MiniLangFnFilterShaped` says whether a
  mini-language is a filter, whose expansion waits for its subject).
  Their state is the kernel's, per registry: the check pass's table of
  the names bound to a fn carrier (`core.CheckFnCarrierBind`), the count
  that numbers a partial mini-language (`Registry.NextMiniPartial`), and
  the compile hook the module that exports a mini-language kind gives
  `mini` for it (`Registry.SetMiniCompileHook`).
- `help/` — the documentation library (package `help`): each word's
  entry, one list per `help_*.go` file (`entrySets`, indexed into
  `registry` as the package initialises), the categories, the module
  catalog, the overview, and `Format` and `FormatDynamic`, the renderers
  praxis's `describe`, the CLI and the language server use.
  `examples_gen.go` is `cmd/go/genhelp`'s output: each generated
  example's result, computed on the default registry at build time. A
  word defined after startup has no row there; praxis's `describe`
  computes its examples on the describing engine and the registry keeps
  them (`core.Registry.HelpExamples`), handing them to `FormatDynamic` in
  `FuncInfo.Results`. An example whose result documents nothing (an
  `undefined_word`, say) is not kept, so the next describe evaluates it
  again. The words `help` and `describe` are praxis's
  (`praxis/go/describe`): they print, and `describe` loads a module.
- `module.go` — the module set (`moduleNatives`): `module`, `import`'s
  signatures and the top-level `export`. `RunModuleBody` runs a body as
  a module, on the registry the host's `Modules.NewBody` builds (a
  body is refused with `module_error` without one), with the
  collecting `export` registered there, and answers the module's
  descriptor; `RunModuleBodyCover` also tags the body for a coverage
  run. The importer's streams and observe hooks are not the module
  words' to pass on — a pure word reaches neither, and the purity gate
  refuses one that does — so the host's `NewBody` gives them, and a
  check pass's discarded output with them. The top-level `export` is
  a no-op that, in a check pass, records the names it would publish
  as used. `NewModuleNamespace`
  is the value an import binds for one export: a plain Map over the
  module's own export map, with the kernel's module-namespace facet.
- `module_import.go` — `import`'s forms: a module value, an inline
  body, all of a module's namespaces, a renamed subset or its one
  namespace under a new name. A `boru:` module comes through the
  registry's resolver (`Modules.Resolver`, which `NativeResolver`
  makes); a file, a data file or a bare module name through its
  loader (`Modules.Loader`, a `core.ModuleLoader`), since finding and
  reading a file is an effect; without the one an import needs, it is
  refused with `import_error`. Binding the exports (`installExports`)
  carries the module's word extensions into the importer, links the
  debug parent and adopts the types the module minted that its
  exports reach. In a check pass an import loads the module for its
  export names, and a refusal the run would raise at a top-level
  import (a policy denial, an import cycle) is a diagnostic there.
- `native_module.go` — the native-module kit. `NativeModule` is a
  module written in Go that a program imports by name: its builder,
  and its words' documentation and examples. `Resolve` builds one for
  an importer and stamps each export with its provenance, docs and
  examples; `NativeResolver` is the resolver a host installs to offer
  some (`UnknownNativeModule` is its refusal). The scaffold a builder
  is made of: `ModuleHome` (a registry of the module's words and
  nothing else), `WrapNative`, `WrapNatives`, `Wrap` and `WrapTyped`
  (the exports, whose invariants are stated beside them),
  `NativeDesc`, `BuildNative` and `DelegatingModule`.
- `modules/` — eleven native modules (package `modules`, from
  `lang/go/modules` and `lang/go/native`): `boru:array-util`,
  `boru:bin-util`, `boru:fmt`, `boru:fn-util`, `boru:logic-util`,
  `boru:math-util`, `boru:matrix-util`, `boru:report`, `boru:scry`,
  `boru:string-util` and `boru:type-util`. Each is made by the function
  of its namespace's name (`MathUtil` in `modules.go`), its builder and
  words are in files of its own (`math.go`), and its docs and examples
  in `docs_*.go`; `All` lists the eleven, and lang's resolver answers
  from it. `boru:scry` lists the native modules a program may import
  only with the list its host gives it: `Scry()` has no `modules` word,
  and a host offers `ScryWith(names)`, as lang does with its own list
  (`lang/go/modules/scry_host.go`). Its words are made by
  `SelfKnowledge`, which praxis's `boru:debug` (`praxis/go/modules/debug`)
  uses for its deprecated copies of them.
  `boru:string-util` normalises no Unicode by itself — that needs
  `golang.org/x/text`, which pure may not import (ruling 10):
  `StringUtil()` has no `normalize` word and refuses a `norm` option
  that asks for normalisation (`string_option_error`), and a host with
  a normaliser offers `StringUtilWith(norm)`, as lang does with the
  format family's (`pure/format/go/normalize`). `pad` pads
  a value that is not a string by the text `concat` joins it by
  (`padText`). `boru:matrix-util` mints its Tensor types
  on each import's home and adopts them into the importer;
  `FnUtil.memoize`'s cache is its wrapper's, behind a mutex.
- `formatter/` — the source formatter behind `boru fmt` and
  `boru:fmt` (package `formatter`, from `lang/go/formatter`): the
  layout rules, written in boru (`fmt-rules.boru`), and the processor
  that applies them to the parser's token stream. It builds nothing at
  init (`TestNothingBuiltAtInit`): a host that imports package
  `modules` for other modules pays nothing for it. Its two caches, the
  padding run and the compiled stylesheet, carry the purity gate's
  cache mark; a test of boru:fmt's failing build gives the build a
  failing stylesheet check (`buildFmtOver`), not the formatter a
  failure.

The module is filled by slices (design/CLI-BASE-LAYER.0.md §3.6). Each
slice moves a group of words out of `lang/go/native` whole, with its
tests, and `lang`'s `langSets` lists the new set where the old one was.
A slice that moves a native module moves it from `lang/go/modules` into
`modules/`, as a function, and adds it to `All`, which lang's resolver
answers from.

## Conventions

- Everything in `lang/go/CLAUDE.md` (argument ordering, registry
  bindings, helper API discipline, panic prevention, negative-test
  pairing) applies here unchanged. Word files name the kernel's
  identifiers qualified (`core.TBoolean`); there is no alias file.
- A decimal context is a value of the package's own, never apd's
  package variable through a pointer method: `decimalWith` copies
  `apd.BaseContext` and sets the precision and rounding. The gate
  refuses a pointer method on a package-level variable, which could
  write it; an apd operation reads its context and never writes it, so
  the one `decimal128` serves every registry.
- Nothing in `help` writes a package variable after initialisation,
  which the gate refuses: a word's entry is an element of its file's
  list, never registered by a call, and a new file's list joins
  `entrySets`. A word entered twice fails `TestEachWordHasOneEntry`; a
  registered word with no entry fails lang's
  `TestEveryWordHasDescribeDocs`.
- A set is installed once per registry, under its name
  (`core.Registry.Install`), and needs no other set to register. A set
  that needs another installs it through `Install` itself.
- A set `Register` leaves out — the macro set — is one a host opts in
  to. Its table is built by a function its `Install…` calls
  (`macroNatives`), never a package variable: a variable built by calls
  is built at init, which would keep every handler linked; built when a
  host installs the set, a host that does not links none of its code.
  The tier-2 program opts in, under the tier gate's bound. The tests
  name the opt-in sets in `optInSets` (`register_test.go`): `everySet`
  is them and `Register`'s, and the spec rows run with them installed
  beside `Register`'s.
- The default registry does not change when words move here: the same
  words and, per word, the same ordered signatures
  (`lang/go/native` `TestFnModelEquivalence` and its golden file), and
  the whole langspec corpus passes.
- Each set passes its own spec rows on a registry with nothing else
  (`spec_test.go`): the rows of its corpus files that use only the
  kernel's words and these sets'. A row that reaches a word from
  elsewhere is passed over; one refused for a word of these sets fails.
  `slice` is shared: the bytes set holds its Bytes signatures and the
  language the rest, so outside `bytes.tsv` a row refused because it has
  no signature here for its arguments is passed over too; so are `get`
  and `dot`, whose Error signatures are the error set's, outside
  `error.tsv`. `convert` is wholly here: the bytes set holds its Bytes
  signatures and the type set the rest. A row refused because a
  word it names (`usurp if`) or a sugar it uses has no binding here
  reaches elsewhere too. A row refused for a word the whole language
  binds — lang's signature table (`fnmodel_equivalence.golden`) names
  them — is passed over even when its expected error matches the
  refusal by accident (`def answer 42  nope/v` expects nope's
  `undefined_word`; here def's is raised). Two more rows reach another
  layer: one that makes a Micron (the kind's constructor is content's,
  so `make` refuses the kind here as unsupported; `madeElsewhere`) and
  one that unpacks or imports a native module package `modules` does
  not hold, or imports a file (the language's other modules and the
  loader are the host's; `resolvedElsewhere`). The rows run with
  `modules.All()` behind the resolver, so the eleven modules' own spec
  files run here too; a row that asks `boru:string-util` for Unicode
  normalisation — `StringUtil.normalize`, or a `norm` option — or names
  `Scry.modules` is the host's (`normalisedElsewhere`,
  `namesHostMember`).
- A native module builds every table it has — its words, its exports,
  its docs and examples — in a function, never in a package variable:
  a variable built by calls is built at init, which would link every
  module into every host that imports the package, where a host links
  only the modules it names. `TestNoPackageVariables` (`modules/`)
  refuses one. The modules' tests run on pure's sets with the eleven
  behind import (`testRegistry`, `moduleRegistry`), bind a name from
  Go where a program would `def` it (`bindSrc`), and
  `TestDocsAndExamples` holds every export to an entry and examples.
- Tests that read outside the module ask for the path through
  `fromRepo` (`fromrepo_test.go`), so they skip in a module cache.
- The macro words' tests bind stand-ins of their own (`macroReg`,
  `macro_test.go`): a mini-language, a parser and an emitter are fns
  bound as the fields of a `MiniLang`, `ParseLang` and `EmitLang`
  namespace (`testModuleNamespace`) and as plain names, so `mini`,
  `parse` and `emit` meet both a kind and a fn value. The modules that
  hold the kinds are elsewhere — `boru:parselang` is lang's,
  `boru:emitlang` the format family's (`pure/format/go/modules`) and
  `boru:minilang` the query family's (`pure/query/go/modules`) — and
  the tests of their kinds are theirs.
- The type words' tests have no `def` or `fn`: they name a type and
  build a function value in Go, as those words would — `defType`,
  `fnOf`, `fnParams` and `behaveOn` (`types_helpers_test.go`); a body
  that leaves nothing behind uses the tests' own `drop` (`dropReg`).
  Programs that need the whole language stay in `lang/go/native`, and
  read a wrapper through the kernel's interfaces
  (`core.StrictFormatter`, `core.FormatDelegating`, …), not its fields.
- An index, a count or a size a program gives is an Integer: test it as
  the `int64` it is against its bounds, then narrow it to an `int`
  (`listIndex`, `clampRange`) — never the other way round, which wraps
  2^32 to 0 where an `int` has 32 bits. A count that sizes an allocation
  or a loop is bounded before it is used (`maxArrayElems`,
  `MaxStringResultBytes`, `maxFrameBits`, `core.MaxArgs`, the matrix
  module's `maxMatrixElems`). The tests run as linux/386 binaries (`make
  test-32bit`), and each word that takes such an Integer has a case past
  2^31 beside one in range (`array_integers_test.go`, `integers_test.go`,
  `modules/integers_test.go`).
- The coverage gate (ADR-008) measures this module through the merged
  cross-suite profile, so lang's suites cover statements here as they
  cover core's.
