package pure

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The sort word, the order it sorts by and the element tag's rule
// (sort.go). The language's grade and sortby sort by the same order; their
// answers at the bound are tested in
// lang/go/native/value_depth_answers_test.go.

// leafList is leaf inside n lists.
func leafList(n int, leaf core.Value) core.Value {
	v := leaf
	for i := 0; i < n; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// leafOf is the value at the bottom of a chain of one-element lists, read
// by a loop.
func leafOf(v core.Value) core.Value {
	for {
		l, err := core.AsList(v)
		if err != nil || l.Len() != 1 {
			return v
		}
		v = l.Get(0)
	}
}

// mapOf is the map of the given keys and values, in order.
func mapOf(kv ...any) core.Value {
	om := core.NewOrderedMap()
	for i := 0; i < len(kv); i += 2 {
		om.Set(kv[i].(string), kv[i+1].(core.Value))
	}
	return core.NewMap(om)
}

func TestSortListHandler(t *testing.T) {
	r := opsReg(t)
	// A bare List type literal (no data) is not a concrete list.
	if _, err := sortListHandler([]core.Value{core.NewTypeLiteral(core.TList)}, nil, nil, r); err == nil {
		t.Fatal("sort of the List type literal: want an error")
	}
	out, err := sortListHandler([]core.Value{core.NewList([]core.Value{
		core.NewInteger(3), core.NewInteger(1), core.NewInteger(2),
	})}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("sort of a list = %v, %v", out, err)
	}
	l, _ := core.AsList(out[0])
	if l.Len() != 3 || opsInt(t, l.Get(0)) != 1 || opsInt(t, l.Get(2)) != 3 {
		t.Fatalf("sort of a list: %v, want it ascending", out[0])
	}
}

func TestSortMapHandler(t *testing.T) {
	r := opsReg(t)
	if _, err := sortMapHandler([]core.Value{core.NewTypeLiteral(core.TMap)}, nil, nil, r); err == nil {
		t.Fatal("sort of the Map type literal: want an error")
	}
	// The handler's `m == nil` guard is unreachable: core.AsMap answers a
	// map or an error, never a nil map with no error (a MapPayload with a
	// nil map is a typed nil inside a non-nil interface). It carries the
	// covergate:allow mark.
	out, err := sortMapHandler([]core.Value{mapOf("a", core.NewInteger(3), "b", core.NewInteger(1))}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("sort of a map = %v, %v", out, err)
	}
	m, _ := core.AsMap(out[0])
	if m == nil || m.Keys()[0] != "b" {
		t.Fatalf("sort of a map: %v, want it in the order of its values, b first", out[0])
	}
}

// The order's fallback: a pair the kernel cannot order is ordered by its
// print.
func TestSortOrderPrintFallback(t *testing.T) {
	// A nil Parent makes CompareValues fail, with no refusal.
	a := core.NewString("aaa")
	a.SetParent(nil)
	b := core.NewString("bbb")
	b.SetParent(nil)
	var o SortOrder
	if !o.Less(a, b) {
		t.Fatal("Less(aaa, bbb) = false, want true")
	}
	if o.Less(b, a) {
		t.Fatal("Less(bbb, aaa) = true, want false")
	}
	if o.Less(a, a) {
		t.Fatal("Less(aaa, aaa) = true, want false: the prints are equal")
	}
	// A pair the kernel orders is ordered by the kernel.
	if !o.Less(core.NewInteger(1), core.NewInteger(2)) || o.Less(core.NewInteger(2), core.NewInteger(1)) {
		t.Fatal("Less over 1 and 2: want the kernel's order")
	}
	if err := o.Err(); err != nil {
		t.Fatalf("Err = %v, want nil", err)
	}
}

// sort orders its elements by the kernel's order, and by print where it
// has none; past the bound there is neither. Both forms answer where the
// order is settled at the bound or above it, and raise the refusal,
// counted once, where they would have to read past it (NUR535).
func TestSortDepth(t *testing.T) {
	r := opsReg(t)
	// one and two: 1 and 2 inside MaxValueDepth lists, a pair the order
	// reads to its end to tell apart; past: a level deeper.
	one, two := leafList(core.MaxValueDepth, core.NewInteger(1)), leafList(core.MaxValueDepth, core.NewInteger(2))
	past := leafList(core.MaxValueDepth+1, core.NewInteger(1))
	forms := []struct {
		name string
		// run sorts the pair (a, b), each as the form takes its elements.
		run func(a, b core.Value) ([]core.Value, error)
		// order is the leaves of the result for the pair (two, one).
		order func(t *testing.T, out core.Value) []int64
	}{
		{"sort of a list",
			func(a, b core.Value) ([]core.Value, error) {
				return sortListHandler([]core.Value{core.NewList([]core.Value{a, b})}, nil, nil, r)
			},
			func(t *testing.T, out core.Value) []int64 {
				l, err := core.AsList(out)
				if err != nil {
					t.Fatalf("sort of a list: %v", err)
				}
				leaves := make([]int64, l.Len())
				for i := range leaves {
					leaves[i] = opsInt(t, leafOf(l.Get(i)))
				}
				return leaves
			}},
		{"sort of a map",
			func(a, b core.Value) ([]core.Value, error) {
				return sortMapHandler([]core.Value{mapOf("a", a, "b", b)}, nil, nil, r)
			},
			func(t *testing.T, out core.Value) []int64 {
				m, _ := core.AsMap(out)
				if keys := m.Keys(); len(keys) != 2 || keys[0] != "b" {
					t.Errorf("sort of a map: keys %v, want b first", keys)
				}
				a, _ := m.Get("a")
				b, _ := m.Get("b")
				return []int64{opsInt(t, leafOf(b)), opsInt(t, leafOf(a))}
			}},
	}
	for _, f := range forms {
		// At the bound the pair is ordered by what its bottom holds.
		out, err := f.run(two, one)
		if err != nil || len(out) != 1 {
			t.Fatalf("%s at the bound = %v, %v", f.name, out, err)
		}
		if got := f.order(t, out[0]); len(got) != 2 || got[0] != 1 || got[1] != 2 {
			t.Errorf("%s at the bound: leaves %v, want [1 2]", f.name, got)
		}
		// A pair whose order is settled above the bound is sorted: a list
		// orders after an integer, whatever it holds.
		if out, err := f.run(past, core.NewInteger(1)); err != nil || len(out) != 1 {
			t.Errorf("%s of a deep list and an integer = %v, %v", f.name, out, err)
		}
		// A pair that must be read past the bound is refused, once.
		if !refusedWith(func() error { _, err := f.run(past, past); return err }) {
			t.Errorf("%s one past the bound: want the refusal, counted once", f.name)
		}
		if !refusedWith(func() error { _, err := f.run(selfMap(), selfMap()); return err }) {
			t.Errorf("%s of two flex maps that hold themselves: want the refusal, counted once", f.name)
		}
	}
}

// After the first refusal every comparison answers at once, and the sort
// is refused however many elements it holds.
func TestSortOrderStopsAtTheRefusal(t *testing.T) {
	past := leafList(core.MaxValueDepth+1, core.NewInteger(1))
	var o SortOrder
	if o.Less(past, past) || o.Err() == nil || !core.IsValueTooDeep(o.Err()) {
		t.Fatalf("Less over a pair past the bound: Err %v, want the refusal", o.Err())
	}
	first := o.Err()
	before := core.ValueDepthRefusals()
	if o.Less(core.NewInteger(1), core.NewInteger(2)) || o.Less(past, past) {
		t.Error("after the refusal, Less answers false")
	}
	if o.Err() != first || core.ValueDepthRefusals() != before {
		t.Error("after the refusal nothing is compared again")
	}
	r := opsReg(t)
	many := []core.Value{core.NewInteger(3)}
	for i := 0; i < 20; i++ {
		many = append(many, past)
	}
	if !refusedWith(func() error {
		_, err := sortListHandler([]core.Value{core.NewList(many)}, nil, nil, r)
		return err
	}) {
		t.Error("sort of twenty deep lists: want the refusal, counted once")
	}
}

// The fallback by print is the strict print: a pair the kernel cannot
// order whose print is past the bound is refused, whichever side it is.
func TestSortOrderPrintFallbackDepth(t *testing.T) {
	// A nil Parent makes CompareValues fail with no refusal, so the order
	// falls to the print.
	deep := leafList(core.MaxValueDepth+1, core.NewInteger(1))
	nilParent := func(v core.Value) core.Value {
		v.SetParent(nil)
		return v
	}
	shallow := nilParent(core.NewString("a"))
	for name, pair := range map[string][2]core.Value{
		"the first":  {nilParent(core.NewList([]core.Value{deep})), shallow},
		"the second": {shallow, nilParent(core.NewList([]core.Value{deep}))},
	} {
		var o SortOrder
		if !refusedWith(func() error { o.Less(pair[0], pair[1]); return o.Err() }) {
			t.Errorf("a print past the bound as %s of the pair: want the refusal, counted once", name)
		}
	}
}

// A list or a map rebuilt from a typed one keeps its element tag; one
// rebuilt from an untyped one has none.
func TestRetainElem(t *testing.T) {
	typed := core.NewList([]core.Value{core.NewInteger(2), core.NewInteger(1)})
	typed.SetElemConstraint(core.NewTypeLiteral(core.TInteger))
	got := RetainElem(core.NewList(nil), typed)
	if c, ok := got.ElemConstraint(); !ok || !c.Equal(core.TInteger) {
		t.Errorf("RetainElem from a [:Integer] list: tag %v, %v; want Integer", c, ok)
	}
	untyped := RetainElem(core.NewList(nil), core.NewList(nil))
	if _, ok := untyped.ElemConstraint(); ok {
		t.Error("RetainElem from an untyped list: want no tag")
	}
	// sort keeps the tag, of a list and of a map.
	out, err := sortListHandler([]core.Value{typed}, nil, nil, opsReg(t))
	if err != nil || len(out) != 1 {
		t.Fatalf("sort of a [:Integer] list = %v, %v", out, err)
	}
	if c, ok := out[0].ElemConstraint(); !ok || !c.Equal(core.TInteger) {
		t.Errorf("sort of a [:Integer] list: tag %v, %v; want Integer", c, ok)
	}
	typedMap := mapOf("a", core.NewInteger(2), "b", core.NewInteger(1))
	typedMap.SetElemConstraint(core.NewTypeLiteral(core.TInteger))
	out, err = sortMapHandler([]core.Value{typedMap}, nil, nil, opsReg(t))
	if err != nil || len(out) != 1 {
		t.Fatalf("sort of a {:Integer} map = %v, %v", out, err)
	}
	if c, ok := out[0].ElemConstraint(); !ok || !c.Equal(core.TInteger) {
		t.Errorf("sort of a {:Integer} map: tag %v, %v; want Integer", c, ok)
	}
}
