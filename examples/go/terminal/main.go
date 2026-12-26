// Command terminal is tier 2 at a terminal: the REPL of `tier2 --repl`
// with a line editor. The line being typed can be changed before it is
// entered, the up arrow brings back what was entered before — after the
// program has ended too, when a file is named to keep it in — Tab
// completes a command or a name, an error is reported in colour, and
// Ctrl-C ends the line that is running and not the program.
// examples/README.md, "Building a CLI on boru", walks through it.
//
//	terminal
//	terminal ~/.terminal_history
//	terminal < script.boru
//
// It reads programs from standard input a line at a time: at a prompt on
// a terminal, and as a script from a pipe or a file. Its one argument
// names the file its history is kept in.
//
// The editor is a module of its own, host/term/go, which links a
// line-editing library and through it the standard library's net package.
// That is why tier2 does not have it: of the examples with the words of
// tiers 0 to 3, this is the one that is not statically linked unless it
// is built with cgo off (CGO_ENABLED=0) or with the netgo tag.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	basic "github.com/boru-lang/boru/basic/go"
	host "github.com/boru-lang/boru/host/go"
	"github.com/boru-lang/boru/host/go/repl"
	term "github.com/boru-lang/boru/host/term/go"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// sets are the words the host offers a program, installed in this order:
// tier 2's.
var sets = []host.Set{basic.Register, pure.Register, pure.InstallMacro}

// maxSteps bounds a line: past it, the line ends with an evaluation_limit
// error. A line that is taking too long is ended sooner with Ctrl-C.
var maxSteps = 10_000_000

// commands are the REPL's commands of the host's own, beside the loop's
// /help, /quit, /stack and /describe. Tab completes them as it does the
// loop's.
var commands = []repl.Command{{
	Name: "clear",
	Help: "empty the stack",
	Run:  func(c *repl.Context) error { c.Session.Clear(); return nil },
}}

// exit is os.Exit, which the tests replace to watch main's status.
var exit = os.Exit

func main() {
	exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run reads programs from stdin and answers the process's exit status: 0
// at the end of the input, the status a program asked to exit with, 1 for
// a script that failed or a history file that could not be kept, and 2
// for arguments it does not take.
//
// At a terminal the lines are read by an editor, at a prompt, and the
// interrupt a terminal sends for Ctrl-C ends the line that is running: it
// is the session that is told, and the loop reports the line as cancelled
// and shows the prompt again. With no terminal to edit at — the input is
// a pipe or a file, or the output is — the lines are a script: the loop
// reads them itself, writes no prompt, and ends at the first that fails.
func run(ctx context.Context, args []string, stdin *os.File, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "usage: terminal [history-file]")
		return 2
	}
	eng, err := host.New(host.Options{
		Install: sets,
		Modules: pure.NativeResolver(puremods.All()...),
		Limits:  host.Limits{Steps: maxSteps},
		Check:   true,
	})
	if err != nil {
		return host.Report(stderr, err)
	}
	session := eng.Session(host.SessionOptions{KeepStack: true})
	options := repl.Options{
		In:       stdin,
		Out:      stdout,
		Err:      stderr,
		Script:   true,
		Commands: commands,
		// Colour is each stream's own to have: an error is in colour
		// when the stream errors are written to is a terminal, and
		// NO_COLOR is not set.
		Color: term.Color(stderr),
	}

	history := ""
	if len(args) == 1 {
		history = args[0]
	}
	editor, err := term.New(term.Options{In: stdin, Out: stdout, History: history})
	switch {
	case err == nil:
		// The terminal is given back when the loop ends, and the
		// interrupt is the process's own again.
		defer editor.Close()
		defer term.Interrupts(func() { session.Cancel() })()
		options.Editor, options.Script = editor, false
	case !errors.Is(err, term.ErrNotTerminal):
		// The history file could not be opened. ErrNotTerminal is no
		// failure: there is no terminal to edit at.
		return host.Report(stderr, err)
	}

	loop, err := repl.New(session, options)
	if err != nil {
		return host.Report(stderr, err)
	}
	return loop.Run(ctx)
}
