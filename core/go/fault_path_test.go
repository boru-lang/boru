package core

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// attributeN attributes err through n levels, the innermost first:
// level 0 is `L0`, the outermost `L<n-1>`.
func attributeN(err error, n int) error {
	for i := 0; i < n; i++ {
		err = Attribute(err, fmt.Sprintf("L%d", i))
	}
	return err
}

// A fault short of the limit reads as the errors wrapping errors it
// replaced; one attributed past it keeps its outermost levels and an
// elision, at every level on the way out; and it unwraps to the fault.
func TestAttributeKeepsTheOutermostLevels(t *testing.T) {
	fault := errors.New("bottom")

	// Short of the limit, the text is fmt.Errorf's, level for level.
	want := fault
	for i := 0; i < 3; i++ {
		want = fmt.Errorf("L%d: %w", i, want)
	}
	if got := attributeN(fault, 3).Error(); got != want.Error() {
		t.Fatalf("three levels: %q, want %q", got, want.Error())
	}
	// Exactly at the limit nothing is elided.
	full := attributeN(fault, maxFaultPath).Error()
	if strings.Contains(full, faultPathElided) || strings.Count(full, ": ") != maxFaultPath {
		t.Fatalf("%d levels: %q, want every level and no elision", maxFaultPath, full)
	}

	// Past it: the outermost maxFaultPath-1, the elision, then the fault.
	for _, n := range []int{maxFaultPath + 1, 1000} {
		got := attributeN(fault, n).Error()
		var parts []string
		for i := n - 1; i > n-maxFaultPath; i-- {
			parts = append(parts, fmt.Sprintf("L%d", i))
		}
		parts = append(parts, faultPathElided, "bottom")
		if w := strings.Join(parts, ": "); got != w {
			t.Fatalf("%d levels:\n got %q\nwant %q", n, got, w)
		}
	}

	// The fault is beneath every level, for errors.Is and errors.As, and a
	// refusal attributed stays one.
	if err := attributeN(fault, 1000); !errors.Is(err, fault) {
		t.Fatalf("errors.Is lost the fault under 1000 levels: %v", err)
	}
	refusal := ValueTooDeep("canon")
	var be *BoruError
	if err := attributeN(refusal, 1000); !errors.As(err, &be) || be != refusal || !IsValueTooDeep(err) {
		t.Fatalf("errors.As lost the refusal under 1000 levels: %v", err)
	}
	// Errors are shared: attributing one again leaves it as it was.
	inner := attributeN(fault, 2)
	before := inner.Error()
	_ = Attribute(inner, "outer")
	if inner.Error() != before {
		t.Fatalf("a level added wrote the error it was added to: %q, was %q", inner.Error(), before)
	}

	// No fault, no attribution.
	if err := Attribute(nil, "L0"); err != nil {
		t.Fatalf("Attribute(nil) = %v, want nil", err)
	}
}

// A fault attributed through levels nested deep costs the same at each: its
// attribution never holds more than maxFaultPath levels, and its text
// stays short. Written as errors wrapping errors, a fault under 16,000
// nested `each` loops took 3.9 GB, and one under 32,000 ended the process.
func TestAttributeDeepIsBounded(t *testing.T) {
	err := errors.New("bottom")
	for i := 0; i < 200_000; i++ {
		err = Attribute(err, "each: element 0")
		if a := err.(*attributedFault); len(a.path) > maxFaultPath {
			t.Fatalf("level %d holds %d levels, want at most %d", i, len(a.path), maxFaultPath)
		}
	}
	if n := len(err.Error()); n > maxFaultPath*len("each: element 0: ")+len("bottom") {
		t.Fatalf("the text of 200,000 levels is %d bytes", n)
	}
}
