package native

// The conversions between a value and Go data count their depth (NUR535):
// a value to the Go data voxgig struct and the serialisers take, and decoded
// data back to a value. Data read in is as deep as its text — the parser
// takes in a JSON document six megabytes long that nests three million deep
// — and a walk with a Go frame for each level ran the Go stack out, which
// ends the process. Each conversion goes down to core.MaxValueDepth and
// refuses the next level: the strict forms with the `evaluation_limit`
// error, the lenient ones with one marker for the whole value, counted.

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	jsonic "github.com/tabnas/jsonic/go"
)

// depthAny is float64(1) inside levels Go slices: decoded data levels deep.
func depthAny(levels int) any {
	var v any = float64(1)
	for i := 0; i < levels; i++ {
		v = []any{v}
	}
	return v
}

// depthMapOf is the map {k: v}.
func depthMapOf(v Value) Value {
	m := NewOrderedMap()
	m.Set("k", v)
	return NewMap(m)
}

// depthJSONText is the JSON text of 1 inside levels arrays.
func depthJSONText(levels int) string {
	return strings.Repeat("[", levels) + "1" + strings.Repeat("]", levels)
}

// depthXMLElement is an empty element inside levels elements.
func depthXMLElement(levels int) Value {
	v := NewXmlElement("e", NewOrderedMap(), nil)
	for i := 0; i < levels; i++ {
		v = NewXmlElement("e", NewOrderedMap(), []Value{v})
	}
	return v
}

// refusedOnce runs f and reports whether the process counted exactly one
// refusal while it ran.
func refusedOnce(f func()) bool {
	before := core.ValueDepthRefusals()
	f()
	return core.ValueDepthRefusals()-before == 1
}

// A value to Go data: the strict forms answer for a value at the bound and
// refuse one a level past it; the lenient form gives the marker for the
// whole value, the refusal counted once.
func TestValueToGoDepth(t *testing.T) {
	at, past := depthList(core.MaxValueDepth), depthList(core.MaxValueDepth+1)

	if _, ok := ValueToAny(at).([]any); !ok {
		t.Error("ValueToAny at the bound: want the nested slices")
	}
	var got any
	if !refusedOnce(func() { got = ValueToAny(past) }) || got != core.ValueTooDeepText() {
		t.Errorf("ValueToAny one past the bound = %v; want the marker, counted once", got)
	}

	if _, err := ValueToAnyStrict(at, "test"); err != nil {
		t.Errorf("ValueToAnyStrict at the bound: %v", err)
	}
	if _, err := ValueToAnyStrict(past, "test"); !core.IsValueTooDeep(err) {
		t.Errorf("ValueToAnyStrict one past the bound: %v; want the refusal", err)
	}

	if _, err := valueToAnySer(at); err != nil {
		t.Errorf("valueToAnySer at the bound: %v", err)
	}
	if _, err := valueToAnySer(past); !core.IsValueTooDeep(err) {
		t.Errorf("valueToAnySer one past the bound: %v; want the refusal", err)
	}

	// A map's members are a level below it.
	if m, err := valueToMap(depthMapOf(depthList(core.MaxValueDepth-1)), "test"); err != nil || len(m) != 1 {
		t.Errorf("valueToMap at the bound = %v, %v", m, err)
	}
	if _, err := valueToMap(depthMapOf(depthList(core.MaxValueDepth)), "test"); !core.IsValueTooDeep(err) {
		t.Errorf("valueToMap one past the bound: %v; want the refusal", err)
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
	if got := ValueToAnyOn(&w, NewString("x")); got != nil || core.ValueDepthRefusals() != before {
		t.Fatalf("a walk that is over converts nothing, and counts nothing again: %v", got)
	}
	var fresh core.ValueWalk
	if got := ValueToAnyOn(&fresh, NewString("x")); got != "x" || fresh.Over() {
		t.Fatalf("a scalar converts as it does alone: %v, over %v", got, fresh.Over())
	}
}

// A value with no Go shape of its own converts to its print, and the print
// continues the conversion's count (core.ValueWalk.Text): an XML element in
// a list prints from depth 1, so one whose innermost element sits at the
// bound converts, and one a level deeper is refused, counted once.
func TestValueToGoPrintsOnTheCount(t *testing.T) {
	in := func(levels int) Value { return NewList([]Value{depthXMLElement(levels)}) }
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

// Decoded data to a value: the strict converters answer at the bound and
// refuse one level past it; AnyToValue gives the marker, counted once.
func TestGoToValueDepth(t *testing.T) {
	at, past := depthAny(core.MaxValueDepth), depthAny(core.MaxValueDepth+1)

	if _, err := anyToValue(at); err != nil {
		t.Errorf("anyToValue at the bound: %v", err)
	}
	if _, err := anyToValue(past); !core.IsValueTooDeep(err) {
		t.Errorf("anyToValue one past the bound: %v; want the refusal", err)
	}

	if v := AnyToValue(at); !v.Parent().ConformsTo(TList) {
		t.Errorf("AnyToValue at the bound = %s; want the list", v.Parent())
	}
	var v Value
	if !refusedOnce(func() { v = AnyToValue(past) }) {
		t.Error("AnyToValue one past the bound: the refusal is counted once")
	}
	if s, _ := AsString(v); s != core.ValueTooDeepText() {
		t.Errorf("AnyToValue one past the bound = %q; want the marker", s)
	}

	if _, err := AnyToValueStrict(at, "test"); err != nil {
		t.Errorf("AnyToValueStrict at the bound: %v", err)
	}
	if _, err := AnyToValueStrict(past, "test"); !core.IsValueTooDeep(err) {
		t.Errorf("AnyToValueStrict one past the bound: %v; want the refusal", err)
	}
	if _, err := tabnasAnyToValue(past); !core.IsValueTooDeep(err) {
		t.Errorf("tabnasAnyToValue one past the bound: %v; want the refusal", err)
	}

	// A map's members, in either of the decoders' map shapes, are a level
	// below it.
	plain := map[string]any{"k": depthAny(core.MaxValueDepth)}
	if _, err := AnyToValueStrict(plain, "test"); !core.IsValueTooDeep(err) {
		t.Errorf("a map whose member is past the bound: %v; want the refusal", err)
	}
	ordered := &jsonic.OrderedMap{Keys: []string{"k"}, Vals: map[string]any{"k": depthAny(core.MaxValueDepth)}}
	if _, err := AnyToValueStrict(ordered, "test"); !core.IsValueTooDeep(err) {
		t.Errorf("an ordered map whose member is past the bound: %v; want the refusal", err)
	}

	// Each tabnas kind's Convert refuses for its kind.
	for _, name := range []string{"json", "xml"} {
		convert := tabnasConverter(name)
		if _, err := convert(at); err != nil {
			t.Errorf("%s Convert at the bound: %v", name, err)
		}
		if _, err := convert(past); !core.IsValueTooDeep(err) {
			t.Errorf("%s Convert one past the bound: %v; want the refusal", name, err)
		}
	}
}

// The XML decoder's element tree: a child element is a level below its
// parent.
func TestXMLDecodeDepth(t *testing.T) {
	element := func(levels int) any {
		var v any = map[string]any{"name": "e"}
		for i := 0; i < levels; i++ {
			v = map[string]any{"name": "e", "children": []any{"text", v}}
		}
		return v
	}
	if v, err := tabnasXmlToValue(element(core.MaxValueDepth)); err != nil || !v.Parent().ConformsTo(TXml) {
		t.Errorf("an element tree at the bound = %v; want the element", err)
	}
	var err error
	if !refusedOnce(func() { _, err = tabnasXmlToValue(element(core.MaxValueDepth + 1)) }) || !core.IsValueTooDeep(err) {
		t.Errorf("an element tree one past the bound: %v; want the refusal, counted once", err)
	}
	if _, err := tabnasConverter("xml")(element(core.MaxValueDepth + 1)); !core.IsValueTooDeep(err) {
		t.Errorf("the xml kind's Convert one past the bound: %v; want the refusal", err)
	}
}

// The jsonic decoder behind read's json and jsonic formats and
// StructUtil.parse: what a list or a map holds is a level below it, and the
// parser's ListRef / MapRef wrappers around one are not a level.
func TestJsonicDecodeDepth(t *testing.T) {
	at, past := depthAny(core.MaxValueDepth), depthAny(core.MaxValueDepth+1)
	if _, err := jsonicToValue(at); err != nil {
		t.Errorf("jsonicToValue at the bound: %v", err)
	}
	if _, err := jsonicToValue(past); !core.IsValueTooDeep(err) {
		t.Errorf("jsonicToValue one past the bound: %v; want the refusal", err)
	}
	ordered := &jsonic.OrderedMap{Keys: []string{"k"}, Vals: map[string]any{"k": depthAny(core.MaxValueDepth)}}
	if _, err := jsonicToValue(ordered); !core.IsValueTooDeep(err) {
		t.Errorf("an ordered map whose member is past the bound: %v; want the refusal", err)
	}
	if _, err := jsonicToValue(map[string]any{"k": depthAny(core.MaxValueDepth)}); !core.IsValueTooDeep(err) {
		t.Errorf("a map whose member is past the bound: %v; want the refusal", err)
	}
	// The wrappers around a list and a map at the bound.
	if _, err := jsonicToValue(jsonic.ListRef{Val: []any{depthAny(core.MaxValueDepth - 1)}}); err != nil {
		t.Errorf("a wrapped list at the bound: %v", err)
	}
	if _, err := jsonicToValue(jsonic.MapRef{Val: map[string]any{"k": depthAny(core.MaxValueDepth)}}); !core.IsValueTooDeep(err) {
		t.Errorf("a wrapped map whose member is past the bound: %v; want the refusal", err)
	}
}

// Options to the decoders: the kind's answer depends on them, so options
// nested past the bound are refused, not dropped.
func TestDecoderOptionsDepth(t *testing.T) {
	at := depthMapOf(depthList(core.MaxValueDepth - 1))
	past := depthMapOf(depthList(core.MaxValueDepth))
	if m, err := OptsToMap(at, "parse"); err != nil || len(m) != 1 {
		t.Errorf("OptsToMap at the bound = %v, %v", m, err)
	}
	if _, err := OptsToMap(past, "parse"); !core.IsValueTooDeep(err) {
		t.Errorf("OptsToMap one past the bound: %v; want the refusal", err)
	}
	if m, err := fileParserOpts(at); err != nil || len(m) != 1 {
		t.Errorf("read's parser options at the bound = %v, %v", m, err)
	}
	if _, err := fileParserOpts(past); !core.IsValueTooDeep(err) {
		t.Errorf("read's parser options one past the bound: %v; want the refusal", err)
	}
	// Options that are not a concrete map hold no parser options, and are
	// not converted.
	if m, err := fileParserOpts(NewTypeLiteral(TMap)); m != nil || err != nil {
		t.Errorf("read's parser options from the Map type = %v, %v; want none", m, err)
	}
}

// The tabnas formats behind read: a document nested past the bound is
// refused by the kind's Convert, and DecodeOpts hands the refusal up.
func TestTabnasFormatDepth(t *testing.T) {
	for _, k := range TabnasKinds() {
		if k.Name != "json" {
			continue
		}
		f := &TabnasFormat{Kind: k}
		if _, err := f.DecodeOpts(depthJSONText(core.MaxValueDepth), nil); err != nil {
			t.Errorf("json at the bound: %v", err)
		}
		if _, err := f.DecodeOpts(depthJSONText(core.MaxValueDepth+1), nil); !core.IsValueTooDeep(err) {
			t.Errorf("json one past the bound: %v; want the refusal", err)
		}
		return
	}
	t.Fatal("no json kind")
}
