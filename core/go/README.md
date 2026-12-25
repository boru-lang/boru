# boru core

The kernel of [boru](https://github.com/boru-lang/boru), a concatenative
language for querying and shaping data: values and types, the signatures
that say how a word takes its arguments, the registry that holds a
program's words and bindings, and the step loop that runs a program.

```
go get github.com/boru-lang/boru/core/go
```

The import path ends in `/go`, because the repository keeps a TypeScript
port beside the Go code; the package is `core`.

## Where it sits

A Go program takes as much of the language as it needs:

| module | gives a program | modules from outside boru |
|---|---|---|
| **core** | literals, lists, maps, groups, and the host's own words | `cockroachdb/apd` |
| [parser](https://pkg.go.dev/github.com/boru-lang/boru/parser/go) | source text to values | the tabnas parser family |
| [basic](https://pkg.go.dev/github.com/boru-lang/boru/basic/go) | definitions, functions, generics, `if` `case` `for` `while` `do`, stack words | `tabnas/parser` |
| [check](https://pkg.go.dev/github.com/boru-lang/boru/check/go) | the static check | none beyond core's |
| [lang](https://pkg.go.dev/github.com/boru-lang/boru/lang/go) | the whole language and its modules | many |

## A first program

```go
r, err := core.NewRegistry()
if err != nil {
	return err
}
r.RegisterNativeFunc(core.NativeFunc{
	Name: "greet",
	Signatures: []core.Signature{{
		Args:       []*core.Type{core.TString},
		Returns:    []*core.Type{core.TString},
		BarrierPos: -1,
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			name, err := args[0].AsConcreteString()
			if err != nil {
				return nil, err
			}
			return []core.Value{core.NewString("hello, " + name)}, nil
		}),
	}},
})
if err := r.Err(); err != nil {
	return err
}
r.InitRootContext()
r.MarkReady()

// `greet "world"`, written as values; the parser makes the same from source.
out, err := core.NewTop(r).Run([]core.Value{core.NewWord("greet"), core.NewString("world")})
// core.ToNative(out[0]) == "hello, world"
```

This is the package's `Example`, which `go test` runs. For a whole
program on the kernel, [calc](https://github.com/boru-lang/boru/tree/main/calc/go)
is a small calculator, REPL included, built on core and the parser alone.

## What a host can count on

- **Bounded runs.** A run meets its step limit, its tape's growth, the
  nesting of evaluations and of values as an error with a code, not as a
  crash. Memory has no bound of its own: run untrusted programs in a
  process of their own, under the system's limit.
- **Runs a host can stop.** `Engine.RunContext` runs a program under a
  `context.Context`. Cancelled, or past its deadline, the run ends
  within a millisecond with the error code `cancelled`, and
  `errors.Is(err, context.Canceled)` (or `context.DeadlineExceeded`)
  holds. A wait on a mailbox ends with it too. A word of the host's own
  that waits reads the run's context with `Registry.RunContext`, and
  ends the run with `Registry.RunCancelled`; one whose wait cannot be
  given a context, a read on a socket, has it interrupted with
  `Registry.OnRunEnd`.
- **Quiet unless told.** The kernel reads nothing from the environment
  and writes nothing to the process's streams. A registry's `Output` and
  `ErrOutput` discard what a program writes, and its `Input` is empty,
  until the host passes streams of its own; the kernel's warnings (a
  run's tape nearing its ceiling) go to the `Warn` hook, or nowhere.
- **Setup that reports itself.** `Err` reports every registration that
  failed, not only the first, and `InitRootContext` may be called again
  without harm. The global type table takes a host's types while the
  process starts — in a package-level variable or an init function — and
  refuses a registration once a program has run, since programs read it
  without a lock.
- **Reproducible IDs.** `SeedIDs` gives a registry an ID stream of its
  own: the IDs a program sees — a pid, a timer, a handle, a class — are
  the same for the same program and seed, and seeding one registry moves
  no other's.
- **Go data in and out.** `FromNative` and `ToNative` carry Go data into a
  program and its results back; a Go map's keys come in sorted order, so
  the same data gives the same value every time.
- **One registry per goroutine.** A registry is not safe for concurrent
  use. Two registries share nothing a run writes, which
  `TestOneRegistryPerGoroutine` checks under the race detector.

## Status

The module is at major version zero: its exported surface is the kernel's
own, large, and may change in any release. It needs Go 1.27 or newer. It
answers a program the same way on 32-bit platforms as on 64-bit ones: CI
runs its tests as linux/386 binaries as well, and builds them for
linux/arm. It builds, with cgo off, for linux on amd64, arm64, 386 and
arm, darwin and windows on amd64 and arm64, freebsd/amd64, js/wasm and
wasip1/wasm, and CI compiles every package for each (`scripts/tiers.sh`).

The language itself is documented in the repository:
[tutorial](https://github.com/boru-lang/boru/blob/main/TUTORIAL.md),
[reference](https://github.com/boru-lang/boru/blob/main/REFERENCE.md),
[explanation](https://github.com/boru-lang/boru/blob/main/EXPLANATION.md).

MIT licensed; see [LICENSE](https://github.com/boru-lang/boru/blob/main/LICENSE).
