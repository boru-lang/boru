package core

// A union's alternatives are told apart and put in order by the kernel's
// equality and order (NUR535). Past MaxValueDepth there is neither, and the
// order compared the one marker every such value prints as: two
// alternatives nested past the bound stayed in the order they were written
// (`a tor c` and `c tor a` differed), and `tor` kept both copies of a value
// repeated. A word whose answer is the union refuses such a pair
// (SimplifyDisjunctAltsStrict); the form with no error keeps both where they
// stand, and counts the refusal.

import "testing"

// unionLeafList is the integer leaf inside n lists.
func unionLeafList(n int, leaf int64) Value {
	return depthNest(n, NewInteger(leaf), func(v Value) Value { return NewList([]Value{v}) })
}

// unionFlexPair is two flex maps that hold themselves under "a", written
// second, and differ under "z": the equality reads z first and tells them
// apart; the order reads the keys in sorted order, a first, and is refused.
func unionFlexPair() (Value, Value) {
	mk := func(z int64) Value {
		m := NewOrderedMap()
		v := NewFlexMap(m)
		m.Set("z", NewInteger(z))
		m.Set("a", v)
		return v
	}
	return mk(1), mk(2)
}

// sameHandles reports whether got holds the very values want does, in
// order — a test of identity, which the marker cannot fake.
func sameHandles(got, want []Value) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i].d != want[i].d {
			return false
		}
	}
	return true
}

func TestAltOrderDepth(t *testing.T) {
	one, two := unionLeafList(MaxValueDepth, 1), unionLeafList(MaxValueDepth, 2)
	past := func() Value { return unionLeafList(MaxValueDepth+1, 1) }
	for _, strict := range []bool{false, true} {
		o := altOrder{strict: strict}
		// At the bound the pair is read to its end.
		if !o.less(one, two) || o.less(two, one) {
			t.Errorf("strict=%v: two lists that differ at the bottom of the bound are not in their leaves' order", strict)
		}
		// Past it neither is less, and the refusal is counted once; the
		// strict order keeps it.
		before := ValueDepthRefusals()
		if o.less(past(), past()) {
			t.Errorf("strict=%v: a pair past the bound is ordered", strict)
		}
		if got := ValueDepthRefusals() - before; got != 1 {
			t.Errorf("strict=%v: %d refusals counted, want 1", strict, got)
		}
		if kept := o.refused != nil; kept != strict || (kept && !IsValueTooDeep(o.refused)) {
			t.Errorf("strict=%v: refused = %v", strict, o.refused)
		}
	}
	// After a refusal the strict order answers at once: nothing is compared.
	o := altOrder{strict: true}
	o.less(past(), past())
	before := ValueDepthRefusals()
	if o.less(NewInteger(1), NewInteger(2)) || o.less(past(), past()) || ValueDepthRefusals() != before {
		t.Error("after the refusal the strict order compares again")
	}
}

// A pair the order cannot compare falls to the canon; a canon past the
// bound is refused, whichever side of the pair it is on.
func TestAltOrderCanonDepth(t *testing.T) {
	// A nil Parent makes CompareValues fail with no refusal of its own.
	nilParent := func(v Value) Value {
		v.SetParent(nil)
		return v
	}
	deep := nilParent(NewList([]Value{unionLeafList(MaxValueDepth+1, 1)}))
	shallow := nilParent(NewString("a"))
	for name, pair := range map[string][2]Value{"first": {deep, shallow}, "second": {shallow, deep}} {
		strict := altOrder{strict: true}
		if strict.less(pair[0], pair[1]) || !IsValueTooDeep(strict.refused) {
			t.Errorf("a canon past the bound as the %s of the pair: refused = %v", name, strict.refused)
		}
		var lenient altOrder
		if lenient.less(pair[0], pair[1]) || lenient.refused != nil {
			t.Errorf("a canon past the bound as the %s of the pair: the lenient order kept %v", name, lenient.refused)
		}
	}
	// Two that the canon orders: as their canons.
	var o altOrder
	if a, b := nilParent(NewString("a")), nilParent(NewString("b")); !o.less(a, b) || o.less(b, a) {
		t.Error("two strings with no type are not in their canons' order")
	}
}

func TestSimplifyDisjunctAltsDepth(t *testing.T) {
	// At the bound a repeat is dropped and the rest is ordered.
	one, oneAgain, two := unionLeafList(MaxValueDepth, 1), unionLeafList(MaxValueDepth, 1), unionLeafList(MaxValueDepth, 2)
	got, err := SimplifyDisjunctAltsStrict([]Value{two, one, oneAgain})
	if err != nil || !sameHandles(got, []Value{one, two}) {
		t.Errorf("SimplifyDisjunctAltsStrict at the bound = %d alternatives, %v; want one then two", len(got), err)
	}
	if got := SimplifyDisjunctAlts([]Value{two, one, oneAgain}); !sameHandles(got, []Value{one, two}) {
		t.Errorf("SimplifyDisjunctAlts at the bound = %d alternatives, want one then two", len(got))
	}

	pastA, pastAAgain, pastC := unionLeafList(MaxValueDepth+1, 1), unionLeafList(MaxValueDepth+1, 1), unionLeafList(MaxValueDepth+1, 2)
	flexA, flexB := unionFlexPair()
	for _, c := range []struct {
		name string
		alts []Value
	}{
		{"a value repeated", []Value{pastA, pastAAgain}},
		{"the same value twice", []Value{pastA, pastA}},
		{"two values that differ at the bottom", []Value{pastC, pastA}},
		{"two flex maps told apart and not ordered", []Value{flexB, flexA}},
	} {
		before := ValueDepthRefusals()
		if got, err := SimplifyDisjunctAltsStrict(c.alts); !IsValueTooDeep(err) {
			t.Errorf("SimplifyDisjunctAltsStrict over %s = %d alternatives, %v; want the refusal", c.name, len(got), err)
		}
		if n := ValueDepthRefusals() - before; n != 1 {
			t.Errorf("SimplifyDisjunctAltsStrict over %s: %d refusals counted, want 1", c.name, n)
		}
		// The form with no error keeps both, where they stand.
		if got := SimplifyDisjunctAlts(c.alts); !sameHandles(got, c.alts) {
			t.Errorf("SimplifyDisjunctAlts over %s = %d alternatives, want both as given", c.name, len(got))
		}
	}

	// A pair whose order is settled above the bound is ordered: an integer
	// before a list, whatever the list holds.
	got, err = SimplifyDisjunctAltsStrict([]Value{pastA, NewInteger(1)})
	if err != nil || len(got) != 2 || got[1].d != pastA.d {
		t.Errorf("SimplifyDisjunctAltsStrict over a deep list and an integer = %d alternatives, %v", len(got), err)
	}
}

// Past the bound the canonical test agrees with the form with no error: a
// union it cannot order is canonical in the order it was given.
func TestDisjunctAltsCanonicalDepth(t *testing.T) {
	pastA, pastC := unionLeafList(MaxValueDepth+1, 1), unionLeafList(MaxValueDepth+1, 2)
	flexA, flexB := unionFlexPair()
	for _, alts := range [][]Value{{pastA, pastC}, {pastC, pastA}, {flexA, flexB}, {flexB, flexA}} {
		if !disjunctAltsCanonical(alts) || !sameHandles(SimplifyDisjunctAlts(alts), alts) {
			t.Error("a union past the bound is not canonical in the order it was given")
		}
	}
}

func TestUnionWordsDepth(t *testing.T) {
	pastA, pastAAgain, pastC := unionLeafList(MaxValueDepth+1, 1), unionLeafList(MaxValueDepth+1, 1), unionLeafList(MaxValueDepth+1, 2)
	flexA, flexB := unionFlexPair()
	for name, pair := range map[string][2]Value{
		"a value repeated":                 {pastA, pastAAgain},
		"two values that differ":           {pastA, pastC},
		"two flex maps told apart":         {flexA, flexB},
		"two that differ, the other order": {pastC, pastA},
	} {
		if out, err := TorHandler(pair[:], nil, nil, nil); !IsValueTooDeep(err) {
			t.Errorf("tor over %s = %v, %v; want the refusal", name, out, err)
		}
		// The check pass knows nothing of a result the run refuses.
		if out := TorReturnsFn(pair[:], nil); len(out) != 1 || !out[0].Carrier() || !out[0].Parent().Equal(TAny) {
			t.Errorf("tor's check-mode result over %s = %v, want Any", name, out)
		}
		// tand: the union of the complements, and the meets of a union.
		if out, err := TandValuesStrict(NegateType(pair[0]), NegateType(pair[1])); !IsValueTooDeep(err) {
			t.Errorf("tand of the complements of %s = %v, %v; want the refusal", name, out, err)
		}
		if out, err := TandValuesStrict(NewDisjunct(pair[:]), NewTypeLiteral(TAny)); !IsValueTooDeep(err) {
			t.Errorf("tand of a union of %s with Any = %v, %v; want the refusal", name, out, err)
		}
	}
	// A pair settled above the bound is a union, as before.
	out, err := TorHandler([]Value{pastA, NewInteger(1)}, nil, nil, nil)
	if err != nil || len(out) != 1 || !IsDisjunct(&out[0]) {
		t.Fatalf("tor over a deep list and an integer = %v, %v", out, err)
	}
	if got := TorReturnsFn([]Value{pastA, NewInteger(1)}, nil); len(got) != 1 || !IsDisjunct(&got[0]) {
		t.Errorf("tor's check-mode result over a deep list and an integer = %v, want the union", got)
	}
	if meet, err := TandValuesStrict(NegateType(pastA), NegateType(NewInteger(1))); err != nil || !IsNegation(meet) {
		t.Errorf("tand of the complements of a deep list and an integer = %v, %v", meet, err)
	}
}
