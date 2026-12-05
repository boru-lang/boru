package core

// The Go bridge: a host's Go data ⇄ boru Values.
//
// A host program (a CLI, a REPL, an integration) hands Go data to a boru
// program — the map a library returned, a decoded JSON document — and
// reads boru values back as Go data. These functions are that mapping, so
// that no host writes its own.
//
// ToNative maps a Value down to a plain Go value:
//
//	String   → string
//	Integer  → int64
//	Float    → float64
//	Boolean  → bool
//	Atom     → string (the atom name)
//	List     → []any  (each element ToNative'd)
//	Map      → map[string]any (likewise)
//	None     → nil
//	Bytes    → []byte (once a Bytes type is registered)
//	anything else → v.String() (a textual fallback)
//
// A value nested past MaxValueDepth has no Go value: ToNative gives one
// String that says so, ToNativeStrict an `evaluation_limit` error.
//
// FromNative lifts a Go value to a boru Value BY KIND. What decides is the
// kind of the Go value (reflect.Kind) — not its concrete type, and not its
// methods: a []int is a List as a []any is, a named map type is a Map, a
// time.Duration is its Integer count of nanoseconds.
//
//	nil, a nil pointer, a nil interface  → None
//	a core.Value                         → itself, wherever it sits in the data
//	a bool kind                          → Boolean
//	a string kind                        → String
//	an int kind                          → Integer
//	a uint kind                          → Integer; a BigInteger above the Integer range
//	a float kind                         → Float; an Integer when the value is whole
//	                                       and in the Integer range (JSON's 1.0 is 1)
//	*big.Int, *apd.Decimal               → BigInteger, BigDecimal (copied)
//	a number written as text, as JSON    → that number: Integer, BigInteger or Float
//	  writes it (json.Number — a string    as the rows above give it
//	  kind with its Int64, Float64 and
//	  String methods)
//	a slice or array of a uint8 kind     → Bytes (a String until a Bytes type is
//	  ([]byte, json.RawMessage, [16]byte)  registered)
//	any other slice or array             → List, element by element; a nil slice is
//	                                       the empty List
//	a map keyed by a string, int or uint → Map, the keys in sorted order; a nil map
//	  kind, or by an interface that        is the empty Map
//	  holds one
//	a pointer, an interface              → what it points to, what it holds
//
// Key order. A Go map has none, and a boru Map has one: the order its keys
// were written in. So the bridge walks a Go map's keys in sorted order (the
// key texts byte by byte, as sort.Strings has them — the order encoding/json
// writes them in), and the same data gives the same Map on every call. A
// host whose data HAS an order hands the order in as a Value: it builds the
// Map itself (NewOrderedMap, Set in order, NewMap) and puts that Value
// where the map goes. FromNative passes a Value through wherever it finds
// one.
//
// What has no boru value: a struct, a func, a chan, a complex number, an
// unsafe.Pointer; a map keyed by anything else, or holding two keys that
// are written the same (the int 1 and the string "1"); number text that is
// not a number as JSON writes one, or is beyond a Float's range; a decimal
// that is not finite. The two functions differ only here:
//
//   - FromNativeStrict returns an error — a *BoruError, code `unsupported`,
//     naming the Go type and the place in the data.
//   - FromNative never fails. It puts a String at that place: the value's
//     own text when its type has one (fmt.Formatter, error, fmt.Stringer —
//     a time.Time, an error, a *url.URL), else the Go type between angle
//     brackets (`<main.Config>`).
//
// Depth. Data nested more than maxNativeDepth levels deep — in practice,
// data that holds itself — is refused whole, by both: FromNativeStrict
// returns an `evaluation_limit` error and FromNative a String that says
// so. Neither follows a cycle until the stack ends.

import (
	"fmt"
	"math"
	"math/big"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/cockroachdb/apd/v3"
)

// ToNative converts a boru Value into a plain Go value. See the package
// header comment for the mapping.
//
// It never fails. A value nested past MaxValueDepth — in practice, one that
// holds itself — comes back as one String that says so (ValueTooDeepText),
// as data that deep does from FromNative. A host that must know uses
// ToNativeStrict.
func ToNative(v Value) any {
	var w depthWalk
	out := toNative(&w, v)
	if w.over {
		return w.marker()
	}
	return out
}

// ToNativeStrict is ToNative with the refusal of a value nested past
// MaxValueDepth as an error (ValueTooDeep) — or the refusal a print the
// conversion fell to met (depthWalk.refused).
func ToNativeStrict(v Value) (any, error) {
	var w depthWalk
	out := toNative(&w, v)
	if w.over {
		return nil, w.refused("")
	}
	return out, nil
}

// toNativeIn is toNative for a value one level down.
func toNativeIn(w *depthWalk, v Value) any {
	if !w.enter() {
		return nil
	}
	out := toNative(w, v)
	w.leave()
	return out
}

// toNativeText is the textual fallback: v's own print, rendered on from the
// depth the conversion has reached (renderWithin). One that stopped at the
// limit stops the conversion with it.
func toNativeText(w *depthWalk, v Value) any {
	r := renderWithin(w)
	s := r.strBody(v)
	if r.over {
		w.stopAs(&r.depthWalk)
		return nil
	}
	return s
}

func toNative(w *depthWalk, v Value) any {
	switch {
	case v.Parent() == nil:
		return nil
	case v.Parent().ConformsTo(TNone):
		return nil
	case v.Parent().ConformsTo(TString):
		s, _ := AsString(v)
		return s
	case v.Parent().ConformsTo(TInteger):
		n, _ := AsInteger(v)
		return n
	case v.Parent().ConformsTo(TFloat):
		f, _ := AsFloat(v)
		return f
	case v.Parent().ConformsTo(TBoolean):
		b, _ := AsBoolean(v)
		return b
	case v.Parent().ConformsTo(TAtom):
		a, _ := AsAtom(v)
		return a
	case v.Parent().ConformsTo(TMap):
		rm, err := AsMap(v)
		if err != nil {
			return toNativeText(w, v)
		}
		out := make(map[string]any, rm.Len())
		for _, k := range rm.Keys() {
			vv, _ := rm.Get(k)
			out[k] = toNativeIn(w, vv)
		}
		return out
	case v.Parent().ConformsTo(TList):
		rl, err := AsList(v)
		if err != nil {
			return toNativeText(w, v)
		}
		out := make([]any, rl.Len())
		for i := 0; i < rl.Len(); i++ {
			out[i] = toNativeIn(w, rl.Get(i))
		}
		return out
	}
	if bytesToNativeHook != nil {
		if b, ok := bytesToNativeHook(v); ok {
			return b
		}
	}
	return toNativeText(w, v)
}

// bytesFromNativeHook / bytesToNativeHook bridge []byte <-> the Bytes
// type. The Bytes type is owned by the lang layer (which eng cannot
// import), so it installs the conversion via RegisterBytesBridge at type
// registration. Until then the []byte case falls back to a string.
var (
	bytesFromNativeHook func([]byte) Value
	bytesToNativeHook   func(Value) ([]byte, bool)
)

// RegisterBytesBridge installs the []byte <-> Bytes conversions used by
// FromNative / ToNative. Called once by the lang layer when it registers
// the Bytes type; eng stays ignorant of the concrete type.
func RegisterBytesBridge(from func([]byte) Value, to func(Value) ([]byte, bool)) {
	bytesFromNativeHook = from
	bytesToNativeHook = to
}

// maxNativeDepth bounds how deeply Go data may nest in one lift. The walk
// recurses once per level, and Go data can hold itself (a slice that is its
// own element, a map stored under one of its own keys, a pointer to the
// interface that holds it): without a bound such a value recurses until the
// Go stack ends, and a stack overflow is fatal — no recover() catches it,
// so it ends the host's process. The bound is the one the parser sets on
// source nesting (maxParseNestingDepth): far above any data a host means to
// hand over, far below the overflow.
const maxNativeDepth = 10000

// FromNative lifts a Go value to a boru Value: by kind, a map's keys in
// sorted order. See the package header comment for the mapping.
//
// It never fails. Where the data holds something with no boru value it puts
// a String — the value's own text, or its Go type between angle brackets —
// and data nested deeper than maxNativeDepth comes back as one String that
// says so. A host that must know uses FromNativeStrict.
func FromNative(x any) Value {
	v, refusal := liftNative(x, false, 0)
	if refusal != nil {
		// Only the depth limit stops a walk that is not strict.
		return NewString(refusal.message())
	}
	return v
}

// FromNativeStrict is FromNative for a host that must know: where the data
// holds something with no boru value it returns an error instead of a
// String in its place. The error is a *BoruError — code `unsupported`, the
// detail naming the Go type and where in the data it sits; data nested
// deeper than maxNativeDepth is `evaluation_limit`. Everything FromNative
// lifts, it lifts the same way.
func FromNativeStrict(x any) (Value, error) {
	v, refusal := liftNative(x, true, 0)
	if refusal != nil {
		return Value{}, refusal.boruError()
	}
	return v, nil
}

// nativeRefusal is a lift that stopped, and where in the data it stopped.
type nativeRefusal struct {
	// tooDeep is the depth limit: the refusal is of the data as a whole, in
	// both modes, and names no place — the place is ten thousand levels down.
	tooDeep bool
	// what is the reason, without the place.
	what string
	// path is the place: the steps from the value handed in to the refused
	// one (`[2]["name"]`), each added by the container the walk returns
	// through. Empty when the value handed in is itself the refused one.
	path string
}

// under adds the step of the container the refusal is returning through.
func (r *nativeRefusal) under(step string) *nativeRefusal {
	if !r.tooDeep {
		r.path = step + r.path
	}
	return r
}

func (r *nativeRefusal) message() string {
	if r.path == "" {
		return "FromNative: " + r.what
	}
	return "FromNative: at " + r.path + ": " + r.what
}

func (r *nativeRefusal) boruError() *BoruError {
	if r.tooDeep {
		return &BoruError{Code: "evaluation_limit", Detail: r.message(),
			Hint: "a slice, map or pointer that holds itself has no end; hand over data that does"}
	}
	return &BoruError{Code: "unsupported", Detail: r.message(),
		Hint: "convert it in the host first — to a map, a slice, a string or a number — or build the core.Value yourself; FromNative passes a Value through"}
}

func nativeIndexStep(i int) string  { return "[" + strconv.Itoa(i) + "]" }
func nativeKeyStep(k string) string { return "[" + strconv.Quote(k) + "]" }

func nativeTooDeep() *nativeRefusal {
	return &nativeRefusal{tooDeep: true,
		what: fmt.Sprintf("the Go data nests deeper than %d levels — a value that holds itself?", maxNativeDepth)}
}

// liftNative lifts x. depth counts the containers, pointers and interfaces
// the walk is inside. The shapes a decoder hands over — the scalars, []any,
// map[string]any — are lifted here, without reflection; every other value
// goes by its kind (liftReflect), and gets the same answer there.
//
// A refusal stops the whole walk. With strict unset the only refusal is the
// depth limit: carrying on past it, one String per value, would walk a
// two-way cycle (s = [s, s]) for 2^maxNativeDepth steps.
func liftNative(x any, strict bool, depth int) (Value, *nativeRefusal) {
	if depth > maxNativeDepth {
		return Value{}, nativeTooDeep()
	}
	switch t := x.(type) {
	case nil:
		return NewNone(), nil
	case Value:
		return t, nil
	case string:
		return NewString(t), nil
	case bool:
		return NewBoolean(t), nil
	case int:
		return NewInteger(int64(t)), nil
	case int64:
		return NewInteger(t), nil
	case float64:
		return floatToValue(t), nil
	case []byte:
		return bytesToValue(t), nil
	case []any:
		out := make([]Value, len(t))
		for i, e := range t {
			ev, refusal := liftNative(e, strict, depth+1)
			if refusal != nil {
				return Value{}, refusal.under(nativeIndexStep(i))
			}
			out[i] = ev
		}
		return NewList(out), nil
	case map[string]any:
		var few [16]string // most maps a host hands over are records: their keys fit, and stay off the heap
		keys := few[:0]
		for k := range t {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		m := NewOrderedMap()
		for _, k := range keys {
			ev, refusal := liftNative(t[k], strict, depth+1)
			if refusal != nil {
				return Value{}, refusal.under(nativeKeyStep(k))
			}
			m.Set(k, ev)
		}
		return NewMap(m), nil
	}
	return liftReflect(reflect.ValueOf(x), strict, depth)
}

// numberText is json.Number's method set. A string kind that has it is a
// number written as text, and lifts as the number: encoding/json hands
// numbers over this way (Decoder.UseNumber) so that an integer beyond a
// float64's 53 bits is not rounded on the way in. Matching the methods
// rather than the type keeps encoding/json out of the kernel's imports.
type numberText interface {
	Int64() (int64, error)
	Float64() (float64, error)
	String() string
}

var (
	valueType        = reflect.TypeFor[Value]()
	numberTextType   = reflect.TypeFor[numberText]()
	reflectValueType = reflect.TypeFor[reflect.Value]()
)

// liftReflect lifts v by its kind. Every reflect.Value the walk holds came
// from a value handed in, an element, a map entry or a pointer's target —
// never from a struct field — so each one can be read back as an interface.
func liftReflect(v reflect.Value, strict bool, depth int) (Value, *nativeRefusal) {
	if depth > maxNativeDepth {
		return Value{}, nativeTooDeep()
	}
	typ := v.Type()
	if typ == valueType {
		return v.Interface().(Value), nil
	}
	switch v.Kind() {
	case reflect.Bool:
		return NewBoolean(v.Bool()), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return NewInteger(v.Int()), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return uintToValue(v.Uint()), nil
	case reflect.Float32, reflect.Float64:
		return floatToValue(v.Float()), nil
	case reflect.String:
		s := v.String()
		if typ.NumMethod() == 0 || !typ.Implements(numberTextType) {
			return NewString(s), nil
		}
		if n, ok := numberTextToValue(s); ok {
			return n, nil
		}
		if strict {
			return Value{}, &nativeRefusal{what: fmt.Sprintf("the number text %q (Go type %s) has no boru value", s, typ)}
		}
		return NewString(s), nil
	case reflect.Slice, reflect.Array:
		n := v.Len()
		if typ.Elem().Kind() == reflect.Uint8 {
			if v.Kind() == reflect.Slice {
				return bytesToValue(v.Bytes()), nil
			}
			b := make([]byte, n)
			for i := range b {
				b[i] = byte(v.Index(i).Uint())
			}
			return bytesToValue(b), nil
		}
		out := make([]Value, n)
		for i := range out {
			ev, refusal := liftReflect(v.Index(i), strict, depth+1)
			if refusal != nil {
				return Value{}, refusal.under(nativeIndexStep(i))
			}
			out[i] = ev
		}
		return NewList(out), nil
	case reflect.Map:
		return liftReflectMap(v, strict, depth)
	case reflect.Pointer:
		if v.IsNil() {
			return NewNone(), nil
		}
		switch p := v.Interface().(type) {
		case *big.Int:
			return NewBigInteger(new(big.Int).Set(p)), nil
		case *apd.Decimal:
			if p.Form == apd.Finite {
				return NewBigDecimal(new(apd.Decimal).Set(p)), nil
			}
			return noNativeValue(v, strict, "a decimal that is not finite")
		}
		return liftReflect(v.Elem(), strict, depth+1)
	case reflect.Interface:
		if v.IsNil() {
			return NewNone(), nil
		}
		return liftNative(v.Interface(), strict, depth+1)
	}
	// Struct, Func, Chan, Complex64, Complex128, UnsafePointer.
	return noNativeValue(v, strict, "")
}

// liftReflectMap lifts a Go map whose type is not map[string]any. The keys
// are read as text — a string kind as it is, an int or uint kind in decimal
// — and walked in the order of that text.
func liftReflectMap(v reflect.Value, strict bool, depth int) (Value, *nativeRefusal) {
	type entry struct {
		key string
		val reflect.Value
	}
	entries := make([]entry, 0, v.Len())
	for iter := v.MapRange(); iter.Next(); {
		k, ok := nativeKeyText(iter.Key())
		if !ok {
			return noNativeValue(v, strict, "a Map's keys are strings, and one of its keys is neither a string nor an integer")
		}
		entries = append(entries, entry{k, iter.Value()})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].key < entries[j].key })
	m := NewOrderedMap()
	for i, e := range entries {
		if i > 0 && e.key == entries[i-1].key {
			// Only a map keyed by an interface gets here: the int 1 and the
			// string "1" are two keys in Go and one in boru. Which of the
			// two values would stay is nothing the data says.
			return noNativeValue(v, strict, fmt.Sprintf("two of its keys are written %q", e.key))
		}
		ev, refusal := liftReflect(e.val, strict, depth+1)
		if refusal != nil {
			return Value{}, refusal.under(nativeKeyStep(e.key))
		}
		m.Set(e.key, ev)
	}
	return NewMap(m), nil
}

// nativeKeyText is a Go map key as a boru Map key: text.
func nativeKeyText(k reflect.Value) (string, bool) {
	switch k.Kind() {
	case reflect.String:
		return k.String(), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(k.Int(), 10), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(k.Uint(), 10), true
	case reflect.Interface:
		if !k.IsNil() {
			return nativeKeyText(k.Elem())
		}
	}
	return "", false
}

// noNativeValue is the answer for a Go value that has no boru value: a
// refusal when strict, else a String in its place. why says what about the
// value has none, when its kind alone does not.
func noNativeValue(v reflect.Value, strict bool, why string) (Value, *nativeRefusal) {
	if !strict {
		return NewString(nativeText(v)), nil
	}
	what := fmt.Sprintf("Go type %s (kind %s) has no boru value", v.Type(), v.Kind())
	if why != "" {
		what += ": " + why
	}
	return Value{}, &nativeRefusal{what: what}
}

// nativeText is the String FromNative puts where a value has no boru value:
// the value's own text when its type has one, else its Go type between
// angle brackets.
//
// fmt is only ever handed a value that says how it is written. Its default
// print of a struct, a map or a slice walks the value — and follows a cycle
// in it until the stack ends, the crash the depth limit is here to prevent;
// its print of a func or a chan is an address, different on every run. A
// reflect.Value is kept from it for the same reason: it has a String method,
// and fmt prints the value it holds instead.
func nativeText(v reflect.Value) string {
	if v.Type() != reflectValueType {
		if s, ok := ownText(v.Interface()); ok {
			return s
		}
		if v.CanAddr() { // reached through a pointer: the methods may be the pointer's
			if s, ok := ownText(v.Addr().Interface()); ok {
				return s
			}
		}
	}
	if k := v.Kind(); k == reflect.Complex64 || k == reflect.Complex128 {
		return fmt.Sprint(v.Complex())
	}
	return "<" + v.Type().String() + ">"
}

// ownText is x as its own method writes it — Format, Error or String, the
// methods fmt prints a value by — and false when x has none of them.
func ownText(x any) (text string, ok bool) {
	switch x.(type) {
	case fmt.Formatter, error, fmt.Stringer:
	default:
		return "", false
	}
	// fmt reports a panic in the method as text. One panic it lets out: a
	// panic value that itself panics when fmt prints it. That is the host's
	// code failing twice, and still not a reason for FromNative to fail.
	defer func() {
		if recover() != nil {
			text, ok = "", false
		}
	}()
	return fmt.Sprint(x), true
}

// numberTextToValue reads number text as the number: an Integer, a
// BigInteger for an integer beyond the Integer range, a Float for a number
// written with a fraction or an exponent (an Integer again when that is
// whole — the float rule). Two texts have no value: one that is not a
// number as JSON writes it, and a number beyond a Float's range (1e400) —
// boru keeps Float and BigDecimal apart, so there is no wider type to carry
// it in that arithmetic with the rest of the data would take.
func numberTextToValue(s string) (Value, bool) {
	integer, ok := jsonNumber(s)
	if !ok {
		return Value{}, false
	}
	if integer {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return NewInteger(n), true
		}
		n, _ := new(big.Int).SetString(s, 10) // a sign and digits: jsonNumber read them
		return NewBigInteger(n), true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return floatToValue(f), true
	}
	return Value{}, false
}

// jsonNumber reports whether s is a number as JSON writes one — an optional
// minus, digits with no leading zero, an optional fraction, an optional
// exponent — and whether it is an integer: neither of the last two. It is
// the grammar of the text a json.Number holds; strconv's own is wider (a
// plus sign, `1_000`, `0x1p4`, `Inf`), and reading by it would take text no
// decoder produced, and round an integer written with underscores.
func jsonNumber(s string) (integer, ok bool) {
	i := 0
	digits := func() bool { // at least one
		start := i
		for i < len(s) && '0' <= s[i] && s[i] <= '9' {
			i++
		}
		return i > start
	}
	if strings.HasPrefix(s, "-") {
		i = 1
	}
	first := i
	if !digits() || (s[first] == '0' && i > first+1) {
		return false, false
	}
	integer = true
	if i < len(s) && s[i] == '.' {
		i++
		if !digits() {
			return false, false
		}
		integer = false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if !digits() {
			return false, false
		}
		integer = false
	}
	return integer, i == len(s)
}

// uintToValue lifts an unsigned integer: an Integer while it is in the
// Integer range, the BigInteger of the same value above it — never the
// negative number the same 64 bits spell as an int64.
func uintToValue(u uint64) Value {
	if u > math.MaxInt64 {
		return NewBigInteger(new(big.Int).SetUint64(u))
	}
	return NewInteger(int64(u))
}

// floatToValue promotes whole floats to Integer to keep CLI output compact
// (JSON's `1.0` renders as `1` rather than `1.0`). Anything else stays a
// Float: a fraction, NaN, an infinity — and a whole float outside the
// Integer range, which the range test turns away before the conversion
// (what int64(f) gives there differs from one processor to the next).
// -2^63 and 2^63 are both float64s, so the two bounds are exact.
func floatToValue(f float64) Value {
	if f >= -9223372036854775808 && f < 9223372036854775808 && f == math.Trunc(f) {
		return NewInteger(int64(f))
	}
	return NewFloat(f)
}

// bytesToValue lifts bytes: the Bytes type's own lift once one is
// registered, a String of the same bytes until then.
func bytesToValue(b []byte) Value {
	if bytesFromNativeHook != nil {
		return bytesFromNativeHook(b)
	}
	return NewString(string(b))
}
