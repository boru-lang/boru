package loader_test

import (
	"fmt"
	"sort"

	basic "github.com/boru-lang/boru/basic/go"
	"github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/loader"
	"github.com/boru-lang/boru/praxis/go/modules/io"
	format "github.com/boru-lang/boru/pure/format/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// newRegistry is the registry a host builds for a program, and for each
// module body the program imports: the language's base words (the module
// words among them, which are pure's), the parser, and the formats a data
// file decodes with. A body's file access is its importer's, which the
// loader gives it.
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
	io.SetHostFormats(r, format.DefaultFormats())
	io.SetHostExtensions(r, format.DefaultExtensions())
	r.SetParseFunc(parser.Parse)
	r.InitRootContext()
	r.MarkReady()
	return r, nil
}

// newHost is a program's registry with the loader, its file access an
// in-memory file system holding files, with its working directory at
// /app/src, so nothing here touches the disk.
func newHost(files map[string]string) (*core.Registry, error) {
	r, err := newRegistry()
	if err != nil {
		return nil, err
	}
	mem := capabilities.NewMem()
	mem.Cwd = "/app/src"
	for path, body := range files {
		if err := mem.WriteFile(path, []byte(body), 0o644); err != nil {
			return nil, err
		}
	}
	praxis.SetHostFileOps(r, mem)
	loader.Install(r, loader.Host{NewRegistry: newRegistry})
	return r, nil
}

// A host gives a registry the loader, with the registry a module body runs
// on. A program imports a module from a file by its path, and a data file
// as the value it holds.
func ExampleInstall() {
	r, err := newHost(map[string]string{
		"/app/lib/math.boru": `
			def twice fn [[n:Integer] [Integer] [n mul 2]]
			export "Lib" {twice: twice/v}`,
		"/app/config.json": `{"port": 8080}`,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	program, err := parser.Parse(`
		import "/app/lib/math.boru"
		Lib.twice 21
		import "/app/config.json" get 'port'`)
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
	// Output: 42 8080
}

// Resolve loads a module as an import does, without binding what it
// exports, so a tool can describe a module a program has not imported. A
// bare name is looked for under .boru/, from the working directory up.
func ExampleResolve() {
	r, err := newHost(map[string]string{
		"/app/.boru/greet/index.boru": `export "Greet" {hello: "hello" bye: "bye"}`,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	desc, err := loader.Resolve(r, "greet")
	if err != nil {
		fmt.Println(err)
		return
	}
	greet := desc.Exports["Greet"]
	names := greet.Keys()
	sort.Strings(names)
	fmt.Println(desc.Kind, names)
	// Output: file [bye hello]
}
