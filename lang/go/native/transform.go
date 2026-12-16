package native

import (
	"fmt"
	"math"
	"sort"

	voxgigstruct "github.com/voxgig/struct/go"
)

// The "transform" word is registered via the consolidated Natives slice
// in natives.go. This file keeps the transform handler plus the conversion
// back from voxgig struct's Go data (anyToValue) and the conversion of an
// SDK call's map (valueToMap). A value's conversion to Go data is pure's
// (pure.ValueToAny and its forms, pure_shim.go).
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

// anyToValue converts a Go any (as returned by voxgig struct) back to a
// Value. It counts its depth (value_depth.go): Go data nested past
// core.MaxValueDepth is refused with `evaluation_limit`.
func anyToValue(v any) (Value, error) {
	w := &valueWalk{}
	return w.fromAny(v)
}

// fromAnyIn is fromAny over data a level down.
func (w *valueWalk) fromAnyIn(v any) (Value, error) {
	if !w.Enter() {
		return Value{}, w.refused("")
	}
	defer w.Leave()
	return w.fromAny(v)
}

// fromAny is anyToValue on the walk w: what a slice or a map holds is a
// level below it.
func (w *valueWalk) fromAny(v any) (Value, error) {
	switch val := v.(type) {
	case nil:
		return NewTypeLiteral(TNone), nil
	case bool:
		return NewBoolean(val), nil
	case float64:
		// A whole-valued JSON number stays an Integer (the historical
		// behaviour every reify of {"n": 2} relies on); a fractional one
		// is a Float — int64(1.5) silently truncated it to 1 before.
		if val == math.Trunc(val) &&
			val >= float64(math.MinInt64) && val < float64(math.MaxInt64) {
			return NewInteger(int64(val)), nil
		}
		return NewFloat(val), nil
	case int:
		return NewInteger(int64(val)), nil
	case int64:
		return NewInteger(val), nil
	case string:
		return NewString(val), nil
	case []any:
		elems := make([]Value, len(val))
		for i, item := range val {
			e, err := w.fromAnyIn(item)
			if err != nil {
				return Value{}, err
			}
			elems[i] = e
		}
		return NewList(elems), nil
	case map[string]any:
		om := NewOrderedMap()
		for _, key := range sortedAnyMapKeys(val) {
			child, err := w.fromAnyIn(val[key])
			if err != nil {
				return Value{}, err
			}
			om.Set(key, child)
		}
		return NewMap(om), nil
	default:
		return Value{}, fmt.Errorf("unsupported type from transform: %T", v)
	}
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
