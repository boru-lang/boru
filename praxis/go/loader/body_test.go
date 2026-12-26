package loader

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	iomod "github.com/boru-lang/boru/praxis/go/modules/io"
	pure "github.com/boru-lang/boru/pure/go"
)

// The registry a module body runs on (Host.Body, the kernel's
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
	body, err := testHost().Body(parent)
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

// Body gives a body its importer's streams and the hooks that observe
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
	body, err := h.Body(parent)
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
		body, err := h.Body(parent)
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
// Install is inherited by the next body. (A named slot the importer has
// not: TestNewBodyKeepsNoNamedSlotOfItsOwn.)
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
	body, err := h.Body(parent)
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
	body, err = h.Body(parent)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok, _ := body.Capabilities.Get("test.unnamed"); !ok || got != unnamed {
		t.Error("a slot named after the host was made was not inherited by the next body")
	}

	// A host that names none.
	body, err = Host{NewRegistry: h.NewRegistry}.Body(parent)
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
	body, err := testHost().Body(parent)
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
	body, err = testHost().Body(free)
	if err != nil {
		t.Fatal(err)
	}
	if praxis.HostPolicy(body) != nil {
		t.Error("a body gained a policy its importer never had")
	}
}

// A slot the host names is the body's only as its importer's: where the
// importer has no such slot, the one the host's registry came with — a
// backend of its own, which the importing program cannot reach — is
// removed, and a slot the host does not name is left alone.
func TestNewBodyKeepsNoNamedSlotOfItsOwn(t *testing.T) {
	type backend struct{ name string }
	own := &backend{"the host registry's own"}
	h := Host{
		NewRegistry: func() (*core.Registry, error) {
			sub, err := newRegistry(praxis.NotInstalledFileOps{}, nil)
			for _, slot := range []string{"test.named", "test.unnamed"} {
				if err == nil {
					err = sub.Capabilities.Set(slot, own)
				}
			}
			return sub, err
		},
		Inherited: func() []string { return []string{"test.named"} },
	}
	body, err := h.Body(parentRegistry(t))
	if err != nil {
		t.Fatal(err)
	}
	if v, ok, _ := body.Capabilities.Get("test.named"); ok {
		t.Errorf("the body kept a named slot its importer has not: %v", v)
	}
	if v, _, _ := body.Capabilities.Get("test.unnamed"); v != own {
		t.Errorf("a slot the host does not name: %v, want the body's own", v)
	}
}

// What a policy uninstalls for a program is uninstalled for its module
// bodies. A policy that leaves the formats out empties the importer's
// format and extension slots, and one that leaves the table store out
// empties that slot; the body's registry was built before it had a policy,
// with defaults and a store of its own, and loses them. An importer that
// has them leaves the body its own store and gives it its formats.
func TestNewBodyHasNothingItsImportersPolicyLeavesOut(t *testing.T) {
	type store struct{ name string }
	own := &store{"the body registry's own"}
	h := Host{NewRegistry: func() (*core.Registry, error) {
		sub, err := newRegistry(praxis.NotInstalledFileOps{}, nil)
		if err == nil {
			err = sub.Capabilities.Set(praxis.CapSQLite, own)
		}
		return sub, err
	}}
	importer := func(policy string) *core.Registry {
		t.Helper()
		r, err := newRegistry(capabilities.NewMem(), loadPolicyOrNil(t, policy))
		if err != nil {
			t.Fatal(err)
		}
		// A host installs a store where the policy lets it (praxis/sqlite/go's
		// SetHostStore); these tests stand in for one.
		if pol := praxis.HostPolicy(r); pol == nil || pol.Installed("sqlite") {
			if err := r.Capabilities.Set(praxis.CapSQLite, &store{"the importer's"}); err != nil {
				t.Fatal(err)
			}
		}
		return r
	}

	for _, c := range []struct {
		name, policy   string
		formats, store bool
	}{
		{"no policy", ``, true, true},
		{"a policy that leaves neither out", `{version: 1, name: "p", scopes: {network: {install: false}}}`, true, true},
		{"the formats left out", `{version: 1, name: "p", scopes: {formats: {install: false}}}`, false, true},
		{"the table store left out", `{version: 1, name: "p", scopes: {sqlite: {install: false}}}`, true, false},
	} {
		parent := importer(c.policy)
		body, err := h.Body(parent)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := iomod.HostFormats(body) != nil; got != c.formats {
			t.Errorf("%s: the body has formats: %v, want %v", c.name, got, c.formats)
		}
		if got := iomod.HostExtensions(body) != nil; got != c.formats {
			t.Errorf("%s: the body has extensions: %v, want %v", c.name, got, c.formats)
		}
		v, stored, _ := body.Capabilities.Get(praxis.CapSQLite)
		if stored != c.store {
			t.Errorf("%s: the body has a table store: %v, want %v", c.name, stored, c.store)
		}
		if stored && v != own {
			t.Errorf("%s: the body's store is %v, want its own", c.name, v)
		}
	}
}

// A host's clock and its HTTP transport are the importer's too: a host
// freezes time for a run, and pins or confines what a fetch reaches, by
// installing them on the program's registry, and a module body that read
// the wall clock, or fetched over the default transport, would be outside
// both. A body takes the importer's; where the importer has none, the body
// has none, whatever the host's registry came with.
func TestNewBodyTakesTheImportersClockAndTransport(t *testing.T) {
	frozen := capabilities.FixedClock{T: time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)}
	transport := &hostTransport{}
	parent := parentRegistry(t)
	praxis.SetHostClock(parent, frozen)
	praxis.SetHostHTTPOps(parent, transport)
	body, err := testHost().Body(parent)
	if err != nil {
		t.Fatal(err)
	}
	if got := praxis.EffectiveClock(body); got != capabilities.Clock(frozen) {
		t.Errorf("the body's clock is %v, want its importer's", got)
	}
	if got := praxis.EffectiveHTTPOps(body); got != capabilities.HTTPOps(transport) {
		t.Errorf("the body's HTTP transport is %v, want its importer's", got)
	}

	// The host's registry comes with a clock and a transport of its own;
	// the importer has neither, so the body has the defaults its importer
	// has.
	own := Host{NewRegistry: func() (*core.Registry, error) {
		sub, err := newRegistry(praxis.NotInstalledFileOps{}, nil)
		if err == nil {
			praxis.SetHostClock(sub, frozen)
			praxis.SetHostHTTPOps(sub, transport)
		}
		return sub, err
	}}
	body, err = own.Body(parentRegistry(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := praxis.EffectiveClock(body).(capabilities.WallClock); !ok {
		t.Errorf("the body kept a clock its importer has not: %v", praxis.EffectiveClock(body))
	}
	if _, ok := praxis.EffectiveHTTPOps(body).(capabilities.DefaultHTTPOps); !ok {
		t.Errorf("the body kept a transport its importer has not: %v", praxis.EffectiveHTTPOps(body))
	}
}

// hostTransport is an HTTP transport a host installs; a pointer, so two
// are told apart.
type hostTransport struct{ calls int }

func (h *hostTransport) Transport(capabilities.TLSProfile, capabilities.ClientIdentity) (http.RoundTripper, error) {
	h.calls++
	return nil, errors.New("no transport in this test")
}
