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
	Start(in, out, "")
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
	Start(in, out, "")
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
// line read 9). And the unwind takes only the callee's: a def the line made
// itself before the raise stands.
func TestReplGroupRaiseLeavesNoCalleeBindings(t *testing.T) {
	for _, tc := range []struct {
		name, line, want string
	}{
		{"the callee's def goes", "size (g)", "0"},
		{"the line's own def stays", "def t 5 size (g)", "5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := strings.NewReader("def t 0 def g fn [[] [Integer] [def t 9 raise 'x']]\n" + tc.line + "\nt\n")
			out := &bytes.Buffer{}
			Start(in, out, "")
			got := out.String()
			if !strings.Contains(got, "user_error") {
				t.Fatalf("the raise was not reported: %q", got)
			}
			lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
			if last := strings.TrimSpace(lines[len(lines)-1]); last != tc.want {
				t.Errorf("the next line reads t as %q, want %s: %q", last, tc.want, got)
			}
		})
	}
}
