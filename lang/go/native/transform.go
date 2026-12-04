package native

import (
	"fmt"
	"math"
	"sort"

	core "github.com/boru-lang/boru/core/go"
	voxgigstruct "github.com/voxgig/struct/go"
)

// The "transform" word is registered via the consolidated Natives slice
// in natives.go. This file keeps the transform handler plus the shared
// Value↔any conversion helpers (valueToAny / anyToValue / valueToMap)
// used across the package.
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

// ValueToAny is the exported entry point to the value→Go-any
// conversion. The unexported valueToAny is the in-package alias
// kept for existing handler call sites; new external callers (e.g.
// lang/go/modules) should use this name.
//
// It has no error to return: a value nested past core.MaxValueDepth, or one
// that holds itself, converts to one marker for the whole of it
// (core.ValueTooDeepText), and the refusal is counted (value_depth.go). A
// caller whose answer is the conversion uses ValueToAnyStrict.
func ValueToAny(v Value) any { return valueToAny(v) }

// ValueToAnyStrict is ValueToAny for a caller whose answer is the
// conversion: a value nested past core.MaxValueDepth, or one that holds
// itself, is refused with `evaluation_limit`, word naming the caller.
func ValueToAnyStrict(v Value, word string) (any, error) { return valueToAnyStrict(v, word) }

// ValueToAnyOn is ValueToAny as a step of w, a walk that code above this
// package is making of a value that holds v: v converts from the depth w has
// reached, so the conversion continues w's count instead of starting one of
// its own, and a conversion that met the bound stops w with it — counted
// once — and gives nil. A walk that is over converts nothing.
func ValueToAnyOn(w *core.ValueWalk, v Value) any {
	if w.Over() {
		return nil
	}
	vw := valueWalk{ValueWalk: *w}
	out := vw.toAny(v)
	*w = vw.ValueWalk
	if w.Over() {
		return nil
	}
	return out
}

// valueToAny converts a Value to a Go any for use with voxgig struct. A
// value nested past the bound converts to the marker for the whole of it.
func valueToAny(v Value) any {
	w := &valueWalk{}
	out := w.toAny(v)
	if w.Over() {
		return core.ValueTooDeepText()
	}
	return out
}

// valueToAnyStrict is valueToAny for a word whose answer is the
// conversion: a value nested past the bound is refused.
func valueToAnyStrict(v Value, word string) (any, error) {
	w := &valueWalk{}
	out := w.toAny(v)
	if err := w.refused(word); err != nil {
		return nil, err
	}
	return out, nil
}

// toAnyIn is toAny over a value a level down.
func (w *valueWalk) toAnyIn(v Value) any {
	if !w.Enter() {
		return nil
	}
	defer w.Leave()
	return w.toAny(v)
}

// toAny is valueToAny on the walk w: what a container holds is a level
// below it. A value with no Go shape of its own converts to its print, on
// the walk's count (ValueWalk.Text): a store or a function inside the value
// prints from the depth the conversion has reached.
func (w *valueWalk) toAny(v Value) any {
	// Type literals (e.g. bare Map, List, Integer) have Data==nil.
	// Return nil rather than panicking on accessor calls.
	if !IsConcrete(&v) {
		return nil
	}
	switch {
	case v.Parent().ConformsTo(TInteger):
		i, _ := AsInteger(v)
		return float64(i)
	case v.Parent().ConformsTo(TFloat):
		// A Float is a JSON number, not a string (a missing case here
		// made jsonify emit "x": "1.5"). DepScalar payloads decline the
		// concrete accessor and keep the rendering fallback.
		if f, err := v.AsConcreteFloat(); err == nil {
			return f
		}
		return w.Text(v)
	case v.Parent().ConformsTo(TString):
		s, _ := AsString(v)
		return s
	case v.Parent().ConformsTo(TBoolean):
		b, _ := AsBoolean(v)
		return b
	case v.Parent().Equal(TAtom):
		a, _ := AsAtom(v)
		return a
	case v.Parent().Equal(TNone):
		return nil
	case v.Parent().ConformsTo(TMap):
		m, _ := AsMap(v)
		if m == nil {
			// A TMap-conforming value whose payload is not a concrete
			// OrderedMap (a record/options/typed-map descriptor) — AsMap
			// returns nil rather than an OrderedMap. Fall back to the
			// rendered form instead of dereferencing nil (ADR-005).
			return w.Text(v)
		}
		out := make(map[string]any, m.Len())
		for _, key := range m.Keys() {
			val, _ := m.Get(key)
			out[key] = w.toAnyIn(val)
		}
		return out
	case v.Parent().ConformsTo(TList):
		_lst, _ := AsList(v)
		elems := _lst.Elems()
		out := make([]any, len(elems))
		for i, elem := range elems {
			out[i] = w.toAnyIn(elem)
		}
		return out
	case IsFlatInstance(v):
		// Class and Resource/Entity instances project to their flattened
		// field map, so items / walk / transform / jsonify see real data
		// rather than the debug rendering. (The $class metadata key is
		// added by the serialization layer, not here — enumeration
		// reports fields only.)
		//
		// FlatInstanceFields always returns ok==true here: IsFlatInstance
		// matches exactly ClassInstanceInfo / ResourceInstanceInfo, and
		// flatInstanceParts returns ok==true (non-nil field map) for both,
		// so a "!ok" guard would be dead (design/TEST-SEAMS.10.md).
		flat, _ := FlatInstanceFields(v)
		out := make(map[string]any, flat.Len())
		for _, key := range flat.Keys() {
			val, _ := flat.Get(key)
			out[key] = w.toAnyIn(val)
		}
		return out
	default:
		return w.Text(v)
	}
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
