package pure

import (
	"fmt"
	"sort"

	core "github.com/boru-lang/boru/core/go"
)

// sort VALUE
//
// Reorder a List or Map ascending by each element's natural order.
// The comparison dispatches through the kernel's Comparer capability
// (core.CompareValues), so:
//
//   - Lists of homogeneous scalars sort numerically / lexically /
//     by atom-name as appropriate (Integer / Float / String /
//     Boolean / Atom kernel Comparers).
//   - Lists of domain values (Date / DateTime / Instant /
//     ClockDuration) sort chronologically via their native Comparers.
//   - Lists of user-typed instances sort using the comparator
//     installed via `behave compare/q (fn [[T T] [Integer] [body]])`.
//
// Maps are sorted BY VALUE — the result is a new Map whose entries
// appear in ascending value order. Keys are preserved.
//
// Mixed-type pairs that CompareValues can't order fall back to
// lexical comparison of their canonical Value.String forms, matching
// the existing `ArrayUtil.sort` semantics — sort stays total even when
// the lattice walk doesn't find a Comparer for the pair. A pair nested
// past MaxValueDepth has neither an order nor a print to order by, and
// the sort is refused (SortOrder).
var sortNative = core.NativeFunc{
	Name: "sort",

	Signatures: []core.Signature{
		{
			Args:    []*core.Type{core.TList},
			Impl:    core.Go(sortListHandler),
			Returns: []*core.Type{core.TList}, BarrierPos: -1,
		},
		{
			Args:    []*core.Type{core.TMap},
			Impl:    core.Go(sortMapHandler),
			Returns: []*core.Type{core.TMap}, BarrierPos: -1,
		},
	},
}

func sortListHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	lst, err := core.AsList(args[0])
	if err != nil {
		return nil, fmt.Errorf("sort: %w", err)
	}
	n := lst.Len()
	out := make([]core.Value, n)
	for i := 0; i < n; i++ {
		out[i] = lst.Get(i)
	}
	var order SortOrder
	sort.SliceStable(out, func(i, j int) bool {
		return order.Less(out[i], out[j])
	})
	if refused := order.Err(); refused != nil {
		return nil, refused
	}
	// #4 (round 3): sort reorders the list in place of a copy — retain the
	// source [:T] tag so downstream reads/writes stay typed.
	return []core.Value{RetainElem(core.NewList(out), args[0])}, nil
}

func sortMapHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	m, err := core.AsMap(args[0])
	if err != nil {
		return nil, fmt.Errorf("sort: %w", err)
	}
	if m == nil { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
		return []core.Value{args[0]}, nil
	}
	keys := m.Keys()
	type kv struct {
		k string
		v core.Value
	}
	pairs := make([]kv, len(keys))
	for i, k := range keys {
		v, _ := m.Get(k)
		pairs[i] = kv{k: k, v: v}
	}
	var order SortOrder
	sort.SliceStable(pairs, func(i, j int) bool {
		return order.Less(pairs[i].v, pairs[j].v)
	})
	if refused := order.Err(); refused != nil {
		return nil, refused
	}
	out := core.NewOrderedMap()
	for _, p := range pairs {
		out.Set(p.k, p.v)
	}
	// #4 (round 3): sorting a {:T} map by value reorders its entries without
	// changing them — the result is still {:T}, so retain the tag (a map DOES
	// carry an element tag, symmetric with the list reorders above).
	return []core.Value{RetainElem(core.NewMap(out), args[0])}, nil
}

// SortOrder is the order of one sort's elements — this set's `sort`, and
// the array module's `grade` and `sortby`: the kernel's order
// (core.CompareValues), and their print where the kernel has none for a
// pair, so the sort stays total. A pair nested past MaxValueDepth has
// neither: the order refuses it, and every value past the bound prints as
// the one marker, so ordering by print would make up an order the program
// never had (NUR535). The sort is refused instead: the first refusal is
// kept, every comparison after it answers at once, and the word answers
// the refusal, `evaluation_limit`.
//
// The zero value is one sort's order: Less is its comparison (for
// sort.SliceStable), and Err the refusal it met, once the sort is over.
type SortOrder struct{ refused error }

// Less reports whether a sorts before b; false once the sort is refused.
func (o *SortOrder) Less(a, b core.Value) bool {
	if o.refused != nil {
		return false
	}
	n, err := core.CompareValues(a, b)
	if err == nil {
		return n < 0
	}
	if core.IsValueTooDeep(err) {
		o.refused = err
		return false
	}
	as, err := core.StringStrict(a)
	if err != nil {
		o.refused = err
		return false
	}
	bs, err := core.StringStrict(b)
	if err != nil {
		o.refused = err
		return false
	}
	return as < bs
}

// Err is the refusal the order met, or nil: the sort's answer when it is
// not nil.
func (o *SortOrder) Err() error { return o.refused }

// RetainElem copies src's element tag, if it has one, onto res and returns
// res. A list or a map rebuilt from src — sort's answer here; the
// language's immutable list mutators and its set/setpath check-mode
// residuals — must carry the [:T]/{:T} tag, so later reads narrow and later
// writes stay enforced (the checker mirrors the runtime).
func RetainElem(res, src core.Value) core.Value {
	if elem, ok := src.ElemConstraint(); ok {
		res.SetElemConstraint(elem)
	}
	return res
}
