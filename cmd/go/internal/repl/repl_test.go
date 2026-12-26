package repl

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	host "github.com/boru-lang/boru/host/go"
)

func TestHistoryFile(t *testing.T) {
	path := historyFile()
	// Should return a non-empty path containing ".boru_history".
	if path == "" {
		t.Fatal("historyFile() returned empty string")
	}
	if !strings.Contains(path, ".boru_history") {
		t.Errorf("historyFile() = %q, want path containing .boru_history", path)
	}
}

func TestStartWithEOF(t *testing.T) {
	// Provide empty input to trigger immediate EOF.
	in := strings.NewReader("")
	out := &bytes.Buffer{}
	Start(in, out, Options{})
	// Should exit gracefully without panic.
}

func TestStartWithExpression(t *testing.T) {
	// Provide a simple expression followed by EOF.
	in := strings.NewReader("1 add 2\n")
	out := &bytes.Buffer{}
	Start(in, out, Options{})
	// The output should contain "3".
	if !strings.Contains(out.String(), "3") {
		t.Errorf("expected output to contain '3', got %q", out.String())
	}
}

func TestStartWithParseError(t *testing.T) {
	in := strings.NewReader("\"unterminated\n")
	out := &bytes.Buffer{}
	Start(in, out, Options{})
	if !strings.Contains(out.String(), "parse error") {
		t.Errorf("expected parse error in output, got %q", out.String())
	}
}

func TestStartWithEngineError(t *testing.T) {
	in := strings.NewReader("10 div 0\n")
	out := &bytes.Buffer{}
	Start(in, out, Options{})
	if !strings.Contains(out.String(), "error") {
		t.Errorf("expected error in output, got %q", out.String())
	}
}

func TestStartWithEmptyLine(t *testing.T) {
	// Empty line should be skipped (continue), then process next line.
	in := strings.NewReader("\n1 add 3\n")
	out := &bytes.Buffer{}
	Start(in, out, Options{})
	if !strings.Contains(out.String(), "4") {
		t.Errorf("expected output to contain '4', got %q", out.String())
	}
}

func TestStartMultipleResults(t *testing.T) {
	// Multiple values on the stack should be space-joined.
	in := strings.NewReader("1 2 3\n")
	out := &bytes.Buffer{}
	Start(in, out, Options{})
	output := out.String()
	if !strings.Contains(output, "1") || !strings.Contains(output, "2") || !strings.Contains(output, "3") {
		t.Errorf("expected output with 1 2 3, got %q", output)
	}
}

func TestIsExitWord(t *testing.T) {
	tests := []struct {
		line string
		want bool
	}{
		{"exit", true},
		{"quit", true},
		{"  exit  ", true},
		{"\tquit\n", true},
		{"exits", false},
		{"quitter", false},
		{"1 add 2", false},
		{"/exit", false},
		{"", false},
	}
	for _, tc := range tests {
		if got := isExitWord(tc.line); got != tc.want {
			t.Errorf("isExitWord(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

func TestStartExitWordShutsDown(t *testing.T) {
	// `exit` should stop the loop: the line after it must never run.
	in := strings.NewReader("exit\n1 add 2\n")
	out := &bytes.Buffer{}
	Start(in, out, Options{})
	if strings.Contains(out.String(), "3") {
		t.Errorf("expected exit to stop the loop before evaluating later input, got %q", out.String())
	}
}

func TestStartQuitWordShutsDown(t *testing.T) {
	// `quit` should stop the loop: the line after it must never run.
	in := strings.NewReader("quit\n4 add 5\n")
	out := &bytes.Buffer{}
	Start(in, out, Options{})
	if strings.Contains(out.String(), "9") {
		t.Errorf("expected quit to stop the loop before evaluating later input, got %q", out.String())
	}
}

func TestStartExitWordWithWhitespace(t *testing.T) {
	// Surrounding whitespace should still trigger shutdown.
	in := strings.NewReader("  exit  \n6 add 7\n")
	out := &bytes.Buffer{}
	Start(in, out, Options{})
	if strings.Contains(out.String(), "13") {
		t.Errorf("expected padded exit to stop the loop, got %q", out.String())
	}
}

// An editor that cannot keep its history file is asked again for one that
// keeps none: the session says so once, and goes on. (Before the REPL
// moved to the host layers its editor took a history file it could not
// open in silence, and an editor that could not be made at all ended the
// session with "readline error".)
func TestStartHistoryErrorKeepsTheSession(t *testing.T) {
	orig := newEditor
	defer func() { newEditor = orig }()
	var asked []string
	newEditor = func(_ io.Reader, _ io.Writer, history string) (lineEditor, error) {
		asked = append(asked, history)
		if history != "" {
			return nil, errors.New("the history file: permission denied")
		}
		return &scriptedEditor{steps: []scriptStep{{line: "1 add 2"}}}, nil
	}
	home := t.TempDir()
	origHome := userHomeDir
	defer func() { userHomeDir = origHome }()
	userHomeDir = func() (string, error) { return home, nil }

	out := &bytes.Buffer{}
	Start(strings.NewReader(""), out, Options{})
	if got, want := out.String(), "  history not kept: the history file: permission denied\n3\n"; got != want {
		t.Errorf("output %q, want %q", got, want)
	}
	if len(asked) != 2 || !strings.HasSuffix(asked[0], ".boru_history") || asked[1] != "" {
		t.Errorf("the editor was asked for with the histories %q, want the file and then none", asked)
	}
}

// An engine that cannot be built is reported, and no line is read.
func TestStartRegistryError(t *testing.T) {
	orig := hostNew
	defer func() { hostNew = orig }()
	hostNew = func(host.Options) (*host.Engine, error) {
		return nil, errors.New("registry init failed")
	}

	out := &bytes.Buffer{}
	Start(strings.NewReader("1 add 2\n"), out, Options{})
	if got, want := out.String(), "init error: registry init failed\n"; got != want {
		t.Errorf("output %q, want %q", got, want)
	}
}

func TestHistoryFileError(t *testing.T) {
	orig := userHomeDir
	defer func() { userHomeDir = orig }()
	userHomeDir = func() (string, error) {
		return "", errors.New("no home")
	}

	path := historyFile()
	if path != "" {
		t.Errorf("expected empty path, got %q", path)
	}
}
