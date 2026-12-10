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
// (design/TEST-SEAMS.10.md). unify's fold and pop's and shift's narrower
// are pure's, and are tested there (pure/go/unify_test.go,
// listops_test.go).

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
