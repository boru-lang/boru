package pure

// The array words count their depth (NUR535). `grade` and `sortby` order
// their elements by the kernel's order, and by print where it has none;
// past the bound there is neither, since every value past it prints as the
// one marker, so each sorted as if the values were equal. Each now raises
// the refusal, `evaluation_limit`, counted once, where its answer would
// have to read past the bound — and answers as before where it need not
// (`sort` sorts by the same order: sort_test.go). The words that read a
// list down its first elements, reshape's leaves and the words that
// compare their elements by deq answer for a value at the bound, and
// refuse one past it.

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

func TestSortWordsDepth(t *testing.T) {
	r := arrayReg(t)
	reach := w9Reach(t) // $.foo
	// one and two: 1 and 2 inside MaxValueDepth lists, a pair the order
	// reads to its end to tell apart; past: a level deeper.
	one, two := leafList(core.MaxValueDepth, core.NewInteger(1)), leafList(core.MaxValueDepth, core.NewInteger(2))
	past := leafList(core.MaxValueDepth+1, core.NewInteger(1))
	data := w9List(core.NewString("x"), core.NewString("y"))

	words := []struct {
		name string
		// run sorts the pair (a, b), each as the word takes its elements.
		run func(a, b core.Value) ([]core.Value, error)
		// order is the leaves of the result for the pair (two, one).
		order func(t *testing.T, out core.Value) []int64
	}{
		{"grade",
			func(a, b core.Value) ([]core.Value, error) {
				return gradeHandler([]core.Value{w9List(a, b)}, nil, nil, r)
			},
			func(t *testing.T, out core.Value) []int64 {
				// The pair is (two, one): index 0 holds 2, index 1 holds 1.
				l, _ := core.AsList(out)
				leaf := []int64{2, 1}
				return []int64{leaf[mustI(l.Get(0))], leaf[mustI(l.Get(1))]}
			}},
		{"sortby",
			func(a, b core.Value) ([]core.Value, error) {
				return sortbyHandler([]core.Value{w9List(a, b), data}, nil, nil, r)
			},
			func(t *testing.T, out core.Value) []int64 {
				l, _ := core.AsList(out)
				x, _ := core.AsString(l.Get(0))
				y, _ := core.AsString(l.Get(1))
				if x != "y" || y != "x" {
					t.Errorf("sortby: %s %s, want y x", x, y)
				}
				return []int64{1, 2}
			}},
		{"sortby with a reach",
			func(a, b core.Value) ([]core.Value, error) {
				return sortbyReachHandler([]core.Value{reach, w9List(mapOf("foo", a), mapOf("foo", b))}, nil, nil, r)
			},
			func(t *testing.T, out core.Value) []int64 {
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
		if out, err := w.run(past, core.NewInteger(1)); err != nil || len(out) != 1 {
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

// shape, rank and eachrank read a list down its first elements, and
// reshape reads its data's leaves: each step down is a level. Each answers
// for a list at the bound and refuses one past it, and a flex list that
// holds itself first is refused (before, shape and rank never returned).
func TestArrayWordsDepth(t *testing.T) {
	r := arrayReg(t)
	// A list holds its lists down to the bound; the integer inside the
	// last is not a level these words read.
	at, past := depthList(core.MaxValueDepth+1), depthList(core.MaxValueDepth+2)
	words := []struct {
		name string
		run  func(v core.Value) ([]core.Value, error)
	}{
		{"shape", func(v core.Value) ([]core.Value, error) { return shapeHandler([]core.Value{v}, nil, nil, r) }},
		{"rank", func(v core.Value) ([]core.Value, error) { return rankHandler([]core.Value{v}, nil, nil, r) }},
		{"reshape", func(v core.Value) ([]core.Value, error) {
			return reshapeHandler([]core.Value{core.NewList([]core.Value{core.NewInteger(1)}), v}, nil, nil, r)
		}},
	}
	for _, w := range words {
		if out, err := w.run(at); err != nil || len(out) != 1 {
			t.Errorf("%s at the bound = %v, %v", w.name, out, err)
		}
		if !refusedWith(func() error { _, err := w.run(past); return err }) {
			t.Errorf("%s one past the bound: want the refusal, counted once", w.name)
		}
		if !refusedWith(func() error { _, err := w.run(selfList()); return err }) {
			t.Errorf("%s of a flex list that holds itself: want the refusal, counted once", w.name)
		}
	}
	if out, _ := rankHandler([]core.Value{at}, nil, nil, r); len(out) != 1 || !out[0].Is(core.TInteger) {
		t.Errorf("rank at the bound = %v", out)
	} else if n, _ := core.AsInteger(out[0]); n != core.MaxValueDepth+1 {
		t.Errorf("rank at the bound = %d, want %d", n, core.MaxValueDepth+1)
	}
	if d, err := listDepth(at); err != nil || d != core.MaxValueDepth+1 {
		t.Errorf("eachrank's depth at the bound = %d, %v", d, err)
	}
	empty := core.NewList(nil)
	for name, v := range map[string]core.Value{"one past the bound": past, "a flex list that holds itself": selfList()} {
		if !refusedWith(func() error {
			_, err := eachrankHandler([]core.Value{core.NewInteger(0), empty, v}, nil, nil, r)
			return err
		}) {
			t.Errorf("eachrank of %s: want the refusal, counted once", name)
		}
	}
}

// reshape builds its result a level at a time from the innermost out: a
// shape as long as a program makes it is read by a loop, and the result
// nests as deep as the shape is long.
func TestReshapeLongShape(t *testing.T) {
	r := arrayReg(t)
	const n = 3 * core.MaxValueDepth
	dims := make([]core.Value, n)
	for i := range dims {
		dims[i] = core.NewInteger(1)
	}
	out, err := reshapeHandler([]core.Value{core.NewList(dims), core.NewList([]core.Value{core.NewInteger(7)})}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("reshape to %d ones = %v, %v", n, out, err)
	}
	v, levels := out[0], 0
	for v.Parent().ConformsTo(core.TList) {
		l, _ := core.AsList(v)
		if l.Len() != 1 {
			t.Fatalf("level %d holds %d elements, want 1", levels, l.Len())
		}
		v, levels = l.Get(0), levels+1
	}
	if levels != n || !v.Is(core.TInteger) {
		t.Errorf("reshape to %d ones nests %d deep around %v", n, levels, v)
	}
	// A zero dimension below others: lists of empty lists, as before.
	out, err = reshapeHandler([]core.Value{core.NewList([]core.Value{core.NewInteger(2), core.NewInteger(3), core.NewInteger(0)}), core.NewList(nil)}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("reshape [2 3 0] = %v, %v", out, err)
	}
	if got := out[0].String(); got != "[[[] [] []] [[] [] []]]" {
		t.Errorf("reshape [2 3 0] = %s", got)
	}
}

// A word whose answer is a walk of its argument answers for a value at the
// bound, and raises the walk's refusal for one nested past it: an answer
// made up at the limit is not the program's (NUR535). `ArrayUtil.unique`,
// `member` and `indices` compare their elements by deq. (`istype` and
// `const` walk theirs too, and are lang's and the base language's:
// lang/go/native/value_depth_words_test.go.)
func TestWordsThatWalkTheirArgument(t *testing.T) {
	r := arrayReg(t)
	one := func(v core.Value) core.Value { return core.NewList([]core.Value{v}) }
	// n is the length of the list a word answered, or -1.
	n := func(out []core.Value) int {
		if len(out) != 1 {
			return -1
		}
		l, err := core.RequireConcreteList(out[0], "test")
		if err != nil {
			return -1
		}
		return l.Len()
	}
	words := []struct {
		name string
		run  func(v core.Value) ([]core.Value, error)
		ok   func(out []core.Value) bool // the answer for a value at the bound
	}{
		{"unique", func(v core.Value) ([]core.Value, error) {
			return uniqueHandler([]core.Value{core.NewList([]core.Value{v, v})}, nil, nil, r)
		}, func(out []core.Value) bool { return n(out) == 1 }},
		{"member", func(v core.Value) ([]core.Value, error) {
			return memberHandler([]core.Value{one(v), one(v)}, nil, nil, r)
		}, func(out []core.Value) bool {
			if n(out) != 1 {
				return false
			}
			l, _ := core.RequireConcreteList(out[0], "test")
			b, err := core.AsBoolean(l.Get(0))
			return err == nil && b
		}},
		{"indices", func(v core.Value) ([]core.Value, error) {
			return indicesHandler([]core.Value{one(v), one(v)}, nil, nil, r)
		}, func(out []core.Value) bool {
			if n(out) != 1 {
				return false
			}
			l, _ := core.RequireConcreteList(out[0], "test")
			i, err := core.AsInteger(l.Get(0))
			return err == nil && i == 0
		}},
	}

	at, past := depthList(core.MaxValueDepth), depthList(core.MaxValueDepth+1)
	for _, w := range words {
		out, err := w.run(at)
		if err != nil || !w.ok(out) {
			t.Errorf("%s at the bound: %v, %v; want its answer", w.name, out, err)
		}
		if out, err := w.run(past); !core.IsValueTooDeep(err) {
			t.Errorf("%s one past the bound: %v, %v; want the refusal", w.name, out, err)
		}
	}
}
