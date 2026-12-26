package debug_test

import (
	"fmt"
	"os"

	basic "github.com/boru-lang/boru/basic/go"
	"github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/modules/debug"
	pure "github.com/boru-lang/boru/pure/go"
)

// newRegistry is the language a host lends Debug.disasm to compile on: the
// base words and pure's. The module nests it under the program running the
// word, marks it ready and gives it its root context.
func newRegistry() (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	for _, install := range []func(*core.Registry) error{basic.Register, content.Install, pure.Register} {
		if err := install(r); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// A host offers boru:debug, lending it the names of its native modules
// (Debug.modules) and a registry to compile on (Debug.disasm). A program
// prints a value as it passes and goes on with it (Debug.tap writes to the
// program's output), reads back how a body compiles, which modules the
// host offers, and how many steps a body takes.
func ExampleModule() {
	program, err := newRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	program.Output = os.Stdout
	program.SetParseFunc(parser.Parse)
	program.InitRootContext()
	program.MarkReady()
	program.Modules.Resolver = pure.NativeResolver(debug.Module(debug.Host{
		ModuleNames: func() []string { return []string{"debug"} },
		// This host's programs hold no policy and reach nothing outside
		// the run, so the registry Debug.disasm compiles on is the
		// language and no more; a host whose programs hold either gives
		// it the caller's (praxis/go/loader's Host.Body does).
		NewRegistry: func(*core.Registry) (*core.Registry, error) { return newRegistry() },
	}))
	for _, src := range []string{
		`import "boru:debug" 42 Debug.tap`,
		`import "boru:debug" Debug.disasm [ 1 add 2 ]`,
		`import "boru:debug" Debug.modules`,
		`import "boru:debug" Debug.steps [ 1 add 2 ]`,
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
	// 42
	// 42
	// '1 2 add'
	// ['boru:debug']
	// 5
}
