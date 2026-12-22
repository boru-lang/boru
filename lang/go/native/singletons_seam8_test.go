package native

import (
	"testing"
)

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
