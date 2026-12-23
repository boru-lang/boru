package modules

import (
	"fmt"
	"testing"
)

// Coverage the compiler lane's suites carried for this package
// (design/COMPILER-LANE-REMOVAL.0.md §4): Debug.stack asked with no run in
// progress. The property shrinker's arms it carried too are boru:test's
// (praxis/go/modules/test, shrink_arms_test.go).

// Debug.stack asked with no run in progress — no engine publishes a stack
// view — answers an empty list; inside a run it answers the live stack.
func TestDebugStackWithNoRunIsEmpty(t *testing.T) {
	r, _ := debugRegistry(t)
	out, err := w4Handler(t, seam6dDebugNative(t, "debug-stack"), 0, r)
	if err != nil || len(out) != 1 || out[0].String() != "[]" {
		t.Fatalf("Debug.stack with no run: %v / %v, want [[]]", out, err)
	}
	if got := fmt.Sprint(runDebug(t, r, `1 2 Debug.stack`)); got != "[1 2 [1 2]]" {
		t.Fatalf("Debug.stack inside a run = %s, want [1 2 [1 2]]", got)
	}
}
