package pure

import (
	core "github.com/boru-lang/boru/core/go"
)

// unifyNatives covers the `unify` word — the surface-level entry
// point to the engine's structural unification algorithm.
//
//	a b unify     → [unified, true]  on success
//	a b unify     → ["~unify-fail", false]  on failure
//
// The algorithm (Unify and friends) lives in core/go/unify.go; this
// file owns the word name, dispatch wiring, and the Go-level adapter
// (unifyHandler) that converts an core.Unify result into the boru
// stack shape.
var unifyNatives = []core.NativeFunc{
	{
		Name: "unify",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TAny, core.TAny},
			Impl:      core.Go(unifyHandler),
			Returns:   []*core.Type{core.TAny, core.TBoolean},
			ReturnsFn: unifyFoldReturns, BarrierPos: -1,
		}},
	},
}

// unifyFoldReturns folds `unify` at check time when BOTH operands are
// statically-known INERT values — a bare type node, or concrete scalar /
// list / map data (recursively; type literals allowed inside containers,
// exactly the pattern-map shape unify consumes). The unification is a pure
// function of such operands, so the checked result IS the runtime result:
// `unify 2 3` types as (String, Boolean) — the "~unify-fail" arm — and
// `Node unify {a:1}` as (Map, Boolean). Identity-bearing operands (flex
// stores, class instances) and carriers fall back to the declared shape.
func unifyFoldReturns(args []core.Value, r *core.Registry) []core.Value {
	fallback := []core.Value{core.NewDynamicCarrier(core.TAny), core.NewCarrier(core.TBoolean)}
	if len(args) != 2 || !unifyFoldable(args[0]) || !unifyFoldable(args[1]) {
		return fallback
	}
	out, err := unifyHandler(args, nil, nil, r)
	if err != nil || len(out) != 2 { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
		return fallback
	}
	// A Disjunct result is a type-as-VALUE — ride it dynamic so carrier-side
	// consumers don't misread it as a union carrier (same rule as the
	// tany/tall fold).
	if core.IsDisjunct(&out[0]) { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
		out[0] = core.NewDynamicCarrierValue(out[0])
	}
	return out
}

// unifyFoldable: a bare type node, or fully-concrete inert data (scalars,
// none, lists/maps of the same — type literals admitted inside containers).
// It reads the value on a count (value_depth.go) and answers the careful
// way for one nested past the bound — a flex map that holds itself reads
// as a map here, and has no end: not foldable. The fold is the
// unification, which would refuse it.
func unifyFoldable(v core.Value) bool {
	var w valueWalk
	return w.foldable(v)
}

// foldableIn is foldable a level down: false — the walk over — past the
// bound.
func (w *valueWalk) foldableIn(v core.Value) bool {
	if !w.Enter() {
		return false
	}
	ok := w.foldable(v)
	w.Leave()
	return ok
}

// foldable is unifyFoldable at one level of its walk.
func (w *valueWalk) foldable(v core.Value) bool {
	if core.IsBareTypeNode(&v) {
		return true
	}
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
			if !w.foldableIn(l.Get(i)) {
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
			if !w.foldableIn(e) {
				return false
			}
		}
		return true
	default:
		return v.Parent().ConformsTo(core.TScalar) || v.Parent().Equal(core.TNone)
	}
}

// unifyHandler is the word's answer: the unified value, or the failure
// marker. A pair nested past MaxValueDepth has neither — the unification
// was refused, not failed — so it raises evaluation_limit (the walk's
// answer is the word's, value_depth.go).
func unifyHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	unified, uerr := core.UnifyExplainR(args[0], args[1], r)
	if uerr == nil {
		return []core.Value{unified, core.NewBoolean(true)}, nil
	}
	if core.IsValueTooDeep(uerr) {
		return nil, core.ValueTooDeep("")
	}
	return []core.Value{core.NewString("~unify-fail"), core.NewBoolean(false)}, nil
}
