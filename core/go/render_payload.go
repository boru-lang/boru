package core

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// A payload the kernel has no spelling for — a store, a table's rows, a
// host's own body — prints as Go's fmt renders it: `Store(&{Ideal/Store
// map[a:1] map[] <nil> <nil> })`. fmt reaches the Values such a payload
// holds and renders each by calling Value.String, which starts a count of
// its own: a flex map that holds a store that holds the map was rendered
// again at every turn, with nothing counting, until the Go stack ended
// (NUR535). No count can be handed through fmt.
//
// So the walk renders the payload itself, as fmt's %v would, and renders
// every Value it meets on the way on its own count. What cannot hold a
// Value is still fmt's to print, so the text is fmt's own wherever the two
// can be compared (TestPayloadTextIsFmts).

// payloadText renders the payload p as fmt's %v does, the Values it holds
// rendered a level down on the walk's count.
//
// Most payloads hold none — a float, a date, a handle — and those are
// fmt's from the start: one call, as before there was a count, with no
// builder and no reflection. (Equality falls here for two scalars of a
// type the kernel does not read, so it is on a program's hot path.)
func (w *render) payloadText(p Payload) string {
	if p == nil {
		return "<nil>"
	}
	if !goPayloadHoldsValue(reflect.TypeOf(p)) {
		return fmt.Sprintf("%v", p)
	}
	var b strings.Builder
	w.goText(&b, reflect.ValueOf(p), true)
	return b.String()
}

// goPayloadHoldsValue is goTypeHoldsValue for the operand itself, where fmt
// prints what a pointer points to: a pointer to a struct, a map, a slice or
// an array holds what that holds.
func goPayloadHoldsValue(t reflect.Type) bool {
	if goTypeHoldsValue(t) {
		return true
	}
	return t.Kind() == reflect.Pointer && goTypeHoldsValue(t.Elem())
}

// goText writes the Go value f as fmt's %v would. top is fmt's depth 0: the
// operand itself, where a pointer to a struct, a map, a slice or an array
// prints what it points to, and one further in prints its address.
func (w *render) goText(b *strings.Builder, f reflect.Value, top bool) {
	if !f.IsValid() {
		b.WriteString("<nil>")
		return
	}
	// A field fmt can take as an interface is rendered by its own method.
	// For a Value, or a pointer to one, that method is String: it is the
	// call the walk makes itself.
	if f.CanInterface() {
		switch x := f.Interface().(type) {
		case Value:
			b.WriteString(w.str(x))
			return
		case *Value:
			if x == nil {
				b.WriteString("<nil>")
				return
			}
			b.WriteString(w.str(*x))
			return
		case fmt.Formatter, error, fmt.Stringer:
			fmt.Fprintf(b, "%v", x)
			return
		}
	}
	switch f.Kind() {
	case reflect.Pointer:
		if top && !f.IsNil() {
			switch f.Elem().Kind() {
			case reflect.Array, reflect.Slice, reflect.Struct, reflect.Map:
				b.WriteByte('&')
				w.goText(b, f.Elem(), false)
				return
			}
		}
		if f.IsNil() {
			b.WriteString("<nil>")
			return
		}
		b.WriteString("0x" + strconv.FormatUint(uint64(f.Pointer()), 16))
		return
	case reflect.Interface:
		w.goText(b, f.Elem(), false)
		return
	}
	// What holds no Value is fmt's to print — handed the reflect.Value, it
	// prints what that holds.
	if !goTypeHoldsValue(f.Type()) {
		fmt.Fprintf(b, "%v", f)
		return
	}
	// A level of Go data is a level of the walk: a host's map that holds
	// itself through an interface is counted like a value that does.
	if !w.enter() {
		return
	}
	defer w.leave()
	switch f.Kind() {
	case reflect.Struct:
		b.WriteByte('{')
		for i := 0; i < f.NumField(); i++ {
			if i > 0 {
				b.WriteByte(' ')
			}
			w.goText(b, f.Field(i), false)
		}
		b.WriteByte('}')
	case reflect.Map:
		b.WriteString("map[")
		for i, e := range goSortedEntries(f) {
			if i > 0 {
				b.WriteByte(' ')
			}
			w.goText(b, e.key, false)
			b.WriteByte(':')
			w.goText(b, e.val, false)
		}
		b.WriteByte(']')
	default: // reflect.Array, reflect.Slice: nothing else holds a Value
		b.WriteByte('[')
		for i := 0; i < f.Len(); i++ {
			if i > 0 {
				b.WriteByte(' ')
			}
			w.goText(b, f.Index(i), false)
		}
		b.WriteByte(']')
	}
}

// goEntry is one entry of a Go map, read where the map holds it: a key that
// is not equal to itself — a NaN — cannot be looked up again.
type goEntry struct{ key, val reflect.Value }

// goSortedEntries is the entries of the map m in the order fmt prints them,
// for the kinds of key a payload has — strings, integers and floats, a NaN
// first as fmt has it. Keys of another kind are ordered by how fmt prints
// each: a fixed order, though not always fmt's.
func goSortedEntries(m reflect.Value) []goEntry {
	entries := make([]goEntry, 0, m.Len())
	for it := m.MapRange(); it.Next(); {
		entries = append(entries, goEntry{it.Key(), it.Value()})
	}
	less := goKeyLess(m.Type().Key().Kind())
	sort.SliceStable(entries, func(i, j int) bool { return less(entries[i].key, entries[j].key) })
	return entries
}

// goKeyLess is the order of fmt's print of a map, for keys of the kind k.
func goKeyLess(k reflect.Kind) func(a, b reflect.Value) bool {
	switch k {
	case reflect.String:
		return func(a, b reflect.Value) bool { return a.String() < b.String() }
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return func(a, b reflect.Value) bool { return a.Int() < b.Int() }
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return func(a, b reflect.Value) bool { return a.Uint() < b.Uint() }
	case reflect.Float32, reflect.Float64:
		return func(a, b reflect.Value) bool {
			x, y := a.Float(), b.Float()
			if math.IsNaN(x) || math.IsNaN(y) {
				return math.IsNaN(x) && !math.IsNaN(y)
			}
			return x < y
		}
	}
	return func(a, b reflect.Value) bool { return fmt.Sprintf("%v", a) < fmt.Sprintf("%v", b) }
}

// goValueType is Value's Go type.
var goValueType = reflect.TypeOf(Value{})

// goHoldsValue remembers goTypeHoldsValue's answers: reflect.Type → bool.
var goHoldsValue sync.Map

// goTypeHoldsValue reports whether a Go value of type t can hold a Value
// that fmt would reach when it prints one: a Value itself, an interface
// (which can hold anything), or a struct, array, slice or map of one. A
// pointer inside a value is printed as its address and holds nothing —
// but a pointer to a Value, which fmt renders by String.
func goTypeHoldsValue(t reflect.Type) bool {
	if known, ok := goHoldsValue.Load(t); ok {
		return known.(bool)
	}
	holds := goTypeReachesValue(t, map[reflect.Type]bool{})
	goHoldsValue.Store(t, holds)
	return holds
}

// goTypeReachesValue is goTypeHoldsValue's search. seen holds the types on
// the way down: a type that holds itself (a slice of its own type) adds
// nothing it has not already been asked for.
func goTypeReachesValue(t reflect.Type, seen map[reflect.Type]bool) bool {
	if t == goValueType {
		return true
	}
	if seen[t] {
		return false
	}
	seen[t] = true
	switch t.Kind() {
	case reflect.Interface:
		return true
	case reflect.Pointer:
		return t.Elem() == goValueType
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			if goTypeReachesValue(t.Field(i).Type, seen) {
				return true
			}
		}
	case reflect.Array, reflect.Slice:
		return goTypeReachesValue(t.Elem(), seen)
	case reflect.Map:
		return goTypeReachesValue(t.Key(), seen) || goTypeReachesValue(t.Elem(), seen)
	}
	return false
}
