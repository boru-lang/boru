// Tests for what a line has at the prompt: the session's input, the
// process's environment, the session's policy, its error stream, and the
// engine the session is built on.

package repl

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boru-lang/boru/cmd/go/internal/termback"
	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/praxis/go/modules/tui"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// session runs the lines through a REPL started with o, and answers what
// it wrote.
func session(t *testing.T, o Options, lines ...string) string {
	t.Helper()
	out := &bytes.Buffer{}
	Start(strings.NewReader(strings.Join(lines, "\n")+"\n"), out, o)
	return out.String()
}

// profile is the built-in permissions profile of a name.
func profile(t *testing.T, name string) policy.Policy {
	t.Helper()
	pol, err := policy.LoadAuto(name)
	if err != nil {
		t.Fatal(err)
	}
	return pol
}

// A line that reads the input reads the session's: the line after it, as
// far as it reads, and the session goes on with the line after that. The
// loop and the engine read through one reader, so neither takes what the
// other is to have.
func TestReplLineReadsTheSessionsInput(t *testing.T) {
	got := session(t, Options{},
		`import "boru:io"`,
		`IO.read-line IO.stdin`,
		`read by the program`,
		`1 add 2`,
		`[(IO.read-line IO.stdin)`,
		`  'in the list']`,
		`this one too`,
		`IO.read IO.stdin`,
		`the rest`,
		`of the input`,
	)
	want := "'read by the program'\n3\n['this one too' 'in the list']\n'the rest\\nof the input\\n'\n"
	if got != want {
		t.Errorf("output %q, want %q", got, want)
	}
}

// A line has the process's environment, as a script `boru` runs has.
func TestReplLineSeesTheEnvironment(t *testing.T) {
	t.Setenv("BORU_REPL_TEST_NAME", "seen")
	got := session(t, Options{}, `import "boru:io"`, `IO.env "BORU_REPL_TEST_NAME"`, `IO.env "BORU_REPL_TEST_UNSET"`)
	if want := "'seen'\nNone\n"; got != want {
		t.Errorf("output %q, want %q", got, want)
	}
}

// The session's lines run under its policy, as a script's run does under
// `boru --perms`: with none a line reads a file and the environment; under
// a profile that grants neither the read is refused and the environment
// is empty; and under one that grants reading alone the write is refused.
func TestReplLinesRunUnderThePolicy(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("afile.txt", []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BORU_REPL_TEST_NAME", "seen")
	lines := []string{
		`import "boru:io"`,
		`IO.read (make Pathon "afile.txt")`,
		`IO.env "BORU_REPL_TEST_NAME"`,
		`IO.write (make Pathon "written.txt") "w"`,
	}
	written := func() bool {
		_, err := os.Stat("written.txt")
		return err == nil
	}

	got := session(t, Options{}, lines...)
	if want := "'hello\\n'\n'seen'\nwritten.txt\n"; got != want || !written() {
		t.Errorf("with no policy: output %q (file written: %v), want %q and the file", got, written(), want)
	}
	if err := os.Remove("written.txt"); err != nil {
		t.Fatal(err)
	}

	got = session(t, Options{Policy: profile(t, "sandbox")}, lines...)
	if strings.Count(got, "[boru/permission_denied]") != 2 || !strings.Contains(got, "\nNone\n") ||
		strings.Contains(got, "hello") || strings.Contains(got, "seen") || written() {
		t.Errorf("under the sandbox profile: output %q (file written: %v); want the read and the write refused and no environment", got, written())
	}

	got = session(t, Options{Policy: profile(t, "read-only")}, lines...)
	if !strings.HasPrefix(got, "'hello\\n'\n") || strings.Count(got, "[boru/permission_denied]") != 1 || written() {
		t.Errorf("under the read-only profile: output %q (file written: %v); want the read answered and the write refused", got, written())
	}
}

// What a line writes that is not output goes to the session's error
// stream, and so do the kernel's warnings; with none given that is the
// process's.
func TestReplErrorStream(t *testing.T) {
	var errs bytes.Buffer
	got := session(t, Options{Err: &errs}, `import "boru:io"`, `IO.write IO.stderr "to the error stream\n"`)
	if errs.String() != "to the error stream\n" || strings.Contains(got, "to the error stream") {
		t.Errorf("the error stream has %q and the output %q; want the text on the error stream alone", errs.String(), got)
	}

	errs.Reset()
	reg := sessionRegistry(t, Options{Err: &errs})
	if reg.Warn == nil {
		t.Fatal("the session's registry has no warning hook")
	}
	reg.Warn(reg, "the tape is nearly spent")
	if got, want := errs.String(), "boru: warning: the tape is nearly spent\n"; got != want {
		t.Errorf("a warning wrote %q, want %q", got, want)
	}

	if reg := sessionRegistry(t, Options{}); reg.ErrOutput != os.Stderr {
		t.Errorf("with no error stream given the registry's is %v, want the process's", reg.ErrOutput)
	}
}

// The session's registry has the terminal backend of boru:tui, and the
// SDK words read their models from the directory the session was started
// with.
func TestReplRegistryHasTheBackendAndTheModelDirectory(t *testing.T) {
	models := filepath.Join(t.TempDir(), "apis")
	reg := sessionRegistry(t, Options{RegistryPath: models})
	// A host's backend is registered once: a second registration is
	// refused, which is how the first is seen.
	if err := tui.RegisterHost(reg, termback.Spec()); err == nil {
		t.Error("the session's registry had no terminal backend for boru:tui")
	}
	manager, is := reg.Manager.(interface{ Options() map[string]any })
	if !is {
		t.Fatalf("the session's registry has no SDK manager: %T", reg.Manager)
	}
	if got := manager.Options()["registry"]; got != models {
		t.Errorf("the SDK words read their models from %v, want %v", got, models)
	}
}

// A line is a program of the whole language: a module of the language's
// is imported, and one written at the prompt.
func TestReplLineImportsModules(t *testing.T) {
	got := session(t, Options{},
		`import "boru:math-util"`,
		`MathUtil.sqrt 16`,
		`import module [export "M" {two: 2}]`,
		`M.two add 1`,
	)
	if want := "4.0\n3\n"; got != want {
		t.Errorf("output %q, want %q", got, want)
	}
}

// An error in the body of a function is drawn on the line that declared
// the function, where its position is, and not on the line that called it.
func TestReplErrorIsDrawnOnTheDeclaringLine(t *testing.T) {
	got := session(t, Options{}, `def f fn [[n:Integer] Integer [n div 0]]`, `f 3`)
	want := "  error: [boru/arith_error]: division by zero\n" +
		"  --> 1:34\n" +
		"  1 | def f fn [[n:Integer] Integer [n div 0]]\n" +
		"                                       ^^^ division by zero\n"
	if got != want {
		t.Errorf("output %q, want %q", got, want)
	}
}

// The report of a line the parser refuses is headed "parse error", and of
// a line that fails as it runs "error" — whether the failure is in the
// line, in a function an earlier line declared, or has no text to be
// drawn on at all.
func TestReplReportHeads(t *testing.T) {
	for line, want := range map[string]string{
		`1 add ]`:                    "  parse error: [boru/",
		`"never closed`:              "  parse error: [boru/unfinished_input]",
		`10 div 0`:                   "  error: [boru/arith_error]",
		`nosuchword`:                 "  error: [boru/undefined_word]",
		`import "boru:io" IO.exit 4`: "  exit 4\n",
	} {
		if got := session(t, Options{}, line); !strings.HasPrefix(got, want) {
			t.Errorf("the line %q was reported %q, want it to begin %q", line, got, want)
		}
	}
}

// An input that is a file and no terminal is read as it comes: its lines
// are the session's, no prompt is written, and nothing of it is kept in
// the history file.
func TestReplInputIsAFile(t *testing.T) {
	home := t.TempDir()
	orig := userHomeDir
	t.Cleanup(func() { userHomeDir = orig })
	userHomeDir = func() (string, error) { return home, nil }

	lines := filepath.Join(t.TempDir(), "lines.boru")
	if err := os.WriteFile(lines, []byte("1 add 2\n[1\n2]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(lines)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()

	out := &bytes.Buffer{}
	Start(in, out, Options{})
	if got, want := out.String(), "3\n[1 2]\n"; got != want {
		t.Errorf("output %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(home, ".boru_history")); !os.IsNotExist(err) {
		t.Errorf("a history file was made for an input that is no terminal (%v)", err)
	}
}

// A report is headed "parse error" for the parser's refusal of the text
// the error is drawn on, and for nothing else: not for an error that is
// not the language's, one with no text, or one drawn on a text that is a
// program.
func TestUnparsed(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"not the language's", errors.New("reading a line: unexpected EOF"), false},
		{"no text", &native.BoruError{Code: "boru/internal_error"}, false},
		{"a program", &native.BoruError{Code: "boru/arith_error", FullSource: "10 div 0"}, false},
		{"not a program", &native.BoruError{Code: "boru/parse_error", FullSource: "1 add ]"}, true},
	} {
		if got := unparsed(tc.err); got != tc.want {
			t.Errorf("%s: unparsed = %v, want %v", tc.name, got, tc.want)
		}
	}
}
