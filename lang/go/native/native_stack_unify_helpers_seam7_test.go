package native

import (
	"math"
	"strings"
	"testing"

	"github.com/cockroachdb/apd/v3"
)

// Seam-7 coverage for the check-mode narrowers and helpers in
// native_stack.go and native_definition_helpers.go, and for pure's
// ApdUnaryNative as lang builds its math words with it
// (design/TEST-SEAMS.10.md). unify's fold is pure's, and is tested there
// (pure/go/unify_test.go).

func TestSeam7StackCheckNarrowers(t *testing.T) {
	r := seam5Reg(t)

	// pickCheckFullStack: empty stack → Any element.
	if got := pickCheckFullStack(nil, nil, r); len(got) != 1 || !got[0].Parent().ConformsTo(TAny) {
		t.Fatalf("pickCheckFullStack empty: %v", got)
	}
	// Homogeneous stack keeps the common type.
	hom := []Value{NewInteger(1), NewInteger(2)}
	if got := pickCheckFullStack(nil, hom, r); !got[len(got)-1].Parent().ConformsTo(TInteger) {
		t.Fatalf("pickCheckFullStack homogeneous: %v", got[len(got)-1].Parent())
	}
	// A stack whose common ancestor widens to Any breaks the loop early.
	mixed := []Value{NewInteger(1), NewMap(NewOrderedMap()), NewList(nil)}
	if got := pickCheckFullStack(nil, mixed, r); !got[len(got)-1].Parent().ConformsTo(TAny) {
		t.Fatalf("pickCheckFullStack mixed: %v", got[len(got)-1].Parent())
	}

	// rollCheckFullStack: empty → nil.
	if got := rollCheckFullStack(nil, nil, r); got != nil {
		t.Fatalf("rollCheckFullStack empty must be nil, got %v", got)
	}
	if got := rollCheckFullStack(nil, hom, r); len(got) != 2 {
		t.Fatalf("rollCheckFullStack: %v", got)
	}
}

func TestSeam7ListEdgeElemReturns(t *testing.T) {
	r := seam5Reg(t)
	popNarrow := listEdgeElemReturns(true)
	shiftNarrow := listEdgeElemReturns(false)

	// Wrong arity → fallback.
	if got := popNarrow(nil, r); len(got) != 2 || !got[1].Parent().ConformsTo(TAny) {
		t.Fatalf("pop narrow arity fallback: %v", got)
	}
	// Non-concrete arg → fallback.
	if got := popNarrow([]Value{NewTypeLiteral(TList)}, r); !got[1].Parent().ConformsTo(TAny) {
		t.Fatalf("pop narrow non-concrete fallback: %v", got)
	}
	// Empty list → fallback.
	if got := popNarrow([]Value{NewList(nil)}, r); !got[1].Parent().ConformsTo(TAny) {
		t.Fatalf("pop narrow empty fallback: %v", got)
	}
	// Undefined edge element → fallback.
	u := NewInteger(1)
	SetUndefined(&u, true)
	if got := popNarrow([]Value{NewList([]Value{u})}, r); !got[1].Parent().ConformsTo(TAny) {
		t.Fatalf("pop narrow undefined fallback: %v", got)
	}
	// Any-typed edge element → fallback.
	if got := shiftNarrow([]Value{NewList([]Value{NewDynamicCarrier(TAny)})}, r); !got[1].Parent().ConformsTo(TAny) {
		t.Fatalf("shift narrow Any fallback: %v", got)
	}
	// Dynamic (but typed) edge element propagates its gradual claim.
	got := popNarrow([]Value{NewList([]Value{NewDynamicCarrier(TInteger)})}, r)
	if !got[1].Parent().ConformsTo(TInteger) || !IsDynamic(&got[1]) {
		t.Fatalf("pop narrow dynamic element: %v dyn=%v", got[1].Parent(), IsDynamic(&got[1]))
	}
	// Concrete edge element narrows to its type.
	if got := popNarrow([]Value{NewList([]Value{NewInteger(9)})}, r); !got[1].Parent().ConformsTo(TInteger) {
		t.Fatalf("pop narrow concrete element: %v", got[1].Parent())
	}
}

func TestSeam7ApdUnaryBigError(t *testing.T) {
	r := seam5Reg(t)
	// Build an apd-backed unary word; the BigInteger/BigDecimal sigs use
	// bigHandler, whose apd-error arm we drive with sqrt of a negative.
	nf := ApdUnaryNative("t-sqrt", math.Sqrt, (*apd.Context).Sqrt)
	bigHandler := nf.Signatures[2].Impl.(*GoImpl).Handler

	neg, err := seam5Run(r, `-0d4`)
	if err != nil || len(neg) == 0 {
		t.Fatalf("build negative bigint: %v / %v", neg, err)
	}
	if _, err := bigHandler([]Value{neg[len(neg)-1]}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "t-sqrt") {
		t.Fatalf("expected apd sqrt error, got %v", err)
	}

	// Positive: sqrt of a positive Big value succeeds.
	pos, err := seam5Run(r, `0d4`)
	if err != nil || len(pos) == 0 {
		t.Fatalf("build positive bigint: %v / %v", pos, err)
	}
	if _, err := bigHandler([]Value{pos[len(pos)-1]}, nil, nil, r); err != nil {
		t.Fatalf("apd sqrt positive: %v", err)
	}
}

func TestSeam7DefStackOnly(t *testing.T) {
	// A /s-modified word name is stack-only.
	if !defStackOnly(NewWordModified("foo", -1, true, false)) {
		t.Fatal("ForceStack word must be stack-only")
	}
	// A plain word name is not.
	if defStackOnly(NewWord("foo")) {
		t.Fatal("plain word must not be stack-only")
	}
	// A non-word value is not.
	if defStackOnly(NewInteger(1)) {
		t.Fatal("non-word must not be stack-only")
	}
}
