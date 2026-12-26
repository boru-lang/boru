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

// Recorder is an Editor that keeps a history. The loop gives it each
// program it has read whole, before it runs it, and each command: the
// lines as they were entered, with a line feed between the lines of a
// program that took several. What was never entered whole is not given: a
// blank line, a program that was given up (ErrInterrupt), and one the
// lines ran out in.
type Recorder interface {
	Record(entry string)
}

// Completer is an Editor that completes what is being typed. The loop
// gives it, as the loop is made, what to ask for the candidates:
// Loop.Complete.
type Completer interface {
	CompleteWith(complete func(line string) (start int, candidates []string))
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

// Lines is the editor a loop reads with when it is given none: the lines
// of in as they come, each prompt written to out before its line is read.
// It is for a host with a rule of its own for a line — one that ends the
// lines at a word, or drops what arrives while it is busy — which puts an
// editor of its own in front of this one, and gives the loop that.
//
// A reader that is a *bufio.Reader already is read as it is, whatever its
// size, so a host whose programs read the input the lines come from gives
// the loop and the engine one such reader, and neither takes what the
// other is to have. With no reader there are no lines, and with no writer
// the prompts are dropped.
func Lines(in io.Reader, out io.Writer) Editor {
	if in == nil {
		in = strings.NewReader("")
	}
	if out == nil {
		out = io.Discard
	}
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
