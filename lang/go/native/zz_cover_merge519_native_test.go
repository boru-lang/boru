package native

import "testing"

// TestMerge519CloneReturnsTypeLiteral pins clone's check residual for a type
// VALUE (NUR323): CloneValue shares a type literal, so the clone is a type,
// and the residual is its Type carrier — never a carrier of the node's Parent
// (the Integer node's Parent is Number, which would admit `add`). The
// negative twin is a plain value, whose residual is a carrier of its own type.
func TestMerge519CloneReturnsTypeLiteral(t *testing.T) {
	out := cloneReturnsFn([]Value{NewTypeLiteral(TInteger)}, nil)
	if len(out) != 1 || !out[0].Carrier() || !out[0].Parent().Equal(TType) {
		t.Fatalf("clone of a type literal must type as a Type carrier, got %v", out)
	}
	if out[0].Parent().Equal(TInteger.Parent()) {
		t.Errorf("clone of Integer must not type as its Parent %v", TInteger.Parent())
	}

	out = cloneReturnsFn([]Value{NewInteger(5)}, nil)
	if len(out) != 1 || !out[0].Carrier() || !out[0].Parent().Equal(TInteger) {
		t.Errorf("clone of 5 must type as an Integer carrier, got %v", out)
	}
}
