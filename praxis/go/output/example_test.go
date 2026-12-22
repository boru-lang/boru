package output_test

import (
	"fmt"
	"os"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/output"
	pure "github.com/boru-lang/boru/pure/go"
)

// A host that takes the computation words and wants its scripts to print
// installs the print set beside them, and gives the registry the stream
// print writes to.
func ExampleInstallPrint() {
	r, err := core.NewRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := pure.Register(r); err != nil {
		fmt.Println(err)
		return
	}
	if err := output.InstallPrint(r); err != nil {
		fmt.Println(err)
		return
	}
	r.Output = os.Stdout
	r.InitRootContext()
	r.MarkReady()
	program, err := parser.Parse(`print (2 add 3)  print "done"`)
	if err != nil {
		fmt.Println(err)
		return
	}
	if _, err := core.NewTop(r).Run(program); err != nil {
		fmt.Println(err)
	}
	// Output:
	// 5
	// done
}
