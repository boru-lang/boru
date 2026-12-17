package pure

import (
	"fmt"
	"math"
	"sort"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	jsonic "github.com/tabnas/jsonic/go"
)

// The conversions between a value and Go data: a value to the Go data a
// serialiser or a Go library takes (ValueToAny), decoded data back to a
// value (AnyToValue for a decoder's generic output, AnyToValueExact for a
// Go library's result, JsonicToValue for the kernel's jsonic parser's), and
// the headline of a decoder's diagnostic (FirstCleanLine). The format
// readers and writers, the struct words, the query words and a host's own
// words share them.
//
// Each is a walk of the value or of the data, and counts its depth
// (core/go/value_depth.go, core/go/CLAUDE.md "Walking a value"): data read
// in is as deep as its text, and a walk with a Go frame for each level
// would end the process past what the Go stack holds (NUR535). A form with
// no error to return gives one marker for the whole of what it met past
// core.MaxValueDepth (core.ValueTooDeepText), the refusal counted; a Strict
// form refuses with `evaluation_limit`, word naming its caller; an On form
// is a step of a walk its caller is making, and continues that walk's
// count. AnyToValueExact is a Strict form that also refuses a Go type it
// does not know.

// ValueToAny converts v to Go data: an Integer or a Float to a float64, a
// String or an Atom to a string, a Boolean to a bool, None to nil, a Map to
// a map[string]any, a List to a []any, a class or resource instance to its
// field map, and anything else to its print. It has no error to return: a
// value nested past core.MaxValueDepth, or one that holds itself, converts
// to one marker for the whole of it (core.ValueTooDeepText), and the
// refusal is counted. A caller whose answer is the conversion uses
// ValueToAnyStrict.
func ValueToAny(v core.Value) any {
	w := &valueWalk{}
	out := w.toAny(v)
	if w.Over() {
		return w.Marker()
	}
	return out
}

// ValueToAnyStrict is ValueToAny for a caller whose answer is the
// conversion: a value nested past core.MaxValueDepth, or one that holds
// itself, is refused with `evaluation_limit`, word naming the caller.
func ValueToAnyStrict(v core.Value, word string) (any, error) {
	w := &valueWalk{}
	out := w.toAny(v)
	if err := w.refused(word); err != nil {
		return nil, err
	}
	return out, nil
}

// ValueToAnyOn is ValueToAny as a step of w, a walk that code above this
// package is making of a value that holds v: v converts from the depth w has
// reached, so the conversion continues w's count instead of starting one of
// its own, and a conversion that met the bound stops w with it — counted
// once — and gives nil. A walk that is over converts nothing.
func ValueToAnyOn(w *core.ValueWalk, v core.Value) any {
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

// toAnyIn is toAny over a value a level down.
func (w *valueWalk) toAnyIn(v core.Value) any {
	if !w.Enter() {
		return nil
	}
	defer w.Leave()
	return w.toAny(v)
}

// toAny is ValueToAny on the walk w: what a container holds is a level
// below it. A value with no Go shape of its own converts to its print, on
// the walk's count (core.ValueWalk.Text): a store or a function inside the
// value prints from the depth the conversion has reached.
func (w *valueWalk) toAny(v core.Value) any {
	// Type literals (e.g. bare Map, List, Integer) have Data==nil.
	// Return nil rather than panicking on accessor calls.
	if !core.IsConcrete(&v) {
		return nil
	}
	switch {
	case v.Parent().ConformsTo(core.TInteger):
		i, _ := core.AsInteger(v)
		return float64(i)
	case v.Parent().ConformsTo(core.TFloat):
		// A Float is a JSON number, not a string (a missing case here
		// made jsonify emit "x": "1.5"). DepScalar payloads decline the
		// concrete accessor and keep the rendering fallback.
		if f, err := v.AsConcreteFloat(); err == nil {
			return f
		}
		return w.Text(v)
	case v.Parent().ConformsTo(core.TString):
		s, _ := core.AsString(v)
		return s
	case v.Parent().ConformsTo(core.TBoolean):
		b, _ := core.AsBoolean(v)
		return b
	case v.Parent().Equal(core.TAtom):
		a, _ := core.AsAtom(v)
		return a
	case v.Parent().Equal(core.TNone):
		return nil
	case v.Parent().ConformsTo(core.TMap):
		m, _ := core.AsMap(v)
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
	case v.Parent().ConformsTo(core.TList):
		lst, _ := core.AsList(v)
		elems := lst.Elems()
		out := make([]any, len(elems))
		for i, elem := range elems {
			out[i] = w.toAnyIn(elem)
		}
		return out
	case core.IsFlatInstance(v):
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
		flat, _ := core.FlatInstanceFields(v)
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

// AnyToValue converts generic decoded Go data — strings, booleans, numbers,
// nested map[string]any and []any, the jsonic parser's ordered map — to a
// value: a whole number that fits an int64 to an Integer and any other
// number to a Float, a plain map's keys in sorted order and an ordered
// map's in its own, and a value a decoder's semantic action already built
// as it is. It is the converter a decoder's output shares (the tabnas
// formats, the query words' results). An unrecognised shape degrades to its
// string form rather than erroring, and data nested past
// core.MaxValueDepth comes back as one String that says so
// (core.ValueTooDeepText), the refusal counted — as core.FromNative's does.
// A caller whose answer is the conversion uses AnyToValueStrict.
func AnyToValue(v any) core.Value {
	w := &valueWalk{}
	out := w.fromDecoded(v)
	if w.Over() {
		return core.NewString(core.ValueTooDeepText())
	}
	return out
}

// AnyToValueStrict is AnyToValue for a caller whose answer is the
// conversion: data nested past core.MaxValueDepth is refused with
// `evaluation_limit`, word naming the caller.
func AnyToValueStrict(v any, word string) (core.Value, error) {
	w := &valueWalk{}
	out := w.fromDecoded(v)
	if err := w.refused(word); err != nil {
		return core.Value{}, err
	}
	return out, nil
}

// AnyToValueExact is AnyToValueStrict for a Go library's result, such as
// voxgig struct's or an SDK's, where every shape is one the conversion
// knows: a Go type it does not know, wherever it sits, is an error rather
// than its string form, and the error names the first one met. Neither that
// error nor the refusal of data nested past core.MaxValueDepth names a
// word; the caller attributes both.
func AnyToValueExact(v any) (core.Value, error) {
	w := &valueWalk{exact: true}
	out := w.fromDecoded(v)
	if w.unknown != nil {
		return core.Value{}, w.unknown
	}
	if err := w.refused(""); err != nil {
		return core.Value{}, err
	}
	return out, nil
}

// AnyToValueOn is AnyToValue as a step of w, a walk that code above this
// package is making of data that holds v: v converts from the depth w has
// reached, so the conversion continues w's count instead of starting one of
// its own, and a conversion that met the bound stops w with it — counted
// once — and gives the zero Value, the caller's answer being w's refusal
// (core.ValueWalk.Refused). A walk that is over converts nothing.
func AnyToValueOn(w *core.ValueWalk, v any) core.Value {
	if w.Over() {
		return core.Value{}
	}
	vw := valueWalk{ValueWalk: *w}
	out := vw.fromDecoded(v)
	*w = vw.ValueWalk
	if w.Over() {
		return core.Value{}
	}
	return out
}

// fromDecodedIn is fromDecoded over data a level down.
func (w *valueWalk) fromDecodedIn(v any) core.Value {
	if !w.Enter() {
		return core.Value{}
	}
	defer w.Leave()
	return w.fromDecoded(v)
}

// fromDecoded is AnyToValue on the walk w: what a slice or a map holds is
// a level below it. On an exact walk (AnyToValueExact), a Go type it does
// not know is recorded as the walk's error and converts to the zero Value.
func (w *valueWalk) fromDecoded(v any) core.Value {
	switch val := v.(type) {
	case core.Value:
		// A node a custom-parser semantic action already built as a boru
		// Value (see boru:parse): pass it through untouched so user data types
		// survive to the parse result rather than being flattened.
		return val
	case nil:
		return core.NewTypeLiteral(core.TNone)
	case bool:
		return core.NewBoolean(val)
	case string:
		return core.NewString(val)
	case float64:
		// A whole-valued number stays an Integer, but ONLY when it fits in
		// int64 — an out-of-range float (e.g. 1e20 from a JSON/YAML source)
		// would convert implementation-dependently, so keep it a Float.
		if val == math.Trunc(val) && val >= math.MinInt64 && val < math.MaxInt64 {
			return core.NewInteger(int64(val))
		}
		return core.NewFloat(val)
	case int:
		return core.NewInteger(int64(val))
	case int64:
		return core.NewInteger(val)
	case []any:
		elems := make([]core.Value, len(val))
		for i, item := range val {
			elems[i] = w.fromDecodedIn(item)
		}
		return core.NewList(elems)
	case *jsonic.OrderedMap:
		return w.fromOrderedMap(val)
	case map[string]any:
		return w.fromDecodedMap(val)
	default:
		if w.exact {
			if w.unknown == nil {
				w.unknown = fmt.Errorf("unsupported Go type %T", val)
			}
			return core.Value{}
		}
		return core.NewString(fmt.Sprintf("%v", val))
	}
}

// fromDecodedMap converts a decoded map to a boru Map, ordering keys
// deterministically (the parsers hand back unordered Go maps).
func (w *valueWalk) fromDecodedMap(m map[string]any) core.Value {
	om := core.NewOrderedMap()
	for _, k := range sortedGoKeys(m) {
		om.Set(k, w.fromDecodedIn(m[k]))
	}
	return core.NewMap(om)
}

// fromOrderedMap converts the parser's insertion-ordered OrderedMap to a
// boru Map, preserving the source key order (the whole point of the
// ordered parser node) rather than sorting like the plain-map path.
func (w *valueWalk) fromOrderedMap(src *jsonic.OrderedMap) core.Value {
	om := core.NewOrderedMap()
	for _, k := range src.Keys {
		om.Set(k, w.fromDecodedIn(src.Vals[k]))
	}
	return core.NewMap(om)
}

// JsonicToValue converts what the kernel's jsonic parser gives
// (parser.SafeParseData, parser.SafeParse) to a value. It reads in data
// context: all text becomes strings, not words, and a number the parser
// kept with its source text keeps its spelling's type ("42.0" a Float, "42"
// an Integer, a large integer its full precision). A document nested past
// core.MaxValueDepth is refused with `evaluation_limit`, for read: the
// parser takes in a JSON text six megabytes long that nests three million
// deep, and a walk with a Go frame for each level would end the process
// (NUR535). Data of a shape the parser does not give is an error.
func JsonicToValue(v any) (core.Value, error) {
	w := &valueWalk{}
	return w.fromJsonic(v)
}

// fromJsonicIn is fromJsonic over data a level down. Past
// core.MaxValueDepth the walk is over and the refusal goes up.
func (w *valueWalk) fromJsonicIn(v any) (core.Value, error) {
	if !w.Enter() {
		return core.Value{}, core.ValueTooDeep("read")
	}
	defer w.Leave()
	return w.fromJsonic(v)
}

// fromJsonic is JsonicToValue on the walk w: what a list or a map holds is
// a level below it.
func (w *valueWalk) fromJsonic(v any) (core.Value, error) {
	// A number-Sub-wrapped token (from parser.SafeParseData) carries its
	// exact source text, so "42.0" stays a Float and "42" an Integer (and
	// large integers keep full precision / raise integer_overflow). The
	// bare float64 case below is the fallback for parsers built without
	// the Sub (SafeParse / direct float64 callers), where the source text
	// is already gone and a whole-valued float collapses to Integer.
	if ev, ok, err := parser.ConvertParsedNumber(v); ok {
		return ev, err
	}
	switch val := v.(type) {
	case nil:
		return core.NewTypeLiteral(core.TNone), nil
	case bool:
		return core.NewBoolean(val), nil
	case float64:
		if val == float64(int64(val)) && !math.IsInf(val, 0) && !math.IsNaN(val) {
			return core.NewInteger(int64(val)), nil
		}
		return core.NewFloat(val), nil
	case string:
		return core.NewString(val), nil
	case []any:
		elems := make([]core.Value, len(val))
		for i, item := range val {
			e, err := w.fromJsonicIn(item)
			if err != nil {
				return core.Value{}, err
			}
			elems[i] = e
		}
		return core.NewList(elems), nil
	case *jsonic.OrderedMap:
		// The parser's insertion-ordered node: preserve source key order
		// (the whole point) instead of sorting like the plain-map fallback.
		om := core.NewOrderedMap()
		for _, key := range val.Keys {
			child, err := w.fromJsonicIn(val.Vals[key])
			if err != nil {
				return core.Value{}, err
			}
			om.Set(key, child)
		}
		return core.NewMap(om), nil
	case map[string]any:
		om := core.NewOrderedMap()
		for _, key := range sortedGoKeys(val) {
			child, err := w.fromJsonicIn(val[key])
			if err != nil {
				return core.Value{}, err
			}
			om.Set(key, child)
		}
		return core.NewMap(om), nil
	case jsonic.Text:
		return core.NewString(val.Str), nil
	case jsonic.ListRef:
		// The parser's metadata around a list, not a level of the value:
		// its Val is the []any itself, so this is one step, never a chain.
		return w.fromJsonic(val.Val)
	case jsonic.MapRef:
		// The same around a map: its Val is the map[string]any.
		return w.fromJsonic(val.Val)
	default:
		return core.Value{}, fmt.Errorf("unsupported jsonic type: %T", v)
	}
}

// sortedGoKeys is a Go map's keys in sorted order, for a conversion whose
// output must not depend on Go's map order.
func sortedGoKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// FirstCleanLine is the headline of a decoder's diagnostic: its first line,
// with the colour escapes the tabnas parsers write into their richly
// formatted, many-line errors taken out, and trimmed.
func FirstCleanLine(msg string) string {
	msg = stripSGR(msg)
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	return strings.TrimSpace(msg)
}

// stripSGR takes out of s each SGR colour escape — ESC, '[', digits and
// semicolons, 'm' — and keeps every other byte as it is. It is a scan, not
// a regular expression, so this package compiles nothing when it loads.
func stripSGR(s string) string {
	if strings.IndexByte(s, 0x1b) < 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == ';') {
				j++
			}
			if j < len(s) && s[j] == 'm' {
				i = j + 1
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}
