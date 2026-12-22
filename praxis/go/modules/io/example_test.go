package io_test

import (
	"fmt"

	basic "github.com/boru-lang/boru/basic/go"
	"github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/modules/io"
	format "github.com/boru-lang/boru/pure/format/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// newHost is a registry a host has given boru:io: the language's base
// words, the file access the module's words use, and the formats a read
// and a write decode and encode with. Its file access is an in-memory
// file system, so nothing here touches the disk.
func newHost() (*core.Registry, *capabilities.MemFileOps, error) {
	r, err := core.NewRegistry()
	for _, install := range []func(*core.Registry) error{basic.Register, content.Install, pure.Register} {
		if err == nil {
			err = install(r)
		}
	}
	if err != nil {
		return nil, nil, err
	}
	mem := capabilities.NewMem()
	praxis.SetHostFileOps(r, mem)
	io.SetHostFormats(r, format.DefaultFormats())
	io.SetHostExtensions(r, format.DefaultExtensions())
	r.SetParseFunc(parser.Parse)
	r.Modules.Resolver = pure.NativeResolver(io.Module())
	r.InitRootContext()
	r.MarkReady()
	return r, mem, nil
}

// A host offers boru:io with a resolver. A program that imports it writes
// a value to a path, encoded by the path's extension, and reads it back
// decoded.
func ExampleModule() {
	r, _, err := newHost()
	if err != nil {
		fmt.Println(err)
		return
	}
	program, err := parser.Parse(`
		import "boru:io"
		def p (make Pathon "/data/config.json")
		IO.write p {name: "boru" tags: ["cli" "lib"]} drop
		IO.read p`)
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
	// Output: {name:'boru' tags:['cli' 'lib']}
}

// Read reads a file through the registry's file access and decodes it with
// the format named, as a module loader reads a data file an import names.
// A csv file decodes to a row per line, each a map from the header's names
// to the line's cells, which are text.
func ExampleRead() {
	r, mem, err := newHost()
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := mem.WriteFile("/data/ports.csv", []byte("name,port\nhttp,80\nhttps,443\n"), 0o644); err != nil {
		fmt.Println(err)
		return
	}
	rows, err := io.Read(r, "/data/ports.csv", "csv")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(core.Canon(rows))
	// Output: [{name:'http' port:'80'} {name:'https' port:'443'}]
}
