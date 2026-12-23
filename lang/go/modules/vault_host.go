package modules

import (
	"github.com/boru-lang/boru/lang/go/native"
	vaultmod "github.com/boru-lang/boru/praxis/go/modules/vault"
)

// The language offers boru:vault as praxis has it
// (praxis/go/modules/vault): its words find the vault backend a host
// registers on a registry (vaultmod.RegisterHost) when they run. A module
// body runs on a registry of its own, so the backend's slot is among
// those a body inherits from its importer (native.ModuleInheritedCaps):
// a file module reaches the same vault as the program that imported it.
func init() {
	native.ModuleInheritedCaps = append(native.ModuleInheritedCaps, vaultmod.CapHost)
}
