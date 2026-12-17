package native

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boru-lang/boru/praxis/go/capabilities"
	pure "github.com/boru-lang/boru/pure/go"
)

// Seam-6 coverage for native_module_module.go (design/TEST-SEAMS.10.md):
// newModuleBody, the registry lang builds for a module body (reached through
// pure's RunModuleBody, which asks for it as the registry's Modules.NewBody),
// and the file loader's helpers. The tests of the module words themselves
// moved to pure with them (pure/go/module_test.go). Each error arm is paired
// with the adjacent positive path where one is expressible.

// seam6c2FailingResolveOps wraps a FileOps whose ResolvePath always fails,
// for the resolveBareModule working-directory error arm.
type seam6c2FailingResolveOps struct{ capabilities.FileOps }

func (seam6c2FailingResolveOps) ResolvePath(string) (string, error) {
	return "", errors.New("resolvepath declined")
}

func TestSeam6C2RunModuleBodyInitError(t *testing.T) {
	parent := seam5Reg(t)
	old := newSubRegistry
	newSubRegistry = func(_ ...func(*Registry)) (*Registry, error) {
		return nil, errors.New("subregistry boom")
	}
	t.Cleanup(func() { newSubRegistry = old })
	_, err := pure.RunModuleBody(parent, nil)
	if err == nil || !strings.Contains(err.Error(), "module init") {
		t.Fatalf("expected module init error, got %v", err)
	}
}

func TestSeam6C2RunModuleBodyNilParentCapabilities(t *testing.T) {
	parent := seam5Reg(t)
	parent.Capabilities = nil
	_, err := pure.RunModuleBody(parent, nil)
	if err == nil || !strings.Contains(err.Error(), "capability: nil registry") {
		t.Fatalf("expected nil-capability error, got %v", err)
	}
}

func TestSeam6C2RunModuleBodyNilChildCapabilities(t *testing.T) {
	parent := seam5Reg(t)
	if err := parent.Capabilities.Set(CapMemFileOps, capabilities.NewMem()); err != nil {
		t.Fatal(err)
	}
	old := newSubRegistry
	newSubRegistry = func(_ ...func(*Registry)) (*Registry, error) {
		sub, err := DefaultRegistry()
		if err != nil {
			return nil, err
		}
		sub.Capabilities = nil
		return sub, nil
	}
	t.Cleanup(func() { newSubRegistry = old })
	_, err := pure.RunModuleBody(parent, nil)
	if err == nil || !strings.Contains(err.Error(), "capability: nil registry") {
		t.Fatalf("expected nil-capability error from child Set, got %v", err)
	}
}

func TestSeam6C2RunModuleBodyChildMissingFormatsAndExtensions(t *testing.T) {
	parent := seam5Reg(t)
	old := newSubRegistry
	newSubRegistry = func(_ ...func(*Registry)) (*Registry, error) {
		sub, err := DefaultRegistry()
		if err != nil {
			return nil, err
		}
		// A child with no format registry / extension map installed:
		// newModuleBody must lazily create both before overlaying the
		// parent's entries.
		if _, err := sub.Capabilities.Delete(CapFormats); err != nil {
			return nil, err
		}
		if _, err := sub.Capabilities.Delete(CapExtensions); err != nil {
			return nil, err
		}
		return sub, nil
	}
	t.Cleanup(func() { newSubRegistry = old })
	desc, err := pure.RunModuleBody(parent, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if desc.Src == nil {
		t.Fatal("expected module descriptor with body registry")
	}
	if HostFormats(desc.Src) == nil {
		t.Fatal("expected child formats map to be created and overlaid")
	}
	exts := HostExtensions(desc.Src)
	if exts == nil {
		t.Fatal("expected child extensions map to be created and overlaid")
	}
	if exts["json"] != "json" {
		t.Fatalf("expected default json extension mapping, got %q", exts["json"])
	}
}

// newModuleBody gives a body its importer's streams and the hooks that
// observe its run (pure's module words give it neither: ADR-017). When the
// importer models its effects — a check pass, or a body a check pass runs
// — the body's output goes nowhere and its input stays the importer's.
func TestSeam6C2NewModuleBodyStreamsAndHooks(t *testing.T) {
	var out, errOut bytes.Buffer
	in := strings.NewReader("in")
	importer := func() *Registry {
		r := seam5Reg(t)
		r.Output, r.ErrOutput, r.Input = &out, &errOut, in
		return r
	}

	// A run: the importer's streams, and its coverage run.
	parent := importer()
	t.Cleanup(parent.ArmCoverageHook(func(string, int) {}))
	body, err := newModuleBody(parent)
	if err != nil {
		t.Fatal(err)
	}
	if body.Output != io.Writer(&out) || body.ErrOutput != io.Writer(&errOut) || body.Input != io.Reader(in) {
		t.Error("a body run outside a check pass must write and read where its importer does")
	}
	if !body.CoverageArmed() {
		t.Error("a body must report to its importer's coverage run")
	}

	// A check pass, and an importer that models its effects: output
	// discarded, input real.
	checked := importer()
	t.Cleanup(checked.Check.Begin())
	modelled := importer()
	modelled.Check.ModelEffects = true
	for name, parent := range map[string]*Registry{"a check pass": checked, "a modelled importer": modelled} {
		body, err := newModuleBody(parent)
		if err != nil {
			t.Fatal(err)
		}
		if body.Output != io.Discard || body.ErrOutput != io.Discard {
			t.Errorf("%s: the body's output must go nowhere", name)
		}
		if body.Input != io.Reader(in) {
			t.Errorf("%s: the body's input must stay its importer's", name)
		}
	}
}

func TestSeam6C2ResolveModuleMainBadJSON(t *testing.T) {
	r := seam5Reg(t)
	mem := capabilities.NewMem()
	mem.Files[filepath.FromSlash("mod/.boru/boru.json")] = []byte("{not json")
	SetHostFileOps(r, mem)
	if got := resolveModuleMain(r, "mod"); got != "index.boru" {
		t.Fatalf("bad boru.json must fall back to index.boru, got %q", got)
	}
	// Positive pair: a valid main property is honoured.
	mem.Files[filepath.FromSlash("mod/.boru/boru.json")] = []byte(`{"main":"start.boru"}`)
	if got := resolveModuleMain(r, "mod"); got != "start.boru" {
		t.Fatalf("expected start.boru, got %q", got)
	}
}

func TestSeam6C2ResolveBareModuleResolvePathError(t *testing.T) {
	r := seam5Reg(t)
	SetHostFileOps(r, seam6c2FailingResolveOps{capabilities.NewMem()})
	r.BaseDir = ""
	_, err := resolveBareModule(r, "nope")
	if err == nil || !strings.Contains(err.Error(), "cannot resolve working directory") {
		t.Fatalf("expected working-directory error, got %v", err)
	}
	// Negative pair without the failing stub: a missing module reports
	// the search range instead.
	r2 := seam5Reg(t)
	SetHostFileOps(r2, capabilities.NewMem())
	_, err = resolveBareModule(r2, "nope")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected not-found error, got %v", err)
	}
}

func TestSeam6C2LoadModuleResourcesArms(t *testing.T) {
	r := seam5Reg(t)
	mem := capabilities.NewMem()
	SetHostFileOps(r, mem)

	// Malformed boru.json: silently no resources.
	mem.Files[filepath.FromSlash("mod/.boru/boru.json")] = []byte("{broken")
	desc := ModuleDesc{Exports: map[string]*OrderedMap{}}
	if err := loadModuleResources(r, "mod", &desc); err != nil {
		t.Fatalf("malformed boru.json must be ignored, got %v", err)
	}
	if _, ok := desc.Exports["resource"]; ok {
		t.Fatal("no resource export expected for malformed boru.json")
	}

	// Unsupported resource file format.
	mem.Files[filepath.FromSlash("mod/.boru/boru.json")] = []byte(`{"resource":{"k":"data.zzz"}}`)
	desc = ModuleDesc{Exports: map[string]*OrderedMap{}}
	err := loadModuleResources(r, "mod", &desc)
	if err == nil || !strings.Contains(err.Error(), "unsupported file format") {
		t.Fatalf("expected unsupported-format error, got %v", err)
	}

	// Read failure for a well-formed resource entry.
	mem.Files[filepath.FromSlash("mod/.boru/boru.json")] = []byte(`{"resource":{"k":"missing.json"}}`)
	desc = ModuleDesc{Exports: map[string]*OrderedMap{}}
	err = loadModuleResources(r, "mod", &desc)
	if err == nil || !strings.Contains(err.Error(), `resource "k"`) {
		t.Fatalf("expected resource read error, got %v", err)
	}

	// Positive pair: a resolvable resource lands in the export map.
	mem.Files[filepath.FromSlash("mod/.boru/boru.json")] = []byte(`{"resource":{"k":"ok.json"}}`)
	mem.Files[filepath.FromSlash("mod/ok.json")] = []byte(`{"a": 1}`)
	desc = ModuleDesc{Exports: map[string]*OrderedMap{}}
	if err := loadModuleResources(r, "mod", &desc); err != nil {
		t.Fatalf("resource load must succeed, got %v", err)
	}
	res, ok := desc.Exports["resource"]
	if !ok {
		t.Fatal("expected resource export")
	}
	if _, ok := res.Get("k"); !ok {
		t.Fatal("expected resource key k")
	}
}
