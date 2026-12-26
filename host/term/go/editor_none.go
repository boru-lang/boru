//go:build !unix && !windows

package term

import (
	"io"
	"os"
)

// Editor is a line editor at a terminal. This platform has no terminal,
// and New makes no editor: the type is here so that a host's code builds
// for every platform the host does.
type Editor struct{}

// New fails with ErrNotTerminal: this platform has no terminal.
func New(Options) (*Editor, error) { return nil, ErrNotTerminal }

// ReadLine returns io.EOF.
func (*Editor) ReadLine(string) (string, error) { return "", io.EOF }

// Record keeps nothing.
func (*Editor) Record(string) {}

// CompleteWith does nothing.
func (*Editor) CompleteWith(func(line string) (start int, candidates []string)) {}

// Close does nothing.
func (*Editor) Close() error { return nil }

// isTerminal reports that file is no terminal: the platform has none.
func isTerminal(*os.File) bool { return false }

// showsColor reports that file shows no colour.
func showsColor(*os.File) bool { return false }
