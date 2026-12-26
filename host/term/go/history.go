//go:build unix || windows

package term

import (
	"io"
	"os"
	"strings"
	"unicode"
)

// historyLines is how many lines a history holds, in the editor and in
// its file.
const historyLines = 500

// historyBytes is how much of a history file is read: its end.
const historyBytes = 1 << 20

// historyFile is what the history needs of its file. An *os.File has it.
type historyFile interface {
	io.ReadSeeker
	io.Writer
	Truncate(size int64) error
}

// appended is a history file as an editor has it: open for appending, so
// that a line entered goes to the file's end whatever else has written to
// the file since. How one is cut is the platform's to say (truncate): a
// file that is added to is not, everywhere, one that may be cut through
// the same file.
type appended struct{ *os.File }

// Truncate cuts the file to size.
func (a appended) Truncate(size int64) error { return truncate(a.File, size) }

// openHistory opens the history file at path, making it if it is not
// there, and returns it with the lines an editor recalls from it
// (loadHistory). A file it makes is its owner's alone, where a file has a
// mode to say so: what is typed at a prompt can be a secret. One that is
// there already keeps the mode it has.
func openHistory(path string) (*os.File, []string, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return nil, nil, err
	}
	lines, err := loadHistory(appended{file})
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	return file, lines, nil
}

// loadHistory reads the end of the history in f, as much as historyBytes
// hold, and returns the lines an editor recalls: the last historyLines
// that can be recalled (recallable). A file that has more than twice the
// lines kept, or more bytes than are read, is cut to the lines returned,
// in place, so that a history does not grow without end and the file
// keeps its mode and its owner. A cut that fails part-way — the file
// emptied, and the lines not written back — leaves the file short of
// them, and is reported: the editor is not made, and what the file lost
// is a history.
func loadHistory(f historyFile) ([]string, error) {
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, err
	}
	from := max(0, size-historyBytes)
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, historyBytes))
	if err != nil {
		return nil, err
	}
	text := string(data)
	if from > 0 {
		// The read began inside a line: what comes before the first line
		// break is the end of one.
		_, text, _ = strings.Cut(text, "\n")
	}
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSuffix(line, "\r"); recallable(line) {
			lines = append(lines, line)
		}
	}
	lines = lines[max(0, len(lines)-historyLines):]
	if from == 0 && strings.Count(text, "\n") <= 2*historyLines {
		return lines, nil
	}
	if err := f.Truncate(0); err != nil {
		return nil, err
	}
	var kept strings.Builder
	for _, line := range lines {
		kept.WriteString(line)
		kept.WriteByte('\n')
	}
	// The file is open for appending: what is written goes to its end,
	// which is its start now.
	if _, err := io.WriteString(f, kept.String()); err != nil {
		return nil, err
	}
	return lines, nil
}

// recallable reports whether line is one a history keeps: it is not
// blank, and has no character a terminal would act on. A recalled line is
// drawn as it is, and a history file is a file anything can have written
// to.
func recallable(line string) bool {
	return strings.TrimSpace(line) != "" && !strings.ContainsFunc(line, unicode.IsControl)
}
