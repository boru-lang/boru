//go:build unix || windows

package term

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// These tests are for every platform an editor is for, and the daily
// build runs them on macOS and on Windows as well (ci-steps.sh,
// full-suite). On Windows a file that is open for appending is not cut
// as it is elsewhere (truncate), and these are the tests that cut one.

// keepsModes is whether the platform keeps the mode a file is given.
// Windows keeps no more of one than whether the file may be written.
const keepsModes = runtime.GOOS != "windows"

// kept writes text to a history file with the mode 0640, and opens it as
// the editor does.
func kept(t *testing.T, text string) (appended, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "history")
	if err := os.WriteFile(path, []byte(text), 0o640); err != nil {
		t.Fatal(err)
	}
	// The mode a file is made with is less what the process's mask takes
	// away; the mode it is given afterwards is the mode it has.
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	return appended{file}, path
}

// numbered is n lines, "line 0" to "line n-1", each ended.
func numbered(n int) (text string, lines []string) {
	for i := range n {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	return strings.Join(lines, "\n") + "\n", lines
}

// A history holds its last historyLines lines. Its file may hold twice
// that before it is cut, so that it is not written out again each time
// an editor starts; cut, it is the same file, with the mode it had.
func TestAHistoryFileIsCutToItsEnd(t *testing.T) {
	text, lines := numbered(2 * historyLines)
	file, path := kept(t, text)
	got, err := loadHistory(file)
	if err != nil || !slices.Equal(got, lines[historyLines:]) {
		t.Errorf("the lines of a file with twice the lines kept: %d of them, from %q (%v)", len(got), slices.Min(got), err)
	}
	if after, _ := os.ReadFile(path); string(after) != text {
		t.Error("a file with twice the lines kept was written to")
	}

	text, lines = numbered(2*historyLines + 1)
	file, path = kept(t, text)
	before, _ := os.Stat(path)
	got, err = loadHistory(file)
	if err != nil || !slices.Equal(got, lines[historyLines+1:]) {
		t.Errorf("the lines of a file with more: %d of them (%v)", len(got), err)
	}
	if after, _ := os.ReadFile(path); string(after) != strings.Join(lines[historyLines+1:], "\n")+"\n" {
		t.Errorf("a file with more than twice the lines kept holds %d bytes, not the lines kept", len(after))
	}
	after, _ := os.Stat(path)
	if !os.SameFile(before, after) || (keepsModes && after.Mode().Perm() != 0o640) {
		t.Errorf("the file that was cut is another file, or its mode is %v", after.Mode().Perm())
	}
	// What is entered next goes after the lines kept.
	if _, err := io.WriteString(file, "next\n"); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(path); !strings.HasSuffix(string(after), fmt.Sprintf("line %d\nnext\n", 2*historyLines)) {
		t.Error("a line written after the cut is not at the file's end")
	}
}

// Only the end of a history file is read, however long the file is, and
// a file longer than what is read is cut. The read begins inside a line,
// and what there is of that line is not one.
func TestAHistoryFilePastWhatIsRead(t *testing.T) {
	long := func(letter string) string { return strings.Repeat(letter, historyBytes*6/10) }
	file, path := kept(t, long("a")+"\n"+long("b")+"\n"+long("c")+"\n")
	got, err := loadHistory(file)
	if err != nil || len(got) != 1 || got[0] != long("c") {
		t.Errorf("the lines read: %d of them (%v), want the one line that was read whole", len(got), err)
	}
	if after, _ := os.ReadFile(path); string(after) != long("c")+"\n" {
		t.Errorf("the file holds %d bytes, want the line kept", len(after))
	}

	// One line, longer than what is read: nothing of it is a line.
	file, path = kept(t, long("a")+long("b")+"\n")
	got, err = loadHistory(file)
	if err != nil || len(got) != 0 {
		t.Errorf("the lines read: %d of them (%v), want none", len(got), err)
	}
	if after, _ := os.ReadFile(path); len(after) != 0 {
		t.Errorf("the file holds %d bytes, want none", len(after))
	}
}

// A history file as an editor opens it: made where there is none, for its
// owner alone; read back when it is opened again; and, grown past twice
// the lines kept, cut as it is opened, with what is entered next at its
// end.
func TestAHistoryFileAsAnEditorOpensIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history")
	file, lines, err := openHistory(path)
	if err != nil || len(lines) != 0 {
		t.Fatalf("a history file that was not there: %d lines, %v", len(lines), err)
	}
	if info, err := os.Stat(path); err != nil {
		t.Errorf("the file was not made: %v", err)
	} else if keepsModes && info.Mode().Perm()&0o077 != 0 {
		t.Errorf("the file made has the mode %v, want nothing for its group or for the rest", info.Mode().Perm())
	}
	text, entered := numbered(2*historyLines + 1)
	if _, err := io.WriteString(file, text); err != nil {
		t.Error(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	file, lines, err = openHistory(path)
	if err != nil {
		t.Fatalf("the file, opened again: %v", err)
	}
	t.Cleanup(func() { file.Close() })
	if !slices.Equal(lines, entered[historyLines+1:]) {
		t.Errorf("the file, opened again: %d lines, want the last %d", len(lines), historyLines)
	}
	if _, err := io.WriteString(file, "next\n"); err != nil {
		t.Error(err)
	}
	want := strings.Join(entered[historyLines+1:], "\n") + "\nnext\n"
	if after, err := os.ReadFile(path); err != nil || string(after) != want {
		t.Errorf("the file holds %d bytes (%v), want the %d of the lines kept and the line entered next", len(after), err, len(want))
	}
}

// failing is a history file that fails at one step.
type failing struct {
	file appended
	at   string
}

var errFails = errors.New("the file fails")

func (f failing) Seek(offset int64, whence int) (int64, error) {
	if (f.at == "seek to the end" && whence == io.SeekEnd) || (f.at == "seek back" && whence == io.SeekStart) {
		return 0, errFails
	}
	return f.file.Seek(offset, whence)
}

func (f failing) Read(p []byte) (int, error) {
	if f.at == "read" {
		return 0, errFails
	}
	return f.file.Read(p)
}

func (f failing) Truncate(size int64) error {
	if f.at == "truncate" {
		return errFails
	}
	return f.file.Truncate(size)
}

func (f failing) Write(p []byte) (int, error) {
	if f.at == "write" {
		return 0, errFails
	}
	return f.file.Write(p)
}

// A history file that fails at any step is an error, not a history with
// lines missing.
func TestAHistoryFileThatFails(t *testing.T) {
	text, _ := numbered(2*historyLines + 1)
	for _, at := range []string{"seek to the end", "seek back", "read", "truncate", "write"} {
		file, _ := kept(t, text)
		if got, err := loadHistory(failing{file, at}); !errors.Is(err, errFails) || got != nil {
			t.Errorf("a file that fails at %q: %d lines, %v", at, len(got), err)
		}
	}
	// The file itself, with nothing failing, is read.
	file, _ := kept(t, text)
	if got, err := loadHistory(failing{file, ""}); err != nil || len(got) != historyLines {
		t.Errorf("a file that does not fail: %d lines, %v", len(got), err)
	}
}
