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
  the engine goes on. `host.ExitCode` maps an error to a process status,
  `host.ErrorText` is its report with every character a terminal would
  act on escaped, and `host.Report` writes the one and returns the other.
  `New` returns the error of a set that failed as the set gave it.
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
  in time. Memory has no bound of its own: a host that must bound it runs
  programs in a process of its own.
- **Modules in files.** Every registry an engine builds carries the
  engine's parser, so a loader of module files the host installs — praxis
  has one, which reads a file as the host's policy allows — finds it
  there, and `import "./lib.boru"` runs. The parser is under
  `Limits.SourceBytes`: a module's file past the limit is refused as a
  source given to `Eval` is.
- **Nothing ambient.** An engine reads nothing from the environment and
  writes nothing to the process's streams: a program's input, output,
  modules and capabilities are the ones in the `Options`.
- **Arguments are data.** `Engine.Bind` hands a program a value under a
  name; `host.Quote` writes a Go string as a boru string literal for the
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
  `TestOneEnginePerGoroutine` checks under the race detector.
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
