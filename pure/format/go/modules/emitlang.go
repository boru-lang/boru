package modules

import (
	"fmt"
	"strings"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
	format "github.com/boru-lang/boru/pure/format/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// The boru:emitlang module — the EmitLang namespace of named emitters behind
// the `emit` macro word. It is the symmetric inverse of boru:parselang:
// where a parser CONSUMES A SOURCE and yields a value, an emitter CONSUMES A
// VALUE and yields a string.
//
// Every emitter <name> is exported under the partitioned key `emit_<name>`
// and carries the STANDARD emitter signature:
//
//	EmitLang.emit_<name> : [ value:Any opts:Map ] [ String ]
//
// sig[0] is the value to render, sig[1] the named options (`{}` when the
// caller gave none). The `emit` word expands `emit <kind> <opts?> <data>` to
// `EmitLang get emit_<kind> <data> <opts> end` — `data` is the required LAST
// surface argument while `opts` is the optional middle one.
//
// The kind namespace is FIXED: the built-in kinds below are the whole set,
// and registration was removed (`EmitLang.register` survives one release as
// a tombstone raising emit_registry_frozen). Custom emitters are Function
// VALUES — `emit <fn> <data>`, a def-bound name, or a Go-built NewEmitLangFn
// value — which are lexically scoped instead of sharing one flat namespace.
//
// Out-of-band exports (no `emit_` prefix — never reachable via `emit`):
//
//	EmitLang.register  — TOMBSTONE: raises emit_registry_frozen
//	EmitLang.kinds     — list the (fixed) emitter-kind atoms
//
// `emit_auto` is the natural-format dispatcher: it resolves a value's natural
// emit kind (Map/List→json, Table→csv, Xml→xml) and delegates to it.

// buildEmitLang makes boru:emitlang for parent: the FIXED built-in emit kinds
// of format.EmitKinds plus the out-of-band framework words (kinds, the
// register tombstone, emit_auto), on the module's home.
func buildEmitLang(parent *core.Registry) (core.ModuleDesc, error) {
	home, err := pure.ModuleHome("boru:emitlang")
	if err != nil { //covergate:allow ModuleHome with no natives fails only when core.NewRegistry does, on the process's init-time tables, which the importing registry's own construction proved sound (§modules)
		return core.ModuleDesc{}, err
	}
	exports := core.NewOrderedMap()

	// ---- out-of-band: register (TOMBSTONE) ------------------------------
	// The emit kind namespace is fixed; registration was removed. The word
	// survives one release as an unconditional, hint-carrying raise so an
	// existing program fails loudly with the migration path instead of a
	// bare missing-export miss. DryPassWrap mirrors the raise statically, so
	// `boru check` flags the use too (the unquote/splice tombstone pattern).
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "emitlang-register",
		Signatures: []core.Signature{{
			Args:       []*core.Type{},
			Returns:    []*core.Type{},
			BarrierPos: -1,
			Impl:       core.Go(emitRegisterFrozenHandler),
			ReturnsFn:  check.DryPassWrap(emitRegisterFrozenHandler, check.ReturnsStatic()),
		}},
	})
	exports.Set("register", pure.Wrap("emitlang-register", home, pure.WrapSig{Params: []core.FnParam{}, Returns: []*core.Type{}}))

	// ---- out-of-band: kinds -------------------------------------------
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "emitlang-kinds",
		Signatures: []core.Signature{{
			Args:       []*core.Type{},
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
			Impl:       core.Go(emitKindsHandler(exports)),
		}},
	})
	exports.Set("kinds", pure.Wrap("emitlang-kinds", home, pure.WrapSig{Params: []core.FnParam{}, Returns: []*core.Type{core.TList}}))

	// ---- emit_auto: the natural-format dispatcher ---------------------
	// The opts slot carries the UNION Options schema of auto's natural-target
	// kinds (json / csv / xml), so an unknown opts key is a hard dispatch
	// rejection rather than a silently ignored option (G6) — see
	// installBuiltinEmitter for the per-kind rule.
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "emitlang-auto",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TAny, core.TMap},
			Patterns:   map[int]core.Value{1: format.EmitAutoOptsSchema()},
			Returns:    []*core.Type{core.TString},
			BarrierPos: -1,
			Impl:       core.Go(emitAutoHandler),
		}},
	})
	exports.Set("emit_auto", pure.Wrap("emitlang-auto", home, emitterSig([]*core.Type{core.TString})))

	// ---- built-in emit kinds --------------------------------------------
	// The canonical walk-based emitter family (json, jsonic, yaml, csv, tsv,
	// toml, ini, xml) ships in the box — and IS the whole kind set.
	//
	// The kinds live in predefinedEmitters — a Map keyed by kind name — so no
	// per-kind key is hard-coded at the install site. Installation walks the
	// companion order slice, keeping EmitLang.kinds pinned to format.EmitKinds
	// order (module-emitlang.tsv).
	byName, order := predefinedEmitters()
	for _, name := range order {
		if err := installBuiltinEmitter(exports, home, byName[name]); err != nil { //covergate:allow the built-in kind set is static and name-disjoint (format.EmitKinds), so the duplicate-key arm cannot fire; the installer's arm itself is driven directly by TestInstallBuiltinEmitterDuplicate (§modules)
			return core.ModuleDesc{}, err
		}
	}
	return pure.NativeDesc(parent, "EmitLang", home, exports), nil
}

// emitterSig is the wrapper signature of an emitter: the standard
// [value:Any opts:Map] parameters and the results returns.
func emitterSig(returns []*core.Type) pure.WrapSig {
	return pure.WrapSig{
		Params:  []core.FnParam{{Type: core.TAny}, {Type: core.TMap}},
		Returns: returns,
	}
}

// EmitLangSpec describes a Go-implemented emitter for the value constructor
// (NewEmitLangFn). The standard [value:Any opts:Map] prefix is supplied
// automatically; the handler receives args[0]=value, args[1]=opts.
type EmitLangSpec struct {
	// Name is the emitter's name — used in the value's inner native word and
	// in error messages. Lowercase, like the name it will usually be bound to.
	Name string
	// Returns are the emitter's output types (nil → [String]).
	Returns []*core.Type
	// Handler implements the emitter. Required. Receives the value and opts.
	Handler core.Handler

	// optsSchema, when set (an Options type literal), rides the inner
	// native's opts slot as a dispatch Pattern: a CONCRETE opts map with a
	// key outside the schema is a hard signature rejection at check and run
	// time — the G6 options-typo fix (`emit json {prety:true}` must not
	// silently emit compact JSON). Unexported: only the BUILT-IN kinds
	// declare it (builtinEmitSpecs, from format.EmitOptsSchema — the exact
	// key set each Encode reads). A value-form emitter owns its key set, so
	// its opts stay an unchecked plain Map.
	optsSchema core.Value
}

// installBuiltinEmitter registers a shell native that calls the kind's
// handler and exports the standard trivial-delegation wrapper under
// emit_<name>.
func installBuiltinEmitter(exports *core.OrderedMap, home *core.Registry, spec EmitLangSpec) error {
	key := "emit_" + spec.Name
	if _, exists := exports.Get(key); exists {
		return fmt.Errorf("register emitter %q: already registered", spec.Name)
	}
	returns := spec.Returns
	if returns == nil {
		returns = []*core.Type{core.TString}
	}
	inner := "emitlang-host-" + spec.Name
	sig := core.Signature{
		Args:       []*core.Type{core.TAny, core.TMap},
		Returns:    returns,
		BarrierPos: -1,
		Impl:       core.Go(spec.Handler),
	}
	// A built-in kind's known opts keys ride as an Options-schema Pattern so
	// dispatch rejects a typo'd key outright (see EmitLangSpec.optsSchema).
	if core.IsOptionsType(spec.optsSchema) {
		sig.Patterns = map[int]core.Value{1: spec.optsSchema}
	}
	home.RegisterNativeFunc(core.NativeFunc{
		Name:       inner,
		Signatures: []core.Signature{sig},
	})
	exports.Set(key, pure.Wrap(inner, home, emitterSig(returns)))
	return nil
}

// predefinedEmitters returns the FIXED set of built-in emit kinds — the
// canonical walk-based emitter family — as a Map keyed by kind name, together
// with the pinned installation order (format.EmitKinds order). It is the
// single source of the predefined-kind set: buildEmitLang installs every
// entry by walking the order slice, so no per-kind key is hard-coded at the
// call site while EmitLang.kinds stays byte-stable (module-emitlang.tsv). The
// names are disjoint (EmitKinds is disjoint), so each name keys exactly one
// spec.
func predefinedEmitters() (map[string]EmitLangSpec, []string) {
	specs := builtinEmitSpecs()
	byName := make(map[string]EmitLangSpec, len(specs))
	order := make([]string, len(specs))
	for i, spec := range specs {
		byName[spec.Name] = spec
		order[i] = spec.Name
	}
	return byName, order
}

// builtinEmitSpecs returns the emitter kinds backed by the canonical
// walk-based emitter core (format.EmitKinds()). The slice order mirrors
// EmitKinds() and is pinned by EmitLang.kinds (lang/spec/module-emitlang.tsv).
func builtinEmitSpecs() []EmitLangSpec {
	kinds := format.EmitKinds()
	specs := make([]EmitLangSpec, len(kinds))
	for i, k := range kinds {
		schema, _ := format.EmitOptsSchema(k.Name)
		specs[i] = EmitLangSpec{
			Name:       k.Name,
			Returns:    []*core.Type{core.TString},
			Handler:    emitKindHandler(k.Name, k.Encode),
			optsSchema: schema,
		}
	}
	return specs
}

// emitKindHandler builds the emitter native for one kind: it runs the kind's
// Encode over the value and opts, mapping an emit error to its boru code. A
// value nested past core.MaxValueDepth has no text: the encoder's refusal,
// `evaluation_limit`, goes up as it is.
func emitKindHandler(kind string, encode func(core.Value, map[string]any) (string, error)) core.Handler {
	target := "emit_" + kind
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		opts, err := format.OptsToMap(args[1], target)
		if err != nil {
			return nil, err
		}
		s, err := encode(args[0], opts)
		if err != nil {
			if core.IsValueTooDeep(err) {
				return nil, err
			}
			if code := format.EmitErrorCode(err); code != "" {
				return nil, r.BoruError(code, err.Error(), target)
			}
			return nil, r.BoruError("emit_error", kind+": "+err.Error(), target)
		}
		return []core.Value{core.NewString(s)}, nil
	}
}

// emitAutoHandler resolves a value's natural emit kind and delegates to that
// kind's encoder. No natural target → emit_no_natural (with a hint listing
// the built-in kinds).
func emitAutoHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	name, ok := format.NaturalEmitKind(args[0])
	if !ok {
		return nil, r.BoruErrorHint("emit_no_natural",
			"emit: this value has no natural emit format", "emit_auto",
			"name a kind explicitly: emit <kind> <data>. Kinds: "+format.EmitKindNames())
	}
	opts, err := format.OptsToMap(args[1], "emit_auto")
	if err != nil {
		return nil, err
	}
	for _, k := range format.EmitKinds() {
		if k.Name == name {
			s, err := k.Encode(args[0], opts)
			if err != nil {
				if core.IsValueTooDeep(err) {
					return nil, err
				}
				if code := format.EmitErrorCode(err); code != "" {
					return nil, r.BoruError(code, err.Error(), "emit_auto")
				}
				return nil, r.BoruError("emit_error", name+": "+err.Error(), "emit_auto") //covergate:allow module provably-invariant / grammar-defensive guard (§modules)
			}
			return []core.Value{core.NewString(s)}, nil
		}
	}
	return nil, r.BoruError("emit_no_natural", //covergate:allow module provably-invariant / grammar-defensive guard (§modules)
		"emit: no encoder for natural kind "+name, "emit_auto")
}

// emitRegisterFrozenHandler is EmitLang.register's TOMBSTONE: the emit kind
// namespace is FIXED (the built-in kinds are the whole set), so registration
// was removed. An unconditional, hint-carrying raise — the DryPassWrap
// mirror on its signature surfaces the same finding statically.
func emitRegisterFrozenHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return nil, r.BoruErrorHint("emit_registry_frozen",
		"register: the emit kind namespace is fixed — registration was removed", "register",
		"pass the emitter as a Function value instead: def mye (fn [[value:Any opts:Map] [String] [...]])  emit mye <data> — Go hosts build one with NewEmitLangFn")
}

// emitKindsHandler lists the (fixed) emitter-kind atoms (emit_ stripped),
// in registration order. emit_auto is excluded — it is the natural-format
// dispatcher, not a named kind.
func emitKindsHandler(exports *core.OrderedMap) core.Handler {
	return func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		var kinds []core.Value
		for _, k := range exports.Keys() {
			if k == "emit_auto" {
				continue
			}
			if strings.HasPrefix(k, "emit_") {
				kinds = append(kinds, core.NewAtom(strings.TrimPrefix(k, "emit_")))
			}
		}
		return []core.Value{core.NewList(kinds)}, nil
	}
}

// NewEmitLangFn builds an emitter Function VALUE from spec — the value-form
// successor of the removed RegisterHostEmitter. The value carries the
// standard [value:Any opts:Map] prefix, so it satisfies the `emit` word's
// contract (pure.EmitLangFnSigWhy): `emit <name> <data>` works once the value
// is bound to <name>. The emitter owns its opts key set (no Options-schema
// pattern — that is a built-in-kind refinement). The value's inner word
// lives on a home of its own (pure.ModuleHome), so building one builds no
// language.
func NewEmitLangFn(spec EmitLangSpec) (core.Value, error) {
	if spec.Name == "" {
		return core.Value{}, fmt.Errorf("new emitter fn: Name must not be empty")
	}
	if spec.Handler == nil {
		return core.Value{}, fmt.Errorf("new emitter fn %q: Handler must not be nil", spec.Name)
	}
	returns := spec.Returns
	if returns == nil {
		returns = []*core.Type{core.TString}
	}
	inner := "emitlang-value-" + spec.Name
	home, err := pure.ModuleHome("boru:emitlang", core.NativeFunc{
		Name: inner,
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TAny, core.TMap},
			Returns:    returns,
			BarrierPos: -1,
			Impl:       core.Go(spec.Handler),
		}},
	})
	// The home refuses a native whose name is no word's (ADR-005: no
	// panics, the refusal recorded) — surface it as this constructor's
	// error.
	if err != nil {
		return core.Value{}, fmt.Errorf("new emitter fn %q: name is not a valid word (use a plain lowercase name)", spec.Name)
	}
	return pure.Wrap(inner, home, emitterSig(returns)), nil
}
