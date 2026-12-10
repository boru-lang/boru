package native

import (
	"strings"
	"testing"
)

// Seam-7 coverage for listops.go (push/pop/unshift/shift, plain + flex)
// (design/TEST-SEAMS.10.md). The Boolean words' edge arms moved with them
// to pure/go (boolean_test.go).

func TestB3PushUnshiftAdoptError(t *testing.T) {
	r := seam5Reg(t)
	lst := NewList([]Value{NewInteger(1)})
	// An empty FlexList contains flex but has no concrete backing slice, so
	// AdoptIntoNode (immutable snapshot) fails.
	emptyFlex := NewFlexList(nil)
	if _, err := pushHandler([]Value{emptyFlex, lst}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "push") {
		t.Fatalf("push: expected AdoptIntoNode error, got %v", err)
	}
	if _, err := unshiftHandler([]Value{emptyFlex, lst}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "unshift") {
		t.Fatalf("unshift: expected AdoptIntoNode error, got %v", err)
	}
	// Positive pair: pushing a plain element works.
	out, err := pushHandler([]Value{NewInteger(9), lst}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("push positive: unexpected %v / %v", out, err)
	}
}

func TestB3FlexReceiverErrors(t *testing.T) {
	r := seam5Reg(t)
	notFlex := NewList([]Value{NewInteger(1)})
	elem := NewInteger(9)
	if _, err := pushFlexHandler([]Value{elem, notFlex}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "expected a FlexList") {
		t.Fatalf("pushFlex: expected FlexList receiver error, got %v", err)
	}
	if _, err := popFlexHandler([]Value{notFlex}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "expected a FlexList") {
		t.Fatalf("popFlex: expected FlexList receiver error, got %v", err)
	}
	if _, err := unshiftFlexHandler([]Value{elem, notFlex}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "expected a FlexList") {
		t.Fatalf("unshiftFlex: expected FlexList receiver error, got %v", err)
	}
	if _, err := shiftFlexHandler([]Value{notFlex}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "expected a FlexList") {
		t.Fatalf("shiftFlex: expected FlexList receiver error, got %v", err)
	}
}

func TestB3FlexAdoptError(t *testing.T) {
	r := seam5Reg(t)
	flexRecv := NewFlexList([]Value{NewInteger(1)})
	// A list containing an empty list: AdoptIntoFlex recurses into the empty
	// inner list, whose FlexDeepCopy fails.
	badElem := NewList([]Value{NewList(nil)})
	if _, err := pushFlexHandler([]Value{badElem, flexRecv}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "push") {
		t.Fatalf("pushFlex: expected AdoptIntoFlex error, got %v", err)
	}
	if _, err := unshiftFlexHandler([]Value{badElem, NewFlexList([]Value{NewInteger(1)})}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "unshift") {
		t.Fatalf("unshiftFlex: expected AdoptIntoFlex error, got %v", err)
	}
}
