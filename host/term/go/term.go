package term

import (
	"errors"
	"io"
	"os"
	"os/signal"
	"sync"
)

// ErrNotTerminal is the error New fails with when there is no terminal to
// edit a line at: the input is a pipe or a file, or the output is a file,
// or the platform has no terminal. It is no failure of the host's: the
// lines are then read as they come (package repl).
var ErrNotTerminal = errors.New("term: the input is not a terminal")

// Options say which terminal an editor is at, and where it keeps what was
// entered.
type Options struct {
	// In is the terminal the lines are typed at. Without one it is the
	// process's input, os.Stdin. On Windows the editor reads the
	// process's console, so that is what In is to be.
	In *os.File
	// Out is where the editor draws the line being typed: the same
	// terminal, or what writes to it. Without one it is os.Stdout. An
	// Out that is a file and no terminal is no place to edit a line at.
	Out io.Writer
	// History names the file the editor keeps what was entered in, and
	// reads when it is made. Without one the history lasts as long as
	// the editor does.
	History string
}

// IsTerminal reports whether stream is a terminal: a file that is open on
// one. It is for what a host decides by a stream of its own — whether to
// write a table or lines, whether there is anyone to ask. Whether there is
// a terminal to edit a line at is New's to say.
func IsTerminal(stream any) bool {
	file, isFile := stream.(*os.File)
	return isFile && isTerminal(file)
}

// Color reports whether what is written to w is to be in colour: w is a
// terminal that shows colour, and the environment does not ask for none.
// It asks for none with NO_COLOR, set to anything but the empty string
// (https://no-color.org).
func Color(w io.Writer) bool {
	file, isFile := w.(*os.File)
	return isFile && os.Getenv("NO_COLOR") == "" && showsColor(file)
}

// Interrupts has an interrupt call cancel in place of ending the process,
// and returns what puts the process's own handling back. A host gives it
// its session's Cancel, so that Ctrl-C ends the line that is running and
// the prompt comes back:
//
//	defer term.Interrupts(func() { session.Cancel() })()
//
// The interrupt is the signal a terminal sends for Ctrl-C while a program
// runs. While a line is being typed there is no signal: the editor reads
// the key itself and gives the line up (repl.ErrInterrupt).
func Interrupts(cancel func()) (stop func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for {
			select {
			case <-signals:
				cancel()
			case <-done:
				return
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			signal.Stop(signals)
			close(done)
			<-finished
		})
	}
}
