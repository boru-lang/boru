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
//	tier2 --repl
//
// It runs its arguments, joined with spaces, as one program, and prints
// each value the program leaves, one to a line. With --repl it reads
// programs from standard input a line at a time: at a prompt on a
// terminal, and as a script from a pipe or a file.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
	"github.com/boru-lang/boru/host/go/repl"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// sets are the words the host offers a program, installed in this order.
var sets = []host.Set{basic.Register, pure.Register, pure.InstallMacro}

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
	exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run runs args as one program and answers the process's exit status: 0
// when the program ran, 1 when it failed, 2 when there was none. With the
// one argument --repl it reads its programs from stdin (converse). The
// run ends with ctx: a host that gives it a deadline, or cancels it, has
// the program fail as cancelled.
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: tier2 program... | tier2 --repl")
		return 2
	}
	eng, err := engine()
	if err == nil && len(args) == 1 && args[0] == "--repl" {
		return converse(ctx, eng, stdin, stdout, stderr)
	}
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

// commands are the REPL's commands of the host's own, beside the loop's
// /help, /quit, /stack and /describe.
var commands = []repl.Command{{
	Name: "clear",
	Help: "empty the stack",
	Run:  func(c *repl.Context) error { c.Session.Clear(); return nil },
}}

// terminal reports whether in is a terminal: a file that is a character
// device. It is the host's to find out, and to decide by.
var terminal = func(in io.Reader) bool {
	f, isFile := in.(*os.File)
	if !isFile {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// converse is the REPL: it reads programs from stdin a line at a time and
// runs each on one session, so what a line defines is there for the next,
// and a line that fails leaves nothing behind. On a terminal it shows a
// prompt and reads on after an error; from a pipe or a file the lines are
// a script, which ends at its first error with status 1. The session
// keeps its stack, as a calculator does: after `1 2`, the line `add` is 3.
func converse(ctx context.Context, eng *host.Engine, stdin io.Reader, stdout, stderr io.Writer) int {
	loop, err := repl.New(eng.Session(host.SessionOptions{KeepStack: true}), repl.Options{
		In:       stdin,
		Out:      stdout,
		Err:      stderr,
		Script:   !terminal(stdin),
		Commands: commands,
	})
	if err != nil {
		return host.Report(stderr, err)
	}
	return loop.Run(ctx)
}

// engine builds the engine a program runs on: the sets installed, the
// modules offered, the run bounded, each program checked before it runs,
// and the host's own words declared. A program imports what modules
// offers, and may define modules of its own (`import module [...]`), whose
// bodies have the program's words.
func engine() (*host.Engine, error) {
	eng, err := host.New(host.Options{
		Install: sets,
		Modules: pure.NativeResolver(modules...),
		Limits:  host.Limits{Steps: maxSteps},
		Check:   true,
	})
	if err != nil {
		return nil, err
	}
	return eng, eng.Command("greet", host.Args(core.TString).Returns(core.TString), greet)
}

// greet is a word of the host's: `greet "world"` is 'hello, world'. It
// takes one String and gives one back, and its argument is written after
// the word, as boru's own words take theirs.
func greet(c *host.Call) error {
	name, err := core.AsString(c.Arg(0))
	c.Return(core.NewString("hello, " + name))
	return err
}
