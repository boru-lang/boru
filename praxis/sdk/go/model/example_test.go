package model_test

import (
	"fmt"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/sdk/go/model"
	pure "github.com/boru-lang/boru/pure/go"
)

// A host offers boru:model with a resolver, and decides where a model's
// files are: here a memory file system holding the model's source, so the
// build reads and writes nothing on the disk. The program makes a model of
// the file, builds it, and reads the service the source declares.
func ExampleModule() {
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
	files := capabilities.NewMem()
	if err := files.WriteFile("model/model.jsonic", []byte(`service: name: "orders"`), 0o644); err != nil {
		fmt.Println(err)
		return
	}
	praxis.SetHostFileOps(r, files)
	r.SetParseFunc(parser.Parse)
	r.Modules.Resolver = pure.NativeResolver(model.Module())
	r.InitRootContext()
	r.MarkReady()

	program, err := parser.Parse(`
		import "boru:model"
		def m (Model.new {path:'model/model.jsonic'})
		(Model.run m) get 'ok'
		((Model.model m) get 'service') get 'name'`)
	if err != nil {
		fmt.Println(err)
		return
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, v := range out {
		fmt.Println(core.FormatForPrint(v))
	}
	// Output:
	// true
	// orders
}
