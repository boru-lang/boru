package vm_test

import (
	"fmt"

	basic "github.com/boru-lang/boru/basic/go"
	"github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/modules/vm"
	"github.com/boru-lang/boru/praxis/go/policy"
	pure "github.com/boru-lang/boru/pure/go"
)

// newRegistryUnder is the language a host lends, under pol (nil for none):
// the base words and pure's, the policy put in first, as it must be before
// any capability it guards. A sandbox runs on one as it stands: boru:vm
// gives it the importer's parser, marks it ready and gives it its root
// context.
func newRegistryUnder(pol policy.Policy) (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	if pol != nil {
		praxis.SetHostPolicy(r, pol)
	}
	for _, install := range []func(*core.Registry) error{basic.Register, content.Install, pure.Register} {
		if err := install(r); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// A host lends boru:vm the registry each sandbox runs on, and offers the
// module. A program runs source in a sandbox and reads back its result:
// under the 'sandbox' profile, and under a policy it gives as data, each
// composed with the program's own policy. A check answers its findings as
// data: here that the source, a word nothing defines, is not ok.
func ExampleModule() {
	program, err := newRegistryUnder(nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	program.SetParseFunc(parser.Parse)
	program.InitRootContext()
	program.MarkReady()
	program.Modules.Resolver = pure.NativeResolver(vm.Module(vm.Host{Sandbox: newRegistryUnder}))
	for _, src := range []string{
		`import "boru:vm" Vm.run "1 add 2"`,
		`import "boru:vm" Vm.run-with "10 sub 3" {scopes: {engine: {words: {default: "allow"}}}}`,
		`import "boru:vm" (Vm.check "nope") get "ok"`,
	} {
		code, err := parser.Parse(src)
		if err != nil {
			fmt.Println(err)
			return
		}
		res, err := core.NewTop(program).Run(code)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println(core.Canon(res))
	}
	// Output:
	// 3
	// 7
	// false
}
