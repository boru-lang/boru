package repl

import (
	"bytes"
	"io"
	"strings"
	"sync/atomic"
	"testing"

	hostrepl "github.com/boru-lang/boru/host/go/repl"
)

// The continuation prompt: a line that ends inside a structure it opens —
// a list, a map, a group, a template string, a comment — waits for the
// next line instead of being refused (the parser's mark: NUR530,
// parser.IsUnfinished), and the program runs once the structure closes.

// scriptStep is one answer of a scriptedEditor: a line, or an error
// (EOF, Ctrl-C). before, when set, runs just before the answer is given.
type scriptStep struct {
	line   string
	err    error
	before func()
}

// scriptedEditor is a terminal's line editor that answers a fixed script,
// then answers EOF. It records the prompts it is shown where they change —
// the session starts at the main prompt — and, as an editor with a history
// and completion does, what the loop gave it to keep and to complete with.
type scriptedEditor struct {
	steps    []scriptStep
	prompts  []string
	shown    string
	entries  []string
	complete func(line string) (start int, candidates []string)
	closed   bool
}

func (s *scriptedEditor) ReadLine(prompt string) (string, error) {
	if s.shown == "" {
		s.shown = PROMPT
	}
	if prompt != s.shown {
		s.shown = prompt
		s.prompts = append(s.prompts, prompt)
	}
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

func (s *scriptedEditor) Record(entry string) { s.entries = append(s.entries, entry) }

func (s *scriptedEditor) CompleteWith(complete func(line string) (start int, candidates []string)) {
	s.complete = complete
}

func (s *scriptedEditor) Close() error {
	s.closed = true
	return nil
}

// scripted has the session read with editor, as it reads with a terminal's
// line editor.
func scripted(t *testing.T, editor *scriptedEditor) {
	t.Helper()
	orig := newEditor
	t.Cleanup(func() { newEditor = orig })
	newEditor = func(io.Reader, io.Writer, string) (lineEditor, error) { return editor, nil }
}

// runScript runs the loop over a scripted editor, behind the pause gate
// when paused is non-nil, and answers its output and the prompts it was
// shown, where they changed.
func runScript(t *testing.T, paused *atomic.Bool, steps ...scriptStep) (string, []string) {
	t.Helper()
	editor := &scriptedEditor{steps: steps}
	scripted(t, editor)
	out := &bytes.Buffer{}
	run(t.Context(), strings.NewReader(""), out, Options{}, paused)
	if !editor.closed {
		t.Error("the session ended and did not close its editor")
	}
	return out.String(), editor.prompts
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
	Start(strings.NewReader(in), out, Options{})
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
// session. At the main prompt it gives up the line being typed, and the
// session goes on: Ctrl-D, or `exit`, is what leaves. (Before the REPL
// moved to the host layers Ctrl-C at the main prompt ended the session.)
func TestReplInterruptAtTheContinuationPrompt(t *testing.T) {
	out, prompts := runScript(t, nil,
		scriptStep{line: "[1"}, scriptStep{err: hostrepl.ErrInterrupt}, scriptStep{line: "5"})
	if strings.Join(prompts, "|") != CONTINUE_PROMPT+"|"+PROMPT {
		t.Errorf("prompts %q, want the continuation prompt then the main one", prompts)
	}
	if out != "5\n" {
		t.Errorf("output %q, want only the next line's 5", out)
	}

	out, prompts = runScript(t, nil, scriptStep{err: hostrepl.ErrInterrupt}, scriptStep{line: "5"})
	if out != "5\n" || len(prompts) != 0 {
		t.Errorf("Ctrl-C at the main prompt: output %q, prompts %q; want the session to go on to the next line's 5", out, prompts)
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

// What is entered is given to the editor's history as the loop takes it:
// a program whole, however many lines it was entered on, and a
// meta-command; a line that failed with the rest, and an empty line not at
// all.
func TestReplRecordsWhatWasEntered(t *testing.T) {
	editor := &scriptedEditor{steps: []scriptStep{
		{line: "def zapple 5"}, {line: ""}, {line: "[1"}, {line: "2]"}, {line: "/stack"}, {line: "nope"},
	}}
	scripted(t, editor)
	run(t.Context(), strings.NewReader(""), io.Discard, Options{}, nil)
	want := []string{"def zapple 5", "[1\n2]", "/stack", "nope"}
	if strings.Join(editor.entries, "|") != strings.Join(want, "|") {
		t.Errorf("the history was given %q, want %q", editor.entries, want)
	}
}

// The editor is given what to complete with: the meta-commands, on a line
// that begins with a slash, and the names a program has — the language's
// and what the session's lines defined — for the word a line ends in.
func TestReplCompletesNamesAndCommands(t *testing.T) {
	editor := &scriptedEditor{}
	completions := func(line string) (int, string) {
		start, candidates := editor.complete(line)
		return start, strings.Join(candidates, " ")
	}
	editor.steps = []scriptStep{
		{line: "def zapple 5"},
		{line: "", before: func() {
			for _, tc := range []struct {
				line  string
				start int
				want  string
			}{
				{"zap", 0, "zapple"},
				{"1 add zap", 6, "zapple"},
				{"/st", 0, "/stack"},
				{"/", 0, "/describe /help /quit /stack"},
				{"nosuchprefix", 0, ""},
			} {
				if start, got := completions(tc.line); start != tc.start || got != tc.want {
					t.Errorf("completing %q gives %q from %d, want %q from %d", tc.line, got, start, tc.want, tc.start)
				}
			}
		}},
	}
	scripted(t, editor)
	run(t.Context(), strings.NewReader(""), io.Discard, Options{}, nil)
	if editor.complete == nil {
		t.Fatal("the editor was given nothing to complete with")
	}
}

// A read that fails is reported, and ends the session: the lines after it
// are not read. (Before the REPL moved to the host layers a failed read
// ended the session without a word, as the end of the input does.)
func TestReplAFailedReadEndsTheSession(t *testing.T) {
	out, _ := runScript(t, nil,
		scriptStep{line: "1 add 2"}, scriptStep{err: io.ErrUnexpectedEOF}, scriptStep{line: "7"})
	if want := "3\n  error: reading a line: unexpected EOF\n"; out != want {
		t.Errorf("output %q, want %q", out, want)
	}
}

// While the session is paused an empty line at the prompt is passed over
// as it always is, and nothing is said of it; any other line is dropped
// with the notice, an empty one that goes on with an open program too.
func TestReplPausedEmptyLineSaysNothing(t *testing.T) {
	paused := &atomic.Bool{}
	paused.Store(true)
	out, _ := runScript(t, paused, scriptStep{line: ""}, scriptStep{line: "1 add 2"}, scriptStep{line: ""})
	if want := "  (paused — input ignored)\n"; out != want {
		t.Errorf("output %q, want one notice, for the line that was dropped", out)
	}

	paused.Store(false)
	out, _ = runScript(t, paused,
		scriptStep{line: "[1"}, scriptStep{line: "", before: func() { paused.Store(true) }},
		scriptStep{line: "5", before: func() { paused.Store(false) }})
	if want := "  (paused — input ignored)\n5\n"; out != want {
		t.Errorf("output %q, want the open program dropped with a notice and the next line run", out)
	}
}
