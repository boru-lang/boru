# boru host

The embedding layer of [boru](https://github.com/boru-lang/boru): one
type, `Engine`, through which a Go program — a command-line tool, a REPL,
a service that runs scripts — offers the language to its users. A host
says which words a program has, declares words of its own, hands data in,
runs source text under limits it sets, and reads every failure as one
error type.

```
go get github.com/boru-lang/boru/host/go
```

The import path ends in `/go`, because the repository keeps a TypeScript
port beside the Go code; the package is `host`. It depends on
[core](https://pkg.go.dev/github.com/boru-lang/boru/core/go) (the
kernel), [parser](https://pkg.go.dev/github.com/boru-lang/boru/parser/go)
and [check](https://pkg.go.dev/github.com/boru-lang/boru/check/go) (the
static check), and on nothing outside the repository but what those three
carry: the decimal arithmetic
([apd](https://pkg.go.dev/github.com/cockroachdb/apd/v3)) and the reader
the parser is built on
([jsonic](https://pkg.go.dev/github.com/tabnas/jsonic/go)). The words a
program has are the host's choice, from the modules it links beside this
one.

## Use

```go
eng, err := host.New(host.Options{
	Install: []host.Set{basic.Register, pure.Register},
	Out:     os.Stdout,
	Limits:  host.Limits{Steps: 1_000_000, SourceBytes: 1 << 20},
	Check:   true,
})
if err != nil {
	return err
}

// A word of the host's own, declared in one line.
err = eng.Command("greet", host.Args(core.TString).Returns(core.TString),
	func(c *host.Call) error {
		name, err := core.AsString(c.Arg(0))
		c.Return(core.NewString("hello, " + name))
		return err
	})

// Text from outside is bound, never written into the source.
err = eng.Bind("user", core.NewString(os.Args[1]))

out, err := eng.Eval(ctx, `
	def twice fn [[n:Integer] [Integer] [n mul 2]]
	greet user
	twice 21
`)
if err != nil {
	os.Exit(host.Report(os.Stderr, err))
}
// core.ToNative(out[0]) is "hello, world"; core.ToNative(out[1]) is int64(42)
```

The package's `Example` is this program with the name fixed, and `go test`
runs it.

## Data in, results out

A command line's data reaches a program as values bound to names, and a
program's results leave as JSON, or as lines a person reads:

```go
// --arg name=text, --json name=<json>, --file name=path and
// --json-file name=path, wherever they stand among the arguments.
flags := host.Flags{ReadFile: os.ReadFile}
args, err := flags.Parse(os.Args[1:])
if err != nil {
	os.Exit(host.Report(os.Stderr, err))
}
// … build eng …
if err := flags.Bind(eng); err != nil {
	os.Exit(host.Report(os.Stderr, err))
}

out, err := eng.Eval(ctx, strings.Join(args, " "))
if asJSON {
	for _, v := range out {
		host.ToJSON(os.Stdout, v) // one line of JSON for each value
	}
} else {
	host.Print(os.Stdout, out...) // each value on a line, escaped for a terminal
}
os.Exit(host.Report(os.Stderr, err))
```

`tool --json 'order={"id":9007199254740993,"lines":[…]}' 'order.id add 1'`
gives `9007199254740994`: the program reads `order` as it reads a
definition of its own, and no text from the command line is ever read as
source.

- `host.FromJSON(r)` reads one JSON text as a value, and
  `host.JSONValues(r)` the texts of a stream (NDJSON, or texts that follow
  each other) one at a time. A map's keys stay in the order they are
  written. An integer is exact whatever its size — a BigInteger past 64
  bits, never a `float64` on the way. A number written with a fraction or
  an exponent is a Float, or the Integer a whole one in range is, which
  is the rule of the kernel's bridge (`core.FromNative`).
- It reads JSON strictly (RFC 8259). A key written twice in one map, a
  string that is not UTF-8, an escape that is half of a surrogate pair, a
  number past a Float's range and anything after the text are refused
  with `json_error`, which says the row and the column. Two bounds hold
  whatever the text: nesting deeper than `core.MaxValueDepth` (10,000)
  and an integer of more than 10,000 digits are refused with
  `evaluation_limit`. The size of a text is not bounded: for input you
  do not trust, bound the reader (`io.LimitReader`).
- `host.ToJSON(w, v)` writes a value as one line of JSON, keys in the
  map's order, integers in full, and control characters escaped (DEL and
  U+0080 to U+009F too, which JSON allows raw and a terminal acts on). A
  Float always has a fraction or an exponent (`2.0`), as boru writes
  one. What is not data — a function, a type, an XML element — is refused
  with `unsupported` and the place in the value (`at ["items"][2]`), and
  so are NaN, an infinity and text that is not UTF-8. Nothing is written
  unless all of it can be. For JSON a person reads, indent the line with
  `json.Indent`.
- `host.Print(w, values...)` writes each value on a line as the language
  writes it, strings quoted and every character a terminal would act on
  escaped.
- `Flags.Parse` reads `--arg` and `--json` always, and `--file` and
  `--json-file` only when the host gave a `ReadFile`: nothing is read
  from the disk unless the host says how, and a reader with rules of its
  own keeps them. A host with a flag package registers
  `flags.Arg()`, `flags.JSON()`, `flags.File()` and `flags.JSONFile()`
  with it — each is a `flag.Value`, and a pflag `Value` — under the names
  it likes. A tool whose own `--json` switch means "print JSON" does
  that, and gives the binding flag another name (jq calls it
  `--argjson`).

On 10,000 records (1.3 MB) on linux/amd64, `FromJSON` takes about two
thirds of the time `json.Unmarshal` takes to decode into an `any`, and
about half of what `json.Unmarshal` followed by `core.FromNative` takes;
`ToJSON` takes about two thirds of `json.Marshal`'s time. The benchmarks
are in the package (`go test -run '^$' -bench JSON -benchmem`).

## A session, and a REPL

`Engine.Session` starts a conversation with an engine, a line at a time.
What a line defines stays for the next, and a line is a transaction: one
that is refused, fails or is cancelled leaves no definition behind.

```go
s := eng.Session(host.SessionOptions{KeepStack: true})
s.Eval(ctx, `1 2`)             // 1 2
s.Eval(ctx, `add`)             // 3: the stack is kept
s.Eval(ctx, `def x 10 nosuch`) // an error: x is not defined after it
```

- `Session.Cancel` ends the line that is running, from any goroutine: a
  signal handler calls it for Ctrl-C.
- `Session.Unfinished` says whether a source ends inside a structure a
  further line could close, `Session.Complete` lists the names a line
  could go on with — words, definitions, types, and after a dot the
  members of a module or a map — and `Engine.Lookup` reads a name without
  running anything.
- What a line did beyond the engine is done: what it printed is printed,
  and a file it wrote is written.

Package [`repl`](https://pkg.go.dev/github.com/boru-lang/boru/host/go/repl)
is the loop over a session, on a reader and a writer: prompts, programs
over several lines, the commands `/help`, `/quit`, `/stack` and
`/describe` beside the host's own, and scripts from a pipe.

```go
loop, err := repl.New(eng.Session(host.SessionOptions{}), repl.Options{
	In:     os.Stdin,
	Out:    os.Stdout,
	Err:    os.Stderr,
	Script: !interactive, // no prompt, and the first error ends it
})
// handle err
os.Exit(loop.Run(ctx))
```

It links nothing beyond this module and the kernel, and has no line
editing or history of its own: it reads through an `Editor`, an interface
of one method, and a terminal layer gives it one. `repl.Lines(in, out)`
is the editor the loop makes when it is given none — a line of the reader
at each call, the prompt written first — for a host whose own editor
wraps it: to end the lines at a word of its own, say, or to read a
terminal when there is one and a pipe when there is not. The module
[`host/term`](../term/go/README.md) is that layer — a line that can be
changed before it is entered, a history kept in a file, completion on
Tab, colour, and Ctrl-C for the line that is running — and a module of
its own because it links a line-editing library, which this one does
not.

## The sets a program has

The zero `Options` are the bottom of the stack: the kernel's values and no
word at all. `Install` lists the sets of words a program has, and every
library of words installs itself as one:
[basic](https://pkg.go.dev/github.com/boru-lang/boru/basic/go) is
definitions, functions and control flow;
[pure](https://pkg.go.dev/github.com/boru-lang/boru/pure/go) adds the
words that compute and reach nothing outside the run;
[praxis](https://pkg.go.dev/github.com/boru-lang/boru/praxis/go) adds
the words with effects, each behind a capability the host grants
(`Options.Grant`). The guide
[Building a CLI on boru](https://github.com/boru-lang/boru/blob/main/examples/README.md)
builds one tool at each level.

## What a host should know

- **One error type.** Every error `Eval` and `Check` return is a
  `*core.BoruError`, with a code, a position and a report that draws the
  source line. An error a word's Go code returned without a code becomes
  one (`host_error` for a host's own word, `runtime_error` for any other),
  placed at the word that failed, and `Unwrap` reaches the word's error,
  as it reaches `context.Canceled` from a run the host ended. Where such
  an error wraps a boru error, as `import module` wraps what its body
  raised, the code is that error's. A handler that panics fails its call;
  the engine goes on. The report draws the line the failed word is on,
  in the source that has it: for a word in a function an earlier source
  defined, an earlier line of a session, that source and not the one
  that was running. `host.ExitCode` maps an error to a process status,
  `host.ErrorText` is its report with every character a terminal would
  act on escaped, and `host.Report` writes the one and returns the other.
  `host.ErrorTextColor` and `host.ReportColor` are the same report in the
  kernel's colours, for a stream the host has found to be a terminal that
  shows them (`term.Color`, in the terminal module).
  `New` returns the error of a set that failed as the set gave it. The
  package's own codes are `host_error` and `json_error`.
- **The static check.** With `Options.Check`, a source the check refuses
  is not run at all, and its error is marked `host.ErrRefused`.
  `Engine.Check` runs the check alone. The check does not run the
  program: no word's Go code is called for it, except in the body of a
  module the program imports, which the check loads to know what it
  exports — there a host word that gives nothing back is not called, and
  one that gives a value back is told the call is modelled
  (`Call.Modelled`).
- **Limits and cancellation.** `Limits` bound one evaluation's steps, its
  nesting and its source's size; the context passed to `Eval` bounds it
  in time. `Limits.Stack`, `ScopeSteps` and `Tape` move the kernel's own
  guards — the stack nested runs may hold, the steps one scope may take,
  the growth of a run's tape — and `Options.Warn` hears the kernel's
  warnings as a tape nears its ceiling. Every limit holds in a module's
  body as in the program. Memory has no bound of its own: a host that
  must bound it runs programs in a process of its own.
- **IDs that repeat.** With `Options.Seed`, a program is given the same
  IDs — a process's, a timer's, a handle's, a symbol's — on every run,
  for a test or a transcript that shows them.
- **Modules in files.** Every registry an engine builds carries the
  engine's parser, so a loader of module files the host installs — praxis
  has one, which reads a file as the host's policy allows — finds it
  there, and `import "./lib.boru"` runs. The parser is under
  `Limits.SourceBytes`: a module's file past the limit is refused as a
  source given to `Eval` is. A module a set brings with it, as the
  language's own written in boru are, is not a source of the program's
  and is not counted.
- **Nothing ambient.** An engine reads nothing from the environment and
  writes nothing to the process's streams: a program's input, output,
  modules and capabilities are the ones in the `Options`.
- **Arguments are data.** `Engine.Bind` hands a program a value under a
  name, and `host.Flags` are the command-line flags that do it;
  `host.Quote` writes a Go string as a boru string literal for the
  source a host has to assemble all the same. The static check knows
  bound data as it is, and a type a program defined, or data of such a
  type, by the type's name; a host word's `Spec` may name such a type
  too. Any other bound value — a function, a list with a value of a
  program's type in it — it leaves to the run. A bound type with no name
  of its own it takes where `make` and `is` take a type, and nowhere
  else: a program that defines the type under a name makes it one the
  check knows.
- **One engine per goroutine.** An engine is not safe for concurrent use.
  Two engines share nothing a program can write, which
  `TestOneEnginePerGoroutine` checks under the race detector. A session
  is its engine's; `Session.Cancel` alone may be called from another
  goroutine.
- **A host word may evaluate on its own engine**, as the program runs:
  the source runs inside the run in progress, under the same limits, and
  on a session it is a line within the line — undone on its own if it
  fails, and with the line it is in if that fails. During a static check
  an engine evaluates nothing, and refuses.
- **A session's line costs a snapshot.** To take a failed line back, a
  session notes the engine's names, types and modules before each line:
  about 35 µs with the pure words installed, on top of the line's own
  run. `Engine.Eval` takes nothing back and pays nothing.
- **What it costs.** The package links the static check: a stripped
  binary built on the kernel and the parser alone grows by about 350 KB,
  and one that links the pure words, which link the check already, by 70
  to 100 KB. With `Options.Check`, the check has a registry of its own,
  built as the program's is, so a checked run costs a second registry and
  a pass over the program: up to 0.6 ms for the tier examples. A
  set that is slow to install is installed twice; do its slow work once,
  outside the set, as the tier-4 example loads its policy.

## Status

The module is at major version zero, and a release may change its API. It
needs Go 1.27 or newer. It builds, with cgo off, for linux on amd64,
arm64, 386 and arm, darwin and windows on amd64 and arm64, freebsd/amd64,
js/wasm and wasip1/wasm, and CI compiles every package for each
(`scripts/tiers.sh`); CI also runs its tests as linux/386 binaries.

MIT licensed; see [LICENSE](https://github.com/boru-lang/boru/blob/main/LICENSE).
