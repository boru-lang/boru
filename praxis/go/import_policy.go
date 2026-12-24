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
	if pol == nil {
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
