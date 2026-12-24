package content

import (
	"errors"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
)

// installs reports what the content set puts in r: the Resource and Entity
// definitions, and the Micron family's Ideal.
func installs(r *Registry) (resource, entity int, micron bool) {
	return r.Defs.Depth(ResourceDefKey("Resource")), r.Defs.Depth(ResourceDefKey("Entity")),
		r.Ideals.Get("Micron") != nil
}

// The set installs alone, on a registry with none of basic's words: the
// definitions, the Ideal and a Micron's rows of the storage and accessor
// words, recorded under its name, and no other word.
func TestInstallAlone(t *testing.T) {
	r := newTestRegistry(t)
	if resource, entity, micron := installs(r); resource+entity != 0 || micron {
		t.Fatalf("a bare registry holds none of the set: Resource %d, Entity %d, Micron Ideal %v",
			resource, entity, micron)
	}
	if err := Install(r); err != nil {
		t.Fatal(err)
	}
	r.MarkReady()
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	if !r.Installed("basic/content") {
		t.Fatal("basic/content is recorded as installed")
	}
	if resource, entity, micron := installs(r); resource != 1 || entity != 1 || !micron {
		t.Fatalf("the set installs each once: Resource %d, Entity %d, Micron Ideal %v", resource, entity, micron)
	}
	for _, w := range []string{"def", "if", "dup", "gen", "make"} {
		if r.IsBuiltinWord(w) {
			t.Fatalf("the set installs no word but a Micron's rows, and %s is one", w)
		}
	}
	for _, n := range micronAccessNatives {
		fn := r.Lookup(n.Name)
		if fn == nil || len(fn.Signatures) != len(n.Signatures) {
			t.Fatalf("%s holds the Micron rows alone: %v", n.Name, fn)
		}
		for _, sig := range fn.Signatures {
			if recv := sig.Args[len(sig.Args)-1]; !recv.Equal(TMicron) {
				t.Fatalf("%s has a row over %s", n.Name, recv.Name())
			}
		}
	}
}

// A second install, and an install after basic's words, change nothing:
// the set is installed once per registry.
func TestInstallTwice(t *testing.T) {
	r := newTestRegistry(t)
	for i := 0; i < 2; i++ {
		if err := Install(r); err != nil {
			t.Fatalf("install %d: %v", i+1, err)
		}
	}
	if err := basic.Register(r); err != nil {
		t.Fatal(err)
	}
	if err := Install(r); err != nil {
		t.Fatal(err)
	}
	if resource, entity, micron := installs(r); resource != 1 || entity != 1 || !micron {
		t.Fatalf("the set installs each once: Resource %d, Entity %d, Micron Ideal %v", resource, entity, micron)
	}
	if fn := r.Lookup("get"); fn == nil || len(fn.Signatures) != 2 {
		t.Fatalf("a Micron's rows of get are installed once: %v", fn)
	}
}

// A type that failed to register while the process started is reported
// by Install, which then installs nothing: the table the types close over
// is already wrong.
func TestInstallRefusesOnTypeInitError(t *testing.T) {
	boom := errors.New("boom: a duplicate FixedID")
	prev := basic.SwapTypeInitErrs([]error{boom})
	defer basic.SwapTypeInitErrs(prev)

	r := newTestRegistry(t)
	if err := Install(r); !errors.Is(err, boom) {
		t.Fatalf("Install answers the recorded error: got %v", err)
	}
	if r.Installed("basic/content") {
		t.Fatal("a refused install is not recorded as installed")
	}
	if resource, entity, micron := installs(r); resource+entity != 0 || micron {
		t.Fatalf("a refused install installs nothing: Resource %d, Entity %d, Micron Ideal %v",
			resource, entity, micron)
	}
}
