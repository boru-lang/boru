package native

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// Seam-6 coverage for native_module_types.go, typeinit.go, and setup.go
// (design/TEST-SEAMS.10.md).

func TestSeam6C2TypeInitErrRecordedAndSurfaced(t *testing.T) {
	saved := SwapTypeInitErrs(nil)
	t.Cleanup(func() { SwapTypeInitErrs(saved) })

	// The nil arm: recording no error records nothing.
	RecordTypeInitError(nil)
	if TypeInitError() != nil {
		t.Fatal("nil record must not create an init error")
	}

	// A recorded registration failure (the shape registerTemporalType-
	// style init code records; the Module/KeyVal registrations moved to
	// the kernel and record there — ADR-012 stage 2) surfaces from
	// DefaultRegistry at construction.
	RecordTypeInitError(errors.New("test: type already registered"))
	if _, err := DefaultRegistry(); err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("DefaultRegistry must surface the init error, got %v", err)
	}
}

func TestSeam6C2DefaultRegistryEngRegistryError(t *testing.T) {
	old := newEngRegistry
	newEngRegistry = func() (*Registry, error) { return nil, errors.New("kernel boom") }
	t.Cleanup(func() { newEngRegistry = old })
	if _, err := DefaultRegistry(); err == nil || !strings.Contains(err.Error(), "kernel boom") {
		t.Fatalf("expected kernel init error, got %v", err)
	}
}

func TestSeam6C2DefaultRegistrySQLiteError(t *testing.T) {
	old := newSQLiteStoreFn
	newSQLiteStoreFn = func() (*SQLiteStore, error) { return nil, errors.New("store boom") }
	t.Cleanup(func() { newSQLiteStoreFn = old })
	if _, err := DefaultRegistry(); err == nil || !strings.Contains(err.Error(), "store boom") {
		t.Fatalf("expected sqlite init error, got %v", err)
	}
}

func TestSeam6C2DefaultRegistryProviderAndErr(t *testing.T) {
	// A provider runs; a bad registration inside it surfaces via r.Err().
	called := false
	_, err := DefaultRegistry(func(r *Registry) {
		called = true
		r.RegisterNativeFunc(NativeFunc{Name: "BadName"})
	})
	if !called {
		t.Fatal("provider must be invoked")
	}
	if err == nil {
		t.Fatal("expected registration error to surface from DefaultRegistry")
	}
	// Positive pair: a well-behaved provider yields a working registry.
	r, err := DefaultRegistry(func(r *Registry) {})
	if err != nil || r == nil {
		t.Fatalf("expected clean registry, got %v", err)
	}
}

func TestSeam6C2NewModuleNamespaceNilFields(t *testing.T) {
	v := NewModuleNamespace("E", nil, Value{})
	if ModuleNSOf(v) == nil {
		t.Fatal("namespace must carry the module-namespace facet")
	}
	if fields := pure.ModuleNSFields(v); fields == nil || len(fields.Keys()) != 0 {
		t.Fatal("nil fields must be defaulted to an empty map")
	}
	if !v.Parent().Equal(TMap) {
		t.Fatalf("namespace must be a plain Map, got %v", v.Parent())
	}
}

func TestSeam6C2ModuleNSFieldsNonNamespace(t *testing.T) {
	// A facet-less value answers nil fields.
	if pure.ModuleNSFields(NewInteger(1)) != nil {
		t.Fatal("integer must not answer namespace fields")
	}
	// A facet-carrying value whose payload is not a map answers nil too
	// (defensive: the facet is only ever stamped on maps by
	// NewModuleNamespace, but the reader must not assume).
	odd := core.WithModuleNS(NewInteger(1), "E", Value{})
	if pure.ModuleNSFields(odd) != nil {
		t.Fatal("non-map payload must answer nil fields")
	}
}

func TestSeam6C2AsModuleDescNonModule(t *testing.T) {
	if _, ok := AsModuleDesc(NewInteger(1)); ok {
		t.Fatal("integer must not unwrap as ModuleDesc")
	}
	// An ExtensionPayload whose Body is not a boxed *ModuleDesc (a host
	// payload, or a legacy by-value ModuleDesc) must not unwrap either.
	if _, ok := AsModuleDesc(core.ValueOf(&core.Datum{Parent: TModuleInst, Data: ExtensionPayload{Body: 42}})); ok {
		t.Fatal("non-descriptor ExtensionPayload must not unwrap")
	}
	if _, ok := AsModuleDesc(core.ValueOf(&core.Datum{Parent: TModuleInst, Data: ExtensionPayload{Body: ModuleDesc{ID: "m"}}})); ok {
		t.Fatal("a by-value ModuleDesc body must not unwrap — the payload boxes a pointer")
	}
	// A nil boxed pointer is defensively declined, never dereferenced.
	if _, ok := AsModuleDesc(core.ValueOf(&core.Datum{Parent: TModuleInst, Data: ExtensionPayload{Body: (*ModuleDesc)(nil)}})); ok {
		t.Fatal("a nil *ModuleDesc body must not unwrap")
	}
	// Positive pair.
	if d, ok := AsModuleDesc(NewModuleInstance(ModuleDesc{ID: "m"})); !ok || d.ID != "m" {
		t.Fatal("module instance must unwrap")
	}
	// NUR031: each NewModuleInstance call boxes a FRESH pointer, so two
	// instances built from one ModuleDesc are eq-distinct, while copies
	// of one instance share the identity.
	src := ModuleDesc{ID: "m"}
	inst := NewModuleInstance(src)
	if !core.ExactEqual(inst, inst) || !core.DeepEqual(inst, inst) {
		t.Fatal("a module instance must be eq/deq to itself")
	}
	if core.ExactEqual(inst, NewModuleInstance(src)) {
		t.Fatal("two separately-built instances must be eq-distinct (per-import-instance identity)")
	}
}

func TestSeam6C2ModuleExportGetArms(t *testing.T) {
	// A facet-less value answers nothing.
	if _, ok := moduleExportGet(NewInteger(1), "$name"); ok {
		t.Fatal("a facet-less value must answer no keys")
	}
	// A facet-carrying non-map answers synthetics but no fields.
	odd := core.WithModuleNS(NewInteger(1), "E", Value{})
	if _, ok := moduleExportGet(odd, "missing"); ok {
		t.Fatal("nil fields must answer no keys")
	}
	// The synthetic keys resolve from the facet.
	if name, ok := moduleExportGet(odd, "$name"); !ok {
		t.Fatal("$name must resolve")
	} else if s, _ := AsString(name); s != "E" {
		t.Fatalf("expected export name E, got %v", name)
	}
	mod := NewModuleInstance(ModuleDesc{Ref: "m"})
	fields := NewOrderedMap()
	fields.Set("a", NewInteger(1))
	ns := NewModuleNamespace("E", fields, mod)
	if got, ok := moduleExportGet(ns, "$module"); !ok || !got.Parent().Equal(TModuleInst) {
		t.Fatalf("$module must resolve to the Module descriptor, got %v", got)
	}
	if got, ok := moduleExportGet(ns, "a"); !ok {
		t.Fatal("field a must resolve")
	} else if n, _ := AsInteger(got); n != 1 {
		t.Fatalf("expected 1, got %v", got)
	}
	if _, ok := moduleExportGet(ns, "missing"); ok {
		t.Fatal("missing field must not resolve")
	}
}
