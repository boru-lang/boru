# boru host/term

The terminal for a command built on [boru](https://github.com/boru-lang/boru)
that reads its programs at a prompt: a line editor for the REPL loop of
[`host/go/repl`](https://pkg.go.dev/github.com/boru-lang/boru/host/go/repl)
— a line that can be changed before it is entered, a history kept in a
file, completion on Tab — with colour decided by the stream and
`NO_COLOR`, and Ctrl-C for the line that is running.

```
go get github.com/boru-lang/boru/host/term/go
```

The import path ends in `/go`, because the repository keeps a TypeScript
port beside the Go code; the package is `term`. It is a module of its
own, beside [`host`](../../go/README.md), because it links a line-editing
library, [chzyer/readline](https://pkg.go.dev/github.com/chzyer/readline):
a command that only runs its arguments, or reads a script from a pipe,
takes `host` and does not acquire it.

## Use

```go
func run(ctx context.Context) int {
	eng, err := host.New(host.Options{Install: sets, Out: os.Stdout})
	if err != nil {
		return host.Report(os.Stderr, err)
	}
	session := eng.Session(host.SessionOptions{})
	options := repl.Options{
		In: os.Stdin, Out: os.Stdout, Err: os.Stderr,
		Script: true,
		Color:  term.Color(os.Stderr),
	}

	editor, err := term.New(term.Options{History: historyFile})
	switch {
	case err == nil:
		// At a terminal: a prompt, with a line editor.
		defer editor.Close()
		defer term.Interrupts(func() { session.Cancel() })()
		options.Editor, options.Script = editor, false
	case !errors.Is(err, term.ErrNotTerminal):
		return host.Report(os.Stderr, err) // the history file
	}
	// With no terminal to edit at the lines are a script, read as they come.

	loop, err := repl.New(session, options)
	if err != nil {
		return host.Report(os.Stderr, err)
	}
	return loop.Run(ctx)
}
```

`main` exits with what the function returns (`os.Exit(run(ctx))`):
`os.Exit` runs no deferred call, so an editor made in the function that
exits would not be closed. `examples/go/terminal` is this, whole and
tested; the guide [Building a CLI on boru](../../../examples/README.md)
walks through it.

- **`term.New`** makes an editor at the terminal the process is at, or
  fails with `term.ErrNotTerminal` where there is none: the input is a
  pipe or a file, or the output is a file. That is no failure of the
  command's; its lines are a script then.
- **The loop uses all of the editor.** It reads its lines with it, has
  each command and each whole program kept in the history, and gives it
  its completion: the commands at the start of a line, and elsewhere the
  names the session has — words, definitions, types, the members of a
  module after its dot.
- **`term.Interrupts`** has the interrupt a terminal sends for Ctrl-C
  call a function in place of ending the process. Given the session's
  `Cancel`, Ctrl-C ends the line that is running: it fails as
  `cancelled`, leaves nothing, and the prompt comes back.
- **`term.Color`** reports whether a stream is to have colour: it is a
  terminal that shows it, and `NO_COLOR` is not set. The loop reports an
  error in colour when `repl.Options.Color` says so.

## The keys

| Key | What it does |
|---|---|
| the arrows, Ctrl-A, Ctrl-E | move in the line |
| Backspace, Ctrl-W, Ctrl-U, Ctrl-K | take out a character, the word before the cursor, the line before it, the line after it |
| up, down | bring back what was entered before |
| Ctrl-R | search what was entered before |
| Tab | complete the word at the cursor; pressed again, list what it could be |
| Ctrl-L | clear the screen |
| Ctrl-C | give up the line being typed (a list of candidates or a search first, where one is open); while a line runs, end it |
| Ctrl-D | on an empty line, end the input |

Ctrl-Z is not acted on at the prompt.

## The history

With `Options.History` what is entered is kept in a file, a line to a
line, and the last 500 lines are there when an editor is next made.

- The file an editor makes is **its owner's alone** (mode 0600): what is
  typed at a prompt can be a secret. A file that is there keeps the mode
  it has. On Windows a file has no such mode, and the file is open to
  whoever its directory is open to. The directory is the host's to make.
- **An entry that begins with a space is not kept**, in the editor or in
  the file. Nor is a blank line, or a line entered twice running.
- A line with a control character in it is neither kept nor read back
  from the file: a line that is brought back is drawn as it is, and a
  history file is a file anything can have written to.
- The file is read from its end: the last 1 MiB of it, and of those the
  last 500 lines. A file that has grown past that is cut down to them
  when an editor is made.
- A line that cannot be written is kept for as long as the editor is.
  The history is not worth a failure, and only a file that cannot be
  opened is one.

## Platforms

| Platform | The editor |
|---|---|
| Linux, macOS, the BSDs and the rest of the Unix family | at the terminal `Options.In` is open on |
| Windows | at the process's own console, which is what `Options` must name or leave to be named; `Color` is true only for a console that already acts on the sequences colour is written with |
| js/wasm, wasip1/wasm | none: the package builds, `New` fails with `ErrNotTerminal`, and `IsTerminal` and `Color` are false |

The tests drive the editor through a pseudo-terminal on Linux, the
platform a pull request's CI runs on, as a 64-bit and as a 32-bit
program. The repository's daily build runs the tests that need no
terminal on macOS and on Windows as well: the history file — made, read,
cut and added to — and what the package answers where there is no
terminal. **The editor at a Windows console is run by no test**: that
code is compiled for every Windows target, vetted and linted. The other
Unix platforms share the code Linux runs.

## What it links

`host` with its loop, and `chzyer/readline`: some 300 KB of a command's
binary. readline imports the standard library's `net` package, for a mode
this package does not use. Nothing here opens a connection, but a command
that links the package links `net`, and where cgo is on a program with
`net` in it is not statically linked. A command that is to stay one
static file is built with cgo off or with the `netgo` tag:

```
CGO_ENABLED=0 go build ./cmd/mytool
go build -tags netgo ./cmd/mytool
```

## What a host should know

- **An editor is used from one goroutine.** `Close` is the one call
  another may make, to end a read that is waiting. The read it ends is
  left behind at the terminal and takes what is typed next, so an editor
  that is reading is closed only on the way out of the process.
- **The terminal is the editor's only while a line is typed.** Once the
  line is entered the terminal is as it was found: a program that runs
  finds a terminal that echoes and gives it a line at a time, and Ctrl-C
  is the terminal's to send an interrupt for.
- **The terminal's width is asked when a line starts.** A terminal that
  is resized while a line is typed is drawn for at the width it had,
  until that line is entered.
- **A line given up is not kept**, and neither is the program it went on
  with. A line that was run and failed is.
- The package keeps no state outside an `Editor`, reads no environment
  variable but `NO_COLOR`, and installs no handler for a signal but the
  one `Interrupts` is asked for.

## Status

The module is at major version zero, and a release may change its API. It
needs Go 1.27 or newer. It builds, with cgo off, for linux on amd64,
arm64, 386 and arm, darwin and windows on amd64 and arm64, freebsd/amd64,
js/wasm and wasip1/wasm, and CI compiles it for each (`scripts/tiers.sh`);
CI also runs its tests as a linux/386 binary, and the daily build runs
those that need no terminal on macOS and on Windows.

MIT licensed; see [LICENSE](https://github.com/boru-lang/boru/blob/main/LICENSE).
