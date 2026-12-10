package repl

import (
	"bytes"
	"io"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/chzyer/readline"
)

// The continuation prompt: a line that ends inside a structure it opens —
// a list, a map, a group, a template string, a comment — waits for the
// next line instead of being refused (the parser's mark: NUR530,
// parser.IsUnfinished), and the program runs once the structure closes.

// scriptStep is one answer of a scriptedReadliner: a line, or an error
// (EOF, Ctrl-C). before, when set, runs just before the answer is given.
type scriptStep struct {
	line   string
	err    error
	before func()
}

// scriptedReadliner is a readliner that answers a fixed script and records
// the prompts the loop sets on it, then answers EOF.
type scriptedReadliner struct {
	steps   []scriptStep
	prompts []string
}

func (s *scriptedReadliner) Readline() (string, error) {
	if len(s.steps) == 0 {
		return "", io.EOF
	}
	st := s.steps[0]
	s.steps = s.steps[1:]
	if st.before != nil {
		st.before()
	}
	return st.line, st.err
}

func (s *scriptedReadliner) SetPrompt(prompt string) { s.prompts = append(s.prompts, prompt) }

func (s *scriptedReadliner) Close() error { return nil }

// runScript runs the loop over a scripted readliner, behind the pause gate
// when paused is non-nil, and answers its output and the prompts it set.
func runScript(t *testing.T, paused *atomic.Bool, steps ...scriptStep) (string, []string) {
	t.Helper()
	orig := newReadline
	t.Cleanup(func() { newReadline = orig })
	rl := &scriptedReadliner{steps: steps}
	newReadline = func(*readline.Config) (readliner, error) { return rl, nil }
	out := &bytes.Buffer{}
	startWithPauseGate(strings.NewReader(""), out, "", paused)
	return out.String(), rl.prompts
}

// runLines runs the loop over the real line editor reading in, with the
// history kept out of the user's home.
func runLines(t *testing.T, in string) string {
	t.Helper()
	orig := userHomeDir
	t.Cleanup(func() { userHomeDir = orig })
	home := t.TempDir()
	userHomeDir = func() (string, error) { return home, nil }
	out := &bytes.Buffer{}
	Start(strings.NewReader(in), out, "")
	return out.String()
}

func TestReplContinuesAnOpenStructure(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
	}{
		{"list", "[1\n2]\n", "[1 2]"},
		{"list over three lines", "[1\n2\n3]\n", "[1 2 3]"},
		{"map", "{a:\n1}\n", "{a:1}"},
		{"group", "(1\nadd 2)\n", "3"},
		{"template string", "`a\nb`\n", `'a\nb'`},
		{"block comment", "1 /* c\nd */ add 2\n", "3"},
		{"block comment at the line's start", "/* c\nd */ 5\n", "5"},
		{"closed on its line", "[1 2]\n", "[1 2]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := runLines(t, tc.in)
			if strings.Contains(got, "error") {
				t.Fatalf("the program was refused: %q", got)
			}
			if last := lastValueLine(got); last != tc.want {
				t.Errorf("the program answered %q, want %q (output %q)", last, tc.want, got)
			}
		})
	}
}

// The prompt changes on the way into a continuation and on the way out,
// and only then.
func TestReplContinuationPrompt(t *testing.T) {
	out, prompts := runScript(t, nil,
		scriptStep{line: "[1"}, scriptStep{line: "2"}, scriptStep{line: "3]"}, scriptStep{line: "4"})
	if want := []string{CONTINUE_PROMPT, PROMPT}; strings.Join(prompts, "|") != strings.Join(want, "|") {
		t.Errorf("prompts %q, want %q", prompts, want)
	}
	if !strings.Contains(out, "[1 2 3]\n") || lastValueLine(out) != "4" {
		t.Errorf("output %q, want [1 2 3] then 4", out)
	}
}

// Ctrl-C at the continuation prompt drops the open program and keeps the
// session; at the main prompt it ends the session, as before.
func TestReplInterruptAtTheContinuationPrompt(t *testing.T) {
	out, prompts := runScript(t, nil,
		scriptStep{line: "[1"}, scriptStep{err: readline.ErrInterrupt}, scriptStep{line: "5"})
	if strings.Join(prompts, "|") != CONTINUE_PROMPT+"|"+PROMPT {
		t.Errorf("prompts %q, want the continuation prompt then the main one", prompts)
	}
	if out != "5\n" {
		t.Errorf("output %q, want only the next line's 5", out)
	}

	out, prompts = runScript(t, nil, scriptStep{err: readline.ErrInterrupt}, scriptStep{line: "5"})
	if out != "" || len(prompts) != 0 {
		t.Errorf("Ctrl-C at the main prompt: output %q, prompts %q; want the session ended", out, prompts)
	}
}

// The input ending inside an open structure reports which one, and where
// it opened.
func TestReplInputEndsInsideAnOpenStructure(t *testing.T) {
	got := runLines(t, "[1\n")
	for _, want := range []string{"parse error", "[boru/unfinished_input]", "this `[` is never closed", "--> 1:1"} {
		if !strings.Contains(got, want) {
			t.Errorf("output %q does not say %q", got, want)
		}
	}
}

// A continuation that cannot be part of the open program is refused at the
// line that breaks it, with the program's own positions, and the session
// goes on from a clean prompt.
func TestReplMalformedContinuation(t *testing.T) {
	got := runLines(t, "[1\n}\n2\n")
	for _, want := range []string{"parse error", "[boru/syntax_error]", "--> 2:1"} {
		if !strings.Contains(got, want) {
			t.Errorf("output %q does not say %q", got, want)
		}
	}
	if last := lastValueLine(got); last != "2" {
		t.Errorf("the next line answered %q, want 2 (output %q)", last, got)
	}
}

// At the continuation prompt a line is program text, whatever it says: an
// `exit` there is a word of the program, not the end of the session (the
// twin of TestStartExitWordShutsDown).
func TestReplExitInsideAnOpenStructureIsText(t *testing.T) {
	got := runLines(t, "`a\nexit\n`\n1 add 2\n")
	if !strings.Contains(got, `'a\nexit\n'`) {
		t.Errorf("the template did not keep the line: %q", got)
	}
	if last := lastValueLine(got); last != "3" {
		t.Errorf("the session ended at the `exit` line: %q", got)
	}
}

// A pause drops the open program with the line that arrives while paused.
func TestReplPauseDropsTheOpenProgram(t *testing.T) {
	var paused atomic.Bool
	out, prompts := runScript(t, &paused,
		scriptStep{line: "[1"},
		scriptStep{line: "2]", before: func() { paused.Store(true) }},
		scriptStep{line: "4", before: func() { paused.Store(false) }})
	if !strings.Contains(out, "(paused — input ignored)") || strings.Contains(out, "[1 2]") {
		t.Errorf("output %q, want the paused notice and no [1 2]", out)
	}
	if last := lastValueLine(out); last != "4" {
		t.Errorf("the line after the pause answered %q, want 4", last)
	}
	if strings.Join(prompts, "|") != CONTINUE_PROMPT+"|"+PROMPT {
		t.Errorf("prompts %q, want the continuation prompt then the main one", prompts)
	}
}

// A string in quotes cannot hold a line break, so a line that ends inside
// one is refused as it stands, and the next line runs on its own; a
// template string can, so it goes on.
func TestReplQuotedStringIsNotContinued(t *testing.T) {
	got := runLines(t, "'abc\n1 add 2\n")
	if !strings.Contains(got, "this string is never closed") {
		t.Errorf("the open string was not refused: %q", got)
	}
	if last := lastValueLine(got); last != "3" {
		t.Errorf("the next line answered %q, want 3 on its own", last)
	}

	got = runLines(t, "`abc\n1 add 2`\n")
	if last := lastValueLine(got); last != `'abc\n1 add 2'` {
		t.Errorf("the template answered %q, want it to hold both lines", last)
	}
}

func TestContinuable(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want bool
	}{
		{"[1", true},
		{"{a:", true},
		{"(1", true},
		{"`abc", true},
		{"/* c", true},
		{"'abc", false},
		{`"abc`, false},
	} {
		if got := continuable(tc.src); got != tc.want {
			t.Errorf("continuable(%q) = %v, want %v", tc.src, got, tc.want)
		}
	}
}
