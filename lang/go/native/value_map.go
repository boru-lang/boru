package native

// valueToMap converts a map-typed Value to map[string]any for use with SDK
// calls: nil for a value that is no map. The SDK call's data is the
// conversion, so a map nested past core.MaxValueDepth is refused with
// `evaluation_limit` for word, rather than sent with a marker in it.
func valueToMap(v Value, word string) (map[string]any, error) {
	m, _ := AsMap(v)
	if m == nil {
		return nil, nil
	}
	w := &valueWalk{}
	out := make(map[string]any, m.Len())
	for _, key := range m.Keys() {
		val, _ := m.Get(key)
		out[key] = w.toAnyIn(val)
	}
	if err := w.refused(word); err != nil {
		return nil, err
	}
	return out, nil
}
