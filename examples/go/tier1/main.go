// Command tier1 is a CLI on boru's tier 1: tier 0 — the kernel, the
// parser, the engine and the host's own words — with basic's words, so a
// program can define words and functions of its own, branch and loop: def,
// fn, if, case, for, while, do and the stack words. It has no arithmetic
// and no comparison yet; those are tier 2's. examples/README.md, "Building
// a CLI on boru", walks through it.
//
//	tier1 'def twice fn [[s:String] [List] [[s s]]]  twice (greet "world")'
//
// It runs its arguments, joined with spaces, as one program, and prints
// each value the program leaves, one to a line.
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
)

// sets are the words the host offers a program, installed in this order.
var sets = []host.Set{basic.Register}

// maxSteps bounds a run: past it, the program ends with an
// evaluation_limit error. A step is not a fixed time; the kernel takes a
// few million a second.
var maxSteps = 10_000_000

// exit is os.Exit, which the tests replace to watch main's status.
var exit = os.Exit

func main() {
	exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

// run runs args as one program and answers the process's exit status: 0
// when the program ran, 1 when it failed, 2 when there was none. The run
// ends with ctx: a host that gives it a deadline, or cancels it, has the
// program fail as cancelled.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: tier1 program...")
		return 2
	}
	eng, err := engine()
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

// engine builds the engine a program runs on: the sets installed, the run
// bounded, each program checked before it runs, and the host's own words
// declared.
func engine() (*host.Engine, error) {
	eng, err := host.New(host.Options{
		Install: sets,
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
