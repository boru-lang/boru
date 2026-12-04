package native

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// depthList is 1 inside n lists: n levels for a walk to enter.
func depthList(n int) Value {
	v := NewInteger(1)
	for i := 0; i < n; i++ {
		v = NewList([]Value{v})
	}
	return v
}

// A word whose answer is a walk of its argument answers for a value at the
// bound, and raises the walk's refusal for one nested past it: an answer
// made up at the limit is not the program's (NUR535). `ArrayUtil.unique`,
// `member` and `indices` compare their elements by deq; `istype` searches
// its argument for a type; `const` keys a singleton by its canon.
func TestWordsThatWalkTheirArgument(t *testing.T) {
	r := w9Reg(t)
	one := func(v Value) Value { return NewList([]Value{v}) }
	// n is the length of the list a word answered, or -1.
	n := func(out []Value) int {
		if len(out) != 1 {
			return -1
		}
		l, err := RequireConcreteList(out[0], "test")
		if err != nil {
			return -1
		}
		return l.Len()
	}
	words := []struct {
		name string
		run  func(v Value) ([]Value, error)
		ok   func(out []Value) bool // the answer for a value at the bound
	}{
		{"istype", func(v Value) ([]Value, error) {
			return istypeHandler([]Value{v}, nil, nil, r)
		}, func(out []Value) bool {
			if len(out) != 1 {
				return false
			}
			b, err := AsBoolean(out[0])
			return err == nil && !b
		}},
		{"unique", func(v Value) ([]Value, error) {
			return uniqueHandler([]Value{NewList([]Value{v, v})}, nil, nil, r)
		}, func(out []Value) bool { return n(out) == 1 }},
		{"member", func(v Value) ([]Value, error) {
			return memberHandler([]Value{one(v), one(v)}, nil, nil, r)
		}, func(out []Value) bool {
			if n(out) != 1 {
				return false
			}
			l, _ := RequireConcreteList(out[0], "test")
			b, err := AsBoolean(l.Get(0))
			return err == nil && b
		}},
		{"indices", func(v Value) ([]Value, error) {
			return indicesHandler([]Value{one(v), one(v)}, nil, nil, r)
		}, func(out []Value) bool {
			if n(out) != 1 {
				return false
			}
			l, _ := RequireConcreteList(out[0], "test")
			i, err := AsInteger(l.Get(0))
			return err == nil && i == 0
		}},
		{"const", func(v Value) ([]Value, error) {
			return constHandler([]Value{v}, nil, nil, r)
		}, func(out []Value) bool { return len(out) == 1 }},
	}

	at, past := depthList(core.MaxValueDepth), depthList(core.MaxValueDepth+1)
	for _, w := range words {
		out, err := w.run(at)
		if err != nil || !w.ok(out) {
			t.Errorf("%s at the bound: %v, %v; want its answer", w.name, out, err)
		}
		if out, err := w.run(past); !core.IsValueTooDeep(err) {
			t.Errorf("%s one past the bound: %v, %v; want the refusal", w.name, out, err)
		}
	}
}

// `is Type` and a child-typed `enum` answer with a type test of their
// argument, so they answer for one at the bound and raise the walk's
// refusal for one nested past it, not a plain no (NUR535).
func TestTypeWordsThatWalkTheirArgument(t *testing.T) {
	r := w9Reg(t)
	// shape is a record shape levels maps deep whose deepest field is a
	// type: the walk enters each map inside the outermost.
	shape := func(levels int) Value {
		v := NewTypeLiteral(core.TInteger)
		for i := 0; i < levels; i++ {
			m := NewOrderedMap()
			m.Set("k", v)
			v = NewMap(m)
		}
		return v
	}
	isType := func(v Value) ([]Value, error) {
		return isHandler([]Value{NewTypeLiteral(core.TType), v}, nil, nil, r)
	}
	if out, err := isType(shape(core.MaxValueDepth + 1)); err != nil || len(out) != 1 {
		t.Errorf("is Type at the bound: %v, %v; want true", out, err)
	} else if b, _ := AsBoolean(out[0]); !b {
		t.Errorf("is Type at the bound: %v; want true", out)
	}
	if out, err := isType(shape(core.MaxValueDepth + 2)); !core.IsValueTooDeep(err) {
		t.Errorf("is Type one past the bound: %v, %v; want the refusal", out, err)
	}

	// enum checks each element against the list's child type.
	enumOf := func(levels int) ([]Value, error) {
		list := NewTypedListWithElements(depthListTypeOf(levels), []Value{depthList(levels)})
		return enumHandler([]Value{list}, nil, nil, r)
	}
	if out, err := enumOf(core.MaxValueDepth); err != nil || len(out) != 1 {
		t.Errorf("enum at the bound: %v, %v; want the enum", short(out, err), err)
	}
	if out, err := enumOf(core.MaxValueDepth + 1); !core.IsValueTooDeep(err) {
		t.Errorf("enum one past the bound: %v; want the refusal", short(out, err))
	}
}
