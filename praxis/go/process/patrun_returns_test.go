package process

import (
	"testing"

	content "github.com/boru-lang/boru/basic/go/content"
)

// Direct coverage for the defensive arms the compiler lane's suites used to
// reach and nothing in the interpreter delivers (design/COMPILER-LANE-
// REMOVAL.0.md §4): ReturnsFns asked without a registry. Every negative
// row has its positive twin beside it, per lang/go/CLAUDE.md.

// ReturnsFns asked without a registry answer the word's declared carrier;
// with one they model the receiver.
func TestReturnsFnsWithoutARegistry(t *testing.T) {
	if out := patrunNewReturns(nil, nil); len(out) != 1 || !out[0].Carrier() || !out[0].Parent().Equal(content.TPatrun) {
		t.Fatalf("patrunNewReturns(nil) = %v, want a Patrun carrier", out)
	}
}
