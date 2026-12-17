package native

// The words whose answer is a conversion between a value and Go data raise
// the conversion's refusal for an argument nested past core.MaxValueDepth
// (NUR535): read and the SDK words, which send what they convert. Before
// the count, a value nested deep enough — or a flex container written into
// itself — ran the Go stack out and ended the process.

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// read decodes a document: one nested past the bound is refused
// (evaluation_limit), not reported as malformed — and not, as before, a
// crash: a JSON file six megabytes long nests three million deep.
func TestReadDocumentDepth(t *testing.T) {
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
