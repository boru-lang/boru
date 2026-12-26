package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	host "github.com/boru-lang/boru/host/go"
	"github.com/boru-lang/boru/host/go/repl"
)

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		status int
		stdout string
		stderr string // what standard error starts with
	}{
		{"one argument", []string{`greet "world"`}, 0, "'hello, world'\n", ""},
		{"the arguments are one program", []string{"greet", `"world"`}, 0, "'hello, world'\n", ""},
		{"each value on a line", []string{`1 "two" [3] {four:4}`}, 0, "1\n'two'\n[3]\n{four:4}\n", ""},
		{"a terminal's control escaped", []string{`greet "\u001b[2J"`}, 0, "'hello, \\u001b[2J'\n", ""},
		{"a word of the program's", []string{`def fact fn [[n:Integer] [Integer] [if (n lte 1) [1] [n mul (fact (n sub 1))]]]  fact 20`}, 0, "2432902008176640000\n", ""},
		{"a pure module", []string{`import "boru:math-util"  MathUtil.sqrt 2.0`}, 0, "1.4142135623730951\n", ""},
		{"a module of the program's", []string{`import module [export "M" {x: 1}]  M.x add 1`}, 0, "2\n", ""},
		{"a macro", []string{`def twice (macro [[e] [quote [unquote e add unquote e]]])  twice 21`}, 0, "42\n", ""},
		{"no program", nil, 2, "", "usage: tier2 program... | tier2 --repl\n"},
		{"a word the host has not", []string{`greetz "world"`}, 1, "", "error: [boru/undefined_word]: undefined word: greetz\n  --> 1:1\n  1 | greetz"},
		{"no print at tier 2", []string{`print 1`}, 1, "", "error: [boru/undefined_word]: undefined word: print"},
		{"no module that reaches outside the run", []string{`import "boru:io"`}, 1, "", "error: [boru/runtime_error]: import: unknown native module: boru:io\n  --> 1:1\n  1 | import \"boru:io\"\n      ^^^^^^ "},
		{"a source that does not parse", []string{`[1 2`}, 1, "", "error: [boru/unfinished_input]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := run(context.Background(), tc.args, strings.NewReader(""), &stdout, &stderr); got != tc.status {
				t.Errorf("status %d, want %d; standard error:\n%s", got, tc.status, stderr.String())
			}
			if got := stdout.String(); got != tc.stdout {
				t.Errorf("standard output %q, want %q", got, tc.stdout)
			}
			if got := stderr.String(); !strings.HasPrefix(got, tc.stderr) || tc.stderr == "" && got != "" {
				t.Errorf("standard error %q, want it to start %q", got, tc.stderr)
			}
		})
	}
}

// A run is bounded: past maxSteps, the program ends with an evaluation_limit
// error.
func TestARunIsBounded(t *testing.T) {
	saved := maxSteps
	t.Cleanup(func() { maxSteps = saved })
	maxSteps = 1000
	var stdout, stderr bytes.Buffer
	if got := run(context.Background(), []string{`while [true] []`}, strings.NewReader(""), &stdout, &stderr); got != 1 {
		t.Errorf("status %d, want 1", got)
	}
	if got, want := stderr.String(), "error: [boru/evaluation_limit]: evaluation exceeded the run's step limit of 1000"; !strings.HasPrefix(got, want) {
		t.Errorf("standard error %q, want it to start %q", got, want)
	}
}

// A set that fails ends the run before it starts, and its error's text is
// escaped.
func TestASetFails(t *testing.T) {
	saved := sets
	t.Cleanup(func() { sets = saved })
	sets = append(sets[:len(sets):len(sets)], func(*host.Registry) error { return errors.New("no \x1b[2J words") })
	var stdout, stderr bytes.Buffer
	if got := run(context.Background(), []string{`greet "world"`}, strings.NewReader(""), &stdout, &stderr); got != 1 {
		t.Errorf("status %d, want 1", got)
	}
	if got, want := stderr.String(), "error: no \\u001b[2J words\n"; got != want {
		t.Errorf("standard error %q, want %q", got, want)
	}
	if stdout.Len() != 0 {
		t.Errorf("standard output %q, want none", stdout.String())
	}
}

// A run ends with its context: an interrupt cancels it, and the program
// fails as cancelled.
func TestARunEndsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer
	if got := run(ctx, []string{`greet "world"`}, strings.NewReader(""), &stdout, &stderr); got != 1 {
		t.Errorf("status %d, want 1", got)
	}
	if got, want := stderr.String(), "error: [boru/cancelled]: the run was cancelled"; !strings.HasPrefix(got, want) {
		t.Errorf("standard error %q, want it to start %q", got, want)
	}
	if stdout.Len() != 0 {
		t.Errorf("standard output %q, want none", stdout.String())
	}
}

// main runs the process's arguments and exits with run's status.
func TestMainExits(t *testing.T) {
	savedExit, savedArgs, savedStdout := exit, os.Args, os.Stdout
	t.Cleanup(func() { exit, os.Args, os.Stdout = savedExit, savedArgs, savedStdout })
	f, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	os.Stdout, os.Args = f, []string{"tier2", `greet "world"`}
	status := -1
	exit = func(code int) { status = code }
	main()
	if status != 0 {
		t.Errorf("main exited %d, want 0", status)
	}
	if out, err := os.ReadFile(f.Name()); err != nil || string(out) != "'hello, world'\n" {
		t.Errorf("main wrote %q (%v), want %q", out, err, "'hello, world'\n")
	}
}

// typed runs the lines through `tier2 --repl`, as a script from a pipe
// or, with onTerminal, as typed at a prompt.
func typed(t *testing.T, onTerminal bool, lines ...string) (stdout, stderr string, status int) {
	t.Helper()
	saved := terminal
	t.Cleanup(func() { terminal = saved })
	terminal = func(io.Reader) bool { return onTerminal }
	var out, errs bytes.Buffer
	status = run(context.Background(), []string{"--repl"}, strings.NewReader(strings.Join(lines, "\n")+"\n"), &out, &errs)
	return out.String(), errs.String(), status
}

// From a pipe the lines are a script: what a line defines is there for
// the next, the stack is kept, a program may take several lines, and
// nothing is written but what the lines leave.
func TestReplReadsAScript(t *testing.T) {
	stdout, stderr, status := typed(t, false,
		`def double fn [[n:Integer] [Integer] [n mul 2]]`,
		`double 21`,
		`1`,
		`add`,
		`[1 2`,
		`   3]`,
		`/clear`,
		`import "boru:math-util"  MathUtil.sqrt 16.0`,
	)
	if want := "42\n42 1\n43\n43 [1 2 3]\n4.0\n"; stdout != want || stderr != "" || status != 0 {
		t.Errorf("status %d, standard output %q, want %q; standard error %q", status, stdout, want, stderr)
	}
}

// A script ends at its first error, with status 1.
func TestAScriptEndsAtItsFirstError(t *testing.T) {
	stdout, stderr, status := typed(t, false, `1 add 2`, `nosuch`, `3 add 4`)
	if stdout != "3\n" || status != 1 || !strings.HasPrefix(stderr, "error: [boru/undefined_word]: undefined word: nosuch\n") {
		t.Errorf("status %d, standard output %q, standard error %q", status, stdout, stderr)
	}
}

// On a terminal there is a prompt, an error is reported and the next line
// is read, and the line that failed has left nothing: the name it defined
// before it failed is free.
func TestReplAtAPrompt(t *testing.T) {
	stdout, stderr, status := typed(t, true,
		`1 2`,
		`def x 10 nosuch`,
		`def x 5`,
		`x add`,
		`[x`,
		`]`,
		`/stack 1`,
		`/quit`,
		`99`,
	)
	if want := "> 1 2\n> > 1 2\n> 1 7\n> . 1 7 [5]\n>   [2] [5]\n> "; stdout != want || status != 0 {
		t.Errorf("status %d, standard output %q, want %q", status, stdout, want)
	}
	if !strings.HasPrefix(stderr, "error: [boru/undefined_word]: undefined word: nosuch\n") || strings.Count(stderr, "error:") != 1 {
		t.Errorf("standard error %q, want the one error", stderr)
	}
}

// A run of the REPL is bounded as any run is, a line at a time.
func TestAReplLineIsBounded(t *testing.T) {
	saved := maxSteps
	t.Cleanup(func() { maxSteps = saved })
	maxSteps = 1000
	stdout, stderr, status := typed(t, true, `while [true] []`, `1 add 2`)
	if stdout != "> > 3\n> \n" || status != 0 || !strings.HasPrefix(stderr, "error: [boru/evaluation_limit]") {
		t.Errorf("status %d, standard output %q, standard error %q", status, stdout, stderr)
	}
}

// A command the loop cannot take ends the REPL before it starts.
func TestAReplCommandIsRefused(t *testing.T) {
	saved := commands
	t.Cleanup(func() { commands = saved })
	commands = []repl.Command{{Name: "no run"}}
	stdout, stderr, status := typed(t, false, `1`)
	if stdout != "" || status != 1 || !strings.HasPrefix(stderr, `error: repl.New: command "no run"`) {
		t.Errorf("status %d, standard output %q, standard error %q", status, stdout, stderr)
	}
}

// terminal says a character device is a terminal, and nothing else is.
func TestTerminal(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	if !terminal(null) {
		t.Errorf("%s is a character device, and terminal says it is not one", os.DevNull)
	}
	regular, err := os.Create(filepath.Join(t.TempDir(), "script"))
	if err != nil {
		t.Fatal(err)
	}
	defer regular.Close()
	if terminal(regular) {
		t.Error("terminal took a regular file for a terminal")
	}
	if terminal(strings.NewReader("")) {
		t.Error("terminal took a reader that is no file for a terminal")
	}
	closed, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	if terminal(closed) {
		t.Error("terminal took a closed file for a terminal")
	}
}
