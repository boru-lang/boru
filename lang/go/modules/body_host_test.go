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
	if got := bodyHost().Inherited(); !slices.Equal(got, native.ModuleInheritedCaps) {
		t.Errorf("a home inherits %v, want the slots a module body does: %v", got, native.ModuleInheritedCaps)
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
	for _, name := range []string{"cli", "sift", "vault-tui"} {
		if _, ok := modules[name]; ok {
			t.Errorf("boru:%s is still lang's own", name)
		}
	}
}
