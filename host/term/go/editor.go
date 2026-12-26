//go:build unix || windows

package term

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/boru-lang/boru/host/go/repl"
	"github.com/chzyer/readline"
)

// Editor is a line editor at a terminal: the line being typed can be
// changed before it is entered, a line entered before can be brought
// back, and a word can be completed. It is what a loop reads with
// (repl.Options.Editor), and it keeps the loop's history (repl.Recorder)
// and asks the loop's completion (repl.Completer).
//
// An editor is used from one goroutine, the loop's. Close is the one call
// another may make: it ends a ReadLine that is waiting.
type Editor struct {
	rl *readline.Instance
	// in is the reader the editor reads its terminal through. Closing it
	// ends a read that is waiting, and leaves the terminal's file open.
	in io.Closer
	// mode is the terminal's: the editor's own while a line is typed.
	mode mode
	// history is the file what is entered is written to, or nil.
	history *os.File
	// last is the line recorded last: a line entered twice running is
	// kept once.
	last string
	// complete is what the completion asks (CompleteWith).
	complete atomic.Pointer[func(line string) (start int, candidates []string)]
	// resized has readline ask the terminal's width again.
	resized func()
	// closed is set by Close, and ended when the terminal's input ends:
	// after either, readline is not asked for a line again. It would not
	// answer.
	closed, ended atomic.Bool
}

// columns is the width an editor draws for when its terminal does not
// say how wide it is, or says none: readline divides by the width.
const columns = 80

// descriptor calls do with file's descriptor, which on Windows is its
// handle. It leaves the file as it is, and fails for a file that is
// closed. Asking a file for its descriptor outright (os.File.Fd) would
// change how the file is read on Unix, and would answer with a number
// that is no longer the file's for one that is closed.
func descriptor(file *os.File, do func(fd int)) error {
	conn, err := file.SyscallConn()
	if err != nil {
		return err
	}
	return conn.Control(func(fd uintptr) { do(int(fd)) })
}

// isTerminal reports whether file is open on a terminal: on Windows, a
// console.
func isTerminal(file *os.File) bool {
	is := false
	_ = descriptor(file, func(fd int) { is = readline.IsTerminal(fd) })
	return is
}

// terminal is what an editor edits at, as its platform has it
// (editor_unix.go, editor_windows.go).
type terminal struct {
	// keys is what the keys pressed are read from, and screen what the
	// line is drawn on.
	keys   io.Reader
	screen io.Writer
	// with calls do with the descriptor the terminal's mode is set by.
	with func(do func(fd int)) error
	// width is how many columns the screen has, or none where it does
	// not say.
	width func() int
}

// mode has a terminal the editor's own while a line is typed — each key
// comes as it is pressed, and nothing is echoed — and as it was found in
// between, so that a program which runs finds the terminal a program
// expects: one that echoes, and sends an interrupt for Ctrl-C.
type mode struct {
	mu   sync.Mutex
	with func(do func(fd int)) error
	// found is the terminal's mode as it was when the editor took it,
	// and nil while the editor does not have it.
	found *readline.State
}

// take makes the terminal the editor's own.
func (m *mode) take() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.found != nil {
		return nil
	}
	var (
		found  *readline.State
		failed error
	)
	if err := m.with(func(fd int) { found, failed = readline.MakeRaw(fd) }); err != nil {
		return err
	}
	if failed != nil {
		return failed
	}
	m.found = found
	return nil
}

// giveBack puts the terminal as it was found, if the editor has it. A
// mode the terminal was given since the editor last had it is not the
// editor's to undo.
func (m *mode) giveBack() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.found == nil {
		return nil
	}
	var failed error
	if err := m.with(func(fd int) { failed = readline.Restore(fd, m.found) }); err != nil {
		return err
	}
	if failed != nil {
		return failed
	}
	m.found = nil
	return nil
}

// watched is a terminal's input, which notes when it ends.
type watched struct {
	in    io.Reader
	ended *atomic.Bool
}

func (w watched) Read(p []byte) (int, error) {
	n, err := w.in.Read(p)
	if err != nil {
		w.ended.Store(true)
	}
	return n, err
}

// drawn is what an editor draws on, until the editor is closed: readline
// may go on drawing after that, on a goroutine of its own, and what it
// draws then goes nowhere.
type drawn struct {
	screen io.Writer
	closed *atomic.Bool
}

func (d drawn) Write(p []byte) (int, error) {
	if d.closed.Load() {
		return len(p), nil
	}
	return d.screen.Write(p)
}

// New makes an editor at the terminal o names. It fails with
// ErrNotTerminal when there is no terminal to edit at, and with the file
// system's error when the history file cannot be opened or read.
//
// The terminal is as New found it but while a line is being typed: the
// editor takes each key as it is pressed then, and gives the terminal
// back when the line is entered. Close ends the editor.
func New(o Options) (*Editor, error) {
	in, out := o.In, o.Out
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}
	if !atTerminal(in, out) {
		return nil, ErrNotTerminal
	}
	e := &Editor{}
	var recalled []string
	if o.History != "" {
		file, lines, err := openHistory(o.History)
		if err != nil {
			return nil, fmt.Errorf("term: the history file: %w", err)
		}
		e.history, recalled = file, lines
	}
	config := &readline.Config{
		// The history file is the editor's own to read and to write
		// (history.go): readline is given none, and keeps the lines it
		// is told to (Record).
		HistoryLimit:           historyLines,
		DisableAutoSaveHistory: true,
		AutoComplete:           completion{e},
		// readline hands over what it does when the width changes. Left
		// to itself it would do it from a handler for the window-size
		// signal that it installs once for the process, for the editor
		// made last, on a goroutine of its own. The editor does it when
		// a line starts (ReadLine).
		FuncOnWidthChanged: func(resized func()) { e.resized = resized },
		// Ctrl-Z is not acted on. readline would answer it by sending
		// the stop signal to the process that started this one, as well
		// as to this one, and then wait to be told to go on: where
		// nothing stops the process, as where there is no job control,
		// it would wait for good, and what started the process may be
		// something a stop was never meant for. While a line runs the
		// terminal is as it was found, and Ctrl-Z is the terminal's to
		// act on.
		FuncFilterInputRune: func(key rune) (rune, bool) { return key, key != readline.CharCtrlZ },
	}
	// readline is given the terminal the editor was: left to itself it
	// would take the process's own streams.
	at := terminalAt(in, out)
	stdin := readline.NewCancelableStdin(watched{at.keys, &e.ended})
	screen := drawn{at.screen, &e.closed}
	e.in, e.mode.with = stdin, at.with
	config.Stdin, config.Stdout, config.Stderr = stdin, screen, screen
	config.FuncIsTerminal = func() bool { return true }
	config.FuncMakeRaw, config.FuncExitRaw = e.mode.take, e.mode.giveBack
	config.FuncGetWidth = func() int {
		if wide := at.width(); wide > 0 {
			return wide
		}
		return columns
	}
	rl, err := readline.NewEx(config)
	if err != nil { //covergate:allow readline.NewEx fails only where Config.Init does, and Init returns nil for every Config (readline v1.5.1, readline.go)
		stdin.Close()
		return nil, err
	}
	e.rl = rl
	for _, line := range recalled {
		e.remember(line)
	}
	return e, nil
}

// ReadLine shows prompt and returns the line that is entered, without its
// line break. It returns io.EOF for Ctrl-D on an empty line, and
// repl.ErrInterrupt for a line that was given up (Ctrl-C); after either
// the next line can be read. It returns io.EOF, then and from then on,
// when the terminal has gone away or the editor is closed: a line that
// was being typed then was not entered, and is not returned.
//
// The terminal's width is asked when a line starts. A terminal that is
// resized while a line is typed is drawn for at the width it had, until
// that line is entered.
func (e *Editor) ReadLine(prompt string) (string, error) {
	if e.closed.Load() || e.ended.Load() {
		return "", io.EOF
	}
	e.resized()
	e.rl.SetPrompt(prompt)
	line, err := e.rl.Readline()
	if e.closed.Load() || e.ended.Load() {
		// readline gives what was typed as a line when its input ends.
		// It was not entered. readline may still be taking keys, and is
		// left to: nothing of it is touched from here on.
		return "", io.EOF
	}
	// The up arrow leaves readline at the line it brought back, and
	// readline would start the next line's history from there, and would
	// keep that line in place of the next one it is told to keep. Keeping
	// the empty line is how it is told to go back to the history's end.
	_ = e.rl.SaveHistory("")
	if errors.Is(err, readline.ErrInterrupt) {
		return "", repl.ErrInterrupt
	}
	return line, err
}

// Record keeps entry in the history: each of its lines, to be brought
// back with the up arrow, and written to the history file if there is
// one. An entry that begins with a space is not kept, so that what is
// typed after a space leaves no trace; nor is a blank line, a line
// entered twice running, or one with a character a terminal would act
// on.
//
// A line that cannot be written to the file is kept for as long as the
// editor is: the history is not worth a failure.
func (e *Editor) Record(entry string) {
	if strings.HasPrefix(entry, " ") {
		return
	}
	for line := range strings.SplitSeq(entry, "\n") {
		if !recallable(line) || line == e.last {
			continue
		}
		e.remember(line)
		if e.history != nil {
			_, _ = io.WriteString(e.history, line+"\n")
		}
	}
}

// remember keeps line where the up arrow finds it.
func (e *Editor) remember(line string) {
	e.last = line
	// readline has no history file, so there is no write to fail.
	_ = e.rl.SaveHistory(line)
}

// CompleteWith has the Tab key complete with complete, which is given
// the line up to the cursor and answers with what it could go on with:
// each candidate stands in place of line[start:]. A loop gives its
// Complete when it is made with the editor.
func (e *Editor) CompleteWith(complete func(line string) (start int, candidates []string)) {
	e.complete.Store(&complete)
}

// Close ends the editor: the terminal is given back if a line was being
// typed, the history file is closed, nothing more is drawn, and a
// ReadLine that is waiting returns io.EOF, as every one after it does.
// Closing an editor twice does nothing more.
//
// Close is the one call another goroutine may make while a line is read.
// The read it ends is left behind at the terminal, where it takes the
// next key that is pressed: close an editor that is reading only on the
// way out of the process.
func (e *Editor) Close() error {
	if e.closed.Swap(true) {
		return nil
	}
	// This is what readline's own Close does, less two steps. It would
	// wait for the goroutine that reads the terminal, and that wait races
	// with the goroutine's start where an editor is closed before a line
	// is read (readline v1.5.1, terminal.go: the goroutine adds itself to
	// the group that is waited on). And it would have a ReadLine that is
	// waiting return before readline is done with the line, which leaves
	// a goroutine of readline's behind for good.
	//
	// With its input closed, a read of the terminal ends, and every one
	// after it; the goroutine that reads the terminal is sent to read, so
	// that it finds that out where it was waiting to be; and what it
	// finds ends the line being read, and readline's other goroutine.
	e.in.Close()
	e.rl.Terminal.KickRead()
	e.rl.Config.Stdin.Close()
	err := e.mode.giveBack()
	if e.history != nil {
		err = errors.Join(err, e.history.Close())
	}
	return err
}

// completion is the editor's completion as readline asks for it.
type completion struct{ e *Editor }

// Do answers readline with what the line could go on with at pos: what is
// left of each candidate after the part of it that is typed, and how long
// that part is.
func (c completion) Do(line []rune, pos int) ([][]rune, int) {
	complete := c.e.complete.Load()
	if complete == nil {
		return nil, 0
	}
	typed := string(line[:pos])
	start, candidates := (*complete)(typed)
	if start < 0 || start > len(typed) {
		return nil, 0
	}
	word := typed[start:]
	var rest [][]rune
	for _, candidate := range candidates {
		// readline writes a candidate as it is: one with a character a
		// terminal would act on is not offered.
		after, begins := strings.CutPrefix(candidate, word)
		if begins && !strings.ContainsFunc(candidate, unicode.IsControl) {
			rest = append(rest, []rune(after))
		}
	}
	return rest, utf8.RuneCountInString(word)
}
