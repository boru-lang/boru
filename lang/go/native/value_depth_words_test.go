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
// made up at the limit is not the program's (NUR535). `istype` searches its
// argument for a type; `const` keys a singleton by its canon. (The array
// words that compare their elements by deq, `ArrayUtil.unique`, `member`
// and `indices`, are pure's: pure/go/array_depth_test.go.)
func TestWordsThatWalkTheirArgument(t *testing.T) {
	r := w9Reg(t)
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
