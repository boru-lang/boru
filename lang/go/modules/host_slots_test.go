package modules

import (
	"slices"
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
	tuimod "github.com/boru-lang/boru/praxis/go/modules/tui"
	vaultmod "github.com/boru-lang/boru/praxis/go/modules/vault"
)

// The language offers boru:tui and boru:vault, so their host slots are
// among those a module body inherits from its importer (tui_host.go,
// vault_host.go): an app loaded as a file module, and boru:vault-tui's
// body, reach the terminal and the vault the host registered. The apps'
// own tests (lang/go/test, app_todo_tui_test.go and
// app_vault_tui_test.go) fail without them too, but only by timing out.
func TestHostSlotsRideIntoModuleBodies(t *testing.T) {
	for _, slot := range []string{tuimod.CapHost, vaultmod.CapHost} {
		if !slices.Contains(native.ModuleInheritedCaps, slot) {
			t.Errorf("%s is not among the slots a module body inherits: %v", slot, native.ModuleInheritedCaps)
		}
	}
}
