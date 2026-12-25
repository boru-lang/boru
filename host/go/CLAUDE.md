# host/go — the embedding layer

Read this before changing `host/go`. The module is one package, `host`:
the `Engine` a Go program embeds boru with. Its package comment
([doc.go](doc.go)) and [README](README.md) are what a host's author reads;
this file is what holds while the code changes. The design, and why each
choice below was made, is in
[design/CLI-BASE-LAYER.0.md](../../design/CLI-BASE-LAYER.0.md) §4 and its
record of the `host` item.

The kernel's conventions ([core/go/CLAUDE.md](../../core/go/CLAUDE.md))
apply here: values are handles and are not copied (`make vet-copies`), no
method is added to `core.Value`, and nothing panics at init (ADR-005).

## It links the kernel and nothing else

The package imports `core`, `parser` and, for its side effect, `check`
(the static check registers itself with the kernel when it is linked).
It imports no other part of boru and no library the kernel does not
have: a host chooses every word, format and effect itself, and takes them
from the modules it links beside this one. `basic` and `pure` are in
`go.mod` for the tests and the `Example`s alone.

`TestHostCarriesTheKernelAlone` (`test/go/tiergate`, run by
`make purity-gate`) holds both halves: `go.mod`'s requirements, and the
packages the package links on four platforms. A helper that would need
`basic`, `pure` or `praxis` does not belong here; it belongs in that
module, or in the host.

## One recipe builds every registry

`Engine.equip` builds a registry in a fixed order, for one of three
roles:

| step | the program's | the check's twin | a module body's |
|---|---|---|---|
| the host's streams (`Options.In`, `Out`, `Err`) | yes | no | the importer's, set by `newBody` |
| `wire`: the module resolver, `NewBody`, the engine's slot | yes | yes | yes |
| `Options.Grant`, in order | yes | yes | no |
| `Options.Install`, in order | yes | yes | yes |
| the words `Command` declared | yes | yes | yes |
| `Limits.Steps` and `Limits.Depth` | yes | yes | yes |
| `MarkReady`, `InitRootContext`, `Err` | yes | yes | yes |

- `wire` runs first so that a grant or a set may replace what it set: the
  loader praxis installs makes module bodies its own way, and takes
  `host.BodyBuilder` to build them as the engine does.
- A grant is not installed on a body. A body gets what its importer's
  loader hands down, and installing a grant afresh would give a module
  the host's authority instead of its importer's.
- A new option is a decision for each of the three columns. Write the
  decision in the option's comment.

## The static check runs on a twin registry

A check pass leaves on the registry it ran on every definition it met,
and every module it loaded, loaded as a check loads one. So the check
never runs on the program's registry. It runs on a twin built by the same
recipe at the first check, with every `Bind` and `Command` mirrored to
it. Checking on a fork of the program's registry was tried and rejected:
forks share the loaded-module table, and each fork adds a context layer.

- After a checked source has run, the twin keeps what the source defined,
  so the next source's check knows it. After a refusal, a failed pass, or
  `Engine.Check` alone, the twin is rolled back (`mark`, `restore`).
- **The rollback restores three things: definitions, types and
  contexts.** Restoring the definitions alone leaves a type's name taken,
  and the corrected source is then refused with a `type_error` about a
  name that conflicts with an existing type.
  `TestARefusedSourceLeavesNoTypeBehind` holds this. Anything that undoes
  a source — the line transaction the `session` item adds — restores the
  same three.
- The twin knows a source whole. After a source that failed part of the
  way through its run, the check knows the definitions the run did not
  reach, and a later use of one passes the check and fails when it runs
  (`TestCheckAfterARunThatFailed`). That is documented on `Engine.Check`.

## What a declared word sees under a check

In the program proper, a check calls no handler: it types a call by the
word's `Spec`. In a module body the check loads, values are real: a word
that gives nothing back is not called, and one that gives values back is
called with `Call.Modelled` true. A body the check loads writes to
`io.Discard`. Keep these three together when changing `command.call` or
`newBody`.

## One error type, made at the boundary

`Eval` and `Check` return a `*core.BoruError` and nothing else. The
kernel leaves an error with no code as it is, so the package makes it one
where it leaves the engine:

- `runError` wraps a plain error as `runtime_error`, placed at the word
  the run had reached (`reached`): the kernel stamps a position on boru
  errors only. Where the plain error wraps a boru error, `lift` returns
  that error's code and position with the wrapper's words in front.
- A declared word's plain error is a `host_error`, made in the call
  (`command.failure`) so that the kernel stamps the word's position on
  it. A handler's panic is a `host_error` too.
- `New` returns a failing set's own error unchanged. A CLI prints it as
  the set wrote it, with no code it did not choose.
- `Command` and `Bind` refuse with coded errors (`invalid_word_name`,
  `reserved_word`, `host_error`).

`host_error` is the one code the package registers
(`core.RegisterErrorCodes`, owner `host`). The error-code gate
(`test/go/docexamples/errorcodes_test.go`) scans this module, so a new
code needs registering here.

## Nothing ambient, and no state outside an engine

The package reads no environment variable and names none of the
process's streams. A program's streams, modules and capabilities are the
ones in the `Options`. It keeps no package-level state that changes, so
two engines share nothing a program can write;
`TestOneEnginePerGoroutine` runs under the race detector in CI's
`race-gates` step.

## Tests

- 100% of statements, by this module's own tests (ADR-008). Do not add a
  branch no test can reach; `reached`'s guards, for one, are each reached
  (a context done before the first step leaves a run with no tape).
- Test programs are run, never assumed. The check folds constants
  (`1 div 0` is refused before it runs), `add` joins text, and `none` and
  `true` are words: each has cost a wrong test here.
- The `Example`s are documentation the README quotes; keep the two in
  step.

## Not here yet

Later items of the plan add to this module: JSON, printing and the flag
parser (`host-json`), sessions with line transactions (`session`), the
terminal (`term`), and the options the `boru` command needs — a seed,
warnings, the stack and tape sizes (`boru-on-host`).
