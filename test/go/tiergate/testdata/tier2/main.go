// Command tier2 is the tier-2 process (design/CLI-BASE-LAYER.0.md §3.4):
// tier 1 and the pure words, the macro words a host opts in to among them,
// two of pure's native modules (boru:math-util and boru:logic-util, which a
// program imports), and a word of the host's own; a module body runs on a
// registry of the same words. It runs the program in its first argument and
// prints what the program leaves.
package main

import (
	"fmt"
	"os"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

func main() {
	r, err := newRegistry()
	if err != nil {
		fail(err)
	}
	run(r)
}

// newRegistry is the registry tier 2 runs a program on, and each module
// body the program runs on (Modules.NewBody): a host gives a module body
// the words its programs have.
func newRegistry() (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	if err := basic.Register(r); err != nil {
		return nil, err
	}
	if err := pure.Register(r); err != nil {
		return nil, err
	}
	if err := pure.InstallMacro(r); err != nil {
		return nil, err
	}
	r.RegisterNativeFunc(greet)
	if err := r.Err(); err != nil {
		return nil, err
	}
	r.Modules.Resolver = pure.NativeResolver(puremods.MathUtil(), puremods.LogicUtil())
	r.Modules.NewBody = func(*core.Registry) (*core.Registry, error) { return newRegistry() }
	r.InitRootContext()
	r.MarkReady()
	return r, nil
}

// run parses the first argument, runs it on r, and prints each value it
// leaves.
func run(r *core.Registry) {
	args := os.Args[1:]
	if len(args) != 1 {
		fail(fmt.Errorf("usage: %s program", os.Args[0]))
	}
	program, err := parser.Parse(args[0])
	if err != nil {
		fail(err)
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		fail(err)
	}
	for _, v := range out {
		fmt.Println(core.ToNative(v))
	}
}

var greet = core.NativeFunc{
	Name: "greet",
	Signatures: []core.Signature{{
		Args:       []*core.Type{core.TString},
		Returns:    []*core.Type{core.TString},
		BarrierPos: -1,
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			name, err := args[0].AsConcreteString()
			if err != nil {
				return nil, err
			}
			return []core.Value{core.NewString("hello, " + name)}, nil
		}),
	}},
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
