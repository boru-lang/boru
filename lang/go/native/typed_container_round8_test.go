package native

import (
	"strings"
	"testing"
)

// Codex round-8 fixes (design/TYPED-CONTAINER-TAG-RETENTION.0.md):
//
//	P1 a nested-typed flex param now recursively retags its EXISTING children in
//	   place (preserving identity), so a nested write enforces the contract at
//	   every depth — closing the round-6 limitation.
//	P2 the index-merge overloads and clone get typed check residuals.

// #1 — a write into a NESTED flex-param child enforces the inner {:T} contract,
// identically in the interpreter and compiled, with flex identity preserved.
func TestNestedFlexParamEnforced(t *testing.T) {
	for _, src := range []string{
		`def f fn [[m:{:{:Integer}}] [Any] [(m.a set y/q "bad")]] def u (flex {a:{x:1}}) (f u)`,
		`def f fn [[xs:[:[:Integer]]] [Any] [((xs get 0) set 0 "bad")]] def u (flex [[1 2]]) (f u)`,
	} {
		_, err := tcRun(t, src)
		if err == nil || !strings.Contains(err.Error(), "does not conform to element type Integer") {
			t.Errorf("[%s] nested flex-param write should enforce the inner contract, got %v", src, err)
		}
	}
	// A conforming nested write succeeds AND mutates the caller's shared flex.
	out, err := tcRun(t, `def f fn [[m:{:{:Integer}}] [Any] [(m.a set y/q 5)]] def u (flex {a:{x:1}}) (f u) u`)
	if err != nil {
		t.Fatalf("conforming nested flex write: %v", err)
	}
	if s := out[len(out)-1].String(); !strings.Contains(s, "y:5") {
		t.Errorf("flex identity lost: caller's u = %s, want the nested y:5 mutation", s)
	}
}
