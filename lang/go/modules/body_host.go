package modules

import (
	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	climod "github.com/boru-lang/boru/praxis/go/modules/cli"
	replmod "github.com/boru-lang/boru/praxis/go/modules/repl"
	siftmod "github.com/boru-lang/boru/praxis/go/modules/sift"
	testmod "github.com/boru-lang/boru/praxis/go/modules/test"
	vaulttuimod "github.com/boru-lang/boru/praxis/go/modules/vaulttui"
	pure "github.com/boru-lang/boru/pure/go"
)

// bodyHost is the language as a module written in boru takes it
// (praxis/go/bodymod): a module's home is a default registry
// (newDefaultRegistry, read at each import so a test's seam reaches it),
// the language's words are native.Register's when the importer has no
// InitFunc of its own, and a home that asks inherits the slots a file
// module's body does (native.ModuleInheritedCaps, read at each import, so
// the terminal and vault slots tui_host.go and vault_host.go add are
// among them).
func bodyHost() bodymod.Host {
	return bodymod.Host{
		NewRegistry: func() (*native.Registry, error) { return newDefaultRegistry() },
		Install:     native.Register,
		Inherited:   func() []string { return native.ModuleInheritedCaps },
	}
}

// bodyModules are praxis's modules written in boru — boru:cli, boru:sift,
// boru:vault-tui, boru:test and boru:repl (praxis/go/modules/cli,
// praxis/go/modules/sift, praxis/go/modules/vaulttui,
// praxis/go/modules/test and praxis/go/modules/repl) — on the language
// (bodyHost). boru:test's shrinker replays a failing generator on a
// registry the host builds, so it builds the language too, with boru:rand's
// words added. boru:repl's body imports boru:net and boru:vm, which the
// language offers (layerModules).
func bodyModules() []pure.NativeModule {
	h := bodyHost()
	return []pure.NativeModule{climod.Module(h), siftmod.Module(h), vaulttuimod.Module(h), testmod.Module(h), replmod.Module(h)}
}
