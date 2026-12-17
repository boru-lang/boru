package pure

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	jsonic "github.com/tabnas/jsonic/go"
)

// The conversions between a value and Go data (godata.go), and the headline
// of a decoder's diagnostic. Each conversion counts its depth (NUR535): data
// read in is as deep as its text — the parser takes in a JSON document six
// megabytes long that nests three million deep — and a walk with a Go frame
// for each level ran the Go stack out, which ends the process. A strict
// form answers at core.MaxValueDepth and refuses a level past it, a lenient
// one gives one marker for the whole value, counted once, and an On form
// continues its caller's walk.

// goNest is float64(1) inside levels Go slices: decoded data levels deep.
func goNest(levels int) any {
	var v any = float64(1)
	for i := 0; i < levels; i++ {
		v = []any{v}
	}
	return v
}

// xmlNest is an empty element inside levels elements.
func xmlNest(levels int) core.Value {
	v := core.NewXmlElement("e", core.NewOrderedMap(), nil)
	for i := 0; i < levels; i++ {
		v = core.NewXmlElement("e", core.NewOrderedMap(), []core.Value{v})
	}
	return v
}

// refusedFor reports whether err is the depth refusal naming word.
func refusedFor(err error, word string) bool {
	var be *core.BoruError
	return core.IsValueTooDeep(err) && errors.As(err, &be) && be.Src == word
}

// mapKeys is the keys of the Map v, in its order.
func mapKeys(t *testing.T, v core.Value) []string {
	t.Helper()
	m, err := core.AsMap(v)
	if err != nil || m == nil {
		t.Fatalf("not a map: %s", v.Parent())
	}
	return m.Keys()
}

// ---- a value to Go data ----

// Each kind of value converts to its Go shape: numbers to float64 (a JSON
// number), text to a string, a container to a map or a slice, an instance to
// its fields.
func TestValueToAnyShapes(t *testing.T) {
	fields := core.NewOrderedMap()
	fields.Set("b", core.NewInteger(2))
	fields.Set("a", core.NewString("x"))
	cases := []struct {
		name string
		in   core.Value
		want any
	}{
		{"an Integer is a JSON number", core.NewInteger(7), float64(7)},
		{"a Float is a JSON number, not its print", core.NewFloat(1.5), 1.5},
		{"a String", core.NewString("s"), "s"},
		{"a Boolean", core.NewBoolean(true), true},
		{"an Atom is its name", core.NewAtom("ok"), "ok"},
		{"None is nil", core.NewNone(), nil},
		{"the None type literal holds no data", core.NewTypeLiteral(core.TNone), nil},
		{"a type literal holds no data", core.NewTypeLiteral(core.TMap), nil},
		{"a Map", core.NewMap(fields), map[string]any{"a": "x", "b": float64(2)}},
		{"a List", listOf(core.NewInteger(1), core.NewString("two")), []any{float64(1), "two"}},
		{"a resource instance is its fields", entityInst(), map[string]any{"kind": "api", "spec": "fakespec", "entity": "planet"}},
	}
	for _, c := range cases {
		if got := ValueToAny(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: ValueToAny = %#v; want %#v", c.name, got, c.want)
		}
	}
}

// A value with no Go shape of its own converts to its print: a word, a
// dependent-type Float that declines the concrete accessor, and a typed-map
// carrier whose payload is no OrderedMap (ADR-005: no nil map is read).
func TestValueToAnyPrintsWhatHasNoShape(t *testing.T) {
	for _, v := range []core.Value{
		core.NewWord("mystery"),
		core.NewDepScalar(core.DepGT, core.NewFloat(1.0)),
		core.NewTypedMap(core.NewTypeLiteral(core.TNumber)),
	} {
		got, ok := ValueToAny(v).(string)
		if !ok || got != v.String() {
			t.Errorf("ValueToAny(%s) = %#v; want its print %q", v.Parent(), ValueToAny(v), v.String())
		}
	}
}

// A value to Go data: the strict form answers for a value at the bound and
// refuses one a level past it, naming its caller; the lenient form gives the
// marker for the whole value, the refusal counted once. A value that holds
// itself has no end, and is refused the same way.
func TestValueToGoDepth(t *testing.T) {
	at, past := depthList(core.MaxValueDepth), depthList(core.MaxValueDepth+1)

	if _, ok := ValueToAny(at).([]any); !ok {
		t.Error("ValueToAny at the bound: want the nested slices")
	}
	var got any
	if !refusedOnce(func() { got = ValueToAny(past) }) || got != core.ValueTooDeepText() {
		t.Errorf("ValueToAny one past the bound = %v; want the marker, counted once", got)
	}
	if !refusedOnce(func() { got = ValueToAny(selfMap()) }) || got != core.ValueTooDeepText() {
		t.Errorf("ValueToAny of a map that holds itself = %v; want the marker, counted once", got)
	}

	if _, err := ValueToAnyStrict(at, "test"); err != nil {
		t.Errorf("ValueToAnyStrict at the bound: %v", err)
	}
	if _, err := ValueToAnyStrict(past, "test"); !refusedFor(err, "test") {
		t.Errorf("ValueToAnyStrict one past the bound: %v; want the refusal for test", err)
	}
	// A map's members are a level below it.
	if _, err := ValueToAnyStrict(depthMaps(core.MaxValueDepth), "test"); err != nil {
		t.Errorf("maps nested to the bound: %v", err)
	}
	if _, err := ValueToAnyStrict(depthMaps(core.MaxValueDepth+1), "test"); !refusedFor(err, "test") {
		t.Errorf("maps nested one past the bound: %v; want the refusal", err)
	}
	if _, err := ValueToAnyStrict(selfList(), "test"); !refusedFor(err, "test") {
		t.Errorf("a list that holds itself: %v; want the refusal", err)
	}
}

// ValueToAnyOn converts a value as a step of a walk above this package: from
// a walk k levels down, a value that ends at the bound converts as it does
// alone, and one a level deeper stops the walk — counted once — with nil.
// From then on the walk converts nothing, and counts nothing again.
func TestValueToAnyOnContinuesTheWalk(t *testing.T) {
	const k = 100
	var w core.ValueWalk
	for i := 0; i < k; i++ {
		w.Enter()
	}
	at := depthList(core.MaxValueDepth - k)
	if got, ok := ValueToAnyOn(&w, at).([]any); !ok || len(got) != 1 || w.Over() {
		t.Fatalf("a value that ends at the bound: %T, over %v; want the nested slices", got, w.Over())
	}
	var got any
	if !refusedOnce(func() { got = ValueToAnyOn(&w, depthList(core.MaxValueDepth-k+1)) }) || got != nil || !w.Over() {
		t.Fatalf("a value a level past: %v, over %v; want nil and the walk over, counted once", got, w.Over())
	}
	before := core.ValueDepthRefusals()
	if got := ValueToAnyOn(&w, core.NewString("x")); got != nil || core.ValueDepthRefusals() != before {
		t.Fatalf("a walk that is over converts nothing, and counts nothing again: %v", got)
	}
	var fresh core.ValueWalk
	if got := ValueToAnyOn(&fresh, core.NewString("x")); got != "x" || fresh.Over() {
		t.Fatalf("a scalar converts as it does alone: %v, over %v", got, fresh.Over())
	}
}

// A value with no Go shape of its own converts to its print, and the print
// continues the conversion's count (core.ValueWalk.Text): an XML element in
// a list prints from depth 1, so one whose innermost element sits at the
// bound converts, and one a level deeper is refused, counted once.
func TestValueToGoPrintsOnTheCount(t *testing.T) {
	in := func(levels int) core.Value { return listOf(xmlNest(levels)) }
	out, err := ValueToAnyStrict(in(core.MaxValueDepth-1), "test")
	if err != nil {
		t.Fatalf("an element that ends at the bound: %v", err)
	}
	if l, ok := out.([]any); !ok || len(l) != 1 || !strings.HasPrefix(l[0].(string), "<e>") {
		t.Errorf("an element that ends at the bound converts to its print, got %T", out)
	}
	if !refusedOnce(func() { _, err = ValueToAnyStrict(in(core.MaxValueDepth), "test") }) || !core.IsValueTooDeep(err) {
		t.Errorf("an element a level past: %v; want the refusal, counted once", err)
	}
}

// ---- decoded data to a value ----

// Each shape of decoded data converts to its value: a whole number that
// fits an int64 to an Integer and any other to a Float, a plain map's keys
// sorted and an ordered map's in its own order, a value a semantic action
// built as it is, and an unrecognised shape to its string form.
func TestAnyToValueShapes(t *testing.T) {
	built := core.NewString("built")
	if s, _ := core.AsString(AnyToValue(built)); s != "built" {
		t.Errorf("a value already built passes through, got %q", s)
	}
	if v := AnyToValue(nil); !core.IsNoneShape(v) {
		t.Errorf("nil = %s; want None", v.String())
	}
	if b, err := core.AsBoolean(AnyToValue(true)); err != nil || !b {
		t.Errorf("true = %v, %v", b, err)
	}
	if s, _ := core.AsString(AnyToValue("s")); s != "s" {
		t.Errorf(`"s" = %q`, s)
	}
	for _, n := range []any{float64(42), 42, int64(42)} {
		if i, err := core.AsInteger(AnyToValue(n)); err != nil || i != 42 {
			t.Errorf("%T 42 = %v, %v; want Integer 42", n, i, err)
		}
	}
	// The int64 range: its least value is whole and fits, and 2^63 (the
	// float64 nearest MaxInt64) does not, so it stays a Float, as a
	// fraction and 1e20 do.
	if i, err := core.AsInteger(AnyToValue(float64(math.MinInt64))); err != nil || i != math.MinInt64 {
		t.Errorf("-2^63 = %v, %v; want the Integer", i, err)
	}
	for _, f := range []float64{1.5, 1e20, float64(math.MaxInt64)} {
		if v := AnyToValue(f); !v.Parent().Equal(core.TFloat) {
			t.Errorf("%g = %s; want a Float", f, v.Parent())
		}
	}
	if l, err := core.AsList(AnyToValue([]any{"a", float64(1)})); err != nil || l.Len() != 2 {
		t.Errorf("a slice = %v; want a List of 2", err)
	}
	ordered := &jsonic.OrderedMap{Keys: []string{"z", "a"}, Vals: map[string]any{"z": "last", "a": float64(1)}}
	if keys := mapKeys(t, AnyToValue(ordered)); !reflect.DeepEqual(keys, []string{"z", "a"}) {
		t.Errorf("an ordered map's keys = %v; want its own order", keys)
	}
	plain := map[string]any{"z": "last", "a": float64(1)}
	if keys := mapKeys(t, AnyToValue(plain)); !reflect.DeepEqual(keys, []string{"a", "z"}) {
		t.Errorf("a plain map's keys = %v; want them sorted", keys)
	}
	if s, _ := core.AsString(AnyToValue(float32(1.5))); s != "1.5" {
		t.Errorf("an unrecognised shape = %q; want its string form", s)
	}
}

// Decoded data to a value: the strict converter answers at the bound and
// refuses one level past it, naming its caller; AnyToValue gives the
// marker, counted once. A map's members, in either of the decoders' map
// shapes, are a level below it.
func TestGoToValueDepth(t *testing.T) {
	at, past := goNest(core.MaxValueDepth), goNest(core.MaxValueDepth+1)

	if v := AnyToValue(at); !v.Parent().ConformsTo(core.TList) {
		t.Errorf("AnyToValue at the bound = %s; want the list", v.Parent())
	}
	var v core.Value
	if !refusedOnce(func() { v = AnyToValue(past) }) {
		t.Error("AnyToValue one past the bound: the refusal is counted once")
	}
	if s, _ := core.AsString(v); s != core.ValueTooDeepText() {
		t.Errorf("AnyToValue one past the bound = %q; want the marker", s)
	}

	if _, err := AnyToValueStrict(at, "test"); err != nil {
		t.Errorf("AnyToValueStrict at the bound: %v", err)
	}
	if _, err := AnyToValueStrict(past, "test"); !refusedFor(err, "test") {
		t.Errorf("AnyToValueStrict one past the bound: %v; want the refusal for test", err)
	}
	plain := map[string]any{"k": goNest(core.MaxValueDepth)}
	if _, err := AnyToValueStrict(plain, "test"); !core.IsValueTooDeep(err) {
		t.Errorf("a map whose member is past the bound: %v; want the refusal", err)
	}
	ordered := &jsonic.OrderedMap{Keys: []string{"k"}, Vals: map[string]any{"k": goNest(core.MaxValueDepth)}}
	if _, err := AnyToValueStrict(ordered, "test"); !core.IsValueTooDeep(err) {
		t.Errorf("an ordered map whose member is past the bound: %v; want the refusal", err)
	}
}

// AnyToValueExact converts every shape AnyToValue knows the same way, and
// refuses a Go type it does not know (alone, in a slice or in a map; the
// error names the first one met) rather than give its string form. Data
// past the bound is refused without naming a word, and a value converted
// to Go data and back is the same value.
func TestAnyToValueExact(t *testing.T) {
	known := map[string]any{"b": []any{float64(1), 1.5, "s", true, nil}, "a": int64(2), "c": 3}
	v, err := AnyToValueExact(known)
	if err != nil {
		t.Fatalf("the shapes AnyToValue knows: %v", err)
	}
	if got, want := v.String(), AnyToValue(known).String(); got != want {
		t.Errorf("the shapes AnyToValue knows = %s; want %s", got, want)
	}
	for _, bad := range []any{float32(1.5), []any{"ok", int32(5)}, map[string]any{"k": struct{}{}}} {
		if _, err := AnyToValueExact(bad); err == nil || !strings.Contains(err.Error(), "unsupported Go type") {
			t.Errorf("%#v: %v; want the unknown type refused", bad, err)
		}
	}
	_, err = AnyToValueExact([]any{int32(5), float32(1)})
	if err == nil || !strings.Contains(err.Error(), "int32") || strings.Contains(err.Error(), "float32") {
		t.Errorf("two unknown types: %v; want the first one named", err)
	}
	at, past := goNest(core.MaxValueDepth), goNest(core.MaxValueDepth+1)
	if _, err := AnyToValueExact(at); err != nil {
		t.Errorf("at the bound: %v", err)
	}
	if _, err := AnyToValueExact(past); !refusedFor(err, "") {
		t.Errorf("one past the bound: %v; want the refusal, naming no word", err)
	}
	om := core.NewOrderedMap()
	om.Set("active", core.NewBoolean(true))
	om.Set("age", core.NewInteger(25))
	om.Set("name", core.NewString("Bob"))
	om.Set("tags", core.NewList([]core.Value{core.NewInteger(1), core.NewString("two"), core.NewFloat(1.5)}))
	orig := core.NewMap(om)
	back, err := AnyToValueExact(ValueToAny(orig))
	if err != nil || back.String() != orig.String() {
		t.Errorf("a value to Go data and back = %s, %v; want %s", back.String(), err, orig.String())
	}
}

// AnyToValueOn converts data as a step of a walk above this package, as
// ValueToAnyOn converts a value: data that ends at the bound converts, data
// a level deeper stops the walk — counted once — with the zero Value, and a
// walk that is over converts nothing and counts nothing again.
func TestAnyToValueOnContinuesTheWalk(t *testing.T) {
	const k = 100
	var w core.ValueWalk
	for i := 0; i < k; i++ {
		w.Enter()
	}
	if v := AnyToValueOn(&w, goNest(core.MaxValueDepth-k)); !v.Parent().ConformsTo(core.TList) || w.Over() {
		t.Fatalf("data that ends at the bound: over %v; want the list", w.Over())
	}
	var v core.Value
	if !refusedOnce(func() { v = AnyToValueOn(&w, goNest(core.MaxValueDepth-k+1)) }) || v.Parent() != nil || !w.Over() {
		t.Fatalf("data a level past: over %v; want the zero Value and the walk over, counted once", w.Over())
	}
	if err := w.Refused("test"); !refusedFor(err, "test") {
		t.Fatalf("the walk's refusal: %v", err)
	}
	before := core.ValueDepthRefusals()
	if v := AnyToValueOn(&w, "x"); v.Parent() != nil || core.ValueDepthRefusals() != before {
		t.Fatalf("a walk that is over converts nothing, and counts nothing again: %s", v.Parent())
	}
	var fresh core.ValueWalk
	if s, _ := core.AsString(AnyToValueOn(&fresh, "x")); s != "x" || fresh.Over() {
		t.Fatalf("a scalar converts as it does alone: %q, over %v", s, fresh.Over())
	}
}

// ---- the jsonic parser's output to a value ----

// What the parser gives converts in data context: text to strings, a
// number the parser kept with its spelling to that spelling's type, and the
// parser's wrappers to what they wrap. A shape the parser does not give is
// an error, wherever it sits.
func TestJsonicToValueShapes(t *testing.T) {
	doc, err := parser.SafeParseData("[42.0, 42]")
	if err != nil {
		t.Fatal(err)
	}
	v, err := JsonicToValue(doc)
	if err != nil {
		t.Fatal(err)
	}
	elems, _ := core.AsList(v)
	if elems.Len() != 2 || !elems.Elems()[0].Parent().Equal(core.TFloat) || !elems.Elems()[1].Parent().Equal(core.TInteger) {
		t.Errorf("[42.0, 42] = %s; want a Float, then an Integer", v.String())
	}

	if v, err := JsonicToValue(nil); err != nil || !core.IsNoneShape(v) {
		t.Errorf("nil = %s, %v; want None", v.String(), err)
	}
	if v, err := JsonicToValue(true); err != nil {
		t.Error(err)
	} else if b, _ := core.AsBoolean(v); !b {
		t.Error("true: want true")
	}
	if v, err := JsonicToValue(float64(42)); err != nil {
		t.Error(err)
	} else if i, _ := core.AsInteger(v); i != 42 {
		t.Errorf("a whole float64 = %s; want the Integer 42", v.String())
	}
	for _, f := range []float64{3.14, math.Inf(1), math.NaN()} {
		if v, err := JsonicToValue(f); err != nil || !v.Parent().Equal(core.TFloat) {
			t.Errorf("%g = %v, %v; want a Float", f, v.Parent(), err)
		}
	}
	if v, err := JsonicToValue("hello"); err != nil {
		t.Error(err)
	} else if s, _ := core.AsString(v); s != "hello" {
		t.Errorf(`"hello" = %q`, s)
	}
	if v, err := JsonicToValue([]any{"hello", float64(1)}); err != nil {
		t.Error(err)
	} else if l, _ := core.AsList(v); l.Len() != 2 {
		t.Errorf("a list = %s; want 2 elements", v.String())
	}
	ordered := &jsonic.OrderedMap{Keys: []string{"z", "a"}, Vals: map[string]any{"z": "last", "a": float64(1)}}
	if v, err := JsonicToValue(ordered); err != nil {
		t.Error(err)
	} else if keys := mapKeys(t, v); !reflect.DeepEqual(keys, []string{"z", "a"}) {
		t.Errorf("an ordered map's keys = %v; want the source order", keys)
	}
	if v, err := JsonicToValue(map[string]any{"z": "last", "a": float64(1)}); err != nil {
		t.Error(err)
	} else if keys := mapKeys(t, v); !reflect.DeepEqual(keys, []string{"a", "z"}) {
		t.Errorf("a plain map's keys = %v; want them sorted", keys)
	}
	if v, err := JsonicToValue(jsonic.Text{Str: "hi", Quote: `"`}); err != nil {
		t.Error(err)
	} else if s, _ := core.AsString(v); s != "hi" {
		t.Errorf("a Text = %q; want its string", s)
	}
	if v, err := JsonicToValue(jsonic.ListRef{Val: []any{"a"}}); err != nil {
		t.Error(err)
	} else if l, _ := core.AsList(v); l.Len() != 1 {
		t.Errorf("a ListRef = %s; want its list", v.String())
	}
	if v, err := JsonicToValue(jsonic.MapRef{Val: map[string]any{"k": "v"}}); err != nil {
		t.Error(err)
	} else if keys := mapKeys(t, v); len(keys) != 1 {
		t.Errorf("a MapRef = %s; want its map", v.String())
	}

	for _, bad := range []any{
		struct{}{},
		[]any{make(chan int)},
		map[string]any{"x": make(chan int)},
		&jsonic.OrderedMap{Keys: []string{"x"}, Vals: map[string]any{"x": make(chan int)}},
	} {
		if _, err := JsonicToValue(bad); err == nil || !strings.Contains(err.Error(), "unsupported jsonic type") {
			t.Errorf("%T: %v; want the unsupported-type error", bad, err)
		}
	}
}

// The jsonic decoder behind read's json and jsonic formats and
// StructUtil.parse: what a list or a map holds is a level below it, and the
// parser's ListRef / MapRef wrappers around one are not a level. The
// refusal names read.
func TestJsonicDecodeDepth(t *testing.T) {
	at, past := goNest(core.MaxValueDepth), goNest(core.MaxValueDepth+1)
	if _, err := JsonicToValue(at); err != nil {
		t.Errorf("JsonicToValue at the bound: %v", err)
	}
	if _, err := JsonicToValue(past); !refusedFor(err, "read") {
		t.Errorf("JsonicToValue one past the bound: %v; want the refusal for read", err)
	}
	ordered := &jsonic.OrderedMap{Keys: []string{"k"}, Vals: map[string]any{"k": goNest(core.MaxValueDepth)}}
	if _, err := JsonicToValue(ordered); !core.IsValueTooDeep(err) {
		t.Errorf("an ordered map whose member is past the bound: %v; want the refusal", err)
	}
	if _, err := JsonicToValue(map[string]any{"k": goNest(core.MaxValueDepth)}); !core.IsValueTooDeep(err) {
		t.Errorf("a map whose member is past the bound: %v; want the refusal", err)
	}
	// The wrappers around a list and a map at the bound.
	if _, err := JsonicToValue(jsonic.ListRef{Val: []any{goNest(core.MaxValueDepth - 1)}}); err != nil {
		t.Errorf("a wrapped list at the bound: %v", err)
	}
	if _, err := JsonicToValue(jsonic.MapRef{Val: map[string]any{"k": goNest(core.MaxValueDepth)}}); !core.IsValueTooDeep(err) {
		t.Errorf("a wrapped map whose member is past the bound: %v; want the refusal", err)
	}
}

// ---- a decoder's diagnostic ----

// FirstCleanLine keeps a diagnostic's first line, trimmed, with each SGR
// colour escape taken out; an escape that is not a complete SGR sequence is
// text, and stays.
func TestFirstCleanLine(t *testing.T) {
	const esc = "\x1b"
	cases := []struct{ in, want string }{
		{"plain", "plain"},
		{"", ""},
		{"  padded  \nsecond line", "padded"},
		{esc + "[31merror" + esc + "[0m: bad\n" + esc + "[2mmore" + esc + "[0m", "error: bad"},
		{esc + "[1;31;48mbold" + esc + "[m end", "bold end"},
		{"keep " + esc + "x and " + esc + "[12x", "keep " + esc + "x and " + esc + "[12x"},
		{esc + "[" + esc + "[31mred", esc + "[red"},
		{"ends with " + esc, "ends with " + esc},
		{"ends with " + esc + "[", "ends with " + esc + "["},
		{"ends with " + esc + "[31", "ends with " + esc + "[31"},
	}
	for _, c := range cases {
		if got := FirstCleanLine(c.in); got != c.want {
			t.Errorf("FirstCleanLine(%q) = %q; want %q", c.in, got, c.want)
		}
	}
}

// The scan keeps a string with no escape as it is, without a copy.
func TestStripSGRKeepsPlainText(t *testing.T) {
	s := strings.Repeat("text ", 8)
	if got := stripSGR(s); got != s {
		t.Fatalf("stripSGR changed plain text: %q", got)
	}
	if n := testing.AllocsPerRun(10, func() { _ = stripSGR(s) }); n != 0 {
		t.Errorf("stripSGR of plain text allocates %v times; want none", n)
	}
}
