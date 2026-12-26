# host/go — the embedding layer

Read this before changing `host/go`. The module has two packages: `host`,
the `Engine` a Go program embeds boru with and the `Session` it talks to
one a line at a time; and `host/go/repl`, the loop over a session. Their
package comments ([doc.go](doc.go), [repl/doc.go](repl/doc.go)) and the
[README](README.md) are what a host's author reads; this file is what
holds while the code changes. The design, and why each choice below was
made, is in [design/CLI-BASE-LAYER.0.md](../../design/CLI-BASE-LAYER.0.md)
§4 and §5, and its records of the `host` and `session` items.

The kernel's conventions ([core/go/CLAUDE.md](../../core/go/CLAUDE.md))
apply here: values are handles and are not copied (`make vet-copies`), no
method is added to `core.Value`, and nothing panics at init (ADR-005).

## It links the kernel and nothing else

The package imports `core`, `parser` and, for its side effect, `check`
(the static check registers itself with the kernel when it is linked).
It imports no other part of boru and no library the kernel does not
have: a host chooses every word, format and effect itself, and takes them
from the modules it links beside this one. `basic` and `pure` are in
`go.mod` for the tests and the `Example`s alone. `apd`, the kernel's
decimal arithmetic, is imported for one constant: the form of a
BigDecimal that is a number (`ToJSON`).

`TestHostCarriesTheKernelAlone` (`test/go/tiergate`, run by
`make purity-gate`) holds both halves: `go.mod`'s requirements, and the
packages each package of the module links on four platforms — the ones
the go tool finds, so `repl` is held as `host` is, and so is a package
added later. A helper that would need `basic`, `pure` or `praxis` does
not belong here; it belongs in that module, or in the host. Nor does a
terminal library: line editing is a module of its own (the `term` item),
which gives the loop an `Editor`.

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
| `Limits`: `Steps`, `Depth`, `Stack`, `ScopeSteps`, `Tape` | yes | yes | yes |
| `Options.Seed` | yes | yes: a stream of its own, started at the same seed | no: a body mints from its importer's stream |
| `Options.Warn` | yes | yes | yes |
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
  a module's file through praxis's loader. What a set carries for itself
  is not handed over and not under the limit: a library's module written
  in boru (praxis's `bodymod`) is read by the parser as it is, once for
  the process — read by the first importer's parser, an engine with a
  limit below the body's size refused the module for every engine after
  it (NUR573; `lang`'s `TestASourceLimitIsNotForTheLanguagesOwnModules`).
- A grant is not installed on a body. A body gets what its importer's
  loader hands down, and installing a grant afresh would give a module
  the host's authority instead of its importer's.
- The limits and the warning hook hold on a body as on the program: a
  module's file is the program's code, and a guard that stopped at the
  import would not be one. `SourceBytes` is the parser's, which every
  role shares. `options_test.go` holds each of them on a module body.
- `host.Built(r)` says whether an engine built `r`, in any of the three
  roles. A set installed on registries of both kinds — `lang`'s are, on
  the engine's and on one a caller made itself — asks it before it hands
  a loader `BodyBuilder(r)`, whose builder fails where there is no engine.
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
- **The rollback restores five things together: definitions, types,
  contexts, the modules loaded, and the type kinds a module's import
  registered.** Restoring the definitions alone leaves a type's name
  taken, and the corrected source is then refused with a `type_error`
  about a name that conflicts with an existing type
  (`TestARefusedSourceLeavesNoTypeBehind`). A module the source loaded
  goes with the types: its types came out of the table with the rest,
  and an import that finds the module loaded puts nothing back
  (`TestARolledBackCheckLeavesNoModuleLoaded`). Anything that undoes a
  source restores the same five: a session's line is undone by the same
  `mark` and `restore`, on the program's registry as on the twin.
- **The types go back into the registry's table, and the count stays.**
  `marked.restore` calls `core.TypeTable.Restore`, which puts the
  indexes back and leaves the table and its counter in place. Every
  module a registry has loaded mints its identities from that counter.
  A registry handed a clone of its table, which has a counter of its
  own, counts apart from its modules, and the next type each mints has
  one identity: the kernel's predicate sandbox did that, and a value of
  a module's type was taken for one of the program's
  (`lang/spec/module-instance.tsv` §7 has the row). The count is not put
  back, so an identity is given out once: a value of a type that was
  taken back, which a store or another process may still hold, is never
  taken for a value of a type made later.
- The twin knows a source whole. After a source `Engine.Eval` ran that
  failed part of the way through, the check knows the definitions the
  run did not reach, and a later use of one passes the check and fails
  when it runs (`TestCheckAfterARunThatFailed`). That is documented on
  `Engine.Check`, and `Engine.Eval` stays so: it takes nothing back. A
  session's line is taken back on the two registries, so there the two
  agree (`TestAFailedLineIsTakenBackFromTheCheckToo`). A type defined
  after a failed source has one identity on the twin and another on the
  program's registry, which `seen` is there for
  (`TestCheckKnowsABoundValueByItsTypesName`).

## A session's line is a transaction

`Engine.Eval` and `Session.Eval` are one path, `Engine.evaluate`, which
differs in two arguments: the stack the line starts with, and whether a
line that does not run to its end is undone.

- **One flag says whether the line is kept.** `evaluate` sets `kept` when
  the run reaches its end, and each undo is a deferred function that
  reads it. So every way out is undone alike: the parser's refusal, the
  check's, an error of the run, a cancelled context, a host word's panic
  (the kernel returns it as an error), a program's request to exit. Do
  not add a return that undoes by hand; a new way out is then undone
  without being thought of (`TestEveryWayALineEndsEarlyUndoesIt` lists
  them).
- **The line is undone on both registries.** The program's registry is
  marked before the run and restored after one that failed. The twin is
  different: the check's pass has already put the line's definitions on
  it, before the run starts, so `pass` returns the undo of what it did
  and `evaluate` calls it when the run fails. `Engine.Check` calls it
  always, and `Engine.Eval` never calls it after a line the check
  passed. A mutation that drops the twin's undo fails
  `TestAFailedLineIsTakenBackFromTheCheckToo`.
- **What is undone is what `mark` holds**, the five things above. An
  effect outside the engine is not: output written, a file, a store, a
  message. Nor is a change made in place to a value that can be changed
  in place, since the value before the line and the value after it are
  one. The doc on `Session` says so, and no test may assume more.
- **The kept stack is data, not source.** Under `KeepStack` the values
  the last line left go in front of the program, and
  `core.Engine.StartAt` tells the kernel how many of the run's first
  values are already resolved (`over`). They are not stepped again as
  the line starts: a function left on the stack is a function, not a
  call of it, and a text that spells a word is a text. Writing the
  values back as source would run them, for the values that have a
  spelling at all. So the lines of such a session leave what the same
  lines leave as the statements of one program
  (`TestAKeptStackIsTheStackOfOneProgram`): the end of a line ends a
  statement, as `;` does, and no more. The check's pass is given each
  kept value as `seen` gives a bound one: as it is for data, and by its
  type's name for a value of a program's type
  (`TestTheKeptStackKeepsItsTypes`).
- **`Cancel` is the one thing another goroutine may touch.** A session
  holds the running line's cancel function behind an atomic pointer and
  nothing else of it is shared. The `TestCancel` tests run under the
  race detector in CI's `race-gates` step.
- **A line within a line.** A host word's handler may evaluate on the
  session whose line is running it. Three things make that a
  transaction inside a transaction, and each has a test that fails
  without it. A failed line puts the session's stack back, since a line
  within it may have left its own there
  (`TestALineWithinALine`). The cancel function of a line within a line
  ends the outer line's too, and the outer's is put back when the inner
  ends, so `Cancel` ends every line in progress
  (`TestCancelEndsALineWithinALine`,
  `TestCancelEndsTheLineALineWithinItHasLeft`). And `evaluate` puts the
  registry's running source back when its run ends, so a function the
  outer line defines afterwards is declared in the outer line's text
  (`TestALineWithinALineLeavesTheRunningSource`). The definitions need
  nothing more: the inner line's mark is taken inside the outer's, on
  both registries, so the outer's undo takes the inner's work with it.
- **The kernel bounds a nested evaluation with the run it is in.**
  `core.NewTop` on a registry with a run in progress counts on that
  run's step count and nesting count, so `Limits` hold across a host
  word that evaluates, and one that evaluates itself without end is
  refused, not a stack overflow
  (`TestANestedEvaluationIsBoundedWithTheRunItIsIn`). This rests on the
  kernel; if a top run ever started its counts afresh, that test is
  where it would show.
- **`Unfinished` asks the parser twice**, for the source and for the
  source with a line break after it. A string in quotes cannot hold a
  line break, so a line that ends inside one is unfinished to the parser
  and yet no further line can close it; with the break the parser says
  what is wrong. A front end that read on would never be let out.
- **`Complete` and `Lookup` read the definitions and run nothing.** A
  completion that called a function, or a describe that evaluated a
  name, would run a program's code on a key press.
- **`Complete` offers only what can be typed.** A map's key is any
  text, and a candidate goes to a line editor, which writes it to the
  terminal. After a dot, only the keys a program can write after a dot
  are listed (`members`): a key with a space or an escape sequence in
  it is reached with `get`, and is not offered. The names before a dot
  are the registry's, which the kernel validated when they were
  defined.
- **`Complete` offers every name a bare word can be**, not the
  definitions alone: `Registry.SuggestionCandidates`, the list the
  kernel's hint for an undefined word draws on. A type's name
  (`Integer`) and the words for a constant (`true`, `false`, `none`,
  `null`) are in no definition table, and a program writes them as it
  writes a word; with the definitions alone, `n:Int` and Tab offered
  nothing. A name can be in the list twice — `null` is a word the kernel
  answers when nothing defines it, and a program may define it — and is
  offered once (`TestComplete`).
- **What the undo costs.** `mark` clones five indexes: about 35 µs a
  line with the pure words installed, against 44 µs for `1 add 2`
  itself. It is paid by `Session.Eval` alone. If it needs to be cheaper,
  the kernel is where to look (a registry that can note its changes),
  not a mark that holds less.

## The loop reads lines, and nothing else

`host/go/repl` is the loop over a session. It reads through `Editor`
(one method, `ReadLine`), writes to a writer, and returns a status; it
names no stream of the process and no terminal.

- **The loop's reader takes a `*bufio.Reader` as it is.** A program that
  reads its input (`IO.read-line`, a host word) shares the stream with
  the loop that reads the program's lines. Two buffered readers on one
  stream each take what the other is to have, so a host gives the engine
  and the loop one reader, and `newLines` must not wrap a reader that is
  buffered already (`TestAProgramReadsTheLoopsInput`).
- **A program over several lines: the parser says when it is whole, and
  a count spares the parser.** Asking the parser at every line reads an
  open program from its start each time: a list of 2,000 lines took 26
  seconds and one of 8,000 nearly seven minutes. Past its first 31 lines
  `pending` counts brackets, a line at a time with the kernel's lexer
  (`parser.LexTokens`), and asks the parser when the count says they
  have closed: 8,000 lines of records take about 2 seconds. The count
  never answers for the parser. It holds only for plain lines — none
  with a backtick, a `<` or a `/*`, which begin the structures that are
  not brackets and can stay open over a line — and a program with any
  other line is put to the parser at every line, as before.
  `TestTheCountNeverPassesAWholeProgram` checks the one way the count
  could be wrong, over generated programs: at no line that it lets by is
  the program whole. Change `pending` and that test together.
- **An open program is still put to the parser each time it doubles.**
  That costs no more than reading the program twice, and it is where
  `Limits.SourceBytes` is met: without it a program that never closed
  was read to the end of the input, whatever the engine's limit
  (`TestAProgramLeftOpenMeetsTheEnginesLimit`). The loop does not know
  the limit and need not: the parser the session asks refuses.
- **What the count costs** is where a mistake is reported: inside a
  structure open past the first lines, when the structure closes or the
  program has next doubled, not at the line. The package comment tells
  the host's author.
- **A line is parsed more than once**: to ask whether the program is
  whole, by the check, and by the run. Parsed values are not shared
  between the check's pass and the run, which each change what they are
  given.
- **The lexer is built on every call** (about 300 µs), which is the
  count's whole cost. A lexer the kernel's parser kept would make it
  some twenty times cheaper; that is the parser's to offer.
- **A command is a line that starts with a slash, at the main prompt.**
  Inside an open program a line is program text, and so is a line that
  starts a comment (`//`, `/*`): `command` decides, and
  `TestWhatIsACommand` holds the cases. A host's command with the name
  of one of the loop's takes its place.
- **`/describe` shows what the kernel knows of a name** — its value, and
  a function's doc and examples — through `Engine.Lookup`. The richer
  describe of the `boru` command needs `praxis`, which this module does
  not link; a host that wants it adds a command of its own.
- **Statuses.** 0 at the end of the input and at `/quit`; the status a
  program asked to exit with; 1 for a script's first error, for lines
  that could not be read, and for a context that ended. An error at a
  prompt changes no status.
- **What a read returns is looked at twice.** `ReadString` gives the
  part of a line that arrived together with the error that stopped it.
  Only `io.EOF` makes that part a line; with any other error it is
  dropped and the error ends the loop, or a program cut short would run
  (`TestAReadThatFailsIsNotALine`). And the context is looked at after
  the read as well as before: a host wakes a waiting loop by closing its
  input, and the end of the input must not read as the lines running
  out (`TestTheContextEndsALoopThatWasWaiting`). Both came from the
  review of the change.
- **A line's break is `\n` or `\r\n`, and no more is stripped.** A
  carriage return elsewhere is the line's own: space to the parser, data
  in a template string.
- **The loop listens for no signal** and keeps no state outside a
  `Loop`: a host's signal handler calls `Session.Cancel`.
- **The loop's own reader is exported, as `Lines`.** `New` reads through
  it when it is given no editor, and a host's editor wraps it — `boru`'s
  own REPL does (`cmd/go/internal/repl`: its `gate` ends the lines at
  `exit` and refuses a line while the service is paused, over `Lines` for
  a pipe and over the terminal module's editor at a terminal). A nil
  reader has no lines and a nil writer drops the prompts, so neither is an
  error to guard (`TestLines`).
- **What an editor can do beyond reading a line is asked of it, not
  required of it.** `Editor` stays one method, so the loop's own reader
  and a test's fake are editors. `New` looks for two more, by type: a
  `Recorder` is given what was entered, and a `Completer` is given
  `Loop.Complete`. The loop records a command before it runs it and a
  program when it is whole, before it evaluates it — the lines as they
  were entered, joined by line feeds — so a line that failed, or was
  cancelled, is there to be brought back and corrected. A program that
  was given up is not recorded, nor one the lines ran out in
  (`TestAnEditorWithAHistory`). What an editor keeps of an entry is the
  editor's: the terminal module drops one that begins with a space.
- **Colour is an option, and the decision is the host's.**
  `Options.Color` has the default report be `host.ReportColor`. Neither
  package looks at a stream or at the environment to decide it
  (`term.Color` does, in the terminal module); a `Report` of the host's
  own is used as it is.

## What a declared word sees under a check

In the program proper, a check calls no handler: it types a call by the
word's `Spec`. In a module body the check loads, values are real: a word
that gives nothing back is not called, and one that gives values back is
called with `Call.Modelled` true. A body the check loads writes to
`io.Discard`. Keep these three together when changing `command.call` or
`newBody`.

**An engine in a check evaluates nothing** (`Engine.checking`). The
twin holds one pass at a time: `Check.Begin` empties what the pass in
progress has found and the pass's end switches check mode off. So a
handler that evaluated on its engine from a module the check was
loading ended the outer pass, and the rest of the program was run on the
twin where it was to be checked — a host's own words called for real
during `Engine.Check`. `Eval`, `Check` and a session's `Eval` refuse
there with a `host_error`, the module fails to load, and the check
fails with that (`TestAnEngineInACheckEvaluatesNothing`). As the program
runs there is no pass in progress, and a handler may evaluate
(`TestAHostWordEvaluatesAsTheProgramRuns`); when its run ends,
`Diagnostics` is again what the outer source's check found.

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
- `sited` gives a run's error the text its position is in. The kernel
  places an error at the word that failed and pairs it with the source
  that was running; a word in a function's body stands in the source
  that defined the function, which is another source once an earlier
  `Eval`, or an earlier line of a session, defined it. The report then
  drew the running line under a column of the earlier one. The rule
  that tells the two apart: a position in the running source has the
  failed word's text at it. Of the 1,342 errors the spec corpus's
  `ERROR` rows raise, 1,213 have a position, a word and a text, and all
  1,213 have the word at the position. The registry keeps the text that
  defined each signature of a program's function (`FnSig.Decl.Source`),
  so `definedIn` looks for the text with the word at the position: one
  text and the report is drawn on it; none, or two, and the error keeps
  its position, loses its text and gains a note. A wrong line is never
  drawn. An error whose text is not the running source was placed by
  what made it and is not touched, and the error is changed in a copy.
  The pairing is the kernel's to make: a frame that carried its
  function's source would make `sited` unnecessary.
- `New` returns a failing set's own error unchanged. A CLI prints it as
  the set wrote it, with no code it did not choose.
- `ErrorTextColor` and `ReportColor` are the report in the kernel's
  colours (`BoruError.Render` with `Color`). What the report quotes is
  escaped as `ErrorText` escapes it, so the colour sequences are the
  only ones in the text (`TestErrorTextColor` gives it an error whose
  message, source and hint carry escape sequences). An error that is not
  a boru error has no parts to colour and gets `ErrorText`. Whether to
  call them is the host's: this package reads no stream.
- `Command` and `Bind` refuse with coded errors (`invalid_word_name`,
  `reserved_word`, `host_error`).

- `Flags` returns boru errors as well: its own refusals, the kernel's
  `invalid_word_name`, FromJSON's, and a `ReadFile`'s error — wrapped as a
  `host_error`, or as it is when the reader made it a boru error. An
  error another party made is never changed in place: where `Parse` adds
  the flag's name it adds it to a copy, as `lift` does.

`host_error` and `json_error` are the codes the package registers
(`core.RegisterErrorCodes`, owner `host`). The error-code gate
(`test/go/docexamples/errorcodes_test.go`) scans this module, so a new
code needs registering here.

## JSON is read and written here, by hand

`FromJSON`, `JSONValues` (`json.go`) and `ToJSON` (`jsonout.go`) are the
package's own reader and writer. `encoding/json` is imported by the tests
alone, where it is what the reader is held to. Reading through it was
measured and rejected. Decoding to an `any` and bridging takes about
twice as long as the reader, loses the order of a map's keys, and keeps
the last of a key written twice. A reader on its token stream takes 1.2
times as long and allocates half as many values again, and what it
cannot be made to do is the reason it was not taken: it replaces text
that is not UTF-8, and half a surrogate pair, with U+FFFD without a
word, and it places an error by a byte offset, where every other boru
error has a row and a column.

- **The number rule is the bridge's.** What `FromJSON` makes of a number
  is what `core.FromNativeStrict` makes of the same text as a
  `json.Number`: an integer text is that Integer or BigInteger exactly,
  and any other is read as a `float64` and is a Float, or the Integer a
  whole one in the Integer range is. The language's own JSON reading
  has the same rule for a whole number (`parse json '2.0'` is `2`), and
  rounds an integer past 2^53, which this does not (NUR569).
  `TestFromJSONReadsNumbersAsTheBridgeDoes` and the fuzz target hold it;
  change the rule in the kernel first, or not at all.
- **Strict, and the list is closed.** Beyond RFC 8259's grammar the
  reader refuses a key written twice in one map, a string that is not
  UTF-8, an escape that is half of a surrogate pair, and a number past a
  Float's range. `FuzzFromJSON` holds the reader to exactly that: what
  it reads, `encoding/json` reads and the bridge makes the same value
  of; what `encoding/json` reads and it refuses is one of those four, or
  past a bound. A new refusal is a new line in that test.
- **Two bounds, both needed.** Depth is the kernel's
  (`core.MaxValueDepth`, counted as the bridge counts it: a value inside
  more than that many containers), so that what is read can be printed,
  compared and written back. The digits of an integer are bounded at
  10,000 because `big.Int.SetString` takes time with the square of the
  length: a megabyte of digits is over a second. A number with a
  fraction has no such bound and needs none; `strconv.ParseFloat` is
  linear.
- **The place of a refusal is counted from the token.** The buffer lets
  go of what lies before the token being read (`tok`) and nothing after,
  so a place inside a token stays right while more is read. `bol` and
  `gone` carry the line's start and the characters of it already let go.
  A column counts characters, as the report's caret does. Every row of
  `TestFromJSONRefusals` runs twice, with the text whole and a byte at a
  time, because the two take different paths through `more`.
- **A stream's text is given when it is read.** `JSONValues` asks the
  reader for nothing past a text's last byte, a number's delimiter
  apart, and the byte order mark is looked for without waiting on bytes
  that need not come (`TestJSONValuesDoesNotWaitOnTheStart`).
- **The writer goes by the bridge's structure, and refuses where the
  bridge falls back.** `ToJSON` asks of a value what `core.ToNative`
  asks, in the same order, and honours an accessor's error, which the
  bridge drops: a type whose parent is `Integer` is no Integer. Where
  the bridge writes a value's text (a function, a type, a word, XML),
  `ToJSON` refuses and names the place. It writes a BigInteger in
  digits, where the bridge has the `0d…` text. A typed list or map is
  data when it has elements and a type when it has none, which is the
  kernel's own reading (`[:Integer] eq []` is false).
- **Escaping is the kernel's.** `ToJSON`'s strings are byte for byte
  what `core.FormatValueJSON` writes for a String that is UTF-8
  (`TestToJSONEscapesAsTheKernelDoes`); for one that is not, the kernel
  writes U+FFFD and `ToJSON` refuses, since what it writes is read back.
  The kernel's JSON print is not used for anything else: it writes a
  flex container, a BigInteger and an atom in forms that are not JSON,
  and a typed map as empty (NUR568). `emit json` is not used either, and
  could not be: it is pure's, and it differs (NUR570).
- **The writer renders whole, then writes once.** A refusal leaves the
  stream as it was, and a line is never split across writes. The buffer
  doubles as it fills (`room`): left to `append`, a long text is copied
  five times over as it grows.
- **A test holds the allocations, not the times.** The targets are
  times, which no test can hold on a shared machine.
  `TestJSONAllocations` holds what they are made of: the reader
  allocates 33 times a record of the benchmarks' sample, for the values
  it makes, and the writer once, for each map's keys. The counts are the
  same on linux/amd64 and linux/386, under the race detector and with
  coverage on. Raise a ceiling only for an allocation every value needs.
- **Fuzz after a change to the reader.**
  `go test -run '^$' -fuzz FuzzFromJSON -fuzztime 5m ./host/go` — CI runs
  the seeds only. Add what it finds to `corpus` in `json_test.go`, not
  to `testdata/`.

`Flags` reads no file itself. `ReadFile` is the host's, and with none the
file flags do not exist for `Parse` and refuse under a flag package
(`TestFlagsReadNoFileUnlessTold`): a host that never meant to read files
by name does not start to because a user typed `--file`.

## Nothing ambient, and no state outside an engine

The package reads no environment variable and names none of the
process's streams. A program's streams, modules and capabilities are the
ones in the `Options`. It keeps no package-level state that changes, so
two engines share nothing a program can write;
`TestOneEnginePerGoroutine` runs under the race detector in CI's
`race-gates` step, with the session's one call from another goroutine
(the `TestCancel` tests).

## Tests

- 100% of statements in both packages, by this module's own tests
  (ADR-008). Do not add a branch no test can reach; `reached`'s guards,
  for one, are each reached (a context done before the first step leaves
  a run with no tape).
- Test programs are run, never assumed. The check folds constants
  (`1 div 0` is refused before it runs), `add` joins text, and `none` and
  `true` are words: each has cost a wrong test here.
- The `Example`s are documentation the README quotes; keep the two in
  step.

## Beside this module, and not here yet

Line editing, a history, and the decision for colour are the terminal
module's, `host/term/go` ([its guide](../term/go/CLAUDE.md)): it links a
line-editing library, which this module must not
(`TestHostCarriesTheKernelAlone`). It gives the loop an `Editor` that is
a `Recorder` and a `Completer`.

A later item of the plan adds the options the `boru` command needs — a
seed, warnings, the stack and tape sizes (`boru-on-host`).
