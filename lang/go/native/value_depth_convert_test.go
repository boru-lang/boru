package native

// The conversions between a value and Go data count their depth (NUR535):
// a value to the Go data voxgig struct and the serialisers take, and decoded
// data back to a value. Data read in is as deep as its text — the parser
// takes in a JSON document six megabytes long that nests three million deep
// — and a walk with a Go frame for each level ran the Go stack out, which
// ends the process. Each conversion goes down to core.MaxValueDepth and
// refuses the next level: the strict forms with the `evaluation_limit`
// error, the lenient ones with one marker for the whole value, counted. The
// conversions a host's words share are pure's, and are tested there
// (pure/go/godata_test.go); these are this package's walks, which take them
// as steps.

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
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

// A value to Go data: jsonify's projection and an SDK call's map answer
// for a value at the bound and refuse one a level past it.
func TestValueToGoDepth(t *testing.T) {
	at, past := depthList(core.MaxValueDepth), depthList(core.MaxValueDepth+1)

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

	// The walk stops at the first member past the bound: a member after it
	// is not converted (its level is refused at once), and the refusal is
	// counted once.
	two := NewOrderedMap()
	two.Set("a", depthList(core.MaxValueDepth))
	two.Set("b", NewInteger(1))
	var err error
	if !refusedOnce(func() { _, err = valueToMap(NewMap(two), "test") }) || !core.IsValueTooDeep(err) {
		t.Errorf("valueToMap past the bound, then a member: %v; want one refusal", err)
	}
}

// Decoded data to a value: voxgig struct's data back to a value, and each
// tabnas kind's Convert, answer at the bound and refuse one level past it.
func TestGoToValueDepth(t *testing.T) {
	at, past := depthAny(core.MaxValueDepth), depthAny(core.MaxValueDepth+1)

	if _, err := anyToValue(at); err != nil {
		t.Errorf("anyToValue at the bound: %v", err)
	}
	if _, err := anyToValue(past); !core.IsValueTooDeep(err) {
		t.Errorf("anyToValue one past the bound: %v; want the refusal", err)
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
