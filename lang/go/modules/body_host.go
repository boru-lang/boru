package modules

import (
	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	climod "github.com/boru-lang/boru/praxis/go/modules/cli"
	siftmod "github.com/boru-lang/boru/praxis/go/modules/sift"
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

// bodyModules are praxis's modules written in boru — boru:cli, boru:sift
// and boru:vault-tui (praxis/go/modules/cli, praxis/go/modules/sift and
// praxis/go/modules/vaulttui) — on the language (bodyHost).
func bodyModules() []pure.NativeModule {
	h := bodyHost()
	return []pure.NativeModule{climod.Module(h), siftmod.Module(h), vaulttuimod.Module(h)}
}
