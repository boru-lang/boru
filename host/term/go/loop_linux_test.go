//go:build linux

package term

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	basic "github.com/boru-lang/boru/basic/go"
	host "github.com/boru-lang/boru/host/go"
	"github.com/boru-lang/boru/host/go/repl"
	pure "github.com/boru-lang/boru/pure/go"
)

// hostAtItsTerminal, set in the environment, has this test binary be a
// host at its terminal (atItsTerminal) in place of running its tests. Its
// value names the host's history file.
const hostAtItsTerminal = "BORU_TERM_TEST_HOST_AT_ITS_TERMINAL"

func TestMain(m *testing.M) {
	if history, isHost := os.LookupEnv(hostAtItsTerminal); isHost {
		os.Exit(atItsTerminal(history))
	}
	os.Exit(m.Run())
}

// conversation is a session of the pure tier that writes to out, with one
// word of the host's: `wait`, which writes "waiting" and then waits until
// its line is ended.
func conversation(out io.Writer) (*host.Session, error) {
	e, err := host.New(host.Options{
		Install: []host.Set{basic.Register, pure.Register, pure.InstallMacro},
		Out:     out,
		Err:     out,
	})
	if err != nil {
		return nil, err
	}
	err = e.Command("wait", host.Args(), func(c *host.Call) error {
		if c.Modelled() {
			return nil
		}
		fmt.Fprintln(c.Out(), "waiting")
		<-c.Context().Done()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return e.Session(host.SessionOptions{}), nil
}

// atItsTerminal is a host as the package's comment has one: a loop that
// reads with an editor at the process's own terminal, and an interrupt
// that ends the line that is running. It returns the process's status.
func atItsTerminal(history string) int {
	session, err := conversation(os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	editor, err := New(Options{History: history})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer editor.Close()
	defer Interrupts(func() { session.Cancel() })()
	loop, err := repl.New(session, repl.Options{
		Editor: editor,
		Out:    os.Stdout,
		Err:    os.Stderr,
		Color:  Color(os.Stderr),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	return loop.Run(context.Background())
}

// ended waits for a status, which must come.
func ended[T any](t *testing.T, status <-chan T) T {
	t.Helper()
	select {
	case got := <-status:
		return got
	case <-time.After(10 * time.Second):
		t.Fatal("the loop did not end")
		panic("unreachable")
	}
}

// A loop that reads with an editor: a program goes over as many lines as
// it takes, with the prompt that says so; what it leaves is shown; a
// command's name is completed; an error is reported in colour, and a line
// that is given up is forgotten, with the prompt back after either; what
// was entered is brought back, and is in the history file; an interrupt
// ends the line that is running; and Ctrl-D ends the loop.
func TestALoopAtATerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	s := newScreen(t, 80)
	history := filepath.Join(t.TempDir(), "history")
	ed := editor(t, s, Options{History: history})
	session, err := conversation(s.terminal)
	if err != nil {
		t.Fatal(err)
	}
	defer Interrupts(func() { session.Cancel() })()
	loop, err := repl.New(session, repl.Options{
		Editor: ed, Out: s.terminal, Err: s.terminal,
		Prompt: ">> ", Continue: ".. ", Color: Color(s.terminal),
	})
	if err != nil {
		t.Fatal(err)
	}
	status := make(chan int, 1)
	go func() { status <- loop.Run(context.Background()) }()

	s.shows(">> ")
	s.press("[1" + enter)
	s.shows(".. ")
	s.press("  2]" + enter)
	s.shows("[1 2]")

	s.shows(">> ")
	s.press("/he" + tab + enter)
	s.shows("/quit") // the help names every command

	s.shows(">> ")
	s.press("nope" + enter)
	s.shows("error: \x1b[1m\x1b[31m[boru/")

	s.shows(">> ")
	s.press("[1" + enter)
	s.shows(".. ")
	s.press("2" + ctrlC)
	s.shows(">> ")
	s.press("3 add 4" + enter)
	s.shows("7")

	s.shows(">> ")
	s.press(up + enter)
	s.shows("7")

	// While a line runs the terminal is as a program expects it, so that
	// Ctrl-C has it send the process an interrupt. This terminal is not
	// the process's own, so the test sends the interrupt itself
	// (TestAHostAtItsTerminal is at one that is).
	s.shows(">> ")
	s.press("wait" + enter)
	s.shows("waiting")
	if !s.cooked() {
		t.Error("the terminal is the editor's while a line runs")
	}
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	s.shows("cancelled")
	s.shows(">> ")
	s.press("5 add 4" + enter)
	s.shows("9")

	s.shows(">> ")
	s.press(ctrlD)
	if got := ended(t, status); got != 0 {
		t.Errorf("the loop ended with status %d, want 0", got)
	}
	want := "[1\n  2]\n/help\nnope\n3 add 4\nwait\n5 add 4\n"
	if kept, err := os.ReadFile(history); err != nil || string(kept) != want {
		t.Errorf("the history file holds %q (%v), want %q", kept, err, want)
	}
}

// A host at its own terminal, as a person starts one: this test binary,
// started again with a terminal for its streams and for its controlling
// terminal. The keys are all the test sends it. Ctrl-C while a line runs
// is the terminal's to act on — it interrupts the process — and the line
// ends, with the prompt back; Ctrl-C while a line is typed is the
// editor's, and gives the line up.
func TestAHostAtItsTerminal(t *testing.T) {
	s := newScreen(t, 80)
	history := filepath.Join(t.TempDir(), "history")
	host := exec.Command(os.Args[0])
	host.Env = append(os.Environ(), hostAtItsTerminal+"="+history, "NO_COLOR=1")
	host.Stdin, host.Stdout, host.Stderr = s.terminal, s.terminal, s.terminal
	host.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := host.Start(); err != nil {
		t.Fatal(err)
	}
	left := make(chan error, 1)
	go func() { left <- host.Wait() }()
	t.Cleanup(func() { host.Process.Kill() })

	s.shows("> ")
	s.press("wait" + enter)
	s.shows("waiting")
	s.press(ctrlC)
	s.shows("cancelled")

	s.shows("> ")
	s.press("half a li")
	s.shows("half a li")
	s.press(ctrlC)
	s.shows("^C")

	s.shows("> ")
	s.press("3 add 4" + enter)
	s.shows("7")

	s.shows("> ")
	s.press(ctrlD)
	if err := ended(t, left); err != nil {
		t.Errorf("the host ended with %v, want status 0; the screen showed %q", err, s.ever())
	}
	if !s.cooked() {
		t.Error("the host left the terminal its editor's")
	}
	if kept, err := os.ReadFile(history); err != nil || string(kept) != "wait\n3 add 4\n" {
		t.Errorf("the history file holds %q (%v)", kept, err)
	}
}
