package native

import "testing"

// Seam-7 coverage for the check-mode narrowers and helpers in
// native_stack.go and native_definition_helpers.go
// (design/TEST-SEAMS.10.md). unify's fold, pop's and shift's narrower
// and ApdUnaryNative, which boru:math-util builds its words with, are
// pure's, and are tested there (pure/go/unify_test.go, listops_test.go,
// arithmetic_test.go).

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
