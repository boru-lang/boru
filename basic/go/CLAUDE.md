# basic/go — Base Language Layer CLAUDE.md

The `basic` module (`github.com/boru-lang/boru/basic/go`, package
`basic`) is the boru **base language layer**: the fundamental words, and
in the package `content` beneath them (`basic/go/content`) the predefined
global content types, registered against the kernel. It sits below
`lang`:

```
core/go  ←  basic/go  ←  lang/go  ←  cmd/go
parser/go  ↗
```

**The dependency rule is hard (ADR-013 as amended 2026-08-08): basic
depends on the pieces it actually uses, and on nothing else.** Today
that is `core` and `parser` (the latter test-only) — NOT `check`, not
`lang`. No other boru sibling, no host-capability dependency
(sqlite, file ops, formats — those are lang's). The gate is
`depsgate_test.go`; if a change here seems to need more, the design is
wrong, not the go.mod.

### Why nothing above core belongs here

basic defines language **types and words**. Nothing in that job needs
special knowledge of the passes above the interpreter: core's own
primitives are enough, and a word that seems to need more is a word
whose analysis half is filed in the wrong module.

- **compiler: removed (2026-08-07), and the lane itself on 2026-10-16.**
  basic's `if` / `case` / `for` handlers once recorded branch and loop
  fragments for the bytecode emitter through a core-owned seam
  (`core.EmitRecorder`), widened on 2026-08-07 so no handler here named
  `*compiler.EmitState`. The compiler lane has since been removed
  outright (design/COMPILER-LANE-REMOVAL.0.md): the handlers run
  interpreted only, and the recorder's surface in core is pruned (§4 of
  that page).

- **check: removed (2026-08-08), by moving code, not by forwarding it.**
  Full reasoning, the moved-symbol table and the gate arithmetic:
  [design/legacy/BASIC-CHECK-CUT.0.ignore](../../design/legacy/BASIC-CHECK-CUT.0.ignore).
  The 2026-08-07 amendment kept check on the grounds that basic's 23
  check symbols were "written in the checker's vocabulary" and that
  routing them through a table would be a mailbox rather than a seam.
  The first half was wrong on inspection. **21 of the 23 were pure
  functions over CORE types** — `core.Value`, `*core.Type`, `r.Defs`,
  and `CheckState`, which core has owned since the four-piece cut. They
  were not the checker's vocabulary; they were the interpreter's,
  sitting in `check/go` for historical reasons. So they moved down, to
  where their types already live:

  | What | Now in |
  |---|---|
  | `JoinCarriers`, `JoinCarriersInner`, `JoinCarrierStacks`, `InstallJoinedDefs`, `CommonAncestorType`, `FlattenAlternatives` | `core/go/carrier_join.go` |
  | `RunCarrierBody`, `…KeepDefs`, `…WithDefs`, `RunCarrierCondBody` | `core/go/carrier_body.go` |
  | `ApplyGuardNarrowing`, `ApplyComplementNarrowing`, `LiteralCondValue`, `BoolWord`, `GuardClause` | `core/go/guard_narrow.go` (+ `guard_predicate.go`) |
  | `NewCarrierTypedList(Value)`, `NewDynamicCarrierValue`, `UnionCarrierForType`, `ReturnsIdentity` | `core/go/carrier_new.go` |
  | `FoldVariadicArms`, `SpreadPayload` | `core/go/carrier_spread.go` |
  | `DeadSignatures`, `DeadSig` | `core/go/deadsig.go` |
  | `RecordTypedDefMake` | (removed since, with the compiler lane) |
  | `CheckAddUniqueDiagnostic`, `CheckAddUnique` | `core/go/check_state.go` |

  Two knock-on retirements: `core.JoinCarriersHook` and the
  `AnalysisImpl.AddUnique` slot both existed only because their
  subjects lived above core. With the subjects core-resident there was
  nothing left to indirect, so both slots went.

  **The genuine remainder is two symbols**, `AnalyseFnBody` and
  `AnalyseLoopBody` — the analysis *pass* itself: memoised per call
  shape, recursion-bailing, quota-capped, Kleene-iterated to a fixed
  point. They stay in check and are reached through S1 slots as
  `core.RunFnBodyAnalysis` / `core.RunLoopBodyAnalysis`. That is a seam
  and not a mailbox, on the argument the earlier amendment did not have:
  **with no check linked there is no analysis pass at all.**
  `AnalysisImpl.ReturnsFn` returns nil, so no `ReturnsFunc` ever runs
  and neither accessor is reached — the nil defaults are the same
  no-analysis regime every other S1 slot already defines, not a
  different, wrong one. And nil is in-band regardless: `AnalyseFnBody`
  documents an empty result as "the analyser aborted — treat as an Any
  carrier", which every caller here already handles.

If a word you are adding here seems to need something above core, the
question to answer first is which of those two cases it is: a primitive
filed in the wrong module (move it down), or a driver of the pass
itself (a slot). It is not a reason to add a dependency edge.

## What lives here

- **Fundamental words**, in four sets a host installs by name
  (`register.go`: `InstallStack`, `InstallDefinitions`,
  `InstallGenerics`, `InstallControl`; `Register` is all four, and
  lang's `Register` lists them among its own):
  - `native_stack.go` — the forth-style stack vocabulary (`dup`,
    `swap`, `drop`, `over`, `rot`, `nip`, `tuck`, `dup2`, `swap2`,
    `drop2`, `over2`, `depth`, `pick`, `roll`).
  - `native_definition*.go` — `def`, `undef`, `var`, `fn`, `afn`,
    `fnsig`, `args`, `__pa`, and the synthesized def keyword forms.
  - `native_control.go` + `conditional.go` + `case_exhaustive.go` +
    `forloop.go` — `do`, `if`, `case`, `for`, `break`, `continue`,
    `error`, and the case-exhaustiveness checker.
  - `native_type_gen.go` — the type-generics words (`gen`,
    `extends`, `default`, `of`), coupled to the def keyword forms.
  - `native_const.go` — `const`.
- `typeinit.go` — the init-time registration-error accumulator
  (ADR-005: record, never panic; surfaced at registry construction, by
  `Register` and by `content.Install`).
- **Predefined content types** with their type-local logic (the
  ADR-012 rule 1 middle home), in the package `content`
  (`basic/go/content`) and a set of their own: `content.Install`
  installs what a registry holds of them, under `basic/content` — the
  Resource/Entity definitions, the Micron Ideal and a Micron's rows of
  the storage and accessor words — and lang lists it among its sets. They are apart from the words so that the root
  package links no network code: the structured scalars validate with
  `net`, `net/mail` and `net/url`, which make a build with cgo on
  dynamically linked, and `test/go/tiergate` holds a binary of the
  kernel, the parser and the words static with cgo on. `content`
  imports the root (for the accumulator, `basic.RecordTypeInitError`),
  so the root cannot import `content`, `Register` cannot install it,
  and the root's tests cannot reach it — a content test lives in
  `content`.
  - `content/register.go` — `Install`, the set.
  - `content/micron_access.go` — a Micron's rows of `set`, `del`,
    `get`, `dot`, `getr`, `dotr` and `has`: the words are pure's
    (`pure.InstallStorage`, `pure.InstallAccessor`), and a Micron's
    properties are its content kind's, so its rows are here, read
    through `MicronProperty` (`set` and `del` are errors: a Micron is
    immutable). No row ties with another receiver's, so the words keep
    one order whichever set installs first.
  - `content/native_temporal.go` — the `Scalar/Time` family (FixedIDs
    1000-1003): registrations, Behaviors/Comparers, constructors,
    and the `boru:time-util` module mints.
  - `content/micron.go` + `content/micron_grammar.go` +
    `content/iso4217.go` — the
    `Scalar/Micron` structured-scalar family's CONTENT: the twelve
    leaf validators/constructors, the merged literal grammar
    (`MicronFromString`), the family Behavior/Comparer, the
    property tables, the currency table, and the `-on` naming
    rule. The identities stay kernel-declared (core's `builtinDecls`,
    the Resource/Entity precedent); the content plugs in through
    core's capabilities — `InstallMicronIdeals` per registry (the
    content set, `content.Install`, and the engspec fixture set), the
    `SubtypeNamer` / `MicronSubtypeMinter` Behavior capabilities, and
    the render bridge. A user kind's field typed Map, List or Any holds
    any value, the Micron itself among them, so the family's print and
    order read the fields as steps of the walk that reached the value
    (`core.WalkFormatter`, `core.WalkComparer`; the bridge takes the
    walk too), and its equality is the kernel's own
    (`core.EqualDelegating`) — never a count of their own (NUR535).
  - `Scalar/Bytes` (1009) is not here: it moved to `pure/go`
    (`bytes.go`) with the arithmetic words, whose within-type defaults
    concatenate and compare it.
  - `content/types_handles.go` — `Ideal/Patrun` (5004), `Ideal/Pid`
    (5007), `Ideal/Service` (5008): identity + Behavior shells.
    The patrun matcher and service state stay with their words in
    praxis (`praxis/go/process`) and implement the
    `PatrunFormatter`/`ServiceFormatter`
    delegation interfaces — never an upward import. A Patrun's rule
    values are any value, so `FormatPatrun` renders them on the walk
    it is handed (`core.ValueWalk`).
  - `content/types_timer.go` — the Timeout/Interval handle constructors and
    Behaviors (module-minted types, former FixedIDs retired).
  - `content/types_resource.go` — the `Resource`/`Entity` definitions.

## Conventions

- `aliases.go` re-exports core exactly like
  `lang/go/native/aliases.go` re-exports its own dependencies — word
  files here stay module-agnostic and name everything unqualified.
  `content/aliases.go` does the same for the content files, and the core
  names only its tests use are in `content/aliases_test.go`, so they
  add no API. Everything in
  `lang/go/CLAUDE.md` (argument ordering, registry bindings, helper
  API discipline, panic prevention, negative-test pairing) applies to
  this package unchanged; read that guide before changing word
  handlers here.
- Identifiers that lang's word files or test suites still reference
  are exported and re-imported through `lang/go/native/basic_shim.go`,
  from the root or from `content`.
  When you export a new one, add the shim alias in the same change.
- A set is installed once per registry, under its name
  (`core.Registry.Install`), and needs none of the others to register.
  The order sets come in does not matter: the kernel places each
  signature where it sorts. A registration that needs other sets in
  place first is a finishing step (`AddFinisher`), run when the
  registry is marked ready and again after each set installed later.
  A step is handed its record of what it has done on the registry,
  which the registry keeps and a fork copies; a step that keeps state
  of its own instead shares it with every fork. def's keyword forms are
  one step (`finishDefKeywordForms`): its record holds each constructor
  signature it has mirrored, keyed by the argument tuple
  (`core.SigTupleKey`), so an overload a later set adds gets its forms;
  it makes a `gen` chain only once `gen` is registered. A host that
  installs these sets marks the registry ready before running a program.
- FixedIDs are wire-stable — never renumber
  (`lang/go/test/fixedid_stability_test.go` is the gate).
- The coverage gate (ADR-008) measures this module through the merged
  cross-suite profile: lang's suites legitimately cover statements
  here, exactly as they cover core's.
