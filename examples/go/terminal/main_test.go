package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	host "github.com/boru-lang/boru/host/go"
	"github.com/boru-lang/boru/host/go/repl"
)

// script runs the lines through `terminal` as a script: its standard
// input is a file, so there is no terminal to edit at.
func script(t *testing.T, args []string, lines ...string) (stdout, stderr string, status int) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "script.boru")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	var out, errs bytes.Buffer
	status = run(context.Background(), args, in, &out, &errs)
	return out.String(), errs.String(), status
}

// From a file the lines are a script, as they are for tier2 --repl: what
// a line defines is there for the next, the stack is kept, a program may
// take several lines, a command is answered, and nothing is written but
// what the lines leave. The history file is an editor's: with no terminal
// none is made.
func TestAScript(t *testing.T) {
	history := filepath.Join(t.TempDir(), "history")
	stdout, stderr, status := script(t, []string{history},
		`def double fn [[n:Integer] [Integer] [n mul 2]]`,
		`double 21`,
		`[1 2`,
		`   3]`,
		`/clear`,
		`import "boru:math-util"  MathUtil.sqrt 16.0`,
	)
	if want := "42\n42 [1 2 3]\n4.0\n"; stdout != want || stderr != "" || status != 0 {
		t.Errorf("status %d, standard output %q, want %q; standard error %q", status, stdout, want, stderr)
	}
	if _, err := os.Stat(history); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the history file: %v, want none made", err)
	}
}

// A script ends at its first error, with status 1, and the error is
// written plain: what it is written to is no terminal. A line is checked
// before it runs, and one the check refuses is not run.
func TestAScriptEndsAtItsFirstError(t *testing.T) {
	stdout, stderr, status := script(t, nil, `1 add 2`, `nosuch`, `3 add 4`)
	if stdout != "3\n" || status != 1 || !strings.HasPrefix(stderr, "error: [boru/undefined_word]: undefined word: nosuch\n") {
		t.Errorf("status %d, standard output %q, standard error %q", status, stdout, stderr)
	}
	if note := "the static check refused the program; nothing was run"; !strings.Contains(stderr, note) {
		t.Errorf("standard error %q, want the note %q", stderr, note)
	}
}

// A line is bounded as any run is.
func TestALineIsBounded(t *testing.T) {
	saved := maxSteps
	t.Cleanup(func() { maxSteps = saved })
	maxSteps = 1000
	stdout, stderr, status := script(t, nil, `while [true] []`)
	if stdout != "" || status != 1 || !strings.HasPrefix(stderr, "error: [boru/evaluation_limit]: evaluation exceeded the run's step limit of 1000") {
		t.Errorf("status %d, standard output %q, standard error %q", status, stdout, stderr)
	}
}

// It takes one argument and no more.
func TestUsage(t *testing.T) {
	stdout, stderr, status := script(t, []string{"history", "more"}, `1 add 2`)
	if stdout != "" || status != 2 || stderr != "usage: terminal [history-file]\n" {
		t.Errorf("status %d, standard output %q, standard error %q", status, stdout, stderr)
	}
}

// A set that fails ends the program before a line is read, and its
// error's text is escaped.
func TestASetFails(t *testing.T) {
	saved := sets
	t.Cleanup(func() { sets = saved })
	sets = append(sets[:len(sets):len(sets)], func(*host.Registry) error { return errors.New("no \x1b[2J words") })
	stdout, stderr, status := script(t, nil, `1 add 2`)
	if stdout != "" || status != 1 || stderr != "error: no \\u001b[2J words\n" {
		t.Errorf("status %d, standard output %q, standard error %q", status, stdout, stderr)
	}
}

// A command the loop cannot take ends the program before a line is read.
func TestACommandIsRefused(t *testing.T) {
	saved := commands
	t.Cleanup(func() { commands = saved })
	commands = []repl.Command{{Name: "no run"}}
	stdout, stderr, status := script(t, nil, `1 add 2`)
	if stdout != "" || status != 1 || !strings.HasPrefix(stderr, `error: repl.New: command "no run"`) {
		t.Errorf("status %d, standard output %q, standard error %q", status, stdout, stderr)
	}
}

// main reads the process's input and exits with run's status.
func TestMainExits(t *testing.T) {
	savedExit, savedArgs, savedStdin, savedStdout := exit, os.Args, os.Stdin, os.Stdout
	t.Cleanup(func() { exit, os.Args, os.Stdin, os.Stdout = savedExit, savedArgs, savedStdin, savedStdout })
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "stdin"), []byte("1 add 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(filepath.Join(dir, "stdin"))
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	os.Stdin, os.Stdout, os.Args = in, out, []string{"terminal"}
	status := -1
	exit = func(code int) { status = code }
	main()
	if status != 0 {
		t.Errorf("main exited %d, want 0", status)
	}
	if wrote, err := os.ReadFile(out.Name()); err != nil || string(wrote) != "3\n" {
		t.Errorf("main wrote %q (%v), want %q", wrote, err, "3\n")
	}
}
