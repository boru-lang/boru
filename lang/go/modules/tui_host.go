package modules

import (
	"github.com/boru-lang/boru/lang/go/native"
	tuimod "github.com/boru-lang/boru/praxis/go/modules/tui"
)

// The language offers boru:tui as praxis has it (praxis/go/modules/tui):
// its words find the terminal backend a host registers on a registry
// (tuimod.RegisterHost) when they run. A module body runs on a registry
// of its own, so the backend's slot is among those a body inherits from
// its importer (native.ModuleInheritedCaps): an app loaded as a file
// module draws on the same terminal as the program that imported it.
func init() {
	native.ModuleInheritedCaps = append(native.ModuleInheritedCaps, tuimod.CapHost)
}
