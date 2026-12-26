package repl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

// Options say where a loop reads and writes, how it shows what it has, and
// which commands it adds to its own.
type Options struct {
	// In is where the lines are read from. With none, and no Editor,
	// there are no lines, and Run returns at once.
	In io.Reader
	// Out is where the prompts go, the values a line leaves, and what a
	// command writes. With none they are dropped.
	Out io.Writer
	// Err is where an error is reported. With none it is Out.
	Err io.Writer
	// Editor reads the lines in place of In: a terminal's line editor,
	// with its history and its completion. One that is a Recorder is
	// given what was entered, and one that is a Completer what to
	// complete with.
	Editor Editor
	// Prompt is shown before a line, and Continue before a line that goes
	// on with a structure the lines before it left open. Without them
	// they are "> " and ". ".
	Prompt, Continue string
	// Script reads the lines as a script: no prompt is shown, and the
	// first line that fails ends the loop with a status that is not 0.
	Script bool
	// Commands are the host's own, beside the loop's /help, /quit, /stack
	// and /describe. One with the name of one of the loop's takes its
	// place.
	Commands []Command
	// Show writes the values a line left. Without one they go on one
	// line with a space between, each as host.Print shows it, and a line
	// that left none writes nothing.
	Show func(w io.Writer, values []core.Value)
	// Report writes an error: a line's, a command's, and a program's
	// request to exit, which the loop passes on as any other. Without
	// one it is host.Report, which writes nothing for such a request.
	Report func(w io.Writer, err error)
	// Color has the loop's own report drawn in colour (host.ReportColor).
	// It is for an Err that is a terminal which shows colour, which is
	// the host's to find out. A Report of the host's own is not changed
	// by it.
	Color bool
}

// Loop reads lines and evaluates each on a session: see the package's
// comment.
type Loop struct {
	s            *host.Session
	editor       Editor
	out, err     io.Writer
	prompt, more string
	script       bool
	commands     map[string]Command
	show         func(io.Writer, []core.Value)
	report       func(io.Writer, error)
	// record keeps what was entered, where the editor keeps a history.
	record func(entry string)
}

// New makes a loop on the session s. It fails for no session, and for a
// command with no Run or with a name that is not one word of letters,
// digits, `-` and `_`.
func New(s *host.Session, o Options) (*Loop, error) {
	if s == nil {
		return nil, errors.New("repl.New: no session")
	}
	l := &Loop{
		s: s, editor: o.Editor, out: o.Out, err: o.Err,
		prompt: o.Prompt, more: o.Continue, script: o.Script,
		commands: map[string]Command{}, show: o.Show, report: o.Report,
		record: func(string) {},
	}
	if l.out == nil {
		l.out = io.Discard
	}
	if l.err == nil {
		l.err = l.out
	}
	if l.prompt == "" {
		l.prompt = "> "
	}
	if l.more == "" {
		l.more = ". "
	}
	if l.script {
		l.prompt, l.more = "", ""
	}
	if l.editor == nil {
		in := o.In
		if in == nil {
			in = strings.NewReader("")
		}
		l.editor = newLines(in, l.out)
	}
	if l.show == nil {
		l.show = showLine
	}
	if l.report == nil {
		report := host.Report
		if o.Color {
			report = host.ReportColor
		}
		l.report = func(w io.Writer, err error) { report(w, err) }
	}
	for _, c := range append(builtins(), o.Commands...) {
		if !isName(c.Name) || c.Run == nil {
			return nil, fmt.Errorf("repl.New: command %q: a command has a Run, and a name of letters, digits, - and _", c.Name)
		}
		l.commands[c.Name] = c
	}
	// The editor is given what it can use once the loop is whole: the
	// commands are what the completion offers.
	if recorder, records := l.editor.(Recorder); records {
		l.record = recorder.Record
	}
	if completer, completes := l.editor.(Completer); completes {
		completer.CompleteWith(l.Complete)
	}
	return l, nil
}

// showLine writes values on one line, a space between: the way a program
// writes them, so the line reads back as the values where each has a
// spelling.
func showLine(w io.Writer, values []core.Value) {
	if len(values) == 0 {
		return
	}
	parts := make([]string, len(values))
	for i := range values {
		parts[i] = values[i].String()
	}
	fmt.Fprintln(w, strings.Join(parts, " "))
}

// Run reads lines until there are no more, and returns the status the
// process is to end with: 0 when the lines ran out or /quit was given,
// the status a program asked for when one asked to exit, and — reading a
// script — 1 when a line failed. It is 1, too, when the lines could not
// be read, and when ctx ended.
//
// A line that is a command (`/name …`) is answered by the loop. Any other
// is a program, evaluated on the session once it is whole: while the lines
// read so far end inside a structure they opened, the loop reads on, with
// the Continue prompt. The values a program leaves are shown, and an
// error is reported. An error ends a script; at a prompt the loop reads
// the next line. Either way the session is as it was before the line
// (host.Session).
//
// The context is each evaluation's, and the loop looks at it before and
// after it reads each line. A read that is waiting for a line is not ended
// by it: a host that means to end a loop which is waiting closes what the
// loop reads, and the status is 1 whatever that read then returns.
func (l *Loop) Run(ctx context.Context) int {
	// open is the program the lines so far opened and have not closed.
	var open pending
	for ctx.Err() == nil {
		prompt := l.prompt
		if open.lines > 0 {
			prompt = l.more
		}
		line, err := l.editor.ReadLine(prompt)
		if ctx.Err() != nil {
			// The context ended while the loop waited for the line.
			// Whatever the read then returned, the loop was ended, and
			// a line that came is not run.
			break
		}
		if errors.Is(err, ErrInterrupt) {
			// The line was given up, and the program it went on with.
			open = pending{}
			continue
		}
		if err != nil {
			return l.end(ctx, open.text.String(), err)
		}
		if open.lines == 0 {
			if name, args, isCommand := command(line); isCommand {
				l.record(line)
				err := l.run(name, args)
				if errors.Is(err, ErrQuit) {
					return 0
				}
				if l.failed(err) {
					return 1
				}
				continue
			}
			if strings.TrimSpace(line) == "" {
				continue
			}
		}
		open.add(line)
		if open.more(l.s.Unfinished) {
			continue
		}
		src := open.text.String()
		open = pending{}
		// The program is recorded before it runs: one that fails is
		// what its author wants back, to mend.
		l.record(src)
		out, err := l.s.Eval(ctx, src)
		if _, exit := core.ExitCode(err); exit {
			l.report(l.err, err)
			return host.ExitCode(err)
		}
		if l.failed(err) {
			return 1
		}
		if err == nil {
			l.show(l.out, out)
		}
	}
	return 1
}

// failed reports err, if it is one, and says whether the loop ends with
// it: a script ends at its first error.
func (l *Loop) failed(err error) bool {
	if err == nil {
		return false
	}
	l.report(l.err, err)
	return l.script
}

// end is the loop's status when no line could be read: the lines have run
// out (io.EOF), or reading them failed.
func (l *Loop) end(ctx context.Context, open string, cause error) int {
	status := 0
	if open != "" {
		// The lines ran out inside a structure they opened. The session
		// says which, as it does for any program that is not whole.
		_, err := l.s.Eval(ctx, open)
		if l.failed(err) {
			status = 1
		}
	}
	if !errors.Is(cause, io.EOF) {
		l.report(l.err, fmt.Errorf("reading a line: %w", cause))
		status = 1
	}
	return status
}
