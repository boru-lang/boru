package native

import (
	"strings"
	"testing"
)

// Seam-7 coverage for native_const.go (design/TEST-SEAMS.10.md).

func TestSeam7ConstHandler(t *testing.T) {
	r := seam5Reg(t)

	// Positive: a scalar mints a singleton and returns tagged value.
	out, err := constHandler([]Value{NewInteger(1)}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("constHandler positive: %v / %v", out, err)
	}

	// Negative: a mutable Store cannot pin a value.
	if _, err := constHandler([]Value{NewStore(TStore)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "Store") {
		t.Fatalf("expected mutable-Store error, got %v", err)
	}

	// Negative: a non-concrete (type-literal) value is declined.
	if _, err := constHandler([]Value{NewTypeLiteral(TInteger)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "concrete") {
		t.Fatalf("expected concrete-value error, got %v", err)
	}
}
