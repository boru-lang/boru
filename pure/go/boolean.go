package pure

import core "github.com/boru-lang/boru/core/go"

// booleanNatives covers the boolean / logical-connective words.
// The classical trio (`not`, `and`, `or`) follows Lisp/Python
// short-circuit semantics — `0 or 5` returns 5, `1 and 2` returns 2,
// and `not v` always returns a Boolean. The remaining connectives
// (`otherwise`, `xor`, and boru:logic-util's `nand`, `nor`, `iff` and
// `xnor`) coerce non-Boolean inputs via CoerceBoolean. `any` and `all` are the
// list-reduction forms of `or` / `and`; they always return Boolean.
//
// Algorithms live in the kernel (core.CoerceBoolean,
// core.FlattenDisjunctAlts, core.TandValues and the rest); this file
// owns the word names, signatures, and dispatch wiring.
var booleanNatives = []core.NativeFunc{
	{
		Name: "not",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TBoolean}, Impl: core.Go(notHandler), Returns: []*core.Type{core.TBoolean}, BarrierPos: -1},
			{Args: []*core.Type{core.TAny}, Impl: core.Go(notHandler), Returns: []*core.Type{core.TBoolean}, BarrierPos: -1},
		},
	},
	{
		Name: "and",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TBoolean, core.TBoolean}, Impl: core.Go(andHandler), Returns: []*core.Type{core.TBoolean}, BarrierPos: -1},
			{Args: []*core.Type{core.TAny, core.TAny}, Impl: core.Go(andHandler), ReturnsFn: foldOrJoin(andHandler), BarrierPos: -1},
		},
	},
	{
		Name: "or",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TBoolean, core.TBoolean}, BarrierPos: 1, Impl: core.Go(orHandler), Returns: []*core.Type{core.TBoolean}},
			{Args: []*core.Type{core.TAny, core.TAny}, BarrierPos: 1, Impl: core.Go(orHandler), ReturnsFn: foldOrJoin(orHandler)},
		},
	},
	{
		Name: "otherwise",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TAny, core.TAny}, BarrierPos: 1, Impl: core.Go(otherwiseHandler), ReturnsFn: foldOrJoin(otherwiseHandler)},
		},
	},
	BooleanConnective("xor", func(a, b bool) bool { return a != b }),
	// nand / nor / iff / xnor (and `implies`) moved to the boru:logic-util
	// module — see pure/go/modules/logic_natives.go.
	{
		Name: "any",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TList}, Impl: core.Go(anyHandler), Returns: []*core.Type{core.TBoolean}, BarrierPos: -1},
		},
	},
	{
		Name: "all",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TList}, Impl: core.Go(allHandler), Returns: []*core.Type{core.TBoolean}, BarrierPos: -1},
		},
	},
}

// anyHandler returns true iff any element of the list is truthy.
// Empty list returns false (the identity for OR).
func anyHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	if !core.IsConcrete(&args[0]) {
		return []core.Value{core.NewBoolean(false)}, nil
	}
	list, _ := core.AsList(args[0])
	n := list.Len()
	for i := 0; i < n; i++ {
		if core.CoerceBoolean(list.Get(i)) {
			return []core.Value{core.NewBoolean(true)}, nil
		}
	}
	return []core.Value{core.NewBoolean(false)}, nil
}

// allHandler returns true iff every element of the list is truthy.
// Empty list returns true (the identity for AND).
func allHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	if !core.IsConcrete(&args[0]) {
		return []core.Value{core.NewBoolean(true)}, nil
	}
	list, _ := core.AsList(args[0])
	n := list.Len()
	for i := 0; i < n; i++ {
		if !core.CoerceBoolean(list.Get(i)) {
			return []core.Value{core.NewBoolean(false)}, nil
		}
	}
	return []core.Value{core.NewBoolean(true)}, nil
}

// notHandler always returns a Boolean.
func notHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	return []core.Value{core.NewBoolean(!core.CoerceBoolean(args[0]))}, nil
}

// operandJoinReturns is the check-mode return for the value-selecting
// connectives and/or/otherwise: each yields ONE of its two operands
// (Python/Lisp short-circuit — `3 and 0 → 0`, `'x' or 'd' → 'x'`,
// `5 otherwise 9 → 5`), so the result type is the join of the operand
// carriers, not Any. Narrowing only: the runtime result is always one of
// the operands, so the join soundly covers it while a downstream typed
// use now sees the real type instead of a poison Any.
func operandJoinReturns(args []core.Value, _ *core.Registry) []core.Value {
	if len(args) != 2 {
		return []core.Value{core.NewCarrier(core.TAny)}
	}
	return []core.Value{core.JoinCarriers(args[0], args[1])}
}

// foldOrJoin is the check-mode return for a value-selecting connective
// that CONCRETE-FOLDS when it can. When both operands are concrete the
// connective's choice is statically determined, so it runs the (pure)
// handler to get the EXACT selected operand — `and 0 false` types
// Boolean, not the imprecise Disjunct(Integer,Boolean) join. The precise
// type then lets a downstream op reject the real type instead of
// optimistically accepting a union member that won't exist at runtime
// (e.g. `add (and 0 false) 0` correctly fails the checker rather than
// raising signature_error at run). With a non-concrete operand the
// selection is unknown, so it falls back to the operand join — unchanged.
func foldOrJoin(handler func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error)) func([]core.Value, *core.Registry) []core.Value {
	return func(args []core.Value, r *core.Registry) []core.Value {
		if len(args) == 2 && core.IsConcrete(&args[0]) && core.IsConcrete(&args[1]) {
			if out, err := handler(args, nil, nil, r); err == nil && len(out) == 1 {
				return out
			}
		}
		return operandJoinReturns(args, r)
	}
}

// andHandler returns args[1] when falsy, else args[0]. Short-circuit.
func andHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	if !core.CoerceBoolean(args[1]) {
		return []core.Value{args[1]}, nil
	}
	return []core.Value{args[0]}, nil
}

// orHandler returns args[1] when truthy, else args[0]. Short-circuit.
func orHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	if core.CoerceBoolean(args[1]) {
		return []core.Value{args[1]}, nil
	}
	return []core.Value{args[0]}, nil
}

// BooleanConnective returns the word name: a connective that coerces
// each of its two arguments to a Boolean (core.CoerceBoolean) and
// answers fn of the two. It has two signatures, [Boolean Boolean] and
// [Any Any], both through the one handler. xor is one; the language's
// boru:logic-util module makes nand, nor, iff and xnor with it.
func BooleanConnective(name string, fn func(a, b bool) bool) core.NativeFunc {
	handler := func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		a := core.CoerceBoolean(args[0])
		b := core.CoerceBoolean(args[1])
		return []core.Value{core.NewBoolean(fn(a, b))}, nil
	}
	return core.NativeFunc{
		Name: name,

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TBoolean, core.TBoolean}, Impl: core.Go(handler), Returns: []*core.Type{core.TBoolean}, BarrierPos: -1},
			{Args: []*core.Type{core.TAny, core.TAny}, Impl: core.Go(handler), Returns: []*core.Type{core.TBoolean}, BarrierPos: -1},
		},
	}
}

func otherwiseHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	// IsNoneShape matches both the sentinel `none` AND the bare type
	// literal `None` — handlers throughout the codebase return the
	// latter for "no value", so the LHS check has to cover it too.
	if core.IsNoneShape(args[1]) {
		return []core.Value{args[0]}, nil
	}
	return []core.Value{args[1]}, nil
}
