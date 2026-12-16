package format

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Seam-9 coverage (W9_nativeC) for tabnas.go: OptsToMap's refusal of an
// options value it cannot convert.

func TestW9OptsToMapReject(t *testing.T) {
	// A non-map value yields nil (161.9,163.3).
	if m, _ := OptsToMap(core.NewInteger(1), "parse"); m != nil {
		t.Fatalf("OptsToMap(Integer) = %v, want nil", m)
	}
}
