package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	host "github.com/boru-lang/boru/host/go"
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
		{"a word of the program's", []string{`def twice fn [[s:String] [List] [[s s]]]  twice (greet "world")`}, 0, "['hello, world' 'hello, world']\n", ""},
		{"a branch", []string{`if true [greet "world"] ["no"]`}, 0, "'hello, world'\n", ""},
		{"no program", nil, 2, "", "usage: tier1 program...\n"},
		{"a word the host has not", []string{`greetz "world"`}, 1, "", "error: [boru/undefined_word]: undefined word: greetz\n  --> 1:1\n  1 | greetz"},
		{"no arithmetic at tier 1", []string{`1 add 2`}, 1, "", "error: [boru/undefined_word]: undefined word: add"},
		{"a source that does not parse", []string{`[1 2`}, 1, "", "error: [boru/unfinished_input]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := run(context.Background(), tc.args, &stdout, &stderr); got != tc.status {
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
	if got := run(context.Background(), []string{`while [true] []`}, &stdout, &stderr); got != 1 {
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
	if got := run(context.Background(), []string{`greet "world"`}, &stdout, &stderr); got != 1 {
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
	if got := run(ctx, []string{`greet "world"`}, &stdout, &stderr); got != 1 {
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
	os.Stdout, os.Args = f, []string{"tier1", `greet "world"`}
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
