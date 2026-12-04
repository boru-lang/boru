package core

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

// payloadStringer is a Go value with a String of its own: fmt calls it, and
// so does the walk.
type payloadStringer struct{ N int }

func (p payloadStringer) String() string { return fmt.Sprintf("stringer<%d>", p.N) }

// payloadShape is a host body with a field of every kind the printer
// tells apart: what holds a Value and what cannot, exported and not.
type payloadShape struct {
	A      int
	b      string
	V      Value
	v      Value
	Self   *payloadShape
	T      *Type
	NoType *Type
	Any    any
	ByName map[string]Value
	ByInt  map[int]Value
	ByUint map[uint8]any
	ByPair map[[2]int]Value
	Seq    []Value
	Arr    [2]Value
	Fn     func()
	Ch     chan int
	Str    payloadStringer
	Err    error
	Dur    time.Duration
	Plain  map[string]int
	Nil    *int
}

// goTextOf is payloadText for a Go value that is not a Payload.
func goTextOf(w *render, x any) string {
	var b strings.Builder
	w.goText(&b, reflect.ValueOf(x), true)
	return b.String()
}

// A payload the kernel has no spelling for prints as fmt's %v prints it.
// The walk renders it itself, to count the Values it holds, and what it
// writes is fmt's text wherever fmt can be asked: every case here is
// compared with fmt's own output.
func TestPayloadTextIsFmts(t *testing.T) {
	m := NewOrderedMap()
	m.Set("k", NewInteger(1))
	shape := payloadShape{
		A: 7, b: "bb",
		V: NewList([]Value{NewInteger(1), NewString("x")}), v: NewInteger(3),
		T: TInteger, Any: NewMap(m),
		ByName: map[string]Value{"z": NewInteger(1), "a": NewString("q")},
		ByInt:  map[int]Value{10: NewInteger(1), 9: NewInteger(2), -1: NewInteger(3)},
		ByUint: map[uint8]any{200: 1, 3: NewInteger(4)},
		ByPair: map[[2]int]Value{{3, 4}: NewInteger(2), {1, 2}: NewInteger(1)},
		Seq:    []Value{NewInteger(1), NewAtom("a")},
		Arr:    [2]Value{NewInteger(1), NewNone()},
		Fn:     func() {}, Ch: make(chan int),
		Str: payloadStringer{4}, Err: errors.New("boom"), Dur: time.Second,
		Plain: map[string]int{"b": 2, "a": 1},
	}
	shape.Self = &shape
	cases := []any{
		shape, &shape,
		ExtensionPayload{Body: shape}, ExtensionPayload{Body: &shape},
		IntPayload{N: 1}, StrPayload{S: "s"}, ListPayload{}, MapPayload{M: m},
		&StoreInstanceInfo{
			TypeName: "Ideal/Store",
			Data:     map[string]Value{"b": NewInteger(2), "a": NewList([]Value{NewInteger(1)})},
			Deleted:  map[string]bool{"x": true},
		},
		TableData{}, ErrorInfo{Message: "m"},
		[]any{1, "a", nil, NewInteger(2), []any{NewString("s")}},
		map[string]any{"a": nil, "b": NewInteger(1)},
		payloadStringer{1}, (*payloadShape)(nil), struct{ X any }{},
		[]Value(nil), map[string]Value(nil), [0]Value{},
		map[float64]Value{1.5: NewInteger(1), 2.5: NewInteger(2)},
		// Float keys in fmt's order, which is not their text's, and a NaN
		// key — first, and not equal to itself, so its entry is read where
		// the map holds it.
		map[float64]Value{2.5: NewInteger(1), -1: NewInteger(2), 10: NewInteger(3), math.NaN(): NewInteger(42)},
		map[float32]Value{10: NewInteger(1), 9.5: NewInteger(2)},
		map[any]Value{math.NaN(): NewInteger(7)},
	}
	for i, c := range cases {
		var w render
		var got string
		if p, ok := c.(Payload); ok {
			got = w.payloadText(p)
		} else {
			got = goTextOf(&w, c)
		}
		if want := fmt.Sprintf("%v", c); got != want {
			t.Errorf("case %d (%T):\n got  %s\n want %s", i, c, got, want)
		}
		if w.over {
			t.Errorf("case %d (%T): the walk stopped at the limit", i, c)
		}
	}

	// No payload at all prints as fmt prints nil.
	var w render
	if got, want := w.payloadText(nil), fmt.Sprintf("%v", nil); got != want {
		t.Errorf("payloadText(nil) = %q, want %q", got, want)
	}
}

// A payload that holds no Value is fmt's from the start — the one call
// equality made before there was a count, and what it costs: equality of
// two floats falls here.
func TestPayloadTextOfAPlainPayloadIsOneCall(t *testing.T) {
	// (A map's payload holds its entries behind a pointer, which fmt prints
	// as an address: it reaches no Value there.)
	plain := []any{IntPayload{N: 1}, FloatPayload{F: 1.5}, StrPayload{S: "s"}, MapPayload{}, &payloadStringer{N: 2}}
	for _, p := range plain {
		if goPayloadHoldsValue(reflect.TypeOf(p)) {
			t.Errorf("%T is taken to hold a Value", p)
		}
	}
	// A pointer is asked for what it points to: fmt prints that.
	holds := []any{&StoreInstanceInfo{}, ExtensionPayload{}, &payloadShape{}, ListPayload{}}
	for _, p := range holds {
		if !goPayloadHoldsValue(reflect.TypeOf(p)) {
			t.Errorf("%T is taken to hold no Value", p)
		}
	}
	// What it costs is the two prints, measured beside them (the count of
	// fmt's own allocations is the runtime's to change; one of slack is for
	// its pool, which the race detector empties at random).
	a, b := NewFloat(1.5), NewFloat(1.5)
	pa, pb := a.Data(), b.Data()
	direct := testing.AllocsPerRun(100, func() { _ = fmt.Sprintf("%v", pa) == fmt.Sprintf("%v", pb) })
	if got := testing.AllocsPerRun(100, func() { _ = ValuesEqual(a, b) }); got > direct+1 {
		t.Errorf("ValuesEqual of two floats allocates %v times, where the two prints allocate %v", got, direct)
	}
}

// What fmt cannot be asked: Go data that holds itself. fmt walks it until
// the Go stack ends; the walk counts a level of Go data like a level of a
// value, and stops.
func TestPayloadTextCountsGoData(t *testing.T) {
	self := map[string]any{"n": 1}
	self["self"] = self
	var w render
	if depthRefused(func() { goTextOf(&w, self) }) != true || !w.over {
		t.Fatal("a Go map that holds itself was printed without the walk stopping")
	}

	// And through a value: a host body that holds itself, printed.
	host := NewValueRaw(TIdeal, ExtensionPayload{Body: self})
	if got := host.String(); got != ValueTooDeepText() {
		t.Errorf("String of a host body that holds itself = %.80q, want the marker", got)
	}
	if _, err := StringStrict(host); !IsValueTooDeep(err) {
		t.Errorf("StringStrict error = %v, want the refusal", err)
	}

	// Go data that ends is printed, nested as it is.
	nested := map[string]any{"in": map[string]any{"v": NewInteger(1)}}
	var u render
	if got, want := goTextOf(&u, nested), fmt.Sprintf("%v", nested); got != want || u.over {
		t.Errorf("nested Go data = %q, want %q", got, want)
	}
}

// goTypeHoldsValue is what sends a Go value to the walk or to fmt: a Value,
// an interface, or a composite of one.
func TestGoTypeHoldsValue(t *testing.T) {
	holds := []any{
		Value{}, &Value{}, []Value{}, [1]Value{}, map[string]Value{}, map[Value]int{},
		[]any{}, struct{ X any }{}, struct{ V Value }{}, payloadShape{}, [][]Value{},
	}
	for _, x := range holds {
		if !goTypeHoldsValue(reflect.TypeOf(x)) {
			t.Errorf("%T is taken to hold no Value", x)
		}
	}
	// Asked again, the answer is the remembered one.
	if !goTypeHoldsValue(reflect.TypeOf(payloadShape{})) {
		t.Error("the remembered answer for payloadShape changed")
	}
	plain := []any{
		1, "s", 1.5, true, []int{}, map[string]int{}, struct{ A, B int }{}, time.Second,
		&payloadShape{}, func() {}, make(chan int), [3]string{},
	}
	for _, x := range plain {
		if goTypeHoldsValue(reflect.TypeOf(x)) {
			t.Errorf("%T is taken to hold a Value", x)
		}
	}
}
