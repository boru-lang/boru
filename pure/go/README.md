# boru pure

The pure words of [boru](https://github.com/boru-lang/boru): the words
that compute an answer from their arguments and change nothing outside the
run. So far, the Boolean words and the comparison words.

```
go get github.com/boru-lang/boru/pure/go
```

The import path ends in `/go`, like the repository's other modules; the
package is `pure`. It depends on
[core](https://pkg.go.dev/github.com/boru-lang/boru/core/go) and
[check](https://pkg.go.dev/github.com/boru-lang/boru/check/go), and a
host parses source with
[parser](https://pkg.go.dev/github.com/boru-lang/boru/parser/go).

## The rule

Every word here computes from its arguments and the engine's state only.
None touches a file, an environment variable, the clock, a source of
randomness, a socket, a process, a terminal or a stream, or state shared
across the Go process. That holds for every word the module will ever
have: a word that has to act on the world belongs elsewhere.
`make purity-gate` holds the module to it — what it requires, what its
packages import and link, and what they call — on every pull request.

## Use

```go
r, err := core.NewRegistry()
if err != nil {
	return err
}
if err := pure.Register(r); err != nil {
	return err
}
// …the host's own words, registered as with core alone…
r.InitRootContext()
r.MarkReady()

program, err := parser.Parse(`(3 lt 5) and ("b" gt "a")`)
out, err := core.NewTop(r).Run(program)
// core.Canon(out) is "true"
```

The package's `Example` is this program, and `go test` runs it.

The words come in sets, `InstallBoolean` (`not`, `and`, `or`,
`otherwise`, `xor`, `any`, `all`) and `InstallComparison` (`lt`, `gt`,
`lte`, `gte`, `cmp`, `tcmp`, `eq`, `neq`, `deq`, `between`), which a host
may install alone, together or in any order; `Register` installs them
all. A host that wants definitions, functions and control as well
installs [basic](https://pkg.go.dev/github.com/boru-lang/boru/basic/go)
beside them.

## What a host should know

- **Linking.** The module requires no third-party module the kernel does
  not and links no network code, so a binary built on core, the parser
  and `pure` is statically linked even when cgo is on.
- **One registry per goroutine**, as with core: a registry is not safe
  for concurrent use, and two registries share nothing a run writes.

## Status

The module is filled by slices, and the Boolean and comparison words are
the first. The language's other computation words — arithmetic,
strings, lists, maps, access, types and conversion, sorting — are in
[lang](https://pkg.go.dev/github.com/boru-lang/boru/lang/go) until their
slices move them here. The module is at major version zero, and a release
may change its API. It needs Go 1.27 or newer.

MIT licensed; see [LICENSE](https://github.com/boru-lang/boru/blob/main/LICENSE).
