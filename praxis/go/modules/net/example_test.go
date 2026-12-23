package net_test

import (
	"fmt"

	basic "github.com/boru-lang/boru/basic/go"
	"github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/modules/net"
	pure "github.com/boru-lang/boru/pure/go"
)

// newHost is a registry a host has given boru:net, offered as m: the
// language's base words and a resolver that offers the module.
func newHost(m pure.NativeModule) (*core.Registry, error) {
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
	r.Modules.Resolver = pure.NativeResolver(m)
	r.InitRootContext()
	r.MarkReady()
	return r, nil
}

// run runs src on r and prints its result, or its error.
func run(r *core.Registry, src string) {
	program, err := parser.Parse(src)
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
}

// A host offers boru:net with a resolver. A program that imports it
// serves a line echo on an ephemeral loopback port, dials it, and reads
// its own line back.
func ExampleModule() {
	r, err := newHost(net.Module())
	if err != nil {
		fmt.Println(err)
		return
	}
	run(r, `
		import "boru:net"
		def nl (convert Bytes "\n")
		def echo fn [[c:Any] [Any] [ Net.send-bytes (Net.recv-until c nl {within: 5000}) c ]]
		def l (Net.serve-raw {tcp: 0  host: "127.0.0.1"} echo/v)
		def s (Net.connect-raw {tcp: (join "" ["127.0.0.1:" (convert String (Net.addr l).port)])})
		Net.send-bytes (convert Bytes "ping\n") s;
		def got (convert String (Net.recv-bytes s 4 {within: 5000}))
		Net.close s; Net.close l;
		got`)
	// Output: 'ping'
}

// ModuleWith adds a host's own words to boru:net after fetch, with what
// describe shows of them: the language adds prepare and direct, which send
// a request through its API SDK.
func ExampleModuleWith() {
	shout := core.NativeFunc{Name: "shout", Signatures: []core.Signature{{
		Args: []*core.Type{core.TString},
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			s, _ := args[0].AsConcreteString()
			return []core.Value{core.NewString(s + "!")}, nil
		}),
		Returns: []*core.Type{core.TString}, BarrierPos: -1,
	}}}
	m := net.ModuleWith(net.HostWords{
		Natives: func() []core.NativeFunc { return []core.NativeFunc{shout} },
		Docs:    map[string]string{"shout": "Answer a string, raised."},
	})
	r, err := newHost(m)
	if err != nil {
		fmt.Println(err)
		return
	}
	run(r, `import "boru:net" Net.shout "hello"`)
	// Output: 'hello!'
}
