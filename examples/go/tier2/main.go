// Command tier2 is a CLI on boru's tier 2, computation: tier 1 with the
// pure words — arithmetic, comparison, logic, strings, lists and maps,
// access, types and conversion, sorting — the macro words, and the pure
// modules a program may import, boru:math-util and boru:string-util among
// them. Nothing it links reaches outside the run: a program computes what
// it likes and touches nothing. print is not among the words either; a
// program's answer is what it leaves, which the CLI prints.
// examples/README.md, "Building a CLI on boru", walks through it.
//
//	tier2 'def fact fn [[n:Integer] [Integer] [if (n lte 1) [1] [n mul (fact (n sub 1))]]]  fact 20'
//	tier2 'import "boru:math-util"  MathUtil.sqrt 2.0'
//
// It runs its arguments, joined with spaces, as one program, and prints
// each value the program leaves, one to a line.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// sets are what the host offers a program, installed in this order.
var sets = []func(*core.Registry) error{basic.Register, pure.Register, pure.InstallMacro, hostWords}

// modules are the native modules a program may import: the pure ones, which
// reach nothing outside the run either.
var modules = puremods.All()

// maxSteps bounds a run: past it, the program ends with an
// evaluation_limit error. A step is not a fixed time; the kernel takes a
// few million a second.
var maxSteps = 10_000_000

// exit is os.Exit, which the tests replace to watch main's status.
var exit = os.Exit

func main() {
	exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run runs args as one program and answers the process's exit status: 0
// when the program ran, 1 when it failed, 2 when there was none.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: tier2 program...")
		return 2
	}
	r, err := registry()
	if err == nil {
		err = eval(r, strings.Join(args, " "), stdout)
	}
	if err != nil {
		// A boru error's text is its whole report: the code, the
		// position and the source it points at. DiagText escapes what a
		// terminal would act on in any error's text.
		fmt.Fprintln(stderr, "error:", core.DiagText(err.Error()))
		return 1
	}
	return 0
}

// registry builds the registry a program runs on: a new one, which has no
// words, with the sets installed, the run bounded, and the registry made
// ready to run.
func registry() (*core.Registry, error) {
	r, err := core.NewRegistry()
	for _, install := range sets {
		if err == nil {
			err = install(r)
		}
	}
	if err != nil {
		return nil, err
	}
	// A program imports what modules offers, and may define modules of its
	// own (`import module [...]`), whose bodies run on a registry built as
	// this one is.
	r.Modules.Resolver = pure.NativeResolver(modules...)
	r.Modules.NewBody = func(*core.Registry) (*core.Registry, error) { return registry() }
	r.SetRunStepLimit(maxSteps)
	r.MarkReady()
	r.InitRootContext()
	return r, r.Err()
}

// eval parses src, runs it on r, and prints each value the run leaves as
// the REPL does: a string quoted, and every character a terminal would act
// on escaped.
func eval(r *core.Registry, src string, stdout io.Writer) error {
	program, err := parser.Parse(src)
	if err != nil {
		return err
	}
	e := core.NewTop(r)
	e.SetSource(src) // so an error's report quotes the line it points at
	out, err := e.Run(program)
	if err != nil {
		return err
	}
	for _, v := range out {
		fmt.Fprintln(stdout, v.String())
	}
	return nil
}

// hostWords installs the host's own words.
func hostWords(r *core.Registry) error {
	r.RegisterNativeFunc(greet)
	return r.Err()
}

// greet is a word of the host's: `greet "world"` is 'hello, world'. Its
// signature takes one String, and core.BarrierAllForward lets the
// argument be written after the word, as boru's own words take theirs.
var greet = core.NativeFunc{
	Name: "greet",
	Signatures: []core.Signature{{
		Args:       []*core.Type{core.TString},
		Returns:    []*core.Type{core.TString},
		BarrierPos: core.BarrierAllForward,
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			name, err := core.AsString(args[0])
			return []core.Value{core.NewString("hello, " + name)}, err
		}),
	}},
}
