package fileinfo_test

import (
	"fmt"
	"path/filepath"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/fileinfo"
)

// A host that runs a script from a file says where the file is, and the
// script's __file and __folder answer from it.
func ExampleInstall() {
	r, err := core.NewRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := fileinfo.Install(r); err != nil {
		fmt.Println(err)
		return
	}
	r.BaseFile = filepath.Join("scripts", "hello.boru")
	r.InitRootContext()
	r.MarkReady()
	program, err := parser.Parse(`__file __folder`)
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
	// Output: 'hello.boru' scripts
}
