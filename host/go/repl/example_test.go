package repl_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	basic "github.com/boru-lang/boru/basic/go"
	host "github.com/boru-lang/boru/host/go"
	"github.com/boru-lang/boru/host/go/repl"
	pure "github.com/boru-lang/boru/pure/go"
)

// A script, read a line at a time: a definition, a use of it, a list over
// two lines, and a command. A command-line tool gives the loop os.Stdin
// and ends with the status Run returns.
func Example() {
	eng, err := host.New(host.Options{Install: []host.Set{basic.Register, pure.Register}})
	if err != nil {
		fmt.Println(err)
		return
	}
	script := strings.Join([]string{
		`def twice fn [[n:Integer] [Integer] [n mul 2]]`,
		`twice 21`,
		`[1 2`,
		`   (twice 3)]`,
		`/stack`,
	}, "\n")
	loop, err := repl.New(eng.Session(host.SessionOptions{}), repl.Options{
		In:     strings.NewReader(script),
		Out:    os.Stdout,
		Script: true,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("status", loop.Run(context.Background()))
	// Output:
	// 42
	// [1 2 6]
	//   [0] [1 2 6]
	// status 0
}

// until is an editor with a rule of its own for a line: the lines end at
// a word. It reads with the editor it is in front of.
type until struct {
	repl.Editor
	word string
}

func (u until) ReadLine(prompt string) (string, error) {
	line, err := u.Editor.ReadLine(prompt)
	if err == nil && strings.TrimSpace(line) == u.word {
		return "", io.EOF
	}
	return line, err
}

// A host's own editor in front of the loop's reader: the session ends at
// the line `bye`, and what follows it is not read.
func ExampleLines() {
	eng, err := host.New(host.Options{Install: []host.Set{basic.Register, pure.Register}})
	if err != nil {
		fmt.Println(err)
		return
	}
	typed := strings.NewReader("1 add 2\nbye\n3 add 4\n")
	loop, err := repl.New(eng.Session(host.SessionOptions{}), repl.Options{
		Out:    os.Stdout,
		Editor: until{repl.Lines(typed, os.Stdout), "bye"},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("status", loop.Run(context.Background()))
	// Output:
	// > 3
	// > status 0
}

// At a prompt a line that fails is reported, and leaves nothing: the name
// it defined before it failed is not defined after. The host's own
// command is listed with the loop's.
func ExampleCommand() {
	eng, err := host.New(host.Options{Install: []host.Set{basic.Register, pure.Register}})
	if err != nil {
		fmt.Println(err)
		return
	}
	typed := strings.Join([]string{
		`def x 10 nosuch`,
		`/defined x`,
		`def x 10`,
		`/defined x`,
	}, "\n")
	loop, err := repl.New(eng.Session(host.SessionOptions{}), repl.Options{
		In:     strings.NewReader(typed),
		Out:    os.Stdout,
		Prompt: "calc> ",
		Report: func(w io.Writer, err error) { fmt.Fprintln(w, "that line failed") },
		Commands: []repl.Command{{
			Name: "defined", Args: "<name>", Help: "whether a name is defined",
			Run: func(c *repl.Context) error {
				_, defined := c.Session.Engine().Lookup(c.Args)
				fmt.Fprintln(c.Out, c.Args, "defined:", defined)
				return nil
			},
		}},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	loop.Run(context.Background())
	// Output:
	// calc> that line failed
	// calc> x defined: false
	// calc> calc> x defined: true
	// calc>
}
