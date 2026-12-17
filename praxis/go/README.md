# boru praxis

The part of [boru](https://github.com/boru-lang/boru) that acts on the
world outside a run: output, files, the environment, the clock,
randomness, processes, the network, logging and the terminal, and what
the words that do so act through. So far the module holds the latter:
the capability implementations, which a host hands its runs, and the
permissions model, which confines what a run may do with them. The words
themselves come here from
[lang](https://pkg.go.dev/github.com/boru-lang/boru/lang/go) a family at
a time.

```
go get github.com/boru-lang/boru/praxis/go
```

The import path ends in `/go`, like the repository's other modules. It
has two packages so far:

- **`policy`** (`github.com/boru-lang/boru/praxis/go/policy`), the
  permissions model. A profile holds scopes — `engine`, `modules`,
  `fileops`, `network`, `sqlite`, `formats`, `env`, `process`, `clock`,
  `log`, `terminal` and `vault`, and `global`, the hard caps — each with
  a default and an ordered list of rules. It compiles to a `Policy`,
  which the kernel's dispatch, the module resolver and every capability
  wrapper consult before they act.
  `Load` gives a built-in profile by name (`BuiltinNames`: `full`,
  `trusted`, `sandbox`, `compute`, `gen`, `read-only`, `client`), or
  else the user's own of that name from
  `$XDG_CONFIG_HOME/boru/policies`; `LoadFile`, `LoadInline` and
  `FromMap` read a profile you hand them. `Compose(parent, child)`
  checks every request against both, so a child can narrow its parent
  and never widen it.
- **`capabilities`** (`github.com/boru-lang/boru/praxis/go/capabilities`),
  the host's side of a run's effects, as interfaces with their
  implementations:
  - the file system, `FileOps`: the operating system's (`NewDefault`),
    in memory (`NewMem`), a writable layer over another (`NewOverlay`)
    and a read-only ZIP archive (`NewZip`);
  - the environment, `EnvOps` (`OSEnvOps`, `MapEnvOps`);
  - the terminal probe, `StreamProbe` (`OSStreamProbe`,
    `FixedStreamProbe`);
  - the clock, `Clock` (`WallClock`, `FixedClock`);
  - HTTP and TLS: `HTTPOps`, `TLSProfile` with `TLSConfigFor` and
    `TLSServerConfigFor`, and the client identities `StaticIdentity` and
    `FileIdentity`;
  - the debugger's hooks, `DebugOps` and `StepController`.

It depends on
[parser](https://pkg.go.dev/github.com/boru-lang/boru/parser/go), which
reads a profile, and through it on the kernel; and on
[fsnotify](https://pkg.go.dev/github.com/fsnotify/fsnotify) for watches
on the file system, [x/sys](https://pkg.go.dev/golang.org/x/sys) for
locks, memory maps, extended attributes and file-system information, and
[x/term](https://pkg.go.dev/golang.org/x/term) for the terminal probe.

## Use

A host that runs programs it did not write gives the run a policy. With
none, every word may run with the access the process has:

```go
p, err := policy.Load("sandbox") // or "compute", "read-only", or a profile of your own
if err != nil {
	return err
}
b, err := lang.New(lang.Options{Policy: p})
// b.Run(`import "boru:net"`) is refused: permission_denied
```

The capabilities are what a host installs where the process's own would
otherwise be reached. A test, a sandbox or a build step gives a run the
file system in memory and a fixed clock, so what it reads and what time
it reads are the host's to say:

```go
b.SetFileOps(capabilities.NewMem()) // the run's file words read and write memory
b.SetClock(capabilities.FixedClock{T: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)})
```

The environment and the terminal are the other way round: a run reads
no environment variable unless its host hands it an `EnvOps`, and
learns nothing of the terminal unless its host installs a
`StreamProbe`.

## The rule

A word that can read or change anything outside the engine is a praxis
word; every other word is a pure one, in
[pure](https://pkg.go.dev/github.com/boru-lang/boru/pure/go) and its
family. The purity gate (`make purity-gate`) holds the line from the
other side: a module under `pure/` that requires this one, or a pure
package that imports one of its packages, is refused. So a binary built
from the kernel, `basic` and the pure modules has no code that opens a
file or a socket, whatever a program asks of it, and one that links
praxis has its effects in one place, behind a policy.

The module builds for linux, darwin, windows and freebsd, js/wasm and
wasip1, and for 32-bit linux, where its tests run as linux/386 binaries
(`make test-32bit`). What a platform does not have is refused with an
error, not emulated: memory maps on wasm, and extended attributes
anywhere but linux and darwin. A file lock on wasm, where no other
process shares the file, holds nothing.

Its tests are the packages' own and need nothing of the repository
around them; the language's tests over the capabilities and the policy
stay with the words in `lang`.
