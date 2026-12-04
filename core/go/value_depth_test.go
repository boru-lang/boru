package core

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// The values NUR535 is about: one that holds itself, and one nested past
// MaxValueDepth. Before the walks counted their depth, handing any of them
// to a renderer, a comparison or a copier ended the process — a Go stack
// overflow, which no recover() catches — so a test of one could only be run
// in a process of its own. Each walk now stops at the bound, and these are
// ordinary tests.

// depthSelfMap is `def m (flex {a:1})  m set 'self' m`.
func depthSelfMap() Value {
	m := NewOrderedMap()
	v := NewFlexMap(m)
	m.Set("a", NewInteger(1))
	m.Set("self", v)
	return v
}

// depthSelfMapTwice holds itself under two keys: a walk that carried on
// past the limit, one marker per refused value, would take 2^MaxValueDepth
// steps over it. A walk that stops whole takes MaxValueDepth.
func depthSelfMapTwice() Value {
	m := NewOrderedMap()
	v := NewFlexMap(m)
	m.Set("a", v)
	m.Set("b", v)
	return v
}

// depthSelfList is `def l (flex [1])  l push l`.
func depthSelfList() Value {
	v := NewFlexList(nil)
	fd, _ := AsFlexList(v)
	fd.Elems = append(fd.Elems, NewInteger(1), v)
	return v
}

// depthMapListCycle is a flex map that holds a flex list that holds the map.
func depthMapListCycle() Value {
	m := NewOrderedMap()
	mv := NewFlexMap(m)
	lv := NewFlexList(nil)
	fd, _ := AsFlexList(lv)
	fd.Elems = append(fd.Elems, mv)
	m.Set("l", lv)
	return mv
}

// depthSelfXml is a flex element that is its own child.
func depthSelfXml() Value {
	v := NewFlexXml("a", nil, nil)
	fd, _ := AsFlexXml(v)
	fd.Cren = append(fd.Cren, NewString("t"), v)
	return v
}

// depthXmlTextCycle is a flex element whose text child is a list that holds
// itself: the element's text is rendered, and compared, through the list.
func depthXmlTextCycle() Value {
	v := NewFlexXml("a", nil, nil)
	fd, _ := AsFlexXml(v)
	fd.Cren = append(fd.Cren, depthSelfList())
	return v
}

// depthStoreCycle is a flex map that holds a store that holds the map: the
// store has no spelling of its own and prints as its Go payload does.
func depthStoreCycle() Value {
	m := NewOrderedMap()
	mv := NewFlexMap(m)
	st := NewStore(nil)
	si := st.Data().(*StoreInstanceInfo)
	si.Data["m"] = mv
	m.Set("s", st)
	return mv
}

// depthTableCycle is a flex list that holds a table whose row holds the list.
func depthTableCycle() Value {
	lv := NewFlexList(nil)
	fd, _ := AsFlexList(lv)
	row := NewOrderedMap()
	row.Set("a", lv)
	fields := NewOrderedMap()
	fields.Set("a", NewTypeLiteral(TAny))
	fd.Elems = append(fd.Elems, NewValueRaw(TList, TableData{Record: RecordTypeInfo{Fields: fields}, Rows: []Value{NewMap(row)}}))
	return lv
}

// depthInstanceCycle is a flex map that holds a class instance whose field
// holds the map.
func depthInstanceCycle() Value {
	m := NewOrderedMap()
	mv := NewFlexMap(m)
	fields := NewOrderedMap()
	fields.Set("m", mv)
	ct := &ClassTypeInfo{Name: "Ideal/DepthP", Fields: NewOrderedMap()}
	m.Set("i", NewClassInstance(TClass, ClassInstanceInfo{TypeRef: ct, Fields: fields}))
	return mv
}

// depthHostBody is a host's own payload: the kernel does not read it, and
// prints it as Go's fmt would.
type depthHostBody struct{ Items []Value }

// depthHostCycle is a flex list that holds a host value whose body holds
// the list.
func depthHostCycle() Value {
	lv := NewFlexList(nil)
	fd, _ := AsFlexList(lv)
	fd.Elems = append(fd.Elems, NewValueRaw(TIdeal, ExtensionPayload{Body: depthHostBody{Items: []Value{lv}}}))
	return lv
}

// depthFnCycle is a flex list that holds a function whose body holds the
// list.
func depthFnCycle() Value {
	lv := NewFlexList(nil)
	fd, _ := AsFlexList(lv)
	fn := NewValueRaw(TFunction, &FnDefInfo{Name: "f", Signatures: []Signature{{Impl: Boru([]Value{lv})}}})
	fd.Elems = append(fd.Elems, fn)
	return lv
}

// depthNest wraps inner in levels containers, each made by wrap.
func depthNest(levels int, inner Value, wrap func(Value) Value) Value {
	v := inner
	for i := 0; i < levels; i++ {
		v = wrap(v)
	}
	return v
}

// depthList is the integer 1 inside levels lists: the integer sits at depth
// levels, counted from the outermost list at depth 0.
func depthList(levels int) Value {
	return depthNest(levels, NewInteger(1), func(v Value) Value { return NewList([]Value{v}) })
}

// depthMap is the integer 1 inside levels maps.
func depthMap(levels int) Value {
	return depthNest(levels, NewInteger(1), func(v Value) Value {
		m := NewOrderedMap()
		m.Set("k", v)
		return NewMap(m)
	})
}

// depthFlexList is the integer 1 inside levels flex lists.
func depthFlexList(levels int) Value {
	return depthNest(levels, NewInteger(1), func(v Value) Value { return NewFlexList([]Value{v}) })
}

// depthXml is an empty element inside levels elements. (An element's text
// is read where the element is — a String child is not a level of its own —
// so the count is of elements.)
func depthXml(levels int) Value {
	return depthNest(levels, NewXmlElement("e", nil, nil), func(v Value) Value { return NewXmlElement("e", nil, []Value{v}) })
}

// depthListType is `[:[:[: … Integer]]]`, levels deep: a type, with no
// elements to read.
func depthListType(levels int) Value {
	return depthNest(levels, NewTypeLiteral(TInteger), NewTypedList)
}

// depthShape is one value the walks are held to, made afresh at each call
// so that two of one shape are alike and distinct.
type depthShape struct {
	name string
	make func() Value
}

// depthCycles are the values that hold themselves.
var depthCycles = []depthShape{
	{"self-map", depthSelfMap},
	{"self-map-twice", depthSelfMapTwice},
	{"self-list", depthSelfList},
	{"map-list-cycle", depthMapListCycle},
	{"self-xml", depthSelfXml},
	{"xml-text-cycle", depthXmlTextCycle},
	{"store-cycle", depthStoreCycle},
	{"table-cycle", depthTableCycle},
	{"instance-cycle", depthInstanceCycle},
	{"host-cycle", depthHostCycle},
}

// depthOverDeep are the values that end, one level past the bound.
var depthOverDeep = []depthShape{
	{"list", func() Value { return depthList(MaxValueDepth + 1) }},
	{"map", func() Value { return depthMap(MaxValueDepth + 1) }},
	{"flex-list", func() Value { return depthFlexList(MaxValueDepth + 1) }},
	{"xml", func() Value { return depthXml(MaxValueDepth + 1) }},
}

// depthAtBound are the same values at the bound: the deepest that walk.
var depthAtBound = []depthShape{
	{"list", func() Value { return depthList(MaxValueDepth) }},
	{"map", func() Value { return depthMap(MaxValueDepth) }},
	{"flex-list", func() Value { return depthFlexList(MaxValueDepth) }},
	{"xml", func() Value { return depthXml(MaxValueDepth) }},
}

// depthRefused runs call and reports whether a walk stopped at the limit
// during it (the process-wide count moved). The tests of this file do not
// run in parallel, so the count is theirs.
func depthRefused(call func()) bool {
	before := ValueDepthRefusals()
	call()
	return ValueDepthRefusals() != before
}

// depthRenderer is a renderer in its two forms: the one with no error to
// return, and the one that returns it.
type depthRenderer struct {
	name    string
	lenient func(Value) string
	strict  func(Value) (string, error)
}

var depthRenderers = []depthRenderer{
	{"String", func(v Value) string { return v.String() }, StringStrict},
	{"CanonValue", CanonValue, CanonValueStrict},
	{"Canon", func(v Value) string { return Canon([]Value{v}) },
		func(v Value) (string, error) { return CanonStrict([]Value{v}) }},
	{"FormatForPrint", FormatForPrint, FormatForPrintStrict},
	{"FormatValueJSON", FormatValueJSON, FormatValueJSONStrict},
	{"ValToString", ValToString, ValToStringStrict},
}

// Every renderer over every value that does not end, or ends past the
// bound: the form with no error gives the one marker for the whole value,
// and the form with an error gives the `evaluation_limit` error. Neither
// ends the process, which is what each did before the walks counted.
func TestValueTooDeepIsRefusedByEveryRenderer(t *testing.T) {
	for _, shape := range append(append([]depthShape{}, depthCycles...), depthOverDeep...) {
		for _, rd := range depthRenderers {
			t.Run(shape.name+"/"+rd.name, func(t *testing.T) {
				v := shape.make()
				var got string
				if !depthRefused(func() { got = rd.lenient(v) }) {
					t.Fatalf("%s: no walk stopped at the limit; got %.80q", rd.name, got)
				}
				if got != ValueTooDeepText() {
					t.Errorf("%s = %.80q…, want the marker alone", rd.name, got)
				}
				s, err := rd.strict(v)
				if !IsValueTooDeep(err) {
					t.Errorf("%s (strict) error = %v, want the evaluation_limit refusal", rd.name, err)
				}
				if s != "" {
					t.Errorf("%s (strict) = %.80q beside its error, want nothing", rd.name, s)
				}
			})
		}
	}
}

// The bound is a count of levels, and it is exact: a value at the bound is
// rendered whole by every renderer — the marker nowhere in it, no walk
// stopped — and the same value one level deeper is refused (above).
func TestValueAtTheBoundIsRendered(t *testing.T) {
	for _, shape := range depthAtBound {
		for _, rd := range depthRenderers {
			t.Run(shape.name+"/"+rd.name, func(t *testing.T) {
				v := shape.make()
				var got string
				if depthRefused(func() { got = rd.lenient(v) }) {
					t.Fatalf("%s: a walk stopped at the limit on a value at the bound", rd.name)
				}
				if strings.Contains(got, ValueTooDeepText()) || got == "" {
					t.Errorf("%s = %.80q…, want the value rendered", rd.name, got)
				}
				s, err := rd.strict(v)
				if err != nil || s != got {
					t.Errorf("%s (strict) differs from the lenient form: err %v", rd.name, err)
				}
			})
		}
	}
}

// fmt reaches a Value's String through any Go value that holds one: the
// marker is what it prints, and the rest of the output is fmt's.
func TestValueTooDeepThroughFmt(t *testing.T) {
	got := fmt.Sprintf("%v", []Value{depthSelfMap(), NewInteger(2)})
	if want := "[" + ValueTooDeepText() + " 2]"; got != want {
		t.Errorf("fmt of a slice = %q, want %q", got, want)
	}
}

// A walk that stops, stops whole: over a value that holds itself under two
// keys it returns after MaxValueDepth levels. One marker per refused value
// would be 2^MaxValueDepth steps — this test would not end.
func TestValueTooDeepStopsWhole(t *testing.T) {
	v, w := depthSelfMapTwice(), depthSelfMapTwice()
	if got := v.String(); got != ValueTooDeepText() {
		t.Errorf("String = %.60q, want the marker", got)
	}
	if got := CanonValue(v); got != ValueTooDeepText() {
		t.Errorf("CanonValue = %.60q, want the marker", got)
	}
	if DeepEqual(v, w) {
		t.Error("DeepEqual of two values that do not end = true")
	}
	if _, err := CompareValues(v, w); !IsValueTooDeep(err) {
		t.Errorf("CompareValues error = %v, want the refusal", err)
	}
	if _, err := FlexDeepCopy(v); !IsValueTooDeep(err) {
		t.Errorf("FlexDeepCopy error = %v, want the refusal", err)
	}
	if _, err := NodeDeepCopy(v); !IsValueTooDeep(err) {
		t.Errorf("NodeDeepCopy error = %v, want the refusal", err)
	}
}

// ValueTooDeep is the refusal as an error: the code of every limit a run
// meets, the word that was walking, and a hint. IsValueTooDeep knows it
// through a wrap and from no other error.
func TestValueTooDeepError(t *testing.T) {
	err := ValueTooDeep("print")
	if err.Code != "evaluation_limit" || err.Src != "print" || err.Hint == "" {
		t.Errorf("ValueTooDeep = %+v", err)
	}
	if !strings.Contains(err.Detail, fmt.Sprint(MaxValueDepth)) {
		t.Errorf("detail %q does not name the bound", err.Detail)
	}
	if !IsValueTooDeep(err) {
		t.Error("IsValueTooDeep(ValueTooDeep) = false")
	}
	if !IsValueTooDeep(fmt.Errorf("computed key [k]: %w", err)) {
		t.Error("IsValueTooDeep does not see the refusal through a wrap")
	}
	for _, other := range []error{
		nil,
		errors.New("evaluation_limit"),
		&BoruError{Code: "evaluation_limit", Detail: "evaluation nested deeper than the limit"},
		&BoruError{Code: "type_error", Detail: err.Detail},
	} {
		if IsValueTooDeep(other) {
			t.Errorf("IsValueTooDeep(%v) = true", other)
		}
	}
	if !strings.Contains(ValueTooDeepText(), fmt.Sprint(MaxValueDepth)) {
		t.Errorf("marker %q does not name the bound", ValueTooDeepText())
	}
}

// The count itself: a walk may go MaxValueDepth levels down, the next enter
// fails and ends it, and every enter after that fails without counting
// again.
func TestDepthWalkCount(t *testing.T) {
	var w depthWalk
	if w.refused("w") != nil {
		t.Error("a fresh walk is refused")
	}
	if depthRefused(func() {
		for i := 0; i < MaxValueDepth; i++ {
			if !w.enter() {
				t.Fatalf("enter %d failed inside the bound", i+1)
			}
		}
	}) {
		t.Error("a walk to the bound was counted as a refusal")
	}
	before := ValueDepthRefusals()
	if w.enter() {
		t.Fatal("enter past the bound succeeded")
	}
	for i := 0; i < 2; i++ {
		if w.enter() {
			t.Errorf("enter %d after the refusal succeeded on a walk that is over", i+1)
		}
	}
	if got := ValueDepthRefusals() - before; got != 1 {
		t.Errorf("one walk counted %d refusals, want 1", got)
	}
	if err := w.refused("w"); !IsValueTooDeep(err) {
		t.Errorf("refused = %v, want the refusal", err)
	}

	// leave gives a level back: a walk that came up may go down again.
	var u depthWalk
	for i := 0; i < 3*MaxValueDepth; i++ {
		if !u.enter() {
			t.Fatalf("enter/leave %d failed", i)
		}
		u.leave()
	}

	// stop ends a walk on a refusal another walk counted.
	var s depthWalk
	if depthRefused(s.stop) {
		t.Error("stop counted a refusal of its own")
	}
	if s.enter() || s.refused("") == nil {
		t.Error("a stopped walk goes on")
	}
}
