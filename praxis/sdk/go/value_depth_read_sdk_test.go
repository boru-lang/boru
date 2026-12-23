package sdk

// The SDK words raise the conversion's refusal for an argument nested past
// core.MaxValueDepth (NUR535): they send what they convert. Before the
// count, a value nested deep enough — or a flex container written into
// itself — ran the Go stack out and ended the process.

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The SDK words send what they convert — a query, data, fetch arguments —
// so one nested past the bound is refused before anything is sent.
func TestSDKWordsConvertDepth(t *testing.T) {
	r := seam5Reg(t)
	plantSDK6(t, r)
	with := func(key string, v core.Value) core.Value {
		m, _ := core.AsMap(apiMap6())
		om := core.NewOrderedMap()
		for _, k := range m.Keys() {
			x, _ := m.Get(k)
			om.Set(k, x)
		}
		om.Set(key, v)
		return core.NewMap(om)
	}
	past := depthMapOf(depthList(core.MaxValueDepth))
	words := []struct {
		name string
		run  func(core.Value) ([]core.Value, error)
		key  string
	}{
		{"load", func(a core.Value) ([]core.Value, error) { return loadAPIHandler([]core.Value{a}, nil, nil, r) }, "query"},
		{"list", func(a core.Value) ([]core.Value, error) { return listAPIHandler([]core.Value{a}, nil, nil, r) }, "query"},
		{"remove", func(a core.Value) ([]core.Value, error) { return removeAPIHandler([]core.Value{a}, nil, nil, r) }, "query"},
		{"create", func(a core.Value) ([]core.Value, error) { return createAPIHandler([]core.Value{a}, nil, nil, r) }, "data"},
		{"update", func(a core.Value) ([]core.Value, error) { return updateAPIHandler([]core.Value{a}, nil, nil, r) }, "data"},
		{"prepare", func(a core.Value) ([]core.Value, error) { return prepareAPIHandler([]core.Value{a}, nil, nil, r) }, "body"},
		{"direct", func(a core.Value) ([]core.Value, error) { return directAPIHandler([]core.Value{a}, nil, nil, r) }, "body"},
	}
	for _, w := range words {
		if _, err := w.run(with(w.key, past)); !core.IsValueTooDeep(err) {
			t.Errorf("%s with a %s past the bound: %v; want the refusal", w.name, w.key, err)
		}
	}
}
