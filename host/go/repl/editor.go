package repl

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Editor is where a loop reads its lines. The loop has one of its own,
// over Options.In; a terminal's line editor is another.
type Editor interface {
	// ReadLine shows prompt and returns the next line, without the line
	// break that ended it. It returns io.EOF when there are no more
	// lines, and ErrInterrupt for a line that was given up.
	ReadLine(prompt string) (string, error)
}

// ErrInterrupt is what an Editor returns for a line that was given up
// before it was entered (Ctrl-C at a terminal). The loop drops the line,
// and the program it went on with, and reads the next.
var ErrInterrupt = errors.New("interrupt")

// lines is the loop's own editor: lines from a reader, the prompt written
// before each.
type lines struct {
	in  *bufio.Reader
	out io.Writer
}

// newLines reads lines from in. A reader that is a *bufio.Reader already
// is read as it is, whatever its size, so a host whose programs read the
// input the lines come from gives the loop and the engine one such reader,
// and neither takes what the other is to have.
func newLines(in io.Reader, out io.Writer) *lines {
	buffered, is := in.(*bufio.Reader)
	if !is {
		buffered = bufio.NewReader(in)
	}
	return &lines{in: buffered, out: out}
}

func (r *lines) ReadLine(prompt string) (string, error) {
	if prompt != "" {
		fmt.Fprint(r.out, prompt)
	}
	line, err := r.in.ReadString('\n')
	// A last line with no line break is a line, and the reader says the
	// input has ended at the next read. A read that failed in any other
	// way is not: what arrived before it is part of a line, and is not
	// given out as one.
	if err != nil && (line == "" || !errors.Is(err, io.EOF)) {
		if prompt != "" {
			// The prompt is left with no line entered after it: what is
			// written next starts on a line of its own.
			fmt.Fprintln(r.out)
		}
		return "", err
	}
	// The line break is a line feed, or a carriage return and a line
	// feed. A carriage return anywhere else is the line's own: inside a
	// template string it is data.
	if text, ended := strings.CutSuffix(line, "\n"); ended {
		line = strings.TrimSuffix(text, "\r")
	}
	return line, nil
}
