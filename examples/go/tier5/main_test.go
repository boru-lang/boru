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

// TestRun's programs read the files in testdata, and the standard input
// "a\nb\n". None may write one.
func TestRun(t *testing.T) {
	t.Setenv("BORU_TIER5", "yes")
	t.Setenv("HOME", t.TempDir())
	t.Cleanup(func() {
		if err := os.Remove("testdata/new.txt"); err == nil {
			t.Error("a program wrote testdata/new.txt")
		}
	})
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
		{"print writes to standard output", []string{`print "hello"`}, 0, "hello\n", ""},
		{"a file read", []string{`import "boru:io"  IO.read (make Pathon "testdata/hello.txt")`}, 0, "'hello, file\\n'\n", ""},
		{"the standard input, a line at a time", []string{`import "boru:io"  [(IO.read-line IO.stdin) (IO.read IO.stdin)]`}, 0, "['a' 'b\\n']\n", ""},
		{"the environment the policy allows", []string{`import "boru:io"  [(IO.env "BORU_TIER5") (IO.env "HOME")]`}, 0, "['yes' None]\n", ""},
		{"a module's body shares the importer's input", []string{`import "boru:io"  import module [import "boru:io" export "M" {l: (IO.read-line IO.stdin)}]  [M.l (IO.read-line IO.stdin)]`}, 0, "['a' 'b']\n", ""},
		{"a module's body has the importer's environment", []string{`import module [import "boru:io" export "M" {e: (IO.env "BORU_TIER5")}]  M.e`}, 0, "'yes'\n", ""},
		{"a module in a file has the host's words", []string{`import "./testdata/hail.boru"  hail.twice "world"`}, 0, "'hello, hello, world'\n", ""},
		{"a data format", []string{`import "boru:parselang"  parse yaml "a: 1"`}, 0, "{a:1}\n", ""},
		{"a random number, seeded", []string{`import "boru:rand"  def r (Rand.with-seed 42)  r.int 0 100`}, 0, "75\n", ""},
		{"no program", nil, 2, "", "usage: tier5 program...\n"},
		{"a word the host has not", []string{`greetz "world"`}, 1, "", "error: [boru/undefined_word]: undefined word: greetz\n  --> 1:1\n  1 | greetz"},
		{"a write the policy refuses", []string{`import "boru:io"  IO.write (make Pathon "testdata/new.txt") "hi"`}, 1, "", "error: [boru/permission_denied]: write: permission denied: fileops.write (policy \"tier5\""},
		{"a module's body under the importer's policy", []string{`import module [import "boru:io" export "M" {w: (IO.write (make Pathon "testdata/new.txt") "hi")}]`}, 1, "", "error: [boru/permission_denied]: import module: write: permission denied: fileops.write (policy \"tier5\""},
		{"a module's file under the importer's policy", []string{`import "./testdata/scribble.boru"`}, 1, "", "error: [boru/permission_denied]: import: ./testdata/scribble.boru: write: permission denied: fileops.write (policy \"tier5\""},
		{"a module's file that is not there", []string{`import "./testdata/nosuch.boru"`}, 1, "", "error: [boru/runtime_error]: import: open "},
		{"a program the check refuses writes nothing", []string{`print "before"  nosuch 1`}, 1, "", "error: [boru/undefined_word]: undefined word: nosuch\n  --> 1:17\n"},
		{"no network", []string{`import "boru:net"  Net.fetch "http://127.0.0.1:9/"`}, 1, "", "error: [boru/capability_not_installed]: capability \"network\" is not installed (policy \"tier5\""},
		{"no processes", []string{`spawn [1]`}, 1, "", "error: [boru/capability_not_installed]: capability \"process\" is not installed (policy \"tier5\""},
		{"a source that does not parse", []string{`[1 2`}, 1, "", "error: [boru/unfinished_input]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := run(context.Background(), tc.args, strings.NewReader("a\nb\n"), &stdout, &stderr); got != tc.status {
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

// A profile that does not load ends the run before it starts.
func TestABadProfile(t *testing.T) {
	saved := profile
	t.Cleanup(func() { profile = saved })
	profile = `{ extends: "no-such-profile" }`
	var stdout, stderr bytes.Buffer
	if got := run(context.Background(), []string{`greet "world"`}, strings.NewReader(""), &stdout, &stderr); got != 1 {
		t.Errorf("status %d, want 1", got)
	}
	if got, want := stderr.String(), "error: policy: extends \"no-such-profile\""; !strings.HasPrefix(got, want) {
		t.Errorf("standard error %q, want it to start %q", got, want)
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
	os.Stdout, os.Args = f, []string{"tier5", `greet "world"`}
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
