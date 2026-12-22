package rand_test

import (
	"fmt"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/modules/rand"
	pure "github.com/boru-lang/boru/pure/go"
)

// A host offers boru:rand with a resolver. Here it fixes each import's
// seed, so the program draws the same values on every run: the values
// `Rand.with-seed 42` draws.
func ExampleModuleWith() {
	r, err := core.NewRegistry()
	if err == nil {
		err = basic.Register(r)
	}
	if err == nil {
		err = pure.Register(r)
	}
	if err != nil {
		fmt.Println(err)
		return
	}
	r.SetParseFunc(parser.Parse)
	r.Modules.Resolver = pure.NativeResolver(rand.ModuleWith(func(*core.Registry) int64 { return 42 }))
	r.InitRootContext()
	r.MarkReady()

	program, err := parser.Parse(`
		import "boru:rand"
		Rand.int 0 100
		def r (Rand.with-seed 42)
		r.int 0 100`)
	if err != nil {
		fmt.Println(err)
		return
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(core.Canon(out))
	// Output: 75 75
}
