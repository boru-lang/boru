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
| `wire`: the module resolver, `NewBody`, the parser, the engine's slot | yes | yes | yes |
| `Options.Grant`, in order | yes | yes | no |
| `Options.Install`, in order | yes | yes | yes |
| the words `Command` declared | yes | yes | yes |
| `Limits.Steps` and `Limits.Depth` | yes | yes | yes |
| `MarkReady`, `InitRootContext`, `Err` | yes | yes | yes |

- `wire` runs first so that a grant or a set may replace what it set: the
  loader praxis installs makes module bodies its own way, and takes
  `host.BodyBuilder` to build them as the engine does.
- The parser `wire` sets is `Engine.parse`: the kernel's parser, under
  `Limits.SourceBytes`. It is how source is read on an engine's
  registries, whoever hands it over: `Eval` and `Check` call it, and so
  does a word that reads source through `Registry.ParseFunc`, which
  praxis's loader of module files does. So the limit holds for a
  module's file, and a registry with no parser refuses every import of
  a file ("parser not configured for file import").
  `TestALoaderReadsAModulesFileWithTheEnginesParser` and
  `TestSourceLimitHoldsForAModulesFile` hold this; tier 4's tests import
  a module's file through praxis's loader.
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
- **The twin's type identities are its own.** The kernel tells one type
  from another by an identity minted from a count the registry keeps. A
  pass and a run of one source do not mint the same ones, whatever the
  kernel's comment on the count says. A pass reads a function's body
  once, where the function is defined, and both arms of a branch. A run
  mints a type each time it reaches one — never, once, or on every turn
  of a loop — and stops where it fails. So nothing in the package reads an
  identity from one registry on the other. Two things cross from the
  program's registry to the twin, and each is translated on the way: a
  value given to `Bind` (`seen`), and the types in a `Command`'s `Spec`
  (`Spec.seenBy`). Anything new that crosses needs the same.
- **What the check is given for a bound value (`seen`).** The two
  registries share a type's name, so the name carries a type across:
  - data with no type of a program's in it goes as it is (`plain`): none,
    the kernel's scalars and types, and lists and maps of them, typed or
    not;
  - a type the program's registry has a name for goes as the type the
    twin has under that name (`counterpart`);
  - data a program gave such a type goes as the same data under the
    twin's type of that name (`core.MintRetagged`);
  - any other value goes as any value (`dynamic(Any)`), and any other
    type as some type (a strict `Type` carrier).

  The first three are real values to the check, and it decides of them
  what only a value decides: whether fifty is past ten
  (`TestCheckReadsBoundDataOfANamedType`). Prefer a real value to a
  model wherever one can be built. The kernel takes a model at fewer
  slots than a run takes the value: a value known only as "a `Uid`" is
  refused at a slot typed `Integer gt 10`, and at one typed by a
  predicate, where the run takes the `Uid` itself. `dynamic(Any)` is the
  one model the kernel takes at every slot for a value, so it is the
  fallback (`TestCheckKnowsNothingOfOtherBoundValues`). It is not taken
  at a slot for a type, and a type is not taken at a slot for a value,
  which is why the check is told which of the two a value is
  (`typeOnly`). A list, a map and a function are values: they are read
  and called.

  `plain` admits only what it can read to the end. A value also carries
  an ascribed type and, for a list made from a typed one, the type of its
  elements, and `plain` reads both. A new kind of value is not plain
  until `plain` is taught to read it.
- **What the check is given for a host word's types (`Spec.seenBy`).** A
  type a registry minted goes as the twin's type of that name, and as
  `Any` where the twin has none: the check then takes any value at that
  argument, and what the word gives back is any value. The kernel's
  types, and what Go code builds of them, go as they are. Only the twin
  is given the translated `Spec`. A module body's registry has the
  word's own types, so a body is held to them as the program is
  (`TestCheckKnowsAHostWordsTypesByName`); a body cannot name a type the
  program defined, so no identity is read across there. A `Spec` that
  holds a program's type inside a type built in Go (a typed list of it,
  say) is not translated.
- **A bound type the check cannot name is a known limit.** A type with no
  name of its own, a type made of others (`Integer tor String`), and a
  list or a map that holds a program's type are not types the check can
  be handed. `make` and `is` take "some type", and the check knows it for
  a type: "some type" is a strict carrier, the kernel's own stand-in for
  a type it has not seen, and a gradual one would have the check read
  the arm of `if (t is Type)` that is never taken. What asks which type
  it is has no answer. A function's signature and `refine` fail the pass
  with the kernel's "invalid type"; a slot for certain types only
  (`Type of [B]`, a union) refuses the call
  (`TestCheckTakesAnUnnamedBoundTypeForSomeType` holds this). The remedy
  is a name: a program defines the type, and the check knows it. Closing
  the limit needs the kernel to translate a value from one registry to
  another; `host` cannot read every kind of type to its end.
- **The rollback restores five things together: definitions, types (the
  table, and the count identities are minted from), contexts, the modules
  loaded, and the type kinds a module's import registered.** Restoring
  the definitions alone leaves a type's name taken, and the corrected
  source is then refused with a `type_error` about a name that conflicts
  with an existing type (`TestARefusedSourceLeavesNoTypeBehind`).
  Restoring the types and leaving a module loaded gives two types one
  identity on the twin: the module's types keep identities the count
  gives out again, and the next import of the module mints nothing. The
  check then passes a value of a program's type where the module's type
  is asked for, and the program fails part of the way into its run
  (`TestARolledBackCheckLeavesNoModuleLoaded`). Anything that undoes a
  source — the line transaction the `session` item adds — restores the
  same five.
- The twin knows a source whole. After a source that failed part of the
  way through its run, the check knows the definitions the run did not
  reach, and a later use of one passes the check and fails when it runs
  (`TestCheckAfterARunThatFailed`). That is documented on `Engine.Check`.
  The `session` item's transaction closes it, by taking a failed source
  back on the two registries. A type defined after such a source has one
  identity on the twin and another on the program's registry, which
  `seen` is there for (`TestCheckKnowsABoundValueByItsTypesName`).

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
