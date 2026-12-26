// Package repl is the loop a command reads programs with, a line at a
// time: a REPL at a prompt, or a script read from a pipe, over one
// [host.Session].
//
// A loop reads lines from a reader — or from an [Editor], a terminal's —
// and writes to a writer, so it runs on any stream and is tested with a
// string and a buffer:
//
//	eng, err := host.New(host.Options{Install: sets, Out: os.Stdout})
//	// handle err
//	loop, err := repl.New(eng.Session(host.SessionOptions{}), repl.Options{
//		In:  os.Stdin,
//		Out: os.Stdout,
//		Err: os.Stderr,
//	})
//	// handle err
//	os.Exit(loop.Run(ctx))
//
// # Lines
//
// A line is a program, or a command. A program may take several lines:
// while what has been read ends inside a structure it opened — a list, a
// map, a group, a function's body, a template string, a comment — the
// loop shows the Continue prompt and reads on. The whole is then
// evaluated as one line of the session: it runs to its end and what it
// defined stays, or it does not and nothing of it is left
// ([host.Session]). The values it leaves are shown ([Options.Show]), and
// an error is reported ([Options.Report]).
//
// # Commands
//
// A line that begins with a slash, at the prompt, is a command the loop
// answers itself: /help lists them, /quit leaves, /stack shows the values
// the last line left, and /describe says what a name is. A host adds its
// own ([Command]), and may put one in place of the loop's. A line that
// begins a comment (`//`, `/*`) is a program.
//
// # At a prompt, and as a script
//
// At a prompt an error is reported and the loop reads the next line. With
// [Options.Script] the lines are a script: no prompt is written, and the
// first line that fails ends the loop. [Loop.Run] returns the status the
// process is to end with: 0, the status a program asked to exit with, or
// 1 for a script that failed.
//
// A script is evaluated as the same lines typed at a prompt are: a line
// at a time, each a transaction, each with a stack of its own unless the
// session keeps the stack. A host that means to run a file as one program
// gives it whole to [host.Engine.Eval].
//
// A line ends at a line feed, or at a carriage return and a line feed,
// and a program over several lines has a line feed between them. The last
// line needs no line break. A read that fails is not the end of the
// input: what had arrived of a line is not run, and the loop ends with
// the failure and status 1.
//
// # Interrupts and completion
//
// The loop listens for no signal. A host that wants Ctrl-C to end the
// line that is running, and not the process, tells the session:
//
//	sig := make(chan os.Signal, 1)
//	signal.Notify(sig, os.Interrupt)
//	go func() {
//		for range sig {
//			session.Cancel()
//		}
//	}()
//
// The line ends with the `cancelled` error, which is reported as any
// other, and leaves nothing. An [Editor] that returns [ErrInterrupt]
// gives up the line being typed. [Loop.Complete] is what an editor's
// completion asks.
//
// # An editor
//
// An [Editor] is where the loop reads its lines; given none, it reads
// them from In. A host with a rule of its own for a line — the lines end
// at a word, a line that arrives while it is busy is dropped — puts an
// editor of its own in front of that reader, which [Lines] makes. An
// editor that keeps a history ([Recorder]) is given each command and each
// whole program as it was entered, and one that completes ([Completer])
// is given [Loop.Complete] to ask. With [Options.Color] an error is
// reported in the kernel's colours (host.ReportColor); whether the stream
// shows them is the host's to find out.
//
// The terminal module, github.com/boru-lang/boru/host/term/go, is all of
// that for a terminal: an editor with a history and completion, the
// answer for colour, and Ctrl-C passed on to the session.
//
// # What a host should know
//
// A program that reads the input its lines come from needs the engine and
// the loop to share one buffered reader: give both the same
// *bufio.Reader, as host.Options.In and as Options.In.
//
// A program that stays open over many lines is held until it closes. The
// engine's limit on a source's size (host.Limits.SourceBytes) ends one
// that never does: the loop puts the program to the parser as it grows,
// and stops reading before the program is twice the limit. A line is read
// whole, whatever its length, so a host that reads from what it does not
// trust bounds the reader as well.
//
// Past its first 31 lines a program is not put to the parser at every
// line: the loop counts its brackets, and asks the parser when they have
// closed and each time the program has doubled. A mistake inside a
// structure that long is reported then, not at the line that has it. A
// long program with a template string, an XML literal, a type's arguments
// or a block comment in it is put to the parser at every line, and
// reading it takes time that grows with the square of its length: such a
// program belongs in a file.
//
// # What it links
//
// The package needs package host and the kernel, and nothing else: no
// terminal library, and no word of the language. It has no line editing
// or history of its own; the terminal module gives the loop an [Editor]
// that has, and is a module of its own for the library it links.
package repl
