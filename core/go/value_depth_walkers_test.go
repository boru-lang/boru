package core

import (
	"bytes"
	"strings"
	"testing"
)

// The walks that are not renderers — comparison, ordering, copying, the Go
// bridge, the type test — and the words built on them, over the values of
// value_depth_test.go.

// depthCyclicFn is a function whose body holds a list that holds itself:
// a function with no canon.
func depthCyclicFn() Value {
	return NewValueRaw(TFunction, &FnDefInfo{Name: "f", Signatures: []Signature{{Impl: Boru([]Value{depthSelfList()})}}})
}

// depthPlainFn is a function with one.
func depthPlainFn(n int64) Value {
	return NewValueRaw(TFunction, &FnDefInfo{Name: "f", Signatures: []Signature{{Impl: Boru([]Value{NewInteger(n)})}}})
}

// A comparison of two values that do not end never answers true, and never
// answers from a walk it did not finish: it is refused — false where there
// is no error to return, the `evaluation_limit` error where there is — or
// it is settled without walking (two host values are one or are not).
func TestValueTooDeepIsNotEqual(t *testing.T) {
	type strict func(a, b Value) (bool, error)
	comparisons := []struct {
		name    string
		lenient func(a, b Value) bool
		strict  strict
	}{
		{"DeepEqual", DeepEqual, DeepEqualStrict},
		{"ValuesEqual", ValuesEqual, ValuesEqualStrict},
		{"ExactEqual", ExactEqual, ExactEqualStrict},
	}
	// The containers, which every structural comparison walks.
	mustRefuse := map[string]bool{
		"self-map": true, "self-map-twice": true, "self-list": true,
		"map-list-cycle": true, "self-xml": true, "xml-text-cycle": true,
		"table-cycle": true,
	}
	for _, shape := range depthCycles {
		for _, cmp := range comparisons {
			t.Run(shape.name+"/"+cmp.name, func(t *testing.T) {
				a, b := shape.make(), shape.make()
				var eq bool
				refused := depthRefused(func() { eq = cmp.lenient(a, b) })
				if eq {
					t.Fatalf("%s of two values that do not end = true", cmp.name)
				}
				eq, err := cmp.strict(a, b)
				if eq {
					t.Errorf("%s (strict) = true", cmp.name)
				}
				if refused != (err != nil) || (err != nil && !IsValueTooDeep(err)) {
					t.Errorf("%s: the walk stopped = %v, but the strict form's error is %v", cmp.name, refused, err)
				}
				if cmp.name != "ExactEqual" && mustRefuse[shape.name] && !refused {
					t.Errorf("%s settled two %s values without walking them", cmp.name, shape.name)
				}
			})
		}
	}

	// Exact equality of a container is its identity, and walks nothing: a
	// value that holds itself is exactly equal to itself.
	for _, shape := range depthCycles {
		v := shape.make()
		if eq, err := ExactEqualStrict(v, v); !eq || err != nil {
			t.Errorf("ExactEqualStrict(%s, itself) = %v, %v", shape.name, eq, err)
		}
	}
}

// The bound, for the comparisons: two values at the bound are compared to
// the end and are equal; a level deeper, the comparison is refused.
func TestComparisonsAtTheBound(t *testing.T) {
	type strict func(a, b Value) (bool, error)
	for _, cmp := range []struct {
		name   string
		strict strict
		shapes []string
	}{
		{"DeepEqual", DeepEqualStrict, []string{"list", "map", "flex-list", "xml"}},
		{"ValuesEqual", ValuesEqualStrict, []string{"list", "map", "flex-list", "xml"}},
	} {
		for i, shape := range depthAtBound {
			if !strings.Contains(strings.Join(cmp.shapes, " "), shape.name) {
				continue
			}
			if eq, err := cmp.strict(shape.make(), shape.make()); !eq || err != nil {
				t.Errorf("%s of two %s values at the bound = %v, %v, want true", cmp.name, shape.name, eq, err)
			}
			over := depthOverDeep[i]
			if eq, err := cmp.strict(over.make(), over.make()); eq || !IsValueTooDeep(err) {
				t.Errorf("%s of two %s values past the bound = %v, %v, want the refusal", cmp.name, over.name, eq, err)
			}
		}
	}

	// Exact equality walks a type's content, which nests as a value does.
	if eq, err := ExactEqualStrict(depthListType(MaxValueDepth), depthListType(MaxValueDepth)); !eq || err != nil {
		t.Errorf("ExactEqualStrict of two list types at the bound = %v, %v", eq, err)
	}
	if eq, err := ExactEqualStrict(depthListType(MaxValueDepth+1), depthListType(MaxValueDepth+1)); eq || !IsValueTooDeep(err) {
		t.Errorf("ExactEqualStrict of two list types past the bound = %v, %v", eq, err)
	}
	if ExactEqual(depthListType(MaxValueDepth+1), depthListType(MaxValueDepth+1)) {
		t.Error("ExactEqual of two list types past the bound = true")
	}

	// A type-level list has no elements to read and is compared by how it
	// prints: past the bound it has no print, and is not compared by the
	// marker.
	carrier := func(levels int) Value {
		v := NewCarrier(TList)
		v.SetData(ChildTypeInfo{Child: depthListType(levels)})
		return v
	}
	if !DeepEqual(carrier(3), carrier(3)) || DeepEqual(carrier(3), carrier(4)) {
		t.Error("DeepEqual of list carriers is not by their print")
	}
	if eq, err := DeepEqualStrict(carrier(MaxValueDepth+1), carrier(MaxValueDepth+1)); eq || !IsValueTooDeep(err) {
		t.Errorf("DeepEqualStrict of two list carriers past the bound = %v, %v", eq, err)
	}
}

// CompareValues orders two values of one type by their content: values
// that do not end have no order, and the answer is the error.
func TestValueTooDeepHasNoOrder(t *testing.T) {
	for _, shape := range depthCycles {
		if n, err := CompareValues(shape.make(), shape.make()); n != 0 || !IsValueTooDeep(err) {
			t.Errorf("CompareValues of two %s values = %d, %v, want the refusal", shape.name, n, err)
		}
	}
	for i, shape := range depthAtBound {
		if shape.name == "xml" {
			continue // ordered by canon, below
		}
		if n, err := CompareValues(shape.make(), shape.make()); n != 0 || err != nil {
			t.Errorf("CompareValues of two %s values at the bound = %d, %v, want 0", shape.name, n, err)
		}
		over := depthOverDeep[i]
		if _, err := CompareValues(over.make(), over.make()); !IsValueTooDeep(err) {
			t.Errorf("CompareValues of two %s values past the bound: %v, want the refusal", over.name, err)
		}
	}
	// What is neither a list nor a map is ordered by its canon, and a value
	// past the bound has none: two of them are not ordered as one.
	if n, err := CompareValues(depthListType(MaxValueDepth), depthListType(MaxValueDepth)); n != 0 || err != nil {
		t.Errorf("CompareValues of two list types at the bound = %d, %v", n, err)
	}
	if _, err := CompareValues(depthListType(MaxValueDepth+1), depthListType(MaxValueDepth+1)); !IsValueTooDeep(err) {
		t.Errorf("CompareValues of two list types past the bound: %v, want the refusal", err)
	}
	if _, err := CompareValues(depthCyclicFn(), depthCyclicFn()); !IsValueTooDeep(err) {
		t.Errorf("CompareValues of two functions with no canon: %v, want the refusal", err)
	}
	if n, err := CompareValues(depthPlainFn(1), depthPlainFn(2)); n >= 0 || err != nil {
		t.Errorf("CompareValues of fn [1] and fn [2] = %d, %v, want an order", n, err)
	}
}

// A function is compared, and indexed, by its canon. One whose body holds a
// value that does not end has none.
func TestFunctionWithNoCanon(t *testing.T) {
	if got := CanonValue(depthCyclicFn()); got != ValueTooDeepText() {
		t.Errorf("CanonValue = %.60q, want the marker", got)
	}
	if got := CanonValue(depthFnCycle()); got != ValueTooDeepText() {
		t.Errorf("CanonValue of a list that holds itself through a function = %.60q", got)
	}
	// Its print names it and walks nothing.
	if got := depthFnCycle().String(); got != "[fn f]" {
		t.Errorf("String of a list that holds itself through a function = %q, want [fn f]", got)
	}

	// deq: refused, where two functions with a canon are compared by it.
	if eq, err := DeepEqualStrict(depthCyclicFn(), depthCyclicFn()); eq || !IsValueTooDeep(err) {
		t.Errorf("DeepEqualStrict of two functions with no canon = %v, %v", eq, err)
	}
	if DeepEqual(depthCyclicFn(), depthCyclicFn()) {
		t.Error("DeepEqual of two functions with no canon = true")
	}
	if eq, err := DeepEqualStrict(depthPlainFn(1), depthPlainFn(1)); !eq || err != nil {
		t.Errorf("DeepEqualStrict of two functions with one canon = %v, %v", eq, err)
	}
	if eq, err := DeepEqualStrict(depthPlainFn(1), depthPlainFn(2)); eq || err != nil {
		t.Errorf("DeepEqualStrict of two functions with different canon = %v, %v", eq, err)
	}

	// The index key: none, so the function is filed unkeyed and each
	// candidate is settled by the comparison.
	if key, class := DeqKey(depthCyclicFn()); key != "" || class != DeqUnkeyed {
		t.Errorf("DeqKey of a function with no canon = %q, %v, want unkeyed", key, class)
	}
	if key, class := DeqKey(depthPlainFn(1)); !strings.HasPrefix(key, "f:") || class != DeqKeyed {
		t.Errorf("DeqKey of a function = %q, %v, want a canon key", key, class)
	}
}

// The bucketed index: FirstMatch has no error to return and reports no
// match for a candidate it could not tell apart by walking; FirstMatchStrict
// returns the refusal. Both find what can be found.
func TestDeqIndexAtTheLimit(t *testing.T) {
	// A keyed value against the unkeyed entries of its family.
	var fns DeqIndex
	fns.Add(depthCyclicFn())
	fns.Add(depthPlainFn(1))
	// The scan meets the function it cannot compare first. FirstMatch
	// takes it for no match and goes on to the one that is; the strict
	// form stops there — which entry is the FIRST match is not known.
	if i := fns.FirstMatch(depthPlainFn(1)); i != 1 {
		t.Errorf("FirstMatch past an entry that cannot be compared = %d, want 1", i)
	}
	if i := fns.FirstMatch(depthPlainFn(2)); i != -1 {
		t.Errorf("FirstMatch of a function not in the index = %d, want -1", i)
	}
	if i, err := fns.FirstMatchStrict(depthPlainFn(1)); i != -1 || !IsValueTooDeep(err) {
		t.Errorf("FirstMatchStrict past an entry that cannot be compared = %d, %v, want the refusal", i, err)
	}

	// An unkeyed value against every entry of its family.
	var lists DeqIndex
	lists.Add(NewList([]Value{NewInteger(1)}))
	lists.Add(depthSelfList())
	if i := lists.FirstMatch(depthSelfList()); i != -1 {
		t.Errorf("FirstMatch of a list that holds itself = %d, want -1", i)
	}
	if i, err := lists.FirstMatchStrict(depthSelfList()); i != -1 || !IsValueTooDeep(err) {
		t.Errorf("FirstMatchStrict of a list that holds itself = %d, %v, want the refusal", i, err)
	}

	// Where every comparison ends, the two forms agree.
	var plain DeqIndex
	plain.Add(NewList([]Value{NewInteger(1)}))
	plain.Add(depthPlainFn(1))
	plain.Add(depthList(100)) // deeper than a key reaches: unkeyed
	for want, v := range []Value{NewList([]Value{NewInteger(1)}), depthPlainFn(1), depthList(100)} {
		if i := plain.FirstMatch(v); i != want {
			t.Errorf("FirstMatch(entry %d) = %d", want, i)
		}
		if i, err := plain.FirstMatchStrict(v); i != want || err != nil {
			t.Errorf("FirstMatchStrict(entry %d) = %d, %v", want, i, err)
		}
	}
	for _, v := range []Value{NewList([]Value{NewInteger(2)}), depthPlainFn(2), depthList(101), NewTypeLiteral(TNever)} {
		if i, err := plain.FirstMatchStrict(v); i != -1 || err != nil {
			t.Errorf("FirstMatchStrict(%.30s) = %d, %v, want no match", v.String(), i, err)
		}
	}
}

// The copiers. A flex or node copy of a value that does not end cannot be
// made, and is the error; so is one of a value past the bound.
func TestValueTooDeepIsNotCopied(t *testing.T) {
	copiers := []struct {
		name string
		copy func(Value) (Value, error)
	}{
		{"FlexDeepCopy", FlexDeepCopy},
		{"NodeDeepCopy", NodeDeepCopy},
	}
	// What a copier copies INTO. A store, an instance and a host value are
	// held by the copy as they are.
	copied := map[string]bool{
		"self-map": true, "self-map-twice": true, "self-list": true,
		"map-list-cycle": true, "self-xml": true, "xml-text-cycle": true,
		"table-cycle": true,
	}
	for _, shape := range depthCycles {
		for _, c := range copiers {
			out, err := c.copy(shape.make())
			switch {
			case copied[shape.name] && !IsValueTooDeep(err):
				t.Errorf("%s(%s): %v, want the refusal", c.name, shape.name, err)
			case !copied[shape.name] && err != nil:
				t.Errorf("%s(%s): %v, want a copy that holds the inner value as it is", c.name, shape.name, err)
			case err != nil && IsConcrete(&out):
				t.Errorf("%s(%s) returned a value beside its error", c.name, shape.name)
			}
		}
		// A flex value is stored into a flex container as it is.
		if out, err := AdoptIntoFlex(shape.make()); err != nil || !IsConcrete(&out) {
			t.Errorf("AdoptIntoFlex(%s): %v", shape.name, err)
		}
	}

	all := append(append([]struct {
		name string
		copy func(Value) (Value, error)
	}{}, copiers...), struct {
		name string
		copy func(Value) (Value, error)
	}{"AdoptIntoFlex", AdoptIntoFlex})
	for i, shape := range depthAtBound {
		for _, c := range all {
			if out, err := c.copy(shape.make()); err != nil || !IsConcrete(&out) {
				t.Errorf("%s(%s at the bound): %v", c.name, shape.name, err)
			}
			over := depthOverDeep[i]
			_, err := c.copy(over.make())
			if c.name == "AdoptIntoFlex" && over.name == "flex-list" {
				// Already flex: stored as it is, with nothing walked.
				if err != nil {
					t.Errorf("AdoptIntoFlex(a flex list past the bound): %v", err)
				}
				continue
			}
			if !IsValueTooDeep(err) {
				t.Errorf("%s(%s past the bound): %v, want the refusal", c.name, over.name, err)
			}
		}
	}
}

// The Go bridge out. ToNative never fails: a value that does not end comes
// back as the one String that says so. ToNativeStrict returns the error.
func TestValueTooDeepThroughToNative(t *testing.T) {
	for _, shape := range depthCycles {
		if got := ToNative(shape.make()); got != ValueTooDeepText() {
			t.Errorf("ToNative(%s) = %.60v, want the marker", shape.name, got)
		}
		if got, err := ToNativeStrict(shape.make()); got != nil || !IsValueTooDeep(err) {
			t.Errorf("ToNativeStrict(%s) = %.60v, %v, want the refusal", shape.name, got, err)
		}
	}
	for i, shape := range depthAtBound {
		got, err := ToNativeStrict(shape.make())
		if err != nil || got == nil {
			t.Errorf("ToNativeStrict(%s at the bound) = %T, %v", shape.name, got, err)
		}
		if lenient := ToNative(shape.make()); lenient == ValueTooDeepText() {
			t.Errorf("ToNative(%s at the bound) is the marker", shape.name)
		}
		over := depthOverDeep[i]
		if got, err := ToNativeStrict(over.make()); got != nil || !IsValueTooDeep(err) {
			t.Errorf("ToNativeStrict(%s past the bound) = %T, %v, want the refusal", over.name, got, err)
		}
	}
	// A function converts to its print, which walks nothing.
	if got, err := ToNativeStrict(depthFnCycle()); err != nil || got == nil {
		t.Errorf("ToNativeStrict of a list that holds itself through a function = %v, %v", got, err)
	}
}

// IsTypeValue searches a value for a type. One that does not end is not
// searched to its end: false, or the error.
func TestIsTypeValueAtTheLimit(t *testing.T) {
	holdsType := func(levels int) Value {
		return depthNest(levels, NewTypeLiteral(TInteger), func(v Value) Value { return NewList([]Value{v}) })
	}
	if !IsTypeValue(holdsType(MaxValueDepth)) {
		t.Error("IsTypeValue misses a type at the bound")
	}
	if found, err := IsTypeValueStrict(holdsType(MaxValueDepth)); !found || err != nil {
		t.Errorf("IsTypeValueStrict(a type at the bound) = %v, %v", found, err)
	}
	if IsTypeValue(holdsType(MaxValueDepth + 1)) {
		t.Error("IsTypeValue answers true for a type past the bound, which it did not reach")
	}
	if found, err := IsTypeValueStrict(holdsType(MaxValueDepth + 1)); found || !IsValueTooDeep(err) {
		t.Errorf("IsTypeValueStrict(a type past the bound) = %v, %v, want the refusal", found, err)
	}
	if found, err := IsTypeValueStrict(depthList(MaxValueDepth)); found || err != nil {
		t.Errorf("IsTypeValueStrict(no type, at the bound) = %v, %v", found, err)
	}
	for _, shape := range []depthShape{{"self-map", depthSelfMap}, {"self-list", depthSelfList}, {"map-list-cycle", depthMapListCycle}} {
		if IsTypeValue(shape.make()) {
			t.Errorf("IsTypeValue(%s) = true", shape.name)
		}
		if found, err := IsTypeValueStrict(shape.make()); found || !IsValueTooDeep(err) {
			t.Errorf("IsTypeValueStrict(%s) = %v, %v, want the refusal", shape.name, found, err)
		}
	}
}

// The walk is one count through every renderer it falls into: source
// shapes that are not containers — a reach, an XML literal with holes —
// are levels of it like any other.
func TestSourceShapesAreCounted(t *testing.T) {
	// A reach whose receiver holds a value that does not end, and a
	// computed key after it.
	reach := NewReach(ReachInfo{
		Receiver: []Value{NewParenExpr([]Value{depthSelfList()})},
		Segments: []ReachSeg{{Computed: true, KeyExpr: []Value{NewWord("k")}}},
	})
	// An XML literal whose hole holds one, with a child element after it.
	tmpl := NewXmlInterp(XmlTmpl{Tag: "a", Cren: []XmlCren{
		{Kind: XmlCrenExpr, Expr: []Value{depthSelfList()}},
		{Kind: XmlCrenChild, Child: &XmlTmpl{Tag: "b"}},
	}})
	for name, v := range map[string]Value{"reach": reach, "xml literal": tmpl} {
		for _, rd := range depthRenderers {
			if got := rd.lenient(v); got != ValueTooDeepText() {
				t.Errorf("%s of a %s over a value that does not end = %.80q, want the marker", rd.name, name, got)
			}
			if _, err := rd.strict(v); !IsValueTooDeep(err) {
				t.Errorf("%s (strict) of a %s: %v, want the refusal", rd.name, name, err)
			}
		}
	}

	// The same shapes over values that end are rendered.
	okReach := NewReach(ReachInfo{
		Receiver: []Value{NewParenExpr([]Value{NewWord("m")})},
		Segments: []ReachSeg{{Computed: true, KeyExpr: []Value{NewWord("k")}}},
	})
	if got := CanonValue(okReach); got != "(m).(k)" {
		t.Errorf("canon of a reach = %q, want (m).(k)", got)
	}
	okTmpl := NewXmlInterp(XmlTmpl{Tag: "a", Cren: []XmlCren{
		{Kind: XmlCrenExpr, Expr: []Value{NewWord("h")}},
		{Kind: XmlCrenChild, Child: &XmlTmpl{Tag: "b"}},
	}})
	if got := CanonValue(okTmpl); got != "<a>${h}<b/></a>" {
		t.Errorf("canon of an XML literal = %q, want <a>${h}<b/></a>", got)
	}
	if got := okTmpl.String(); !strings.Contains(got, "<b/>") {
		t.Errorf("String of an XML literal = %q", got)
	}

	// A table is printed cell by cell: a cell that does not end stops the
	// print, and the cells after it are not rendered.
	fields := NewOrderedMap()
	fields.Set("a", NewTypeLiteral(TAny))
	fields.Set("b", NewTypeLiteral(TAny))
	row := NewOrderedMap()
	row.Set("a", depthSelfList())
	row.Set("b", NewInteger(2))
	table := NewValueRaw(TList, TableData{Record: RecordTypeInfo{Fields: fields}, Rows: []Value{NewMap(row)}})
	if got := FormatForPrint(table); got != ValueTooDeepText() {
		t.Errorf("print of a table with a cell that does not end = %.80q, want the marker", got)
	}
	row.Set("a", NewInteger(1))
	if got := FormatForPrint(table); !strings.Contains(got, "a | b") || !strings.Contains(got, "1 | 2") {
		t.Errorf("print of a table = %q", got)
	}
}

// The equality words answer from the comparison or raise.
func TestEqualityWordsRaiseAtTheLimit(t *testing.T) {
	call := func(h func([]Value, map[string]Value, []Value, *Registry) ([]Value, error), a, b Value) (bool, error) {
		t.Helper()
		out, err := h([]Value{a, b}, nil, nil, nil)
		if err != nil {
			if out != nil {
				t.Errorf("a result beside the error: %v", out)
			}
			return false, err
		}
		if len(out) != 1 {
			t.Fatalf("results = %v, want one Boolean", out)
		}
		answer, berr := AsBoolean(out[0])
		if berr != nil {
			t.Fatalf("result %v is not a Boolean", out[0])
		}
		return answer, nil
	}
	one, two := NewInteger(1), NewInteger(2)
	deepType := func() Value { return depthListType(MaxValueDepth + 1) }

	if eq, err := call(EqHandler, one, one); !eq || err != nil {
		t.Errorf("1 eq 1 = %v, %v", eq, err)
	}
	if eq, err := call(EqHandler, one, two); eq || err != nil {
		t.Errorf("1 eq 2 = %v, %v", eq, err)
	}
	if _, err := call(EqHandler, deepType(), deepType()); !IsValueTooDeep(err) {
		t.Errorf("eq of two types past the bound: %v, want the refusal", err)
	}

	if ne, err := call(NeqHandler, one, two); !ne || err != nil {
		t.Errorf("1 neq 2 = %v, %v", ne, err)
	}
	if ne, err := call(NeqHandler, one, one); ne || err != nil {
		t.Errorf("1 neq 1 = %v, %v", ne, err)
	}
	if _, err := call(NeqHandler, deepType(), deepType()); !IsValueTooDeep(err) {
		t.Errorf("neq of two types past the bound: %v, want the refusal — not a true it did not establish", err)
	}

	list := func(n int64) Value { return NewList([]Value{NewInteger(n)}) }
	if eq, err := call(DeqHandler, list(1), list(1)); !eq || err != nil {
		t.Errorf("[1] deq [1] = %v, %v", eq, err)
	}
	if eq, err := call(DeqHandler, list(1), list(2)); eq || err != nil {
		t.Errorf("[1] deq [2] = %v, %v", eq, err)
	}
	if _, err := call(DeqHandler, depthSelfList(), depthSelfList()); !IsValueTooDeep(err) {
		t.Errorf("deq of two lists that hold themselves: %v, want the refusal", err)
	}
}

// print and printstr write the value's text or raise: nothing is written
// for a value that has none.
func TestPrintWordsRaiseAtTheLimit(t *testing.T) {
	r := covRegistry(t, nil)
	var out bytes.Buffer
	r.Output = &out
	list := NewList([]Value{NewInteger(1), NewString("a")})

	if _, err := PrintHandler([]Value{list}, nil, nil, r); err != nil || out.String() != "[1, \"a\"]\n" {
		t.Errorf("print = %q, %v", out.String(), err)
	}
	out.Reset()
	if _, err := PrintstrHandler([]Value{list}, nil, nil, r); err != nil || out.String() != "[1, \"a\"]" {
		t.Errorf("printstr = %q, %v", out.String(), err)
	}
	out.Reset()
	if _, err := PrintHandler([]Value{depthSelfList()}, nil, nil, r); !IsValueTooDeep(err) {
		t.Errorf("print of a list that holds itself: %v, want the refusal", err)
	}
	if _, err := PrintstrHandler([]Value{depthSelfMap()}, nil, nil, r); !IsValueTooDeep(err) {
		t.Errorf("printstr of a map that holds itself: %v, want the refusal", err)
	}
	if out.Len() != 0 {
		t.Errorf("a refused print wrote %q", out.String())
	}
}
