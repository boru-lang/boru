package modules

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// buildType builds the "boru:type-util" native module — the second-
// tier type-operation vocabulary. The core type ops (refine, pathof,
// typeof, enum, is, teq, tpartial, guard, base, convert, tor, tand,
// tany, tall) are boru built-ins. This module covers the rest.
//
// After import, words are accessed via dot notation: TypeUtil.pick,
// TypeUtil.exclude, TypeUtil.lca, etc. The `t` prefix is dropped because the
// `type.` qualifier already disambiguates.
//
// Arg-order convention for module words:
//
//   - Surface form `a op b` (binary, swap) — `a` is on the stack
//     before the call, `b` is the forward arg. Each FnDef wrapper
//     uses a sig that requires the forward arg to come first
//     (BarrierPos=1 with the forward-typed param at sig[0]).
//   - In the FnDef body, execFnDefSig pushes wrapper args[0..N-1]
//     onto the stack in order — so the last-collected (the stack
//     operand) ends up on top. The inner native is therefore
//     written with args[0] = surface-LEFT (top of stack), args[1]
//     = surface-RIGHT (deeper).
//
// See design/legacy/TYPE-OPERATIONS.8.ignore.
func buildType(parent *core.Registry) (core.ModuleDesc, error) {
	// tpartial moved here from core; it lives in the home beside the
	// module's own words and is exported too.
	natives := append(typeModuleNatives(), pure.TPartialNatives()...)
	return pure.BuildNative(parent, "boru:type-util", "TypeUtil", natives, typeExportMap)
}

// typeExportMap builds TypeUtil's exports over the module's home.
func typeExportMap(subReg *core.Registry) *core.OrderedMap {
	exports := pure.WrapNatives(pure.TPartialNatives(), subReg)

	// Unary Any -> Type.
	for _, name := range []string{"required", "parent", "root", "nominal"} {
		exports.Set(name, pure.WrapTyped(name, subReg, core.TType, core.TAny))
	}

	// Unary Any -> List (typed [:Type]).
	for _, name := range []string{"paramsof", "alts"} {
		exports.Set(name, pure.WrapTyped(name, subReg, core.TList, core.TAny))
	}

	// Unary Any -> Any.
	exports.Set("returnsof", pure.WrapTyped("returnsof", subReg, core.TAny, core.TAny))

	// Unary Any -> Integer.
	exports.Set("arityof", pure.WrapTyped("arityof", subReg, core.TInteger, core.TAny))

	// Binary Any Any -> Type (both args TAny — the wrapper accepts
	// either dispatch order; the handler validates). `merge` is also
	// a built-in word, so the inner native is registered as `_t_merge`
	// to avoid the dispatch path hitting the built-in via reg.Lookup —
	// the wrapper carries the same clash-avoiding name (the FnDef name
	// doubles as the body word) while the export keeps the clean key.
	exports.Set("exclude", pure.WrapTyped("exclude", subReg, core.TType, core.TAny, core.TAny))
	exports.Set("extract", pure.WrapTyped("extract", subReg, core.TType, core.TAny, core.TAny))
	exports.Set("merge", pure.WrapTyped("_t_merge", subReg, core.TType, core.TAny, core.TAny))
	exports.Set("lca", pure.WrapTyped("lca", subReg, core.TType, core.TAny, core.TAny))

	// Any List -> Type (pick/omit). Surface form: `record op [list]`.
	// `pick` is a built-in stack op, so the inner is registered as
	// `_t_pick` to avoid the clash. Uses [TAny, TAny] like the other
	// binary wrappers so post-forward-collection dispatch matches
	// uniformly; the handler validates types.
	exports.Set("pick", pure.WrapTyped("_t_pick", subReg, core.TType, core.TAny, core.TAny))
	exports.Set("omit", pure.WrapTyped("omit", subReg, core.TType, core.TAny, core.TAny))

	// Any Atom -> Type (brand). Surface form: `BaseType brand tag/q`.
	// Same [TAny, TAny] shape as the other binary wrappers; the handler
	// validates the tag-atom and base-type arguments.
	exports.Set("brand", pure.WrapTyped("brand", subReg, core.TType, core.TAny, core.TAny))

	return exports
}

// ---- Common helpers ----

func typeBodyArg(v core.Value, opName string, r *core.Registry) (core.Value, error) {
	if !core.IsTypeBody(&v) {
		return core.Value{}, r.BoruError("type_error",
			fmt.Sprintf("%s: argument must be a type, got %s", opName, v.String()), opName)
	}
	return v, nil
}

// altSubtypes reports whether alt is target itself or one of its
// subtypes. Used by TypeUtil.exclude / TypeUtil.extract to give the
// TypeScript-style `Exclude<T,U>` / `Extract<T,U>` semantics where
// removing/keeping `Number` from a disjunct affects every numeric
// subtype (Integer, Float). Walks the ancestry chain by `*Type.ID`
// so non-canonical pointers from `latticeNode` still match.
//
// Structural type bodies (record/disjunct/object) fall back to
// strict equality — set-algebra over those is reserved for future
// work. Two bodies whose comparison would walk past MaxValueDepth are
// refused, `evaluation_limit`: the word's answer is which alternatives
// are equal, and the lenient form would find none (NUR535).
func altSubtypes(alt, target core.Value) (bool, error) {
	if core.IsBareTypeNode(&alt) && core.IsBareTypeNode(&target) {
		aNode := &alt
		tNode := &target
		for d := aNode; d != nil; d = d.Parent() {
			if core.IDOf(d) != "" && core.IDOf(tNode) != "" && core.IDOf(d) == core.IDOf(tNode) {
				return true, nil
			}
			if d == tNode { //covergate:allow module provably-invariant / grammar-defensive guard (§modules)
				return true, nil
			}
		}
		return false, nil
	}
	return core.ValuesEqualStrict(alt, target)
}

// (typedTypeList helper removed: returning regular Lists from the
// module words renders cleanly; the [:Type] static-contract claim is
// documented but not enforced at the runtime value level.)

func fieldsOf(v core.Value) *core.OrderedMap {
	switch {
	case core.IsRecordType(v):
		rec, _ := core.AsRecordType(v)
		return rec.Fields
	case core.IsClassType(&v):
		info, _ := core.AsClassType(v)
		return info.AllFields()
	}
	return nil
}

func constructRecordOrObjectLike(original core.Value, newFields *core.OrderedMap, r *core.Registry) core.Value {
	if core.IsRecordType(original) {
		return core.NewRecordType(newFields)
	}
	id := r.GenerateObjectTypeID()
	info := core.ClassTypeInfo{
		Fields: newFields,
		Parent: nil,
		ID:     id,
	}
	def := r.Types.MintType(id, core.TClass)
	return core.NewClassType(def, info)
}

func stripNoneFromField(t core.Value) core.Value {
	if !core.IsDisjunct(&t) {
		return t
	}
	disj, _ := core.AsDisjunct(t)
	kept := make([]core.Value, 0, len(disj.Alternatives))
	for _, alt := range disj.Alternatives {
		if !core.IsNoneShape(alt) {
			kept = append(kept, alt)
		}
	}
	if len(kept) == 0 {
		return t
	}
	if len(kept) == 1 {
		return kept[0]
	}
	return core.NewDisjunct(kept)
}

func latticeNode(v core.Value) *core.Type {
	if core.IsBareTypeNode(&v) {
		return core.NodeOf(&v)
	}
	return v.Parent()
}

// fnSigs returns the signature list for a Function / FnDef / FnUndef value.
// returnsofResult computes returnsof's output for fn: the single declared
// return Type, a List of return Types, or Any when fn has no resolvable
// signature. Shared by the runtime handler and the check-mode ReturnsFn so the
// static type the compiler bakes matches the value the VM produces.
func returnsofResult(fn core.Value, r *core.Registry) (core.Value, error) {
	sigs, err := fnSigs(fn, "TypeUtil.returnsof", r)
	if err != nil {
		return core.Value{}, err
	}
	if len(sigs) == 0 || len(sigs[0].Returns) == 0 {
		return core.NewTypeLiteral(core.TAny), nil
	}
	returns := sigs[0].Returns
	if len(returns) == 1 {
		return core.NewTypeLiteral(returns[0]), nil
	}
	elems := make([]core.Value, len(returns))
	for i, rt := range returns {
		elems[i] = core.NewTypeLiteral(rt)
	}
	return core.NewList(elems), nil
}

func fnSigs(v core.Value, opName string, r *core.Registry) ([]core.FnSig, error) {
	if fn, ok := v.Data().(*core.FnDefInfo); ok {
		return fn.OwnSigs(), nil
	}
	if fnu, ok := v.Data().(core.FnUndefInfo); ok {
		out := make([]core.FnSig, len(fnu.Sigs))
		for i, s := range fnu.Sigs {
			out[i] = core.FnSig{Params: s.Params, Returns: s.Returns}
		}
		return out, nil
	}
	return nil, r.BoruError("type_error",
		fmt.Sprintf("%s: expected a Function or FunctionSignature, got %s", opName, v.String()), opName)
}

// fieldNames decodes a list of field-name atoms/strings into []string.
func fieldNames(list core.Value, opName string, r *core.Registry) ([]string, error) {
	if !core.IsConcrete(&list) {
		return nil, r.BoruError("type_error",
			opName+": expected a concrete list of field names", opName)
	}
	lst, _ := core.AsList(list)
	out := make([]string, 0, lst.Len())
	for i := 0; i < lst.Len(); i++ {
		e := lst.Get(i)
		switch {
		case core.IsAtom(e):
			a, _ := core.AsAtom(e)
			out = append(out, a)
		case e.Parent() != nil && e.Parent().Equal(core.TString):
			s, _ := core.AsString(e)
			out = append(out, s)
		default:
			return nil, r.BoruError("type_error",
				fmt.Sprintf("%s: field-name element must be Atom or String, got %s", opName, e.String()), opName)
		}
	}
	return out, nil
}

// ---- Inner native handlers ----
//
// All binary handlers below read args using the standard infix-form
// convention: args[0] = forward arg (surface-RIGHT), args[1] = stack
// arg (surface-LEFT). For `target TypeUtil.exclude what`, args[0]=what,
// args[1]=target.

func typeModuleNatives() []core.NativeFunc {
	return []core.NativeFunc{
		// --- exclude (set difference) ---
		{
			Name: "exclude",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny, core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					what, err := typeBodyArg(args[0], "TypeUtil.exclude", r)
					if err != nil {
						return nil, err
					}
					target, err := typeBodyArg(args[1], "TypeUtil.exclude", r)
					if err != nil {
						return nil, err
					}
					targetAlts := core.FlattenDisjunctAlts(target)
					removeSet := core.FlattenDisjunctAlts(what)
					kept := make([]core.Value, 0, len(targetAlts))
					for _, alt := range targetAlts {
						drop := false
						for _, rm := range removeSet {
							// Drop alt if it equals or is a subtype of any
							// remove-set member — matches TypeScript's
							// `Exclude<T,U>` "remove subtypes of U" semantic.
							sub, err := altSubtypes(alt, rm)
							if err != nil {
								return nil, err
							}
							if sub {
								drop = true
								break
							}
						}
						if !drop {
							kept = append(kept, alt)
						}
					}
					if len(kept) == 0 {
						return []core.Value{core.NewTypeLiteral(core.TNever)}, nil
					}
					if len(kept) == 1 {
						return []core.Value{kept[0]}, nil
					}
					return []core.Value{core.NewDisjunct(kept)}, nil
				}),
				Returns: []*core.Type{core.TType}, BarrierPos: -1,
			}},
		},

		// --- extract (set intersection) ---
		{
			Name: "extract",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny, core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					what, err := typeBodyArg(args[0], "TypeUtil.extract", r)
					if err != nil {
						return nil, err
					}
					target, err := typeBodyArg(args[1], "TypeUtil.extract", r)
					if err != nil {
						return nil, err
					}
					targetAlts := core.FlattenDisjunctAlts(target)
					keepSet := core.FlattenDisjunctAlts(what)
					kept := make([]core.Value, 0, len(targetAlts))
					for _, alt := range targetAlts {
						for _, k := range keepSet {
							// Keep alt if it equals or is a subtype of any
							// keep-set member — matches TypeScript's
							// `Extract<T,U>` "keep subtypes of U" semantic.
							sub, err := altSubtypes(alt, k)
							if err != nil {
								return nil, err
							}
							if sub {
								kept = append(kept, alt)
								break
							}
						}
					}
					if len(kept) == 0 {
						return []core.Value{core.NewTypeLiteral(core.TNever)}, nil
					}
					if len(kept) == 1 {
						return []core.Value{kept[0]}, nil
					}
					return []core.Value{core.NewDisjunct(kept)}, nil
				}),
				Returns: []*core.Type{core.TType}, BarrierPos: -1,
			}},
		},

		// --- required (strip None from every field) ---
		{
			Name: "required",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					t := args[0]
					fields := fieldsOf(t)
					if fields == nil {
						return nil, r.BoruError("type_error",
							fmt.Sprintf("TypeUtil.required: argument must be a Record or Object type, got %s", t.String()), "required")
					}
					newFields := core.NewOrderedMap()
					for _, k := range fields.Keys() {
						ft, _ := fields.Get(k)
						newFields.Set(k, stripNoneFromField(ft))
					}
					return []core.Value{constructRecordOrObjectLike(t, newFields, r)}, nil
				}),
				Returns: []*core.Type{core.TType}, BarrierPos: -1,
			}},
		},

		// --- pick (retain only named fields) ---
		// args[0] = list of field names (forward); args[1] = record/object (stack).
		{
			Name: "_t_pick",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny, core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					namesList := args[0]
					t := args[1]
					fields := fieldsOf(t)
					if fields == nil {
						return nil, r.BoruError("type_error",
							fmt.Sprintf("TypeUtil.pick: first argument must be a Record or Object type, got %s", t.String()), "pick")
					}
					names, err := fieldNames(namesList, "TypeUtil.pick", r)
					if err != nil {
						return nil, err
					}
					wanted := map[string]bool{}
					for _, n := range names {
						wanted[n] = true
					}
					newFields := core.NewOrderedMap()
					for _, k := range fields.Keys() {
						if wanted[k] {
							v, _ := fields.Get(k)
							newFields.Set(k, v)
						}
					}
					return []core.Value{constructRecordOrObjectLike(t, newFields, r)}, nil
				}),
				Returns: []*core.Type{core.TType}, BarrierPos: -1,
			}},
		},

		// --- omit (drop named fields) ---
		// args[0] = list of field names (forward); args[1] = record/object (stack).
		{
			Name: "omit",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny, core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					namesList := args[0]
					t := args[1]
					fields := fieldsOf(t)
					if fields == nil {
						return nil, r.BoruError("type_error",
							fmt.Sprintf("TypeUtil.omit: first argument must be a Record or Object type, got %s", t.String()), "omit")
					}
					names, err := fieldNames(namesList, "TypeUtil.omit", r)
					if err != nil {
						return nil, err
					}
					dropped := map[string]bool{}
					for _, n := range names {
						dropped[n] = true
					}
					newFields := core.NewOrderedMap()
					for _, k := range fields.Keys() {
						if !dropped[k] {
							v, _ := fields.Get(k)
							newFields.Set(k, v)
						}
					}
					return []core.Value{constructRecordOrObjectLike(t, newFields, r)}, nil
				}),
				Returns: []*core.Type{core.TType}, BarrierPos: -1,
			}},
		},

		// --- merge (combine two records/objects, unify on overlap) ---
		// `a merge b`: args[0]=b (forward), args[1]=a (stack). Result is
		// constructed as a's shape (Record stays Record, Object stays Object).
		{
			Name: "_t_merge",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny, core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					b := args[0]
					a := args[1]
					af := fieldsOf(a)
					bf := fieldsOf(b)
					if af == nil || bf == nil {
						return nil, r.BoruError("type_error",
							fmt.Sprintf("TypeUtil.merge: both arguments must be Record or Object types, got %s and %s", a.String(), b.String()), "merge")
					}
					newFields := core.NewOrderedMap()
					for _, k := range af.Keys() {
						v, _ := af.Get(k)
						newFields.Set(k, v)
					}
					for _, k := range bf.Keys() {
						vb, _ := bf.Get(k)
						if existing, ok := newFields.Get(k); ok {
							// Two fields nested past the depth bound have no
							// meet: refused, not a pair that cannot unify (NUR535).
							unified, uerr := core.UnifyExplain(existing, vb)
							if uerr != nil {
								if core.IsValueTooDeep(uerr) {
									return nil, core.ValueTooDeep("merge")
								}
								return nil, r.BoruError("type_error",
									fmt.Sprintf("TypeUtil.merge: field %q cannot unify (%s vs %s)", k, existing.String(), vb.String()), "merge")
							}
							newFields.Set(k, unified)
						} else {
							newFields.Set(k, vb)
						}
					}
					return []core.Value{constructRecordOrObjectLike(a, newFields, r)}, nil
				}),
				Returns: []*core.Type{core.TType}, BarrierPos: -1,
			}},
		},

		// --- paramsof (function parameter types) ---
		{
			Name: "paramsof",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					fn := args[0]
					sigs, err := fnSigs(fn, "TypeUtil.paramsof", r)
					if err != nil {
						return nil, err
					}
					if len(sigs) == 0 {
						return []core.Value{core.NewList(nil)}, nil
					}
					params := sigs[0].Params
					elems := make([]core.Value, 0, len(params))
					for _, p := range params {
						if p.Type == nil {
							elems = append(elems, core.NewTypeLiteral(core.TAny))
						} else {
							elems = append(elems, core.NewTypeLiteral(p.Type))
						}
					}
					return []core.Value{core.NewList(elems)}, nil
				}),
				Returns: []*core.Type{core.TList}, BarrierPos: -1,
			}},
		},

		// --- returnsof (function return type) ---
		{
			Name: "returnsof",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					v, err := returnsofResult(args[0], r)
					if err != nil {
						return nil, err
					}
					return []core.Value{v}, nil
				}),
				// Static return: the fn's declared return type is known at check time
				// for a concrete fn (the same value the handler computes), so report it
				// precisely instead of the opaque TAny — that makes the output a
				// concrete type node (not a dynamic carrier), so the dispatch bakes a
				// CALL_NATIVE like arityof/typeof rather than declining as a dynamic
				// output. A non-resolvable (carrier/dynamic) fn falls back to a dynamic
				// carrier, which still declines.
				ReturnsFn: func(args []core.Value, r *core.Registry) []core.Value {
					v, err := returnsofResult(args[0], r)
					if err != nil {
						return []core.Value{core.NewCarrier(core.TAny)}
					}
					return []core.Value{v}
				},
				Returns: []*core.Type{core.TAny}, BarrierPos: -1,
			}},
		},

		// --- arityof (number of required, non-optional params) ---
		{
			Name: "arityof",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					fn := args[0]
					sigs, err := fnSigs(fn, "TypeUtil.arityof", r)
					if err != nil {
						return nil, err
					}
					if len(sigs) == 0 {
						return []core.Value{core.NewInteger(0)}, nil
					}
					n := int64(0)
					for _, p := range sigs[0].Params {
						if !p.Optional {
							n++
						}
					}
					return []core.Value{core.NewInteger(n)}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},

		// --- parent (direct lattice parent) ---
		{
			Name: "parent",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					t, err := typeBodyArg(args[0], "TypeUtil.parent", r)
					if err != nil {
						return nil, err
					}
					node := latticeNode(t)
					if node == nil || node.Parent() == nil {
						return []core.Value{core.NewTypeLiteral(core.TAny)}, nil
					}
					return []core.Value{core.NewTypeLiteral(node.Parent())}, nil
				}),
				Returns: []*core.Type{core.TType}, BarrierPos: -1,
			}},
		},

		// --- root (top of the branch) ---
		{
			Name: "root",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					t, err := typeBodyArg(args[0], "TypeUtil.root", r)
					if err != nil {
						return nil, err
					}
					node := latticeNode(t)
					if node == nil { //covergate:allow module provably-invariant / grammar-defensive guard (§modules)
						return []core.Value{core.NewTypeLiteral(core.TAny)}, nil
					}
					for node.Parent() != nil && !node.Parent().Equal(core.TAny) {
						node = node.Parent()
					}
					return []core.Value{core.NewTypeLiteral(node)}, nil
				}),
				Returns: []*core.Type{core.TType}, BarrierPos: -1,
			}},
		},

		// --- lca (least common ancestor of two types) ---
		{
			Name: "lca",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny, core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					a, err := typeBodyArg(args[0], "TypeUtil.lca", r)
					if err != nil {
						return nil, err
					}
					b, err := typeBodyArg(args[1], "TypeUtil.lca", r)
					if err != nil {
						return nil, err
					}
					// core.CommonAncestorType uses pointer identity, but
					// latticeNode returns &v of a stack-local Value copy —
					// pointers don't match canonical kernel nodes. Walk by
					// ID instead.
					aNode := latticeNode(a)
					bNode := latticeNode(b)
					seen := map[string]*core.Type{}
					for d := aNode; d != nil; d = d.Parent() {
						if core.IDOf(d) != "" {
							seen[core.IDOf(d)] = d
						}
					}
					for d := bNode; d != nil; d = d.Parent() {
						if core.IDOf(d) != "" {
							if hit, ok := seen[core.IDOf(d)]; ok {
								return []core.Value{core.NewTypeLiteral(hit)}, nil
							}
						}
					}
					return []core.Value{core.NewTypeLiteral(core.TAny)}, nil
				}),
				Returns: []*core.Type{core.TType}, BarrierPos: -1,
			}},
		},

		// --- alts (disjunct alternatives) ---
		{
			Name: "alts",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					t, err := typeBodyArg(args[0], "TypeUtil.alts", r)
					if err != nil {
						return nil, err
					}
					alts := core.FlattenDisjunctAlts(t)
					return []core.Value{core.NewList(alts)}, nil
				}),
				Returns: []*core.Type{core.TList}, BarrierPos: -1,
			}},
		},

		// --- nominal (alias for refine 1-arg) ---
		{
			Name: "nominal",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					t, err := typeBodyArg(args[0], "TypeUtil.nominal", r)
					if err != nil {
						return nil, err
					}
					base := latticeNode(t)
					if base == nil { //covergate:allow module provably-invariant / grammar-defensive guard (§modules)
						return nil, r.BoruError("type_error",
							"TypeUtil.nominal: argument must be a lattice-resident type", "nominal")
					}
					anon := r.Types.MintRefinePrefab(core.NodeOf(base))
					return []core.Value{core.NewTypeLiteral(anon)}, nil
				}),
				Returns: []*core.Type{core.TType}, BarrierPos: -1,
			}},
		},

		// --- brand (nominal subtype with a tag atom) ---
		// `BaseType brand tag/q`: args[0]=tag (forward), args[1]=BaseType (stack).
		{
			Name: "brand",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny, core.TAny},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					tag, err := args[0].AsConcreteAtom()
					if err != nil {
						return nil, err
					}
					t, err := typeBodyArg(args[1], "TypeUtil.brand", r)
					if err != nil {
						return nil, err
					}
					base := latticeNode(t)
					if base == nil { //covergate:allow module provably-invariant / grammar-defensive guard (§modules)
						return nil, r.BoruError("type_error",
							"TypeUtil.brand: base must be a lattice-resident type", "brand")
					}
					anon := r.Types.MintRefinePrefab(core.NodeOf(base))
					anon.SetName("brand:" + tag)
					return []core.Value{core.NewTypeLiteral(anon)}, nil
				}),
				Returns: []*core.Type{core.TType}, BarrierPos: -1,
			}},
		},
	}
}
