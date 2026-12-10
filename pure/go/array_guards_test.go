package pure

// Contract tests for the array words' guards (array.go, map_iter.go): the
// code a word's refusal carries, the concrete-list and concrete-argument
// guards, and the map forms' concrete-map guard. The error codes and
// details asserted here are pinned by the langspec suites too; these tests
// guard the helpers' contract directly, negative cases included.

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

func TestArrayWordErrCode(t *testing.T) {
	cases := map[string]string{
		"shape":     "shape_error",
		"insert-at": "insert_at_error",
		"remove-at": "remove_at_error",
		"for-each":  "for_each_error",
	}
	for word, want := range cases {
		if got := arrayWordErrCode(word); got != want {
			t.Errorf("arrayWordErrCode(%q) = %q, want %q", word, got, want)
		}
	}
}

func TestRequireListArg(t *testing.T) {
	r := arrayReg(t)

	// Negative: a type literal must be rejected with the word's pinned
	// per-word code and detail (NOT eng's RequireConcreteList format).
	_, err := requireListArg(r, core.NewTypeLiteral(core.TList), "insert-at", "a concrete data list")
	if err == nil {
		t.Fatal("expected an error for a type literal arg")
	}
	ae, ok := err.(*core.BoruError)
	if !ok {
		t.Fatalf("expected *BoruError, got %T (%v)", err, err)
	}
	if ae.Code != "insert_at_error" {
		t.Errorf("code = %q, want %q", ae.Code, "insert_at_error")
	}
	if !strings.Contains(ae.Detail, "insert-at: expected a concrete data list") {
		t.Errorf("detail = %q, want it to contain the pinned message", ae.Detail)
	}

	// Positive: a concrete list unwraps.
	lst, err := requireListArg(r, core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}), "take", "concrete list")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if lst.Len() != 2 {
		t.Errorf("Len = %d, want 2", lst.Len())
	}
}

func TestRequireConcreteArgs(t *testing.T) {
	r := arrayReg(t)

	// Positive: all-concrete passes.
	if err := requireConcreteArgs(r, "each", "concrete lists",
		core.NewList(nil), core.NewList(nil)); err != nil {
		t.Errorf("unexpected error for concrete args: %v", err)
	}

	// Negative: any non-concrete value raises the combined pinned error.
	err := requireConcreteArgs(r, "for-each", "concrete lists",
		core.NewList(nil), core.NewTypeLiteral(core.TList))
	if err == nil {
		t.Fatal("expected an error for a type-literal arg")
	}
	ae, ok := err.(*core.BoruError)
	if !ok {
		t.Fatalf("expected *BoruError, got %T (%v)", err, err)
	}
	if ae.Code != "for_each_error" {
		t.Errorf("code = %q, want %q", ae.Code, "for_each_error")
	}
	if !strings.Contains(ae.Detail, "for-each: expected concrete lists") {
		t.Errorf("detail = %q, want it to contain the pinned message", ae.Detail)
	}
}

// requireConcreteMap refuses a concrete value that is neither collection
// with the dispatcher's own signature_error; a carrier keeps the word's
// error, and a real map passes.
func TestRequireConcreteMapRefusesAConcreteScalar(t *testing.T) {
	r := arrayReg(t)
	_, err := requireConcreteMap(r, core.NewInteger(5), "keys")
	if err == nil || !strings.Contains(err.Error(), "signature_error") {
		t.Fatalf("a concrete Integer: %v, want signature_error", err)
	}
	if _, err := requireConcreteMap(r, core.NewCarrier(core.TMap), "keys"); err == nil ||
		!strings.Contains(err.Error(), "keys_error") {
		t.Fatalf("a Map carrier: %v, want keys_error", err)
	}
	if m, err := requireConcreteMap(r, w9Map("a", core.NewInteger(1)), "keys"); err != nil || m.Len() != 1 {
		t.Fatalf("a concrete map: %v / %v", m, err)
	}
}
