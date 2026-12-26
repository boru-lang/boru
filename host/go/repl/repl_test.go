package repl_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
	"github.com/boru-lang/boru/host/go/repl"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// session is a session on an engine of the pure tier, with pure's modules
// to import and three words of the host's: `leave`, which asks to exit
// with a status; `fail`, which fails; and `ask`, which reads a line of the
// engine's input.
func session(t *testing.T, o host.Options) *host.Session {
	t.Helper()
	o.Install = append([]host.Set{basic.Register, pure.Register, pure.InstallMacro}, o.Install...)
	o.Modules = pure.NativeResolver(puremods.All()...)
	e, err := host.New(o)
	if err != nil {
		t.Fatal(err)
	}
	declare := func(name string, spec host.Spec, run func(*host.Call) error) {
		t.Helper()
		if err := e.Command(name, spec, run); err != nil {
			t.Fatal(err)
		}
	}
	declare("leave", host.Args(core.TInteger), func(c *host.Call) error {
		status, err := core.AsInteger(c.Arg(0))
		if err != nil {
			return err
		}
		return core.NewExitError(status, "", core.SrcPos{})
	})
	declare("fail", host.Args(), func(c *host.Call) error {
		if c.Modelled() {
			return nil
		}
		return errors.New("the host's word failed")
	})
	declare("ask", host.Args().Returns(core.TString), func(c *host.Call) error {
		if c.Modelled() {
			c.Return(core.NewString(""))
			return nil
		}
		in, shared := c.In().(*bufio.Reader)
		if !shared {
			return errors.New("ask: the engine's input is not the loop's reader")
		}
		answer, err := in.ReadString('\n')
		if err != nil {
			return err
		}
		c.Return(core.NewString(strings.TrimSuffix(answer, "\n")))
		return nil
	})
	return e.Session(host.SessionOptions{})
}

// run gives the loop the lines as its input, and returns what it wrote —
// results and errors together, unless o says where errors go — and its
// status.
func run(t *testing.T, s *host.Session, o repl.Options, lines ...string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	if o.In == nil && o.Editor == nil {
		o.In = strings.NewReader(strings.Join(lines, "\n") + "\n")
	}
	if o.Out == nil {
		o.Out = &out
	}
	l, err := repl.New(s, o)
	if err != nil {
		t.Fatal(err)
	}
	status := l.Run(context.Background())
	return out.String(), status
}

// script runs the lines as a script on a new session.
func script(t *testing.T, lines ...string) (string, int) {
	t.Helper()
	return run(t, session(t, host.Options{}), repl.Options{Script: true}, lines...)
}

func same(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("the loop wrote:\n%s\nwant:\n%s", got, want)
	}
}

// At a prompt the loop shows what each line leaves, keeps what a line
// defines for the next, and reads on while a structure is open.
func TestTheLoopAtAPrompt(t *testing.T) {
	out, status := run(t, session(t, host.Options{}), repl.Options{},
		`1 add 2`,
		`def x 10`,
		``,
		`x mul 2 'a'`,
		`[1 2`,
		`  3]`,
		`def f fn [[n:Integer] [Integer] [`,
		`  n mul 2`,
		`]]`,
		`f 21`,
	)
	same(t, out, "> 3\n> > > 20 'a'\n> . [1 2 3]\n> . . > 42\n> \n")
	if status != 0 {
		t.Errorf("status %d, want 0 when the lines run out", status)
	}
}

// A script shows the same, with no prompt.
func TestAScriptShowsWhatItsLinesLeave(t *testing.T) {
	out, status := script(t, `1 add 2`, `def x 10`, `[x`, `x]`, `// a note`, `/* a note`, `over two lines */ 7`)
	same(t, out, "3\n[10 10]\n7\n")
	if status != 0 {
		t.Errorf("status %d, want 0", status)
	}
}

// At a prompt an error is reported and the loop reads on; the line that
// failed has left nothing.
func TestAnErrorAtAPromptIsReported(t *testing.T) {
	var errs bytes.Buffer
	out, status := run(t, session(t, host.Options{}), repl.Options{Err: &errs},
		`def y 5 fail`,
		`y`,
		`1 add 2`,
	)
	same(t, out, "> > > 3\n> \n")
	if status != 0 {
		t.Errorf("status %d, want 0: at a prompt an error does not end the loop", status)
	}
	for _, want := range []string{"error: [boru/host_error]", "the host's word failed", "undefined word: y"} {
		if !strings.Contains(errs.String(), want) {
			t.Errorf("the errors are to hold %q; they are:\n%s", want, errs.String())
		}
	}
}

// A script ends at its first error, with status 1.
func TestAScriptEndsAtItsFirstError(t *testing.T) {
	out, status := script(t, `1 add 2`, `nosuch`, `3 add 4`)
	if status != 1 {
		t.Errorf("status %d, want 1", status)
	}
	if !strings.HasPrefix(out, "3\nerror: [boru/undefined_word]") || strings.Contains(out, "\n7\n") {
		t.Errorf("the script is to stop at its error; it wrote:\n%s", out)
	}
}

// When the lines run out inside a structure they opened, the loop says
// which. A script's status is then 1.
func TestTheLinesRunOutInsideAStructure(t *testing.T) {
	for _, tc := range []struct {
		script bool
		status int
	}{{false, 0}, {true, 1}} {
		out, status := run(t, session(t, host.Options{}), repl.Options{Script: tc.script}, `1`, `[2 3`, `4`)
		if status != tc.status {
			t.Errorf("script=%v: status %d, want %d", tc.script, status, tc.status)
		}
		if !strings.Contains(out, "unfinished_input") || !strings.Contains(out, "[2 3") {
			t.Errorf("script=%v: the loop is to report the list left open; it wrote:\n%s", tc.script, out)
		}
	}
}

// A program's request to exit ends the loop with the status it asked for,
// and the loop passes the request to Report as it does an error.
func TestARequestToExitEndsTheLoop(t *testing.T) {
	for _, isScript := range []bool{false, true} {
		var reported []error
		out, status := run(t, session(t, host.Options{}), repl.Options{
			Script: isScript,
			Report: func(w io.Writer, err error) {
				reported = append(reported, err)
				fmt.Fprintln(w, "reported")
			},
		}, `1`, `leave 3`, `2`)
		if status != 3 {
			t.Errorf("script=%v: status %d, want the 3 the program asked for", isScript, status)
		}
		if strings.Contains(out, "2\n") || !strings.Contains(out, "reported\n") {
			t.Errorf("script=%v: the loop is to end at the request; it wrote %q", isScript, out)
		}
		if len(reported) != 1 || host.ExitCode(reported[0]) != 3 {
			t.Errorf("script=%v: Report was given %v, want the request alone", isScript, reported)
		}
	}
	// The loop's own Report writes nothing for it.
	out, status := script(t, `leave 0`, `1`)
	if out != "" || status != 0 {
		t.Errorf("a request to exit with 0 wrote %q and gave status %d", out, status)
	}
}

// The loop's commands.
func TestHelp(t *testing.T) {
	out, _ := script(t, `/help`)
	same(t, out, strings.Join([]string{
		"  /describe [name]  the names a program has, or what one of them is",
		"  /help             the commands",
		"  /quit             leave",
		"  /stack [n]        the values the last line left, or the last n of them",
		"Any other line is a program. The end of the input leaves, as /quit does.",
		"",
	}, "\n"))
}

func TestQuit(t *testing.T) {
	for _, isScript := range []bool{false, true} {
		out, status := run(t, session(t, host.Options{}), repl.Options{Script: isScript}, `1`, `  /quit  `, `2`)
		if status != 0 || strings.Contains(out, "2") {
			t.Errorf("script=%v: /quit is to end the loop with 0; status %d, wrote %q", isScript, status, out)
		}
	}
}

func TestStack(t *testing.T) {
	out, status := run(t, session(t, host.Options{}), repl.Options{},
		`/stack`,
		`1 'two' [3]`,
		`/stack`,
		`/stack 2`,
		`/stack 0`,
		`/stack 99`,
		`/stack x`,
		`/stack -1`,
	)
	same(t, out, strings.Join([]string{
		">   (nothing)",
		"> 1 'two' [3]",
		">   [0] 1", "  [1] 'two'", "  [2] [3]",
		">   [1] 'two'", "  [2] [3]",
		"> >   [0] 1", "  [1] 'two'", "  [2] [3]",
		`> error: /stack: "x" is not a count`,
		`> error: /stack: "-1" is not a count`,
		"> \n",
	}, "\n"))
	if status != 0 {
		t.Errorf("status %d", status)
	}
}

func TestDescribe(t *testing.T) {
	out, _ := run(t, session(t, host.Options{}), repl.Options{},
		`def n 5 def T (refine Integer) import "boru:math-util"`,
		`/describe n`,
		`/describe T`,
		`/describe sub and what follows is not read`,
		`/describe MathUtil.sqrt`,
		`/describe nosuch`,
		"/describe \x1b[2J",
	)
	for _, want := range []string{
		">   5\n",
		">   T\n",
		">   fn sub(",
		">   fn sqrt(Number)\n  Square root of a number.\n    MathUtil.sqrt 16.0",
		"> error: /describe: nothing is named nosuch\n",
		`> error: /describe: nothing is named \u001b[2J`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("/describe is to write %q; the loop wrote:\n%s", want, out)
		}
	}

	// With no name: every name a program has, in order, in lines that fit.
	out, _ = script(t, `def zzlast 1`, `/describe`)
	listed := strings.Fields(out)
	if !slices.IsSorted(listed) || !slices.Contains(listed, "add") || listed[len(listed)-1] != "zzlast" {
		t.Errorf("/describe is to list the names in order; it listed %d, ending %q", len(listed), listed[len(listed)-1])
	}
	for _, row := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if len(row) > 78 || !strings.HasPrefix(row, "  ") || strings.HasPrefix(row, "   ") {
			t.Errorf("/describe wrote the row %q: rows start after two spaces and fit in 78 characters", row)
		}
	}
}

// A line is a command at the prompt alone, and a comment is never one.
func TestWhatIsACommand(t *testing.T) {
	out, status := run(t, session(t, host.Options{}), repl.Options{},
		`/nosuch`,
		`/`,
		`/ stack`,
		`// a comment, not a command`,
		`/* a comment`,
		`/quit is a comment's text here */ 1`,
		`[1`,
		`/quit`, // program text: the list is open
	)
	for _, want := range []string{
		"> error: no command /nosuch: /help lists them\n",
		"> error: no command /: /help lists them\n> error: no command /: /help lists them\n",
		"> > . 1\n",
		"unfinished_input",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the loop is to write %q; it wrote:\n%s", want, out)
		}
	}
	if status != 0 {
		t.Errorf("status %d", status)
	}

	// In a script a command that fails ends it.
	out, status = script(t, `/nosuch`, `1`)
	if status != 1 || strings.Contains(out, "1\n") {
		t.Errorf("a script's failed command: status %d, wrote %q", status, out)
	}
}

// A host adds commands of its own, and may put one in place of the loop's.
func TestTheHostsCommands(t *testing.T) {
	s := session(t, host.Options{})
	var got []string
	o := repl.Options{Commands: []repl.Command{
		{Name: "note", Args: "<text>", Help: "keep a note", Run: func(c *repl.Context) error {
			got = append(got, c.Args)
			if c.Session != s {
				t.Error("a command's session is not the loop's")
			}
			fmt.Fprintln(c.Out, "noted")
			return nil
		}},
		{Name: "quit", Help: "leave, with a word", Run: func(c *repl.Context) error {
			fmt.Fprintln(c.Out, "bye")
			return repl.ErrQuit
		}},
		{Name: "names", Run: func(c *repl.Context) error {
			for _, cmd := range c.Loop.Commands() {
				fmt.Fprintln(c.Out, cmd.Name)
			}
			return nil
		}},
	}}
	out, status := run(t, s, o, `/note  the first  `, "/note\ta tab, then  spaces", `/note`, `/names`, `/help`, `/quit`, `1`)
	if want := []string{"the first", "a tab, then  spaces", ""}; !slices.Equal(got, want) {
		t.Errorf("the command was given %q, want %q", got, want)
	}
	for _, want := range []string{
		"> noted\n> noted\n> noted\n",
		"> describe\nhelp\nnames\nnote\nquit\nstack\n",
		"  /names            \n  /note <text>      keep a note\n  /quit             leave, with a word\n",
		"> bye\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the loop is to write %q; it wrote:\n%s", want, out)
		}
	}
	if status != 0 || strings.HasSuffix(out, "1\n") {
		t.Errorf("the host's /quit is to end the loop: status %d", status)
	}
}

// New refuses what it cannot make a loop of.
func TestNewRefuses(t *testing.T) {
	if _, err := repl.New(nil, repl.Options{}); err == nil {
		t.Error("New made a loop with no session")
	}
	s := session(t, host.Options{})
	ok := func(*repl.Context) error { return nil }
	for _, c := range []repl.Command{{Name: "", Run: ok}, {Name: "two words", Run: ok}, {Name: "a/b", Run: ok}, {Name: "/slash", Run: ok}, {Name: "norun"}} {
		if _, err := repl.New(s, repl.Options{Commands: []repl.Command{c}}); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%q", c.Name)) {
			t.Errorf("New with the command %q: %v; want it refused by name", c.Name, err)
		}
	}
	if _, err := repl.New(s, repl.Options{Commands: []repl.Command{{Name: "ok-name_2", Run: ok}, {Name: "naïve", Run: ok}}}); err != nil {
		t.Errorf("New refused names of letters, digits, - and _: %v", err)
	}
}

// keys is an Editor that gives the loop what a test lists: a line, or an
// error. It keeps the prompts it was shown.
type keys struct {
	lines   []any
	prompts []string
}

func (k *keys) ReadLine(prompt string) (string, error) {
	k.prompts = append(k.prompts, prompt)
	if len(k.lines) == 0 {
		return "", io.EOF
	}
	next := k.lines[0]
	k.lines = k.lines[1:]
	if err, isErr := next.(error); isErr {
		return "ignored", err
	}
	return next.(string), nil
}

// An editor in place of the reader: its prompts, a line given up, and a
// read that fails.
func TestAnEditor(t *testing.T) {
	k := &keys{lines: []any{
		`1`,
		repl.ErrInterrupt, // at the prompt: nothing to give up
		`[2`,
		`3`,
		fmt.Errorf("the editor's: %w", repl.ErrInterrupt), // the open list is given up
		`4]`, // so this is a program of its own, and wrong
		`5`,
	}}
	out, status := run(t, session(t, host.Options{}), repl.Options{Editor: k, Prompt: "calc> ", Continue: "  ... "})
	if want := []string{"calc> ", "calc> ", "calc> ", "  ... ", "  ... ", "calc> ", "calc> ", "calc> "}; !slices.Equal(k.prompts, want) {
		t.Errorf("the editor was shown the prompts %q, want %q", k.prompts, want)
	}
	if !strings.HasPrefix(out, "1\nerror: ") || !strings.HasSuffix(out, "\n5\n") || strings.Contains(out, "[2") {
		t.Errorf("the loop wrote:\n%s", out)
	}
	if status != 0 {
		t.Errorf("status %d", status)
	}

	// A script shows an editor no prompt.
	k = &keys{lines: []any{`[1`, `2]`}}
	run(t, session(t, host.Options{}), repl.Options{Editor: k, Script: true, Prompt: "calc> "})
	if want := []string{"", "", ""}; !slices.Equal(k.prompts, want) {
		t.Errorf("a script showed its editor the prompts %q", k.prompts)
	}

	// A read that fails ends the loop with 1, after what was open is
	// reported.
	for _, isScript := range []bool{false, true} {
		k = &keys{lines: []any{`1`, `[2`, errors.New("the terminal went away")}}
		out, status = run(t, session(t, host.Options{}), repl.Options{Editor: k, Script: isScript})
		if status != 1 || !strings.Contains(out, "unfinished_input") || !strings.HasSuffix(out, "error: reading a line: the terminal went away\n") {
			t.Errorf("script=%v: status %d; the loop wrote:\n%s", isScript, status, out)
		}
	}
}

// remembering is an editor that keeps a history and completes: it holds
// what the loop recorded, and the completion the loop gave it.
type remembering struct {
	keys
	entries  []string
	complete func(line string) (int, []string)
}

func (r *remembering) Record(entry string) { r.entries = append(r.entries, entry) }

func (r *remembering) CompleteWith(complete func(line string) (int, []string)) {
	r.complete = complete
}

// An editor that keeps a history is given what was entered whole — a
// program with its lines, before it runs, and a command — and nothing
// else. One that completes is given the loop's completion.
func TestAnEditorWithAHistory(t *testing.T) {
	r := &remembering{keys: keys{lines: []any{
		`1 add 2`,
		``,
		`   `,
		`/stack`,
		`[1`,
		`  2]`,
		`nope`, // fails, and is what its author wants back
		`[3`,
		repl.ErrInterrupt, // given up: never entered whole
		` 4`,              // as it was typed: what to keep is the editor's to say
		`/nosuch`,
		`[5`, // the lines run out in it
	}}}
	out, status := run(t, session(t, host.Options{}), repl.Options{Editor: r})
	if want := []string{"1 add 2", "/stack", "[1\n  2]", "nope", " 4", "/nosuch"}; !slices.Equal(r.entries, want) {
		t.Errorf("the editor was given %q to record, want %q", r.entries, want)
	}
	if status != 0 || !strings.Contains(out, "unfinished_input") {
		t.Errorf("status %d; the loop wrote:\n%s", status, out)
	}

	if r.complete == nil {
		t.Fatal("the editor was given no completion")
	}
	if start, got := r.complete("/he"); start != 0 || !slices.Equal(got, []string{"/help"}) {
		t.Errorf("a command completes from %d with %q", start, got)
	}
	if start, got := r.complete("1 ad"); start != 2 || !slices.Contains(got, "add") {
		t.Errorf("a word completes from %d with %q", start, got)
	}

	// A program is recorded before it runs, so one that ends the loop is
	// in the history.
	r = &remembering{keys: keys{lines: []any{`leave 3`, `never read`}}}
	if _, status := run(t, session(t, host.Options{}), repl.Options{Editor: r}); status != 3 {
		t.Errorf("status %d, want the 3 the program asked for", status)
	}
	if want := []string{"leave 3"}; !slices.Equal(r.entries, want) {
		t.Errorf("the editor was given %q to record, want %q", r.entries, want)
	}
}

// With Color the loop's own report is drawn in colour, and a report of
// the host's is the host's.
func TestTheLoopsReportInColour(t *testing.T) {
	out, _ := run(t, session(t, host.Options{}), repl.Options{Color: true}, `nope`)
	if !strings.Contains(out, "error: \x1b[1m\x1b[31m[boru/undefined_word]:\x1b[0m") {
		t.Errorf("the report is not in colour:\n%q", out)
	}
	out, _ = run(t, session(t, host.Options{}), repl.Options{}, `nope`)
	if !strings.Contains(out, "error: [boru/undefined_word]:") || strings.ContainsRune(out, '\x1b') {
		t.Errorf("without Color the report is not plain:\n%q", out)
	}
	out, _ = run(t, session(t, host.Options{}), repl.Options{
		Color:  true,
		Report: func(w io.Writer, err error) { fmt.Fprintln(w, "the host's own report") },
	}, `nope`)
	if !strings.Contains(out, "the host's own report") || strings.ContainsRune(out, '\x1b') {
		t.Errorf("a report of the host's own was not left alone:\n%q", out)
	}
}

// The loop's own reader: a last line with no line break, lines that end
// in a carriage return, and no input at all.
func TestTheLoopsReader(t *testing.T) {
	s := session(t, host.Options{})
	out, status := run(t, s, repl.Options{Script: true, In: strings.NewReader("1 add 2\r\n[3\r\n4]\r\n5 add 6")})
	same(t, out, "3\n[3 4]\n11\n")
	if status != 0 {
		t.Errorf("status %d", status)
	}

	// The break that ends a line is a line feed, with the carriage
	// return before it if there is one. Any other carriage return is the
	// line's: data in a template string, here, and space after the 7.
	out, status = run(t, s, repl.Options{Script: true, In: strings.NewReader("size `a\r\r\nb`\r\n7\r")})
	same(t, out, "4\n7\n")
	if status != 0 {
		t.Errorf("status %d", status)
	}

	l, err := repl.New(s, repl.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if status := l.Run(context.Background()); status != 0 {
		t.Errorf("a loop with nothing to read gave status %d", status)
	}
}

// Lines is the loop's reader for a host to put an editor of its own in
// front of. It writes each prompt and reads a line; it reads a buffered
// reader as it is, so what follows a line is still that reader's to give;
// and it has no lines with no reader, and drops the prompts with no
// writer.
func TestLines(t *testing.T) {
	var out bytes.Buffer
	in := bufio.NewReaderSize(strings.NewReader("1 add 2\r\nthe rest"), 16)
	read := repl.Lines(in, &out)
	if line, err := read.ReadLine("> "); line != "1 add 2" || err != nil {
		t.Errorf("the first line: %q, %v", line, err)
	}
	if rest, _ := in.ReadString('\n'); rest != "the rest" {
		t.Errorf("the reader was left %q, want what followed the line", rest)
	}
	if line, err := read.ReadLine(". "); line != "" || !errors.Is(err, io.EOF) {
		t.Errorf("past the last line: %q, %v", line, err)
	}
	same(t, out.String(), "> . \n")

	if line, err := repl.Lines(strings.NewReader("3\n"), nil).ReadLine("> "); line != "3" || err != nil {
		t.Errorf("with no writer: %q, %v", line, err)
	}
	if line, err := repl.Lines(nil, &out).ReadLine(""); line != "" || !errors.Is(err, io.EOF) {
		t.Errorf("with no reader: %q, %v", line, err)
	}
}

// A program reads the input its lines come from when the engine and the
// loop are given one buffered reader: neither takes what the other is to
// have. The loop reads the reader it is given as it is, a small one too:
// one it wrapped in a buffer of its own would take the program's answer
// with the program's line.
func TestAProgramReadsTheLoopsInput(t *testing.T) {
	for _, size := range []int{16, 4096, 1 << 16} {
		in := bufio.NewReaderSize(strings.NewReader("ask\nthe answer\n1 add 2\n"), size)
		out, status := run(t, session(t, host.Options{In: in}), repl.Options{Script: true, In: in})
		same(t, out, "'the answer'\n3\n")
		if status != 0 {
			t.Errorf("a reader of %d bytes: status %d", size, status)
		}
	}
}

// The context ends the loop: before a line is read, and after the line it
// ended.
func TestTheContextEndsTheLoop(t *testing.T) {
	s := session(t, host.Options{})
	var out bytes.Buffer
	l, err := repl.New(s, repl.Options{In: strings.NewReader("1\n2\n"), Out: &out})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if status := l.Run(ctx); status != 1 || out.Len() != 0 {
		t.Errorf("a loop whose context had ended gave status %d and wrote %q", status, out.String())
	}

	// A command of the host's cancels the context: the line after it is
	// not read.
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	out.Reset()
	l, err = repl.New(s, repl.Options{In: strings.NewReader("1\n/stop\n2\n"), Out: &out, Commands: []repl.Command{
		{Name: "stop", Run: func(*repl.Context) error { cancel(); return nil }},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if status := l.Run(ctx); status != 1 || out.String() != "> 1\n> " {
		t.Errorf("the loop gave status %d and wrote %q", status, out.String())
	}
}

// Show and Report are the host's to replace.
func TestShowAndReport(t *testing.T) {
	out, _ := run(t, session(t, host.Options{}), repl.Options{
		Script: true,
		Show: func(w io.Writer, values []core.Value) {
			fmt.Fprintf(w, "%d values\n", len(values))
		},
		Report: func(w io.Writer, err error) {
			var be *core.BoruError
			errors.As(err, &be)
			fmt.Fprintf(w, "failed: %s\n", be.Code)
		},
	}, `1 2 3`, `def x 1`, `nosuch`)
	same(t, out, "3 values\n0 values\nfailed: undefined_word\n")
}

// Complete: the commands at the start of a line, and elsewhere the names
// that begin with the word the line ends in.
func TestCompleteALine(t *testing.T) {
	s := session(t, host.Options{})
	if _, err := s.Eval(context.Background(), `def zapple 1 def zapricot 2 import "boru:math-util"`); err != nil {
		t.Fatal(err)
	}
	l, err := repl.New(s, repl.Options{Commands: []repl.Command{{Name: "stats", Run: func(*repl.Context) error { return nil }}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		line  string
		start int
		want  string
	}{
		{"zap", 0, "zapple zapricot"},
		{"1 add zap", 6, "zapple zapricot"},
		{"[1 (zapp", 4, "zapple"},
		{"{k:zapr", 3, "zapricot"},
		{"x mul (MathUtil.sqr", 7, "MathUtil.sqrt"},
		{"'a' zap", 4, "zapple zapricot"},
		{"1\tzap", 2, "zapple zapricot"},
		{"zzz-nothing", 0, ""},
		{"/", 0, "/describe /help /quit /stack /stats"},
		{"/st", 0, "/stack /stats"},
		{"  /h", 2, "/help"},
		{"/x", 0, ""},
		{"/stack za", 7, "zapple zapricot"}, // past the command's name
		{"// zap", 3, "zapple zapricot"},    // a comment is a program's
	} {
		start, got := l.Complete(tc.line)
		if start != tc.start || strings.Join(got, " ") != tc.want {
			t.Errorf("Complete(%q) = %d, %q; want %d, %q", tc.line, start, got, tc.start, tc.want)
		}
	}
	if start, all := l.Complete(""); start != 0 || len(all) < 100 {
		t.Errorf("Complete(\"\") = %d, %d names; want every name a program has", start, len(all))
	}
}

// A program that never closes is refused once it is past the engine's
// limit on a source's size. The loop does not read it on to the end of
// its input: it has read less than twice the limit when the parser is
// asked again.
func TestAProgramLeftOpenMeetsTheEnginesLimit(t *testing.T) {
	const limit, element = 2000, `  'an element of the list'`
	k := &keys{lines: []any{`def big [`}}
	for i := 0; i < 5000; i++ {
		k.lines = append(k.lines, element)
	}
	given := len(k.lines)
	out, status := run(t, session(t, host.Options{Limits: host.Limits{SourceBytes: limit}}), repl.Options{Editor: k, Script: true})
	if status != 1 || !strings.Contains(out, "evaluation_limit") || !strings.Contains(out, "2000") {
		t.Errorf("status %d; the loop wrote:\n%s", status, out)
	}
	if read := (given - len(k.lines)) * (len(element) + 1); read <= limit || read > 2*limit {
		t.Errorf("the loop read %d bytes of a program the engine bounds at %d", read, limit)
	}
}

// A long structure is read in time that grows with its length, not with
// its square: see pending. What it has is whole when it closes.
func TestALongStructure(t *testing.T) {
	lines := []string{`def big [`}
	for i := 0; i < 400; i++ {
		lines = append(lines, fmt.Sprintf(`  {id: %d, name: 'item %d'}`, i, i))
	}
	lines = append(lines, `]`, `size big`, `big 399 get`)
	out, status := script(t, lines...)
	same(t, out, "400\n{id:399 name:'item 399'}\n")
	if status != 0 {
		t.Errorf("status %d", status)
	}
}

// broken is input that fails part-way: its text, then an error, then the
// end of the input.
type broken struct {
	text   string
	err    error
	failed bool
}

func (b *broken) Read(p []byte) (int, error) {
	if b.text != "" {
		n := copy(p, b.text)
		b.text = b.text[n:]
		return n, nil
	}
	if !b.failed {
		b.failed = true
		return 0, b.err
	}
	return 0, io.EOF
}

// A read that fails is not a line. What had arrived of the line it failed
// in is part of a line, and running it would run a program cut short: the
// loop ends with the failure, and status 1. Only the end of the input
// makes a line of what came before it.
func TestAReadThatFailsIsNotALine(t *testing.T) {
	for _, asScript := range []bool{true, false} {
		s := session(t, host.Options{})
		in := &broken{text: "1 add 2\ndef x 5", err: errors.New("the stream broke")}
		out, status := run(t, s, repl.Options{Script: asScript, Prompt: "> ", In: in})
		if status != 1 || !strings.Contains(out, "reading a line: the stream broke") {
			t.Errorf("script=%v: status %d, and the loop wrote:\n%s", asScript, status, out)
		}
		if !strings.Contains(out, "3\n") {
			t.Errorf("script=%v: the line before the failure was to run; the loop wrote:\n%s", asScript, out)
		}
		if v, defined := s.Engine().Lookup("x"); defined {
			t.Errorf("script=%v: the line the read failed in was run: x is %s", asScript, v.String())
		}
	}
}

// waiting is an editor whose read is waiting when the context ends: it
// ends the context itself, and then returns what a host's closing of the
// input would give it — the end of the input, or the line that had come.
type waiting struct {
	before []string
	cancel context.CancelFunc
	line   string
	err    error
}

func (w *waiting) ReadLine(string) (string, error) {
	if len(w.before) > 0 {
		line := w.before[0]
		w.before = w.before[1:]
		return line, nil
	}
	w.cancel()
	return w.line, w.err
}

// A loop whose context ended while it waited for a line ends with status
// 1, whatever the read then returned: the end of the input is not the
// lines running out, and a line that came is not run.
func TestTheContextEndsALoopThatWasWaiting(t *testing.T) {
	for name, w := range map[string]*waiting{
		"the input ended":             {err: io.EOF},
		"a line came":                 {line: `def y 1`},
		"the input ended in a list":   {before: []string{`def y [1`}, err: io.EOF},
		"a line came to end the list": {before: []string{`def y [1`}, line: `]`},
	} {
		for _, asScript := range []bool{true, false} {
			ctx, cancel := context.WithCancel(context.Background())
			w.cancel = cancel
			lines := *w
			s := session(t, host.Options{})
			var out bytes.Buffer
			l, err := repl.New(s, repl.Options{Editor: &lines, Out: &out, Script: asScript})
			if err != nil {
				t.Fatal(err)
			}
			if status := l.Run(ctx); status != 1 || out.Len() != 0 {
				t.Errorf("%s, script=%v: status %d, and the loop wrote %q; want 1 and nothing", name, asScript, status, out.String())
			}
			if v, defined := s.Engine().Lookup("y"); defined {
				t.Errorf("%s, script=%v: a line was run after the context ended: y is %s", name, asScript, v.String())
			}
			cancel()
		}
	}
}
