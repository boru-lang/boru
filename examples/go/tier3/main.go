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
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
	"github.com/boru-lang/boru/pure/format/go/grammar"
	fmtmods "github.com/boru-lang/boru/pure/format/go/modules"
	"github.com/boru-lang/boru/pure/format/go/normalize"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
	querymods "github.com/boru-lang/boru/pure/query/go/modules"
)

// sets are the words the host offers a program, installed in this order.
var sets = []host.Set{basic.Register, pure.Register, pure.InstallMacro}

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
	exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run runs args as one program, which reads stdin, and answers the
// process's exit status: 0 when the program ran, 1 when it failed, 2 when
// there was none. The run ends with ctx: a host that gives it a deadline,
// or cancels it, has the program fail as cancelled.
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: tier3 program...")
		return 2
	}
	eng, err := engine(stdin)
	var out []core.Value
	if err == nil {
		out, err = eng.Eval(ctx, strings.Join(args, " "))
	}
	// Each value is printed on a line of its own, as the language writes
	// it: a string quoted, and every character a terminal would act on
	// escaped.
	if err == nil {
		err = host.Print(stdout, out...)
	}
	// Report writes the error's whole report — its code, its position and
	// the line it points at — escaped the same way, and answers the status.
	return host.Report(stderr, err)
}

// engine builds the engine a program runs on: the sets installed, the
// modules offered, stdin its input, the run bounded, each program checked
// before it runs, and the host's own words declared. A program imports
// what modules offers, and may define modules of its own (`import module
// [...]`), whose bodies have the program's words and read its input.
func engine(stdin io.Reader) (*host.Engine, error) {
	eng, err := host.New(host.Options{
		Install: sets,
		Modules: pure.NativeResolver(modules...),
		In:      stdin,
		Limits:  host.Limits{Steps: maxSteps},
		Check:   true,
	})
	if err != nil {
		return nil, err
	}
	err = eng.Command("greet", host.Args(core.TString).Returns(core.TString), greet)
	if err == nil {
		err = eng.Command("input", host.Args().Returns(core.TString), input)
	}
	return eng, err
}

// greet is a word of the host's: `greet "world"` is 'hello, world'. It
// takes one String and gives one back, and its argument is written after
// the word, as boru's own words take theirs.
func greet(c *host.Call) error {
	name, err := core.AsString(c.Arg(0))
	c.Return(core.NewString("hello, " + name))
	return err
}

// input is a word of the host's: the text of the program's input — the
// standard input — read to its end, so a second input answers the empty
// string. It reads what the user gives the CLI, so it reads it whole.
func input(c *host.Call) error {
	text, err := io.ReadAll(c.In())
	c.Return(core.NewString(string(text)))
	return err
}
