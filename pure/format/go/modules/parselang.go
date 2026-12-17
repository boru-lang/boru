package modules

import (
	"fmt"
	"strings"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
	format "github.com/boru-lang/boru/pure/format/go"
	"github.com/boru-lang/boru/pure/format/go/internal/parsesrc"
	pure "github.com/boru-lang/boru/pure/go"
)

// The boru:parselang module — the ParseLang namespace of named parsers
// behind the core `parse` macro word. It is the sibling of boru:minilang
// (design/MINILANG.5.md): same macro mechanics, same registration story,
// a separate namespace. Where a mini-language PRODUCES A VALUE, a parser
// CONSUMES A SOURCE and yields whatever its language defines — typically an
// AST, but the return type is Any (could be a transduction, etc.).
//
// Every parser <name> is exported under the partitioned key `parse_<name>`
// and carries the STANDARD parser signature:
//
//	ParseLang.parse_<name> : [ source:String opts:Map ] [ Any ]
//
// sig[0] is the (already-resolved) source text, sig[1] the named options
// (`{}` when the caller gave none). The core `parse` word expands
// `parse <kind> <opts?> <source>` to `ParseLang.parse_<kind> <source> <opts>
// end` — note `source` is the required LAST surface argument (a String or a
// `{src:…}` Source map) while `opts` is the optional middle one. The first
// surface argument may instead BE the parser — a fn value (or a word bound
// to one) carrying the standard prefix — which `parse` calls directly with
// no kind lookup (the ParseLang-value form; see pure/go/macro.go
// parseFnExpand).
//
// The kind namespace is FIXED when the module is built: the tabnas kinds,
// then the kinds a host adds (ParseLangWith; the language adds aontu), are
// the whole set, and registration was removed (`ParseLang.register`
// survives one release as a tombstone raising parse_registry_frozen).
// Custom parsers are Function VALUES — `parse <fn> …`, a def-bound name,
// or a Go-built NewParseLangFn value — which are lexically scoped instead
// of sharing one flat namespace.
//
// Out-of-band exports (no `parse_` prefix — never reachable via `parse`):
//
//	ParseLang.register  — TOMBSTONE: raises parse_registry_frozen
//	ParseLang.kinds     — list the (fixed) parser-kind atoms
//	ParseLang.source    — resolve a source value (String | {src:…}) to a String
//
// Source resolution: a String passes through; a `{src:String}` map yields
// its src; a `{file:…}` map raises `parse_file_unsupported` (deferred in
// v1). Every framework-built parser (the built-in kinds, NewParseLangFn
// values, Parse.parser values) gets resolution for free — the framework's
// shell (internal/parsesrc, which boru:parse shares) resolves the source
// before the parser body runs. A hand-written boru
// parser fn receives the source as given and may call `ParseLang.source`
// to normalise it.

// ParseKind is a parser kind a host adds to boru:parselang (ParseLangWith):
// a Go parser installed after the tabnas kinds when the module is built,
// and exported as ParseLang.parse_<Spec.Name>. Doc and Examples are what
// `describe` shows for that export, as a built-in kind's are. The language
// adds aontu this way (lang/go/modules), with a parser this family does
// not link.
type ParseKind struct {
	// Spec is the kind's parser: its name, result type, handler, and
	// whether a literal source folds at check time.
	Spec ParseLangSpec
	// Doc is the export's one-line summary.
	Doc string
	// Examples are the export's examples, as a user would type them.
	Examples []string
}

// ParseLang returns boru:parselang, the ParseLang namespace of parsers: one
// export per tabnas kind (parse_ini, parse_json, … parse_feed, in
// format.TabnasKinds order), kinds, source, and the register tombstone.
func ParseLang() pure.NativeModule {
	return ParseLangWith()
}

// ParseLangWith returns boru:parselang with the tabnas kinds followed by
// kinds, in the order given — the order ParseLang.kinds lists. A kind is
// checked when the module is built, so an import of a module given a kind
// with no name or handler, more than one result type, a name that is no
// word's, or the name of a kind before it raises.
func ParseLangWith(kinds ...ParseKind) pure.NativeModule {
	kinds = append([]ParseKind(nil), kinds...)
	docs, examples := parseLangDocs(), parseLangExamples()
	for _, k := range kinds {
		key := "parse_" + k.Spec.Name
		if _, ok := docs[key]; !ok && k.Doc != "" {
			docs[key] = k.Doc
		}
		if _, ok := examples[key]; !ok && len(k.Examples) > 0 {
			examples[key] = k.Examples
		}
	}
	return pure.NativeModule{Name: "parselang", Build: buildParseLang(kinds), Docs: docs, Examples: examples}
}

// buildParseLang makes boru:parselang's Build over the host's kinds: for
// parent, the FIXED kind set — the tabnas kinds, then kinds — plus the
// out-of-band framework words (kinds, source, the register tombstone), on
// the module's home.
func buildParseLang(kinds []ParseKind) func(parent *core.Registry) (core.ModuleDesc, error) {
	return func(parent *core.Registry) (core.ModuleDesc, error) {
		home, err := pure.ModuleHome("boru:parselang")
		if err != nil { //covergate:allow ModuleHome with no natives fails only when core.NewRegistry does, on the process's init-time tables, which the importing registry's own construction proved sound (§modules)
			return core.ModuleDesc{}, err
		}
		exports := core.NewOrderedMap()

		// ---- out-of-band: register (TOMBSTONE) --------------------------
		// The parse kind namespace is fixed; registration was removed. The
		// word survives one release as an unconditional, hint-carrying
		// raise so an existing program fails loudly with the migration path
		// instead of a bare missing-export miss. DryPassWrap mirrors the
		// raise statically, so `boru check` flags the use too (the
		// unquote/splice tombstone pattern).
		home.RegisterNativeFunc(core.NativeFunc{
			Name: "parselang-register",
			Signatures: []core.Signature{{
				Args:       []*core.Type{},
				Returns:    []*core.Type{},
				BarrierPos: -1,
				Impl:       core.Go(parseRegisterFrozenHandler),
				ReturnsFn:  check.DryPassWrap(parseRegisterFrozenHandler, check.ReturnsStatic()),
			}},
		})
		exports.Set("register", pure.Wrap("parselang-register", home, pure.WrapSig{Params: []core.FnParam{}, Returns: []*core.Type{}}))

		// ---- out-of-band: kinds ---------------------------------------
		home.RegisterNativeFunc(core.NativeFunc{
			Name: "parselang-kinds",
			Signatures: []core.Signature{{
				Args:       []*core.Type{},
				Returns:    []*core.Type{core.TList},
				BarrierPos: -1,
				Impl:       core.Go(parseKindsHandler(exports)),
			}},
		})
		exports.Set("kinds", pure.Wrap("parselang-kinds", home, pure.WrapSig{Params: []core.FnParam{}, Returns: []*core.Type{core.TList}}))

		// ---- out-of-band: source --------------------------------------
		// ParseLang.source <source> resolves a String or {src:…} Source map
		// to a String (so boru parsers can opt into the same normalisation
		// host parsers get automatically).
		home.RegisterNativeFunc(core.NativeFunc{
			Name: "parselang-source",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TAny},
				Returns:    []*core.Type{core.TString},
				BarrierPos: -1,
				Impl:       core.Go(parseSourceHandler),
			}},
		})
		exports.Set("source", pure.Wrap("parselang-source", home, pure.WrapSig{Params: []core.FnParam{{Type: core.TAny}}, Returns: []*core.Type{core.TString}}))

		// ---- the FIXED parser kinds -----------------------------------
		// The tabnas parser family (ini, json, jsonic, json5, jsonc, csv,
		// toml, yaml, xml, zon, markdown, feed) ships in the box, so
		// `import "boru:parselang"` then `parse <kind> '<text>'` works out
		// of the box; the host's kinds follow, in the order it gave them.
		// Each gets source resolution (String or {src:…}) for free
		// (parsesrc.Shell). This set is the WHOLE kind namespace —
		// nothing else ever installs into it — and its order is
		// ParseLang.kinds' (module-parselang.tsv §3).
		for _, spec := range predefinedParsers(kinds) {
			if err := installBuiltinParser(exports, home, spec); err != nil {
				return core.ModuleDesc{}, err
			}
		}

		return core.ModuleDesc{
			Src:     home,
			ID:      parent.Modules.NextID(),
			Exports: map[string]*core.OrderedMap{"ParseLang": exports},
		}, nil
	}
}

// ParseHandler is the type of a parse_<lang> parser function — the Go
// implementation behind one `parse <kind>` word. It is the
// STANDARD parser signature (see the module comment above) in handler form:
// the framework resolves the source (String or {src:…}) BEFORE the function
// runs, so args[0] is the resolved source String and args[1] the opts Map
// (`{}` when the caller gave none); the ctx/stack slots are unused by the
// parse framing. The function returns the parse result — typically one
// value (an AST, a transduction, …) matching the declared Returns types —
// or a raised parse error.
//
// Every Go-implemented parser carries this type: the built-in kinds
// (tabnasParseHandler), the read-format bridge (formatParseHandler), the
// Parse-builder bridge (parseGrammar.parseHandler), and host parsers
// supplied via ParseLangSpec.Handler — a host's kind (ParseKind) or a
// parser value (NewParseLangFn).
type ParseHandler func(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error)

// ParseLangSpec describes a Go-implemented parser: a host's kind
// (ParseKind) or a parser value (NewParseLangFn). The standard [source:String opts:Map]
// prefix is supplied automatically and the source is RESOLVED to a String
// before the handler runs, so a handler receives args[0]=source:String,
// args[1]=opts.
type ParseLangSpec struct {
	// Name labels the parser (it becomes part of the built value's inner
	// word name, so it must be a plain lowercase word like "calc").
	Name string
	// Returns are the parser's output types (nil → [Any]).
	Returns []*core.Type
	// Handler implements the parser. Required. Receives the resolved
	// source String and the opts Map.
	Handler ParseHandler
	// Pure declares the handler a PURE function of (source, opts): no
	// registry mutation, no I/O, deterministic output. A pure parser's
	// result over a fully-concrete source + opts is folded at CHECK time
	// (pureParseFoldReturns), so a literal-source `parse <kind> '<text>'`
	// types as its actual parse result instead of dynamic(Any). Only the
	// built-in kinds set this — host parsers are unknown code and stay
	// unfolded unless the host opts in.
	Pure bool
}

// formatParseHandler adapts a read Format into a ParseHandler: it decodes
// the resolved source (forwarding opts when the format is opts-aware) and
// returns the first decoded value.
func formatParseHandler(name string, f format.Format) ParseHandler {
	target := "parse_" + name
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		src, err := args[0].AsConcreteString() // resolved by the framework
		if err != nil {
			return nil, r.BoruError("parse_error", name+": src: "+err.Error(), target)
		}
		var out []core.Value
		var perr error
		if d, ok := f.(format.DecodeOpter); ok {
			opts, oerr := format.OptsToMap(args[1], target)
			if oerr != nil {
				return nil, oerr
			}
			out, perr = d.DecodeOpts(src, opts)
		} else {
			out, perr = f.Decode(src)
		}
		if perr != nil {
			if core.IsValueTooDeep(perr) {
				// A document nested past the depth bound is refused, not
				// malformed (NUR535): the refusal goes up as it is.
				return nil, perr
			}
			return nil, r.BoruErrorHint("parse_syntax_error",
				name+": "+pure.FirstCleanLine(perr.Error()), target,
				"check that the source is well-formed "+name)
		}
		if len(out) == 0 {
			return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
		}
		return []core.Value{out[0]}, nil
	}
}

// installBuiltinParser registers a shell native that resolves the source
// value to a String and then calls the kind's handler, and exports the
// standard trivial-delegation wrapper under parse_<name>. The dispatch
// source slot is TAny so a String OR a {src:…}/{file:…} Source map matches
// the signature. Build-time only: the tabnas kinds and the host's are the
// whole namespace. A host's spec is checked as NewParseLangFn checks one
// (a name, a handler, at most one result type — none is [Any]), and a
// name a kind before it has is refused.
func installBuiltinParser(exports *core.OrderedMap, home *core.Registry, spec ParseLangSpec) error {
	returns, err := parserReturns("register parser", spec)
	if err != nil {
		return err
	}
	key := "parse_" + spec.Name
	if _, exists := exports.Get(key); exists {
		return fmt.Errorf("register parser %q: already registered", spec.Name)
	}
	shell := parsesrc.Shell(spec.Handler)
	inner := "parselang-host-" + spec.Name
	sig := core.Signature{
		Args:       []*core.Type{core.TAny, core.TMap},
		Returns:    returns,
		BarrierPos: -1,
		Impl:       core.Go(shell),
	}
	if spec.Pure {
		sig.ReturnsFn = pureParseFoldReturns(returns, shell)
	}
	if err := pure.RegisterNatives(home, core.NativeFunc{
		Name:       inner,
		Signatures: []core.Signature{sig},
	}); err != nil {
		return fmt.Errorf("register parser %q: name is not a valid word (use a plain lowercase name)", spec.Name)
	}
	exports.Set(key, pure.Wrap(inner, home, parserSig(returns)))
	return nil
}

// parserReturns checks spec as a parser — a name, a handler, and at most
// one result type, since a parser yields exactly one result (the
// ParseLangFnSigWhy contract) — and answers its result types: Returns, or
// [Any] when it declares none. what names the check's caller in its error.
func parserReturns(what string, spec ParseLangSpec) ([]*core.Type, error) {
	if spec.Name == "" {
		return nil, fmt.Errorf("%s: Name must not be empty", what)
	}
	if spec.Handler == nil {
		return nil, fmt.Errorf("%s %q: Handler must not be nil", what, spec.Name)
	}
	if len(spec.Returns) > 1 {
		return nil, fmt.Errorf("%s %q: a parser yields exactly one result (declare at most one Return)", what, spec.Name)
	}
	if spec.Returns == nil {
		return []*core.Type{core.TAny}, nil
	}
	return spec.Returns, nil
}

// parserSig is the wrapper signature of a parser's export or value: the
// standard [source:Any opts:Map] prefix, yielding returns.
func parserSig(returns []*core.Type) pure.WrapSig {
	return pure.WrapSig{Params: []core.FnParam{{Type: core.TAny}, {Type: core.TMap}}, Returns: returns}
}

// pureParseFoldReturns is the check-mode ReturnsFn for a PURE parser kind:
// when the source and opts operands are fully concrete data, it runs the
// real handler (a pure function of its inputs) and surfaces the CONCRETE
// parse result, so a literal-source `parse json '{"a":1}'` types field
// reads precisely instead of ending dynamic(Any). shell is the
// source-RESOLVING wrapper installBuiltinParser builds around the kind's
// ParseHandler — NOT the bare ParseHandler itself: at fold time args[0] may still
// be a literal {src:…} map (parseFoldableValue admits concrete maps), and
// the shell performs the same resolution the runtime path does. Anything non-concrete —
// a computed source, a carrier-bearing opts map — falls back to the
// declared-Returns dynamic carriers, exactly what declaredReturnCarriers
// would have produced (declared Any rides dynamic). A handler ERROR also
// falls back, silently: the raise is the runtime's job (and may be caught
// by an enclosing `do`), so the check pass must not flag it here.
func pureParseFoldReturns(returns []*core.Type, shell core.Handler) core.ReturnsFunc {
	return func(args []core.Value, r *core.Registry) []core.Value {
		fallback := make([]core.Value, len(returns))
		for i, t := range returns {
			c := core.NewCarrier(t)
			if t.Equal(core.TAny) {
				core.SetDynamic(&c, true)
			}
			fallback[i] = c
		}
		if len(args) != 2 || !parseFoldableValue(args[0]) || !parseFoldableValue(args[1]) {
			return fallback
		}
		out, err := shell(args, nil, nil, r)
		if err != nil || len(out) != len(returns) {
			return fallback
		}
		return out
	}
}

// parseFoldableValue reports v is fully-concrete INERT DATA — a concrete
// scalar (String/Number/Boolean/Atom family, or none), or a concrete
// list/map whose members are recursively so. Only such a value may be fed
// to a pure parse handler at check time: a carrier or dynamic anywhere
// inside (e.g. a computed opts field that defaults during the fold but is
// real at run time) could make the folded result diverge from the runtime
// call, which would be an unsound commitment. Identity-bearing payloads
// (stores, class instances, fn values, timers) are NOT inert — their
// check-time state is not their runtime state — so they decline the fold.
//
// A member is a level below its container, on the kernel's bound: a value
// the test could not read to its end — nested past core.MaxValueDepth, or
// holding itself — is not foldable (NUR535).
func parseFoldableValue(v core.Value) bool {
	var w core.ValueWalk
	return parseFoldableOn(&w, v)
}

// parseFoldableIn is parseFoldableOn over a value a level down.
func parseFoldableIn(w *core.ValueWalk, v core.Value) bool {
	if !w.Enter() {
		return false
	}
	defer w.Leave()
	return parseFoldableOn(w, v)
}

// parseFoldableOn is parseFoldableValue on the walk w.
func parseFoldableOn(w *core.ValueWalk, v core.Value) bool {
	if v.Carrier() || core.IsDynamic(&v) || core.IsUndefined(&v) || !core.IsConcrete(&v) {
		return false
	}
	switch {
	case v.Parent().ConformsTo(core.TList):
		l, err := core.AsList(v)
		if err != nil || l.IsNil() {
			return false
		}
		for i := 0; i < l.Len(); i++ {
			if !parseFoldableIn(w, l.Get(i)) {
				return false
			}
		}
		return true
	case v.Parent().ConformsTo(core.TMap):
		m, err := core.AsMap(v)
		if err != nil || m == nil {
			return false
		}
		for _, k := range m.Keys() {
			e, _ := m.Get(k)
			if !parseFoldableIn(w, e) {
				return false
			}
		}
		return true
	default:
		return v.Parent().ConformsTo(core.TScalar) || v.Parent().Equal(core.TNone)
	}
}

// parseSourceHandler is the ParseLang.source word: resolve a source value to
// its String.
func parseSourceHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	s, err := parsesrc.Resolve(args[0], r)
	if err != nil {
		return nil, err
	}
	return []core.Value{core.NewString(s)}, nil
}

// parseRegisterFrozenHandler is ParseLang.register's TOMBSTONE: the parse
// kind namespace is FIXED (the built-in kinds are the whole set), so
// registration was removed. An unconditional, hint-carrying raise — the
// DryPassWrap mirror on its signature surfaces the same finding statically.
func parseRegisterFrozenHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return nil, r.BoruErrorHint("parse_registry_frozen",
		"register: the parse kind namespace is fixed — registration was removed", "register",
		"pass the parser as a Function value instead: def myp (fn [[source:String opts:Map] [Any] [...]])  parse myp '...' — Go hosts build one with NewParseLangFn")
}

// predefinedParsers returns the FIXED set of parser kinds of a module built
// over the host's kinds — the tabnas parser family, then kinds — in their
// installation order, which ParseLang.kinds lists byte-stable
// (module-parselang.tsv §3). It is the single source of the kind set:
// buildParseLang installs every entry in order, so no per-kind key is
// hard-coded at the call site. A host kind that repeats a name is kept, for
// installBuiltinParser to refuse.
func predefinedParsers(kinds []ParseKind) []ParseLangSpec {
	specs := tabnasParserSpecs()
	for _, k := range kinds {
		specs = append(specs, k.Spec)
	}
	return specs
}

// tabnasParserSpecs returns the parser kinds backed by the tabnas parser
// family, built from the shared format.TabnasKinds() core (which read also
// consumes — see pure/format/go/tabnas.go). Every kind ships built-in —
// importing boru:parselang is enough to use `parse <kind> '<text>'`, no host
// registration needed.
//
// The slice order mirrors format.TabnasKinds() and is pinned by
// ParseLang.kinds (lang/spec/module-parselang.tsv §3).
func tabnasParserSpecs() []ParseLangSpec {
	kinds := format.TabnasKinds()
	specs := make([]ParseLangSpec, len(kinds))
	for i, k := range kinds {
		specs[i] = ParseLangSpec{
			Name:    k.Name,
			Returns: []*core.Type{k.Returns},
			Handler: tabnasParseHandler(k.Name, k.Parse, k.Convert),
			// The tabnas decoders are pure functions of (source, opts) —
			// no registry state, no I/O — so a literal source folds at
			// check time.
			Pure: true,
		}
	}
	return specs
}

// tabnasParseHandler builds the ParseHandler for one tabnas kind: it runs
// the decoder over the (already-resolved) source string and converts the
// result to a boru Value. A decode failure raises [boru/parse_syntax_error];
// a document nested past the depth bound is refused with
// [boru/evaluation_limit] (the kind's Convert, NUR535).
func tabnasParseHandler(kind string, parse format.TabnasParser, convert func(any) (core.Value, error)) ParseHandler {
	target := "parse_" + kind
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		src, err := args[0].AsConcreteString() // resolved by the framework
		if err != nil {
			return nil, r.BoruError("parse_error", kind+": src: "+err.Error(), target)
		}
		opts, err := format.OptsToMap(args[1], target)
		if err != nil {
			return nil, err
		}
		v, perr := parse(src, opts)
		if perr != nil {
			return nil, r.BoruErrorHint("parse_syntax_error",
				kind+": "+pure.FirstCleanLine(perr.Error()), target,
				"check that the source is well-formed "+kind)
		}
		out, err := convert(v)
		if err != nil {
			return nil, err
		}
		return []core.Value{out}, nil
	}
}

// parseKindsHandler lists the registered parser-kind atoms (parse_ stripped),
// in registration order.
func parseKindsHandler(exports *core.OrderedMap) core.Handler {
	return func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		var kinds []core.Value
		for _, k := range exports.Keys() {
			if strings.HasPrefix(k, "parse_") {
				kinds = append(kinds, core.NewAtom(strings.TrimPrefix(k, "parse_")))
			}
		}
		return []core.Value{core.NewList(kinds)}, nil
	}
}
