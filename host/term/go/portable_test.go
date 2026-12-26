package term

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// What the package answers where there is no terminal, on every platform
// it builds for: this file has no build constraint, and the daily build
// runs it on macOS and on Windows. A file is no terminal and has no
// colour, open or closed; and no editor is made to read one or to draw on
// one, nor a history file for the editor that was not made.
func TestWithNoTerminal(t *testing.T) {
	dir := t.TempDir()
	stream, err := os.Create(filepath.Join(dir, "stream"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stream.Close() })
	closed, err := os.Create(filepath.Join(dir, "closed"))
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()

	t.Setenv("NO_COLOR", "")
	for name, file := range map[string]*os.File{"a file": stream, "a closed file": closed, "no file": nil} {
		if IsTerminal(file) {
			t.Errorf("%s is a terminal", name)
		}
		if Color(file) {
			t.Errorf("%s is to have colour", name)
		}
	}

	history := filepath.Join(dir, "history")
	for name, o := range map[string]Options{
		"to read a file":             {In: stream, Out: io.Discard, History: history},
		"to read and draw on a file": {In: stream, Out: stream, History: history},
		"to read a closed file":      {In: closed, Out: io.Discard, History: history},
	} {
		if ed, err := New(o); !errors.Is(err, ErrNotTerminal) || ed != nil {
			t.Errorf("an editor %s: New returned %v, %v, want ErrNotTerminal", name, ed, err)
		}
	}
	if _, err := os.Stat(history); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the history file of an editor that was not made: %v, want none", err)
	}
}
