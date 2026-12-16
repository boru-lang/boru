package modules_test

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
	"github.com/boru-lang/boru/pure/go/modules"
)

// A host offers a program the modules it names, and links no others. Here
// it offers two: a program imports them by name, and a module the host
// does not offer is refused.
func Example() {
	r, err := core.NewRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := pure.Register(r); err != nil {
		fmt.Println(err)
		return
	}
	r.Modules.Resolver = pure.NativeResolver(modules.MathUtil(), modules.LogicUtil())
	r.InitRootContext()
	r.MarkReady()
	for _, src := range []string{
		`import "boru:math-util"  MathUtil.sqrt 16.0`,
		`import "boru:logic-util"  LogicUtil.nand true false`,
		`import "boru:array-util"`,
	} {
		program, err := parser.Parse(src)
		if err != nil {
			fmt.Println(err)
			return
		}
		out, err := core.NewTop(r).Run(program)
		if err != nil {
			fmt.Println(err)
			continue
		}
		fmt.Println(core.Canon(out))
	}
	// Output:
	// 4.0
	// true
	// import: unknown native module: boru:array-util
}
