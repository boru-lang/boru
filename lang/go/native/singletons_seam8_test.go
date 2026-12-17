package native

import (
	"fmt"
	"testing"
)

// --- native_temporal_await.go: parallel branch result is a single Error ---

func TestW8RunParallelBranchSingleError(t *testing.T) {
	r := w8Reg(t)
	// A body whose sub-program leaves a single Error VALUE on the stack
	// (not a raised runtime error) marks the branch as errored.
	elem := NewList([]Value{NewError(fmt.Errorf("boom"))})
	res := runParallelBranch(r, elem)
	if !res.err {
		t.Error("a branch returning a single error value should be marked errored")
	}
}

// --- native_control.go: doListReturnsFn resolves a word body ---

func TestW8DoListReturnsFnWordBody(t *testing.T) {
	r := w8Reg(t)
	if _, err := w8RunOn(t, r, `def foo [1 2]`); err != nil {
		t.Fatalf("def foo: %v", err)
	}
	// A bare-word body is resolved to its bound value (the IsWord + live
	// binding branch of the check-mode return shape).
	out := doListReturnsFn([]Value{NewWord("foo")}, r)
	if len(out) == 0 {
		t.Fatal("doListReturnsFn should return a residual shape")
	}
}

// --- native_map_iter.go: invokeBodyTop propagates a body error ---
