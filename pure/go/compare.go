package pure

import (
	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
)

// comparisonNatives is the consolidated set of comparison words —
// lt / gt / lte / gte / cmp / tcmp / eq / neq / deq — plus the closed-
// interval DepScalar constructor `between`. The ordering words
// lt / gt / lte / gte also accept a `Type N` form that builds a
// DepScalar refinement of the named scalar type (`Integer lt 10`,
// `Integer between 0 100`, …).
//
// The ordering words (cmp / lt / lte / gt / gte) are FAMILY-RESTRICTED:
// they compare only same-type values, or values a shared same-family
// comparer can handle (Integer-vs-Float, two Dates, …). A cross-family
// pair (Integer-vs-String, List-vs-Map) raises [boru/incomparable]. The
// total order over ALL values — what sort and the collection words use —
// is surfaced by `tcmp`, which compares anything. Equality words
// (eq / neq / deq) stay total: cross-type compares as not-equal, never
// an error.
//
// Argument convention follows the b-op-a mirror rule:
//
//	a b lt     → args[0]=b args[1]=a → compare(a, b) → a < b
//	10 lt 3    → infix reading: 10 < 3 → false
//	a b cmp    → -1 / 0 / 1 for a sorting before / with / after b
//	a b tcmp   → same, across any types (unrestricted total order)
//
// Algorithms (LtHandler / GtHandler / CmpHandler / TcmpHandler /
// EqHandler / DeqHandler / CompareValues / MakeDepScalarSig /
// BetweenHandler) live in the kernel (core/go); this file owns the word
// names and dispatch wiring.
var comparisonNatives = []core.NativeFunc{
	{
		Name:      "lt",
		ConstFold: true,

		Signatures: []core.Signature{
			core.MakeDepScalarSig("lt", core.DepLT),
			{
				Args:      []*core.Type{core.TAny, core.TAny},
				Impl:      core.Go(core.LtHandler),
				Returns:   []*core.Type{core.TBoolean},
				ReturnsFn: check.OrderingReturnsFn(core.LtHandler, core.TBoolean), BarrierPos: -1,
			},
		},
	},
	{
		Name:      "gt",
		ConstFold: true,

		Signatures: []core.Signature{
			core.MakeDepScalarSig("gt", core.DepGT),
			{
				Args:      []*core.Type{core.TAny, core.TAny},
				Impl:      core.Go(core.GtHandler),
				Returns:   []*core.Type{core.TBoolean},
				ReturnsFn: check.OrderingReturnsFn(core.GtHandler, core.TBoolean), BarrierPos: -1,
			},
		},
	},
	{
		Name:      "lte",
		ConstFold: true,

		Signatures: []core.Signature{
			core.MakeDepScalarSig("lte", core.DepLTE),
			{
				Args:      []*core.Type{core.TAny, core.TAny},
				Impl:      core.Go(core.LteHandler),
				Returns:   []*core.Type{core.TBoolean},
				ReturnsFn: check.OrderingReturnsFn(core.LteHandler, core.TBoolean), BarrierPos: -1,
			},
		},
	},
	{
		Name:      "gte",
		ConstFold: true,

		Signatures: []core.Signature{
			core.MakeDepScalarSig("gte", core.DepGTE),
			{
				Args:      []*core.Type{core.TAny, core.TAny},
				Impl:      core.Go(core.GteHandler),
				Returns:   []*core.Type{core.TBoolean},
				ReturnsFn: check.OrderingReturnsFn(core.GteHandler, core.TBoolean), BarrierPos: -1,
			},
		},
	},
	{
		// cmp is the three-way comparison: `a b cmp` yields the
		// Integer -1, 0, or 1 for a sorting before / with / after b.
		// Family-restricted — cross-family operands raise
		// [boru/incomparable]; use tcmp for a cross-type total order.
		Name:      "cmp",
		ConstFold: true,

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TAny, core.TAny},
			Impl:      core.Go(core.CmpHandler),
			Returns:   []*core.Type{core.TInteger},
			ReturnsFn: check.OrderingReturnsFn(core.CmpHandler, core.TInteger), BarrierPos: -1,
		}},
	},
	{
		// tcmp is cmp without the family restriction: `a b tcmp`
		// yields -1 / 0 / 1 for ANY two values, via the unified
		// lattice total order (the order sort and the collection
		// words use). Reach for it when you want cross-type ordering
		// that cmp declines, e.g. `1 tcmp "a"`.
		Name:      "tcmp",
		ConstFold: true,

		Signatures: []core.Signature{{
			Args:    []*core.Type{core.TAny, core.TAny},
			Impl:    core.Go(core.TcmpHandler),
			Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
		}},
	},
	{
		Name: "between",

		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TScalar, core.TScalar, core.TScalar},
			TypeArgs:   map[int]bool{2: true},
			Impl:       core.Go(core.BetweenHandler, core.RunInCheck()),
			Returns:    []*core.Type{core.TScalar},
			BarrierPos: -1,
		}},
	},
	{
		Name:      "eq",
		ConstFold: true,

		Signatures: []core.Signature{{
			Args:    []*core.Type{core.TAny, core.TAny},
			Impl:    core.Go(core.EqHandler),
			Returns: []*core.Type{core.TBoolean}, BarrierPos: -1,
		}},
	},
	{
		Name:      "neq",
		ConstFold: true,

		Signatures: []core.Signature{{
			Args:    []*core.Type{core.TAny, core.TAny},
			Impl:    core.Go(core.NeqHandler),
			Returns: []*core.Type{core.TBoolean}, BarrierPos: -1,
		}},
	},
	{
		Name:      "deq",
		ConstFold: true,

		Signatures: []core.Signature{{
			Args:    []*core.Type{core.TAny, core.TAny},
			Impl:    core.Go(core.DeqHandler),
			Returns: []*core.Type{core.TBoolean}, BarrierPos: -1,
		}},
	},
}
