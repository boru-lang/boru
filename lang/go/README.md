# boru lang

The whole of [boru](https://github.com/boru-lang/boru), a concatenative
language for querying and shaping data: every word, the loadable modules
(`boru:io`, `boru:net`, `boru:math-util` and the rest), the static check,
and the entry points a Go program uses to run boru source.

```
go get github.com/boru-lang/boru/lang/go
```

The import path ends in `/go`, because the repository keeps a TypeScript
port beside the Go code; the package is `lang`.

## Use

```go
b, err := lang.New()
if err != nil {
	return err
}
out, err := b.Run(`
def fact fn [[n:Integer] [Integer] [if (n lte 1) [1] [n mul (fact (n sub 1))]]]
fact 10
`)
// out is []any{int64(3628800)}
```

`Run` hands back integers and strings as Go values and anything else as
its printed text; `RunInterpValues` hands back the values, and
[`core.ToNative`](https://pkg.go.dev/github.com/boru-lang/boru/core/go#ToNative)
turns one into Go data. `Check` reads a program without running it and
reports what would fail, and where. `Register` adds a word written in Go.
The package's examples show each of these, and `go test` runs them.

## What a host should know

- **Give programs you did not write a policy.** With none, every word
  runs with the access the process has: the file words, `fetch` and the
  SQLite words among them. `lang.New(lang.Options{Policy: p})`, with `p`
  from `policy.Load("sandbox")` (or `"compute"`, `"read-only"`, or a
  profile of your own; the package is
  [`praxis/go/policy`](https://pkg.go.dev/github.com/boru-lang/boru/praxis/go/policy)),
  confines them. The environment and the terminal
  are the other way round: a program reads no environment variable
  unless `Options.Env` hands it a view, and learns nothing of the
  terminal unless `Options.Streams` installs a probe.
- **Bounded runs.** A run meets its step limit (`Options.Steps`), its
  tape's growth (`Options.Tape`) and the kernel's counts of nesting and
  depth as an error with a code, not as a crash. Memory has no bound of
  its own: run untrusted programs in a process of their own, under the
  system's limit.
- **Runs a host can stop.** `RunContext` runs a program under a
  `context.Context`. Cancelled, or past its deadline, the run ends
  within a millisecond with the error code `cancelled`, and
  `errors.Is(err, context.Canceled)` (or `context.DeadlineExceeded`)
  holds. A program waiting in `sleep`, on a mailbox, for the terminal's
  next event or on the network — `fetch`, a socket's connect, accept,
  receive and send, a codec `call` — is woken by it. What the run
  leaves running is its work, and ends with it too: an interval stops
  ticking, and a server the run started closes. A read of standard
  input (`IO.read-line`, `IO.read`) is not woken: it waits for its
  line, or for the input to end.
- **One instance per goroutine.** An instance is not safe for concurrent
  use. Instances share nothing a program writes, which
  `TestOneInstancePerGoroutine` checks under the race detector.
- **Size.** The module brings in an HTTP client, SQLite (the pure-Go
  `modernc.org/sqlite`) and the parsers of a dozen data formats, so a
  binary that links it is large. A host that needs less of the language
  takes less of it: [core](https://pkg.go.dev/github.com/boru-lang/boru/core/go)
  alone, or with [basic](https://pkg.go.dev/github.com/boru-lang/boru/basic/go)
  and [check](https://pkg.go.dev/github.com/boru-lang/boru/check/go).

## Status

The module is at major version zero, and a release may change its API. It
needs Go 1.27 or newer, and builds, with cgo off, for linux/amd64 and
linux/arm64, darwin and windows on amd64 and arm64, freebsd/amd64 and
js/wasm; CI compiles every package for each (`scripts/tiers.sh`). It does
not build for linux/386 or linux/arm, where `github.com/voxgig/struct/go`,
which `github.com/voxgig/udk/go` requires behind the API words of
[praxis/sdk](https://pkg.go.dev/github.com/boru-lang/boru/praxis/sdk/go),
does not compile, nor for wasip1/wasm, where `modernc.org/libc`, behind
the SQLite driver of
[praxis/sqlite](https://pkg.go.dev/github.com/boru-lang/boru/praxis/sqlite/go),
has no files. Every library module below it but those two builds for all
three.

The language itself is documented in the repository:
[tutorial](https://github.com/boru-lang/boru/blob/main/TUTORIAL.md),
[reference](https://github.com/boru-lang/boru/blob/main/REFERENCE.md),
[explanation](https://github.com/boru-lang/boru/blob/main/EXPLANATION.md).

MIT licensed; see [LICENSE](https://github.com/boru-lang/boru/blob/main/LICENSE).
