# host/term/go — the terminal

The line editor a REPL built on `host` reads with, the answer for
colour, and Ctrl-C for the line that is running
(design/CLI-BASE-LAYER.0.md §5, the third layer). Read
[AGENTS.md](../../../AGENTS.md) first, then
[host/go/CLAUDE.md](../../go/CLAUDE.md) for the loop this module gives
an editor to. The kernel conventions apply as they do there (ADR-005,
ADR-008, ADR-017).

The package is small, and most of what is in it is there because of how
the line-editing library behaves. This guide is the record of that:
before changing a line, find it here.

## It is a module for the library it links

- `github.com/chzyer/readline` at v1.5.1 does the editing (ruling 13 of
  the plan; `cmd/go`'s REPL uses the same version). A command that only
  runs its arguments must not acquire it, so it is not in `host/go`.
- The package links `host/go` with its loop, the kernel under it, and
  readline, and nothing else: `TestTermCarriesTheEditorAlone`
  (`test/go/tiergate`) holds it, and `TestHostCarriesTheKernelAlone`
  holds `host/go` from readline. `basic` and `pure` in `go.mod` are the
  tests'. `golang.org/x/sys` is there because readline's `go.mod`
  requires it; no file here imports it, on any platform (the Windows
  console mode is asked through `syscall`, and so are the tests'
  terminal calls). Keep it so: a library a consumer's build must fetch
  is a cost to every consumer.
- **readline imports `net`** (its `remote.go`). Nothing here opens a
  connection, but a binary with this package in it has `net` in it, and
  with cgo on it is not statically linked. So the terminal is no part of
  tiers 0 to 3: the tier gate keeps `net` out of them, `tier2 --repl`
  reads with the loop's own reader, and `examples/go/terminal` is the
  example with the editor. `CGO_ENABLED=0` and `-tags netgo` both build
  it static; the README says so, and both were built and read
  (`readelf`) when it was written.

## readline, held at arm's length

Each of these was found by a test or by reading readline's source, and
each is why a line here is as it is.

- **The streams are given, never defaulted.** Left alone readline takes
  the process's own streams and asks whether they are a terminal. `New`
  gives it the terminal the editor was made at (`terminalAt`), says it
  is one (`FuncIsTerminal`), and has decided that itself (`atTerminal`).
- **A descriptor is asked for through `SyscallConn().Control`**
  (`descriptor`, Unix). `os.File.Fd` would put the file in blocking mode
  and change how the host's file is read from then on.
- **The terminal is the editor's only while a line is typed.**
  readline enters raw mode in `Readline` and leaves it on return; `mode`
  is what it calls (`FuncMakeRaw`, `FuncExitRaw`). `mode` notes what it
  found once and forgets it when it gives the terminal back, so `Close`
  between lines undoes nothing: a mode a program set since the last line
  is not the editor's to undo
  (`TestCloseLeavesAModeSetSinceTheLastLine`).
- **The history position is put back after every line.** After the up
  arrow readline stays at the line it brought back: the next line's
  history starts there, and the next line kept overwrites it.
  `SaveHistory("")` is how it is told to go to the end; `ReadLine` calls
  it after every `Readline` (`TestHistory`).
- **The history file is not readline's.** It opens one with mode 0666,
  drops an error from opening it, and rewrites it through a 0666
  temporary file. readline is given no file, keeps the lines `Record`
  tells it to, and `history.go` owns the file.
- **The end of the input is noted here** (`watched`, `ended`). When its
  input ends readline returns what was typed as a line, then `io.EOF`,
  and a `Readline` after that never returns. A half-typed line was not
  entered: `ReadLine` returns `io.EOF` for it and from then on, without
  asking readline again (`TestTheTerminalGoesAway`).
- **`Close` is a sequence of its own, not readline's `Close`.**
  readline's waits on a group its terminal goroutine joins from inside
  itself, which is a data race when an editor is closed before a line
  was read (about one run in a hundred under `-race`), and it leaves a
  goroutine parked for good. `Close` here closes the reader the editor
  reads through, kicks the terminal goroutine so that it finds that
  out, closes readline's input wrapper, gives the terminal back and
  closes the history file. After it nothing of readline's runs
  (`TestAClosedEditorLeavesNothingRunning`, `TestCloseWithNoLineRead`)
  and nothing more is drawn (`drawn`, `TestCloseEndsALineBeingTyped`).
- **After `Close`, readline is not touched from the caller's
  goroutine.** `ReadLine` looks at `closed` and `ended` before it does
  anything with what `Readline` returned: readline's own goroutine may
  still be at work on the line, and `SaveHistory` then is a race.
- **Ctrl-Z is taken out of the keys** (`FuncFilterInputRune`). readline
  answers it by sending the stop signal to the process that started
  this one as well as to this one, and then waits to be told to go on.
  Where nothing stops the process it waits for good. The filter is
  called with a zero key too, which must pass.
  `TestCtrlZIsNotActedOn` holds it; do not check it by taking the filter
  out, which stops the test run and its shell.
- **No handler for the window-size signal.** readline would install one
  for the process, once, serving the editor made last, and write the
  width from its goroutine with no lock. `FuncOnWidthChanged` hands the
  editor what readline would do, and `ReadLine` does it as each line
  starts (`TestTheWidthIsAskedWhenALineStarts`).
- **A width of none is 80** (`columns`). A terminal that reports no
  size reports 0, and readline divides by the width when it lists
  candidates (`TestATerminalThatDoesNotSayHowWideItIs`).
- **A candidate is written as it is**, so `completion.Do` offers none
  with a control character, and none that does not begin with the word
  typed: readline is given what is left of each after that word.
- **Ctrl-C with a list of candidates or a search open leaves that**,
  and the line with the next. That is readline's, and is left: the
  package comment tells the user.

The one statement no test reaches is the error of `readline.NewEx`,
which fails only where `Config.Init` does, and `Init` returns nil for
every `Config`. It carries the proof on its line (`//covergate:allow`).

## The history file

`history.go` reads, appends and cuts; nothing else touches the file.

- Opened `O_CREATE|O_RDWR|O_APPEND` with mode 0600: a file the editor
  makes is its owner's alone, and one that is there keeps its mode.
  Appends are a line each, so two REPLs on one file interleave whole
  lines.
- Read from its end: the last `historyBytes` (1 MiB, through a
  `LimitReader`, so a file that grows while it is read cannot take more
  memory), and of those the last `historyLines` (500) that are
  `recallable`. The first, partial line of a read that began inside the
  file is dropped. A trailing carriage return is trimmed.
- `recallable` is the rule for the file and for `Record`: not blank, and
  no control character. A line that is brought back is drawn as it is,
  and the file is one anything can have written to.
- Cut in place, when it has more than twice the lines kept or more
  bytes than are read: `Truncate(0)` and one write, so the file keeps
  its mode and its owner, which a temporary file and a rename would not.
  A cut that fails part-way loses lines and is reported.
- **How it is cut is the platform's** (`appended.Truncate`, `truncate`).
  On Unix it is cut through the file itself. On Windows a file opened
  for appending has the right to add to the file and not the right to
  write in its place (`FILE_APPEND_DATA` without `FILE_WRITE_DATA`:
  `syscall.Open`), and cutting a file is writing in its place: Go's
  `File.Truncate` on that handle is refused. So there it is cut by name
  (`os.Truncate`), through a handle opened for it, and the append handle
  then writes the lines kept at the new end. `loadHistory` is given the
  file as an `appended`, never as the bare `*os.File`: the tests that
  cut a file (`history_test.go`) are the ones the daily build runs on
  Windows.
- Mode 0600 is Unix's. On Windows a file has no such mode, and the docs
  say so; `keepsModes` in the tests is the same fact.
- A write that fails later is dropped: the line stays in the editor, and
  the REPL goes on (`TestAHistoryFileThatCannotBeWritten`). Only a file
  that cannot be opened or read is a failure, of `New`.
- `historyFile` is the interface the tests give a failing file through
  (`TestAHistoryFileThatFails`); an `*os.File` has it.

## Platforms

- `editor.go` and `history.go` build for `unix || windows`;
  `editor_unix.go` and `editor_windows.go` say what a terminal is there.
  `editor_none.go` is everything else (js, wasip1): the same API with no
  terminal behind it, so that a host's code builds everywhere with no
  tags of its own, and `scripts/tiers.sh` links `examples/go/terminal`
  for every platform.
- **Windows.** readline reads the key events of the process's own
  input and draws through the process's own output, whatever it is
  given. So `atTerminal` there wants the process's input and output to
  be a console and `Options.In` and `Out` to be one: an editor asked to
  read a file is refused, as on Unix, and does not read the console in
  the file's place. `Color` is true only for a console with virtual
  terminal processing on, since any other shows the sequences as text.
- **What runs where.** A pull request's CI is Linux. The daily build
  (`daily.yml`, the step `full-suite`) runs every module's tests on
  macOS and on Windows runners, and of this module's those are the ones
  that need no terminal: `history_test.go` (`unix || windows`) and
  `portable_test.go` (every platform). So the history file's code, and
  what `IsTerminal`, `Color` and `New` answer for a file, are run on
  Windows and macOS once a day — and a test in those two files that
  assumes Linux turns the daily build red, which holds up a release
  (`scripts/release-gate.sh`).
- **The editor at a Windows console is run by no test**: `atTerminal`
  where there is a console, `terminalAt`, and `showsColor` at one. That
  code is compiled for every Windows target (`scripts/tiers.sh`), vetted,
  and linted (`lint-hosts`). Say so wherever the platform is claimed,
  and read a change to `editor_windows.go` twice.
- **A change here is run on macOS and Windows before it merges**, as
  `daily.yml` asks for terminal code: dispatch the daily build on the
  branch (`gh workflow run daily.yml --ref <branch>`) and read its
  `full-suite` legs.

## Tests

- The tests of the editor are Linux's (`//go:build linux`): they drive
  an editor through a pseudo-terminal (`pty_linux_test.go`, `screen`),
  which is where `/dev/ptmx` is. They are in the package, so that `mode`
  and the history's file interface can be tested directly. The coverage
  gate runs on Linux; the files for other platforms are not in its
  profile.
- The tests that need no terminal are for every platform they compile
  on (`history_test.go`, `portable_test.go`; see Platforms). In them a
  file's mode is asserted only where `keepsModes`, a file is given its
  mode with `os.Chmod` and not left to the process's mask (the tests
  pass under `umask 077`), and every file is closed before the test's
  directory is removed, which Windows insists on.
- `TestAHostsFileIsLeftTheKindItWas` holds `descriptor` to
  `SyscallConn`: `os.File.Fd` would make every later read of the host's
  file one that no deadline and no `Close` ends.
- **A test types a control key only at a prompt it has seen.** Until the
  editor has the terminal a key is the terminal's to deal with, which
  swallows a Ctrl-C. `screen.prompt` gives each read a prompt no read
  had before, and a test waits for it: readline draws a line's prompt
  again each time the line changes, so an earlier line's prompt proves
  nothing.
- **What is drawn must be read.** `newScreen` starts a goroutine that
  takes what the editor draws. With nothing reading, the terminal's
  buffer fills, readline blocks in a write, and `Close` waits on it for
  good. Run the tests with a timeout (`go test -timeout`), always.
- `settled` waits until no goroutine of readline's is left, by name, in
  the stacks: a count of goroutines is noisy.
- `TestALoopAtATerminal` runs the loop with the editor in the test
  process, and sends itself the interrupt. `TestAHostAtItsTerminal`
  runs the test binary again as a host whose controlling terminal the
  pseudo-terminal is, so that Ctrl-C is the terminal's own signal: the
  path a user's key takes.
- The tests pass under `-race` over repeated runs (`go test -race
  -count=30 .`), which is how the close race and the read after close
  were found. A change to `Close`, `ReadLine` or `mode` is run that way
  before it is committed.

## Known limits

Recorded, and told to the host's author in the package comment where
they are a host's to know.

- **A read that `Close` ended is left at the terminal** and takes what
  is typed next (`TestCloseEndsALineBeingTyped` pins it). readline's
  cancelable reader ends its own read and cannot end the one blocked in
  the terminal. A reader that could — one that waits on the terminal
  and on a wake-up pipe — would close the limit.
- Keys typed ahead and still in readline's buffer when an editor is
  closed leave readline's two goroutines parked.
- A terminal resized while a line is typed is drawn for at its old
  width until the line is entered.
- Ctrl-Z at the prompt does nothing: there is no suspend.
- Home and End work where the terminal sends the short sequences
  (`ESC [ H`, `ESC [ F`); Ctrl-A and Ctrl-E work everywhere.
- At a continuation prompt a line that begins with a slash is completed
  as a command; that is the loop's `Complete`, which is given the line
  and not the program it goes on.

## Upgrading readline

Each item above is a reading of v1.5.1. On a new version, before the
`go.mod` line changes:

- `Config.Init` still returns nil for every `Config` — the proof on the
  `//covergate:allow` line.
- The fields `Close` reaches (`Instance.Terminal`, `Terminal.KickRead`,
  `Instance.Config.Stdin`) are still there and still do what `Close`
  says of them; whether readline's own `Close` is now safe to call.
- `SaveHistory("")` still puts the history position at the end.
- The filter is still called for every key, the zero key among them.
- Ctrl-Z, the window-size handler and the division by the width: each
  is worked round here, and a fix upstream lets a line go.
- Run the tests under `-race` thirty times, before and after.
