//go:build unix

package term

import (
	"io"
	"os"

	"github.com/chzyer/readline"
)

// showsColor reports whether file is a terminal that shows colour, which
// on these platforms a terminal does.
func showsColor(file *os.File) bool { return isTerminal(file) }

// truncate cuts file to size, through the file itself.
func truncate(file *os.File, size int64) error { return file.Truncate(size) }

// atTerminal reports whether an editor can be made to read in and draw on
// out: in is a terminal, and out, where it is a file, is one too. An
// editor that drew to a file would have its user type unseen.
func atTerminal(in *os.File, out io.Writer) bool {
	file, isFile := out.(*os.File)
	return isTerminal(in) && (!isFile || isTerminal(file))
}

// terminalAt is the terminal in is open on, drawn on through out.
func terminalAt(in *os.File, out io.Writer) terminal {
	// The width is the screen's: out's where out is the terminal's file,
	// and in's where out is something that writes to it.
	screen, isFile := out.(*os.File)
	if !isFile {
		screen = in
	}
	return terminal{
		keys:   in,
		screen: out,
		with:   func(do func(fd int)) error { return descriptor(in, do) },
		width: func() int {
			wide := 0
			_ = descriptor(screen, func(fd int) { wide, _, _ = readline.GetSize(fd) })
			return wide
		},
	}
}
