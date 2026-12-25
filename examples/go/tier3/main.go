// Command tier3 is a CLI on boru's tier 3, data: tier 2 with the data
// formats and the queries a program may import — boru:parselang and
// boru:emitlang (JSON, YAML, TOML, CSV and more), boru:parse (grammars of a
// program's own) and boru:minilang (jq, JSONPath and others) — and
// string-util with Unicode normalisation. A word of the host's, input, gives
// a program the standard input. Still nothing reaches outside the run but
// what the host gives. examples/README.md, "Building a CLI on boru", walks
// through it.
//
//	echo '{"name":"boru","tags":["cli","lib"]}' |
//		tier3 'import "boru:parselang"  def d (parse json (input))  d.tags'
//
// It runs its arguments, joined with spaces, as one program, and prints
// each value the program leaves, one to a line.
package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/pure/format/go/grammar"
	fmtmods "github.com/boru-lang/boru/pure/format/go/modules"
	"github.com/boru-lang/boru/pure/format/go/normalize"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
	querymods "github.com/boru-lang/boru/pure/query/go/modules"
)

// sets are what the host offers a program, installed in this order.
var sets = []func(*core.Registry) error{basic.Register, pure.Register, pure.InstallMacro, hostWords}

// modules are the native modules a program may import: the pure ones, with
// string-util given the Unicode normaliser (the later of two modules with
// one name is the one offered), and the data formats and queries.
var modules = slices.Concat(puremods.All(),
	[]pure.NativeModule{puremods.StringUtilWith(normalize.Unicode), grammar.Parse()},
	fmtmods.All(), querymods.All())

// maxSteps bounds a run: past it, the program ends with an
// evaluation_limit error. A step is not a fixed time; the kernel takes a
// few million a second.
var maxSteps = 10_000_000

// exit is os.Exit, which the tests replace to watch main's status.
var exit = os.Exit

func main() {
	exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run runs args as one program, which reads stdin, and answers the
// process's exit status: 0 when the program ran, 1 when it failed, 2 when
// there was none.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: tier3 program...")
		return 2
	}
	r, err := registry(stdin)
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
// words, with the sets installed, stdin its input, the run bounded, and the
// registry made ready to run.
func registry(stdin io.Reader) (*core.Registry, error) {
	r, err := core.NewRegistry()
	for _, install := range sets {
		if err == nil {
			err = install(r)
		}
	}
	if err != nil {
		return nil, err
	}
	r.Input = stdin
	// A program imports what modules offers, and may define modules of its
	// own (`import module [...]`), whose bodies run on a registry built as
	// this one is, and read the importer's input.
	r.Modules.Resolver = pure.NativeResolver(modules...)
	r.Modules.NewBody = func(parent *core.Registry) (*core.Registry, error) { return registry(parent.Input) }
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
	r.RegisterNativeFunc(input)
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

// input is a word of the host's: the text of the registry's input — the
// standard input — read to its end, so a second input answers the empty
// string. It reads what the user gives the CLI, so it reads it whole.
var input = core.NativeFunc{
	Name: "input",
	Signatures: []core.Signature{{
		Returns:    []*core.Type{core.TString},
		BarrierPos: core.BarrierAllForward,
		Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
			text, err := io.ReadAll(r.Input)
			return []core.Value{core.NewString(string(text))}, err
		}),
	}},
}
