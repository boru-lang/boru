package repl

import (
	"bytes"
	"strings"
	"testing"
)

// `IO.exit N` from a REPL line ends the SESSION — the interactive analogue
// of a program terminating, and the same thing the bare `exit` word does.
// The code is reported rather than silently swallowed: a session's status
// is not any one line's, but an interactive `IO.exit 3` must still be
// distinguishable from `IO.exit 0`.
func TestReplExitEndsTheSession(t *testing.T) {
	in := strings.NewReader("import \"boru:io\"\nIO.exit 3\n1 add 2\n")
	out := &bytes.Buffer{}
	Start(in, out, Options{})
	if !strings.Contains(out.String(), "exit 3") {
		t.Errorf("the exit was not reported: %q", out.String())
	}
	if strings.Contains(out.String(), "3\n3") || strings.Contains(out.String(), "  3\n") {
		t.Errorf("the session continued past the exit: %q", out.String())
	}
}

// An out-of-range code is an ordinary error: the session survives it and
// the next line still runs.
func TestReplExitRangeRefusedKeepsSession(t *testing.T) {
	in := strings.NewReader("import \"boru:io\"\nIO.exit 200\n1 add 2\n")
	out := &bytes.Buffer{}
	Start(in, out, Options{})
	if !strings.Contains(out.String(), "0..125") {
		t.Errorf("the range refusal was not reported: %q", out.String())
	}
	if !strings.Contains(out.String(), "3") {
		t.Errorf("the session did not survive the refusal: %q", out.String())
	}
}

// A raise inside the group a word waits for ends the line with the
// callee's frame torn down: the next line reads the session's own binding,
// not the one the callee's body made before it raised (NUR554 — the next
// line read 9). And the line is a transaction of its session
// (host.Session): a def the line made itself before the raise goes with
// it, so the next line reads what the name held before the line. (Before
// the REPL moved to the host layers a failed line's own definitions
// stayed, and the second case read 5.)
func TestReplGroupRaiseLeavesNoCalleeBindings(t *testing.T) {
	for _, tc := range []struct {
		name, line, want string
	}{
		{"the callee's def goes", "size (g)", "0"},
		{"the line's own def goes with the line", "def t 5 size (g)", "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := strings.NewReader("def t 0 def g fn [[] [Integer] [def t 9 raise 'x']]\n" + tc.line + "\nt\n")
			out := &bytes.Buffer{}
			Start(in, out, Options{})
			got := out.String()
			if !strings.Contains(got, "user_error") {
				t.Fatalf("the raise was not reported: %q", got)
			}
			if last := lastValueLine(got); last != tc.want {
				t.Errorf("the next line reads t as %q, want %s: %q", last, tc.want, got)
			}
		})
	}
}

// lastValueLine reads past what the line editor draws: the tail of a
// Windows session's output as the daily build recorded it (2026-12-08),
// where the session ends on a prompt, and the same session where the editor
// draws nothing. Output the editor alone drew holds no value.
func TestLastValueLineSkipsTheEditorsDrawing(t *testing.T) {
	windows := ">> t\r\b\r\b\r\b\r\b\x1b[J>> t\n0\n\r\b\r\b\r\b\x1b[J>> \r\b\r\b\r\b\x1b[J"
	for name, c := range map[string]struct{ out, want string }{
		"windows":      {windows, "0"},
		"no editor":    {"  error: [boru/user_error]: x\n0\n", "0"},
		"only drawing": {"\r\b\r\b\r\b\x1b[J>> \r\b\r\b\r\b\x1b[J", ""},
		"nothing":      {"", ""},
	} {
		if got := lastValueLine(c.out); got != c.want {
			t.Errorf("%s: lastValueLine = %q, want %q", name, got, c.want)
		}
	}
}

// lastValueLine is the last line of a session's output that the line editor
// did not draw. Where the input is no terminal the editor draws nothing on
// Linux and macOS; on Windows it echoes its prompt and each key typed, with
// escape sequences, around the values the session prints, and the output
// ends on a prompt.
func lastValueLine(out string) string {
	lines := strings.Split(out, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" && !strings.Contains(l, "\x1b[") {
			return l
		}
	}
	return ""
}
