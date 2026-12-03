package core

// Tests of the lifting half of the Go bridge (gobridge.go): FromNative and
// FromNativeStrict. The first test is NUR532's table, row by row; the rest
// take the mapping a kind at a time, each lift with the value beside it
// that does NOT lift that way.
//
// The bytes-bridge hooks are package globals: a test that sets them saves
// and restores them via t.Cleanup and does not run in parallel.

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/cockroachdb/apd/v3"
)

// bridgeLifted writes a value the way the register's table does: its type, then
// its canon.
func bridgeLifted(v Value) string {
	name := TypeNameOf(v)
	if p := v.Parent(); p != nil && p.ConformsTo(TString) {
		name = "String"
	}
	return name + " " + CanonValue(v)
}

// bridgeRefusal is FromNativeStrict's error for x: its code and its detail.
func bridgeRefusal(t *testing.T, x any) (code, detail string) {
	t.Helper()
	v, err := FromNativeStrict(x)
	if err == nil {
		t.Fatalf("FromNativeStrict(%T) = %s, want an error", x, bridgeLifted(v))
	}
	var be *BoruError
	if !errors.As(err, &be) {
		t.Fatalf("FromNativeStrict(%T): the error is a %T, want a *BoruError", x, err)
	}
	if v.Parent() != nil {
		t.Errorf("FromNativeStrict(%T) returned %s beside its error, want the zero Value", x, bridgeLifted(v))
	}
	return be.Code, be.Detail
}

// The types the tests hand in: one Go type per kind, named, so that nothing
// lifts because its concrete type happens to be on a list.
type (
	bridgeFlag  bool
	bridgeCount int
	bridgeSize  uint16
	bridgeRatio float32
	bridgeName  string
	bridgeByte  uint8
	bridgeInts  []int
	bridgeAny   []any
	bridgeDict  map[string]int
	bridgeBlob  []byte
	bridgePoint struct{ X, Y int }
	bridgeSelf  []bridgeSelf
	bridgeLoop  map[string]bridgeLoop
)

// bridgeLevel has a String method and an int kind: the kind decides.
type bridgeLevel int

func (bridgeLevel) String() string { return "high" }

// bridgeLabel has a method and a string kind, and is not number text.
type bridgeLabel string

func (l bridgeLabel) Upper() string { return strings.ToUpper(string(l)) }

// bridgeNumText has json.Number's methods and is not json.Number.
type bridgeNumText string

func (n bridgeNumText) Int64() (int64, error)     { return 0, errors.New("unused") }
func (n bridgeNumText) Float64() (float64, error) { return 0, errors.New("unused") }
func (n bridgeNumText) String() string            { return string(n) }

// bridgeTemp is a struct that says how it is written, by value.
type bridgeTemp struct{ C float64 }

func (t bridgeTemp) String() string { return fmt.Sprintf("%g°C", t.C) }

// bridgeConn is a struct whose text is its pointer's.
type bridgeConn struct{ addr string }

func (c *bridgeConn) String() string { return "conn:" + c.addr }

// bridgeHex writes itself through fmt.Formatter.
type bridgeHex struct{ n int }

func (h bridgeHex) Format(f fmt.State, _ rune) { fmt.Fprintf(f, "0x%x", h.n) }

// bridgeBomb's String method panics.
type bridgeBomb struct{}

func (bridgeBomb) String() string { panic("no text") }

// bridgeMine's String method panics with a value that panics when printed.
type bridgeMine struct{}

func (bridgeMine) String() string { panic(bridgeTrip{}) }

type bridgeTrip struct{}

func (bridgeTrip) Error() string { panic("and again") }

// TestFromNativeRegisterTable is NUR532's table: the siblings of []any and
// map[string]any lift as they do, the number text and the wide uint64 are
// numbers, the struct is an error to a host that asks — and the same map
// gives the same Map, call after call.
func TestFromNativeRegisterTable(t *testing.T) {
	rows := []struct {
		name string
		in   any
		want string
	}{
		{"[]any", []any{1, 2}, "List [1 2]"},
		{"[]int", []int{1, 2}, "List [1 2]"},
		{"map[string]any", map[string]any{"a": 1}, "Map {a:1}"},
		{"map[string]int", map[string]int{"a": 1}, "Map {a:1}"},
		{"json.Number", json.Number("9007199254740993"), "Integer 9007199254740993"},
		{"uint64 above the Integer range", uint64(1 << 63), "BigInteger 0d9223372036854775808"},
	}
	for _, r := range rows {
		if got := bridgeLifted(FromNative(r.in)); got != r.want {
			t.Errorf("FromNative(%s) = %s, want %s", r.name, got, r.want)
		}
		v, err := FromNativeStrict(r.in)
		if err != nil || bridgeLifted(v) != r.want {
			t.Errorf("FromNativeStrict(%s) = %s (%v), want %s", r.name, bridgeLifted(v), err, r.want)
		}
	}

	// The struct has no boru value: an error, where the host asks for one.
	type S struct{ A int }
	code, detail := bridgeRefusal(t, S{1})
	if code != "unsupported" || !strings.Contains(detail, "core.S") || !strings.Contains(detail, "kind struct") {
		t.Errorf("FromNativeStrict(struct) = [%s] %s, want unsupported naming core.S and its kind", code, detail)
	}
	// And where it does not ask, a String that is not fmt's walk of the fields.
	if got := bridgeLifted(FromNative(S{1})); got != "String '<core.S>'" {
		t.Errorf("FromNative(struct) = %s, want String '<core.S>'", got)
	}

	// 200 calls, one key order — and it is the sorted one.
	data := map[string]any{"e": 5, "c": 3, "a": 1, "d": 4, "b": 2}
	orders := map[string]bool{}
	for i := 0; i < 200; i++ {
		orders[CanonValue(FromNative(data))] = true
	}
	if len(orders) != 1 || !orders["{a:1 b:2 c:3 d:4 e:5}"] {
		t.Errorf("200 lifts of one map gave %d key orders: %v; want the one sorted order", len(orders), orders)
	}
}

// TestFromNativeLiftsByKind takes the mapping a kind at a time. Each value
// is lifted twice — FromNative and FromNativeStrict — and the two agree.
func TestFromNativeLiftsByKind(t *testing.T) {
	n := 7
	pn := &n
	var noInt *int
	var noErr error
	level := bridgeLevel(2)
	ordered := NewOrderedMap()
	ordered.Set("z", NewInteger(1))
	ordered.Set("a", NewInteger(2))
	atom := NewAtom("ok")

	rows := []struct {
		name string
		in   any
		want string
	}{
		// None.
		{"nil", nil, "None none"},
		{"a nil pointer", noInt, "None none"},
		{"a nil interface in a slice", []error{noErr}, "List [none]"},

		// Booleans, strings.
		{"bool", true, "Boolean true"},
		{"a named bool", bridgeFlag(false), "Boolean false"},
		{"string", "hi", "String 'hi'"},
		{"a named string", bridgeName("n"), "String 'n'"},
		{"a named string with a method", bridgeLabel("12"), "String '12'"},

		// Integers: every width, and a named one. The kind decides, not the
		// String method — a Duration is its nanoseconds.
		{"int", int(3), "Integer 3"},
		{"int8", int8(-8), "Integer -8"},
		{"int16", int16(9), "Integer 9"},
		{"int32", int32(5), "Integer 5"},
		{"int64", int64(math.MinInt64), "Integer -9223372036854775808"},
		{"a named int", bridgeCount(4), "Integer 4"},
		{"a named int with a String method", bridgeLevel(3), "Integer 3"},
		{"time.Duration", 1500 * time.Millisecond, "Integer 1500000000"},

		// Unsigned: an Integer while it is one, the same number above that.
		{"uint", uint(6), "Integer 6"},
		{"uint8", uint8(200), "Integer 200"},
		{"uint16", bridgeSize(65535), "Integer 65535"},
		{"uint32", uint32(7), "Integer 7"},
		{"uintptr", uintptr(8), "Integer 8"},
		{"the largest Integer as a uint64", uint64(math.MaxInt64), "Integer 9223372036854775807"},
		{"one above it", uint64(math.MaxInt64) + 1, "BigInteger 0d9223372036854775808"},
		{"the largest uint64", uint64(math.MaxUint64), "BigInteger 0d18446744073709551615"},

		// Floats: whole and in the Integer range is an Integer; all else a Float.
		{"a fraction", 2.5, "Float 2.5"},
		{"a whole float", 6.0, "Integer 6"},
		{"negative zero", math.Copysign(0, -1), "Integer 0"},
		{"float32, whole", float32(3), "Integer 3"},
		{"float32, a fraction", bridgeRatio(0.5), "Float 0.5"},
		{"-2^63, the smallest Integer", -math.Pow(2, 63), "Integer -9223372036854775808"},
		{"the float below 2^63", math.Nextafter(math.Pow(2, 63), 0), "Integer 9223372036854774784"},
		{"2^63, one above the largest Integer", math.Pow(2, 63), "Float 9223372036854776000.0"},
		{"NaN", math.NaN(), "Float nan"},
		{"+Inf", math.Inf(1), "Float inf"},
		{"-Inf", math.Inf(-1), "Float -inf"},

		// Big numbers.
		{"*big.Int", big.NewInt(-12), "BigInteger -0d12"},
		{"a nil *big.Int", (*big.Int)(nil), "None none"},
		{"[]*big.Int", []*big.Int{big.NewInt(1), nil}, "List [0d1 none]"},
		{"*apd.Decimal", apd.New(150, -2), "BigDecimal 0d1.50"},

		// Lists: any slice, any array, nested; nil is the empty List.
		{"[]string", []string{"a", "b"}, "List ['a' 'b']"},
		{"a named slice", bridgeInts{1, 2}, "List [1 2]"},
		{"a named []any", bridgeAny{1, "x", nil}, "List [1 'x' none]"},
		{"an array", [2]int{1, 2}, "List [1 2]"},
		{"an array of interfaces", [2]any{true, 2.0}, "List [true 2]"},
		{"slices in a slice", [][]int{{1}, {2, 3}}, "List [[1] [2 3]]"},
		{"a nil slice", []int(nil), "List []"},
		{"a nil []any", []any(nil), "List []"},
		{"an interface that holds a number", []fmt.Stringer{level}, "List [2]"},
		{"[]uint16 is numbers, not bytes", []uint16{97, 98}, "List [97 98]"},
		{"[]int8 is numbers, not bytes", []int8{97}, "List [97]"},

		// Maps: any map with keys that are text or integers; nil is the empty Map.
		{"a named map", bridgeDict{"b": 2, "a": 1}, "Map {a:1 b:2}"},
		{"keys of a named string type", map[bridgeName]bool{"y": true, "x": false}, "Map {x:false y:true}"},
		{"maps in a map", map[string]map[string]int{"m": {"k": 1}}, "Map {m:{k:1}}"},
		{"slices in a map", map[string][]string{"h": {"a", "b"}}, "Map {h:['a' 'b']}"},
		{"a nil map", map[string]int(nil), "Map {}"},
		{"a nil map[string]any", map[string]any(nil), "Map {}"},
		{"a decoded document", map[string]any{"b": []any{1.0, "x", nil, true}, "a": map[string]any{"z": 1, "y": 2.5}},
			"Map {a:{y:2.5 z:1} b:[1 'x' none true]}"},

		// Pointers and interfaces: what they point to, what they hold.
		{"a pointer", pn, "Integer 7"},
		{"a pointer to a pointer", &pn, "Integer 7"},
		{"a pointer to a slice", &[]int{1}, "List [1]"},
		{"a pointer to an interface", new(any), "None none"},

		// A Value is itself, wherever it sits: how an Atom, or a Map in the
		// order the host wants, gets into the data.
		{"a Value", atom, "Atom ok/q"},
		{"[]Value", []Value{NewInteger(1), atom}, "List [1 ok/q]"},
		{"map[string]Value", map[string]Value{"k": atom}, "Map {k:ok/q}"},
		{"a pointer to a Value", &atom, "Atom ok/q"},
		{"an ordered Map among native data", []any{NewMap(ordered), map[string]any{"z": 1, "a": 2}},
			"List [{z:1 a:2} {a:2 z:1}]"},
	}
	for _, r := range rows {
		if got := bridgeLifted(FromNative(r.in)); got != r.want {
			t.Errorf("FromNative(%s) = %s, want %s", r.name, got, r.want)
		}
		v, err := FromNativeStrict(r.in)
		if err != nil || bridgeLifted(v) != r.want {
			t.Errorf("FromNativeStrict(%s) = %s (%v), want %s", r.name, bridgeLifted(v), err, r.want)
		}
	}

	// The zero Value passes through too: it has no type to print.
	if v := FromNative(Value{}); v.Parent() != nil {
		t.Errorf("FromNative(Value{}) = %s, want the zero Value back", bridgeLifted(v))
	}
}

// TestFromNativeCopiesBigNumbers: a lifted big number is the host's no
// longer — the host goes on computing with its own.
func TestFromNativeCopiesBigNumbers(t *testing.T) {
	n := big.NewInt(5)
	v := FromNative(n)
	n.SetInt64(99)
	if got := bridgeLifted(v); got != "BigInteger 0d5" {
		t.Errorf("after the host changed its *big.Int the lifted value is %s, want BigInteger 0d5", got)
	}

	d := apd.New(15, -1)
	dv := FromNative(d)
	d.SetInt64(99)
	if got := bridgeLifted(dv); got != "BigDecimal 0d1.5" {
		t.Errorf("after the host changed its *apd.Decimal the lifted value is %s, want BigDecimal 0d1.5", got)
	}
}

// TestFromNativeNumberText: number text is the number — exactly, where a
// float64 would round it.
func TestFromNativeNumberText(t *testing.T) {
	rows := []struct {
		text string
		want string
	}{
		{"7", "Integer 7"},
		{"-0", "Integer 0"},
		{"9007199254740993", "Integer 9007199254740993"}, // 2^53+1: a float64 has no such number
		{"9223372036854775807", "Integer 9223372036854775807"},
		{"9223372036854775808", "BigInteger 0d9223372036854775808"},
		{"-9223372036854775809", "BigInteger -0d9223372036854775809"},
		{"0", "Integer 0"},
		{"10", "Integer 10"},
		{"1.5", "Float 1.5"},
		{"0.5", "Float 0.5"},
		{"1.0", "Integer 1"},
		{"1e2", "Integer 100"},
		{"1E+2", "Integer 100"},
		{"25e-1", "Float 2.5"},
		{"-2.5e-3", "Float -0.0025"},
		{"1e30", "Float 1e+30"},
	}
	for _, r := range rows {
		if got := bridgeLifted(FromNative(json.Number(r.text))); got != r.want {
			t.Errorf("FromNative(json.Number(%q)) = %s, want %s", r.text, got, r.want)
		}
		v, err := FromNativeStrict(json.Number(r.text))
		if err != nil || bridgeLifted(v) != r.want {
			t.Errorf("FromNativeStrict(json.Number(%q)) = %s (%v), want %s", r.text, bridgeLifted(v), err, r.want)
		}
	}

	// It is the methods that say "number text", so a type with json.Number's
	// methods is read the same way; a string type without them is a String,
	// digits or not.
	if got := bridgeLifted(FromNative(bridgeNumText("18446744073709551616"))); got != "BigInteger 0d18446744073709551616" {
		t.Errorf("FromNative(a type with json.Number's methods) = %s, want the BigInteger", got)
	}
	if got := bridgeLifted(FromNative(bridgeName("18446744073709551616"))); got != "String '18446744073709551616'" {
		t.Errorf("FromNative(a string type without them) = %s, want a String", got)
	}

	// No boru value: a number no Float holds, and text that is not a number
	// as JSON writes one — though strconv would read most of these. The
	// lenient lift leaves the text as it stands.
	for _, text := range []string{
		"1e400", "-1e400",
		"abc", "", "-", "+5", "01", "-01", "1.", ".5", "1.5.2", "1e", "1e+", "1 ", " 1",
		"1_000", "0x10", "0x1p4", "NaN", "Inf", "9_223_372_036_854_775_808",
	} {
		if got, want := bridgeLifted(FromNative(json.Number(text))), "String "+CanonValue(NewString(text)); got != want {
			t.Errorf("FromNative(json.Number(%q)) = %s, want %s", text, got, want)
		}
		code, detail := bridgeRefusal(t, json.Number(text))
		if code != "unsupported" || !strings.Contains(detail, fmt.Sprintf("the number text %q (Go type json.Number)", text)) {
			t.Errorf("FromNativeStrict(json.Number(%q)) = [%s] %s, want unsupported quoting the text", text, code, detail)
		}
	}

	// The whole path: a document decoded with UseNumber keeps its integers.
	dec := json.NewDecoder(strings.NewReader(`{"n": 18446744073709551616, "f": 0.25, "i": 3, "l": [9007199254740993]}`))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if got, want := bridgeLifted(FromNative(doc)), "Map {f:0.25 i:3 l:[9007199254740993] n:0d18446744073709551616}"; got != want {
		t.Errorf("a document decoded with UseNumber lifts to %s, want %s", got, want)
	}
}

// TestFromNativeBytes: a slice or an array of a uint8 kind is bytes — the
// Bytes type's lift once one is registered, a String of the bytes until then.
func TestFromNativeBytes(t *testing.T) {
	saveFrom, saveTo := bytesFromNativeHook, bytesToNativeHook
	t.Cleanup(func() { bytesFromNativeHook, bytesToNativeHook = saveFrom, saveTo })

	inputs := []struct {
		name string
		in   any
	}{
		{"[]byte", []byte("ab")},
		{"a named byte slice", bridgeBlob("ab")},
		{"json.RawMessage", json.RawMessage("ab")},
		{"a slice of a named byte", []bridgeByte{'a', 'b'}},
		{"an array of bytes", [2]byte{'a', 'b'}},
		{"an array of a named byte", [2]bridgeByte{'a', 'b'}},
	}

	bytesFromNativeHook, bytesToNativeHook = nil, nil
	for _, in := range inputs {
		if got := bridgeLifted(FromNative(in.in)); got != "String 'ab'" {
			t.Errorf("no Bytes type: FromNative(%s) = %s, want String 'ab'", in.name, got)
		}
	}

	RegisterBytesBridge(
		func(b []byte) Value { return NewString(fmt.Sprintf("bytes:%x", b)) },
		func(Value) ([]byte, bool) { return nil, false },
	)
	for _, in := range inputs {
		if got := bridgeLifted(FromNative(in.in)); got != "String 'bytes:6162'" {
			t.Errorf("a Bytes type registered: FromNative(%s) = %s, want its lift of 6162", in.name, got)
		}
	}
	// Bytes inside data, and a nil byte slice: bytes still, never a List.
	if got := bridgeLifted(FromNative(map[string][]byte{"k": nil})); got != "Map {k:'bytes:'}" {
		t.Errorf("FromNative(map[string][]byte{k: nil}) = %s, want the hook's lift of no bytes", got)
	}
}

// TestFromNativeMapKeys: a Go map's keys become text and are walked in the
// order of that text; a map whose keys are not text has no boru value.
func TestFromNativeMapKeys(t *testing.T) {
	keysOf := func(x any) string {
		t.Helper()
		m, err := AsMap(FromNative(x))
		if err != nil {
			t.Fatalf("FromNative(%T) is not a Map: %v", x, err)
		}
		return strings.Join(m.Keys(), " ")
	}
	// The order is sort.Strings over the key text — encoding/json's order —
	// for integer keys as for string ones.
	if got := keysOf(map[int]string{2: "b", 10: "a", -1: "c"}); got != "-1 10 2" {
		t.Errorf("int keys walk as %q, want \"-1 10 2\"", got)
	}
	if got := keysOf(map[uint8]bool{200: true, 3: true}); got != "200 3" {
		t.Errorf("uint keys walk as %q, want \"200 3\"", got)
	}
	if got := keysOf(map[any]any{"b": 1, 2: "x", bridgeName("a"): nil, uint(7): 0}); got != "2 7 a b" {
		t.Errorf("interface keys walk as %q, want \"2 7 a b\"", got)
	}
	if got := keysOf(map[string]any{"B": 1, "a": 2, "A": 3, "": 4}); got != " A B a" {
		t.Errorf("string keys walk as %q, want \" A B a\"", got)
	}
	// A map of more keys than a record has: every one, in order still.
	wide := map[string]any{}
	var want []string
	for i := 0; i < 100; i++ {
		k := fmt.Sprintf("k%03d", i)
		wide[k] = i
		want = append(want, k)
	}
	if got := keysOf(wide); got != strings.Join(want, " ") {
		t.Errorf("a map of 100 keys walks as %q, want k000 … k099 in order", got)
	}

	// No boru value: keys that are not text, and two keys that are one text.
	refused := []struct {
		name   string
		in     any
		why    string
		marker string
	}{
		{"float keys", map[float64]int{1.5: 1}, "one of its keys is neither a string nor an integer", "<map[float64]int>"},
		{"bool keys", map[bool]int{true: 1}, "one of its keys is neither a string nor an integer", "<map[bool]int>"},
		{"struct keys", map[bridgePoint]int{{1, 2}: 1}, "one of its keys is neither a string nor an integer", "<map[core.bridgePoint]int>"},
		{"a nil key", map[any]int{nil: 1}, "one of its keys is neither a string nor an integer", "<map[interface {}]int>"},
		{"an interface key that holds a bool", map[any]int{"a": 1, true: 2}, "one of its keys is neither a string nor an integer", "<map[interface {}]int>"},
		{"the int 1 and the string 1", map[any]string{1: "a", "1": "b"}, `two of its keys are written "1"`, "<map[interface {}]string>"},
		{"two widths of one integer", map[any]string{int8(1): "a", int16(1): "b"}, `two of its keys are written "1"`, "<map[interface {}]string>"},
	}
	for _, r := range refused {
		code, detail := bridgeRefusal(t, r.in)
		if code != "unsupported" || !strings.Contains(detail, "(kind map) has no boru value: ") || !strings.Contains(detail, r.why) {
			t.Errorf("FromNativeStrict(%s) = [%s] %s, want unsupported: %s", r.name, code, detail, r.why)
		}
		if got, want := bridgeLifted(FromNative(r.in)), "String '"+r.marker+"'"; got != want {
			t.Errorf("FromNative(%s) = %s, want %s", r.name, got, want)
		}
	}
}

// TestFromNativeNoBoruValue: what has no boru value is an error to a host
// that asks, and a String in its place — never a crash, never an address —
// to one that does not.
func TestFromNativeNoBoruValue(t *testing.T) {
	when := time.Date(2026, 12, 3, 9, 30, 0, 0, time.UTC)
	ch := make(chan int)
	var up unsafe.Pointer
	inf := apd.New(0, 0)
	inf.Form = apd.Infinite

	rows := []struct {
		name   string
		in     any
		detail string // FromNativeStrict's, after "FromNative: "
		text   string // FromNative's String
	}{
		{"a struct", bridgePoint{1, 2}, "Go type core.bridgePoint (kind struct) has no boru value", "<core.bridgePoint>"},
		{"a pointer to a struct", &bridgePoint{1, 2}, "Go type core.bridgePoint (kind struct) has no boru value", "<core.bridgePoint>"},
		{"a func", func() {}, "Go type func() (kind func) has no boru value", "<func()>"},
		{"a chan", ch, "Go type chan int (kind chan) has no boru value", "<chan int>"},
		{"an unsafe.Pointer", up, "Go type unsafe.Pointer (kind unsafe.Pointer) has no boru value", "<unsafe.Pointer>"},
		{"a complex128", complex(1, 2), "Go type complex128 (kind complex128) has no boru value", "(1+2i)"},
		{"a complex64", complex64(complex(0, -1)), "Go type complex64 (kind complex64) has no boru value", "(0-1i)"},
		// A type that says how it is written is written that way.
		{"a struct with a String method", bridgeTemp{21.5}, "Go type core.bridgeTemp (kind struct) has no boru value", "21.5°C"},
		{"a struct whose String method is its pointer's, by pointer", &bridgeConn{"db"}, "Go type core.bridgeConn (kind struct) has no boru value", "conn:db"},
		{"the same struct by value", bridgeConn{"db"}, "Go type core.bridgeConn (kind struct) has no boru value", "<core.bridgeConn>"},
		{"a fmt.Formatter", bridgeHex{255}, "Go type core.bridgeHex (kind struct) has no boru value", "0xff"},
		{"an error", errors.New("boom"), "Go type errors.errorString (kind struct) has no boru value", "boom"},
		{"a time.Time", when, "Go type time.Time (kind struct) has no boru value", "2026-12-03 09:30:00 +0000 UTC"},
		{"a decimal that is not finite", inf, "Go type *apd.Decimal (kind ptr) has no boru value: a decimal that is not finite", "Infinity"},
	}
	for _, r := range rows {
		code, detail := bridgeRefusal(t, r.in)
		if code != "unsupported" || detail != "FromNative: "+r.detail {
			t.Errorf("FromNativeStrict(%s) = [%s] %s, want [unsupported] FromNative: %s", r.name, code, detail, r.detail)
		}
		if got, want := bridgeLifted(FromNative(r.in)), "String "+CanonValue(NewString(r.text)); got != want {
			t.Errorf("FromNative(%s) = %s, want %s", r.name, got, want)
		}
	}

	// The String goes where the value was, and the walk goes on.
	got := bridgeLifted(FromNative([]any{1, bridgePoint{}, []bridgeConn{{"a"}}, map[string]any{"t": bridgeTemp{-3}}, 5}))
	if want := "List [1 '<core.bridgePoint>' ['conn:a'] {t:'-3°C'} 5]"; got != want {
		t.Errorf("FromNative(data holding values with no boru value) = %s, want %s", got, want)
	}

	// A String method that panics is fmt's to catch: FromNative still answers.
	if s, err := AsString(FromNative(bridgeBomb{})); err != nil || !strings.Contains(s, "PANIC=String method: no text") {
		t.Errorf("FromNative(a value whose String panics) = %q (%v), want fmt's report of the panic", s, err)
	}
	// One panic fmt lets out — the panic value panics when printed — and
	// FromNative answers that too: the value has no text of its own.
	if got := bridgeLifted(FromNative([]any{bridgeMine{}})); got != "List ['<core.bridgeMine>']" {
		t.Errorf("FromNative(a value whose String panics twice over) = %s, want its type between angle brackets", got)
	}

	// A reflect.Value has a String method, and fmt prints the value it holds
	// instead — walking it. It is not handed to fmt: this one holds itself.
	loop := []any{nil}
	loop[0] = loop
	if got := bridgeLifted(FromNative(reflect.ValueOf(loop))); got != "String '<reflect.Value>'" {
		t.Errorf("FromNative(a reflect.Value) = %s, want String '<reflect.Value>'", got)
	}
	rv := reflect.ValueOf(loop)
	if got := bridgeLifted(FromNative(&rv)); got != "String '<reflect.Value>'" {
		t.Errorf("FromNative(a pointer to a reflect.Value) = %s, want String '<reflect.Value>'", got)
	}
	if code, detail := bridgeRefusal(t, rv); code != "unsupported" || detail != "FromNative: Go type reflect.Value (kind struct) has no boru value" {
		t.Errorf("FromNativeStrict(a reflect.Value) = [%s] %s, want unsupported naming reflect.Value", code, detail)
	}
}

// TestFromNativeStrictPlace: the error says where in the data the value sits.
func TestFromNativeStrictPlace(t *testing.T) {
	rows := []struct {
		name string
		in   any
		at   string // "" when the value handed in is the refused one
	}{
		{"the value itself", bridgePoint{}, ""},
		{"in a []any", []any{1, bridgePoint{}}, "[1]"},
		{"in a map[string]any", map[string]any{"p": bridgePoint{}}, `["p"]`},
		{"in a typed slice", []bridgePoint{{}, {}}, "[0]"},
		{"in a typed map", map[int]bridgePoint{7: {}}, `["7"]`},
		{"deep in decoded data", map[string]any{"a": []any{0, map[string]any{"b c": []any{bridgePoint{}}}}}, `["a"][1]["b c"][0]`},
		{"deep in typed data", map[string][]map[string]bridgePoint{"a": {nil, {"k": {}}}}, `["a"][1]["k"]`},
		{"through a pointer and an interface", &[]any{[]fmt.Stringer{bridgeTemp{}}}, "[0][0]"},
	}
	for _, r := range rows {
		want := "FromNative: Go type core."
		if r.at != "" {
			want = "FromNative: at " + r.at + ": Go type core."
		}
		code, detail := bridgeRefusal(t, r.in)
		if code != "unsupported" || !strings.HasPrefix(detail, want) {
			t.Errorf("FromNativeStrict(%s) = [%s] %s, want it to start %q", r.name, code, detail, want)
		}
	}

	// The error is the kernel's own, and prints with its code.
	_, err := FromNativeStrict([]any{func() {}})
	if err == nil || !strings.Contains(err.Error(), "[boru/unsupported]: FromNative: at [0]: Go type func() (kind func) has no boru value") {
		t.Errorf("FromNativeStrict([]any{func}) error = %v, want the rendered unsupported error", err)
	}
}

// TestFromNativeDepth: data that holds itself is refused whole — by a
// count of levels, not by running out of stack — and data that merely
// nests deep is not.
func TestFromNativeDepth(t *testing.T) {
	slice := []any{1, nil}
	slice[1] = slice

	dict := map[string]any{"n": 1}
	dict["self"] = dict

	typed := bridgeSelf{nil}
	typed[0] = typed

	loop := bridgeLoop{}
	loop["again"] = loop

	var ptr any
	ptr = &ptr

	// Two ways into itself: a walk that carried on past the first refusal
	// would take 2^10000 steps to finish.
	fork := []any{nil, nil}
	fork[0], fork[1] = fork, fork

	// The cycle is below the top, so the refusal comes back through
	// containers: it still names no place.
	inside := map[string]any{"ok": []any{1, 2}, "bad": []any{slice}}

	const limit = "FromNative: the Go data nests deeper than 10000 levels — a value that holds itself?"
	for name, in := range map[string]any{
		"a slice that is its own element":       slice,
		"a map stored under its own key":        dict,
		"a typed slice that holds itself":       typed,
		"a typed map that holds itself":         loop,
		"a pointer to the interface holding it": ptr,
		"a slice holding itself twice":          fork,
		"a cycle below the top":                 inside,
	} {
		code, detail := bridgeRefusal(t, in)
		if code != "evaluation_limit" || detail != limit {
			t.Errorf("FromNativeStrict(%s) = [%s] %s, want [evaluation_limit] %s", name, code, detail, limit)
		}
		if got, want := bridgeLifted(FromNative(in)), "String "+CanonValue(NewString(limit)); got != want {
			t.Errorf("FromNative(%s) = %s, want %s", name, got, want)
		}
	}

	// nest wraps a leaf in n slices.
	nest := func(n int) any {
		var x any = "leaf"
		for i := 0; i < n; i++ {
			x = []any{x}
		}
		return x
	}
	// The limit is a count, and the count is exact: maxNativeDepth levels
	// lift, one more does not.
	v, err := FromNativeStrict(nest(maxNativeDepth))
	if err != nil {
		t.Fatalf("FromNativeStrict(%d nested slices) failed: %v", maxNativeDepth, err)
	}
	depth := 0
	for {
		l, lerr := AsList(v)
		if lerr != nil {
			break
		}
		v = l.Get(0)
		depth++
	}
	if s, serr := AsString(v); depth != maxNativeDepth || serr != nil || s != "leaf" {
		t.Errorf("%d nested slices lifted to %d nested Lists around %s, want %d around 'leaf'", maxNativeDepth, depth, bridgeLifted(v), maxNativeDepth)
	}
	if code, _ := bridgeRefusal(t, nest(maxNativeDepth+1)); code != "evaluation_limit" {
		t.Errorf("FromNativeStrict(%d nested slices) = [%s], want evaluation_limit", maxNativeDepth+1, code)
	}
}
