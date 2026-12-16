// Package pure holds boru's pure words: the words that compute an answer
// from their arguments and change nothing outside the run.
//
// That is the package's rule, and it holds for every word it will ever
// have. A word here computes from its arguments and the engine's state
// only. It touches no file, environment variable, clock, source of
// randomness, socket, process, terminal or stream, and no state shared
// across the Go process. A word that has to act on the world — print,
// read a file, ask the time — belongs to the language's effectful words,
// not here. `make purity-gate` holds the module to the rule: what it
// requires, what its packages import and link, and what they call.
//
// The words come in sets, which a host may install alone, together or in
// any order; [Register] installs all but the macro set, which a host opts
// in to, and each is installed once per registry:
//
//   - [InstallAccessor]: getr and dotr, the strict reads, which refuse a
//     missing key or field, an index out of range or a None parent with
//     not_found where get and dot answer none; and has, which answers
//     whether a key, an index or a field is bound;
//   - [InstallArithmetic]: add, sub, mul, div, mod, pow and with-decimal
//     over the numeric tower (Integer, BigInteger, BigDecimal, Float), and
//     add's String concatenation. Its finishing step, run when the
//     registry is marked ready, gives the six words their arithmetic
//     within a type: String and Atom, Bytes, two Microns of one kind
//     field by field, and Boolean's, which is a defined error;
//   - [InstallArray]: iota and range, lists of integers; take, shed and
//     reverse; and the words that run a code body over a list — each,
//     which maps it over the elements, for-each, which runs it on each
//     for its effects, fold and scan, which reduce the elements with an
//     accumulator and answer the last or every one, outer, which applies
//     it to every pair drawn from two lists, and inner, the generalised
//     inner product. each, for-each, fold and scan take a Map too, and
//     keep its shape;
//   - [InstallBoolean]: not, and, or, otherwise, xor, any and all;
//   - [InstallBytes]: convert between Bytes and a String (its UTF-8) or a
//     List of byte values, slice and add over Bytes, and the binary
//     frames — the types Binary and BinarySpec, convert Bytes over a
//     frame, unpack and unpack-prefix. A program defines a frame type with
//     the type set's refine (`def Header (refine BinarySpec [layout])`)
//     and makes a frame with make;
//   - [InstallComparison]: lt, gt, lte, gte, cmp, tcmp, eq, neq, deq and
//     between;
//   - [InstallError]: raise, which stops the run with a boru error that
//     the language's `do [body] error [handler]` catches, and get and dot
//     over an Error value's fields (its code, its message, and the keys a
//     raise's spec map carried);
//   - [InstallFlex]: flex, which copies a Map, a List or an Xml into its
//     mutable twin (a FlexMap, a FlexList, a FlexXml); node, which copies
//     one back; and append, which adds one element, or a List's
//     elements, to a FlexList or a FlexXml (or its weak form) in place
//     and answers it. A plain Map or List appended is made flexible too,
//     and a write into a typed container must conform to its element
//     type;
//   - [InstallInspect]: inspect, which answers a map describing a word
//     (its kind and signatures), a value or a type (its kind and, by
//     kind, its fields, alternatives, child, bounds or function shape),
//     and canon, which writes a value as the boru source that reads back
//     as it;
//   - [InstallList]: slice, a substring by character or a sublist; stack,
//     the stack's top values collected into a list; size, a value's
//     natural size; flatten, the lists inside a list spliced into it;
//     filter, the elements of a list or the entries of a map a predicate
//     keeps; join, the texts in a list joined into a string; and push,
//     pop, unshift and shift, a list grown or shrunk at either end (a new
//     List from a List, a FlexList in place). They work on the values they
//     are given, so what flatten and filter keep is kept as it is: an
//     atom, a big Integer, a Float's 1.0, none, a map's key order;
//   - [InstallMacro], the set [Register] leaves out: the words with which
//     a program writes code. macro builds a macro, a function whose
//     operands arrive as the code written and whose answer is spliced
//     where it was called; unquote and splice are its template's escapes,
//     refused outside one; macroexpand answers an expansion without
//     running it; and gensym mints a name no program's collides with.
//     mini, parse and emit expand to a call of a mini-language, a parser
//     or an emitter: a kind a module exports into the namespace a program
//     imports (MiniLang, ParseLang, EmitLang), or a fn value the program
//     passes. The module that exports a mini-language kind may give mini a
//     compile hook for it on the importing registry
//     (core.Registry.SetMiniCompileHook). A host that does not install
//     the set links none of its code;
//   - [InstallMake]: make, which builds a value of a type from data — a
//     scalar from its text, an instance of a class or a Resource, a record
//     or a table from a map, a FlexMap or FlexList copied from a node and a
//     Map or List back — with an options map where the target takes one.
//     A Micron is built by its kind's constructor, which basic's content
//     package installs: on a registry without it, make refuses a Micron
//     kind as a target it cannot build;
//   - [InstallMap]: keys and vals, a Map's keys and its values as lists,
//     in insertion order;
//   - [InstallModule]: module, which runs a body as a module, on a
//     registry of its own, and answers it; export, which publishes a
//     namespace of a module body's names; and import, which binds a
//     module's namespaces — a module value's, an inline body's, a native
//     module's through the host's resolver, or a file's through the
//     host's loader. The registry a body runs on is the host's too
//     (core.ModuleRegistry's NewBody, Resolver and Loader): reading a file
//     is an effect, and the words a module body may use, and what of the
//     importer's it may reach (its output, say), are the host's to choose;
//   - [InstallQuote]: quote and codequote, which hold a value back from
//     evaluation (a quoted word records what its name was bound to);
//     reach, a lens over a receiver from a key list; and word, a value
//     that splices where it is referenced;
//   - [InstallSort]: sort, which orders a List, or a Map by its values, in
//     the values' natural order;
//   - [InstallStorage]: get, which reads a key, an index or a field and
//     answers none where it is absent, and dot, its twin for a bare-word
//     key, which the `.` sugar lowers to; set, which writes one — into a
//     copy of a Map or a List, in place into a flex node, a Store or a
//     class instance; del, which removes one; and context, the Store of
//     the innermost active context. A write into a container with an
//     element type must conform to it;
//   - [InstallTypes]: the type words — refine, class, enum and surface,
//     which build types; typeof, is and as; exposes; the type algebra
//     (tor, tand, tnot, tany, tall), teq and tis; guard, base and pathof;
//     istype, whether a value is or holds a type literal; convert, between
//     the scalar types; and behave, which gives a type
//     the program defines a capability of its own (an order, a canonical
//     text, an equality, a size, a constructor) from a function. It gives
//     the kernel's Object, Record and Table Ideals the constructors refine
//     reaches;
//   - [InstallUnify]: unify, the kernel's structural unification as a
//     word;
//   - [InstallUnpack]: the structural unpack, which binds entries of a Map
//     or a record as words in the current scope — the ones named
//     (`unpack [a b] m`), every one (`unpack all m`), or each under a name
//     of its own (`unpack {a: x} m`) — and a module's exported words
//     without their namespace (`unpack 'boru:math-util'`), through the
//     module resolver the host installs on the registry
//     (core.Registry.Modules); the binary frames' unpack is the bytes
//     set's;
//   - [InstallValof]: the words over function values — valof, apply,
//     rebind, and usurp, stack-args, force-arity and forward-args, which
//     wrap a function so it dispatches as the /u, /s, /N and /f modifiers
//     say;
//   - [InstallWalk]: walk, a visit-only traversal of any value, which
//     runs a hook on every node, depth- or breadth-first, and answers the
//     value it was given;
//   - [InstallXml]: xml-elem, xml-text and xml-attr, which read an Xml or
//     a FlexXml: its child elements, the text of its subtree, and an
//     attribute's value.
//
// The package holds the Bytes type too ([TBytes], [NewBytes], [AsBytes]),
// which the bytes words make, slice and join, and on which the arithmetic
// words' finishing step computes within the type. Importing the package
// teaches the kernel's Go bridge the type: core.FromNative makes a []byte
// a Bytes value, and core.ToNative a Bytes value a []byte, each a copy.
//
// [SortOrder] is the order sort sorts by, and the array module's grade
// and sortby order by it too; [RetainElem] keeps a list's or a map's
// element type on a container built from it. [AdoptTyped],
// [CheckTypedWrite], [WeakValueMirror], [FlexListShapeWrite] and
// [FlexGrowReturns] are the write rules of a typed or weak container, at
// run time and in the check pass, which the flex and storage words and
// the array module's insert-at share with the list set's push and unshift
// and the whole language's setpath.
// [ReTagContainer] and [TypedMergeOperand] give a container rebuilt from
// a typed operand that operand's element type, [TypedListResidual] and
// [TypedMapResidual] keep it on a copy's check-mode result, and
// [ModuleNSFields] and [ModuleExportGet] read a module namespace's
// fields. [ParseLangFnSigWhy], [MiniLangFnSigWhy] and [EmitLangFnSigWhy]
// are the contracts a fn value meets to serve parse, mini and emit, and
// [MiniLangFnFilterShaped] says whether a mini-language is a filter, whose
// expansion waits for its subject.
// [CopyRefusal] refuses a value that flex, node, append, set, push,
// unshift, flatten or filter cannot copy: one nested past the depth
// bound with evaluation_limit, as every word that walks one refuses it.
// [RunModuleBody] and [RunModuleBodyCover] run a module body as module
// does, and answer its descriptor, which a host's loader answers for a
// file; [NewModuleNamespace] is the value import binds for one export.
// [ArrayModuleNatives] makes the specialised array words — shape,
// reshape, where, grade and the rest — which no set installs: they are
// boru:array-util's (package modules), on the module's own registry.
// [AnalyseMultiRunBody] is the check pass's model
// of a body a word runs any number of times, as each's is;
// [RunQuotationBody] runs a quotation body over the values it is given,
// as the map forms and walk's hooks run theirs; and [WordErr] names the
// word a body failed in, and passes a value past the depth bound's refusal
// up as it is. [ChildrenOf] and [WalkEntry] are a value's ordered children
// as walk visits them, through which the whole language's emit words
// write a value.
// [ValueToAny] converts a value to the Go data a serialiser or a Go library
// takes, [AnyToValue] converts a decoder's generic output back, and
// [JsonicToValue] converts what the kernel's jsonic parser gives, keeping a
// number's spelling; [FirstCleanLine] is the headline of a decoder's
// diagnostic. The format readers and writers, the struct words, the query
// words and a host's own words share them. A value or data nested past the
// depth bound converts to one marker for the whole of it, counted;
// [ValueToAnyStrict] and [AnyToValueStrict] refuse it with
// evaluation_limit, and [ValueToAnyOn] and [AnyToValueOn] continue a walk
// their caller is making.
//
// The package is filled by slices: so far the Boolean, comparison,
// arithmetic and bytes words, raise and the Error fields, sort, unify, the
// function-value words, make, the structural unpack, the type words,
// inspect and canon, the flex and XML words, the storage and accessor
// words, the array and map words, the list words, the quote words and
// walk, the macro words, the help library (package help), the module
// words, and the native-module kit ([NativeModule], [NativeResolver]) with
// nine of the language's modules (package modules), boru:string-util and
// boru:fmt among them, the source formatter (package formatter), and the
// conversions between a value and Go data. The
// whole language, github.com/boru-lang/boru/lang/go, gives
// boru:string-util a Unicode normaliser — the format module's
// (github.com/boru-lang/boru/pure/format/go/normalize), over
// golang.org/x/text, which this module does not import; it holds help
// and describe, which print, and the loading of a module from a file.
// The whole language installs these sets among its own; it adds the
// storage and accessor words' rows for a Micron, whose properties are its
// content kind's, and its boru:time-util module adds calendar arithmetic
// to add, sub, div and mod.
//
// # Use
//
//	r, err := core.NewRegistry()
//	if err != nil {
//		return err
//	}
//	if err := pure.Register(r); err != nil {
//		return err
//	}
//	// …the host's own words…
//	r.InitRootContext()
//	r.MarkReady()
//	program, err := parser.Parse(`(3 lt 5) and ("b" gt "a")`)
//	if err != nil {
//		return err
//	}
//	out, err := core.NewTop(r).Run(program)
//
// # Dependencies
//
// The package depends on the kernel (github.com/boru-lang/boru/core/go),
// on the static checker (github.com/boru-lang/boru/check/go), which gives
// the words their checked result types, on the parser
// (github.com/boru-lang/boru/parser/go), whose number spellings
// [JsonicToValue] keeps, and on two libraries the kernel links already:
// its decimal library (github.com/cockroachdb/apd/v3), which BigDecimal
// arithmetic computes with, and the data types of the jsonic parser its
// parser is built on (github.com/tabnas/jsonic/go). It requires no
// third-party module the kernel does not, and links no network code: a
// binary built on the kernel, the parser and these words is statically
// linked even when cgo is on.
//
// # Concurrency
//
// A registry is not safe for concurrent use. Give each goroutine a
// registry of its own, as with the kernel alone: two registries share
// nothing a run writes.
package pure
