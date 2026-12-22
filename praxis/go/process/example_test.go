package process_test

import (
	"fmt"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/process"
	pure "github.com/boru-lang/boru/pure/go"
)

// newRegistry is the registry the package comment's Use section builds:
// basic's fundamental words, pure's computation words, and the three sets.
func newRegistry() (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	for _, install := range []func(*core.Registry) error{
		basic.Register, pure.Register,
		process.InstallPatrun, process.InstallProcess, process.InstallService,
	} {
		if err := install(r); err != nil {
			return nil, err
		}
	}
	r.InitRootContext()
	r.MarkReady()
	return r, nil
}

// run parses src and runs it on a registry newRegistry builds, printing
// the result stack in canonical form.
func run(src string) {
	r, err := newRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	defer func() {
		if r.Procs != nil {
			r.Procs.Shutdown()
		}
	}()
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

// A process runs its body on a goroutine of its own and takes messages from
// its mailbox: this one doubles the number it is sent and replies to the Pid
// the message names. A receive clause's `name: Type` fields bind the
// message's fields by name.
func ExampleInstallProcess() {
	run(`
		def doubler (spawn [ receive [ {reply: Pid n: Integer} [ send {n: (n mul 2)} reply ] ] ])
		send {reply: self n: 21} doubler
		receive [ {n: Integer} [ n ] after 5000 [ 'no reply' ] ]`)
	// Output: 42
}

// A service holds private state and answers each request with the handler
// its pattern routes to, one request at a time.
func ExampleInstallService() {
	run(`
		def counter (service {count: 0})
		add {op: "inc"} (fn [[req:Map state:Any] [Any] [ state set count (state.count add 1) drop state.count ]]) counter
		call {op: "inc"} counter drop
		call {op: "inc"} counter`)
	// Output: 2
}

// A Patrun maps patterns to values; find answers the value of the most
// specific pattern the subject matches.
func ExampleInstallPatrun() {
	run(`
		def routes (patrun String)
		add {method: "GET"} "list" routes
		add {method: "GET" id: "7"} "show" routes
		[ (find {method: "GET"} routes) (find {method: "GET" id: "7"} routes) (find {method: "PUT"} routes) ]`)
	// Output: ['list' 'show' None]
}
