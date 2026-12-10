package native

// The sites where a unification is one test among others took its no for a
// pair nested past the depth bound and went on (NUR535): a write into a
// typed container, and a merge's re-tag, were a type error that named the
// marker on both sides; and `is` read a container it had been handed back
// unchanged, so a flex map that holds itself was no member of `{:Any}`. A
// child class's field against its parent's, which was a field that cannot
// expand it, is pure's (pure/go/refine_depth_test.go).

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

func TestTypedWriteRefusedPastBound(t *testing.T) {
	r := w9Reg(t)
	past := func(leaf int64) Value { return leafList(core.MaxValueDepth+1, NewInteger(leaf)) }
	typed := func(elem Value) Value {
		list := NewList(nil)
		return core.MintElemTyped(&list, &elem)
	}
	deep := typed(past(1))
	// The write's unification, and a merged container's re-tag, are
	// refused, each counted once.
	if !refusedWith(func() error { _, err := d2AdoptTyped(r, deep, past(1), "push"); return err }) {
		t.Error("a write past the bound: want the refusal, counted once")
	}
	if !refusedWith(func() error {
		_, err := d2ReTagContainer(r, deep, NewList([]Value{past(1)}), "merge")
		return err
	}) {
		t.Error("a re-tag past the bound: want the refusal, counted once")
	}
	// At the bound the write is read to its end.
	if _, err := d2AdoptTyped(r, typed(leafList(core.MaxValueDepth, NewInteger(1))), leafList(core.MaxValueDepth, NewInteger(1)), "push"); err != nil {
		t.Errorf("a write at the bound: %v", err)
	}
	// A value that does not conform is the type error, either way.
	ints := typed(NewTypeLiteral(TInteger))
	if _, err := d2AdoptTyped(r, ints, NewString("a"), "push"); err == nil || core.IsValueTooDeep(err) ||
		!strings.Contains(err.Error(), "does not conform to element type Integer") {
		t.Errorf("a write that does not conform: %v, want the type error", err)
	}
	if _, err := d2ReTagContainer(r, ints, NewList([]Value{NewString("a")}), "merge"); err == nil || core.IsValueTooDeep(err) ||
		!strings.Contains(err.Error(), "does not conform to element type Integer") {
		t.Errorf("a re-tag that does not conform: %v, want the type error", err)
	}
}

func TestIsSelfHoldingMap(t *testing.T) {
	for src, want := range map[string]bool{
		`def m (flex {a:1}) m set 'self' m drop m is {:Any}`:     true,
		`def m (flex {a:1}) m set 'self' m drop [m] is [:Any]`:   true,
		`def m (flex {a:1}) m set 'self' m drop m is {:Integer}`: false,
	} {
		out, err := w9Run(t, w9Reg(t), src)
		if err != nil || len(out) != 1 {
			t.Errorf("%s: %v, %v", src, out, err)
			continue
		}
		if got, berr := AsBoolean(out[0]); berr != nil || got != want {
			t.Errorf("%s = %v, want %v", src, out[0], want)
		}
	}
	// A list nested past the bound is rebuilt at every level, read, and
	// refused.
	if _, err := w9Run(t, w9Reg(t), `def x 1 for [0 10001] [ def x [x] ] x is [:Any]`); !core.IsValueTooDeep(err) {
		t.Errorf("x is [:Any] past the bound: %v, want the refusal", err)
	}
}
