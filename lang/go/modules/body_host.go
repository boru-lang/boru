package modules

import (
	"github.com/boru-lang/boru/lang/go/native"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	"github.com/boru-lang/boru/praxis/go/loader"
)

// moduleBody builds the registry a module of the language's runs code of
// parent's program on, where the code does not run on parent itself: a
// module written in boru's home (bodyHost), the registry Debug.disasm
// compiles on (debugModule) and the one boru:test replays a generator on.
// It is the registry a module body of parent's runs on (praxis/go/loader's
// Host.Body): a default registry (newDefaultRegistry, read at each call so
// a test's seam reaches it) holding parent's policy, its file access, its
// formats, its clock and HTTP transport, a table store where parent has
// one, and the slots a module body inherits (native.ModuleInheritedCaps,
// read at each call, so the terminal and vault slots tui_host.go and
// vault_host.go add are among them) — what the program reaches, and no
// more.
func moduleBody(parent *native.Registry) (*native.Registry, error) {
	return loader.Host{
		NewRegistry: func() (*native.Registry, error) { return newDefaultRegistry() },
		Inherited:   func() []string { return native.ModuleInheritedCaps },
	}.Body(parent)
}

// homeSlots names the slots a module written in boru has only when it asks
// (bodymod's Module.Inherit): those a module body inherits
// (native.ModuleInheritedCaps, read at each call), less the one reader
// over the input (native.CapStdinLines). A home reads its importer's
// input whatever its module asks — the scaffold gives it the importer's
// streams — so it reads through the importer's one reader, which
// moduleBody hands it: a home with a reader of its own, or with none,
// would take bytes the program's next read was to have
// (praxis/go/modules/io, lines.go).
func homeSlots() []string {
	slots := make([]string, 0, len(native.ModuleInheritedCaps))
	for _, name := range native.ModuleInheritedCaps {
		if name != native.CapStdinLines {
			slots = append(slots, name)
		}
	}
	return slots
}

// bodyHost is the language as a module written in boru takes it
// (praxis/go/bodymod): a module's home is built for its importer
// (moduleBody), so the module's words are held to the importing program's
// policy; the language's words are native.Register's when the importer
// has no InitFunc of its own; a home that asks keeps the slots a file
// module's body inherits (homeSlots) and one that does not has none of
// them; and a body loads as the language's own code, its imports admitted
// whatever the importer's policy says of them (praxis.LibraryLoad).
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
		NewRegistry: moduleBody,
		Install:     native.Register,
		Inherited:   homeSlots,
		Loading:     praxis.LibraryLoad,
	}
}
