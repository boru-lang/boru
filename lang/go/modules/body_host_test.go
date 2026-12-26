package modules

import (
	"slices"
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
	tuimod "github.com/boru-lang/boru/praxis/go/modules/tui"
	vaultmod "github.com/boru-lang/boru/praxis/go/modules/vault"
	"github.com/boru-lang/boru/praxis/go/tuikit"
)

// praxis's modules written in boru run on the language lang lends them
// (bodyHost): a home built as a program's registry is, with the slots a
// module body inherits. boru:vault-tui's home reaches the very terminal
// and vault the program registered — its app's live behaviour
// (lang/go/test, app_vault_tui_test.go) times out without them.
func TestBodyModulesRunOnTheLanguage(t *testing.T) {
	// The slots a module asks for are a module body's, less the reader
	// over the input, which every home shares (homeSlots).
	asked := bodyHost().Inherited()
	if slices.Contains(asked, native.CapStdinLines) {
		t.Errorf("a home must ask for the reader over the input: %v", asked)
	}
	if want := append([]string{native.CapStdinLines}, asked...); !slices.Equal(want, native.ModuleInheritedCaps) {
		t.Errorf("a home that asks inherits %v, want a module body's slots but the reader: %v", asked, native.ModuleInheritedCaps)
	}
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	reg.SetParseFunc(parser.Parse)
	InstallResolver(reg)
	if err := tuimod.RegisterHost(reg, tuimod.Spec{
		Name: "virtual",
		Open: func() (tuikit.Backend, error) { return tuikit.NewVirtualBackend(4, 2), nil },
	}); err != nil {
		t.Fatal(err)
	}
	if err := vaultmod.RegisterHost(reg, vaultmod.Spec{
		Name: "fake",
		Do:   func(string, map[string]any) (any, error) { return nil, nil },
	}); err != nil {
		t.Fatal(err)
	}
	desc, err := Resolve("vault-tui", reg)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := desc.Exports["VaultTui"]; !ok {
		t.Fatalf("exports %v, want VaultTui", desc.Exports)
	}
	for _, slot := range []string{tuimod.CapHost, vaultmod.CapHost} {
		want, _, _ := reg.Capabilities.Get(slot)
		if got, ok, _ := desc.Src.Capabilities.Get(slot); !ok || got != want {
			t.Errorf("boru:vault-tui's home has not got the program's %s", slot)
		}
	}
}

// boru:test's shrinker replays a failing generator on a registry its host
// builds: in lang, the language itself (bodyHost, on the construction
// seam) with boru:rand's words seeded, so a replayed generator has the
// words the program's had. Each replay is a registry of its own; the
// shrink lands on 50, the least number not under 50.
func TestTestModuleReplaysOnTheLanguage(t *testing.T) {
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	reg.SetParseFunc(parser.Parse)
	InstallResolver(reg)
	run := func(src string) []native.Value {
		t.Helper()
		program, err := parser.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		out, err := native.NewTop(reg).Run(program)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	run(`import "boru:test"`) // the home is built once, here
	orig := newDefaultRegistry
	built := 0
	newDefaultRegistry = func(providers ...func(*native.Registry)) (*native.Registry, error) {
		built++
		return orig(providers...)
	}
	t.Cleanup(func() { newDefaultRegistry = orig })
	out := run(`import "boru:test"  (Test.check-prop "under 50" [r.int 0 100] [50 lt] 20 7 200) get "shrunk-input"`)
	if got := native.Canon(out); got != "50" {
		t.Errorf("shrunk-input = %s, want 50", got)
	}
	if built == 0 {
		t.Error("the shrinker replayed on no registry lang's host built")
	}
}
