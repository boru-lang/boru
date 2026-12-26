# core/go — Interpreter kernel CLAUDE.md

The `core` module is the boru kernel: values, types, signatures,
matching, the registry and the step loop, standalone on cockroachdb/apd
alone. It is the ONE execution path. The compiler lane — `compiler/go`
(the recorder, lowering, the bytecode emitter) and `eng/go` (the VM and
its run entry points) — was removed on 2026-10-16
(design/COMPILER-LANE-REMOVAL.0.md; the code is kept on the
`compiler-legacy` branch), so a program is parsed (`parser/go`), checked
(`check/go`, when asked) and run HERE. This guide is the single home of
the kernel conventions, which apply verbatim to every module above it
(`check`, `basic`, `lang`, `cmd`). For language-layer conventions (jsonic
integration, registry stacks, helper API discipline, panic prevention)
see `lang/go/CLAUDE.md`.

## Rules specific to this module

- **No upward imports.** core requires no boru sibling. The check pass
  reaches core ONLY through the seam slots (`AnalysisImpl`, `CheckBraid`);
  every slot has a NAMED inactive default pinned by a core-side test
  (`TestInactiveAnalysisImpl`, `TestInactiveCheckBraid`). A new slot
  follows the same pattern — an anonymous default replaced at init is
  unreachable and fails the merged ADR-008 gate.

  The one seam with a consumer OUTSIDE this module is
  `AnalysisImpl.AnalyseFnBody` / `.AnalyseLoopBody`, exported as
  `RunFnBodyAnalysis` / `RunLoopBodyAnalysis` (`analysis_hooks.go`):
  `basic`'s `fn` and `for` need to re-enter the analysis pass over a
  body, but the pass itself is the checker's. Every parameter and result
  is a core type, so the seam names no check symbol.

- **The carrier lattice is core's, not the checker's** (ADR-013's
  2026-08-08 amendment; reasoning in
  [design/legacy/BASIC-CHECK-CUT.0.ignore](../../design/legacy/BASIC-CHECK-CUT.0.ignore)). `carrier_new.go`, `carrier_join.go`,
  `carrier_body.go`, `carrier_spread.go`, `guard_narrow.go`,
  `guard_predicate.go`, `deadsig.go` and `record_typed_def.go` hold
  what used to live in `check/go/carrier.go`. The test is ownership of
  the *types*, not of the phase: a function over `Value`, `*Type`,
  `r.Defs` and `CheckState` belongs here even though only an analysis
  pass ever calls it, because that is what lets a word library carry
  an analysis half without depending on the checker. What stays above
  is the pass — memoisation, recursion bailing, the per-shape quota,
  the Kleene fixed point. Two slots died to this move
  (`JoinCarriersHook`, `AnalysisImpl.AddUnique`): with their subjects
  core-resident there was nothing left to indirect. Prefer deleting a
  slot that way over keeping it for symmetry.
- **The compiler lane's residue is pruned; do not grow it back.** The
  recording pass's surface in core — the compile-pass fields of
  `CheckState`, the effect ledger, the typed-bind runners, `ArmBody`,
  `IsVMDefer`, the `CompileEffect` flags on signatures — was deleted on
  2026-11-27 (design/COMPILER-LANE-REMOVAL.0.md §4 lists what went and
  what stayed). `StartLoop` and `InvokeBody` are the interpreter's own.
  A capability a signature declares to the check pass is a plain field
  (`Signature.ConstFold`), never a flag set. A field something writes and
  nothing reads is residue: delete it.
## Single-Pass Parsing (CRITICAL)

boru source is converted from jsonic items to engine values in
one left-to-right walk. Do not introduce post-conversion rewrite
passes that re-walk the value stream — they accumulate complexity
(paren-expansion ordering, data-context vs word-context divergence,
nested-container recursion) and entangle the parser with handler
semantics. When a syntax form needs sugar, prefer a token-level
substitution (an `AltSpec.A` callback that emits a `jsonic.Text`
marker — see `;` → `"end"`, `=>` → `"afn"`, `|` → `"|"` in
`parser/go/grammar.go::setupValRule`) so the conversion path stays
linear. Behaviour the marker can't express directly belongs in the
registered word's handler, not in a separate parser stage.

## Check-mode guaranteed-error mirrors (classification + gates)

A check diagnostic that mirrors a GUARANTEED runtime error (a strict-
accessor static miss, a provable index OOB, an unconditional raise, a
dry-passed pure handler's failure — design/legacy/CHECKER-COMPLETION.0.ignore) is
classified and gated rather than sprinkled with ad-hoc suppressions:

- **`CheckDiagnostic.RuntimeMirror`** — stamped by every mirror emitter
  (`CheckAddUniqueDiagnostic` does it for all its callers; direct
  emitters set it explicitly). A mirror says the program WILL raise this
  error when run — the finding's model is exact — which is what lets a
  consumer (`boru check`, the langspec false-positive gate) tell a
  mirrored runtime error from a MODEL-UNDERMINING one (undefined_word,
  no_signature: dispatch didn't resolve).
- **`CheckDiagnostic.CaughtAtRuntime`** — stamped CENTRALLY by
  `AddDiagnostic`: inside an error-TRAPPING region (`do [...]` raises
  `CheckState.CaughtBodyDepth`) every would-be-error finding is
  downgraded to info, uniformly across families. The information
  survives; the false error verdict does not. Dedupe helpers skip
  caught entries so they never mask a real emission elsewhere.
- **Reachability** — a mirror that claims "the program errors" must be
  unconditionally reached: `CheckState.FnBodyDepth` (fn bodies run only
  if called) and `CheckState.NestedBodyDepth` (raised by
  `RunCarrierBodyWithDefs` — every branch / loop / quotation body is
  conditionally reached). `CheckAtUncaughtTopLevel(r)` (check_state.go)
  composes them.

For PURE handlers over concrete args, wire `DryPassReturns` /
`DryPassWrap` instead of a bespoke ReturnsFn.

## Per-Call Stacks (Args / DefSnapshot / FnBaselines)

Every fn-body entry pushes onto three coordinated stacks; every fn
exit pops the same three. Misalignment (forgetting one) breaks
nested calls in subtle ways, so add the push and the matching pop
together when you touch one of these sites.

| Stack | Field | Push site | Pop site | Read site |
| --- | --- | --- | --- | --- |
| Args list | `Registry.Args` | `InstallFnDef` handler / `execFnDefSig` body splice / `CallBoru` | the frame's `DefCleanupInfo` marker (`stepDefCleanup`, `PopFrameArgs`) / `CallBoru` inline cleanup | `args` native word |
| Body-local def cleanup | (per-call `defSnapshot` local) | same | the same marker (`truncateFrameDefs`) / `CallBoru` inline cleanup | closure capture analysis (via `FnBaselines`) |
| Enclosing-fn baseline | `Registry.FnBaselines` | same (alongside `defSnapshot`) | piggybacks on the marker's `PopFrameArgs` and on `CallBoru`'s inline cleanup | `ComputeCaptures` (`fn_capture.go`) |

The spliced frame's tail is ONE marker (`__DC`, then the `ReturnCheck`
when returns are declared): stepping it evaluates the in-frame
residual, truncates the body-local defs, pops the Args list and the
baseline together, and uninstalls the captures+params it carries
(`DefCleanupInfo.Names`, newest first). Until 2026-10-08 the pop was a
`__pa` word and each uninstall an `undef name` pair stepped as tokens;
the `__pa` word is still registered but nothing emits it.

A `break`/`continue` escaping a live spliced frame discards the
frame's marker before it executes; the flow resolvers therefore run
`unwindLiveFrames` (`fn_frame.go`) over the discarded region, which
replays each open frame's marker (innermost-first) so all three stacks
stay balanced. Without it the dead callee's args list shadows the
caller's `args` for the rest of the loop. An error leaving the run
unwinds the same way (`faultReturn`), and so does one leaving a sealed
region (`failSealed`): each unwinds the frames open around the pointer,
so an error leaves the pointer where the fault stood. A forward group's
run (`evalParenGroupAt`) put it back at the word waiting for the group,
behind the frames the group spliced, and the unwind passed them by — a
callee's bindings outlived a `do` that trapped its raise (NUR554,
`TestGroupErrorUnwindsFrameInside`). The unwind is one pass over the
region, pairing the parens on a stack, so frames nested deep on one
tape unwind in time linear in it: the nesting count refuses a group's
re-run with 262,144 frames open, and a scan from each frame to its
close cost n² (`TestUnwindManyNestedFramesIsLinear`). A signal that
leaves an argument group abandons the group, and the group is all its
run unwinds: past its close stand the levels outside it, whose frames
and driven loops the resolver unwinds over the region of the loop that
takes the signal, or the run's exit when none does. Each abandon
unwound to the end of the tape until 2026-12-09, so a signal raised
under n argument groups — a function that calls itself from an argument
and breaks out at the bottom — cost n²/2 levels' cells
(`TestFlowOutOfDeepArgumentGroupsIsLinear`).

The baseline is what closure-capture detection consults at fn-
construction time: an inner-fn body Word whose `Defs.Depth(name) >
TopFnBaseline()[name]` lives inside an enclosing fn (param or
body-local) and is captured; depth ≤ baseline means module / global
scope and the reference stays dynamic. See lang/go/CLAUDE.md
"Closures and Capture" for the language-level semantics.

## Loops on the tape (one protocol)

Every loop the interpreter runs is a mark/move continuation
(`core.Loop`, `core/go/loop.go`): a mark opens an iteration's region,
the move after it collects the region's values and splices either the
next iteration or the loop's results in its place. `for` counts an index
it installs as a def, `while` alternates a condition region and a body
region, and the **driven** loops — `each`, `for-each`, `fold`, `scan`,
`outer`, `inner`, `eachrank`, `foldaxis`, `filter`'s quotation form and
the map forms over a quotation — hand the engine a `LoopDriver` whose
`Next` supplies each iteration's inert inputs and body and whose
`Collect` reads the region's residual. A driven region is sealed by a
paren carrying `LoopOpenInfo` (the inert-input span, `FrameOpenInfo
.ArgSpan`'s twin) so the body sees exactly its inputs, collapses WITHOUT
the paren re-step (its residual is never re-stepped, as a sub-engine's
was not), runs under its own context layer and its own step budget (a
body's steps are never charged to the run holding the loop), lets
break/continue pass THROUGH to the enclosing `for`/`while`, and wraps a
body fault with the driver's attribution (`each: element 2: …`). The
attribution is a level of one error however many loops the fault leaves
(`Attribute`, `fault_path.go`): it names the outermost 63 and elides the
rest, as a unification's failure path does. Written as an error wrapping
an error with its text, each loop copied the text of every loop inside it,
so a fault raised under 16,000 nested `each` loops took 3.9 GB and one under
32,000 ended the process (`TestDrivenLoopFaultDeepKeepsTheOutermostLoops`);
a callback, and a word that names itself in a fault (`pure.WordErr`), are levels
of it the same way. Every
loop is annotated — `Loop.Word`, `Iter`, `Count`, `Describe()` — and the
trace notes `loop <state>` / `loop next` / `loop done` (the debugger
treats `loop next` as an iteration boundary, as it treats `for next`).
Only a driven region is sealed: a `for` or `while` region is `mark … move`,
so a close paren right before its move ends a group of the body, and
nothing looks for a seal there (`regionOpenFor`). A scan for one ran to the
start of the tape at every such close, and a function that recursed through
`for` from a group at the end of its body ran in time quadratic in its depth
(`TestGroupBeforeCountedMoveIsLinear`). A break or a continue finds the
counted loop's move ahead of the pointer and then the loop's mark back
from the move, as the move's own step does (`markBefore`): a mark id is
on the tape once, so the mark is the nearest behind its move. The
resolvers looked for it from the start of the tape until 2026-12-09, and
a recursion through a loop that each level leaves with a signal ran in
time quadratic in its depth (`TestLoopSignalOutOfEveryLevelIsLinear`).
Inside a group that a waiting word evaluates, the group's own loop
resolves the signal (`evalParenGroupAt`), and it keeps a count of the
parens open in the group. It reads forward from the signal to the loop
that takes it, or to the group's close where none does (`loopInGroup`),
and gives up the parens the signal left: the opens between that loop's
mark and the pointer. Until 2026-12-26 it counted the group's end from
the group's open, and its depth from there again after the resolution —
two passes over the whole group for every signal, where a function that
calls itself from inside one group keeps every level of the recursion in
it (the same test, run as a word's argument).

Until 2026-10-08 the driven words looped in Go and ran their body on a
pooled sub-engine per element; the registry `Invoker` that drive ran
under was the bytecode VM's and is gone
(design/COMPILER-LANE-REMOVAL.0.md §4). The
lambda-callback forms — a `=>` value over a map,
`filter`'s Function form — still apply their callback through the
callback seam (`InvokeCallbackFn`, CallBoru's discipline: count trimmed,
a flow signal stops at the boundary), because that contract is pinned.

Two observers keep the sub-engine's view of a region's body. The StackForm
recorder (`Engine.SetRecorder`, `Debug.disasm`) stands aside while a loop
or call region runs and is told of the call once, when the loop's results
stand in its place, with their count (`recordLoopEnd`) — it never sees the
body's own dispatches, which a sub-engine ran unrecorded. The data-stack
view (`Registry.CurrentStack`, `Debug.stack`, and the debugger's offline
twin) stops at the region's sealing paren: a body sees nothing beneath the
call. A sealed literal's hold (`sealedHold`) covers the recorder the same
way.

The inert span an open paren carries — a driven region's inputs, a call
frame's unnamed arguments — is skipped in ONE place, `stepPastOpenParen`,
and every token loop that meets an open paren goes through it. There are
four: the main loop's `stepToken`; the group evaluator's own loop
(`evalParenGroupAt`, which steps a forward-argument group off the main
loop); the retry after a forward left pending at the end of input is
resolved (`resolveOrphanedForwards`); and a group's re-run at its close
(`stepCloseParen`'s implicit end). The second stepped over the paren alone
until 2026-11-27, so a function among a loop's inputs was called, and a
`/v` word resolved, when the loop ran inside a group a waiting word
evaluates (NUR397). The last two did until 2026-11-28: a function handed
as an unnamed argument through a usurped call, which completes at the end
of input, was called on what the body left — `def un fn [[Any][Any][true]]
; un/u not/uv` answered `false`. A new token loop steps an open paren the
same way or re-opens that.

Every token loop ends the run where the tape runs out, too. An edit past
the tape's growth ceiling is dropped (`Tape.Exhausted`), and nothing is
stepped on a tape that has lost an edit: each loop asks `tapeSpent`
before each step — the four above and a sealed region's (`sealed.go`) —
and the group evaluator once more before the word waiting for its group
runs. Until 2026-12-26 only the main loop and the sealed loop asked. A
recursion that ran the tape out inside a group went on: the words after
the call that never returned ran, and `tape_exhausted` was reported once
every level had unwound, at the position where the run then stood
(NUR571, `TestTapeSpentEndsEveryStepLoop`). A new token loop asks the
same way.

A native whose LAST act is running a body — `case`'s matched block or
default (`if` splices a computed arm inline already) — returns that run as a **call
region** instead (`core.CallRegion`): a one-iteration driven loop whose
inputs enter sealed and inert, whose body steps where the word stands, and
whose residual replaces the region as the handler's results would, re-
stepped. The region's close paren carries the word's position, so a
break/continue the block lets out with no loop to take it reports at the
construct. A one-shot region cannot
amortise its Loop and tokens over iterations, so the registry pools them
(`takeCallLoop` / `putCallLoop`): a call allocates nothing of its own, and
the measured cost is the sub-engine's. Only a tail invocation qualifies: a handler that reads the body's result — `do`
trapping an error, a `case` predicate coerced to a Boolean, a scrutinee's
last value, `with-precision`'s context teardown, a callback whose count the
seam trims — runs it as it did.

## Container literals are sealed regions of the tape

A pending list or map literal — one the parser wrote and nothing has
consumed yet — evaluates where a word takes it, where a loop's region or a
frame's cleanup collects it, or at the end-of-run sweep. Since 2026-10-09
that evaluation is a **sealed region** of the running tape
(`core/go/sealed.go`), not a pooled container sub-engine: the elements are
spliced right after the pointer as a driven loop of ONE iteration —
`mark (ₗ elements… ) move` — and stepped by `evalSealed` until the move
collapses them. Each piece is what the sub-engine's run was: the
`LoopOpenInfo` paren seals the stack, the mark pushes the context layer
and opens a step budget of the region's own, the close paren resolves the
region's pending forwards (the run's implicit end) and fires the move,
whose collection evaluates a nested pending literal as the end-of-run
sweep did; the driver keeps the residual as the result and the tokens
leave the tape with the pointer back where it stood. A map evaluates one
region per member and per computed key — a member's context layer is the
member's, as its sub-run's was; an interpolation hole is a region too.
Elements or members that are all scalar literals (`[1 2 3]`, `{a:1}`) are
their own evaluation and step nothing (`IsSteplessWindow`'s rule). A
break/continue the elements let out is NUR358's: a loop inside the literal
takes it in place, otherwise the region is abandoned whole and the holding
run resolves the signal; an error is attributed to the driven loops still
live inside the region, which is then unwound and removed before the
run's own fault return runs, so a trapped error finds the tape sound.

Two things to know when touching the engine. **Per-dispatch engine state
is shared with the region.** The dispatch holding the literal may be
mid-match (a pattern evaluating a member, NUR235) or mid-collection, so
the region sets aside what that dispatch keeps live — the resolved-stack
scratch its match reads, the pattern-evaluation flags, the note of a
refusal its match met, the void-group and recovery-raw records, the
StackForm recorder — and the TCO paren-depth
guard, which the region's own stepping does not need (`sealedHold`). A
new engine-level scratch buffer or one-shot flag that a dispatch holds
across its argument evaluation belongs in that hold. **The analysis pass
keeps the sub-engine** (`sealsLiterals`): its recorder brackets and
top-frame rules read the sub-run's flags (`ElemEvalRecordable`, `IsTop`),
and so does an engine with no tape to run on (`AutoEvalConsumedList`'s
`NewTop`). A sub-engine still runs inside the elements for a `=>`
callback and a foreign module fn.

## Signature Ordering (CRITICAL)

There is exactly **one** argument-positioning convention in this
kernel, and it holds at every arity:

> A signature binds its args **in sig order**. Matching fills
> positions from the **forward stack** — the tokens after the
> word, in written order — up to that signature's barrier, then
> fills every position still empty from the **value stack** in
> reverse: the next position takes the top of the stack, the one
> after it the next-deeper value, and so on.

Two-arg words are **not** a special case; there is no "swap
form". The single source of truth is `MatchSignature`
(`core/go/engine.go`). Args flow through every dispatch path in
this order with **no reordering at any handoff** — never swap,
reverse, or re-permute args between MatchSignature and the
handler.

Two consequences worth naming, because they surprise readers:
all args on the value stack yields **Forth order** (top is
sig[0]); all args written forward yields **written order**, which
for a non-commutative handler reads backwards — `sub 1 3` is `2`,
since `sub` computes `args[1] - args[0]`.

Concretely:

- `Signature.Args[0]` (native kernel words): top of stack.
- `FnSig.Params[0]` (boru `def fn […]` definitions, module FnDef
  wrappers): also top of stack. Empirical: boru source `def f fn
  [[a:Integer b:String]…]` called as `f 1 "x"` (forward form)
  binds `a=1` (sig[0], first forward arg) and `b="x"` (sig[1]).
  Stack form `"x" 1 f` is mirror-equivalent: top `1` → a, deeper
  `"x"` → b.
- `args[i]` in every handler — registered native, InstallFnDef
  closure, CallBoru, execFnDefSig — is the i-th sig position from
  the top.
- `args.N` boru accessor: returns `args[N]` directly.
- Body-token push (unnamed params via CallBoru / InstallFnDef /
  execFnDefSig): appends `args[0]…args[N-1]` in order, no
  reversal. Body frame contains `args[0]` at the bottom and
  `args[N-1]` on top. **Arguments enter the frame RESOLVED** — the
  step region starts after them (`FrameOpenInfo.ArgSpan` on spliced
  frames, `Engine.startAt` on sub-engine runs), so an argument with
  active step semantics (a Function value, an `__SP` marker) is
  inert data exactly like a named binding; it acts only where the
  body uses it. See design/legacy/ARG-SEMANTICS-UNIFICATION.0.ignore.

There is **no exception path**. Anything that looks like a
"reordering" elsewhere is either:

- `matchSignature`'s top-down stack walk
  (`stackVal := resolved[len(resolved)-1-j]`), which is how the
  one convention is implemented (not a reordering of args, but
  the rule itself).
- `rearrangeForForward` (engine.go:1124), which fixes the stack
  layout AFTER forward collection so that matchSignature's
  top-down walk produces the correct sig assignment. Part of
  matchSignature's machinery; not a separate path.
- A handler that, by convention, computes `args[1] OP args[0]`
  (notably non-commutative math like `sub`). That's how the
  handler INTERPRETS its received args for natural source
  reading — args are still delivered in sig order.

Forward-argument gathering itself is TWO phases — a plan-time token
walk (`resolveForwardArgs` + `matchSignature`) and a run-time arrival
loop for parked Forwards (`stepLiteral`'s collection block, committed
early at statement boundaries by `commitBarrierForward`). They enforce
coordinated stop conditions that can drift apart — read
`design/FORWARD-COLLECTION-PHASES.10.md` before touching either phase.

### Surface form recommendation

Every surface form is the SAME ONE split rule — collection moves
forward until the barrier, then continues on the value stack in
reverse. Forward args fill sig positions 0..k-1 in written order;
the remaining positions fill from the stack prefix, top-down.
There is **no "swap form"** and **no two-arg special case**: both
phrasings are legacy misunderstandings and must not appear in
code, comments, or docs.

Where the split falls is the only thing a call form chooses. For
sig order (a, b, c) with barrier 3, all of
`f a b c ≡ c f a b ≡ c b f a ≡ c b a f` are the same call. At two
args the same holds: `a f b` is just k=1 (b → sig[0], a → sig[1]),
so `a f b ≡ f b a ≡ a b f` (e.g. `10 sub 3 ≡ sub 3 10 ≡
10 3 sub = 7`). What trips readers is that `a f b` and `f a b` are
DIFFERENT assignments — different splits of the same operands —
so `sub 10 3 ≡ 3 sub 10 ≡ 3 10 sub = -7`. Nothing about that is
specific to arity 2; it is the rule reading operands where
they sit.

Two surface conventions follow (STYLE-GUIDE.md §S2):

- **Infix form for words read as infix operators** — `add`, `sub`,
  `mul`, `div`, `mod`, `pow`, `and`, `or`, `lt`, `lte`, `gt`,
  `gte`, `eq`, `neq`. Write `1 add 2`, `10 sub 3`, `n lte 1`: one
  operand on the stack, one forward. Binary handlers compute
  `args[1] OP args[0]` precisely so this split reads as written.
- **Forward form `f a b c` for everything else** — declared param
  order matches written argument order (sig[0]=a, sig[1]=b, …).
  Reach for a stack-side split only where a pipeline has already
  left the operands on the stack.

### Trivial-delegation wrapper short-circuit

Module FnDef wrappers built via `makeXxxFnDef` / `wrapXxxFnDef`
helpers have a body of `[Word(inner-native-name)]` — pure
delegation to an inner native of the same name. `execFnDefLiteral`
detects this shape via `isTrivialDelegationBody` and short-circuits
to direct `execMatch` dispatch on the inner native's matched sig,
bypassing CallBoru and body-token execution entirely. Args flow
straight through; no reordering, no body splicing, no sub-engine.
boru fns defined in module preambles (named params, real bodies —
e.g. `decision.cond`) take the longer CallBoru path, where their
named params bind to args[i] in i-order without any push reordering.

When adding a new dispatch path (a new way to invoke an
`FnDefInfo` or `FnSig`), match `matchSignature`'s convention and
route through the existing helpers rather than reimplementing
arg-position logic.

## No Zero-Value Overload (CRITICAL)

A struct field MUST NOT use the Go zero value (`0`, `""`, `false`,
`nil`) to mean both "the author omitted this" AND a valid
explicit value. The two meanings are indistinguishable at the
call site and inevitably drift apart when one path needs the
"omitted = default" rule and another path needs the "explicit
zero" interpretation. We hit this exactly with `BarrierPos`,
where `[| a b]` from boru source could not be expressed because
`0` was being silently promoted to `len(Args)` for omitted-field
callers.

When a field needs an "unset" state distinct from a real value:

- **For ints**: use an out-of-domain sentinel and document it.
  `-1` is the canonical choice when the field's valid domain is
  non-negative (`BarrierPos`, `CheckState.StepBudget`,
  `WordInfo.ArgCount`). Initialize the sentinel in the
  constructor (e.g. `NewRegistry`) so the Go zero never reaches
  consumers.
- **For pointers / interfaces**: `nil` IS unambiguously "unset"
  when the type has no zero-value inhabitant — fine to use.
- **For booleans**: don't try to overload. Add a second field
  (`PathonInfo.Abs` plus an `AbsSet bool` if both states matter)
  or split into an enum.
- **For strings**: empty string is rarely a valid user value,
  but if it could be, use a `*string` or a separate `XSet bool`.

Resolve the sentinel **exactly once, at a single boundary** —
the registration / construction point — so every downstream
consumer sees a fully-normalised value. Don't sprinkle the
default substitution across every reader; that's how the
ambiguity sneaks back in. Current examples:

- `upsertFnDef` (`registry.go`) — sentinel-resolves
  `Signature.BarrierPos == -1` to `len(Args)` or `0` based on
  the `forwardArgs` flag, then stores. Every read of
  `BarrierPos` after this is an explicit value.
- `NewRegistry` (`registry.go`) — initialises
  `CheckState.StepBudget = -1` so the Go zero on a freshly-
  constructed registry doesn't get mistaken for "abort
  immediately." The engine's check-mode loop substitutes
  `DefaultCheckStepBudget` only for the sentinel; an explicit
  user-set `0` is honored as "abort on first step."

When you find a field that violates this rule, treat the audit
as the BarrierPos cleanup precedent: pick a sentinel, audit all
construction sites (an AST-based rewrite is fine for bulk),
move resolution to a single boundary, remove every conditional
that substituted on the zero value.

## Payload-presence vs value-mode (CRITICAL)

Do NOT write `v.Data() == nil` (the field spelling `v.Data == nil` before
no-copy phase 4) in consumer code. The raw probe is an
overloaded smell: across the kernel it has meant three different
things — "v is a bare type literal", "v is not a concrete value", and
"there is no payload to read" — and those intents genuinely **diverge**:

- A list/map **carrier** (`NewCarrier(TList/TMap)`) carries a
  `ChildTypeInfo` payload, so `v.Data != nil`, yet it is NOT concrete.
  That non-nil payload is load-bearing: it's how a carrier satisfies
  `positionalMatch`'s concrete-list/map rule (`signature.go`).
- The `None` **type literal** has `Data == nil` like every other
  literal, but dispatch treats `None` as a *value* (handlers return
  `NewTypeLiteral(TNone)` for "no value found").

So `Data == nil` is neither the negation of `IsConcrete` nor the same
as `IsTypeLiteral`. State the intent with a named predicate (all in
`util.go`, re-exported via `native/aliases.go`):

| Intent | Predicate |
| --- | --- |
| v is its own lattice node (naming, ordering, identity dispatch) | `IsBareTypeNode(v)` — exactly `Data == nil && !Carrier`; INCLUDES None/Any/Never |
| v may be used as a type **constraint** (None excluded) | `IsTypeLiteral(v)` |
| recover a type's declared structure | `core.TypeContentOf(v)` — a bare node's `TypeBody` stamp, or v itself when it already IS type content |
| v carries a real, readable payload | `IsConcrete(v)` |
| handler needs a concrete list/map | `RequireConcreteList/Map(v, op)` |

Since the Stage 2 flip every NAMED type evaluates to a bare node, so
node-ness alone is NOT a constraint key: a kind that enforces
membership through a Unifier (DepScalar, predicate, disjunct,
negation, FnUndef, binding-body) must be routed by
`core.HasConstraintUnify`, or the constraint is never run
(design/legacy/TYPE-REPRESENTATION.1.ignore §N3 — the typed-def reparent arm's
gate is the model).

A raw `.Data() == nil` probe outside the files that legitimately test
payload presence at the lowest level (the value/predicate/classifier home,
the rendering and comparison primitives, and carrier construction) is a
defect: add a predicate, not a probe.

## Sealed Payload (CRITICAL)

`Value.Data` is a sealed interface: `core.Payload`. Only types
with the unexported `payloadMarker()` method satisfy it, and the
method is only definable in this package. The interface also
requires `IsTypeContent(parent *Type) bool` — the ONE
type-recognition seam (design/legacy/TYPE-REPRESENTATION.1.ignore §N4):
`IsTypeBody` asks the payload instead of enumerating shapes. The seal closes the
historical `Data interface{}` hole — `Value{Parent: TInteger,
Data: "hello"}` is a **compile error**.

Payload variants live in `core/go/payload.go`. Two flavours:

1. **Wrapper variants** — for Go built-in types we can't add
   methods to: `IntPayload{N: int64}`, `StrPayload{S: string}`,
   `BoolPayload{B: bool}`, `FloatPayload{F: float64}`,
   `AtomPayload{Name: string}`, `PathonPayload{Info: PathonInfo}`,
   `MicronPayload{Fields *OrderedMap}`,
   `ListPayload{Elems: []Value}`, `MapPayload{M: *OrderedMap}`,
   `ParenExprPayload{Toks: []Value}`,
   `InterpStringPayload{Parts: []InterpPart}`,
   `TimePayload{T: any}`, `DurationPayload{D: any}`,
   `TimezonePayload{Loc: any}`, `MaterializerPayload{M: Materializer}`,
   `NonePayload{}`, `ExtensionPayload{Body: any}`.

2. **Direct variants** — core-defined struct/pointer types with
   `payloadMarker()` added in payload.go: `WordInfo`,
   `*ForwardInfo`, `*MarkInfo`, `*MoveInfo` (the three allocated with
   their datum since no-copy phase 4), `ReturnCheckInfo`,
   `DefCleanupInfo`, `FrameOpenInfo`, `ModuleDesc`, `FnDefInfo`, `FnUndefInfo`,
   `DisjunctInfo`, `ChildTypeInfo`, `CodeEffectInfo`, `RecordTypeInfo`,
   `OptionsTypeInfo`, `TableTypeInfo`, `TableData`,
   `ClassTypeInfo`, `ClassInstanceInfo`, `*StoreInstanceInfo`,
   `*StoreShapeInfo`,
   `ResourceTypeInfo`, `ResourceInstanceInfo`,
   `*TimeoutInfo`, `*IntervalInfo`,
   `ErrorInfo`, `CalDurationData`, `DepScalarInfo`,
   `PathonInfo`, `MicronTypeInfo`, `noneSentinel`.

When adding a new kernel-known payload shape, register the
marker in `payload.go` (either as a wrapper struct or with a
`func (Foo) payloadMarker() {}` line) AND add its `IsTypeContent`
arm in `payload_typecontent.go` — constant for type-only payloads,
value-state-derived for the shared variants (`MapPayload` reads the
Implicit flag, `ExtensionPayload` its nested host-type-body marker).
Without both the Go compiler refuses to put it in a Value.

For plugin/host-supplied payloads, use `ExtensionPayload` — its
`Body any` is the explicit escape hatch the kernel does NOT
inspect. Two accommodations, both identity-only and neither
reading a field (from the retired NUR031's equality work):
`moduleDescIdentity` asserts `Body` to the kernel-owned
`*ModuleDesc` for POINTER IDENTITY — the Module descriptor is an
identity-equal opaque handle — and `hostPayloadIdentity` compares
two `Body` boxes with `==` so a sealed host payload is at least
`eq`/`deq` to ITSELF (an uncomparable body answers false rather
than panicking). Both live in `core/go/compare.go`; `handleKind`
in `compare_deqkey.go` mirrors the descriptor half for the
bucketed scans. A host type wanting a structural `deq` installs
the `DeepEqualer` capability, which is consulted first.

## Type Behavior

Every `*Type` carries a `Behavior` field of type
`TypeBehavior`:

```go
type TypeBehavior interface {
    Match(v Value, t *Type) bool
    Format(v Value) string
    Equal(a, b Value) bool
}
```

`DefaultBehavior` is the kernel's no-op: `Match` delegates to
`v.Parent.ConformsTo(t)`, `Format` delegates to `v.String()` (with
the dispatch carefully avoiding re-entry), `Equal` delegates to
`valuesEqualDefault`. Every type registered through the kernel
paths gets `DefaultBehavior` if the caller doesn't supply one.

A kernel Behavior's `Format` and `Equal` are for callers OUTSIDE a walk.
Inside one — a render or a comparison already under way — the walk does
not call them: it reads which kernel renderer or comparison the Behavior
is (`formatRouteOf`, `equalRouteOf`, by the Behavior's exact type) and
runs that on its own depth count. A Behavior named in neither is a leaf,
and its own method is called — every Behavior outside the kernel, unless
it names the Behavior its method is (`FormatDelegating`,
`EqualDelegating`), when the route follows it there, or reads what the
value holds on the walk's count (`WalkFormatter`, `WalkComparer`), when
the walk hands it a `ValueWalk` at its own depth. So a new kernel
Behavior is named in both routes, or listed as a leaf with the reason its
method walks no value (`TestKernelBehaviorsAreRouted` fails otherwise).
See "Walking a value" below.

Types with semantics the kernel can't infer (time formatting,
matrix rendering, predicate-type matching, refinement-type
matching, plugin types) supply a custom Behavior:

- `basic/go/content/native_temporal.go` — Time family Behaviors.
- `basic/go/content/types_timer.go` — Timeout/Interval Behaviors.
- `pure/go/bytes.go` — Bytes Behavior (render/order/size/bake).
- `basic/go/content/types_handles.go` — Patrun/Pid/Service Behavior shells
  (the matcher/service state stays in lang and implements the
  delegation interfaces there).
- `pure/go/modules/matrix.go` — Tensor/Matrix/Vector Behavior.

The dispatch in `Value.String` walks the Parent chain so
descendants of a type with a custom Behavior inherit it — e.g.
`Node/Map/Inspect` (descendant of `Node/Map`) inherits the
`Node/Map` map-formatting Behavior without per-subtype
registration.

Optional capability interfaces (`Comparer`, `Hasher`, `Walker`,
`IdealConverter`) let a type opt into extra operations without
expanding the required `TypeBehavior` interface.

`IdealConverter` (`convert_ideal.go`) gives an Ideal value a
conversion to a Map or List via the `convert Map <v>` / `convert
List <v>` words. Dispatch walks the value's Parent chain for the
nearest implementation (like the `Comparer` walk); the base `Ideal`
behavior is the terminal fallback returning `{}` / `[]`, so every
Ideal — built-in or user-defined, in Go or boru — is convertible.
Return `ErrNoConverter` to decline and keep walking. Concrete
projections are installed for Class instances (→ fields), Store
(→ entries), Error (→ {message}), Table (→ rows /
columnar map), and — in their owning packages — Module
(→ descriptor), Tensor/Matrix/Vector (→ nested
rows / {shape,values}), Fetch Request/Response (→ their map), and
Timeout/Interval (→ {id,ms}). Each is a behavior whose `Format`
delegates to the kernel default so rendering is unchanged.

## Where a Type Lives (kernel/domain boundary)

**Rule**: a type stays kernel-declared (in
`core/go/typetable.go::builtinDecls` and `core/go/types.go`'s `T*`
constants) **iff** one of these holds:

1. The parser emits it directly: `Integer`, `Float`, `String`,
   `Boolean`, `Atom`, `None`, `List`, `Map`.
2. The interpreter loop branches on it structurally: `Word`,
   `Forward`, `Mark`, `Move`, `OpenParen`, `CloseParen`, `End`,
   `ReturnCheck`, `DefCleanup`, `ParenExpr`, `InterpString`,
   `Module`.
3. It is a meta-type used by `is`/`typeof`/`inspect`: `Type`,
   `Function`, `FnUndef`, `Disjunct`, `Enum`. (`FnDef` — `Word/__FN`
   — was collapsed into `Function`; ADR-011.)
4. It is a structural type used by `make`/`record`/`class`:
   `Record`, `Options`, `Table`, `ChildType`, `Class`,
   `Resource`, `Store`, `Error`. This grouping is about **kernel
   residence**, not `make`-constructibility: `Store` and
   `Error` are deliberately not `make` targets (NUR018) —
   Stores are minted by the context machinery and Errors by
   `raise`.

   The `Scalar/Micron` structured-scalar family splits across the
   boundary (the Resource/Entity precedent): the IDENTITIES —
   paths, FixedIDs, positional Ranks, interval labels — stay in
   `builtinDecls`, together with the sealed payloads, their
   accessors, and Pathon's construction plumbing
   (`micron_kernel.go`, `core_make.go`), while the CONTENT — the
   twelve leaf validators, the literal grammars, the family
   Behavior/Comparer, `iso4217.go`, and the `-on` naming rule —
   lives in `basic/go/content/micron.go` and plugs back in through
   capabilities (rule 5): the family Ideal is registered per
   registry by `content.InstallMicronIdeals`, the `-on` rule rides
   the `SubtypeNamer` Behavior capability, typed-def minting asks
   `MicronSubtypeMinter`, and the display backstop renders through
   `RegisterMicronRenderBridge`. The kernel names no Micron leaf.

Everything else — domain types like `Date`, `DateTime`,
`CalDuration`, `Matrix`, `Timeout`, `Interval`,
`Fetch{Function,Request,Response}`, all user types, all plugin
types — **flows through `RegisterType`**:

```go
// In the type's owning package:
var TFoo = registerFooType()

func registerFooType() *core.Type {
    t, err := core.Builtin.RegisterType(
        "Ideal/Foo",   // path
        N,             // stable FixedID from the documented per-module range
        "my:module",   // owner id (core.OwnerKernel for kernel-shipped types) — design/OPEN-WORDS.1.md §4
        fooBehavior{}, // optional; nil → DefaultBehavior
    )
    if err != nil {
        panic(fmt.Sprintf("foo: register: %v", err))
    }
    return t
}
```

The var-initialiser pattern (rather than `init()`) is important:
package-level vars that reference TFoo (signature slices in
particular) need TFoo non-nil at slice-init time. Go resolves
var-init dependencies before declaration order.

If something would naturally live in `core/` but the language
layer needs it (e.g. type registration policy, payload-marker
rules), the concern is **language-wide** and belongs here, not
duplicated in lang.

### Two categories — pick by lifetime, not by "is it a user type"

`RegisterType` is for types that are **global and
wire-stable**: one identity for the whole process, a FixedID baked
into serialised Value IDs (`IDOf`; matrix, time, fetch, the timers,
third-party plugins). It is NOT the path for a type that is
**module-scoped or behaves like a boru `def`** — those are
per-registry, have no FixedID, and must not bloat the builtin name
index or the FixedID snapshot.

For the second category, host-Go code routes through the **same
installer the `def` word uses** (`InstallType`), so a Go-defined type
and a source-defined one are indistinguishable — same unifier, canon,
dispatch wiring. Do NOT hand-roll `MintType` + a bespoke `TypeBehavior`
for these; reach for:

| Host need | Use | boru twin |
| --- | --- | --- |
| Any `def`-expressible body (alias, refine, union, negation, record, object, schema, …) | `(*Registry).DefineType(name, body)` → `*Type` | `def Name body` |
| A value/type union | `(*Registry).DefineEnum(name, alts…)` | `def Name (v0 tor v1 …)` |
| Membership as a **Go func** (the one shape `InstallType` can't express) | `(*Registry).DefineMemberType(name, parent, fn)` (mints + binds) or `r.Types.MintMemberType(...)` (mint only — module-scoped, reached via an export, like boru:io's `StreamKind`) | `def Name (refine Base …)` |

`MemberBehavior(func(Value) bool)` is the shared kernel wiring under
`MintMemberType`: one predicate yields Match, Unify, canon delegation
and `is`/dispatch agreement — the same `matchMembership` /
`unifyMembership` contract the boru predicate path (`predicateUnifier`)
routes through (`core/go/membership.go`). Embedders get all of this on
the public surface: `lang.Boru.DefineType` / `DefineTypeFromSource` /
`DefineEnum` / `DefineMemberType`.

## FixedID Allocation

FixedIDs are baked into serialised Value IDs
(`core/go/typetable.go::formatFixedID` produces a 14-char ID, the
node's `IDOf`). Changing an existing type's FixedID is
a wire-compatibility break.

Documented per-module ranges (see
`TypeTable.RegisterType` doc):

```
   1-99       core kernel builtins
   100-999    reserved for future kernel-internal builtins
   1000-1999  Scalar band — Scalar/Time family (1000-1003, basic/go),
              Scalar/Bytes (1009, pure/go)
   2000-2999  Tensor family (retired to boru:matrix-util module mints)
   3000-3999  Fetch family (retired to boru:net module mints)
   4000-4999  Timeout, Interval (retired to boru:time-util module mints)
   5000-9999  kernel/language band: Module 5000 + KeyVal 5002 (core
              builtinDecls, explicit external-band Ranks),
              MiniLangCompiled 5003 (boru:minilang),
              Patrun 5004 / Pid 5007 / Service 5008 (basic/go);
              5001, 5005, 5006 retired — never recycled
   10000+     host / third-party plugin types
```

The regression gate is
`lang/go/test/fixedid_stability_test.go::TestFixedIDStability` — it
snapshots every known FixedID and fails on drift. Adding a new
externally-registered type means:

1. Pick a FixedID from your module's reserved range.
2. Add the path → FixedID entry to the snapshot.
3. The test asserts your type registers at the expected ID.

## Type Lattice Fields

`Type` carries one field populated at registration time:

- `Rank int` — the **unified lattice rank**: one integer giving the
  total order `CompareValues` / `compareTypes` use for every cross-
  type ordering. The scheme:

  | Band | Kernel positional | External / user |
  |---|---|---|
  | Any / None / Never | `1·10¹⁰` | — (degenerate roots) |
  | Scalar branch | `2·10¹⁰`-band | `2.1·10¹⁰` (`externalBandFor`) |
  | Node branch | `3·10¹⁰`-band | `3.1·10¹⁰` |
  | Ideal branch | `4·10¹⁰`-band | `4.1·10¹⁰` |
  | Word branch | `5·10¹⁰`-band | `5.1·10¹⁰` |
  | Type branch | `6·10¹⁰`-band | `6.1·10¹⁰` |

  Kernel types get a positional Rank from `builtinDecl.Rank`
  (positional: parent + depth-scaled offset, so a child always
  ranks above its parent and siblings run least-to-most complex
  — laid out on `typetable.go::builtinDecls`). User types
  (`MintType`) and external builtins (`RegisterType`)
  share a single Rank per branch via `externalBandFor`, so they
  sort AFTER every kernel positional type in the same branch.
  Same-Rank ties break in `compareTypes` by depth → name → id;
  `rankOf` (`compare_types.go`) walks the parent chain as a
  fallback for a `*Type` assembled without one.

## Comparison & Ordering

`CompareValues` runs a three-stage cascade:

1. **LCA Comparer walk.** Walks the lowest common ancestor up the
   parent chain looking for a `Comparer` capability
   (`numberCompareBehavior`, `stringCompareBehavior`,
   `booleanCompareBehavior`, `atomCompareBehavior`,
   `wordCompareBehavior`, `scalarCompareBehavior`). The first
   Comparer found owns the result. Each Comparer can return
   `ErrNoComparer` to opt out (DepScalar payloads do this so
   numeric Comparers don't read DepScalarInfo as a zero float).
2. **Rank fallback** via `compareTypes` (Rank → depth → name →
   ID). Reached when no Comparer applies — cross-family pairs,
   cross-Micron-kind pairs, etc.
3. **Structural compare** (`compareStructural`) when types are
   identical: lists by length-then-element-wise, maps by length-
   then-sorted-keys-then-values, others by `CanonValue` lex. Each
   level down is counted (`cmpWalk`): a pair nested past
   `MaxValueDepth` has no order, and the answer is the
   `evaluation_limit` error — as it is for a value with no canon to
   order by.

**Type-literal-first rule.** Every family `Comparer` opens with
`litVsConcreteOrder(a, b)` — when exactly one side is a bare type
literal (`Data == nil && !Carrier`), it sorts FIRST. Both-literal
pairs delegate to `litVsLitOrder` → `compareTypes` so they order by
lattice Rank. The rule lives in the per-family Comparers (not
`scalarCompareBehavior`, which handles cross-family pairs where
Rank must own the result); the Micron family applies it inside
its family Comparer (`micronBehavior.Compare` — Pathon pairs keep
the verbatim `comparePathons` order) so the rule stays inside the
family without leaking.

Result is a strict total order over distinct lattice nodes, with
one deliberate value-level equivalence: cross-leaf numeric
magnitude (`1 cmp 1.0 → 0`). Full design at
`design/TYPE-ORDERING.10.md`; verification at
`lang/spec/compare.tsv`.

## Walking a value: count the depth (CRITICAL)

A value is bounded by nothing: a loop wraps one a level deeper at every
turn, and a flex container written into itself has no end. Go code that
recurses over a value holds a frame per level, and a Go stack overflow is
fatal — no `recover()` catches it, so it ends the host's process (NUR535).
`core/go/value_depth.go` is the rule's home:

- **Every recursive walk of a value carries a `depthWalk`**, by pointer,
  and takes `enter()` for each value INSIDE the one it is at (`leave()` on
  the way out). Past `MaxValueDepth` (10,000 levels — the parser's bound on
  source and the bridge's on Go data) `enter` fails and the walk is OVER:
  it stops whole, never one marker per refused value, which would walk a
  value that holds itself twice for 2^10000 steps. The renderers share one
  walk (`render`: `Value.String`, canon, print, the Go-payload printer),
  the equalities another (`eqWalk`), the order a third (`cmpWalk`).
- **Never start a count inside a walk.** A renderer that calls
  `v.String()`, `CanonValue(v)` or a Behavior's `Format` on a value inside
  the one it is rendering starts again from zero, and a value that holds
  itself through that call is walked for ever. Use the walk's counted step
  (`w.str`, `w.canon`, `w.json`, `w.deepIn`, `w.in`). A payload the kernel
  has no spelling for is printed by the walk itself (`payloadText`), never
  handed to `fmt`, which would call `String` on each Value inside it. A
  render one walk needs inside another — a canon to compare by, a text to
  convert to — continues the count: `renderWithin(&w.depthWalk)`, never a
  fresh `render`.
- **A Behavior from outside the kernel says what it does.** The walks call
  it as a leaf, with no count of theirs, so a wrapper whose `Format` or
  `Equal` is another Behavior's (a `behave` slot over a type) implements
  `FormatDelegating` / `EqualDelegating`, and the routes follow it to the
  Behavior that renders or compares — read at each walk, so a wrapper that
  renders some values itself answers nil for those. A `Format` that runs
  code which can be refused (a canon body) implements `StrictFormatter`: the
  walk calls `FormatStrict`, and its error is the refusal and nothing else —
  the depth refusal, which is the walk's own, or the nesting count's, which
  `Registry.NestingRefusal` tells from a body's own failure by identity
  (from the run that gave it until the count's next outermost run, so a
  host's strict render after the run and the REPL's echo still tell it).
  The walk carries the count's refusal (`depthWalk.carried`; a walk handed
  another's stop takes it too: `stopAs`, `carry`) and is refused with it as
  it was raised (NUR551).
  An eq or deq body (`ExactEqualer`, `DeepEqualer`) refused at the bound
  stops the equality walk; any other error declines, as before — the
  count's refusal among them, for now (NUR555). A
  Behavior whose text or order reads values the value holds — a Micron
  kind's fields, a Patrun's rule values — implements `WalkFormatter` /
  `WalkComparer`: the walk calls `FormatWalk` / `CompareWalk` with a
  `ValueWalk` at the depth it has reached, the Behavior reads what the
  value holds as steps of it (`Enter` a level down, then `ValueWalk.Text`,
  `ValToString` or `Canon`), and a walk its reading stopped is refused.
  Its `Format` and `Compare`, called from outside any walk, start one at
  the value. A kernel wrapper's `CompareWalk` is the wrapped Behavior's. The
  unifier reads a wrapper the same way: one whose Unify is the Behavior
  beneath it implements `UnifyDelegating`, and the kernel's rule runs as a
  step of the unification that reached it; any other Unifier is a leaf, and
  one that fails because something it ran was refused says so in its
  error's `Err` (the chain stops).
- **Two forms, by who reads the answer.** With no error to return
  (`Value.String`, `CanonValue`, `DeepEqual`, `FormatForPrint`, `ToNative`)
  a refused walk gives a defined answer that says nothing about the value —
  one marker for the whole of it (`ValueTooDeepText`), `false` for an
  equality — and is counted (`ValueDepthRefusals`). The `…Strict` twin
  returns the `evaluation_limit` error (`ValueTooDeep`, `IsValueTooDeep`).
  A walk that stopped on a refusal it carries gives that refusal instead:
  the strict twin returns it as it was raised, and the display shows its
  marker (`<` its detail `>`), not the depth marker — the value may be
  shallow, and the depth refusal would name the wrong limit.
  **A word whose answer is the walk uses the Strict form** — `print`, `eq`,
  `deq`, `canon`, `make`, an interpolation hole, a computed key: an answer
  made up at the limit is not the program's. The form with no error is for
  where the text is only shown: a result display, a value quoted in an
  error message, a log line.
- **The marker is never an identity.** It is one text for every value past
  the limit, so a key, an intern name or an equality built on it joins
  values that differ. Identity by canon goes through `sameCanon` (false on
  a refusal) or `CanonStrict`; a cache keyed by canon goes without the key
  (`predMemoKey`, `macroOperandsKey`). Nor is it an order: a union's
  alternatives are ordered by `altOrder`, which falls to their strict
  canon and orders nothing past the bound, and a word whose answer is the
  union builds it with `SimplifyDisjunctAltsStrict` (`tor`, `tany`,
  `tand`, `tpartial`), which refuses two alternatives it cannot tell apart
  or order. Nor is it a key: `StoreKey` spells a key that is not a scalar
  by its strict canon, and refuses one past the bound (NUR535).

**The unifier counts on the same bound** (`unifyChain`, `unify.go`):
every step into the pair — an element, a field, a child type, an
alternative, a negation's inner type, a type's body — is a level, and a
kernel Unifier whose rule re-enters the unifier (a binding body, a
disjunct, a negation, a function shape) is handed the chain
(`unifyRoute`, `matchRoute`) and runs as a step of it, never as a
unification of its own: one that started from zero at each turn of a
value that holds itself would never stop. A pair past the bound is
refused whole (`unifyRefused`): `UnifyExplainR`'s error is the
`evaluation_limit` refusal (`IsValueTooDeep` reads it), and the forms with
no error (`Unify`, `UnifyR`, `TandValues`, a Behavior's `Match`) answer
no and count it. The words whose answer IS a unification take the error
— `unify`, `is`, `tand`, `tall`, `tor` over two complements (its answer
is their intersection's complement), `case`, a typed `def`, `make`'s
field checks, `set` on a class field, a generic's bound. So do the sites
where a unification is one test among others and its answer is still the
program's: a declared return asks its membership as `IsStrict` (Is with
the refusal as an error) and its pattern as `UnifyExplain`, and so does a
write into a typed container, a child class's field against its parent's
and `TypeUtil.merge`'s fields. `is` compares what its unification handed
back with the value through `UnifiedAsIsStrict`, which reads only what the
unification rebuilt: a container handed back as it stands, at any level,
is the value, unread, so a container that holds itself can be a member.
So does a dispatch's match: a signature's parameter type or pattern it
cannot read to its end is reported to the engine (`sigArgMatchesR`,
`refuseOn`), which raises the refusal at the word before it acts on a
signature — the next signature is no answer, and a catch-all would take
the value. A decision the match is for brackets it (`beginMatch`,
`endMatch`), so a match nested in another keeps its own note, and the plan
keeps apart the refusals of candidates its order rules out — those
deferred behind a match already found, or behind a preferred one
(`planRefusals`). A candidate's tests stop at the parameter they cannot
read, so its refusal counts though another of its parameters might rule
it out (NUR553). The plan walk's prune stays lenient: the
match itself tests every candidate the prune dropped. The engine's probes
on the matcher raise the same way, each inside a bracket of the decision
it informs: a parked word's commit at a statement boundary
(`commitBarrierForward`), a closed window's stack match (`curryOrStack`),
a fn value's (`ExecFnDefSigStackMatch`), a reach-read fn value's claim on
the next token — which stops a forward walk, so `resolveForwardArgs`
brackets the walk — and a completed value call's widening
(`fnValueWouldWiden`). A probe that asks whether any signature claims a
token refuses only where none claims it. A seat with no engine behind it
notes a refusal on a `refusalFlag`: `MatchSignature` answers no match,
and `Registry.MatchStrict` returns the refusal as an error. A matcher host
is told apart by its type (`refusalNoteOf`: the engine, the dispatch's
pattern host over it, a `refusalFlag`), never through an interface, which
would move every caller's flag to the heap. A word that applies a function
value — a callback, a hook, a handler — chooses the signature it runs by
the same match: `MatchFnSig` fails closed, answering no signature for a
refusal, and `MatchFnSigStrict(fn, args, word)` returns the refusal as an
error the word raises; a predicate is applied the same way
(`RunPredicate`), and `is` asks a predicate type's membership as
`IsStrict`. A failure's path
keeps its outermost 64 segments (`withPath`): a path grown a segment at a
time through ten thousand levels was a quadratic copy.

A fn's body and a signature's record pattern are values too, and a program
can compute either (the 3-argument `fn` takes both), so the walks of them
count on the same bound: `WalkBodyWords` stops at it, `WalkBodyWordsStrict`
and `ComputeCaptures` refuse (a word past the bound still runs, so captures
taken from part of a body would be wrong), and a test that reads a body
for a yes or a no — frame state, an effect — answers yes for a body it
could not read to its end.

Count nesting, not length. A store's prototype chain is a sequence of
layers (every write adds one, so a loop makes it as long as it runs), and
a walk along it is a loop with no level of the count: the clone copies a
context written ten thousand times and more whole, each layer's values a
level beneath the store.

The recursive walkers of a value that three static audits of this module's
call graph found (2026-12-04) — the second kept only the cycles that pass
through no count, the third followed a call through a variable bound to a
closure and a function named as a value — count, or are bounded by what
reaches them: a test that answers a yes or a no over a value it could not
read to its end answers the careful way — it captures, it is shared, it is
active, it is not inert, it does not match, it is not pure — and a new
recursive walk counts in the same way, or says in its doc comment what
bounds it. A chain — a type's parents, a Behavior's wrappers, a
placeholder's bounds, the call graph — is a sequence, read by a loop like
the store's.

**Read a value once at each level.** A walk that asks two questions of
the same value, where the answer to one is to ask the other
(`walkA(v) || walkB(v)`), reads it twice at every level, and a value n
levels deep 2^n times. The count does not save it: 40 levels is far
inside the bound, and 2^40 reads take hours. `IsInertConst` did, over a
union nested in unions, until 2026-12-04 (`constOrBodyIn`).

Code above the kernel counts on the same bound through `ValueWalk`
(`Enter`/`Leave`/`Over`, and `Refused(word)` / `Marker()` for the refusal
and the marker of where it stopped, never `ValueTooDeep` by name, which
would rename a refusal it carries), and a refusal there is counted with the
kernel's: the check pass's walks do (`check/go/value_depth.go`), `do`
over a map does (`basic/go/native_control.go`), and so does every walk of
a value in the layers above — the conversions between a value and Go data
(`pure/go/godata.go`), the readers and the writers
(`pure/format/go/walk.go`), the array words and `walk` (`pure/go`), the
tests a value is shared or may be sent
(`praxis/go/modules/timeutil/await.go`, `praxis/go/process/process.go`),
the query builder (`praxis/sqlite/go/query/walk.go`). A walk above the kernel that falls to
a value's print — a conversion with no other spelling for it — takes it
as a step of the walk (`ValueWalk.Text`, which renders from the depth the
walk has reached and stops the walk with a render that stopped), never
from `v.String()`, which starts a count of its own; a walk that is over
renders nothing. The base layer's Micron Behavior and the language
layer's Patrun render what a value holds the same way, as steps of the
walk a kernel walk hands them (`WalkFormatter`, `WalkComparer`, above).
The modules' own walkers count on `ValueWalk` too — a census, a doc, a
widget tree, a query's subject, a tensor's lists, a grammar's maps
(`lang/go/modules/value_depth_walkers_test.go`; the doc's,
`pure/go/modules/fmt_depth_test.go`). The formatter walks its
tree on stacks of its own, and lays out no source nested past the
parser's limit (`formatter.MaxNesting`), under a budget on the text a
layout builds. The engine's re-run of a group at its close is no walk of
a value, but it nests on the Go stack too, a frame for each frame it
closes from inside its own call: the nesting count holds it
(`rerunStackCost`, `evalstack.go`).

## Value's Method Surface Is Deliberately Tiny

`Value` exposes these methods (plus the `AsConcreteX` handler
accessors, and since no-copy phase 4 the body accessors that stand where
its fields did — `Data`, `Parent`, `IsInternal`, `Origin`, `Carrier` and
their copy-on-write setters; see "Values are not copied"):

- `Is(t *Type) bool` — canonical dispatch. Routes through
  `t.Behavior.Match(v, t)`.
- `String() string` — `fmt.Stringer` interface.
- `TypeBody() (Value, bool)` / `SetTypeBody(body Value)` — the type
  NODE's declaration stamp (the Stage 2 flip,
  design/legacy/TYPE-REPRESENTATION.1.ignore §N2): `installTypeBinding` stamps
  the declared content at mint time, and consumers recover it through
  `core.TypeContentOf`.

Every former `IsX` / `AsX` accessor is now a free function in
this package. `Value.AsInteger()` → `core.AsInteger(v)`. The
lang-layer aliases re-export them so `engine.AsInteger(v)` works
from lang/* packages.

Do NOT add new methods to `Value`. Add free functions instead.
Methods on `Value` accumulate API surface and become coupling
points; free functions are equally callable and can be moved
between packages without affecting the kernel.

## Values are not copied (CRITICAL)

The maintainer's policy of 2026-10-09: *Value structures should never
need to be copied.* The review and the phased plan are
`design/VALUE-NO-COPY.0.md`; every copy allowed to remain is a row of
`design/VALUE-NO-COPY-EXCEPTIONS.0.md` (approved 2026-10-12). A change
is measured against its rules:

- A Value has ONE owner until it is published — bound by `def`, stored
  in a container, captured, pushed to a second cell, interned in a
  pool, handed to a host. After that nothing writes it through any
  reference; a stage may write only a Value it uniquely owns.
- Read a Value where it lives, through a pointer into its slot
  (`&xs[i]`, a pointer parameter), instead of copying it out.
- Minting a new Value from parts (a new container sharing its elements,
  a retag built from a payload) is construction, not a copy.
- A copy that is not covered by an exceptions row is a defect.

**A Value is a handle on a shared Datum** (phase 4, 2026-10-15;
`core/go/value.go`, `core/go/datum_shared.go`). What a value IS — its
payload, its Parent, its type-node metadata (`tmeta`), its element
constraint, its module-namespace facet, the kind flags and a builtin
node's interval labels — is a `Datum`, shared by every holder of the
value and never copied. A `Value` is one holder's 24-byte handle: a
pointer to the Datum plus that holder's occurrence state (the record and
the flags below). Copying a Value copies a reference and an occurrence —
a cell record, the exceptions list's C1 and R4 — never the value.

- Read the body through the accessors: `v.Data()`, `v.Parent()`,
  `v.IsInternal()`, `v.Origin()`, `v.Carrier()` (value receivers, so a
  map element or a call's result reads directly), and in core
  `v.body()`. The zero Value has no Datum and reads as the zero datum.
  A hot accessor in core reads the datum pointer once, in one guard
  (`if d := v.d; d != nil && d.tmeta != nil { … }`), never as a chain of
  `body()` calls: each inlined guard runs its own coverage counters, and
  the merged ADR-008 gate instruments every package, so a chained
  accessor nearly doubled the instrumented runtime of the check-heavy
  langspec tests (design/VALUE-NO-COPY.0.md §9, phase 4).
- A body write through a handle — `SetData`, `SetParent`, `SetCarrier`,
  `SetOrigin`, and core's `cow()` — gives THAT holder a
  Datum of its own built from the old one's parts (copy-on-write), so it
  reaches exactly the holder it is made through, as a write to a by-value
  field did. Prefer constructing a value whole (`NewValueRaw`, `ValueOf(&
  Datum{…})`, the mint family) to minting then setting: each set is an
  allocation.
- Never write a Datum in place once a handle on it has been copied. The
  one exception is construction-time setup of the builtin lattice
  (`labelIntervals` stamps each builtin node's labels on its own datum).
- Values whose datum carries nothing per instance share one built at init
  (`datum_shared.go`): booleans, none, the empty string, integers in
  [-1024, 4095], the paren and end markers, a reach's `dot`/`dotr` words,
  the collection kernel's probes, and each forced-stack word
  (`forceStackWord`). A shared probe is copied into a local handle before
  it is handed out.
- The engine's per-step markers hold their payload by pointer, allocated
  with the datum in one object (`newCoDatum`, `setCoPayload`):
  `ForwardInfo`, `MarkInfo` and `MoveInfo` are Payloads only as pointers,
  so a by-value one cannot be boxed. A marker that takes a new state takes
  a new co-allocated datum: a holder that kept the old one keeps the old
  state. Read them through `AsForward`/`AsMark`/`AsMove` (a copy), and
  never write a field through the pointer: copy it and construct.

**Enforcement: `make vet-copies`.** `core.Datum` carries a zero-size
`noCopy` marker, so go vet's copylocks analyzer reports every by-value
copy of a Datum (and of a struct holding one by value).
`scripts/vet-copies.sh` runs it, with the bulk-copy analyzer of
`tools/vetcopies` (the built-in `copy` and a variadic `append` over a
`[]core.Datum`, which copylocks cannot see), in every `go.work` module
and holds each module's NON-TEST counts to `tools/vetcopies/ceilings.tsv`
— zero everywhere since phase 4; it also fails on a copy of any other
lock. A `[]core.Value` is an array of handles, so its copies are not
counted. The ordinary vet lanes run `-copylocks=false` (and
`.golangci.yml` turns govet's copylocks off), so this is the one lane
that sees either. The commit gate runs it on the touched modules and
CI's `vet-copies` job on all of them. The ceilings only go down, and a
failing run lists the findings on the lines the change touched.

**Reading a Value without copying it** (phase 1, 2026-10-12):

- `Tape.Ref(i)`, `CollectWindow.Ref(i)`, `ReadList.Ref(i)`,
  `DefTable.TopRef(name)` and `DefTable.TopValue(name)` (what the binding
  denotes: a value binding's Body, a type binding's node) hand out a
  pointer to where the cell, the element or the binding lives, and
  `Tape.SetFrom(i, &v)` writes a cell from where the value lives. A tape pointer dies at the tape's next
  edit (Set, Insert, Remove, Splice, MoveGap, grow, Reload): read through
  it at once, and snapshot what you need before the tape moves —
  `stepWord` keeps its cell's `pos` for that reason. Never write through
  a pointer into a shared value (a list element, a binding); the engine
  may write a cell IT owns in place (`ClearAscribed(e.Tape.Ref(j))`, the
  forward-arg permutation in `rearrangeForForward`).
- The token-kind and classification predicates take `*Value`
  (`IsWord`, `IsForward`, `IsOpenParen`, …, `AsWord`, `AsForward`,
  `AsMark`, `IsConcrete`, `IsBareTypeNode`, `IsTypeLiteral`, `IsDisjunct`,
  `SigTypeMatches`, `SigArgMatches`, …), and Value's accessors have
  pointer receivers (`String` stays by value for fmt). Pass `&v`,
  `&args[i]`, `e.Tape.Ref(i)`; in a test, a non-addressable value goes
  through the package's `addrOf` helper.
- A pointer parameter must not escape, or every caller's `&v` moves to
  the heap: no interface call takes it (`Payload.IsTypeContent` takes the
  owner's Parent for that reason; `Value.Is` runs the default Match in
  place — `defaultMatcher`), and a re-export of such a function is a
  wrapper func, never a function variable (fnvaralias). Check a
  conversion with `go build -gcflags=-m` against the previous commit's
  "moved to heap" list.
- `ClearAscribed(&slot)` drops a dispatch ascription from a slot the
  caller owns; `StripAscribed` stays for the copying form.

**Occurrence state is the holder's** (phase 3, 2026-10-13;
`core/go/occurrence.go`; in the handle since phase 4). A Value has no ID, position, ascription,
source-binding, name or flag fields: the identity, the source position,
the `as` ascription, a gradual read's source binding, the name a binding
gave a fn value and a quoted atom's referent live in an
immutable record behind one pointer (`occ`, nil for most values), and the
occurrence flags — quoted, eval, undefined, failed dispatch, reach group,
dynamic, applied, return-trimmed, signature-matched — are bits of the
handle. Read and write them through `IDOf`/`SetID`, `Pos`/`SetPos` (and
`WithPos`/`ThreadPos` to share another value's position record, which
allocates nothing), `AscribedType`/`SetAscribed`, `DynFrom`/`SetDynFrom`,
`FnNameOf`/`SetFnName`,
`AtomReferent`/`SetAtomReferent` and `IsQuoted`/`SetQuoted` and their
siblings. A setter repoints or rewrites only the holder it is called on —
the tape cell, the stack cell, the binding — never a record another copy
shares, so it is a write to that slot, exactly as a by-value field was.
Do not add a field to the handle or the Datum (`TestValueHeaderSize`
pins them at 24 and 64 bytes — 64 is the Datum's allocation size class):
per-occurrence state belongs in the record or the flags, per-type state
in `tmeta`.

Three consequences to keep:

- **A binding names its holder.** `def a (f/v)` gives the holder the name
  (`SetFnName`); the fn payload keeps the name it was constructed under and
  is never copied to carry another. Read a fn value's name with
  `FnNameOf`, not `FnDefInfo.Name`.
- **A handler's results are not written.** `execMatch` stamps the call
  site's position on them in the tape cells the splice copies them into
  (`stampResultCells`), so a handler may hand back a
  run it shares — a leaf fn frame returns its memoized skeleton. A
  consumer that must change a result builds its own value or run and
  never writes the handler's (the callback seams and collectors are not
  yet audited for this; exceptions E5). A run given as parts goes onto
  the tape with `Tape.SpliceRuns`/`ReloadRuns`/`NewTapeWithRuns` or
  `Engine.RunParts`, each part copied once; do not assemble a buffer for
  the tape to copy again.

## Type installation

A capitalised `def Foo body` installs a type binding (the
TYPE-UNIFORM syntax: `def` binds, `make` instantiates, `refine`
constructs — the legacy `type`-binder / `object` / `record` /
`table` / `untype` words were removed in Phase 3, and the `type`
constructor was renamed to `refine`).

The single source of truth is `core/go/core_type.go::InstallType`. It
validates `body` is a valid type body, mints the lattice identity
via `TypeTable.MintType` for every declaration kind EXCEPT an alias
(`def Foo Integer`), which ADOPTS the canonical aliased node via
`PushTypeAdopted` (`Minted=false`), binds it in the single `DefTable`
(`PushType`, carrying the minted `*Type`), and stamps the declared
content onto the node (`installTypeBinding` → `SetTypeBody`).
`def`'s handler delegates here for capitalised names regardless of
which layer (basic or lang) registered `def` — do not fork the logic.
`undef` of a capitalised name pops the binding and retires the type
only when the binding MINTED it (`DefEntry.Minted`); an adopted
alias node is left in the lattice.

If you need to extend the installation policy (a new name shape, an
extra validation rule), modify `InstallType` so every layer picks
it up.

## Canonical `*Type` Pointers (CRITICAL)

Because `type Type = Value` a "type literal" is dual: a `Value`
with `Data() == nil` that is a COPY of its lattice node's handle — sharing
the node's Datum — of the `*Type` a type table minted or registered
(`TypeTable.byID`). Code that
takes `&v` of a type-literal Value (or of `NewTypeLiteral(t)`'s
by-value return) holds a pointer to the copy, not the node. Every
copy shares the node's metadata (`tmeta`), so a `behave` rewrite
reaches it, but pointer identity does not: a map keyed by `*Type`,
an `a == b` fast path, or a Parent stamped on a new value would hold
the copy.

**The discipline:** a `*Type` that may have come from a literal goes
through `core.NodeOf(t)` (re-exported as `NodeOf` in `basic` and
`native`) before it is stored, compared by pointer, or written
through. The metadata names its node (`typeMeta.node`, set by every
mint and registration — `MintType`, `RegisterType`, the builtin
table, `Adopt`), so `NodeOf` needs no registry and cannot be misled
by an ID another registry also minted; an ad-hoc `*Type` no table
registered comes back unchanged. `ValueType`, `TypeNodeOf`,
`CarrierOfLiteral` and `denotedType` already return the node
(`literalNode`), and allocate only for an ad-hoc literal, which has
none.

`NodeOf` retired `CanonicalType(r, t)` (no-copy phase 3, decision 5
of design/VALUE-NO-COPY.0.md), which looked the pointer up by ID in
one registry's table and handed back the copy itself for anything
that table did not hold: a retired type, a sandbox's mint, another
registry's type.

Call sites that canonicalize this way include:

- `core_type.go::InstallType` — bare type-literal body parent.
- `fn_params.go::LookupDefType` — type-name → body lookup.
- `fn_params.go::ResolveDefType` — bare-literal Value → `*Type`.
- `lang/native/native_type.go::refineBareHandler` — `MintRefinePrefab`
  parent.

See `design/legacy/TYPE-CANONICALIZATION.10.ignore`.

## Typed-Def Reparent

Every typed-def path that rewraps a value's `Parent` to a refine
subtype's `*Type` routes through `core.MintRetagged(&v, def)` (re-
exported as `basic.MintRetagged`; lang calls core's directly). It
CONSTRUCTS the retagged value from v's parts (`core/go/mint.go`, the
B6 constructor family of design/VALUE-NO-COPY-EXCEPTIONS.0.md) — the
payload, facets, position, identity and occurrence flags are v's, the
`Parent` is def — and never writes v. It replaced `ReparentValue`,
which returned a by-value copy with `Parent` overwritten (no-copy
phase 3).

The invariant the constructor codifies: NEVER mutate `Parent` on a Value
that was returned by `Unify` when Unify could have swapped to a
type-literal side (`Unify(1, Foo-literal)` returns `Foo-literal`,
not `1`, when Foo is a strict subtype of Integer). The refine-bare
reparent originally got this wrong and stored the Foo type literal
as the binding instead of the integer body. The rest of the family
builds the other values that differ from an existing one in a single
part: `MintPayload` (a new payload, e.g. a freshened class default or
a stamped fn), `MintFresh`/`MintLike` (an identity of its own),
`MintCarrierFrom` (a carrier join's result), `MintElemTyped` (a flex
retag). Never write `x := v; x.Parent = t`.

Current reparent callsites:

- `defTypedHandler` predicate-type branch.
- `defTypedHandler` refine-bare branch.
- `defTypedHandler` FnUndef branch.
- (the class-type branch uses `core.MakeObject` to construct an
  instance rather than reparenting — different shape, same intent.)

## Refine ↔ Def Constructor Protocol

`refine BaseType` (the bare 1-arg form) and `def Foo BaseType` (the
alias form, no `refine` word) MUST produce indistinguishable Values
at the binding site if the protocol is field-coincidental — both
have `Data == nil` and the same `*Type` ancestry. They are NOT the
same:

- `def Foo BaseType` — alias. Foo's body IS the input type
  literal. `typeof x` for `def x:Foo …` resolves to the input.
- `def Foo refine BaseType` — fresh subtype. Foo gets a minted
  lattice node with `Parent = BaseType`; the body bound to Foo is
  the new lattice's type literal.

The protocol channel between the two forms:

- `TypeTable.MintRefinePrefab(parent) *Type` — what
  `refineBareHandler` emits for the bare 1-arg form.
- `IsRefinePrefab(v) bool` — what `InstallType` matches to take
  the rename-and-bind path. Anything else falls through to the
  alias path.

Do NOT detect the prefab via inline field probes (`Origin ==
OriginUserDef && Name == ""`). Use the named helpers so the
intent is legible at the call site.

## Refine matching: newtype (bare) vs subset (predicate)

`refine` builds two different things, and they match by **one**
predicate — `v.Is(t)` (routed through the type's Behavior) — applied
**symmetrically** at every boundary: fn-param dispatch
(`signature.go::sigTypeMatches`), the `is` word, and the fn **return**
check (`engine.go`, which uses `v.Is(exp)` for exactly this reason).
Never reintroduce a boundary that asks a different question (e.g. a raw
`v.Parent.ConformsTo(exp)` on returns) — that is the param/return
asymmetry that `design/REFINE-NEWTYPE-VS-SUBSET.10.md` removed.

- **Bare refine** (`def Pos (refine Integer)` — no payload,
  `IsBareTypeNode(body)`): a **nominal newtype**.
  `bareRefineUnifier.Match` is nominal — a value is a `Pos` only if its
  tag is `Pos` or a subtype (`v.Parent.ConformsTo(t)`, NOT the base type).
  A plain `Integer` is not a `Pos`; construct one with `def x:Pos 42`
  (Unify/reparent — a separate path from Match). Symmetric-strict, like
  Haskell/Rust/Go newtypes.
- **Predicate refine** (`def Big (Integer gt 10)` — body carries
  `DepScalarInfo`, `body.IsDepScalar()`; that probe keys the INSTALL
  branch only — the NAME now evaluates to the node, where the test is
  `core.HasConstraintUnify` and the bounds are the node's recorded
  content): a **subset type**.
  `depScalarUnifier.Match` is value-sensitive — base-family membership
  AND the self-contained predicate (`depScalarCheck`, no registry).
  Admitted at params and returns iff the predicate holds; the value
  keeps its base tag (no reparent). Symmetric, like Ada subtypes /
  refinement types.

Builtins and classes keep `DefaultBehavior` / nominal matching, where
`v.Is(t)` coincides with `v.Parent.ConformsTo(t)` on concrete values
— so routing returns through `v.Is` left them unchanged. The
catch-all structural/singleton kinds (record shapes, `def One 1`,
typed-container literals) carry `BindingBodyUnifier` since the Stage 0
fix, so `is` and dispatch consult one structural rule there too.

## Standalone coverage

The kernel proves itself with its OWN suite: `make cover-gate-core` gates
core/go by core/go's tests alone at 100% (`CORE_GATE_FLOOR`), on top of the
repo-wide merged ADR-008 gate, and `make test-ts-core` is the TS twin's gate
(core/ts, `TS_CORE_GATE_LINES`; Go statements ≡ TS lines is the parity
metric). The standalone corpus lanes run `core/spec` with the `test/specfix`
fixtures; when you raise standalone coverage, raise the matching floor in
the same PR.
