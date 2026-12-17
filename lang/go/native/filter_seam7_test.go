package native

import (
	"strings"
	"testing"
)

// Seam-7 coverage for filter's callback and lens forms as programs of the
// whole language (design/TEST-SEAMS.10.md); filter is pure's
// (pure/go/filter_test.go).

func TestB3FilterCallbackNonBoolean(t *testing.T) {
	r := seam5Reg(t)
	// filterHandler: callback returns a non-boolean -> keep=false path.
	out, err := seam5Run(r, `filter ([p:Any] => [p]) [1 2 3]`)
	if err != nil {
		t.Fatalf("filter non-boolean callback: unexpected error %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("expected one residual, got %v", out)
	}
	lst, aerr := AsList(out[0])
	if aerr != nil || lst.Len() != 0 {
		t.Fatalf("expected empty list (all dropped), got %v", out[0])
	}
}

// TestB3FilterReachApplyError covers the lens-form ApplyReach failure arms:
// a reach that can't apply to an element (dot on an Integer) surfaces the
// error, wrapped per-element (list) and per-key (map).
func TestB3FilterReachApplyError(t *testing.T) {
	// List branch: element error wrapping.
	if _, err := seam5Run(seam5Reg(t), `filter $.foo [1 2 3]`); err == nil ||
		!strings.Contains(err.Error(), "filter: element 0:") {
		t.Fatalf("filterReach list: expected element error, got %v", err)
	}
	// Map branch: key error wrapping.
	if _, err := seam5Run(seam5Reg(t), `filter $.foo {x:1 y:2}`); err == nil ||
		!strings.Contains(err.Error(), `filter: key "x":`) {
		t.Fatalf("filterReach map: expected key error, got %v", err)
	}
	// Positive pair: a lens that applies cleanly keeps the truthy entries.
	out, err := seam5Run(seam5Reg(t), `filter $.a [{a:true} {a:false}]`)
	if err != nil || len(out) != 1 {
		t.Fatalf("filterReach positive: unexpected %v / %v", out, err)
	}
}
