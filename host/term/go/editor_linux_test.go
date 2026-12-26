//go:build linux

package term

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/boru-lang/boru/host/go/repl"
)

// The keys a terminal sends.
const (
	enter     = "\r"
	tab       = "\t"
	ctrlA     = "\x01" // to the start of the line
	ctrlC     = "\x03"
	ctrlD     = "\x04"
	ctrlZ     = "\x1a"
	backspace = "\x7f"
	up        = "\x1b[A"
)

// editor makes an editor at the screen's terminal.
func editor(t *testing.T, s *screen, o Options) *Editor {
	t.Helper()
	o.In, o.Out = s.terminal, s.terminal
	ed, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ed.Close() })
	return ed
}

// entered is what a ReadLine returned.
type entered struct {
	line string
	err  error
}

// read starts a ReadLine, waits for its prompt, and returns where its
// result comes.
func read(s *screen, ed *Editor) <-chan entered {
	s.t.Helper()
	prompt := s.prompt()
	result := make(chan entered, 1)
	go func() {
		line, err := ed.ReadLine(prompt)
		result <- entered{line, err}
	}()
	s.shows(prompt)
	return result
}

// wait is the result of a ReadLine, which must come.
func wait(t *testing.T, result <-chan entered) entered {
	t.Helper()
	select {
	case got := <-result:
		return got
	case <-time.After(10 * time.Second):
		t.Fatal("ReadLine did not return")
		return entered{}
	}
}

// line reads one line: it shows the prompt, types keys, and returns what
// was entered.
func line(s *screen, ed *Editor, keys string) entered {
	s.t.Helper()
	result := read(s, ed)
	s.press(keys)
	return wait(s.t, result)
}

// A line is edited before it is entered: what is typed can be taken back
// and added to anywhere in it.
func TestALineIsEdited(t *testing.T) {
	s := newScreen(t, 80)
	ed := editor(t, s, Options{})
	got := line(s, ed, "add 23"+backspace+ctrlA+"1 "+enter)
	if got.line != "1 add 2" || got.err != nil {
		t.Errorf("the line entered is %q (%v), want %q", got.line, got.err, "1 add 2")
	}
	// The line is drawn as it is typed.
	s.shows("1 add 2")
}

// The terminal is raw only while a line is typed. In between it is as a
// program expects one: it echoes, gives whole lines, and sends an
// interrupt for Ctrl-C — which is what makes Ctrl-C reach a line that is
// running.
func TestTheTerminalIsTheEditorsOnlyWhileALineIsTyped(t *testing.T) {
	s := newScreen(t, 80)
	if !s.cooked() {
		t.Fatal("a new terminal is not as a program expects it")
	}
	ed := editor(t, s, Options{})
	if !s.cooked() {
		t.Error("making an editor changed the terminal")
	}
	result := read(s, ed)
	if s.cooked() {
		t.Error("the terminal is not the editor's while a line is typed")
	}
	s.press("1" + enter)
	if got := wait(t, result); got.line != "1" || got.err != nil {
		t.Errorf("entered %q (%v)", got.line, got.err)
	}
	if !s.cooked() {
		t.Error("the terminal was not given back when the line was entered")
	}

	// A line given up, and the end of the input, give it back as well.
	if got := line(s, ed, "half a li"+ctrlC); !errors.Is(got.err, repl.ErrInterrupt) || got.line != "" {
		t.Errorf("Ctrl-C: %q, %v; want no line and repl.ErrInterrupt", got.line, got.err)
	}
	if !s.cooked() {
		t.Error("the terminal was not given back when the line was given up")
	}
	if got := line(s, ed, ctrlD); got.err != io.EOF {
		t.Errorf("Ctrl-D on an empty line: %q, %v; want io.EOF", got.line, got.err)
	}
	if !s.cooked() {
		t.Error("the terminal was not given back at the end of the input")
	}
}

// Ctrl-D ends the input only on an empty line: with a line typed it takes
// out the character under the cursor, as it does in a shell.
func TestCtrlDOnALineThatIsNotEmpty(t *testing.T) {
	s := newScreen(t, 80)
	ed := editor(t, s, Options{})
	got := line(s, ed, "x12"+ctrlA+ctrlD+enter)
	if got.line != "12" || got.err != nil {
		t.Errorf("entered %q (%v), want %q", got.line, got.err, "12")
	}
}

// What is recorded comes back with the up arrow, the last entry first,
// and is in the history file, which is its owner's alone. An entry that
// begins with a space leaves no trace.
func TestHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history")
	s := newScreen(t, 80)
	ed := editor(t, s, Options{History: path})

	ed.Record("1 add 2")
	ed.Record("1 add 2") // entered twice running: kept once
	ed.Record(" secret 1")
	ed.Record("")
	ed.Record("   ")
	ed.Record("def f (fn [[x]\n  x add 1\n\n])") // a program of several lines, one of them blank
	ed.Record("a line with \x1b[2J in it")
	ed.Record("/stack")

	if got := line(s, ed, up+enter); got.line != "/stack" {
		t.Errorf("the up arrow brought back %q, want the last entry", got.line)
	}
	if got := line(s, ed, up+up+enter); got.line != "])" {
		t.Errorf("the up arrow, twice, brought back %q", got.line)
	}
	if got := line(s, ed, up+up+up+up+up+enter); got.line != "1 add 2" {
		t.Errorf("the up arrow, five times, brought back %q", got.line)
	}

	want := "1 add 2\ndef f (fn [[x]\n  x add 1\n])\n/stack\n"
	kept, err := os.ReadFile(path)
	if err != nil || string(kept) != want {
		t.Errorf("the history file holds %q (%v), want %q", kept, err, want)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the history file's mode is %v (%v), want its owner's alone", info.Mode().Perm(), err)
	}

	// Another editor, later, has what the file holds.
	if err := ed.Close(); err != nil {
		t.Fatal(err)
	}
	later := editor(t, s, Options{History: path})
	if got := line(s, later, up+up+enter); got.line != "])" {
		t.Errorf("a later editor's up arrow, twice, brought back %q", got.line)
	}
	later.Record("2 mul 3")
	if kept, _ := os.ReadFile(path); string(kept) != want+"2 mul 3\n" {
		t.Errorf("after a later editor the history file holds %q", kept)
	}
}

// Without a history file the history lasts as long as the editor.
func TestHistoryWithNoFile(t *testing.T) {
	s := newScreen(t, 80)
	ed := editor(t, s, Options{})
	ed.Record("1 add 2")
	if got := line(s, ed, up+enter); got.line != "1 add 2" {
		t.Errorf("the up arrow brought back %q", got.line)
	}
}

// A history file that is there keeps its mode, and what no editor wrote
// in it is not brought back: a blank line, and a line with a character a
// terminal would act on.
func TestAHistoryFileThatIsThere(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history")
	if err := os.WriteFile(path, []byte("first\r\n\r\n\x1b[2Jcleared\nsecond\nno line break"), 0o640); err != nil {
		t.Fatal(err)
	}
	// The mode it has, whatever the process's mask took from the mode it
	// was made with.
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	s := newScreen(t, 80)
	ed := editor(t, s, Options{History: path})
	for i, want := range []string{"no line break", "second", "first"} {
		if got := line(s, ed, strings.Repeat(up, i+1)+enter); got.line != want {
			t.Errorf("the up arrow, %d times, brought back %q, want %q", i+1, got.line, want)
		}
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("the history file's mode is %v (%v), want the 0640 it had", info.Mode().Perm(), err)
	}
}

// A history file that cannot be opened, or cannot be read, is an error
// from New, with the terminal as it was.
func TestAHistoryFileThatCannotBeKept(t *testing.T) {
	s := newScreen(t, 80)
	dir := t.TempDir()
	pipe := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{
		"in a directory that is not there": filepath.Join(dir, "none", "history"),
		"a directory":                      dir,
		"a pipe":                           pipe,
	} {
		ed, err := New(Options{In: s.terminal, Out: s.terminal, History: path})
		if err == nil || ed != nil || !strings.HasPrefix(err.Error(), "term: the history file: ") {
			t.Errorf("%s: New returned %v, %v", name, ed, err)
		}
	}
	if !s.cooked() {
		t.Error("the terminal was changed")
	}
}

// The history is not worth a failure: on a disk that is full, what is
// entered is kept for as long as the editor is.
func TestAHistoryFileThatCannotBeWritten(t *testing.T) {
	s := newScreen(t, 80)
	ed := editor(t, s, Options{History: "/dev/full"})
	ed.Record("1 add 2")
	if got := line(s, ed, up+enter); got.line != "1 add 2" {
		t.Errorf("the up arrow brought back %q", got.line)
	}
}

// Tab completes the word being typed with what the editor was given to
// ask: one candidate is written out, and several are listed.
func TestCompletion(t *testing.T) {
	s := newScreen(t, 80)
	ed := editor(t, s, Options{})

	// With nothing to ask, Tab does nothing.
	if got := line(s, ed, "ad"+tab+enter); got.line != "ad" {
		t.Errorf("with no completion, Tab made the line %q", got.line)
	}

	asked := ""
	ed.CompleteWith(func(typed string) (int, []string) {
		asked = typed
		start := 1 + strings.LastIndexByte(typed, ' ')
		var candidates []string
		for _, word := range []string{"add", "admit", "sub", "ad\x1b[2J", "elsewhere"} {
			if word == "elsewhere" || strings.HasPrefix(word, typed[start:]) {
				candidates = append(candidates, word)
			}
		}
		return start, candidates
	})
	if got := line(s, ed, "1 su"+tab+" 2"+enter); got.line != "1 sub 2" {
		t.Errorf("Tab made the line %q, want the one candidate written out", got.line)
	}
	if asked != "1 su" {
		t.Errorf("the completion was asked about %q, want the line up to the cursor", asked)
	}

	// Several candidates are listed, and the line goes on. One that does
	// not begin with the word, and one a terminal would act on, are not
	// among them.
	result := read(s, ed)
	s.press("1 ad" + tab)
	s.shows("add")
	s.shows("admit")
	s.press("d" + enter)
	if got := wait(t, result); got.line != "1 add" {
		t.Errorf("after a list of candidates the line is %q", got.line)
	}
	// Once the next line's prompt is drawn, all that the last line drew
	// has been.
	if got := line(s, ed, enter); got.line != "" {
		t.Errorf("an empty line was entered as %q", got.line)
	}
	if drawn := s.ever(); strings.Contains(drawn, "elsewhere") || strings.Contains(drawn, "\x1b[2J") {
		t.Errorf("the candidates listed hold what is not one: %q", drawn)
	}

	// A completion that answers from outside the line offers nothing.
	for _, start := range []int{-1, 99} {
		ed.CompleteWith(func(string) (int, []string) { return start, []string{"add"} })
		if got := line(s, ed, "ad"+tab+enter); got.line != "ad" {
			t.Errorf("a completion from %d made the line %q", start, got.line)
		}
	}
}

// Close ends a line that is being typed: what was typed was not entered,
// and is no line.
func TestCloseEndsALineBeingTyped(t *testing.T) {
	settled(t) // the editors of the tests before this one are gone
	s := newScreen(t, 80)
	ed := editor(t, s, Options{History: filepath.Join(t.TempDir(), "history")})
	result := read(s, ed)
	s.press("half a li")
	s.shows("half a li")
	if err := ed.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	if !s.cooked() {
		t.Error("the terminal was not given back")
	}
	s.mark("<closed>")
	if got := wait(t, result); got.err != io.EOF || got.line != "" {
		t.Errorf("the line being typed came back as %q, %v; want no line and io.EOF", got.line, got.err)
	}
	// The read that Close ended is left at the terminal, and takes what
	// is typed next: a line, now that the terminal gives whole lines.
	// After that nothing is running, and nothing was drawn.
	s.echo(false)
	s.press("a line\n")
	settled(t)
	s.mark("<settled>")
	if drawn := s.ever(); !strings.Contains(drawn, "<closed><settled>") {
		t.Errorf("a closed editor drew: %q", drawn)
	}
	// Every read after it is the end of the input, and a second Close
	// does nothing.
	if got, err := ed.ReadLine("> "); err != io.EOF || got != "" {
		t.Errorf("a read after Close: %q, %v", got, err)
	}
	if err := ed.Close(); err != nil {
		t.Errorf("a second Close: %v", err)
	}
}

// An editor closed before it read a line leaves the terminal alone.
func TestCloseWithNoLineRead(t *testing.T) {
	s := newScreen(t, 80)
	ed := editor(t, s, Options{})
	if err := ed.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	if !s.cooked() {
		t.Error("the terminal was changed")
	}
}

// A terminal that goes away is the end of the input.
func TestTheTerminalGoesAway(t *testing.T) {
	// Before a line is read: the terminal's file is closed.
	s := newScreen(t, 80)
	ed := editor(t, s, Options{})
	s.terminal.Close()
	if got, err := ed.ReadLine("> "); err != io.EOF || got != "" {
		t.Errorf("a read at a closed terminal: %q, %v; want io.EOF", got, err)
	}
	if err := ed.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}

	// While a line is typed: the other end hangs up. What was typed was
	// not entered, and is not a line.
	s = newScreen(t, 80)
	ed = editor(t, s, Options{})
	result := read(s, ed)
	s.press("half a li")
	s.shows("half a li")
	s.keyboard.Close()
	if got := wait(t, result); got.err != io.EOF || got.line != "" {
		t.Errorf("a read at a terminal that hung up: %q, %v; want no line and io.EOF", got.line, got.err)
	}
	// Every read after it is the end of the input too.
	for range 2 {
		if got, err := ed.ReadLine("> "); err != io.EOF || got != "" {
			t.Errorf("a read after the terminal hung up: %q, %v; want io.EOF", got, err)
		}
	}
	// The terminal cannot be given back: it is gone.
	if err := ed.Close(); err == nil {
		t.Error("Close at a terminal that hung up returned no error")
	}

	// Before a line is read: the other end hangs up.
	s = newScreen(t, 80)
	ed = editor(t, s, Options{})
	s.keyboard.Close()
	if got, err := ed.ReadLine("> "); err != io.EOF || got != "" {
		t.Errorf("a read at a terminal that had hung up: %q, %v; want io.EOF", got, err)
	}

	// While a line is typed: the terminal's file is closed.
	s = newScreen(t, 80)
	ed = editor(t, s, Options{})
	result = read(s, ed)
	s.terminal.Close()
	if got := wait(t, result); got.err != io.EOF || got.line != "" {
		t.Errorf("a read at a terminal closed under it: %q, %v; want io.EOF", got.line, got.err)
	}
}

// A terminal that does not say how wide it is, as a new pseudo-terminal
// does not, is drawn for as one of 80 columns: a line longer than that is
// edited as any other, and the candidates for a word are listed. (readline
// divides by the width to lay them out.)
func TestATerminalThatDoesNotSayHowWideItIs(t *testing.T) {
	s := newScreen(t, 0)
	ed := editor(t, s, Options{})
	long := strings.Repeat("1 add ", 30) + "1"
	if got := line(s, ed, long+backspace+"2"+enter); got.line != long[:len(long)-1]+"2" || got.err != nil {
		t.Errorf("entered %q (%v)", got.line, got.err)
	}
	ed.CompleteWith(func(string) (int, []string) { return 0, []string{"add", "admit"} })
	result := read(s, ed)
	s.press("ad" + tab)
	s.shows("admit")
	s.press("d" + enter)
	if got := wait(t, result); got.line != "add" || got.err != nil {
		t.Errorf("after a list of candidates, entered %q (%v)", got.line, got.err)
	}
}

// New at what is not a terminal fails, and the process's own streams are
// what it takes when it is given none.
func TestNotATerminal(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	if ed, err := New(Options{In: r}); !errors.Is(err, ErrNotTerminal) || ed != nil {
		t.Errorf("New at a pipe returned %v, %v", ed, err)
	}

	stdin, stdout := os.Stdin, os.Stdout
	t.Cleanup(func() { os.Stdin, os.Stdout = stdin, stdout })
	os.Stdin = r
	if ed, err := New(Options{}); !errors.Is(err, ErrNotTerminal) || ed != nil {
		t.Errorf("New with the process's input a pipe returned %v, %v", ed, err)
	}

	s := newScreen(t, 80)
	os.Stdin, os.Stdout = s.terminal, s.terminal
	ed, err := New(Options{})
	if err != nil {
		t.Fatalf("New with the process's streams a terminal: %v", err)
	}
	t.Cleanup(func() { ed.Close() })
	if got := line(s, ed, "1"+enter); got.line != "1" || got.err != nil {
		t.Errorf("entered %q (%v)", got.line, got.err)
	}
}

// A host's file is left the kind of file it was. A file whose read can be
// given a deadline is one the runtime waits on for its reader, and it is
// still one after the package was asked about it, and after an editor was
// made at it, read a line and was closed. Asking a file for its
// descriptor outright (os.File.Fd) would have every later read of it wait
// in the kernel instead: past its deadline, and past the file's being
// closed.
func TestAHostsFileIsLeftTheKindItWas(t *testing.T) {
	s := newScreen(t, 80)
	t.Setenv("NO_COLOR", "")
	if !IsTerminal(s.terminal) || !Color(s.terminal) {
		t.Fatal("a terminal is no terminal, or has no colour")
	}
	ed := editor(t, s, Options{})
	if got := line(s, ed, "1"+enter); got.line != "1" || got.err != nil {
		t.Fatalf("entered %q (%v)", got.line, got.err)
	}
	if err := ed.Close(); err != nil {
		t.Fatal(err)
	}

	if err := s.terminal.SetReadDeadline(time.Now().Add(20 * time.Millisecond)); err != nil {
		t.Fatalf("the terminal's file takes no deadline: %v", err)
	}
	ended := make(chan error, 1)
	go func() {
		_, err := s.terminal.Read(make([]byte, 1))
		ended <- err
	}()
	select {
	case err := <-ended:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("a read of the terminal's file with a deadline ended with %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("a read of the terminal's file waited past its deadline")
	}
}

// The terminal's mode is given back as it was found, once: what the
// editor found when it took the terminal is what it puts back, however
// often it is asked to take it, and a mode the terminal was given after
// that is not the editor's to undo.
func TestTheTerminalsModeIsGivenBackAsFound(t *testing.T) {
	s := newScreen(t, 80)
	m := mode{with: func(do func(fd int)) error { return descriptor(s.terminal, do) }}
	if err := m.giveBack(); err != nil || !s.cooked() {
		t.Errorf("giving back a terminal that was not taken: %v", err)
	}
	for range 2 {
		if err := m.take(); err != nil || s.cooked() {
			t.Fatalf("taking the terminal: %v", err)
		}
	}
	if err := m.giveBack(); err != nil || !s.cooked() {
		t.Errorf("the terminal, taken twice, was not given back as it was found: %v", err)
	}
	s.echo(false)
	if err := m.giveBack(); err != nil || s.cooked() {
		t.Errorf("giving the terminal back a second time undid a mode set since: %v", err)
	}
}

// Close gives the terminal back only if a line is being typed: a mode
// the terminal was given since the last line was entered stays.
func TestCloseLeavesAModeSetSinceTheLastLine(t *testing.T) {
	s := newScreen(t, 80)
	ed := editor(t, s, Options{})
	if got := line(s, ed, "1"+enter); got.line != "1" {
		t.Fatalf("entered %q (%v)", got.line, got.err)
	}
	s.echo(false)
	if err := ed.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	if s.cooked() {
		t.Error("Close put back the mode the terminal had when the last line was typed")
	}
}

// Ctrl-Z is not acted on while a line is typed: the line goes on.
func TestCtrlZIsNotActedOn(t *testing.T) {
	s := newScreen(t, 80)
	ed := editor(t, s, Options{})
	if got := line(s, ed, "1 a"+ctrlZ+"dd 2"+enter); got.line != "1 add 2" || got.err != nil {
		t.Errorf("entered %q (%v), want %q", got.line, got.err, "1 add 2")
	}
}

// The width is the terminal's when a line starts: a line too long for a
// terminal that was made narrower since is drawn over two rows.
func TestTheWidthIsAskedWhenALineStarts(t *testing.T) {
	const up = "\x1b[A" // what the editor draws to go back up a row
	s := newScreen(t, 80)
	ed := editor(t, s, Options{})
	long := strings.Repeat("x", 30)
	if got := line(s, ed, long+enter); got.line != long {
		t.Fatalf("entered %q (%v)", got.line, got.err)
	}
	line(s, ed, enter) // all that the long line drew has been drawn
	wide := s.ever()
	if strings.Contains(wide, up) {
		t.Fatalf("a line of 30 was drawn over two rows of 80: %q", wide)
	}
	s.resize(20)
	if got := line(s, ed, long+enter); got.line != long {
		t.Fatalf("entered %q (%v)", got.line, got.err)
	}
	line(s, ed, enter)
	if narrow := s.ever()[len(wide):]; !strings.Contains(narrow, up) {
		t.Errorf("a line of 30 was drawn on one row of 20: %q", narrow)
	}
}

// An editor draws on what it is given to draw on: something that writes
// to the terminal will do, and the width is then the one the keys come
// from. A file that is not a terminal will not do: the editor's user
// would type unseen.
func TestWhatAnEditorDrawsOn(t *testing.T) {
	s := newScreen(t, 20)
	ed, err := New(Options{In: s.terminal, Out: struct{ io.Writer }{s.terminal}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ed.Close() })
	long := strings.Repeat("x", 30)
	if got := line(s, ed, long+enter); got.line != long || got.err != nil {
		t.Errorf("entered %q (%v)", got.line, got.err)
	}
	line(s, ed, enter)
	if !strings.Contains(s.ever(), "\x1b[A") {
		t.Errorf("a line of 30 was drawn on one row of 20: %q", s.ever())
	}

	file, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	if ed, err := New(Options{In: s.terminal, Out: file}); !errors.Is(err, ErrNotTerminal) || ed != nil {
		t.Errorf("New with a file to draw on returned %v, %v", ed, err)
	}
}

// settled waits until no goroutine is an editor's: readline's own, and
// the ones that read a terminal for it. It fails if they do not end.
func settled(t *testing.T) {
	t.Helper()
	buf := make([]byte, 1<<20)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		var editing []string
		for stack := range strings.SplitSeq(string(buf[:runtime.Stack(buf, true)]), "\n\n") {
			if strings.Contains(stack, "github.com/chzyer/readline.") {
				editing = append(editing, stack)
			}
		}
		if len(editing) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d goroutines of an editor's are still running:\n%s", len(editing), strings.Join(editing, "\n\n"))
		}
	}
}

// An editor that is closed between two lines leaves nothing running, and
// draws nothing more: what readline does on its way out goes nowhere.
func TestAClosedEditorLeavesNothingRunning(t *testing.T) {
	settled(t) // the editors of the tests before this one are gone
	s := newScreen(t, 80)
	ed := editor(t, s, Options{})
	if got := line(s, ed, "1"+enter); got.line != "1" {
		t.Fatalf("entered %q (%v)", got.line, got.err)
	}
	if err := ed.Close(); err != nil {
		t.Fatal(err)
	}
	s.mark("<closed>")
	settled(t)
	s.mark("<settled>")
	if drawn := s.ever(); !strings.Contains(drawn, "<closed><settled>") {
		t.Errorf("a closed editor drew: %q", drawn)
	}
}
