package native

// The words whose answer is a conversion between a value and Go data raise
// the conversion's refusal for an argument nested past core.MaxValueDepth
// (NUR535): every StructUtil word, jsonify, read, parse and reify, and the
// SDK words, which send what they convert. Before the count, a value
// nested deep enough — or a flex container written into itself — ran the
// Go stack out and ended the process; and the lenient conversion would
// have handed voxgig struct the marker text in the value's place, an
// answer made up at the limit.

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Each StructUtil word answers for an argument at the bound and refuses
// one a level past it, in each position it converts.
func TestStructWordsConvertDepth(t *testing.T) {
	r := seam5Reg(t)
	at, past := depthList(core.MaxValueDepth), depthList(core.MaxValueDepth+1)
	small := depthMapOf(NewInteger(1))
	res, err := seam5Run(r, `[x:Any] => [true]`)
	if err != nil || len(res) == 0 {
		t.Fatalf("callback: %v / %v", res, err)
	}
	cb := res[len(res)-1]

	words := []struct {
		name string
		run  func(deep Value) ([]Value, error)
	}{
		{"pad", func(d Value) ([]Value, error) { return padDefaultHandler([]Value{d}, nil, nil, r) }},
		{"pad width", func(d Value) ([]Value, error) { return padWidthHandler([]Value{NewInteger(2), d}, nil, nil, r) }},
		{"flatten", func(d Value) ([]Value, error) { return flattenDefaultHandler([]Value{d}, nil, nil, r) }},
		{"flatten depth", func(d Value) ([]Value, error) { return flattenDepthHandler([]Value{NewInteger(1), d}, nil, nil, r) }},
		{"filter", func(d Value) ([]Value, error) { return filterHandler([]Value{cb, NewList([]Value{d})}, nil, nil, r) }},
		{"merge first", func(d Value) ([]Value, error) { return mergeHandler([]Value{d, small}, nil, nil, r) }},
		{"merge second", func(d Value) ([]Value, error) { return mergeHandler([]Value{small, d}, nil, nil, r) }},
		{"validate spec", func(d Value) ([]Value, error) { return validateHandler([]Value{d, d}, nil, nil, r) }},
		{"validate data", func(d Value) ([]Value, error) { return validateHandler([]Value{small, d}, nil, nil, r) }},
		{"getpath", func(d Value) ([]Value, error) { return getpathHandler([]Value{NewString("a"), d}, nil, nil, r) }},
		{"inject value", func(d Value) ([]Value, error) { return injectHandler([]Value{d, small}, nil, nil, r) }},
		{"inject store", func(d Value) ([]Value, error) { return injectHandler([]Value{small, d}, nil, nil, r) }},
		{"selector query", func(d Value) ([]Value, error) { return selectorHandler([]Value{d, small}, nil, nil, r) }},
		{"selector children", func(d Value) ([]Value, error) { return selectorHandler([]Value{small, d}, nil, nil, r) }},
		{"items", func(d Value) ([]Value, error) { return itemsHandler([]Value{d}, nil, nil, r) }},
		{"join", func(d Value) ([]Value, error) { return joinDefaultHandler([]Value{d}, nil, nil, r) }},
		{"join sep", func(d Value) ([]Value, error) { return joinSepHandler([]Value{NewString(","), d}, nil, nil, r) }},
		{"walk", func(d Value) ([]Value, error) { return walkHandler([]Value{d}, nil, nil, r) }},
		{"walk before", func(d Value) ([]Value, error) { return walkBeforeHandler([]Value{cb, d}, nil, nil, r) }},
		{"walk before after", func(d Value) ([]Value, error) {
			return walkBeforeAfterHandler([]Value{cb, cb, d}, nil, nil, r)
		}},
		{"transform spec", func(d Value) ([]Value, error) { return transformHandler([]Value{d, small}, nil, nil, r) }},
		{"transform data", func(d Value) ([]Value, error) { return transformHandler([]Value{small, d}, nil, nil, r) }},
		{"jsonify", func(d Value) ([]Value, error) { return jsonifyDefaultHandler([]Value{d}, nil, nil, r) }},
		{"jsonify flags", func(d Value) ([]Value, error) {
			return jsonifyFlagsHandler([]Value{depthMapOf(d), small}, nil, nil, r)
		}},
		{"jsonify flags data", func(d Value) ([]Value, error) {
			return jsonifyFlagsHandler([]Value{NewMap(NewOrderedMap()), d}, nil, nil, r)
		}},
	}
	for _, w := range words {
		if _, err := w.run(past); !core.IsValueTooDeep(err) {
			t.Errorf("%s one past the bound: %v; want the refusal", w.name, err)
		}
	}
	// A few answer at the bound (the rest run the same conversion).
	for _, name := range []string{"pad", "flatten", "items", "jsonify", "walk"} {
		for _, w := range words {
			if w.name != name {
				continue
			}
			if _, err := w.run(at); err != nil {
				t.Errorf("%s at the bound: %v", name, err)
			}
		}
	}
}

// walk's callback replaces a node with its value, so the conversion of
// that value is walk's answer: one nested past the bound is refused.
func TestWalkCallbackResultDepth(t *testing.T) {
	r := seam5Reg(t)
	r.Defs.Push("deep", depthList(core.MaxValueDepth+1))
	res, err := seam5Run(r, `[x:Any] => [deep]`)
	if err != nil || len(res) == 0 {
		t.Fatalf("callback: %v / %v", res, err)
	}
	cb := res[len(res)-1]
	if _, err := walkBeforeHandler([]Value{cb, depthMapOf(NewInteger(1))}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("walk whose callback answers a value past the bound: %v; want the refusal", err)
	}
}

// read and StructUtil.parse decode a document: one nested past the bound is
// refused (evaluation_limit), not reported as malformed — and not, as
// before, a crash: a JSON file six megabytes long nests three million deep.
func TestReadAndParseDocumentDepth(t *testing.T) {
	r, _ := DefaultRegistry()
	registerIOWords(r)
	mem := setupMemFSForIO(t, r)
	for name, levels := range map[string]int{"at.json": core.MaxValueDepth, "past.json": core.MaxValueDepth + 1} {
		if err := mem.WriteFile(name, []byte(depthJSONText(levels)), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if _, err := readHandler([]Value{NewPathon([]string{"at.json"}, false)}, nil, nil, r); err != nil {
		t.Errorf("read of a document at the bound: %v", err)
	}
	if _, err := readHandler([]Value{NewPathon([]string{"past.json"}, false)}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("read of a document one past the bound: %v; want the refusal", err)
	}
	// read's options nested past the bound are refused too.
	if _, err := readOptsHandler([]Value{NewPathon([]string{"at.json"}, false), depthMapOf(depthList(core.MaxValueDepth))}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("read with options past the bound: %v; want the refusal", err)
	}

	if _, err := parseTextHandler([]Value{NewString(depthJSONText(core.MaxValueDepth))}, nil, nil, r); err != nil {
		t.Errorf("parse of a document at the bound: %v", err)
	}
	if _, err := parseTextHandler([]Value{NewString(depthJSONText(core.MaxValueDepth + 1))}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("parse of a document one past the bound: %v; want the refusal", err)
	}
}

// reify hydrates a field a level below its object, and a nested class's
// fields a level below that: a field past the bound is refused, and the
// refusal goes up as it is — it is not the field's verdict.
func TestReifyDepth(t *testing.T) {
	r := seam5Reg(t)
	point := w9PointType(t, r)

	// A walk already at the bound: the next field is past it.
	atBound := func() *valueWalk {
		w := &valueWalk{}
		for i := 0; i < core.MaxValueDepth; i++ {
			w.Enter()
		}
		return w
	}
	if _, err := atBound().reifyFieldIn(float64(1), NewTypeLiteral(TInteger), r); !core.IsValueTooDeep(err) {
		t.Errorf("a field past the bound: %v; want the refusal", err)
	}
	if _, err := atBound().rawToValueIn(float64(1)); !core.IsValueTooDeep(err) {
		t.Errorf("decoded data past the bound: %v; want the refusal", err)
	}
	if _, err := atBound().reifyFromAnyMap(point, map[string]any{"x": float64(1)}, r); !core.IsValueTooDeep(err) {
		t.Errorf("an object whose field is past the bound: %v; want the refusal, not reify_error", err)
	}
	// From the top, a field is read at depth 1.
	fields := NewOrderedMap()
	fields.Set("x", NewInteger(3))
	if out, err := reifyHandler([]Value{point, NewMap(fields)}, nil, nil, r); err != nil || len(out) != 1 {
		t.Errorf("reify {x:3} = %v, %v", out, err)
	}
	// JSON data a field holds is a level below it.
	if _, err := (&valueWalk{}).rawToValue([]any{depthAny(core.MaxValueDepth)}); !core.IsValueTooDeep(err) {
		t.Errorf("decoded data past the bound: %v; want the refusal", err)
	}
	if _, err := (&valueWalk{}).rawToValue(map[string]any{"k": depthAny(core.MaxValueDepth)}); !core.IsValueTooDeep(err) {
		t.Errorf("a decoded map whose member is past the bound: %v; want the refusal", err)
	}
}

// The SDK words send what they convert — a query, data, fetch arguments —
// so one nested past the bound is refused before anything is sent.
func TestSDKWordsConvertDepth(t *testing.T) {
	r := seam5Reg(t)
	plantSDK6(t, r)
	with := func(key string, v Value) Value {
		m, _ := AsMap(apiMap6())
		om := NewOrderedMap()
		for _, k := range m.Keys() {
			x, _ := m.Get(k)
			om.Set(k, x)
		}
		om.Set(key, v)
		return NewMap(om)
	}
	past := depthMapOf(depthList(core.MaxValueDepth))
	words := []struct {
		name string
		run  func(Value) ([]Value, error)
		key  string
	}{
		{"load", func(a Value) ([]Value, error) { return loadAPIHandler([]Value{a}, nil, nil, r) }, "query"},
		{"list", func(a Value) ([]Value, error) { return listAPIHandler([]Value{a}, nil, nil, r) }, "query"},
		{"remove", func(a Value) ([]Value, error) { return removeAPIHandler([]Value{a}, nil, nil, r) }, "query"},
		{"create", func(a Value) ([]Value, error) { return createAPIHandler([]Value{a}, nil, nil, r) }, "data"},
		{"update", func(a Value) ([]Value, error) { return updateAPIHandler([]Value{a}, nil, nil, r) }, "data"},
		{"prepare", func(a Value) ([]Value, error) { return prepareAPIHandler([]Value{a}, nil, nil, r) }, "body"},
		{"direct", func(a Value) ([]Value, error) { return directAPIHandler([]Value{a}, nil, nil, r) }, "body"},
	}
	for _, w := range words {
		if _, err := w.run(with(w.key, past)); !core.IsValueTooDeep(err) {
			t.Errorf("%s with a %s past the bound: %v; want the refusal", w.name, w.key, err)
		}
	}
}
