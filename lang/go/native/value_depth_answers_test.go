package native

// The words whose answer is an order or an equality take the comparison's
// strict form (NUR535). `sort`, `grade` and `sortby` order their elements
// by the kernel's order, and by print where it has none; past the bound
// there is neither, since every value past it prints as the one marker, so
// each sorted as if the values were equal. `teq` compared two type bodies
// by the form that answers false. Each now raises the refusal,
// `evaluation_limit`, counted once, where its answer would have to read
// past the bound — and answers as before where it need not.

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// leafList is leaf inside n lists.
func leafList(n int, leaf Value) Value {
	v := leaf
	for i := 0; i < n; i++ {
		v = NewList([]Value{v})
	}
	return v
}

// leafOf is the value at the bottom of a chain of one-element lists, read
// by a loop.
func leafOf(v Value) Value {
	for {
		l, err := core.AsList(v)
		if err != nil || l.Len() != 1 {
			return v
		}
		v = l.Get(0)
	}
}

// leavesOf is the leaf of each element of the list v, as integers.
func leavesOf(t *testing.T, v Value) []int64 {
	t.Helper()
	l, err := core.AsList(v)
	if err != nil {
		t.Fatalf("leavesOf: %v", err)
	}
	out := make([]int64, l.Len())
	for i := range out {
		out[i] = mustI(leafOf(l.Get(i)))
	}
	return out
}

// mapOf is the map of the given keys and values, in order.
func mapOf(kv ...any) Value {
	om := NewOrderedMap()
	for i := 0; i < len(kv); i += 2 {
		om.Set(kv[i].(string), kv[i+1].(Value))
	}
	return NewMap(om)
}

func TestSortWordsDepth(t *testing.T) {
	r := w9Reg(t)
	reach := w9Reach(t) // $.foo
	// one and two: 1 and 2 inside MaxValueDepth lists, a pair the order
	// reads to its end to tell apart; past: a level deeper.
	one, two := leafList(core.MaxValueDepth, NewInteger(1)), leafList(core.MaxValueDepth, NewInteger(2))
	past := leafList(core.MaxValueDepth+1, NewInteger(1))
	data := w9List(NewString("x"), NewString("y"))

	words := []struct {
		name string
		// run sorts the pair (a, b), each as the word takes its elements.
		run func(a, b Value) ([]Value, error)
		// order is the leaves of the result for the pair (two, one).
		order func(t *testing.T, out Value) []int64
	}{
		{"sort of a list",
			func(a, b Value) ([]Value, error) { return sortListHandler([]Value{w9List(a, b)}, nil, nil, r) },
			leavesOf},
		{"sort of a map",
			func(a, b Value) ([]Value, error) { return sortMapHandler([]Value{mapOf("a", a, "b", b)}, nil, nil, r) },
			func(t *testing.T, out Value) []int64 {
				m, _ := core.AsMap(out)
				if keys := m.Keys(); len(keys) != 2 || keys[0] != "b" {
					t.Errorf("sort of a map: keys %v, want b first", keys)
				}
				a, _ := m.Get("a")
				b, _ := m.Get("b")
				return []int64{mustI(leafOf(b)), mustI(leafOf(a))}
			}},
		{"grade",
			func(a, b Value) ([]Value, error) { return gradeHandler([]Value{w9List(a, b)}, nil, nil, r) },
			func(t *testing.T, out Value) []int64 {
				// The pair is (two, one): index 0 holds 2, index 1 holds 1.
				l, _ := core.AsList(out)
				leaf := []int64{2, 1}
				return []int64{leaf[mustI(l.Get(0))], leaf[mustI(l.Get(1))]}
			}},
		{"sortby",
			func(a, b Value) ([]Value, error) { return sortbyHandler([]Value{w9List(a, b), data}, nil, nil, r) },
			func(t *testing.T, out Value) []int64 {
				l, _ := core.AsList(out)
				x, _ := AsString(l.Get(0))
				y, _ := AsString(l.Get(1))
				if x != "y" || y != "x" {
					t.Errorf("sortby: %s %s, want y x", x, y)
				}
				return []int64{1, 2}
			}},
		{"sortby with a reach",
			func(a, b Value) ([]Value, error) {
				return sortbyReachHandler([]Value{reach, w9List(mapOf("foo", a), mapOf("foo", b))}, nil, nil, r)
			},
			func(t *testing.T, out Value) []int64 {
				l, _ := core.AsList(out)
				var leaves []int64
				for i := 0; i < l.Len(); i++ {
					m, _ := core.AsMap(l.Get(i))
					v, _ := m.Get("foo")
					leaves = append(leaves, mustI(leafOf(v)))
				}
				return leaves
			}},
	}
	for _, w := range words {
		// At the bound the pair is ordered by what its bottom holds.
		out, err := w.run(two, one)
		if err != nil || len(out) != 1 {
			t.Fatalf("%s at the bound = %v, %v", w.name, out, err)
		}
		if got := w.order(t, out[0]); len(got) != 2 || got[0] != 1 || got[1] != 2 {
			t.Errorf("%s at the bound: leaves %v, want [1 2]", w.name, got)
		}
		// A pair whose order is settled above the bound is sorted: a list
		// orders after an integer, whatever it holds.
		if out, err := w.run(past, NewInteger(1)); err != nil || len(out) != 1 {
			t.Errorf("%s of a deep list and an integer = %v, %v", w.name, out, err)
		}
		// A pair that must be read past the bound is refused, once.
		if !refusedWith(func() error { _, err := w.run(past, past); return err }) {
			t.Errorf("%s one past the bound: want the refusal, counted once", w.name)
		}
		if !refusedWith(func() error { _, err := w.run(selfMap(), selfMap()); return err }) {
			t.Errorf("%s of two flex maps that hold themselves: want the refusal, counted once", w.name)
		}
	}
}

// After the first refusal every comparison answers at once, and the sort
// is refused however many elements it holds.
func TestSortOrderStopsAtTheRefusal(t *testing.T) {
	past := leafList(core.MaxValueDepth+1, NewInteger(1))
	var o sortOrder
	if o.less(past, past) || o.refused == nil || !core.IsValueTooDeep(o.refused) {
		t.Fatalf("less over a pair past the bound: refused %v", o.refused)
	}
	first := o.refused
	before := core.ValueDepthRefusals()
	if o.less(NewInteger(1), NewInteger(2)) || o.less(past, past) {
		t.Error("after the refusal, less answers false")
	}
	if o.refused != first || core.ValueDepthRefusals() != before {
		t.Error("after the refusal nothing is compared again")
	}
	r := w9Reg(t)
	many := []Value{NewInteger(3)}
	for i := 0; i < 20; i++ {
		many = append(many, past)
	}
	if !refusedWith(func() error { _, err := sortListHandler([]Value{NewList(many)}, nil, nil, r); return err }) {
		t.Error("sort of twenty deep lists: want the refusal, counted once")
	}
}

// The fallback by print is the strict print: a pair the kernel cannot
// order whose print is past the bound is refused, whichever side it is.
func TestSortOrderPrintFallbackDepth(t *testing.T) {
	// A nil Parent makes CompareValues fail with no refusal, so the order
	// falls to the print.
	deep := leafList(core.MaxValueDepth+1, NewInteger(1))
	nilParent := func(v Value) Value {
		v.SetParent(nil)
		return v
	}
	shallow := nilParent(NewString("a"))
	for name, pair := range map[string][2]Value{
		"the first":  {nilParent(NewList([]Value{deep})), shallow},
		"the second": {shallow, nilParent(NewList([]Value{deep}))},
	} {
		var o sortOrder
		if !refusedWith(func() error { o.less(pair[0], pair[1]); return o.refused }) {
			t.Errorf("a print past the bound as %s of the pair: want the refusal, counted once", name)
		}
	}
}

func TestTeqDepth(t *testing.T) {
	r := w9Reg(t)
	union := func(v Value) Value { return core.NewDisjunct([]Value{v, NewTypeLiteral(TString)}) }
	teq := func(a, b Value) ([]Value, error) { return teqHandler([]Value{a, b}, nil, nil, r) }
	deepOne, deepTwo := leafList(9000, NewInteger(1)), leafList(9000, NewInteger(2))
	if out, err := teq(union(deepOne), union(leafList(9000, NewInteger(1)))); err != nil || len(out) != 1 || !mustB(out[0]) {
		t.Errorf("teq of two equal unions 9,000 deep = %v, %v, want true", out, err)
	}
	if out, err := teq(union(deepOne), union(deepTwo)); err != nil || len(out) != 1 || mustB(out[0]) {
		t.Errorf("teq of two unions that differ at the bottom = %v, %v, want false", out, err)
	}
	past := leafList(core.MaxValueDepth+1, NewInteger(1))
	if !refusedWith(func() error { _, err := teq(union(past), union(past)); return err }) {
		t.Error("teq of two unions past the bound: want the refusal, counted once")
	}
	if !refusedWith(func() error { _, err := teq(union(selfMap()), union(selfMap())); return err }) {
		t.Error("teq of two unions holding a map that holds itself: want the refusal, counted once")
	}
	// A value that is not a type is not teq to anything, at any depth.
	if out, err := teq(past, past); err != nil || len(out) != 1 || mustB(out[0]) {
		t.Errorf("teq of two lists = %v, %v, want false", out, err)
	}
}

func mustB(v Value) bool {
	b, _ := AsBoolean(v)
	return b
}
