package native

import "testing"

// Seam-7 coverage for pad.go's word handlers (design/TEST-SEAMS.10.md):
// the error arm is driven with a crafted argument and paired with a
// positive call. join's are pure's (pure/go/list_test.go).

func TestSeam7PadHandlers(t *testing.T) {
	r := seam5Reg(t)
	lst := NewList([]Value{NewString("a")})

	// Positive: default width.
	if _, err := padDefaultHandler([]Value{lst}, nil, nil, r); err != nil {
		t.Fatalf("padDefaultHandler positive: %v", err)
	}

	// Positive: explicit width.
	if _, err := padWidthHandler([]Value{NewInteger(3), lst}, nil, nil, r); err != nil {
		t.Fatalf("padWidthHandler positive: %v", err)
	}

	// Negative: width not a concrete integer.
	if _, err := padWidthHandler([]Value{NewString("x"), lst}, nil, nil, r); err == nil {
		t.Fatal("expected pad width integer error")
	}
}
