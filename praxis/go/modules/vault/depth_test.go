package vault

// boru:vault hands values to Go code and takes Go data back, and meets a
// value nested past core.MaxValueDepth, or one that holds itself, both
// ways (NUR535):
//
//   - An option a word passes the backend is converted with the form that
//     refuses such a value (`evaluation_limit`). The lenient form gives
//     one marker in the value's place, and the backend would have acted on
//     the marker.
//   - A backend's result is converted a member at a time, on the kernel's
//     count (core.ValueWalk). Before the count a result that held itself
//     ran the conversion until the Go stack ran out, which ends the
//     process.

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// anyNest is the integer 1 inside levels slices: Go data whose integer is
// levels deep.
func anyNest(levels int) any {
	var v any = 1.0
	for i := 0; i < levels; i++ {
		v = []any{v}
	}
	return v
}

// isRefusal reports err is the refusal of a value past the bound, as the
// walk raised it or as a word's evaluation_limit.
func isRefusal(err error) bool {
	return err != nil && (core.IsValueTooDeep(err) || strings.Contains(err.Error(), "evaluation_limit"))
}

// An option that holds itself is refused as an option, and refused before
// the backend is looked up.
func TestVaultRefusesAnOptionPastTheBound(t *testing.T) {
	_, err := runVaultSteps(t, nil, []string{`import "boru:vault" Vault.verify {k:1}`})
	if err == nil || !strings.Contains(err.Error(), "no_backend") {
		t.Fatalf("Vault.verify with no backend: %v, want no_backend", err)
	}
	_, err = runVaultSteps(t, nil, []string{`import "boru:vault" def a (flex {}) a set 'self' a drop Vault.verify {k:a}`})
	if !isRefusal(err) {
		t.Fatalf("Vault.verify with an option that holds itself: %v, want the refusal", err)
	}
}

// A vault backend's result is converted a member at a time: a result that
// ends at the bound is the word's answer; one a level deeper, and a slice
// or a map that holds itself, are refused, through the word as well.
func TestVaultResultDepth(t *testing.T) {
	if _, err := vaultAnyToValue(anyNest(core.MaxValueDepth), "Vault.status"); err != nil {
		t.Fatalf("a result that ends at the bound: %v", err)
	}
	cs := make([]any, 1)
	cs[0] = cs
	cm := map[string]any{}
	cm["self"] = cm
	for name, v := range map[string]any{
		"a result a level past the bound": anyNest(core.MaxValueDepth + 1),
		"a slice that holds itself":       cs,
		"a map that holds itself":         cm,
	} {
		before := core.ValueDepthRefusals()
		_, err := vaultAnyToValue(v, "Vault.status")
		if !core.IsValueTooDeep(err) {
			t.Fatalf("%s: %v, want the refusal, unwrapped", name, err)
		}
		if n := core.ValueDepthRefusals() - before; n != 1 {
			t.Fatalf("%s: the refusal is counted once, counted %d", name, n)
		}
	}
	fv := &fakeVault{results: map[string]any{"status": cm}}
	if _, err := runVaultSteps(t, fv, []string{`import "boru:vault"`, `Vault.status`}); !isRefusal(err) {
		t.Fatalf("Vault.status with a result that holds itself: %v, want the refusal", err)
	}
}
