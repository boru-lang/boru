package praxis

import (
	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// PolicyResolver answers the native-module resolver next behind the
// run's policy: an import of "boru:<name>" reaches next only when the
// policy installed on the importing registry (HostPolicy) lets the
// program import that module. A registry with no policy imports every
// module next offers. A host offers the modules of its list through
// pure.NativeResolver and gates them here:
//
//	r.Modules.Resolver = praxis.PolicyResolver(pure.NativeResolver(mods...))
//
// The gate asks two things, in order. First, the modules scope for its
// "import" op, with the module's id (`boru:<name>`) and the kind
// "native". The kind is always given: a where-predicate on an absent
// argument passes vacuously, so without it a profile's
// `where: {kind: ["file"]}` admission (the file-module gate, NUR079)
// would admit every native module too. A modules scope the policy
// uninstalls (install:false) is refused here, by the check's own first
// step. Second, the module's own subscope
// (`modules.scopes."boru:<name>"`), whose install:false refuses that
// module alone, with capability_not_installed. A refusal carries its
// policy code (PolicyRefusal), as the file-module gate's does, so a
// program's error handler can dispatch on it.
//
// The gate is for a program's imports. A registry that is loading a
// module the host itself wrote (LibraryLoad) imports every module next
// offers: what such a body imports is its implementation, which the
// program was admitted to when it was let import the module. The words
// of the modules it imports stay held to the registry's policy — the
// per-export gate, and each capability's own.
func PolicyResolver(next func(name string, parent *core.Registry) (core.ModuleDesc, error)) func(name string, parent *core.Registry) (core.ModuleDesc, error) {
	return func(name string, parent *core.Registry) (core.ModuleDesc, error) {
		if err := importRefusal(name, parent); err != nil {
			return core.ModuleDesc{}, err
		}
		return next(name, parent)
	}
}

// importRefusal is PolicyResolver's gate: the coded refusal of an
// import of the native module name by a program on parent, or nil when
// parent's policy (or its having none) allows it.
func importRefusal(name string, parent *core.Registry) error {
	pol := HostPolicy(parent)
	if pol == nil || libraryLoading(parent) {
		return nil
	}
	moduleID := "boru:" + name
	args := policy.Args{"module": moduleID, "kind": "native"}
	if err := pol.Check("modules", "import", args); err != nil {
		return PolicyRefusal(parent, "import", err)
	}
	if !pol.Scope("modules").Scopes[moduleID].Installed() {
		return PolicyRefusal(parent, "import", &policy.Denied{
			Code:    policy.CodeCapabilityNotInstalled,
			Scope:   "modules",
			Op:      "import",
			Profile: pol.Name(),
			Blame:   "modules.scopes." + moduleID + ".install=false",
			Args:    args,
		})
	}
	return nil
}

// capLibraryLoad is the slot that marks a registry as loading a module
// the host itself wrote (LibraryLoad).
const capLibraryLoad = "engine.libraryload"

// LibraryLoad marks home, the registry a module written in boru loads on
// (praxis/go/bodymod), as loading the host's own code, until the function
// it answers is called: PolicyResolver admits what the body imports
// meanwhile. A host gives it to bodymod as Host.Loading. The mark is the
// registry's alone — neither a module body nor a home built for it during
// the load carries it — and nothing but the import gate reads it: the
// body's words, and the words of what it imports, are held to home's
// policy while it loads as they are afterwards.
func LibraryLoad(home *core.Registry) (done func()) {
	_ = home.Capabilities.Set(capLibraryLoad, true)
	return func() { _, _ = home.Capabilities.Delete(capLibraryLoad) }
}

// libraryLoading reports whether r is marked by LibraryLoad.
func libraryLoading(r *core.Registry) bool {
	marked, _, _ := core.Cap[bool](r, capLibraryLoad)
	return marked
}
