package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/iotest"

	host "github.com/boru-lang/boru/host/go"
)

// doc is the standard input TestRun's programs read.
const doc = `{"name":"boru","tags":["cli","lib"]}`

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
		{"the standard input", []string{`import "boru:parselang"  def d (parse json (input))  d.tags`}, 0, "['cli' 'lib']\n", ""},
		{"one format to another", []string{`import "boru:parselang"  import "boru:emitlang"  emit yaml (parse json (input))`}, 0, "'name: boru\\ntags:\\n  - cli\\n  - lib'\n", ""},
		{"a query", []string{`import "boru:minilang"  [1 2 3] mini jq "map(. * 10)"`}, 0, "[[10 20 30]]\n", ""},
		{"a grammar of the program's", []string{`import "boru:parse"  def g Parse.grammar  Parse.abnf g "op = \"inc\" / \"dec\"" {start:"op"}  def op (Parse.parser g)  parse op "inc"`}, 0, "{kids:[] rule:'op' src:'inc'}\n", ""},
		{"Unicode normalisation", []string{`import "boru:string-util"  size (StringUtil.normalize "e\u0301")`}, 0, "1\n", ""},
		{"a module's body reads the importer's input", []string{`import module [export "M" {d: (input)}]  M.d`}, 0, "'" + doc + "'\n", ""},
		{"no program", nil, 2, "", "usage: tier3 program...\n"},
		{"a word the host has not", []string{`greetz "world"`}, 1, "", "error: [boru/undefined_word]: undefined word: greetz\n  --> 1:1\n  1 | greetz"},
		{"no print at tier 3", []string{`print 1`}, 1, "", "error: [boru/undefined_word]: undefined word: print"},
		{"no module that reaches outside the run", []string{`import "boru:io"`}, 1, "", "error: [boru/runtime_error]: import: unknown native module: boru:io\n  --> 1:1\n  1 | import \"boru:io\"\n      ^^^^^^ "},
		{"a source that does not parse", []string{`[1 2`}, 1, "", "error: [boru/unfinished_input]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := run(context.Background(), tc.args, strings.NewReader(doc), &stdout, &stderr); got != tc.status {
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

// A read of the standard input that fails ends the run with the read's
// error, escaped.
func TestInputFails(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if got := run(context.Background(), []string{`input`}, iotest.ErrReader(errors.New("no \x1b[2J input")), &stdout, &stderr); got != 1 {
		t.Errorf("status %d, want 1", got)
	}
	if got, want := stderr.String(), "error: [boru/host_error]: input: no \\u001b[2J input\n  --> 1:1\n  1 | input\n      ^^^^^ input: no \\u001b[2J input\n"; got != want {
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
	os.Stdout, os.Args = f, []string{"tier3", `greet "world"`}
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
