// Package repl is the boru command's read-eval-print loop: `boru repl`,
// and `boru` with no arguments. It is the host layers' loop (host/go/repl)
// over a session (host.Session) of an engine built from the language's own
// pieces (lang.Sets, lang.Grant, lang.Modules): a line is read and run,
// definitions and imports carry from line to line, and what a line leaves
// on the stack is printed. A line that fails leaves nothing behind.
//
// At a terminal the lines are read with the terminal module's editor
// (host/term/go), which keeps a history in ~/.boru_history, completes a
// name with Tab, and has Ctrl-C end the line that is running; anywhere
// else they are read as they come, and no prompt is written. A line that
// starts with / is a meta-command (/help, /describe, /stack, /quit:
// [MetaRegistry]); a line that ends inside a structure it opens — a list,
// a map, a group, a template string, a comment — is continued at the
// [CONTINUE_PROMPT] until the structure closes; and [Server] runs the loop
// as a service a host can start, stop, pause and resume.
//
// The package is internal to the command, and holds what is the command's
// own: its prompts, its meta-commands, the words `exit` and `quit`, the
// pause, and how an error is headed. The REPL a host embeds is the host
// module's (host/go/repl; design/CLI-BASE-LAYER.0.md §5).
package repl

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/boru-lang/boru/cmd/go/internal/termback"
	host "github.com/boru-lang/boru/host/go"
	hostrepl "github.com/boru-lang/boru/host/go/repl"
	term "github.com/boru-lang/boru/host/term/go"
	lang "github.com/boru-lang/boru/lang/go"
	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/modules/tui"
	sdk "github.com/boru-lang/boru/praxis/sdk/go"
)

// PROMPT is the REPL prompt string.
const PROMPT = ">> "

// CONTINUE_PROMPT is the prompt for a line that continues the program the
// lines before it opened and did not close.
const CONTINUE_PROMPT = ".. "

// Options are what a session is started with.
type Options struct {
	// RegistryPath is the directory the SDK words find their models under
	// (sdk.SetRegistry): the model of the spec a word names is
	// <RegistryPath>/local/<spec>.json. Empty is the current directory.
	RegistryPath string
	// Policy is the permissions profile the session's lines run under,
	// as a script's run is under `boru --perms`. Nil is none.
	Policy lang.Policy
	// Err is where a line writes what is not output, and where the
	// kernel's warnings go. Without one it is the process's error stream.
	Err io.Writer
}

// Start runs a session that reads in and writes out, until the input ends
// or a line leaves: the words `exit` and `quit`, /quit, or a program's own
// request to exit.
func Start(in io.Reader, out io.Writer, o Options) {
	run(context.Background(), in, out, o, nil)
}

// run is the session: the host layers' loop over a session of an engine
// that has the whole language, read through the session's gate. ctx ends
// it between two lines, and ends the line that is running. While paused is
// set, what is entered is dropped.
func run(ctx context.Context, in io.Reader, out io.Writer, o Options, paused *atomic.Bool) {
	// One buffered reader over the input, for the loop's lines and for a
	// line that reads its input (IO.read-line): neither takes what the
	// other is to have.
	input := bufio.NewReader(in)
	read := &gate{lines: hostrepl.Lines(input, io.Discard), out: out, paused: paused}

	editor, err := newEditor(in, out, historyFile())
	if err != nil && !errors.Is(err, term.ErrNotTerminal) {
		// The history file could not be opened or read. The session is
		// worth more than its history: it goes on, and keeps what is
		// entered for as long as it lasts.
		fmt.Fprintf(out, "  history not kept: %s\n", host.ErrorText(err))
		editor, err = newEditor(in, out, "")
	}
	atTerminal := err == nil
	if atTerminal {
		// The terminal is given back when the session ends.
		defer editor.Close()
		read.lines = editor
	}

	session, loop, err := open(input, out, read, o)
	if err != nil {
		fmt.Fprintf(out, "init error: %s\n", err)
		return
	}
	if atTerminal {
		// Ctrl-C ends the line that is running, not the process; the
		// interrupt is the process's own again when the session ends.
		defer term.Interrupts(func() { session.Cancel() })()
	}
	loop.Run(ctx)
}

// open makes the session and the loop that reads it with read: an engine
// that has the language, under the session's policy; its session, in which
// every line starts with an empty stack; and the loop, with the command's
// prompts, meta-commands and reports.
func open(input io.Reader, out io.Writer, read hostrepl.Editor, o Options) (*host.Session, *hostrepl.Loop, error) {
	engine, err := newEngine(input, out, o)
	if err != nil {
		return nil, nil, err
	}
	session := engine.Session(host.SessionOptions{})
	loop, err := hostrepl.New(session, hostrepl.Options{
		Out:      out,
		Editor:   read,
		Prompt:   PROMPT,
		Continue: CONTINUE_PROMPT,
		Commands: commands(NewMetaRegistry(), engine.Registry()),
		// The command styles its own output by the process's
		// environment, whatever the session's policy shows a program.
		Report: report(native.ResolveColor(nil, out, "auto")),
	})
	return session, loop, err
}

// hostNew is a package-level var for testability (design/TEST-SEAMS.10.md):
// an engine is not built when a set of the language's fails to install,
// which none does in a build that runs at all.
var hostNew = host.New

// newEngine builds the engine a session's lines run on: the language as
// `boru` runs a script with it — its sets, its grant under the policy, its
// modules (lang.Sets, lang.Grant, lang.Modules) — with the environment and
// the terminal probe a script has, reading input and writing out. The
// terminal backend of boru:tui is registered, and the SDK words find their
// models under o.RegistryPath.
func newEngine(input io.Reader, out io.Writer, o Options) (*host.Engine, error) {
	errOut := o.Err
	if errOut == nil {
		errOut = os.Stderr
	}
	engine, err := hostNew(host.Options{
		Install: lang.Sets(),
		Grant:   []host.Set{lang.Grant(o.Policy), processGrant},
		Modules: lang.Modules,
		In:      input,
		Out:     out,
		Err:     errOut,
		Warn:    native.WriteWarning,
	})
	if err != nil {
		return nil, err
	}
	reg := engine.Registry()
	// The real-TTY tuikit backend, so boru:tui words reach the terminal
	// from the prompt too (a duplicate registration is the only failure
	// and means the backend is already there).
	_ = tui.RegisterHost(reg, termback.Spec())
	// The SDK words find a spec's model under o.RegistryPath.
	sdk.SetRegistry(reg, o.RegistryPath)
	return engine, nil
}

// processGrant gives a registry what the command hands a program beyond
// the language's own grant: the process's environment (IO.env) and the
// real answer about its streams (IO.is-tty). It follows the policy's
// grant, so each is under the policy.
func processGrant(r *native.Registry) error {
	native.SetHostEnvOps(r, capabilities.OSEnvOps{})
	native.SetHostStreamProbe(r, capabilities.OSStreamProbe{})
	return nil
}

// lineEditor is a terminal's line editor as a session uses it.
type lineEditor interface {
	hostrepl.Editor
	Close() error
}

// newEditor makes the line editor of a session whose input is a terminal,
// keeping its history in the file named, or for as long as the editor
// lasts when none is named. It fails with term.ErrNotTerminal when there
// is no terminal to edit at — the input is a pipe, a file, or no file at
// all — and with the file system's error for a history file that cannot
// be opened or read. A package-level var for testability.
var newEditor = func(in io.Reader, out io.Writer, history string) (lineEditor, error) {
	file, isFile := in.(*os.File)
	if !isFile {
		return nil, term.ErrNotTerminal
	}
	editor, err := term.New(term.Options{In: file, Out: out, History: history})
	if err != nil {
		return nil, err
	}
	return editor, nil
}

// gate is the editor a session's loop reads with: the terminal's line
// editor, or the input's lines as they come, behind the session's own
// rules for a line. At the prompt the words `exit` and `quit` end the
// session, as the end of the input does. While the session is paused a
// line is dropped, with the program it went on with, and a notice says so.
type gate struct {
	// lines is where the lines come from.
	lines hostrepl.Editor
	out   io.Writer
	// paused is set while the session is paused; nil for a session that
	// never is.
	paused *atomic.Bool
}

// ReadLine reads the next line a session is to act on.
func (g *gate) ReadLine(prompt string) (string, error) {
	line, err := g.lines.ReadLine(prompt)
	if err != nil {
		return "", err
	}
	// At the continuation prompt a line is program text, whatever it
	// says.
	if prompt == PROMPT {
		if line == "" {
			return "", nil
		}
		// `exit` and `quit` are extra REPL words that shut down the loop,
		// matching the EOF behaviour without needing Ctrl-D. Checked BEFORE
		// the pause, so a paused Service can still be exited from stdin
		// (the pause would otherwise swallow the line as ignored input).
		if isExitWord(line) {
			return "", io.EOF
		}
	}
	if g.paused != nil && g.paused.Load() {
		fmt.Fprintln(g.out, "  (paused — input ignored)")
		// The loop drops a line that was given up, and the program it
		// went on with.
		return "", hostrepl.ErrInterrupt
	}
	return line, nil
}

// Record keeps entry in the history of an editor that has one: the loop
// gives it each program and each command that was entered whole.
func (g *gate) Record(entry string) {
	if recorder, records := g.lines.(hostrepl.Recorder); records {
		recorder.Record(entry)
	}
}

// CompleteWith gives an editor that completes what to complete with: the
// loop's commands and the names a program has.
func (g *gate) CompleteWith(complete func(line string) (start int, candidates []string)) {
	if completer, completes := g.lines.(hostrepl.Completer); completes {
		completer.CompleteWith(complete)
	}
}

// commands are the meta-commands as the loop takes them: each is answered
// by the meta registry, with the registry the session runs on and the
// values the last line left. The loop's own /help, /quit, /stack and
// /describe give way to the meta registry's, so what /help lists is the
// meta registry's to say.
func commands(meta *MetaRegistry, reg *native.Registry) []hostrepl.Command {
	names := meta.Names()
	all := make([]hostrepl.Command, len(names))
	for i, name := range names {
		all[i] = hostrepl.Command{
			Name: name,
			Run: func(c *hostrepl.Context) error {
				_, err := meta.ParseAndRun("/"+name+" "+c.Args, &MetaContext{
					Out:      c.Out,
					Registry: reg,
					Stack:    c.Session.Stack(),
				})
				return err
			},
		}
	}
	return all
}

// report is how a session writes an error: a line's, a meta-command's, and
// a program's request to exit, which ends the session.
//
// `IO.exit N` from a REPL line ENDS THE SESSION, the same way the bare
// `exit` word does — the interactive analogue of a program terminating.
// The code is reported rather than returned: a REPL's own exit status is
// the session's, not any one line's, and swallowing it silently would make
// an interactive `IO.exit 3` indistinguishable from `IO.exit 0`.
func report(color bool) func(io.Writer, error) {
	return func(w io.Writer, err error) {
		if code, isExit := lang.ExitCode(err); isExit {
			fmt.Fprintf(w, "  exit %d\n", code)
			return
		}
		head := "error"
		if unparsed(err) {
			head = "parse error"
		}
		fmt.Fprintf(w, "  %s: %s\n", head, renderREPLError(err, color))
	}
}

// unparsed reports whether err is a refusal of the text it is drawn on:
// the parser's, of a line that is not a program. Its report is headed
// "parse error". An error with no text is none: no text is a program,
// the empty one.
func unparsed(err error) bool {
	refusal, isBoru := err.(*native.BoruError)
	if !isBoru {
		return false
	}
	_, wrong := parser.Parse(refusal.FullSource)
	return wrong != nil
}

// isExitWord reports whether a REPL line is one of the shutdown words
// (`exit` or `quit`), ignoring surrounding whitespace.
func isExitWord(line string) bool {
	switch strings.TrimSpace(line) {
	case "exit", "quit":
		return true
	default:
		return false
	}
}

// userHomeDir is a package-level var for testability.
var userHomeDir = os.UserHomeDir

func historyFile() string {
	home, err := userHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".boru_history")
}

// renderREPLError formats an error for the REPL: a structured BoruError
// re-renders through the diagnostic renderer with the ANSI palette when
// color is on; everything else (and the color-off path) keeps the plain
// Error() text. Either way a character a terminal would act on is shown
// escaped, so the palette's are the only sequences in the text.
func renderREPLError(err error, color bool) string {
	if color {
		return host.ErrorTextColor(err)
	}
	return host.ErrorText(err)
}
