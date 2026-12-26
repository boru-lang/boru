// Package host is the embedding layer of boru: one type, [Engine], through
// which a Go program — a command-line tool, a REPL, a service that runs
// scripts — offers the language to its users. A host says which words a
// program has, declares words of its own, hands data in, runs source text
// under limits it sets, and reads every failure as one error type.
//
// # An engine
//
// [New] builds an engine from [Options]. The zero Options are the bottom of
// the stack: the kernel's values and no word at all, output discarded, no
// input, no module, no limit, no capability. A host adds what it means to
// offer, as sets ([Set]) — every library of words installs itself as one:
//
//	eng, err := host.New(host.Options{
//		Install: []host.Set{basic.Register, pure.Register},
//		Out:     os.Stdout,
//		Limits:  host.Limits{Steps: 1_000_000, SourceBytes: 1 << 20},
//		Check:   true,
//	})
//	// handle err
//	out, err := eng.Eval(ctx, `def twice fn [[n:Integer] [Integer] [n mul 2]]  twice 21`)
//	// core.ToNative(out[0]) is int64(42)
//
// The sets a host lists are the language its programs have. The base
// language (github.com/boru-lang/boru/basic/go) is definitions, functions
// and control flow; pure (github.com/boru-lang/boru/pure/go) adds the words
// that compute and reach nothing outside the run; praxis
// (github.com/boru-lang/boru/praxis/go) adds the words with effects —
// printing, files, the network — each behind a capability the host grants
// (Options.Grant). The guide "Building a CLI on boru"
// (examples/README.md in the repository) builds one tool at each level.
//
// # Words of the host's own
//
// [Engine.Command] declares a word in one line: its name, the shape of its
// call ([Args], with [Spec.Returns], [Spec.Quote] and [Spec.Optional]), and
// the Go function that runs it, which reads its arguments and gives its
// results through a [Call]:
//
//	err := eng.Command("greet", host.Args(core.TString).Returns(core.TString),
//		func(c *host.Call) error {
//			name, err := core.AsString(c.Arg(0))
//			c.Return(core.NewString("hello, " + name))
//			return err
//		})
//
// A host word is called in the forward form, its arguments written after
// it in the order of its Spec (`greet "world"`); an argument not written
// there is taken from the value stack (`"world" greet`). One argument may
// be optional — an options map written last, a query written first.
//
// # Data in, results out
//
// [Engine.Bind] gives a program a host value under a name. It is how text
// from outside — a command-line argument, a line of a file, a field of a
// request — reaches a program: as a value, which is never read as source.
// [Flags] are the command-line flags that do it, in the manner of jq
// --arg: `--arg name=text`, `--json name=<json>`, `--file name=path` and
// `--json-file name=path`. [Flags.Parse] takes them off a command line,
// or a host registers them with its own flag package, under the names it
// likes; a file is read only by the function the host gives. [Quote]
// writes a Go string as a boru string literal, for the source a host has
// to assemble from text all the same.
//
// [FromJSON] reads a JSON text straight to a value: a map's keys stay in
// the order they are written, and an integer is exact whatever its size.
// It reads JSON strictly — a key written twice in one map is refused, and
// so is text that is not UTF-8 — and under two bounds, on how deep a text
// nests and how long an integer is. [JSONValues] reads the texts of a
// stream one after another. [ToJSON] writes a value as a line of JSON,
// which is what a --json flag prints, and refuses a value that is not
// data rather than write its text. [Print] writes results as a person
// reads them, a value to a line, with every character a terminal would
// act on escaped. The kernel's [core.FromNative] and [core.ToNative]
// carry Go data to and from values.
//
// # One error type
//
// Every error [Engine.Eval] and [Engine.Check] return is a
// [*core.BoruError], so errors.As always finds one, with a code
// (undefined_word, signature_error, evaluation_limit, cancelled, and the
// rest), a position in the source, and a report that draws the source
// line. Text given as JSON that is not JSON is a json_error, placed in
// that text. An error a word's Go code returned without a code becomes one
// here: host_error for a host's own word, runtime_error for any other,
// placed at the word that failed, with the word's error behind it for
// Unwrap. Where such an error wraps a boru error — `import module` wraps
// what its body raised — the code is that error's, and the wrapper's words
// stay in front of the detail. A handler that panics fails its call with
// host_error, and the engine goes on. Unwrap also reaches context.Canceled
// and context.DeadlineExceeded from a run its host ended.
//
// The report draws the line the failed word is on, in the source that has
// it: for a word in a function that an earlier source defined — an earlier
// line of a session — that is the earlier source, not the one that was
// running.
//
// [ExitCode] maps an error to a process status, [ErrorText] is its report
// with every character a terminal would act on escaped, and [Report]
// writes the one and returns the other. [ErrorTextColor] and [ReportColor]
// are the same report in the kernel's colours, for a terminal the host
// has found to show them. They take any error: [New] returns
// the error of a set that failed as the set gave it, which need not be a
// boru error, and a declaration [Engine.Command] or [Engine.Bind] refuses
// is a boru error with a code.
//
// # The static check
//
// With Options.Check, each source is checked before it runs, and a source
// the check refuses is not run at all: Eval returns the check's first
// error, marked [ErrRefused]. [Engine.Check] runs the check alone, and
// [Engine.Diagnostics] returns what the last check found, warnings
// included. The check types a host word by its Spec, and knows the
// definitions of the sources evaluated before. A bound name it knows by
// its value where that is data, and a type a program defined by the type's
// name; [Engine.Bind] says what it knows of any other value.
//
// The check does not run the program: no word's Go code is called for it.
// The one exception is a module the program imports, whose body the check
// has to load to know what it exports. There a host word that gives nothing
// back is not called, and one that gives a value back is called and told so
// ([Call.Modelled]); such a body's output goes nowhere, and it has no input
// to read.
//
// # A session
//
// A [Session] is a conversation with an engine, a line at a time
// ([Engine.Session]): what a REPL, a notebook or a service that takes a
// program in pieces is built on. What a line defines stays for the next,
// and a line is a transaction: one that is refused, fails or is cancelled
// leaves no definition behind, for the program or for the static check.
// With SessionOptions.KeepStack the values a line leaves are the stack the
// next line starts with, as on a calculator. [Session.Cancel] ends the
// line that is running, from any goroutine. [Session.Unfinished] says
// whether a source could go on over another line, [Session.Complete] lists
// the names a line could go on with — words, definitions, types, the
// members of a module — and [Engine.Lookup] reads one.
//
// Package repl (github.com/boru-lang/boru/host/go/repl) is the loop over a
// session: prompts, commands, programs over several lines, and scripts
// from a pipe, with the status for the process. The terminal — a line
// editor with a history and completion, colour, Ctrl-C for the line that
// is running — is a module of its own, github.com/boru-lang/boru/host/term/go,
// because it links a line-editing library and this module links none.
//
// # Limits and cancellation
//
// [Limits] bound one evaluation: its steps, counted across every nested run
// and every module body; how deep its runs may nest; how long a source may be,
// the program's and that of a module's file, which a loader reads with the
// parser the engine gives every registry it builds. Past a limit the run ends
// with evaluation_limit. The context passed to Eval bounds the run in time:
// once it is done the run takes no more steps and ends with cancelled. A
// handler that waits on something other than a step — the network, a timer —
// watches [Call.Context]. Memory has no bound of its own; a host that must
// bound it runs programs in a process of its own, under the system's limit.
//
// Three more move the kernel's own guards, for a host whose programs need
// more room or less: Limits.Stack, the stack that nested runs may hold
// between them; Limits.ScopeSteps, the steps one scope of a program may
// take; and Limits.Tape, the growth of a run's tape. Options.Warn hears the
// kernel's warnings as a tape nears its ceiling. Every limit holds in a
// module's body as in the program that imports it.
//
// With Options.Seed a program is given the same IDs on every run.
//
// # Nothing ambient
//
// An engine reads nothing from the environment and writes nothing to the
// process's streams. A program's input and output are the streams in the
// Options; its modules are the ones Options.Modules resolves; its
// capabilities are the ones Options.Grant installs. A panic in a word is an
// error of the run, never the end of the process.
//
// # Concurrency
//
// An Engine is not safe for concurrent use: an evaluation writes the
// engine's definitions at every step, so one goroutine uses an engine at a
// time. Two engines share nothing a program can write, so a host that runs
// programs on several goroutines gives each an engine of its own;
// TestOneEnginePerGoroutine holds the package to that under the race
// detector. A [Session] is its engine's, under the same rule, but for
// [Session.Cancel], which any goroutine may call at any time. A [Flags]
// holds the values it was given, and is one goroutine's at a time as
// well. The package's functions ([Quote], [ExitCode], [ErrorText],
// [ErrorTextColor], [Report], [ReportColor], [FromJSON], [JSONValues],
// [ToJSON], [Print]) keep no state and are safe to call from any
// goroutine.
//
// A handler may evaluate on the engine that is running it, on the
// goroutine it was called on. The source runs inside the run in progress
// and counts against its limits, and on a session it is a line within the
// line ([Session]). The one time an engine evaluates nothing is during a
// static check, where a handler is called only as a module is loaded
// ([Call.Modelled]): an evaluation asked for there is refused with a
// host_error.
//
// # Stability
//
// The module is at major version zero, and a release may change its API.
// It needs Go 1.27 or newer. It links the kernel — the interpreter, the
// parser and the static check — and no other part of boru, and carries no
// module from outside the repository beyond the kernel's own: its decimal
// arithmetic (github.com/cockroachdb/apd/v3) and the reader its parser is
// built on (github.com/tabnas/jsonic/go, with tabnas's json and parser).
// It builds, with cgo off, for linux on amd64, arm64, 386 and arm, darwin
// and windows on amd64 and arm64, freebsd/amd64, js/wasm and wasip1/wasm.
package host
