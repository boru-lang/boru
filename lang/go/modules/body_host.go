package modules

import (
	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/praxis/go/bodymod"
)

// bodyHost is the language as a module written in boru takes it
// (praxis/go/bodymod): a module's home is a default registry
// (newDefaultRegistry, read at each import so a test's seam reaches it),
// the language's words are native.Register's when the importer has no
// InitFunc of its own, and a home that asks inherits the slots a file
// module's body does (native.ModuleInheritedCaps, read at each import, so
// the terminal and vault slots tui_host.go and vault_host.go add are
// among them).
//
// The modules of praxis's written in boru take it (All): boru:cli,
// boru:sift, boru:vault-tui, boru:test and boru:repl
// (praxis/go/modules/cli, praxis/go/modules/sift,
// praxis/go/modules/vaulttui, praxis/go/modules/test and
// praxis/go/modules/repl). boru:test's shrinker replays a failing
// generator on a registry the host builds, so it builds the language
// too, with boru:rand's words added. boru:repl's body imports boru:net
// and boru:vm, which the language offers.
func bodyHost() bodymod.Host {
	return bodymod.Host{
		NewRegistry: func() (*native.Registry, error) { return newDefaultRegistry() },
		Install:     native.Register,
		Inherited:   func() []string { return native.ModuleInheritedCaps },
	}
}
