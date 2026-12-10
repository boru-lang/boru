package pure

import (
	core "github.com/boru-lang/boru/core/go"
)

// inspectNatives installs `inspect` — the machine-readable
// counterpart of `help` for words, values, and types.
//
//	inspect NAME   — NAME is a bare word or a quoted atom. Resolves it
//	                 (type stack, then def stack, then registered word)
//	                 and returns an `Inspect` value — a Map describing
//	                 the thing.
//	inspect V      — anything else (a concrete value, a type literal, a
//	                 record / table / disjunct / enum / typed list /
//	                 typed map / fn-shape / dependent scalar). Returns
//	                 the type inspection of V.
//
// The result shape:
//
//	word inspection:  { name, kind:native|defined|unknown,
//	                    value?, signatures:[{args:[…]}…] }
//	                    (`value` only for a plain `def`-bound value)
//	type inspection:  { name?, type:"<leaf>", kind, …kind-specific }
//	  • for a TYPE value: type = "Type", struct = underlying leaf;
//	  • for a CONCRETE value: type = Parent leaf, no `struct`.
//	  record / table → fields:{k:"<leaf>" …}
//	  object         → parent:"…"?, fields:{k:"<leaf>" …} (incl. inherited)
//	  disjunct       → alternatives:["…" …]
//	  typed_list / typed_map → child:"…"
//	  function_shape → signatures:[{params:[…] returns:[…]} …]
//	  dependent_scalar → leaf, lo:{kind,value}?, hi:{kind,value}?
//	  literal        → (just kind)
//
// The returned value carries Parent `Inspect` but its payload is an
// OrderedMap so it renders and round-trips like a map. Algorithms
// (IsRecordType / AsClassType / IsDepScalar / …) live in the kernel
// (core); this file owns the word name and dispatch wiring.
var inspectNatives = []core.NativeFunc{
	{
		Name: "inspect",

		Signatures: []core.Signature{
			// /q captures the upcoming Word as an Atom; the same sig
			// also matches an explicit Atom on the stack (per
			// signature.go §1.5 — Atom/q subsumes Atom).
			{Args: []*core.Type{core.TAtom}, QuoteArgs: map[int]bool{0: true}, Impl: core.Go(inspectAtomHandler), Returns: []*core.Type{core.TInspect}, BarrierPos: -1},
			{Args: []*core.Type{core.TAny}, Impl: core.Go(inspectTypeHandler), Returns: []*core.Type{core.TInspect}, BarrierPos: -1},
		},
	},

	// canon — render any value as canonical boru source (core.CanonValue):
	// the same renderer the spec suites and the doc-example harness
	// compare against. For DATA values — scalars, atoms (`name/q`),
	// paths, none, type literals, plain and flex Node trees — the
	// result is ROUND-TRIPPABLE source: evaluating it (e.g. via
	// `Vm.run`) reproduces an equivalent value, with flexness marked at
	// every level (`(flex {a:(flex [1])})`). Values whose identity is
	// the live container (Store, Array, object instances, functions,
	// timers) still render, but rebuilding them from source produces a
	// FRESH thing — identity does not round-trip, only the rendering.
	{
		Name: "canon",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TAny}, Impl: core.Go(canonHandler), Returns: []*core.Type{core.TString}, BarrierPos: -1},
		},
	},
}

func canonHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	// The answer is source that reads back as the value, or an error: a
	// value nested past MaxValueDepth has no source form.
	src, err := core.CanonValueStrict(args[0])
	if err != nil {
		return nil, err
	}
	return []core.Value{core.NewString(src)}, nil
}

func inspectAtomHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	name, _ := args[0].AsConcreteAtom()
	if tv, ok := r.TopTypeBody(name); ok {
		return []core.Value{buildTypeInspection(name, tv)}, nil
	}
	if top, ok := r.Defs.Top(name); ok {
		// FnDef / Function defs are functions, not types — report
		// their sig structure via buildInspection instead of treating
		// the def as a type body.
		if core.IsTypeBody(&top) && !top.Parent().Equal(core.TFunction) {
			return []core.Value{buildTypeInspection(name, top)}, nil
		}
	}
	// Builtin arm of the canonical cascade: any type registered after
	// parser init reaches this handler as a captured Atom (`inspect
	// Date`), exactly like a user type — without this arm it rendered
	// kind:unknown (NUR059).
	if t, ok := core.ResolveBuiltinTypeName(name); ok {
		return []core.Value{buildTypeInspection(name, core.NewTypeLiteral(t))}, nil
	}
	return []core.Value{buildInspection(r, name)}, nil
}

func inspectTypeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	return []core.Value{buildTypeInspection("", args[0])}, nil
}

// buildInspection constructs a word-inspection map for the named word.
func buildInspection(r *core.Registry, name string) core.Value {
	result := core.NewOrderedMap()
	result.Set("name", core.NewString(name))

	fn := r.Lookup(name)
	if fn == nil {
		if r.Defs.Has(name) {
			result.Set("kind", core.NewAtom("defined"))
			// A plain `def`-bound value (not a registered word): include
			// the value itself, e.g. `def f 99; inspect f` → {…value:99…}.
			if v, ok := r.Defs.Top(name); ok {
				result.Set("type", core.NewString(v.Parent().Leaf()))
				result.Set("value", v)
			}
			result.Set("signatures", core.NewList(nil))
			return core.NewValueRaw(core.TInspect, core.MapPayload{M: result})
		}
		result.Set("kind", core.NewAtom("unknown"))
		result.Set("signatures", core.NewList(nil))
		return core.NewValueRaw(core.TInspect, core.MapPayload{M: result})
	}

	// Every inspection reports a `type`: a word bound to a function is a
	// value like any other, and by ADR-011 there is exactly one Function
	// type for it to have. Without this the word form was the only
	// inspection with no `type` key at all, so `inspect f` and
	// `inspect 2` answered different questions.
	result.Set("type", core.NewString(core.TFunction.Leaf()))

	ownSigs := fn.OwnSigs()
	isDefined := false
	for i := range ownSigs {
		if len(ownSigs[i].Body()) > 0 {
			isDefined = true
			break
		}
	}
	if isDefined {
		result.Set("kind", core.NewAtom("defined"))
	} else {
		result.Set("kind", core.NewAtom("native"))
	}

	// Iterate the full aggregate dispatch table (which, for a boru fn,
	// includes the synthetic 0-arg fallback rendered as {args:[]}) so the
	// inspect surface matches the dispatcher's view.
	var sigMaps []core.Value
	for _, sig := range fn.Signatures {
		sm := core.NewOrderedMap()

		var argVals []core.Value
		for _, argType := range sig.ArgTypes() {
			argVals = append(argVals, core.NewString(argType.Leaf()))
		}
		if argVals == nil {
			argVals = []core.Value{}
		}
		sm.Set("args", core.NewList(argVals))

		// The RETURN types. Omitting them made `inspect` an incomplete
		// answer to "what is this function's signature?" — half a
		// contract, with no way to recover the other half. Shared with
		// `describe` (SigReturnNames) so the two surfaces agree.
		retVals := []core.Value{}
		for _, retName := range SigReturnNames(name, sig) {
			retVals = append(retVals, core.NewString(retName))
		}
		sm.Set("returns", core.NewList(retVals))

		sigMaps = append(sigMaps, core.NewMap(sm))
	}
	if sigMaps == nil { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
		sigMaps = []core.Value{}
	}
	result.Set("signatures", core.NewList(sigMaps))

	return core.NewValueRaw(core.TInspect, core.MapPayload{M: result})
}

// buildTypeInspection constructs a type-inspection map for a type value.
func buildTypeInspection(name string, tv core.Value) core.Value {
	result := core.NewOrderedMap()

	if name != "" {
		result.Set("name", core.NewString(name))
	}

	// A TYPE value (a bare type literal, or a structural type body) has
	// type-of `*Type`; its underlying structure leaf goes to `struct`.
	// A concrete value reports its own Parent leaf as `type` and has no
	// `struct`.
	if core.IsBareTypeNode(&tv) || core.IsTypeBody(&tv) || core.IsRecordShape(tv) {
		result.Set("type", core.NewString("Type"))
		result.Set("struct", core.NewString(core.TypeNameOf(tv)))
	} else {
		result.Set("type", core.NewString(tv.Parent().Leaf()))
	}

	switch {
	case core.IsRecordType(tv):
		result.Set("kind", core.NewAtom("record"))
		rt, _ := core.AsRecordType(tv)
		fields := core.NewOrderedMap()
		for _, k := range rt.Fields.Keys() {
			v, _ := rt.Fields.Get(k)
			fields.Set(k, core.NewString(core.TypeNameOf(v)))
		}
		result.Set("fields", core.NewMap(fields))

	case core.IsRecordShape(tv):
		result.Set("kind", core.NewAtom("record"))
		m, _ := core.AsMap(tv)
		fields := core.NewOrderedMap()
		for _, k := range m.Keys() {
			v, _ := m.Get(k)
			fields.Set(k, core.NewString(core.TypeNameOf(v)))
		}
		result.Set("fields", core.NewMap(fields))

	case core.IsClassType(&tv):
		result.Set("kind", core.NewAtom("object"))
		oi, _ := core.AsClassType(tv)
		if oi.Parent != nil {
			result.Set("parent", core.NewString(oi.Parent.Name))
		}
		af := oi.AllFields()
		fields := core.NewOrderedMap()
		for _, k := range af.Keys() {
			v, _ := af.Get(k)
			fields.Set(k, core.NewString(core.TypeNameOf(v)))
		}
		result.Set("fields", core.NewMap(fields))

	case core.IsTableType(tv):
		result.Set("kind", core.NewAtom("table"))
		tt, _ := core.AsTableType(tv)
		fields := core.NewOrderedMap()
		for _, k := range tt.Record.Fields.Keys() {
			v, _ := tt.Record.Fields.Get(k)
			fields.Set(k, core.NewString(core.TypeNameOf(v)))
		}
		result.Set("fields", core.NewMap(fields))

	case core.IsDisjunct(&tv):
		result.Set("kind", core.NewAtom("disjunct"))
		di, _ := core.AsDisjunct(tv)
		alts := make([]core.Value, len(di.Alternatives))
		for i, alt := range di.Alternatives {
			alts[i] = core.NewString(core.TypePathOf(alt))
		}
		result.Set("alternatives", core.NewList(alts))

	case core.IsTypedList(&tv):
		result.Set("kind", core.NewAtom("typed_list"))
		ci, _ := core.AsChildType(tv)
		result.Set("child", core.NewString(core.TypePathOf(ci.Child)))

	case core.IsTypedMap(&tv):
		result.Set("kind", core.NewAtom("typed_map"))
		ci, _ := core.AsChildType(tv)
		result.Set("child", core.NewString(core.TypePathOf(ci.Child)))

	case core.ValueType(tv).Equal(core.TFnUndef):
		result.Set("kind", core.NewAtom("function_shape"))
		uInfo, _ := tv.Data().(core.FnUndefInfo)
		sigs := make([]core.Value, 0, len(uInfo.Sigs))
		for _, spec := range uInfo.Sigs {
			sig := core.NewOrderedMap()
			params := make([]core.Value, len(spec.Params))
			for i, p := range spec.Params {
				params[i] = core.NewString(p.Type.Leaf())
			}
			sig.Set("params", core.NewList(params))
			rets := make([]core.Value, len(spec.Returns))
			for i, ret := range spec.Returns {
				rets[i] = core.NewString(ret.Leaf())
			}
			sig.Set("returns", core.NewList(rets))
			sigs = append(sigs, core.NewMap(sig))
		}
		result.Set("signatures", core.NewList(sigs))

	case tv.IsDepScalar():
		result.Set("kind", core.NewAtom("dependent_scalar"))
		info, _ := tv.AsDepScalar()
		result.Set("leaf", core.NewString(tv.Parent().Name()))
		if info.Lo != nil {
			lo := core.NewOrderedMap()
			lo.Set("kind", core.NewString(core.BoundToKind(info.Lo, true).String()))
			lo.Set("value", info.Lo.Value)
			result.Set("lo", core.NewMap(lo))
		}
		if info.Hi != nil {
			hi := core.NewOrderedMap()
			hi.Set("kind", core.NewString(core.BoundToKind(info.Hi, false).String()))
			hi.Set("value", info.Hi.Value)
			result.Set("hi", core.NewMap(hi))
		}

	default:
		result.Set("kind", core.NewAtom("literal"))
	}

	return core.NewValueRaw(core.TInspect, core.MapPayload{M: result})
}
