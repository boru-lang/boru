// Command withpraxis is tier 2 (design/CLI-BASE-LAYER.0.md §3.4) with the
// parts of praxis that need no more than the kernel and pure: the print
// set (praxis/go/output), which writes to the stream the host gives it,
// here its standard output, the file-info set, __folder and __file
// (praxis/go/fileinfo), and the boru:rand module (praxis/go/modules/rand),
// its generator seeded from the wall clock. None of them is pure (§3.3),
// so tier 2 leaves them out; a host that wants its scripts to print, or to
// draw random values, offers those, and links nothing else of praxis.
// Apart from them and the stream it is the tier-2 program. It runs the
// program in its first argument and prints what the program leaves.
package main

import (
	"fmt"
	"os"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/fileinfo"
	"github.com/boru-lang/boru/praxis/go/modules/rand"
	"github.com/boru-lang/boru/praxis/go/output"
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

// newRegistry is the registry the program runs on, and each module body
// the program runs on (Modules.NewBody): tier 2's words, the print and
// file-info sets, and a word of the host's own, with boru:rand beside
// tier 2's modules. print writes to the process's standard output.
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
	if err := output.InstallPrint(r); err != nil {
		return nil, err
	}
	if err := fileinfo.Install(r); err != nil {
		return nil, err
	}
	r.RegisterNativeFunc(greet)
	if err := r.Err(); err != nil {
		return nil, err
	}
	r.Output = os.Stdout
	r.Modules.Resolver = pure.NativeResolver(puremods.MathUtil(), puremods.LogicUtil(), rand.Module())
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
