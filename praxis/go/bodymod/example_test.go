package bodymod_test

import (
	"fmt"

	basic "github.com/boru-lang/boru/basic/go"
	"github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	pure "github.com/boru-lang/boru/pure/go"
)

// newHome is the home a host builds for a module that parent's program
// imports. This host's programs hold no policy and reach nothing outside
// the run, so a home is the language and no more; a host whose programs
// hold either gives a home the importer's (praxis/go/loader's Host.Body
// does).
func newHome(parent *core.Registry) (*core.Registry, error) {
	return newRegistry()
}

// newRegistry is the language a host lends: here the base words, pure's
// (export and import among them) and the parser. A program runs on one,
// and so does each module body it imports.
func newRegistry() (*core.Registry, error) {
	r, err := core.NewRegistry()
	for _, install := range []func(*core.Registry) error{basic.Register, content.Install, pure.Register} {
		if err == nil {
			err = install(r)
		}
	}
	if err != nil {
		return nil, err
	}
	r.SetParseFunc(parser.Parse)
	r.InitRootContext()
	r.MarkReady()
	return r, nil
}

// A module written in boru, offered to a program as boru:calc. Its
// exported function runs on the module's own registry, so it reads the
// body's definition of offset, which the program has not got.
func Example() {
	calc := &bodymod.Module{
		Name: "calc",
		Body: `
			def offset 40
			def plus fn [[n:Integer] [Integer] [offset add n]]
			export "Calc" {plus: plus/v}
		`,
	}
	host := bodymod.Host{NewRegistry: newHome}

	program, err := newRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	program.Modules.Resolver = pure.NativeResolver(pure.NativeModule{
		Name:  calc.Name,
		Build: func(parent *core.Registry) (core.ModuleDesc, error) { return calc.Build(host, parent) },
	})
	src, err := parser.Parse(`import "boru:calc"  Calc.plus 2`)
	if err != nil {
		fmt.Println(err)
		return
	}
	res, err := core.NewTop(program).Run(src)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(core.Canon(res))
	// Output: 42
}
