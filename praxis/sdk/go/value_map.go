package sdk

import (
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// valueToMap converts a map-typed Value to map[string]any for use with SDK
// calls: nil for a value that is no map. The SDK call's data is the
// conversion, so a map nested past core.MaxValueDepth is refused with
// `evaluation_limit` for word, rather than sent with a marker in it.
//
// The conversion is one walk (core.ValueWalk, core/go/CLAUDE.md "Walking a
// value"): each member converts a level down (toAnyIn) on the walk's
// count, and the first to meet the bound stops it whole.
func valueToMap(v core.Value, word string) (map[string]any, error) {
	m, _ := core.AsMap(v)
	if m == nil {
		return nil, nil
	}
	var w core.ValueWalk
	out := make(map[string]any, m.Len())
	for _, key := range m.Keys() {
		val, _ := m.Get(key)
		out[key] = toAnyIn(&w, val)
	}
	if err := w.Refused(word); err != nil {
		return nil, err
	}
	return out, nil
}

// toAnyIn is v's conversion to Go data (pure.ValueToAnyOn) a level down
// on the walk w: nil once the walk has met the bound.
func toAnyIn(w *core.ValueWalk, v core.Value) any {
	if !w.Enter() {
		return nil
	}
	defer w.Leave()
	return pure.ValueToAnyOn(w, v)
}
