package native

import (
	"testing"
)

// --- Register ---

func TestRegister(t *testing.T) {
	r, err := NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	Register(r)
	// If we get here without panic, registration worked.
}

// --- Register functions ---

func TestRegisterFunctions(t *testing.T) {
	// After consolidation, registration is driven by a single Natives slice
	// installed via the public Register entry point. Verify each formerly
	// per-word name still resolves to a registered function with at least
	// one signature whose handler is non-nil.
	// fetch/prepare/direct moved to boru:net, so they are no longer
	// expected in the global registry.
	names := []string{
		"create", "filter", "flatten", "join", "list", "load",
		"remove", "size", "slice", "update",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			r, err := NewRegistry()
			if err != nil {
				t.Fatal(err)
			}
			Register(r)
			fn := r.Lookup(name)
			if fn == nil {
				t.Fatalf("expected word %q to be registered", name)
			}
			if len(fn.Signatures) == 0 {
				t.Error("expected at least one signature")
			}
			for i, sig := range fn.Signatures {
				if sig.DispatchHandler() == nil {
					t.Errorf("signature %d has nil handler", i)
				}
			}
		})
	}
}

// --- helpers for callback-based tests ---

func defaultRegistry(t *testing.T) *Registry {
	t.Helper()
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	registerIOWords(r)
	return r
}
