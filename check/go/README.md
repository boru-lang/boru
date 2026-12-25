# boru check

The static check of [boru](https://github.com/boru-lang/boru): it runs a
program over the types of its values instead of the values, and reports
what would fail — a word called with arguments none of its signatures
takes, a word nothing defines, a function body that cannot return what it
declares — without running a word.

```
go get github.com/boru-lang/boru/check/go
```

The import path ends in `/go`, because the repository keeps a TypeScript
port beside the Go code; the package is `check`. It depends on
[core](https://pkg.go.dev/github.com/boru-lang/boru/core/go) alone.

## Use

Importing the package arms the kernel's check mode. A host checks a
program by putting its registry in check mode around an ordinary run:

```go
import _ "github.com/boru-lang/boru/check/go"

end := r.Check.Begin()
_, err := core.NewTop(r).Run(program)
end()
for _, d := range r.Check.Diagnostics {
	fmt.Println(d.Severity, d.Code, d.Row, d.Col, d.Detail)
}
```

Without the import the kernel still has check mode, but no pass to run in
it, and reports nothing a host can use. The package's `Example` checks a
call of a host word with the wrong type, and `go test` runs it.

A host word is checked by its signatures: their `Returns` stand for its
results. The package's exported functions are what a word library uses to
give its words a closer result type than that.

The whole language ([lang](https://pkg.go.dev/github.com/boru-lang/boru/lang/go))
runs this pass for `(*lang.Boru).Check`, and the `boru check` command for
files.

## Status

The module is at major version zero, and a release may change its API. It
needs Go 1.27 or newer. It checks a program the same way on 32-bit
platforms as on 64-bit ones: CI runs its tests as linux/386 binaries as
well, and builds them for linux/arm. It builds, with cgo off, for linux on
amd64, arm64, 386 and arm, darwin and windows on amd64 and arm64,
freebsd/amd64, js/wasm and wasip1/wasm, and CI compiles every package for
each (`scripts/tiers.sh`).

MIT licensed; see [LICENSE](https://github.com/boru-lang/boru/blob/main/LICENSE).
