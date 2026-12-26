// Package term is the terminal for a command that reads its programs at a
// prompt: a line editor for the loop of package [repl], the answer to
// whether a stream is a terminal and whether it is to have colour, and
// Ctrl-C for the line that is running.
//
//	func run(ctx context.Context) int {
//		eng, err := host.New(host.Options{Install: sets, Out: os.Stdout})
//		if err != nil {
//			return host.Report(os.Stderr, err)
//		}
//		session := eng.Session(host.SessionOptions{})
//		options := repl.Options{
//			In: os.Stdin, Out: os.Stdout, Err: os.Stderr,
//			Script: true,
//			Color:  term.Color(os.Stderr),
//		}
//
//		editor, err := term.New(term.Options{History: historyFile})
//		switch {
//		case err == nil:
//			// At a terminal: a prompt, with a line editor.
//			defer editor.Close()
//			defer term.Interrupts(func() { session.Cancel() })()
//			options.Editor, options.Script = editor, false
//		case !errors.Is(err, term.ErrNotTerminal):
//			return host.Report(os.Stderr, err) // the history file
//		}
//		// With no terminal to edit at the lines are a script, read as
//		// they come.
//
//		loop, err := repl.New(session, options)
//		if err != nil {
//			return host.Report(os.Stderr, err)
//		}
//		return loop.Run(ctx)
//	}
//
// The function returns the status and main exits with it
// (os.Exit(run(ctx))): os.Exit runs no deferred call, so an editor made
// in the function that exits would not be closed.
//
// # The editor
//
// An [Editor] reads a line at a terminal. The line can be changed before
// it is entered: the arrow keys move in it, Ctrl-A and Ctrl-E go to its
// ends, Ctrl-W, Ctrl-U and Ctrl-K cut, and Ctrl-L clears the screen. The
// up and down arrows bring back what was entered before, and Ctrl-R
// searches it. Tab completes the word at the cursor, and pressed again
// lists what the word could be. Ctrl-C gives up the line being typed — a
// list of candidates or a search first, where one is open — and Ctrl-D
// on an empty line ends the input. Ctrl-Z is not acted on.
//
// A loop made with an editor uses all of it ([repl.Options].Editor): it
// reads its lines with [Editor.ReadLine], has each command and each whole
// program kept in the history ([Editor.Record]), and gives the editor its
// completion ([Editor.CompleteWith]) — the commands at the start of a
// line, and elsewhere the names the session has for the word being typed.
// A line given up is the loop's [repl.ErrInterrupt], and the program it
// went on with is dropped.
//
// # The history
//
// With [Options].History what is entered is kept in a file, a line to a
// line, and read back when an editor is next made: the last 500 lines.
// The file is the editor's own to write. One it makes is its owner's
// alone (mode 0600), because what is typed at a prompt can be a secret;
// one that is there keeps the mode it has. On Windows a file has no such
// mode, and the file is open to whoever its directory is open to. Its
// directory is the host's to make.
//
// An entry that begins with a space is not kept, in the editor or in the
// file. Nor is a blank line, a line entered twice running, or a line with
// a control character in it, a tab among them: a line that is brought
// back is drawn as it is, and a history file is a file anything can have
// written to. A program over several lines is kept, and brought back, a
// line at a time.
//
// # While a line runs
//
// The terminal is the editor's only while a line is being typed. Once the
// line is entered the terminal is as it was found, so that a program
// which runs finds the terminal a program expects — one that echoes what
// is typed and gives it a line at a time — and Ctrl-C has the terminal
// send the process an interrupt. [Interrupts] has that interrupt call a
// function in place of ending the process: a host gives it the session's
// Cancel, and the line that is running ends with the `cancelled` error,
// leaves nothing, and the prompt comes back.
//
// # Colour
//
// [Color] reports whether what is written to a stream is to be in colour:
// the stream is a terminal that shows it, and NO_COLOR is not set
// (https://no-color.org). A host passes the answer on — to the loop
// ([repl.Options].Color), which then reports an error with
// host.ReportColor. [IsTerminal] is the plainer question, for what else a
// host decides by it: whether to write a table or lines, whether there is
// anyone to ask.
//
// # Platforms
//
// The editor is for the Unix family and Windows. On Windows it is at the
// process's own console, which is what [Options] must name or leave to be
// named, and [Color] is true only for a console that already acts on the
// sequences colour is written with. Everywhere else — js and wasip1 —
// the package builds, so that a host's code needs no build tags, and has
// no terminal: [New] fails with [ErrNotTerminal], and [IsTerminal] and
// [Color] are false.
//
// # What it links
//
// The module needs package host with its loop, and
// github.com/chzyer/readline, which does the editing: some 300 KB of a
// command's binary. readline imports the standard library's net package
// for a mode this package does not use. Nothing here opens a connection,
// but a command that links the package links net, and where cgo is on a
// program with net in it is not statically linked. A command that is to
// stay one static file is built with cgo off (CGO_ENABLED=0) or with the
// netgo build tag; or it reads its lines with the loop's own reader,
// which has no editing beyond the terminal's. That is why the terminal
// is a module of its own: a command that only runs its arguments does
// not acquire it.
//
// # What a host should know
//
// An editor is used from one goroutine. [Editor.Close] is the one call
// another may make, to end a read that is waiting; the read it ends is
// left behind at the terminal and takes what is typed next, so an editor
// that is reading is closed only on the way out of the process.
//
// The terminal's width is asked when a line starts. A terminal that is
// resized while a line is typed is drawn for at the width it had, until
// that line is entered.
//
// The package keeps no state outside an [Editor], reads no environment
// variable but NO_COLOR, and installs no handler for a signal but the one
// [Interrupts] is asked for.
package term
