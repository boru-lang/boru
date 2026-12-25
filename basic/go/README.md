# boru basic

The base language of [boru](https://github.com/boru-lang/boru):
definitions, functions, generics, the control words (`if`, `case`, `for`,
`while`, `do`) and the stack words, and, in a package of their own, the
predefined content types — the time family, resources and entities, and
the structured scalars such as e-mail addresses and URLs.

```
go get github.com/boru-lang/boru/basic/go
```

The import path ends in `/go`, because the repository keeps a TypeScript
port beside the Go code; the package is `basic`, and the content types are
the package `content` at `github.com/boru-lang/boru/basic/go/content`. It
depends on [core](https://pkg.go.dev/github.com/boru-lang/boru/core/go),
and a host parses source with
[parser](https://pkg.go.dev/github.com/boru-lang/boru/parser/go).

## Use

```go
r, err := core.NewRegistry()
if err != nil {
	return err
}
if err := basic.Register(r); err != nil {
	return err
}
// …the host's own words, registered as with core alone…
r.InitRootContext()
r.MarkReady()

program, err := parser.Parse(`
def speed fn [[fast:Boolean] [String] [if fast ["fast"] ["slow"]]]
def first (speed false)
[first (speed true)]
`)
out, err := core.NewTop(r).Run(program)
// core.ToNative(out[0]) is []any{"slow", "fast"}
```

The package's `Example` is this program, and `go test` runs it. The base
language has no arithmetic, string or collection words: the whole
language ([lang](https://pkg.go.dev/github.com/boru-lang/boru/lang/go))
has those.

The words come in four sets, `InstallStack`, `InstallDefinitions`,
`InstallGenerics` and `InstallControl`, which a host may install alone,
together or in any order; `Register` installs all four. The content types
are a fifth set, in their own package, and `Register` does not install
them. A host that wants them links the package and installs it beside the
words:

```go
if err := basic.Register(r); err != nil {
	return err
}
if err := content.Install(r); err != nil {
	return err
}
```

The `content` package's `Example` makes an e-mail address that way.

## What a host should know

- **Linking.** The words link no network code, so a binary built on core,
  the parser and `basic` is statically linked even when cgo is on (the
  default on most systems). The structured scalars in `content` import
  `net`, `net/mail` and `net/url` to validate what they hold (they only
  parse: nothing here opens a connection), so a binary that links
  `content` is dynamically linked when cgo is on. Build that one with
  `CGO_ENABLED=0` for a static binary.
- **One registry per goroutine**, as with core: a registry is not safe
  for concurrent use, and two registries share nothing a run writes.

## Status

The module is at major version zero, and a release may change its API. It
needs Go 1.27 or newer. It answers a program the same way on 32-bit
platforms as on 64-bit ones: CI runs its tests as linux/386 binaries as
well, and builds them for linux/arm. It builds, with cgo off, for linux on
amd64, arm64, 386 and arm, darwin and windows on amd64 and arm64,
freebsd/amd64, js/wasm and wasip1/wasm, and CI compiles every package for
each (`scripts/tiers.sh`).

MIT licensed; see [LICENSE](https://github.com/boru-lang/boru/blob/main/LICENSE).
