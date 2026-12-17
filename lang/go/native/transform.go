package native

import (
	"fmt"
	"sort"

	voxgigstruct "github.com/voxgig/struct/go"
)

// The "transform" word is registered via the consolidated Natives slice
// in natives.go. This file keeps the transform handler and the conversion
// of an SDK call's map (valueToMap). The conversions between a value and Go
// data are pure's (pure_shim.go): voxgig struct's data back to a value is
// pure.AnyToValueExact (anyToValue).
//
// transformHandler calls voxgig struct Transform.
// args[0]=spec (Map, forward-collected), args[1]=data (Any, from stack).
func transformHandler(args []Value, ctx map[string]Value, stack []Value, r *Registry) ([]Value, error) {
	spec, err := valueToAnyStrict(args[0], "transform")
	if err != nil {
		return nil, err
	}
	data, err := valueToAnyStrict(args[1], "transform")
	if err != nil {
		return nil, err
	}

	result := voxgigstruct.Transform(data, spec)

	// Route convert-back through the shared structConvert seam
	// (design/TEST-SEAMS.10.md) so the failure arm is drivable — the
	// voxgig-struct round-trip guarantee is owned by the library, not here.
	val, err := structConvert(result)
	if err != nil {
		return nil, fmt.Errorf("transform: %w", err)
	}
	return []Value{val}, nil
}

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

// sortedAnyMapKeys returns map keys in sorted order for deterministic
// output. The single implementation shared across the package (fileio's
// sortedMapKeys delegates here).
func sortedAnyMapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
