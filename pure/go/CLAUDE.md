# pure/go — Pure Words CLAUDE.md

The `pure` module (`github.com/boru-lang/boru/pure/go`, package `pure`)
holds boru's **pure words**: the words that compute an answer from their
arguments and change nothing outside the run. It sits beside `basic`,
below `lang`:

```
core/go  ←  pure/go  ←  lang/go  ←  cmd/go
check/go ↗
parser/go (tests only)
```

## The rule is the module's reason to exist (ADR-017)

A word here computes from its arguments and the engine's state only. It
touches no file, environment variable, clock, source of randomness,
socket, process, terminal or stream, and writes no state shared across
the Go process. There is no exemption: a set that cannot keep the rule is
an effectful set and goes to `praxis` (design/CLI-BASE-LAYER.0.md §3.3).

`make purity-gate` (`tools/puritygate`) checks every module under
`pure/`, on every pull request:

1. **Requirements** — its `go.mod` requires the kernel modules (`core`,
   `parser`, `check`), pure modules, and no third-party module the kernel
   does not already require; a family module adds the ones its row in
   `tools/puritygate/families.tsv` names.
2. **Imports** — each non-test Go file imports only the kernel's
   packages, pure packages, the third-party packages its module's row
   in `families.tsv` names (a family's own; for `pure/go`, the kernel's
   decimal library, `apd`), and the standard-library packages on the
   gate's list of those that cannot act (`allowedStd` in
   `tools/puritygate/imports.go`: no `os`, `time`, `math/rand`, `unsafe`,
   `runtime`, `log`, `path/filepath`, `net/…`). The import closure, read
   for this machine, linux/amd64, darwin/arm64 and windows/amd64 with cgo
   on, links no `net`, `net/http`, `os/exec`, `os/signal`,
   `database/sql`, `crypto/tls`, `plugin`, and no cgo.
3. **Calls** — an analyser, run as go vet's vet tool, refuses in non-test
   files what reaches the host (the registry's `Output`, `ErrOutput`,
   `Input`, `Warn`, `OnRegisterHook`, `Capabilities`, `Manager` and
   `SDKCache`, the capability store, and the kernel's functions that
   reach those for their caller); what reaches the process's streams or
   the clock (`fmt.Print…`, `fmt.Scan…`, the built-in `print` and
   `println`, `context`'s deadlines); and any write to a package-level
   variable after initialisation — an assignment, an increment, an
   element, field or slice of it, its address, `delete`/`clear`/`copy`
   into it, an `append` onto it, a pointer-receiver method on it, any
   method of a `sync` or `sync/atomic` value in it. The one shared
   state allowed is a cache
   that cannot change a result, marked on its declaration or the line
   above with `//puritygate:cache <why it cannot change a result>`; a
   mark without a reason, on no package-level variable, or on a variable
   nothing writes is refused. The gate's own tests hold its list of the
   kernel's refused names complete: a new kernel function that reaches
   the host for its caller is refused, or named as the engine's own.
4. **The binaries** — the tier-2 program in `test/go/tiergate` (kernel,
   parser, basic and pure) is built with cgo on, must come out static,
   and must be within 3 MB of tier 1.

What the analyser cannot see — a write through a copy of a variable's
value held in a local, through a pointer passed on (to a function, or
as the receiver of a method of what the variable points to), or in a
function only `init` calls — the import list keeps small; review is
the rest of the gate.

If a change here seems to need any of these, the word is not pure: it
belongs in `praxis`, not in an exemption.

## What lives here

- `register.go` — `Register` and the sets: `InstallArithmetic`
  (`pure/arithmetic`, with the finishing step
  `pure/scalar-op-defaults`), `InstallBoolean` (`pure/boolean`),
  `InstallBytes` (`pure/bytes`) and `InstallComparison`
  (`pure/comparison`).
- `arithmetic.go` — `add`, `sub`, `mul`, `div`, `mod`, `pow` and
  `with-decimal`: the per-word numeric towers (`towerOps`), add's String
  concatenation, the check-mode mirrors of a fault, and `CheckedAddInt`
  / `CheckedSubInt`, which lang's calendar arithmetic uses.
- `numeric.go` — the tower's machinery: `numericBinaryHandler` and
  `towerApply`, the operand projections, the decimal contexts
  (`decimal128`, `decimalContext`), and the builders lang's math words
  are made with (`ApdUnaryNative`, `FloatUnaryBigNative`,
  `RoundToIntegralNative`).
- `scalar_ops.go` — the finishing step: each scalar type's arithmetic
  within its type (the String and Atom occurrence package, Bytes,
  Boolean's defined error, a Micron field by field, Qion and Pathon),
  and `MaxStringResultBytes`, the cap on a string one word builds.
- `bytes.go` — the `Scalar/Bytes` type (`TBytes`, `NewBytes`,
  `AsBytes`, `BytesBehavior`) and the Go bridge's `[]byte` conversion,
  installed at package init.
- `bytes_words.go` — the bytes words (`convert`, `slice` and `add` over
  Bytes) and the binary frames: `defineBinaryTypes` (the membership
  types `Binary` and `BinarySpec`, and the constructor
  `refine BinarySpec [layout]` reaches), the layout reader
  (`readBitSegments`, which reads the layout's data and parses nothing;
  ADR-007), the bit codec, `convert Bytes` over a frame, `unpack` and
  `unpack-prefix`. A frame type is a sealed class carrying its layout
  (`core.ClassTypeInfo.BinaryLayout`); `refine` and `make`, which define
  and fill one, are lang's (design/go-modules/BYTES.10.md §7). The tests
  build frame types in Go (`frames_test.go`).
- `boolean.go` — `not`, `and`, `or`, `otherwise`, `xor`, `any`, `all`,
  and `BooleanConnective`, which lang's `boru:logic-util` uses to build
  `nand`, `nor`, `iff` and `xnor`.
- `compare.go` — `lt`, `gt`, `lte`, `gte`, `cmp`, `tcmp`, `eq`, `neq`,
  `deq` and `between`. The algorithms are the kernel's (`core.LtHandler`
  and the rest); the checker gives the ordering words their checked
  result types (`check.OrderingReturnsFn`).

The module is filled by slices (design/CLI-BASE-LAYER.0.md §3.6). Each
slice moves a group of words out of `lang/go/native` whole, with its
tests, and `lang`'s `langSets` lists the new set where the old one was.

## Conventions

- Everything in `lang/go/CLAUDE.md` (argument ordering, registry
  bindings, helper API discipline, panic prevention, negative-test
  pairing) applies here unchanged. Word files name the kernel's
  identifiers qualified (`core.TBoolean`); there is no alias file.
- A decimal context is a value of the package's own, never apd's
  package variable through a pointer method: `decimalWith` copies
  `apd.BaseContext` and sets the precision and rounding. The gate
  refuses a pointer method on a package-level variable, which could
  write it; an apd operation reads its context and never writes it, so
  the one `decimal128` serves every registry.
- A set is installed once per registry, under its name
  (`core.Registry.Install`), and needs no other set to register. A set
  that needs another installs it through `Install` itself.
- The default registry does not change when words move here: the same
  words and, per word, the same ordered signatures
  (`lang/go/native` `TestFnModelEquivalence` and its golden file), and
  the whole langspec corpus passes.
- Each set passes its own spec rows on a registry with nothing else
  (`spec_test.go`): the rows of its corpus files that use only the
  kernel's words and these sets'. A row that reaches a word from
  elsewhere is passed over; one refused for a word of these sets fails.
  `convert` and `slice` are shared: the bytes set holds their Bytes
  signatures and the language the rest, so outside `bytes.tsv` a row
  refused because one of them has no signature here for its arguments
  is passed over too.
- Tests that read outside the module ask for the path through
  `fromRepo` (`fromrepo_test.go`), so they skip in a module cache.
- The coverage gate (ADR-008) measures this module through the merged
  cross-suite profile, so lang's suites cover statements here as they
  cover core's.
