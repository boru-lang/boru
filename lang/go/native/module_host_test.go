package native

import (
	"errors"
	"strings"
	"testing"

	pure "github.com/boru-lang/boru/pure/go"
)

// The language's half of the loader of the modules a file holds
// (module_host.go): Register gives every registry the loader
// (praxis/go/loader), with a default registry of the language's as the
// registry a module body runs on, which inherits the slots
// ModuleInheritedCaps lists. The loader's own tests are praxis's.

func TestRegisterInstallsTheLoader(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if r.Modules.Loader == nil || r.Modules.NewBody == nil {
		t.Fatal("Register did not install the loader and the body")
	}
	body, err := r.Modules.NewBody(r)
	if err != nil {
		t.Fatal(err)
	}
	// A body runs on a registry the language built: it has the words a
	// program has, the language's own among them.
	for _, word := range []string{"print", "help", "import"} {
		if body.Lookup(word) == nil {
			t.Errorf("a module body has no %s", word)
		}
	}
}

// A body whose registry the language cannot build is refused, and says so.
func TestModuleBodyRegistryError(t *testing.T) {
	parent := seam5Reg(t)
	old := newSubRegistry
	newSubRegistry = func(_ ...func(*Registry)) (*Registry, error) {
		return nil, errors.New("subregistry boom")
	}
	t.Cleanup(func() { newSubRegistry = old })
	_, err := pure.RunModuleBody(parent, nil)
	if err == nil || !strings.Contains(err.Error(), "module init: subregistry boom") {
		t.Fatalf("expected module init error, got %v", err)
	}
}

// Every slot ModuleInheritedCaps lists reaches a body, the very value, and
// the list is read for each body: a slot a host seam names after Register
// (RegisterHostX, at startup) is inherited by the next body.
func TestModuleBodyInheritsModuleInheritedCaps(t *testing.T) {
	parent := seam5Reg(t)
	type marker struct{ slot string }
	want := map[string]*marker{}
	for _, slot := range append([]string{"test.late"}, ModuleInheritedCaps...) {
		want[slot] = &marker{slot}
		if err := parent.Capabilities.Set(slot, want[slot]); err != nil {
			t.Fatal(err)
		}
	}
	body, err := parent.Modules.NewBody(parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range ModuleInheritedCaps {
		if got, ok, _ := body.Capabilities.Get(slot); !ok || got != want[slot] {
			t.Errorf("%s: %v %v, want the importer's", slot, got, ok)
		}
	}
	if got, ok, _ := body.Capabilities.Get("test.late"); ok && got == want["test.late"] {
		t.Fatal("a slot ModuleInheritedCaps does not list reached the body")
	}

	old := ModuleInheritedCaps
	ModuleInheritedCaps = append(append([]string(nil), old...), "test.late")
	t.Cleanup(func() { ModuleInheritedCaps = old })
	body, err = parent.Modules.NewBody(parent)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok, _ := body.Capabilities.Get("test.late"); !ok || got != want["test.late"] {
		t.Error("a slot named after Register was not inherited by the next body")
	}
}
