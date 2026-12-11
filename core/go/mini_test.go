package core

import (
	"testing"
)

// miniHookNamed is a compile hook that records, in *ran, that it was the
// one that ran.
func miniHookNamed(name string, ran *string) MiniCompileHook {
	return func(string, Value, *Registry) ([]Value, error) {
		*ran = name
		return nil, nil
	}
}

// TestMiniCompileHookTable: a registry no import gave a kind's hook has
// none, a bare one included; a hook set for a kind is the kind's until a
// later one replaces it; another kind still has none; a fork shares its
// parent's table both ways; another registry sees none of it.
func TestMiniCompileHookTable(t *testing.T) {
	var ran string
	bare := &Registry{} // not built by NewRegistry: no module state
	if _, ok := bare.MiniCompileHookFor("re"); ok {
		t.Fatal("a bare registry has a hook")
	}
	bare.SetMiniCompileHook("re", miniHookNamed("bare", &ran))
	if hook, ok := bare.MiniCompileHookFor("re"); !ok {
		t.Fatal("the hook set on a bare registry is not found")
	} else if _, err := hook("src", Value{}, bare); err != nil || ran != "bare" {
		t.Fatalf("the bare registry's hook: ran %q, err %v", ran, err)
	}

	zero := covRegistry(t, nil)
	zero.Modules = &ModuleRegistry{} // a module registry not built by NewModuleRegistry
	zero.SetMiniCompileHook("re", miniHookNamed("zero", &ran))
	if hook, ok := zero.MiniCompileHookFor("re"); !ok {
		t.Fatal("the hook set on a zero module registry is not found")
	} else if _, err := hook("src", Value{}, zero); err != nil || ran != "zero" {
		t.Fatalf("the zero module registry's hook: ran %q, err %v", ran, err)
	}

	r := covRegistry(t, nil)
	if _, ok := r.MiniCompileHookFor("re"); ok {
		t.Fatal("a fresh registry has a hook")
	}
	r.SetMiniCompileHook("re", miniHookNamed("first", &ran))
	r.SetMiniCompileHook("re", miniHookNamed("second", &ran))
	if hook, ok := r.MiniCompileHookFor("re"); !ok {
		t.Fatal("the hook set is not found")
	} else if _, err := hook("src", Value{}, r); err != nil || ran != "second" {
		t.Fatalf("after a replacement: ran %q, err %v, want the later hook", ran, err)
	}
	if _, ok := r.MiniCompileHookFor("bf"); ok {
		t.Fatal("a kind no import gave a hook has one")
	}

	fork := r.ForkConcurrent()
	if hook, ok := fork.MiniCompileHookFor("re"); !ok {
		t.Fatal("a fork does not see its parent's hook")
	} else if _, err := hook("src", Value{}, fork); err != nil || ran != "second" {
		t.Fatalf("the fork's hook: ran %q, err %v", ran, err)
	}
	fork.SetMiniCompileHook("bf", miniHookNamed("fork", &ran))
	if hook, ok := r.MiniCompileHookFor("bf"); !ok {
		t.Fatal("the parent does not see a hook its fork's import set")
	} else if _, err := hook("src", Value{}, r); err != nil || ran != "fork" {
		t.Fatalf("the parent's view of the fork's hook: ran %q, err %v", ran, err)
	}

	other := covRegistry(t, nil)
	if _, ok := other.MiniCompileHookFor("re"); ok {
		t.Fatal("another registry sees r's hook")
	}
}

// TestMiniCompileHookRace: forks set and read hooks on the table they
// share from several goroutines at once (the race detector's lane holds
// the table's lock to it).
func TestMiniCompileHookRace(t *testing.T) {
	r := covRegistry(t, nil)
	done := make(chan string, 4)
	for _, kind := range []string{"a", "b", "c", "d"} {
		fork := r.ForkConcurrent()
		go func() {
			var ran string
			fork.SetMiniCompileHook(kind, miniHookNamed(kind, &ran))
			hook, ok := fork.MiniCompileHookFor(kind)
			if !ok {
				done <- ""
				return
			}
			_, _ = hook("src", Value{}, fork)
			done <- ran
		}()
	}
	seen := map[string]bool{}
	for range 4 {
		seen[<-done] = true
	}
	for _, kind := range []string{"a", "b", "c", "d"} {
		if !seen[kind] {
			t.Errorf("the fork that set %q did not run its own hook: %v", kind, seen)
		}
		if _, ok := r.MiniCompileHookFor(kind); !ok {
			t.Errorf("the parent does not see the hook a fork set for %q", kind)
		}
	}
}

// TestNextMiniPartial: each registry counts its own partials from 1, a
// bare registry included; a fork continues from its parent's count and
// its own counting leaves the parent's where it was.
func TestNextMiniPartial(t *testing.T) {
	a, b := covRegistry(t, nil), covRegistry(t, nil)
	if n := a.NextMiniPartial(); n != 1 {
		t.Fatalf("a's first partial is #%d, want #1", n)
	}
	if n := a.NextMiniPartial(); n != 2 {
		t.Fatalf("a's second partial is #%d, want #2", n)
	}
	if n := b.NextMiniPartial(); n != 1 {
		t.Fatalf("b's first partial is #%d after a counted two, want #1", n)
	}
	fork := a.ForkConcurrent()
	if n := fork.NextMiniPartial(); n != 3 {
		t.Fatalf("the fork's first partial is #%d, want #3 (its parent's count goes on)", n)
	}
	if n := a.NextMiniPartial(); n != 3 {
		t.Fatalf("a's third partial is #%d, want #3: the fork's count is its own", n)
	}
	if n := (&Registry{}).NextMiniPartial(); n != 1 {
		t.Fatalf("a bare registry's first partial is #%d, want #1", n)
	}
}

// TestForkStartsWithoutTheCheckPassFnCarriers: the check pass's table of
// computed-fn binds is its own pass's, so a fork, which starts a fresh
// check state, starts without the parent's binds, and a bind the fork
// notes stays the fork's.
func TestForkStartsWithoutTheCheckPassFnCarriers(t *testing.T) {
	r := covRegistry(t, nil)
	NoteCheckFnCarrierBind(r, "a", NewCarrier(TFunction))
	fork := r.ForkConcurrent()
	if _, bound := CheckFnCarrierBind(fork, "a"); bound {
		t.Fatal("a fork sees its parent's pass's bind")
	}
	NoteCheckFnCarrierBind(fork, "b", NewCarrier(TFunction))
	if _, bound := CheckFnCarrierBind(r, "b"); bound {
		t.Fatal("the parent sees a bind its fork's pass noted")
	}
	if _, bound := CheckFnCarrierBind(r, "a"); !bound {
		t.Fatal("forking dropped the parent's own bind")
	}
}
