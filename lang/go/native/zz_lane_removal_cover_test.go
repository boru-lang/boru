package native

import (
	"strings"
	"testing"
)

// Direct coverage for the defensive arms the compiler lane's suites used to
// reach and nothing in the interpreter delivers (design/COMPILER-LANE-
// REMOVAL.0.md §4): handler guards for operands the matcher never hands
// over and ReturnsFns asked without a registry. Every negative row has its
// positive twin beside it, per lang/go/CLAUDE.md.

// parse over a Function-family value with no FnDefInfo payload: under
// analysis a carrier degrades to dynamic(Any); a concrete one — only a
// crafted value — is refused.
func TestParseFnExpandRefusesACraftedFunction(t *testing.T) {
	r := w9Reg(t)
	crafted := NewValueRaw(TFunction, IntPayload{N: 1})
	src := NewString("x")
	if _, err := parseFnExpand(crafted, []Value{crafted, src}, r); err == nil ||
		!strings.Contains(err.Error(), "not a usable function value") {
		t.Fatalf("a crafted fn value: %v, want the parse_error refusal", err)
	}
	defer r.Check.Begin()()
	out, err := parseFnExpand(NewCarrier(TFunction), []Value{NewCarrier(TFunction), src}, r)
	if err != nil || len(out) != 1 || !IsDynamic(&out[0]) {
		t.Fatalf("a fn carrier under analysis: %v / %v, want dynamic(Any)", out, err)
	}
}

// ReturnsFns asked without a registry answer the word's declared carrier;
// with one they model the receiver.
func TestReturnsFnsWithoutARegistry(t *testing.T) {
	if out := patrunNewReturns(nil, nil); len(out) != 1 || !out[0].Carrier() || !out[0].Parent().Equal(TPatrun) {
		t.Fatalf("patrunNewReturns(nil) = %v, want a Patrun carrier", out)
	}
}
