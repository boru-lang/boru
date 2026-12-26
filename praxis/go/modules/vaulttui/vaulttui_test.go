package vaulttui

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	tuimod "github.com/boru-lang/boru/praxis/go/modules/tui"
	vaultmod "github.com/boru-lang/boru/praxis/go/modules/vault"
	"github.com/boru-lang/boru/praxis/go/tuikit"
)

// boru:vault-tui builds on a language praxis assembles, without lang: its
// namespace is VaultTui, each export a function carrying its provenance,
// summary and examples, and its docs and examples name exactly what it
// exports; each example parses once its commentary is off.
func TestModuleExportsTheDocumentedWords(t *testing.T) {
	m := Module(host())
	if m.Name != "vault-tui" {
		t.Errorf("name %q, want vault-tui", m.Name)
	}
	desc, err := m.Resolve(newParent(t, host()))
	if err != nil {
		t.Fatal(err)
	}
	if desc.Ref != "boru:vault-tui" || desc.Kind != "native" {
		t.Errorf("ref %q kind %q, want boru:vault-tui native", desc.Ref, desc.Kind)
	}
	if got := slices.Sorted(maps.Keys(desc.Exports)); !slices.Equal(got, []string{"VaultTui"}) {
		t.Fatalf("namespaces %v, want VaultTui", got)
	}
	exports := desc.Exports["VaultTui"]
	keys := slices.Sorted(slices.Values(exports.Keys()))
	if docs := slices.Sorted(maps.Keys(m.Docs)); !slices.Equal(keys, docs) {
		t.Errorf("exports %v, docs %v", keys, docs)
	}
	if examples := slices.Sorted(maps.Keys(m.Examples)); !slices.Equal(keys, examples) {
		t.Errorf("exports %v, examples %v", keys, examples)
	}
	for _, key := range keys {
		v, _ := exports.Get(key)
		fn, ok := core.FnDefCopy(v.Data())
		if !ok {
			t.Errorf("VaultTui.%s is not a function", key)
			continue
		}
		if fn.Module != "boru:vault-tui" || fn.Export != "VaultTui" || fn.Doc != m.Docs[key] {
			t.Errorf("VaultTui.%s: provenance %s %s, summary %q", key, fn.Module, fn.Export, fn.Doc)
		}
		if !slices.Equal(fn.Examples, m.Examples[key]) {
			t.Errorf("VaultTui.%s: describe shows %q", key, fn.Examples)
		}
		if _, err := parser.Parse(exampleSource(m.Examples[key])); err != nil {
			t.Errorf("Examples[%q] does not parse: %v", key, err)
		}
	}
}

// VaultTui.app is the app map Tui.run takes, as its example says; it needs
// no terminal or vault until it runs.
func TestAppExample(t *testing.T) {
	got := canonRun(t, newParent(t, host()), `import "boru:vault-tui"  `+exampleSource(examples()["app"]))
	if got != "'init,update,view'" {
		t.Errorf("app example = %s, want 'init,update,view'", got)
	}
}

// The module's settings: a coverage run sees its body as boru:vault-tui,
// and its home takes the importer's slots the host names — the terminal
// and the vault the program registered, the very backends.
func TestModuleSettings(t *testing.T) {
	h := host(tuimod.CapHost, vaultmod.CapHost)
	parent := newParent(t, h)
	if err := tuimod.RegisterHost(parent, tuimod.Spec{
		Name: "virtual",
		Open: func() (tuikit.Backend, error) { return tuikit.NewVirtualBackend(4, 2), nil },
	}); err != nil {
		t.Fatal(err)
	}
	if err := vaultmod.RegisterHost(parent, vaultmod.Spec{
		Name: "fake",
		Do:   func(string, map[string]any) (any, error) { return nil, nil },
	}); err != nil {
		t.Fatal(err)
	}
	desc, err := Module(h).Resolve(parent)
	if err != nil {
		t.Fatal(err)
	}
	if src, ok := parent.CoverSource("boru:vault-tui"); !ok || src != source {
		t.Error("the importer has not got the body as the coverage source boru:vault-tui")
	}
	if desc.Src.CoverID() != "boru:vault-tui" {
		t.Errorf("the home's coverage id is %q", desc.Src.CoverID())
	}
	for _, slot := range []string{tuimod.CapHost, vaultmod.CapHost} {
		want, _, _ := parent.Capabilities.Get(slot)
		if got, ok, _ := desc.Src.Capabilities.Get(slot); !ok || got != want {
			t.Errorf("the home did not take the importer's %s", slot)
		}
	}
}

// With no home to run in, the module is refused, naming itself.
func TestModuleRefusedWithoutAHome(t *testing.T) {
	noHome := errors.New("no home")
	h := bodymod.Host{NewRegistry: func(*core.Registry) (*core.Registry, error) { return nil, noHome }}
	if _, err := Module(h).Build(newParent(t, h)); !errors.Is(err, noHome) || !strings.HasPrefix(err.Error(), "vault-tui: init: ") {
		t.Errorf("build without a home: %v", err)
	}
}
