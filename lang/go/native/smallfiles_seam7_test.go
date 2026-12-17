package native

import (
	"testing"
)

// Wave-7 coverage for the small handler files: forloop.go parseRange,
// native_keyval.go duplicate registration, and native_definition_fn.go
// MatchFnSig's value-pattern unify-fail arm (design/TEST-SEAMS.10.md).

func TestParseRangeThreeElemErrors(t *testing.T) {
	// case 3, bad start (elems[0]).
	if _, _, _, err := parseRange([]Value{NewString("x"), NewInteger(10), NewInteger(2)}); err == nil {
		t.Fatal("parseRange([x,10,2]): expected start error")
	}
	// case 3, bad end (elems[1]).
	if _, _, _, err := parseRange([]Value{NewInteger(1), NewString("y"), NewInteger(2)}); err == nil {
		t.Fatal("parseRange([1,y,2]): expected end error")
	}
	// Positive pair: a valid 3-element range decodes.
	start, end, step, err := parseRange([]Value{NewInteger(1), NewInteger(9), NewInteger(2)})
	if err != nil || start != 1 || end != 9 || step != 2 {
		t.Fatalf("parseRange([1,9,2]) = %d,%d,%d / %v", start, end, step, err)
	}
}

func TestMatchFnSigValuePatternUnifyFail(t *testing.T) {
	r := b2Reg(t)
	// A fn with a value-pattern param `3` (an Integer literal, not a Map)
	// takes MatchFnSig's else branch; an argument of 4 fails to unify.
	fn, err := b2Run(r, "fn [[3] [Any] [1]]")
	if err != nil || len(fn) != 1 {
		t.Fatalf("could not build value-pattern fn: %v / %v", fn, err)
	}
	if sig := MatchFnSig(fn[0], []Value{NewInteger(4)}); sig != nil {
		t.Fatal("MatchFnSig(4) against pattern 3 should not match")
	}
	// Positive pair: the exact value unifies.
	if sig := MatchFnSig(fn[0], []Value{NewInteger(3)}); sig == nil {
		t.Fatal("MatchFnSig(3) against pattern 3 should match")
	}
}
