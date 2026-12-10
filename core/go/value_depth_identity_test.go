package core

import (
	"strings"
	"testing"
)

// The places that take a value's text or canon and build on it — a string,
// a key, an identity. The marker a refused walk leaves is one text for
// every value past the limit; taken for the value's own it would make a
// string out of no value's text, and one identity of values that differ.
// So each of these returns the refusal, or — where the text is only a
// cache key — goes without the key.

// make and convert build a scalar from the source's text.
func TestMakeFromValueTooDeep(t *testing.T) {
	for _, target := range []*Type{TString, TFloat, TInteger, TNumber, TAtom} {
		if out, err := MakeConvert(depthSelfList(), target); !IsValueTooDeep(err) || IsConcrete(&out) {
			t.Errorf("MakeConvert(a list that holds itself, %s) = %v, %v, want the refusal", target.Name(), out, err)
		}
	}
	// The same arms over a source with a text.
	if out, err := MakeConvert(NewInteger(42), TString); err != nil || out.String() != `'42'` {
		t.Errorf("MakeConvert(42, String) = %v, %v", out, err)
	}
	if out, err := MakeConvert(NewString("1.5"), TFloat); err != nil || out.String() != "1.5" {
		t.Errorf("MakeConvert('1.5', Float) = %v, %v", out, err)
	}
	if out, err := MakeConvert(NewString("7"), TInteger); err != nil || out.String() != "7" {
		t.Errorf("MakeConvert('7', Integer) = %v, %v", out, err)
	}
	if out, err := MakeConvert(NewString("a"), TAtom); err != nil || !IsAtom(out) {
		t.Errorf("MakeConvert('a', Atom) = %v, %v", out, err)
	}
	// Boolean is a coercion, not a reading of the text: a list that holds
	// itself is not empty.
	if out, err := MakeConvert(depthSelfList(), TBoolean); err != nil || out.String() != "true" {
		t.Errorf("MakeConvert(a list that holds itself, Boolean) = %v, %v, want true", out, err)
	}

	// A path made from a list takes each element's text as a segment.
	if out, err := MakePathon(NewList([]Value{NewString("a"), depthSelfList()}), false); !IsValueTooDeep(err) || out != nil {
		t.Errorf("MakePathon over a list that holds itself = %v, %v, want the refusal", out, err)
	}
	out, err := MakePathon(NewList([]Value{NewString("a"), NewInteger(1)}), false)
	if err != nil || len(out) != 1 || CanonValue(out[0]) == ValueTooDeepText() {
		t.Fatalf("MakePathon(['a' 1]) = %v, %v", out, err)
	}
	if info, perr := AsPathon(out[0]); perr != nil || strings.Join(info.Parts, "/") != "a/1" {
		t.Errorf("MakePathon(['a' 1]) = %v, want a/1", out[0])
	}
}

// An interpolation hole, an XML text hole and a computed key each take a
// value's text into the program's data. A value with none is an error at
// the literal, not a string, a text node or a key that reads as the marker.
func TestLiteralHolesRaiseAtTheLimit(t *testing.T) {
	r := covRegistry(t, nil)
	InstallDef(r, "deep", depthSelfList())
	InstallDef(r, "ok", NewList([]Value{NewInteger(1), NewInteger(2)}))
	run := func(v Value) ([]Value, error) { return NewTop(r).Run([]Value{v}) }

	interp := func(word string) Value {
		return NewInterpString([]InterpPart{{Lit: "v="}, {Expr: []Value{NewWord(word)}}})
	}
	if out, err := run(interp("deep")); !IsValueTooDeep(err) {
		t.Errorf("interpolation of a value that does not end = %v, %v, want the refusal", out, err)
	}
	if out, err := run(interp("ok")); err != nil || len(out) != 1 || out[0].String() != `'v=[1 2]'` {
		t.Errorf("interpolation of a list = %v, %v", out, err)
	}

	xml := func(word string) Value {
		return NewXmlInterp(XmlTmpl{Tag: "p", Cren: []XmlCren{
			{Kind: XmlCrenLit, Lit: "v="},
			{Kind: XmlCrenExpr, Expr: []Value{NewWord(word)}},
		}})
	}
	// A list in a child hole gives a child per element: the element that
	// does not end is the one with no text.
	InstallDef(r, "deeps", NewList([]Value{NewInteger(1), depthSelfList()}))
	if out, err := run(xml("deeps")); !IsValueTooDeep(err) {
		t.Errorf("XML hole over a value that does not end = %v, %v, want the refusal", out, err)
	}
	if out, err := run(xml("ok")); err != nil || len(out) != 1 || out[0].String() != "<p>v=12</p>" {
		t.Errorf("XML hole over a list = %v, %v", out, err)
	}

	keyed := func(word string) Value {
		om := NewOrderedMap()
		om.Set(word, NewInteger(1))
		om.Meta = map[string]any{"ck": map[string]bool{word: true}}
		mv := NewMap(om)
		SetEval(&mv, true)
		return mv
	}
	out, err := run(keyed("deep"))
	if !IsValueTooDeep(err) || !strings.Contains(err.Error(), "computed key [deep]") {
		t.Errorf("computed key from a value that does not end = %v, %v, want the refusal at the key", out, err)
	}
	if out, err := run(keyed("ok")); err != nil || len(out) != 1 || out[0].String() != "{'[1 2]':1}" {
		t.Errorf("computed key from a list = %v, %v", out, err)
	}
}

// The hole's text is taken before anything else walks the value: the
// analysis pass's carrier probe is only handed a value that has a text. And
// it is asked only under analysis: at run time a hole is its text, as the
// probe's careful yes over a value it cannot read to its end would make up a
// String type in the hole's place (NUR535).
func TestInterpolationRefusesBeforeTheCarrierProbe(t *testing.T) {
	prev := AnalysisImpl.ValueCarriesCarrier
	defer func() { AnalysisImpl.ValueCarriesCarrier = prev }()
	var probed []Value
	AnalysisImpl.ValueCarriesCarrier = func(v Value) bool {
		probed = append(probed, v)
		return false
	}

	r := covRegistry(t, nil)
	InstallDef(r, "deep", depthSelfList())
	InstallDef(r, "ok", NewInteger(7))
	hole := func(word string) Value {
		return NewInterpString([]InterpPart{{Expr: []Value{NewWord(word)}}})
	}
	for _, analysis := range []bool{false, true} {
		r.Check.Mode = analysis
		probed = nil
		if _, err := NewTop(r).Run([]Value{hole("deep")}); !IsValueTooDeep(err) {
			t.Fatalf("analysis %v: interpolation of a value that does not end: %v, want the refusal", analysis, err)
		}
		if len(probed) != 0 {
			t.Errorf("analysis %v: the carrier probe was handed a value with no text: %d call(s)", analysis, len(probed))
		}
		if out, err := NewTop(r).Run([]Value{hole("ok")}); err != nil || len(out) != 1 || out[0].String() != `'7'` {
			t.Fatalf("analysis %v: interpolation of 7 = %v, %v", analysis, out, err)
		}
		if want := map[bool]int{false: 0, true: 1}[analysis]; len(probed) != want {
			t.Errorf("analysis %v: the carrier probe ran %d time(s) over a value with a text, want %d", analysis, len(probed), want)
		}
	}
	r.Check.Mode = false
}

// Identity by canon: two values are one binding, one constant, one pattern
// when their canon is the same text — and never because both were refused.
func TestCanonIdentityIsNotTheMarker(t *testing.T) {
	deep := func() Value { return depthListType(MaxValueDepth + 1) }
	// Past the bound and DIFFERENT: the marker would read them as one.
	otherDeep := func() Value { return depthNest(MaxValueDepth+1, NewTypeLiteral(TString), NewTypedList) }
	if CanonValue(deep()) != CanonValue(otherDeep()) {
		t.Fatal("the test's two values past the bound do not share the marker")
	}
	shallow := func() Value { return depthListType(3) }

	if !sameCanon(shallow(), shallow()) || sameCanon(shallow(), depthListType(4)) {
		t.Error("sameCanon is not equality of canon")
	}
	if sameCanon(deep(), otherDeep()) || sameCanon(deep(), deep()) {
		t.Error("sameCanon answers true for values with no canon")
	}

	if !ConstFoldAgrees(NewInteger(1), NewInteger(1)) || ConstFoldAgrees(NewInteger(1), NewInteger(2)) {
		t.Error("ConstFoldAgrees is not equality of canon")
	}
	if ConstFoldAgrees(deep(), otherDeep()) {
		t.Error("ConstFoldAgrees: two different values past the bound agree")
	}

	// One value in both entries, so that the canon is all that is asked
	// (a value made while a check pass is live carries an ID of its own).
	// An entry whose value has no canon is not found to be the same
	// binding, even against itself: "changed" is the answer that costs a
	// const fold and nothing else (DefTable.ChangedSince).
	bound, unbounded := shallow(), deep()
	if !sameDefEntry(DefEntry{Body: bound}, DefEntry{Body: bound}) {
		t.Error("sameDefEntry: one binding is two")
	}
	if sameDefEntry(DefEntry{Body: bound}, DefEntry{Body: depthListType(4)}) {
		t.Error("sameDefEntry: two bindings are one")
	}
	if sameDefEntry(DefEntry{Body: unbounded}, DefEntry{Body: unbounded}) {
		t.Error("sameDefEntry: a binding with no canon was found unchanged")
	}

	sig := func(pattern Value) *Signature {
		return &Signature{Args: []*Type{TAny}, Patterns: map[int]Value{0: pattern}}
	}
	if !sigTupleEqual(sig(shallow()), sig(shallow())) || sigTupleEqual(sig(shallow()), sig(depthListType(4))) {
		t.Error("sigTupleEqual is not equality of the patterns' canon")
	}
	if sigTupleEqual(sig(deep()), sig(otherDeep())) {
		t.Error("sigTupleEqual: two different patterns past the bound are one tuple")
	}
}

// A cache keyed by canon holds nothing for a value with none: the question
// is asked, and the expansion made, each time.
func TestCanonCacheKeysAtTheLimit(t *testing.T) {
	pred := NewFunction(FnDefInfo{Signatures: []Signature{{Impl: Boru([]Value{NewBoolean(true)})}}})
	SetID(&pred, "depth-pred")
	if key := predMemoKey(pred, NewInteger(4)); !strings.HasPrefix(key, "depth-pred|") {
		t.Errorf("predMemoKey = %q, want a key on the predicate's ID", key)
	}
	if key := predMemoKey(pred, depthSelfList()); key != "" {
		t.Errorf("predMemoKey over a candidate with no canon = %q, want no key", key)
	}

	if key, keyed := macroOperandsKey("m", []Value{NewInteger(1)}); !keyed || key == "" {
		t.Errorf("macroOperandsKey = %q, %v, want a key", key, keyed)
	}
	if key, keyed := macroOperandsKey("m", []Value{NewInteger(1), depthSelfList()}); keyed || key != "" {
		t.Errorf("macroOperandsKey over an operand with no canon = %q, %v, want no key", key, keyed)
	}

	// The macro runs all the same: (mlen x) → clen x, over a list past the
	// bound. Nothing is cached for it, and the second call expands again.
	r := covRegistry(t, func(r *Registry) {
		installMacro(r, "mlen", []string{"a"}, NewList([]Value{NewWord("clen"), NewWord("unquote"), NewWord("a")}))
	})
	deep := depthList(MaxValueDepth + 1)
	out, err := NewTop(r).Run([]Value{NewWord("mlen"), deep, NewEnd(), NewWord("mlen"), deep})
	if err != nil || len(out) != 2 {
		t.Fatalf("mlen over a list past the bound, twice = %v, %v", out, err)
	}
	for i, v := range out {
		if n, _ := AsInteger(v); n != 1 {
			t.Errorf("result %d = %v, want 1", i, v)
		}
	}
	if len(r.macroCache) != 0 {
		t.Errorf("the expansion cache holds %d entr(ies) for an operand with no canon", len(r.macroCache))
	}
	// One with a canon is cached, once.
	if _, err := NewTop(r).Run([]Value{NewWord("mlen"), depthList(3), NewEnd(), NewWord("mlen"), depthList(3)}); err != nil {
		t.Fatalf("mlen over a list: %v", err)
	}
	if len(r.macroCache) != 1 {
		t.Errorf("the expansion cache holds %d entries for one call shape, want 1", len(r.macroCache))
	}
}

// A generic instantiation is interned by the canon of its arguments: an
// argument with none makes no instantiation, where the marker would have
// made every such argument the same one. The refusal is passed up as it is,
// whether the scan for a placeholder met the bound first (a type argument)
// or the canon did (a value argument, which the scan does not read into).
func TestInstantiateSchemaAtTheLimit(t *testing.T) {
	r := newTestRegistry(t)
	info := w4bSchema(t, r, "DepthBox", []GenParam{{Name: "T"}}, w4bRecordBody("value"))

	for _, arg := range []Value{depthListType(MaxValueDepth + 1), depthList(MaxValueDepth + 1)} {
		_, err := InstantiateSchema(r, info, []Value{arg})
		if be, ok := err.(*BoruError); !ok || !IsValueTooDeep(be) {
			t.Errorf("InstantiateSchema over an argument with no canon: %v, want the refusal as it is", err)
		}
	}
	a, err := InstantiateSchema(r, info, []Value{depthListType(3)})
	if err != nil {
		t.Fatalf("InstantiateSchema: %v", err)
	}
	b, err := InstantiateSchema(r, info, []Value{depthListType(3)})
	if err != nil || !ExactEqual(a, b) {
		t.Errorf("the same arguments gave two instantiations: %v", err)
	}

	// In a message the argument is the marker, where there is no error to
	// return.
	if got := canonTypeArg(new(depthWalk), depthListType(MaxValueDepth+1)); got != ValueTooDeepText() {
		t.Errorf("canonTypeArg past the bound = %.60q, want the marker", got)
	}
	if got := canonTypeArg(new(depthWalk), NewTypeLiteral(TInteger)); got != "Integer" {
		t.Errorf("canonTypeArg(Integer) = %q", got)
	}
}
