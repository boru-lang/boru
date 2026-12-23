package loader

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	iomod "github.com/boru-lang/boru/praxis/go/modules/io"
	pure "github.com/boru-lang/boru/pure/go"
)

// The registry a module body runs on (Host.newBody, the kernel's
// Modules.NewBody, which pure's module words ask for). Each error arm is
// paired with the adjacent positive path where one is expressible.

// parentRegistry is a registry with the loader (testHost), file access an
// empty in-memory file system; a failure fails the test.
func parentRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := newRegistry(capabilities.NewMem(), nil)
	if err != nil {
		t.Fatal(err)
	}
	Install(r, testHost())
	return r
}

// A body whose registry the host cannot build is refused, and says so.
func TestNewBodyRegistryError(t *testing.T) {
	parent := parentRegistry(t)
	Install(parent, Host{NewRegistry: func() (*core.Registry, error) {
		return nil, errors.New("subregistry boom")
	}})
	_, err := pure.RunModuleBody(parent, nil)
	if err == nil || !strings.Contains(err.Error(), "module init: subregistry boom") {
		t.Fatalf("expected module init error, got %v", err)
	}
}

func TestNewBodyNilParentCapabilities(t *testing.T) {
	parent := parentRegistry(t)
	parent.Capabilities = nil
	_, err := pure.RunModuleBody(parent, nil)
	if err == nil || !strings.Contains(err.Error(), "capability: nil registry") {
		t.Fatalf("expected nil-capability error, got %v", err)
	}
}

func TestNewBodyNilChildCapabilities(t *testing.T) {
	parent := parentRegistry(t)
	if err := parent.Capabilities.Set(praxis.CapMemFileOps, capabilities.NewMem()); err != nil {
		t.Fatal(err)
	}
	h := testHost()
	h.NewRegistry = func() (*core.Registry, error) {
		sub, err := newRegistry(praxis.NotInstalledFileOps{}, nil)
		if err != nil {
			return nil, err
		}
		sub.Capabilities = nil
		return sub, nil
	}
	Install(parent, h)
	_, err := pure.RunModuleBody(parent, nil)
	if err == nil || !strings.Contains(err.Error(), "capability: nil registry") {
		t.Fatalf("expected nil-capability error from child Set, got %v", err)
	}
}

// A body registry with no format registry and no extension map is given
// both before the importer's entries are laid over them.
func TestNewBodyChildMissingFormatsAndExtensions(t *testing.T) {
	parent := parentRegistry(t)
	h := testHost()
	h.NewRegistry = func() (*core.Registry, error) {
		sub, err := newRegistry(praxis.NotInstalledFileOps{}, nil)
		if err != nil {
			return nil, err
		}
		for _, slot := range []string{iomod.CapFormats, iomod.CapExtensions} {
			if _, err := sub.Capabilities.Delete(slot); err != nil {
				return nil, err
			}
		}
		return sub, nil
	}
	Install(parent, h)
	desc, err := pure.RunModuleBody(parent, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if desc.Src == nil {
		t.Fatal("expected module descriptor with body registry")
	}
	if iomod.HostFormats(desc.Src)["json"] == nil {
		t.Fatal("expected child formats map to be created and overlaid")
	}
	if got := iomod.HostExtensions(desc.Src)["json"]; got != "json" {
		t.Fatalf("expected default json extension mapping, got %q", got)
	}
}

// A body shares its importer's formats, entry for entry, and an extension
// the importer maps is mapped in the body too, beside the defaults.
func TestNewBodyOverlaysTheImportersFormats(t *testing.T) {
	parent := parentRegistry(t)
	iomod.HostExtensions(parent)["conf"] = "jsonic"
	body, err := testHost().newBody(parent)
	if err != nil {
		t.Fatal(err)
	}
	if iomod.HostFormats(body)["jsonic"] != iomod.HostFormats(parent)["jsonic"] {
		t.Error("the body does not share its importer's jsonic format")
	}
	exts := iomod.HostExtensions(body)
	if exts["conf"] != "jsonic" || exts["json"] != "json" {
		t.Errorf("the body's extensions: conf=%q json=%q, want jsonic and json", exts["conf"], exts["json"])
	}
}

// newBody gives a body its importer's streams and the hooks that observe
// its run (pure's module words give it neither: ADR-017). When the importer
// models its effects — a check pass, or a body a check pass runs — the
// body's output goes nowhere and its input stays the importer's.
func TestNewBodyStreamsAndHooks(t *testing.T) {
	var out, errOut bytes.Buffer
	in := strings.NewReader("in")
	importer := func() *core.Registry {
		r := parentRegistry(t)
		r.Output, r.ErrOutput, r.Input = &out, &errOut, in
		return r
	}
	h := testHost()

	// A run: the importer's streams, and its coverage run.
	parent := importer()
	t.Cleanup(parent.ArmCoverageHook(func(string, int) {}))
	body, err := h.newBody(parent)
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
	for name, parent := range map[string]*core.Registry{"a check pass": checked, "a modelled importer": modelled} {
		body, err := h.newBody(parent)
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

// A body takes its importer's file access and memory overlay, the very
// values, and the slots the host names; a slot the host does not name stays
// the body's own. The names are read for each body, so a slot named after
// Install is inherited by the next body.
func TestNewBodyInheritsTheSlotsTheHostNames(t *testing.T) {
	parent := parentRegistry(t)
	mem := capabilities.NewMem()
	if err := parent.Capabilities.Set(praxis.CapMemFileOps, capabilities.FileOps(mem)); err != nil {
		t.Fatal(err)
	}
	type backend struct{ name string }
	named, unnamed := &backend{"named"}, &backend{"unnamed"}
	for slot, v := range map[string]any{"test.named": named, "test.unnamed": unnamed} {
		if err := parent.Capabilities.Set(slot, v); err != nil {
			t.Fatal(err)
		}
	}
	names := []string{"test.named", "test.absent"}
	h := Host{
		NewRegistry: testHost().NewRegistry,
		Inherited:   func() []string { return names },
	}
	body, err := h.newBody(parent)
	if err != nil {
		t.Fatal(err)
	}
	if praxis.HostFileOps(body) != praxis.HostFileOps(parent) {
		t.Error("the body does not read files through its importer's file access")
	}
	if got, ok, _ := body.Capabilities.Get(praxis.CapMemFileOps); !ok || got != capabilities.FileOps(mem) {
		t.Error("the body does not share its importer's memory overlay")
	}
	if got, ok, _ := body.Capabilities.Get("test.named"); !ok || got != named {
		t.Errorf("a named slot: %v %v, want the importer's", got, ok)
	}
	for _, slot := range []string{"test.unnamed", "test.absent"} {
		if _, ok, _ := body.Capabilities.Get(slot); ok {
			t.Errorf("%s: a slot the host does not name, or the importer has not got, reached the body", slot)
		}
	}

	names = append(names, "test.unnamed")
	body, err = h.newBody(parent)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok, _ := body.Capabilities.Get("test.unnamed"); !ok || got != unnamed {
		t.Error("a slot named after the host was made was not inherited by the next body")
	}

	// A host that names none.
	body, err = Host{NewRegistry: h.NewRegistry}.newBody(parent)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := body.Capabilities.Get("test.named"); ok {
		t.Error("a host with no Inherited gave a body a slot")
	}
}

// NUR079: a body runs under its importer's policy, and its file access is
// the importer's, wrapped once: the policy is set after the file access is
// inherited, so the wrapped backend is not wrapped again.
func TestNewBodyRunsUnderTheImportersPolicy(t *testing.T) {
	pol := loadPolicy(t, `{version: 1, name: "ro", scopes: {fileops: {words: {default: "deny", rules: [{allow: ["read"]}]}}}}`)
	parent, err := newRegistry(capabilities.NewMem(), pol)
	if err != nil {
		t.Fatal(err)
	}
	body, err := testHost().newBody(parent)
	if err != nil {
		t.Fatal(err)
	}
	if praxis.HostPolicy(body) != pol {
		t.Fatal("the body does not run under its importer's policy")
	}
	if praxis.HostFileOps(body) != praxis.HostFileOps(parent) {
		t.Error("the body's file access is not its importer's wrapped backend, once")
	}
	if err := praxis.HostFileOps(body).WriteFile("/x", []byte("x"), 0o644); err == nil {
		t.Error("the body wrote a file its importer's policy refuses")
	}

	// No policy stays no policy.
	free := parentRegistry(t)
	body, err = testHost().newBody(free)
	if err != nil {
		t.Fatal(err)
	}
	if praxis.HostPolicy(body) != nil {
		t.Error("a body gained a policy its importer never had")
	}
}
