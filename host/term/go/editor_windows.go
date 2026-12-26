//go:build windows

package term

import (
	"io"
	"os"
	"syscall"

	"github.com/chzyer/readline"
)

// virtualTerminalProcessing is the console mode in which a console acts
// on the sequences colour is written with
// (ENABLE_VIRTUAL_TERMINAL_PROCESSING).
const virtualTerminalProcessing = 0x0004

// showsColor reports whether file is a console that acts on the sequences
// colour is written with. One that does not would show them as text.
func showsColor(file *os.File) bool {
	shows := false
	_ = descriptor(file, func(fd int) {
		var mode uint32
		err := syscall.GetConsoleMode(syscall.Handle(fd), &mode)
		shows = err == nil && mode&virtualTerminalProcessing != 0
	})
	return shows
}

// truncate cuts file to size, by its name. The file is the history's,
// open for appending, and on Windows a file opened so may add to the file
// and not write in its place: the handle has no right to, and cutting a
// file is writing in its place. So it is cut through a handle opened for
// that, which the two share, as every file Go opens is shared.
func truncate(file *os.File, size int64) error { return os.Truncate(file.Name(), size) }

// atTerminal reports whether an editor can be made to read in and draw on
// out. On Windows readline edits at the process's console alone: it reads
// the key events of the process's input, and draws through the process's
// output. So those have to be a console, and in and out have to be it: in
// a console, and out, where it is a file, one too. An editor asked to
// read a file is refused here as it is on the other platforms, and does
// not read the console in the file's place.
func atTerminal(in *os.File, out io.Writer) bool {
	file, isFile := out.(*os.File)
	console := readline.IsTerminal(int(syscall.Stdin)) && readline.IsTerminal(int(syscall.Stdout))
	return console && isTerminal(in) && (!isFile || isTerminal(file))
}

// terminalAt is the process's console (atTerminal). readline reads its key
// events itself, as the sequences a terminal sends for them, and draws
// through a writer that carries out what a console would not.
func terminalAt(*os.File, io.Writer) terminal {
	return terminal{
		keys:   readline.Stdin,
		screen: readline.Stdout,
		with: func(do func(fd int)) error {
			do(readline.GetStdin())
			return nil
		},
		width: readline.GetScreenWidth,
	}
}
