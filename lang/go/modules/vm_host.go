package modules

import (
	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/praxis/go/describe"
	vmmod "github.com/boru-lang/boru/praxis/go/modules/vm"
	"github.com/boru-lang/boru/praxis/go/policy"
	pure "github.com/boru-lang/boru/pure/go"
)

// vmModule is boru:vm (praxis/go/modules/vm) on the language: each
// sandbox runs on a registry vmSandbox builds.
func vmModule() pure.NativeModule {
	return vmmod.Module(vmmod.Host{Sandbox: vmSandbox})
}

// vmSandbox builds the registry a sandbox runs on, under pol, as lang.New
// builds a program's: a default registry under the policy
// (newDefaultRegistryWithPolicy, read at each sandbox so a test's seam
// reaches it), offering lang's modules (Resolve), its words noted for
// `describe` as they are registered (describe.EnableDynamicHelp).
func vmSandbox(pol policy.Policy) (*native.Registry, error) {
	r, err := newDefaultRegistryWithPolicy(pol)
	if err != nil {
		return nil, err
	}
	r.Modules.Resolver = Resolve
	describe.EnableDynamicHelp(r)
	return r, nil
}
