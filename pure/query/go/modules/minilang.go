package modules

import (
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/antchfx/xpath"
	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
	"github.com/itchyny/gojq"
)

// The boru:minilang module — the MiniLang namespace of embedded
// mini-languages behind the `mini` macro word. See design/MINILANG.5.md.
//
// Every mini-language <name> is exported under the partitioned key
// `lang_<name>` and carries the STANDARD minilang signature:
//
//	MiniLang.lang_<name> : [ src:String opts:Map …inputs ] [ …outputs ]
//
// sig[0] is the minilang source text, sig[1] the named parameters
// (`{}` when the caller gave none), and any further positions are
// kind-declared inputs that a `mini` call site fills from the STACK
// (the expansion's trailing `end` stops forward collection). The
// `mini` word expands `mini <kind> <src> <opts?>` to
// `MiniLang.lang_<kind> <src> <opts> end`; the desugared call is
// always equivalent.
//
// The kind namespace is FIXED: the built-in kinds below are the whole set,
// and registration was removed (`MiniLang.register` and
// `MiniLang.register-compiled` survive one release as tombstones raising
// mini_registry_frozen). Custom mini-languages are Function VALUES —
// `mini <fn> <src>`, a def-bound name, or a Go-built NewMiniLangFn value —
// which are lexically scoped instead of sharing one flat namespace.
//
// Out-of-band exports (no `lang_` prefix — never reachable via `mini`):
//
//	MiniLang.register           — TOMBSTONE: raises mini_registry_frozen
//	MiniLang.register-compiled  — TOMBSTONE: raises mini_registry_frozen
//	MiniLang.kinds              — list the (fixed) kind atoms

// miniLang is what the words of one build of boru:minilang share: what
// its host gave it, the caches of the patterns its kinds compile, and the
// jq compiler's options, which withhold the functions that read the
// machine.
type miniLang struct {
	host  MiniLangHost
	re    *compiledCache[*regexp.Regexp] // re's patterns
	gex   *compiledCache[*regexp.Regexp] // gex's globs, translated
	xpath *compiledCache[*xpath.Expr]    // xp's and sp's expressions
	jq    *jqCompiler
}

// miniBuild returns the builder of boru:minilang with what host gives it:
// each import builds the module afresh, with caches of its own.
func miniBuild(host MiniLangHost) func(parent *core.Registry) (core.ModuleDesc, error) {
	return func(parent *core.Registry) (core.ModuleDesc, error) {
		initModule, err := gojq.Parse(jqInitSource)
		if err != nil { //covergate:allow jqInitSource is a constant, which gojq parses on every call (TestJqInitSourceParses), so the error is unreachable
			return core.ModuleDesc{}, err
		}
		return newMiniLang(host, initModule).build(parent)
	}
}

// newMiniLang is what one build of boru:minilang shares: what host gives
// it, empty caches, and a jq compiler over initModule, jqInitSource
// parsed.
func newMiniLang(host MiniLangHost, initModule *gojq.Query) *miniLang {
	return &miniLang{
		host:  host,
		re:    newCompiledCache(regexp.Compile),
		gex:   newCompiledCache(gexCompile),
		xpath: newCompiledCache(xpath.Compile),
		jq:    newJqCompiler(host.Jq, initModule),
	}
}

// build makes boru:minilang for parent: the FIXED built-in kinds and the
// out-of-band framework words (run-re, kinds, the tombstones), on the
// module's home.
func (ml *miniLang) build(parent *core.Registry) (core.ModuleDesc, error) {
	home, err := pure.ModuleHome("boru:minilang")
	if err != nil { //covergate:allow ModuleHome with no natives fails only when core.NewRegistry does, on the process's init-time tables, which the importing registry's own construction proved sound (§modules)
		return core.ModuleDesc{}, err
	}
	// Compiled carriers escape to the importer (the hook splices them
	// into the parent's tape), so the mint draws its ID from the
	// importing tree's counter.
	home.Types.AdoptSeqFrom(parent.Types)
	tMini := home.Types.MintType("MiniLangCompiled", core.TIdeal)
	exports := core.NewOrderedMap()
	// langs collects the FIXED built-in kinds by NAME (a Map) — re, bf, gex,
	// math, hb, bb, micron, m, jp, jq, xp, sp — so no per-kind lang_<name>
	// key is hard-coded at the registration sites. Once every kind is
	// registered its FnDef is published into exports under the partitioned
	// lang_<name> key in ONE place (below), keeping MiniLang.kinds pinned to
	// the insertion order (module-minilang.tsv). The exotic wiring a couple of
	// kinds also need — re's compile hook + run-re consumer, micron's
	// tombstone — stays out-of-band on exports, unchanged.
	langs := core.NewOrderedMap()

	// mintMiniFnType mints the NAMED member type for a filter kind's
	// partially-applied Function and exports it under the capitalized
	// kind name (`MiniLang.Re`, `MiniLang.Gex`, …). The member
	// predicate matches any Function whose FnDefInfo carries the
	// kind's MiniKind tag — Parent stays TFunction, so every existing
	// fn-value code path is untouched, while `is` and typed fn params
	// ([m:Rex] after `def Rex MiniLang.Re`) dispatch on the specific
	// kind. Per-import mint, like MiniLangCompiled above (and the
	// boru:io StreamKind precedent for exported member types). typeof
	// still reports Function — the member type is a constraint, the
	// same convention DepScalar types follow. The built-in kind set is
	// name-disjoint, so each name is set once.
	mintMiniFnType := func(kind string) {
		name := strings.ToUpper(kind[:1]) + kind[1:]
		// The standard member-type path: since ADR-011 collapsed
		// Word/__FN into Type/Function, EVERY fn value (def-bound
		// partials included) conforms to TFunction, so MintMemberType's
		// parent gate admits them.
		t := home.Types.MintMemberType(name, core.TFunction,
			func(v core.Value) bool {
				info, ok := v.Data().(*core.FnDefInfo)
				return ok && info.MiniKind == kind
			})
		exports.Set(name, core.NewTypeLiteral(t))
	}

	// Wrapper params are UNNAMED — the trivial-delegation short-circuit
	// requires Body=[Word(inner)] with all-unnamed Params (named params
	// would route through CallBoru name-binding and starve the inner
	// native). See pure.Wrap.
	stdPrefix := []core.FnParam{
		{Type: core.TString}, // src
		{Type: core.TMap},    // opts
	}
	withInput := func(t *core.Type) []core.FnParam {
		return append(append([]core.FnParam{}, stdPrefix...), core.FnParam{Type: t})
	}

	// ---- kind: re — Go regular-expression match -----------------------
	// [src opts subject:String] → [Map] with the match structure
	// {ok ms fst lst n}; each match is {m i e g} (text, rune start/end,
	// capture groups — an unmatched group is none). opts: {limit:I}
	// caps the number of matches (default all).
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-re",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString, core.TMap, core.TString},
			Returns:    []*core.Type{core.TMap},
			ReturnsFn:  miniReShapeReturns,
			BarrierPos: -1,
			Impl:       core.Go(ml.reHandler),
		}},
	})
	langs.Set("re", wrapMini("minilang-re", home, []*core.Type{core.TMap}, withInput(core.TString)))

	// ---- compiled re: the `run-re` consumer + the expansion-time hook -----
	// `run-re` takes the precompiled carrier (sig position 0) + opts + the
	// stack subject; the `re` compile hook (registered on parent below)
	// compiles the pattern at the call site and splices a run-re call.
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-run-re",
		Signatures: []core.Signature{{
			Args:       []*core.Type{tMini, core.TMap, core.TString},
			Returns:    []*core.Type{core.TMap},
			ReturnsFn:  miniReShapeReturns,
			BarrierPos: -1,
			Impl:       core.Go(miniRunReHandler),
		}},
	})
	exports.Set("run-re", wrapMini("minilang-run-re", home, []*core.Type{core.TMap},
		[]core.FnParam{{Type: tMini}, {Type: core.TMap}, {Type: core.TString}}))
	parent.SetMiniCompileHook("re", ml.reCompileFor(tMini))
	mintMiniFnType("re")

	// ---- kind: bf — brainfuck ------------------------------------------
	// Filter form  [src opts input:String] → [String]: the stack value is
	// the `,` input stream. Generator form [src opts] → [String]: input
	// comes from opts.in (default ""). opts: {in:S, steps:I} — steps is
	// the execution budget (default 1e6; exceeding it raises rather than
	// hanging). The run's context ends a program however large the budget
	// it was given (runBrainfuck looks at it every bfPollEvery steps).
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-bf",
		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TString, core.TMap, core.TString},
				Returns:    []*core.Type{core.TString},
				BarrierPos: -1,
				Impl:       core.Go(miniBfHandler),
			},
			{
				Args:       []*core.Type{core.TString, core.TMap},
				Returns:    []*core.Type{core.TString},
				BarrierPos: -1,
				Impl:       core.Go(miniBfHandler),
			},
		},
	})
	langs.Set("bf", wrapMini("minilang-bf", home, []*core.Type{core.TString}, withInput(core.TString), stdPrefix))

	// ---- kind: gex — glob-expression selector -------------------------
	// [src opts subject:Any] → [Any]. gex is a SELECTOR (gex's `.on`), not
	// a match-extractor like `re`: a List subject is filtered to matching
	// elements, a Map to entries whose key matches, and a scalar returns
	// itself when it matches or None otherwise. The pattern is anchored
	// (whole-subject), with `**`/`*?` for a literal `*`/`?`. See gex.go.
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-gex",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString, core.TMap, core.TAny},
			Returns:    []*core.Type{core.TAny},
			ReturnsFn:  miniGexShapeReturns,
			BarrierPos: -1,
			Impl:       core.Go(ml.gexHandler),
		}},
	})
	langs.Set("gex", wrapMini("minilang-gex", home, []*core.Type{core.TAny}, withInput(core.TAny)))
	mintMiniFnType("gex")

	// ---- kind: math — traditional maths formula evaluator --------------
	// [src opts] → [Number]. Evaluate a formula like `x*y-z^2` (operators
	// + - * / % ^, unary +/-, parens) whose variables are bound by the
	// named params (opts). Backed by the tabnas/expr Pratt parser; numeric
	// coercion follows boru's integer/float domain rules. See math.go.
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-math",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString, core.TMap},
			Returns:    []*core.Type{core.TNumber},
			BarrierPos: -1,
			Impl:       core.Go(miniMathHandler),
		}},
	})
	langs.Set("math", wrapMini("minilang-math", home, []*core.Type{core.TNumber}, stdPrefix))

	// ---- kind: hb — hex Bytes literal ----------------------------------
	// [src opts] → [Bytes]. `+hb/deadbeef/` (≡ mini hb 'deadbeef') decodes
	// an even-length hex string to a Bytes constant. Whitespace and `_` in
	// the source are ignored, so `+hb/de_ad_be_ef/` groups for readability.
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-hb",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString, core.TMap},
			Returns:    []*core.Type{pure.TBytes},
			BarrierPos: -1,
			Impl:       core.Go(miniHexBytesHandler),
		}},
	})
	langs.Set("hb", wrapMini("minilang-hb", home, []*core.Type{pure.TBytes}, stdPrefix))

	// ---- kind: bb — binary Bytes literal -------------------------------
	// [src opts] → [Bytes]. `+bb/01001100/` decodes a string of 0/1 bits
	// (a multiple of 8, MSB-first per byte) to a Bytes constant. Whitespace
	// and `_` are ignored, so `+bb/01001100_11110000/` groups for clarity.
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-bb",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString, core.TMap},
			Returns:    []*core.Type{pure.TBytes},
			BarrierPos: -1,
			Impl:       core.Go(miniBinBytesHandler),
		}},
	})
	langs.Set("bb", wrapMini("minilang-bb", home, []*core.Type{pure.TBytes}, stdPrefix))

	// ---- kind: micron (short form: m) — Micron literal ------------------
	// [src opts] → [Micron]. `+m:alice@example.com` (≡ mini m
	// 'alice@example.com') reads the source with the host's Micron reader
	// (MiniLangHost.Micron): lang's is the ONE merged tabnas grammar of the
	// builtin Micron leaves, which dispatches on shape — Emailon, then
	// Urlon, then Pathon — so the literal returns the appropriate type.
	// Pathon's grammar accepts any whitespace-free source, so it is the
	// catch-all: `+m:a/b` is a Pathon. A host that gives no reader has the
	// kind refused.
	// URL sources contain `:` and `/`, so pick a delimiter outside the
	// source — `+m|https://x.com/a` — or the first `:`/`/` closes the
	// literal early (the standard closed-form rule).
	// The literal grammar is FIXED to the builtin Micron leaves — the
	// `+m` merge is not extensible (the former MiniLang.micron user-shape
	// hook is a tombstone below).
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-micron",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString, core.TMap},
			Returns:    []*core.Type{core.TMicron},
			BarrierPos: -1,
			Impl:       core.Go(ml.micronHandler),
		}},
	})
	micronFnDef := wrapMini("minilang-micron", home, []*core.Type{core.TMicron}, stdPrefix)
	langs.Set("micron", micronFnDef)
	langs.Set("m", micronFnDef)

	// ---- out-of-band: micron (TOMBSTONE) --------------------------------
	// The `+m` literal grammar is FIXED to the builtin Micron leaves
	// (Emailon, Urlon, Pathon) — the user-shape hook was removed with the
	// frozen kind namespaces (the un-namespaced literal dispatch is the
	// same collision surface as the kind atoms). The word survives one
	// release as an unconditional, hint-carrying raise; DryPassWrap
	// mirrors it statically so `boru check` flags the use too.
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-micron-lit",
		Signatures: []core.Signature{{
			Args:       []*core.Type{},
			Returns:    []*core.Type{},
			BarrierPos: -1,
			Impl:       core.Go(miniMicronLitFrozenHandler),
			ReturnsFn:  check.DryPassWrap(miniMicronLitFrozenHandler, check.ReturnsStatic()),
		}},
	})
	exports.Set("micron", wrapMini("minilang-micron-lit", home, []*core.Type{}, []core.FnParam{}))

	// ---- kind: jp — JSONPath query (github.com/ohler55/ojg) -------------
	// [src opts doc:Any] → [List]. Run a JSONPath query over the stack
	// subject — a Node (Map/List), Object, Array, Table or Record — and
	// return the matched nodes as a List. See query.go.
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-jp",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString, core.TMap, core.TAny},
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
			Impl:       core.Go(miniJsonPathHandler),
		}},
	})
	langs.Set("jp", wrapMini("minilang-jp", home, []*core.Type{core.TList}, withInput(core.TAny)))
	mintMiniFnType("jp")

	// ---- kind: jq — jq filter (github.com/itchyny/gojq) ----------------
	// [src opts doc:Any] → [List]. Run a jq filter over the stack subject
	// (the same data shapes as jp) and return its output stream as a List.
	// The functions that read the machine answer with the host's (jq.go).
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-jq",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString, core.TMap, core.TAny},
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
			Impl:       core.Go(ml.jqHandler),
		}},
	})
	langs.Set("jq", wrapMini("minilang-jq", home, []*core.Type{core.TList}, withInput(core.TAny)))
	mintMiniFnType("jq")

	// ---- kind: xp — XPath query (github.com/antchfx/xpath) -------------
	// [src opts doc:Xml] → [List]. Run an XPath expression over the stack
	// Node/Xml subject and return the result as a List — matched nodes for a
	// node-set (an element as its Node/Xml value, an attribute/text node as a
	// String), or a one-element list for a scalar count/string/boolean result.
	// See xpath.go.
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-xp",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString, core.TMap, core.TXml},
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
			Impl:       core.Go(ml.xpathHandler),
		}},
	})
	langs.Set("xp", wrapMini("minilang-xp", home, []*core.Type{core.TList}, withInput(core.TXml)))
	mintMiniFnType("xp")

	// ---- kind: sp — structure-path over boru structure (Map/List) -------
	// [src opts doc:Any] → [List]. Run an XPath expression over the stack
	// Map/List subject and return the result as a List. Same engine as `xp`
	// (github.com/antchfx/xpath), but over boru native structure rather than
	// Node/Xml — the XPath-shaped query layer for boru data. A matched element
	// comes back as its source boru value; a text/scalar result as a
	// String/Number/Boolean. See sp.go.
	// Two overloads — a Map subject and a List subject — rather than one
	// TAny: the `mini` filter partial (pure/go/macro.go::miniPartialFn) takes
	// its subject param type from the wrapper sig, and a lone TAny param does
	// not auto-apply to a preceding stack value (TAny cannot distinguish "a
	// subject is present" from "none"). Concrete TMap / TList params make the
	// infix-form `doc mini sp '…'` dispatch, like `xp`'s TXml subject.
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-sp",
		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TString, core.TMap, core.TMap},
				Returns:    []*core.Type{core.TList},
				BarrierPos: -1,
				Impl:       core.Go(ml.spHandler),
			},
			{
				Args:       []*core.Type{core.TString, core.TMap, core.TList},
				Returns:    []*core.Type{core.TList},
				BarrierPos: -1,
				Impl:       core.Go(ml.spHandler),
			},
		},
	})
	langs.Set("sp", wrapMini("minilang-sp", home, []*core.Type{core.TList}, withInput(core.TMap), withInput(core.TList)))
	mintMiniFnType("sp")

	// Publish the built-in kinds under their partitioned lang_<name> keys.
	// They were collected by name in `langs` (a Map), so the lang_ key is
	// formed in exactly ONE place here rather than hard-coded per kind;
	// iterating in insertion order keeps MiniLang.kinds pinned
	// (module-minilang.tsv).
	for _, name := range langs.Keys() {
		def, _ := langs.Get(name)
		exports.Set("lang_"+name, def)
	}

	// ---- out-of-band: register (TOMBSTONE) ------------------------------
	// The mini kind namespace is fixed; registration was removed. The word
	// survives one release as an unconditional, hint-carrying raise so an
	// existing program fails loudly with the migration path instead of a
	// bare missing-export miss. DryPassWrap mirrors the raise statically, so
	// `boru check` flags the use too (the unquote/splice tombstone pattern).
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-register",
		Signatures: []core.Signature{{
			Args:       []*core.Type{},
			Returns:    []*core.Type{},
			BarrierPos: -1,
			Impl:       core.Go(miniRegisterFrozenHandler),
			ReturnsFn:  check.DryPassWrap(miniRegisterFrozenHandler, check.ReturnsStatic()),
		}},
	})
	exports.Set("register", wrapMini("minilang-register", home, []*core.Type{}, []core.FnParam{}))

	// ---- out-of-band: kinds ----------------------------------------------
	// MiniLang.kinds → List of the (fixed) kind atoms (lang_ stripped).
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-kinds",
		Signatures: []core.Signature{{
			Args:       []*core.Type{},
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
			Impl:       core.Go(miniKindsHandler(exports)),
		}},
	})
	exports.Set("kinds", wrapMini("minilang-kinds", home, []*core.Type{core.TList}, []core.FnParam{}))

	// ---- out-of-band: register-compiled (TOMBSTONE) -----------------------
	// The boru compile-hook surface died with the frozen namespace (an
	// expansion-time macro rewrite is unrepresentable as a runtime value);
	// the word survives one release as the same unconditional raise.
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "minilang-register-compiled",
		Signatures: []core.Signature{{
			Args:       []*core.Type{},
			Returns:    []*core.Type{},
			BarrierPos: -1,
			Impl:       core.Go(miniRegisterCompiledFrozenHandler),
			ReturnsFn:  check.DryPassWrap(miniRegisterCompiledFrozenHandler, check.ReturnsStatic()),
		}},
	})
	exports.Set("register-compiled", wrapMini("minilang-register-compiled", home, []*core.Type{}, []core.FnParam{}))

	return core.ModuleDesc{
		Src:     home,
		ID:      parent.Modules.NextID(),
		Exports: map[string]*core.OrderedMap{"MiniLang": exports},
	}, nil
}

// wrapMini builds the module FnDef wrapper for an inner native —
// pure.Wrap's trivial-delegation shape, with one overload per params list,
// every overload sharing the one returns tuple.
func wrapMini(word string, home *core.Registry, returns []*core.Type, overloads ...[]core.FnParam) core.Value {
	sigs := make([]pure.WrapSig, len(overloads))
	for i, params := range overloads {
		sigs[i] = pure.WrapSig{Params: params, Returns: returns}
	}
	return pure.Wrap(word, home, sigs...)
}

// miniOptInt reads an Integer option from an opts map, returning def
// when the key is absent. A present-but-non-integer value is an error.
func miniOptInt(opts core.Value, key string, def int64) (int64, error) {
	m, _ := core.AsMap(opts)
	if m == nil {
		return def, nil
	}
	v, ok := m.Get(key)
	if !ok {
		return def, nil
	}
	n, err := v.AsConcreteInteger()
	if err != nil {
		return 0, fmt.Errorf("opts.%s: %w", key, err)
	}
	return n, nil
}

// miniOptString reads a String option, "" default.
func miniOptString(opts core.Value, key string) (string, error) {
	m, _ := core.AsMap(opts)
	if m == nil {
		return "", nil
	}
	v, ok := m.Get(key)
	if !ok {
		return "", nil
	}
	s, err := v.AsConcreteString()
	if err != nil {
		return "", fmt.Errorf("opts.%s: %w", key, err)
	}
	return s, nil
}

// miniDropGrouping strips ASCII whitespace and underscores so a binary/hex
// source can be grouped for readability (`+hb/de_ad_be_ef/`, `+bb/0100_1100/`).
func miniDropGrouping(s string) string {
	return strings.Map(func(c rune) rune {
		switch c {
		case ' ', '\t', '\n', '\r', '_':
			return -1
		}
		return c
	}, s)
}

// miniMicronLitFrozenHandler is MiniLang.micron's TOMBSTONE: the `+m`
// literal grammar is FIXED to the builtin Micron leaves (Emailon, Urlon,
// Pathon), so the user-shape hook was removed with the frozen kind
// namespaces. An unconditional, hint-carrying raise — the DryPassWrap
// mirror on its signature surfaces the same finding statically.
func miniMicronLitFrozenHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return nil, r.BoruErrorHint("mini_registry_frozen",
		"micron: the +m literal grammar is fixed to the builtin Micron leaves — the user-shape hook was removed", "micron",
		"parse a custom Micron source with a parser fn value and construct the instance with make (def Nameon refine Micron {…} still works; only the literal sugar is builtin-only)")
}

// micronHandler is the micron/m transducer — args[0]=src, args[1]=opts
// (none defined). It reads the source with the host's Micron reader
// (MiniLangHost.Micron); a host that gives none has the kind refused.
func (ml *miniLang) micronHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	src, err := args[0].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("mini_parse_error", fmt.Sprintf("micron: src: %v", err), "lang_micron")
	}
	if ml.host.Micron == nil {
		return nil, r.BoruErrorHint("capability_not_installed",
			"micron: this host gives boru:minilang no Micron reader", "lang_micron",
			"a host gives one with MiniLangWith (MiniLangHost.Micron); the whole language's is the builtin Micron leaves' grammar")
	}
	v, merr := ml.host.Micron(src)
	if merr != nil {
		return nil, r.BoruError("mini_parse_error", fmt.Sprintf("micron: %v", merr), "lang_micron")
	}
	return []core.Value{v}, nil
}

// miniHexBytesHandler — args[0]=src, args[1]=opts. Decodes an even-length
// hex string to Bytes. The value is built via core.FromNative (the
// []byte→Bytes bridge), which runs here at runtime where the bridge is live.
func miniHexBytesHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	src, err := args[0].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("mini_parse_error", fmt.Sprintf("hb: src: %v", err), "lang_hb")
	}
	b, derr := hex.DecodeString(miniDropGrouping(src))
	if derr != nil {
		return nil, r.BoruErrorHint("mini_parse_error", fmt.Sprintf("hb: %v", derr), "lang_hb",
			"use an even number of hex digits, e.g. +hb/deadbeef/")
	}
	return []core.Value{core.FromNative(b)}, nil
}

// miniBinBytesHandler — args[0]=src, args[1]=opts. Decodes a string of 0/1
// bits (a multiple of 8, MSB-first per byte) to Bytes.
func miniBinBytesHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	src, err := args[0].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("mini_parse_error", fmt.Sprintf("bb: src: %v", err), "lang_bb")
	}
	bits := miniDropGrouping(src)
	if len(bits)%8 != 0 {
		return nil, r.BoruErrorHint("mini_parse_error",
			fmt.Sprintf("bb: bit count %d is not a multiple of 8", len(bits)), "lang_bb",
			"pad to whole bytes, e.g. +bb/01001100/")
	}
	out := make([]byte, len(bits)/8)
	for i := range out {
		var v byte
		for j := 0; j < 8; j++ {
			v <<= 1
			switch bits[i*8+j] {
			case '1':
				v |= 1
			case '0':
			default:
				return nil, r.BoruErrorHint("mini_parse_error",
					fmt.Sprintf("bb: %q is not a binary digit", string(bits[i*8+j])), "lang_bb",
					"use only 0 and 1, e.g. +bb/01001100/")
			}
		}
		out[i] = v
	}
	return []core.Value{core.FromNative(out)}, nil
}

// reHandler — args[0]=src, args[1]=opts, args[2]=subject.
func (ml *miniLang) reHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	src, err := args[0].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("mini_error", fmt.Sprintf("re: src: %v", err), "lang_re")
	}
	subject, err := args[2].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("mini_error", fmt.Sprintf("re: subject: %v", err), "lang_re")
	}
	limit, err := miniOptInt(args[1], "limit", -1)
	if err != nil {
		return nil, r.BoruError("mini_error", fmt.Sprintf("re: %v", err), "lang_re")
	}
	re, cerr := ml.re.get(src)
	if cerr != nil {
		return nil, r.BoruErrorHint("mini_parse_error",
			fmt.Sprintf("re: %v", cerr), "lang_re",
			"fix the pattern — note backslashes in '…'/\"…\" strings need doubling ('\\\\d'); backtick strings are backslash-safe")
	}
	return []core.Value{reMatchResult(re, subject, limit)}, nil
}

// miniReShapeReturns is the check-mode ReturnsFn for the `re` kind (and
// its compiled `run-re` consumer): the handler ALWAYS builds the standard
// match structure {ok:Boolean ms:List fst:<match> lst:<match> n:Integer},
// with each match shaped {m:String i:Integer e:Integer g:List} — see
// reMatchResult. Surfacing that shape as a record-schema carrier lets a
// field read (`r.n`, `r.ok`, `r.fst.m`) narrow via getNodeReturns instead
// of ending dynamic(Any). GRADUAL by construction: every carrier is
// dynamic, so a run-time absence (fst/lst are unset when nothing matched)
// is discharged by a guard, never a committed strict read.
func miniReShapeReturns(_ []core.Value, _ *core.Registry) []core.Value {
	match := func() core.Value {
		m := core.NewOrderedMap()
		m.Set("m", core.NewTypeLiteral(core.TString))
		m.Set("i", core.NewTypeLiteral(core.TInteger))
		m.Set("e", core.NewTypeLiteral(core.TInteger))
		m.Set("g", core.NewTypeLiteral(core.TList))
		return core.NewDynamicCarrierValue(core.NewRecordType(m))
	}
	fields := core.NewOrderedMap()
	fields.Set("ok", core.NewTypeLiteral(core.TBoolean))
	fields.Set("ms", core.NewTypeLiteral(core.TList))
	fields.Set("fst", match())
	fields.Set("lst", match())
	fields.Set("n", core.NewTypeLiteral(core.TInteger))
	return []core.Value{core.NewDynamicCarrierValue(core.NewRecordType(fields))}
}

// miniGexShapeReturns is the check-mode ReturnsFn for the `gex` kind:
// the handler is subject-shape-driven (see gexHandler) — a List
// subject filters to a List, a Map filters to a Map, and a scalar
// returns ITSELF when it matches or None otherwise. Only what the
// handler guarantees is declared: a statically-List/Map subject yields
// a dynamic carrier of that container type; a scalar-typed subject
// yields dynamic(<subject-type> tor None); anything unknown (dynamic /
// Any-bounded) stays dynamic(Any).
func miniGexShapeReturns(args []core.Value, _ *core.Registry) []core.Value {
	dyn := []core.Value{core.NewDynamicCarrier(core.TAny)}
	if len(args) != 3 {
		return dyn
	}
	subject := args[2]
	st := core.ValueType(subject)
	if st == nil || core.IsDynamic(&subject) || st.Equal(core.TAny) {
		return dyn
	}
	switch {
	case st.ConformsTo(core.TList):
		return []core.Value{core.NewDynamicCarrier(core.TList)}
	case st.ConformsTo(core.TMap):
		return []core.Value{core.NewDynamicCarrier(core.TMap)}
	case st.ConformsTo(core.TScalar):
		return []core.Value{core.NewDynamicCarrierValue(core.NewDisjunct([]core.Value{
			core.NewTypeLiteral(st), core.NewTypeLiteral(core.TNone),
		}))}
	default:
		return dyn
	}
}

// runeOffsetScanner converts ascending BYTE offsets in a subject to RUNE
// indices in one incremental forward scan (O(len subject) total). Top-level
// regexp match spans arrive ordered and non-overlapping, so each converted
// offset is >= its predecessor and the scan never restarts; a zero-width
// match (i == e, or a match starting where the previous one ended) repeats
// an offset, which advances nothing and returns the same rune index.
type runeOffsetScanner struct {
	subject string
	bytePos int
	runePos int
}

func (sc *runeOffsetScanner) runeIdx(byteOff int) int {
	for sc.bytePos < byteOff {
		_, size := utf8.DecodeRuneInString(sc.subject[sc.bytePos:])
		sc.bytePos += size
		sc.runePos++
	}
	return sc.runePos
}

// reMatchResult builds the standard re match structure {ok ms fst lst n} —
// shared by the runtime kind (lang_re, compiles per call through the
// build's cache) and the compiled consumer (run-re, gets a precompiled
// regexp from the carrier). Go's regexp reports BYTE offsets; each match's
// i/e are converted to RUNE indices (the unit every boru index means —
// slice/size compose directly, NUR047) via one incremental
// runeOffsetScanner pass over the subject.
func reMatchResult(re *regexp.Regexp, subject string, limit int64) core.Value {
	idxs := re.FindAllStringSubmatchIndex(subject, int(limit))
	matches := make([]core.Value, 0, len(idxs))
	sc := &runeOffsetScanner{subject: subject}
	for _, ix := range idxs {
		mm := core.NewOrderedMap()
		mm.Set("m", core.NewString(subject[ix[0]:ix[1]]))
		mm.Set("i", core.NewInteger(int64(sc.runeIdx(ix[0]))))
		mm.Set("e", core.NewInteger(int64(sc.runeIdx(ix[1]))))
		groups := make([]core.Value, 0, len(ix)/2-1)
		for g := 1; g < len(ix)/2; g++ {
			s, e := ix[2*g], ix[2*g+1]
			if s < 0 {
				groups = append(groups, core.NewNone())
			} else {
				groups = append(groups, core.NewString(subject[s:e]))
			}
		}
		mm.Set("g", core.NewList(groups))
		matches = append(matches, core.NewMap(mm))
	}

	out := core.NewOrderedMap()
	out.Set("ok", core.NewBoolean(len(matches) > 0))
	out.Set("ms", core.NewList(matches))
	if len(matches) > 0 {
		out.Set("fst", matches[0])
		out.Set("lst", matches[len(matches)-1])
	}
	out.Set("n", core.NewInteger(int64(len(matches))))
	return core.NewMap(out)
}

// ---- compiled re: the carrier type + the `run-re` consumer + the hook ----

// The MiniLangCompiled carrier type — the inert value a compile hook
// splices in place of the DSL source, wrapping the kind's precompiled
// artifact (for `re`, a *regexp.Regexp) in an ExtensionPayload the
// kernel never inspects — is a per-import module mint: build mints it
// and threads it to the run-re consumer and the `re` compile hook.

// miniRunReHandler — args[0]=compiled carrier, args[1]=opts, args[2]=subject.
// The compiled consumer for `re`: the pattern was compiled at the call site
// by the compile hook (reCompileFor), so this just matches.
func miniRunReHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	ep, ok := args[0].Data().(core.ExtensionPayload)
	if !ok {
		return nil, r.BoruError("mini_error", "run-re: not a compiled pattern", "run-re")
	}
	re, ok := ep.Body.(*regexp.Regexp)
	if !ok {
		return nil, r.BoruError("mini_error", "run-re: not a compiled pattern", "run-re")
	}
	subject, err := args[2].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("mini_error", fmt.Sprintf("re: subject: %v", err), "run-re")
	}
	limit, err := miniOptInt(args[1], "limit", -1)
	if err != nil {
		return nil, r.BoruError("mini_error", fmt.Sprintf("re: %v", err), "run-re")
	}
	return []core.Value{reMatchResult(re, subject, limit)}, nil
}

// reCompileFor is the `re` compile hook: it compiles the pattern at the
// call site (through the build's cache) and splices
// `MiniLang dot run-re <compiled> <opts> end` — the inert precompiled
// carrier plus the consumer word, so the per-call cost is just the match.
//
// On a MALFORMED pattern it defers to the standard `lang_re` call rather than
// raising here: the carrier can't be built, and deferring keeps the error
// byte-identical to the transducer — which is what compiled mode runs (the
// bytecode recorder, in check mode, never takes the compile-hook path), so
// compiled/interpreted parity holds. Valid patterns still get the carrier.
func (ml *miniLang) reCompileFor(tMini *core.Type) core.MiniCompileHook {
	return func(src string, opts core.Value, _ *core.Registry) ([]core.Value, error) {
		re, cerr := ml.re.get(src)
		if cerr != nil {
			return []core.Value{
				core.NewWord("MiniLang"), core.NewWord("dot"), core.NewWord("lang_re"),
				core.NewString(src), opts, core.NewEnd(),
			}, nil
		}
		carrier := core.NewExtension(tMini, re)
		return []core.Value{
			core.NewWord("MiniLang"), core.NewWord("dot"), core.NewWord("run-re"),
			carrier, opts, core.NewEnd(),
		}, nil
	}
}

// miniRegisterFrozenHandler is MiniLang.register's TOMBSTONE: the mini kind
// namespace is FIXED (the built-in kinds are the whole set), so registration
// was removed. An unconditional, hint-carrying raise — the DryPassWrap
// mirror on its signature surfaces the same finding statically.
func miniRegisterFrozenHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return nil, r.BoruErrorHint("mini_registry_frozen",
		"register: the mini kind namespace is fixed — registration was removed", "register",
		"pass the mini-language as a Function value instead: def myl (fn [[src:String opts:Map] [Any] [...]])  mini myl '...' — Go hosts build one with NewMiniLangFn")
}

// miniRegisterCompiledFrozenHandler is MiniLang.register-compiled's
// TOMBSTONE: the boru compile-hook surface died with the frozen namespace —
// an expansion-time macro rewrite is unrepresentable as a runtime value, so
// there is no value-form successor. The raise carries the closest migration
// path (a plain fn value; the per-call compile becomes the fn's own work).
func miniRegisterCompiledFrozenHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return nil, r.BoruErrorHint("mini_registry_frozen",
		"register-compiled: the mini kind namespace is fixed — compile hooks were removed with registration", "register-compiled",
		"pass the mini-language as a Function value instead (mini <fn> '...') and memoize any expensive compile inside the fn")
}

// miniKindsHandler lists the (fixed) kind atoms (lang_ stripped), in
// registration order.
func miniKindsHandler(exports *core.OrderedMap) core.Handler {
	return func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		var kinds []core.Value
		for _, k := range exports.Keys() {
			if strings.HasPrefix(k, "lang_") {
				kinds = append(kinds, core.NewAtom(strings.TrimPrefix(k, "lang_")))
			}
		}
		return []core.Value{core.NewList(kinds)}, nil
	}
}
