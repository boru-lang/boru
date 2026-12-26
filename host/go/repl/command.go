package repl

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

// Command is a line the loop answers itself: `/name` and what follows it,
// at the prompt. A line that begins a comment — `//`, `/*` — is program
// text, and so is every line that goes on with an open structure.
type Command struct {
	// Name is what follows the slash: `stack` for `/stack`.
	Name string
	// Args is how the command's arguments are written, for /help: `[n]`.
	Args string
	// Help is the line /help shows for the command.
	Help string
	// Run answers the command. An error it returns is reported as a
	// line's is; ErrQuit ends the loop.
	Run func(c *Context) error
}

// Context is what a command runs with.
type Context struct {
	// Args is the text after the command's name, the space around it
	// taken off.
	Args string
	// Out is the loop's Out.
	Out io.Writer
	// Session is the session the loop evaluates on.
	Session *host.Session
	// Loop is the loop: its Commands, for a host's own /help.
	Loop *Loop
}

// ErrQuit is what a command returns to end the loop, which then returns 0.
var ErrQuit = errors.New("quit")

// Commands are the loop's commands, in the order of their names.
func (l *Loop) Commands() []Command {
	all := make([]Command, 0, len(l.commands))
	for _, c := range l.commands {
		all = append(all, c)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	return all
}

// isName reports whether name can follow the slash: one word of letters,
// digits, `-` and `_`.
func isName(name string) bool {
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' {
			return false
		}
	}
	return name != ""
}

// command reads line as a command: the name after the slash, and the rest.
// A line that starts a comment is not one.
func command(line string) (name, args string, is bool) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "/") || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "/*") {
		return "", "", false
	}
	name, args, _ = strings.Cut(line[1:], " ")
	if tab := strings.IndexByte(name, '\t'); tab >= 0 {
		name, args = name[:tab], name[tab+1:]+" "+args
	}
	return name, strings.TrimSpace(args), true
}

// run answers the command of that name.
func (l *Loop) run(name, args string) error {
	c, known := l.commands[name]
	if !known {
		return fmt.Errorf("no command /%s: /help lists them", name)
	}
	return c.Run(&Context{Args: args, Out: l.out, Session: l.s, Loop: l})
}

// builtins are the commands every loop has.
func builtins() []Command {
	return []Command{
		{Name: "help", Help: "the commands", Run: help},
		{Name: "quit", Help: "leave", Run: func(*Context) error { return ErrQuit }},
		{Name: "stack", Args: "[n]", Help: "the values the last line left, or the last n of them", Run: stack},
		{Name: "describe", Args: "[name]", Help: "the names a program has, or what one of them is", Run: describe},
	}
}

// help lists the commands.
func help(c *Context) error {
	commands := c.Loop.Commands()
	heads := make([]string, len(commands))
	width := 0
	for i, cmd := range commands {
		heads[i] = strings.TrimSpace("/" + cmd.Name + " " + cmd.Args)
		width = max(width, len(heads[i]))
	}
	for i, cmd := range commands {
		fmt.Fprintf(c.Out, "  %-*s  %s\n", width, heads[i], cmd.Help)
	}
	fmt.Fprintln(c.Out, "Any other line is a program. The end of the input leaves, as /quit does.")
	return nil
}

// stack shows the values the last line left, the first pushed first, each
// under its place; with a count, the last so many of them.
func stack(c *Context) error {
	values := c.Session.Stack()
	from := 0
	if c.Args != "" {
		n, err := strconv.Atoi(c.Args)
		if err != nil || n < 0 {
			return fmt.Errorf("/stack: %q is not a count", c.Args)
		}
		from = max(0, len(values)-n)
	}
	if len(values) == 0 {
		fmt.Fprintln(c.Out, "  (nothing)")
	}
	for i := from; i < len(values); i++ {
		fmt.Fprintf(c.Out, "  [%d] %s\n", i, values[i].String())
	}
	return nil
}

// describe shows what a name is: the value it holds as the kernel shows
// it — for a function, the calls it takes — and, where the function has
// them, the line that says what it does and its examples. With no name it
// lists the names a program has.
func describe(c *Context) error {
	e := c.Session.Engine()
	name, _, _ := strings.Cut(c.Args, " ")
	if name == "" {
		fmt.Fprintln(c.Out, wrap(c.Session.Complete(""), 78))
		return nil
	}
	v, ok := e.Lookup(name)
	if !ok {
		return fmt.Errorf("/describe: nothing is named %s", core.DiagText(name))
	}
	fmt.Fprintf(c.Out, "  %s\n", v.String())
	if fn, isFn := core.FnDefOf(v.Data()); isFn {
		if fn.Doc != "" {
			fmt.Fprintf(c.Out, "  %s\n", core.DiagText(fn.Doc))
		}
		for _, example := range fn.Examples {
			fmt.Fprintf(c.Out, "    %s\n", core.DiagText(example))
		}
	}
	return nil
}

// wrap lays words out in lines of at most width characters, each after
// two spaces; a word longer than a line has a line of its own.
func wrap(words []string, width int) string {
	var b strings.Builder
	col := 0
	for _, w := range words {
		switch {
		case col == 0:
			b.WriteString("  ")
			col = 2
		case col+1+len(w) > width:
			b.WriteString("\n  ")
			col = 2
		default:
			b.WriteByte(' ')
			col++
		}
		b.WriteString(w)
		col += len(w)
	}
	return b.String()
}
