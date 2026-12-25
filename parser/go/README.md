# boru parser

Turns [boru](https://github.com/boru-lang/boru) source text into the
values the kernel ([core](https://pkg.go.dev/github.com/boru-lang/boru/core/go))
runs.

```
go get github.com/boru-lang/boru/parser/go
```

The import path ends in `/go`, because the repository keeps a TypeScript
port beside the Go code; the package is `parser`.

## Use

```go
program, err := parser.Parse(`greet "world"`)
if err != nil {
	return err // a *core.BoruError: its Code, and its Row and Col where it can tell
}
out, err := core.NewTop(r).Run(program)
```

`r` is a `*core.Registry` holding the words the program may use — the
host's own, the base language's
([basic](https://pkg.go.dev/github.com/boru-lang/boru/basic/go)), or the
whole language's ([lang](https://pkg.go.dev/github.com/boru-lang/boru/lang/go),
which parses for you). The parser knows no vocabulary, so a host's words
need nothing from it. The package's `Example` is the whole path from a
registry to a result, and `go test` runs it.

## What a host can count on

- **Refusals, not crashes.** Text that is not boru is refused with
  `syntax_error`, text that ends inside a structure it opened with
  `unfinished_input` (`IsUnfinished` tells it, so a prompt can read
  another line), and source nested past 10,000 levels with
  `evaluation_limit`.
- **One error type.** Every error `Parse` returns is a `*core.BoruError`
  with a code, so `errors.As` always finds one. A refusal in a template
  string's `${…}` hole is the hole's program's own, with a note that says
  so.
- **Concurrent use.** `Parse` may be called from several goroutines at
  once: each call takes a parser of its own from a pool.

## Status

The module is at major version zero, and a release may change its API. It
needs Go 1.27 or newer. It reads a program the same way on 32-bit
platforms as on 64-bit ones: CI runs its tests as linux/386 binaries as
well, and builds them for linux/arm. It builds, with cgo off, for linux on
amd64, arm64, 386 and arm, darwin and windows on amd64 and arm64,
freebsd/amd64, js/wasm and wasip1/wasm, and CI compiles every package for
each (`scripts/tiers.sh`). Its grammar is built on the
[tabnas](https://github.com/tabnas) parser family; the language is
documented in the repository's
[tutorial](https://github.com/boru-lang/boru/blob/main/TUTORIAL.md) and
[reference](https://github.com/boru-lang/boru/blob/main/REFERENCE.md).

MIT licensed; see [LICENSE](https://github.com/boru-lang/boru/blob/main/LICENSE).
