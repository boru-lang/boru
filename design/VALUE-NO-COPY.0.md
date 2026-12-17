# The no-copy policy for Values: impact, refactor plan, performance estimate

Policy under review: *"Value structures should never need to be copied.
They can be modified in situ as needed by any stage, but copying is
forbidden."*

**Status: accepted; phases 0 to 5 landed** (§9 records each phase as it
lands; phase 4, the representation, on 2026-10-15 after the maintainer's
go on decision 3, and phase 5 holding by construction with it). Review of main at `6780a6030`
(2026-10-09); no code was changed. The maintainer made the five decisions
in §7 on 2026-10-12: the plan's assumptions stand, lists and maps keep
value semantics, phase 4 is decided on phase 3's numbers, the sanctioned
copies are approved as written, and `type Type = Value` stays. The policy
supersedes the plan in issue #531 ("borrow for reads, shrink the header,
then split Value from Type"), whose first two steps survive here as phases
1 to 3; its third, the split, is not part of the plan (decision 5).

> **Status (2026-12-17):** `boru:struct-util` was removed from boru, and
> with it the `StructUtil.clone` word and the `merge` and `setpath` words
> this review cites. `core.CloneValue` stays, for `send` (exception A2 of
> [VALUE-NO-COPY-EXCEPTIONS.0.md](VALUE-NO-COPY-EXCEPTIONS.0.md)) and the
> check pass's reads; A1, the `clone` word, has no site left.

Companion documents:

- [VALUE-NO-COPY-MEASUREMENTS.0.md](VALUE-NO-COPY-MEASUREMENTS.0.md) — the
  profiles, the copy counts and the benchmarks every number below comes
  from.
- [VALUE-NO-COPY-EXCEPTIONS.0.md](VALUE-NO-COPY-EXCEPTIONS.0.md) — the
  sanctioned exceptions: every copy allowed to exist once the policy
  holds, and when each transitional one expires.
- [handover/interpreter-perf/inventory/](handover/interpreter-perf/inventory/)
  — four per-module inventories (`core-engine.md`, `core-value.md`,
  `eng-check-compiler.md`, `basic-lang-parser-cmd.md`), ~870 catalogued
  sites with line numbers at `6780a6030`. They were produced by four
  parallel read-only review passes; spot-check a row before relying on it.
- [handover/interpreter-perf/README.md](handover/interpreter-perf/README.md)
  — how to reproduce every measurement, the two experiment patches, and
  the probe corpora with their outputs on `6780a6030`.
- [INTERPRETER-PERF-HANDOVER.0.md](INTERPRETER-PERF-HANDOVER.0.md) — the
  handover of the session that wrote this review.

## 1. Verdict

1. **The policy is three changes wearing one sentence.** (a) A
   representation change: `core.Value` is a 104-byte struct that the
   compiler copies at 15,235 non-test sites that `go vet` can count
   (32,141 with tests), plus the bulk copies of `[]Value` it cannot;
   "never copied" means every one of them becomes a pointer. (b) A storage
   change: the state that a copy protects today is per-occurrence state
   that lives inside the Value (position, quoted, eval, ascription,
   check-mode tags, names); "modify in situ" is only sound once that
   state moves out of the shared value into the slot that holds it. (c)
   A language change: boru's list and map words return an updated copy
   and leave the receiver untouched; in-situ modification there is a new
   language, not a refactor. (a) and (b) are refactors with a clear plan.
   (c) is a decision the maintainer has to make explicitly; it was made
   on 2026-10-12, and lists and maps keep value semantics (§7, decision 2).
2. **Copying is worth attacking.** Struct copy and zero routines are
   23–25% of CPU on the interpreter and on the compiled VM alike
   (measurements §2). Nothing else in the profile is that large and
   that mechanical.
3. **The literal end state is not the fast one.** A pointer Value that is
   heap-allocated per mint costs about three times what the copies it
   saves cost (measurements §4). The policy only pays off when
   values are arena-allocated or when the header shrinks first. A 25-line
   mechanical change (pointer receivers on the accessor methods) already
   buys 11% on the Stage6 suite (§5 there); the first three phases below
   are estimated at 20–30% less time; the final pointer switch is
   neutral at best unless scalars are interned.
4. **Recommended shape.** Adopt the policy as an *ownership rule*: a
   Value has one owner, every other holder references it, and nothing
   writes through a shared reference. Enforce it with two checks,
   ratcheted per module: `go vet`'s copylocks analyzer, which a
   zero-size `noCopy` field turns on for `Value` and which reports every
   copy of a single `Value`, and a small analyzer for the bulk copies
   copylocks cannot see, `copy` and variadic `append` over `[]Value`. Reach
   it in phases, each measured on the shipped benchmarks, and decide the
   final representation (§6, phase 4) on the numbers after phase 3 rather
   than now.

## 2. What the policy means in this codebase

**Two meanings of "copy".** (i) The Go struct copy: every by-value
parameter, return, assignment, range variable, slice element store and
tape cell write copies 104 bytes. This is cost, never semantics, and it
is the kind vet can count. (ii) The semantic copy: a Value copied so the
copy can differ from the original (`WithPos`, `StripAscribed`,
`ReparentValue`, `SetAscribed` on a copy, `v2 := v; v2.Quoted = true`),
a container whose element array is duplicated (`ReadList.Slice()`,
`make`+`copy`, `CloneValue`), or a snapshot taken for independence
(captures, forks, the debugger ring, `send`). These are where behaviour
lives.

**Two kinds of owner.** Before execution, the program tokens have one
owner at a time: the parser mints them, the checker annotates them, the
compiler records them. In-situ modification there is sound and is the
annotated-AST model the policy describes. At run time a Value is shared
the moment it is published: bound by `def`, stored in a container,
captured by a closure, pushed twice by `dup`, interned in the VM's
constant pool, or read from the lattice as a type literal. After
publication, an in-place write is visible through every holder.

**The reading this review adopts.** "Never copied" = the struct is
referenced, not duplicated, wherever it flows. "Modified in situ" = a
stage may write a Value it uniquely owns (a token before execution; a
fresh result before it is published) and may never write one it shares.
"Construction" (minting a new Value from parts, including a new container
whose elements are shared) is not copying. The reports flag the sites
where this reading changes behaviour; §4 lists them.

## 3. Where copies happen today

Counts are from `go vet -copylocks` with the marker (all Go, non-test,
every module in `go.work`; bulk copies through `copy` and `append` are
not in them) and from the four inventories (explicit sites, non-test).
`test/specfix` (337 copies) and `calc/go` (11) were counted after the
inventories were written and are not inventoried; `tools/piecetool`,
`test/solardemo` and `wpg` have none.

| module | struct copies (vet) | explicit copy-to-modify and container copies (inventory) |
|---|---|---|
| core/go | 5,509 | engine side ~120 sites: 31 occurrence-state copy-modify-writebacks, 19 token-run copies onto a tape, 14 snapshot/clone copies, 11 binding and type-node read copies, 9 pool/scratch aliasing copies. Value side ~330 rows: 24 header copy-to-modify (`WithPos`, `ReparentValue`, `StripAscribed`, `WithFreshFnIdentity`, carrier narrowing and joins), 5 `ReparentValue` calls, 21 payload copies re-boxed through `NewValueRaw` (fn renames at install, `InstallTypeBody`, `FreshenDefault`), 41 element-array copies, 26 `OrderedMap` rebuilds, 27 `NewTypeLiteral` node copies with 24 `&v` orphan-pointer sites and 12 `CanonicalType` repairs, 12 semantic `Value{}` sentinels, ~45 struct fields holding Values by value |
| lang/go | 4,902 | ~140 sites: ~74 `Slice()`, ~39 `make`+`copy`, 6 `CloneValue`, ~18 copy-then-flag, 4 re-mints |
| compiler/go | 1,698 | 9 whole-Value copy-to-modify, 2 payload copies, ~50 struct fields holding Values by value, 36 slice copies |
| basic/go | 1,361 | 67 sites: 35 `Slice()`, 19 `make`+`copy`, 12 `ReparentValue`/`WithPos`, 1 copy-then-flag |
| check/go | 709 | 14 whole-Value copy-to-modify (carrier derivation), 13 carrier re-mints, 52 slice copies |
| eng/go (the VM) | 606 | 19 whole-Value copy-to-modify, 7 payload copies, 19 `StripAscribed`, 8 `WithPos`, 107 slice copies, 7 per-run by-value holders |
| parser/go | 56 | constructs only; 1 `withPos` on a just-minted value |
| cmd/go | 46 | 2 copies, 4 snapshot-retaining fields |
| test/specfix | 337 | not inventoried |
| calc/go | 11 | not inventoried |

Seven families, in the order the plan treats them:

1. **Mechanical traffic.** Tape cells (`Tape.At/Set/Insert/Splice/
   MoveGap/grow`), stack cells, `args []Value`, returns, value receivers.
   Pure cost. The profile puts a quarter of it in one lattice walk
   (`IsAncestor` calling value-receiver `In()`/`Out()` through a pointer),
   a quarter in the step loop reading cells by value, a sixth in the
   matcher (`PlanMatch`, `resolvedIndicesBeforeInto`, `scanBoundaryToken`,
   `CollectCandidateScan`).
2. **Occurrence state copied, modified, written back.** ~31 sites in the
   engine, 19 in the VM, 14 in the checker, 9 in the compiler, ~18 in
   natives. The fields: `pos`, `Quoted`, `Eval`, `ReachGroup`,
   `Undefined`, `FailedDispatch`, `asc`, `Dynamic`/`dynFrom`, `ID`
   re-mints, `FnDefInfo.Applied`, `ClosurePayload.SigMatched`/`RetTrim`,
   fn names and return anchors. Load-bearing: the original is a binding,
   a pool constant, a program token or a canonical type node.
3. **Token runs copied onto a tape.** Fn bodies, loop and while bodies,
   `if` arms, `case` blocks, pending-literal elements, paren items, splice
   payloads, program load, and the VM's island copies before each run.
   Load-bearing only because execution rewrites cells in place; with
   pointer cells and pointer replacement these become pointer copies.
4. **Snapshots.** `ForkConcurrent`'s DefTable clone, `CompileSandbox`,
   the predicate sandbox, `withRecoveryRaw`, captures
   (`CapturedBinding.Value`), the debugger's 64-deep `Tape.Snapshot()`
   ring, `send`'s deep clone, `FnUtil.memoize`/`curry`, `const`'s
   exemplar. They rely on the copy being independent.
5. **Container element arrays.** ~110 `Slice()` calls, ~60 `make`+`copy`
   gathers, `CloneValue` (the `StructUtil.clone` word, `send`, the VM's fresh-push
   family `OpPushConstFresh`, `CloneValueKeeping` for compiled fn units).
   This is boru's value-semantics column: `set`, `push`, `pop`, `shift`,
   `unshift`, `merge`, `setpath`, `sort`, `reverse`, `take`, `unique`,
   `create`, `listAll` all return an updated copy
   (`native_storage.go:2078-2116`, `listops.go:49-122`, `merge.go:42-97`,
   `setpath.go:240-302`, `native_sort.go:48-63`).
6. **Pure performance or redundant.** Handler-side `make`+`copy` before
   `Run` while the engine copies again (`native_control.go:803/835/1631`,
   `native_definition.go:1054`, `native_process.go:592`, `test.go:304/357/
   500`, ...), read-only `Slice()` walks (~30), double copies
   (`SpliceExpand` over `Slice()`, `stepMove`'s body copy before
   `Splice`, the dead `MarkInfo.Body` copy in `stepMoveCont`), by-value
   boxing of `FnDefInfo` (232 bytes per `.(FnDefInfo)` assertion, 7
   sites) and `ForwardInfo` re-mints per collected arg. Deletable today.
7. **Already-pointer-held values.** `FnParam.Pattern *Value`,
   `FnSig.ReturnPatterns []*Value`, `CompiledFn.ParamPatterns`,
   `BranchRecord.ThenValue/ElsValue`, `Value.elem *Value`,
   `EmitState.foldedBodies map[*Value]bool`. They work because nothing
   writes them after construction: the existence proof for the model.

`CloneValue` has nine real callers outside its own file, and they sort
cleanly: the `StructUtil.clone` word (user-facing semantics,
`clone.go:19`; it copies mutable containers and returns scalars and other
immutable payloads shared, so `(StructUtil.clone 1) eq 1` is true); `send`
(isolation at the process boundary, `native_process.go:335`); four
check-mode reads that clone a container for a fresh provenance ID
(`native_storage.go:1449/1586/1595/1627`); one stale call in
`check_fnbody.go:646` whose comment promises a fresh ID that a Function
payload never gets (the immutable arm of `clone.go` returns it unchanged);
and the VM's fresh-push family (`vm.go:2300/4634/4769`), which deep-clones
a pooled literal per evaluation to match the interpreter's
one-instance-per-evaluation rule. Two more facts from the value side shape
the design: `Value` is not comparable and is never compared with `==`, and
container identity for `eq` is already the payload pointer (backing array,
`*OrderedMap`, `*fnIdent`, node ID), never the header. The header is
already treated as a disposable view; the policy makes that official.

One structural fact underlies all of it (`inventory/eng-check-compiler.md`,
findings): `ListPayload{Elems []Value}` is boxed in the `Data`
interface, so a by-value copy of a list Value already *aliases* its
element array. "By value" is one level deep today; `CloneValue` is what
gives independence, and `def b a` stores a struct copy whose slice header
shares `a`'s backing array (nothing writes into it today, which is the
only reason it is unobservable).

## 4. What in-situ modification breaks

Each class names what shares the original and the observable change.
Line numbers are in the inventories.

- **H1. Occurrence state leaks into the shared original.** `f/v apply`
  leaves the binding's `FnDefInfo.Applied` set; a dot-read fn stays
  `ReachGroup`-tagged inside its map (NUR035/NUR038 say the tag must
  never ride into a binding or container); `quote x` quotes `x`'s binding
  for every later read (`natives.go:515-526`); a list argument becomes
  `Quoted` in the caller's binding and the capture walk then skips it
  (`core_helpers.go:496-500`); every read of `x` reports the def site's
  position; `def n 5  def p:Pos n  n typeof` answers `Pos`
  (`native_definition.go:1024/1540/1596/1660`); `const n` re-tags every
  element sharing the instance (`native_const.go:76/94`); `v as T` leaks
  the match-time ascription into handlers and containers
  (`native_type.go:753-755`); `dup`, `over`, `pick` cells stop being
  independent (`native_stack.go:141-199`). Names ride on payload copies
  too: `installDef`/`installFnDef` rename the fn payload copy under the
  binding name (`core_helpers.go:98, 760-763`), so in place `def a (f/v)`
  renames `f` and `def Foo c` renames the class bound to `c`; a parameter
  bind sets `Quoted` on its copy (`core_helpers.go:500, 561`) and a macro
  operand needs the same form quoted and unquoted at once
  (`macro_expand.go:170-173`).
- **H2. Program tokens rewritten by execution.** `[1 add 2]` evaluated
  once becomes `[3]` for every later run; `/q` collection turns a Word
  token into an Atom (`collect_kernel.go:896-899`); `forceStackWord`
  forces a body's word to `/s` for the next call (`engine.go:4600-4604`);
  `Eval=false` flips (`engine.go:3826/7459`). In the VM the constant pool
  is the program: `OpPushConst` pushes `p.Consts[i]` by value
  (`vm.go:4760`) and everything downstream strips, quotes, renames,
  stamps or reparents the copy (`vm.go:4967, 5549, 5612, 2549, 2902,
  4800, 5355`); `constPoolKey` dedups scalars so one entry serves every
  same-canon push site (`emit.go:16021-16065`), and the lowerer makes
  islands sub-slices of one backing array shared by every run and every
  `ForkConcurrent` (`lower.go:4106-4111`). The check pass runs over the
  same parsed tokens, possibly twice (`boru.go:480-520` specialisation
  retry; `SetRootBody` retains them for `/q` resumption).
- **H3. Canonical type nodes written through literals.** `NewTypeLiteral
  (t)` is `*t` (`value.go:2803`); `DefTable.Top` of a type binding, `OpPushType`,
  disjunct alternatives and carrier resolution all hand out node copies,
  then stamp `pos`/`Quoted`/`asc`/`ID` on them. One object per node would
  stamp the lattice node every registry, `behave` and dispatch shares.
  The orphan `&v` problem that `CanonicalType` exists for disappears, and
  flips into this aliasing problem. The value side counts 27
  `NewTypeLiteral` call sites, 24 `&v` orphan sites and 12 `CanonicalType`
  repairs; `typeof`, `pathof`, the None/Absent fill literals and sig
  patterns all hand node copies to user data. On the other side of the
  fix, `Type.Equal` (`types.go:322-350`) becomes pointer equality
  everywhere: today it settles most comparisons by pointer, by the
  shared `tmeta` or by the interval label, and falls back to comparing
  ID strings only for unlabelled nodes (minted, refined and orphan
  copies). The ~7% of interpreter CPU its comment cites is the cost
  before those fast paths, not a remaining one; what the fallback costs
  now is unmeasured. `CommonAncestorType`'s pointer-keyed `seen` set also
  stops over-widening on orphans (`carrier_join.go:28-42, 193-195`).
- **H4. Recorder identities.** Check-mode def reads are tagged on a copy
  and mutated through a pointer (`engine.go:2952, 3248` →
  `check_recovery.go:82-96`, `emit.go:7463-7560`, `kept_defs.go:103-118`
  where the read is replaced by a carrier, `kept_defs.go:390-395`);
  `toCarrier` strips `Data` on a copy and keeps the ID so `origByID` can
  recover the literal (`carrier.go:307-452`); residuals, member reads and
  folded reads need one payload under two recorder identities
  (`check_fnbody.go:864-871`, `check_fnmodel.go:142-143`,
  `compiler_dispatch_record.go:356`). In place, a seated live read turns
  the concrete binding into a carrier for the rest of the program and
  distinct productions merge.
- **H5. Snapshot semantics.** Forks, sandboxes and rollbacks assume the
  check pass may scribble on copies while the interpreter later runs on
  pristine bindings (`CompileSandbox` 54-57/95-112, `DefTable.Clone`,
  `util.go:391-407`); the debugger's `back` renders from retained
  snapshots ("the snapshot is the truth, the registry is NOT rewound",
  `debugger.go:66/160/440`); `send` deep-clones so a receiver never sees
  the sender mutate (`native_process.go:335`); `append f f` is defined
  only because `Slice()` snapshots before the grow
  (`native_flex.go:318-323`).
- **H6. Concurrency.** `ForkConcurrent` isolates forks by cloning the
  DefTable (`fork.go:39-40`); the leaf frame skeleton is shared by every
  call and fork and copied per call precisely because `stampResultPos`
  mutates it ("The per-call COPY is mandatory", `core_helpers.go:465-476`);
  the compiled-dispatch cache is shared by every copy of a fn value.
  Shared mutable Values turn these into `-race` failures.
- **H7. The language.** Lists and maps have value semantics
  (`def a [1 2 3]  def b a  b set 0 9  a` is `[1 2 3]`); flex lists, flex
  maps and class instances mutate in place by design; stores are
  copy-on-write. `d2AdoptTyped` is the one deliberate in-place re-tag,
  special-cased because a copy broke visibility through a flex handle
  (`native_storage.go:560-590`). The policy generalises that special case
  to every list and map word unless "construct a new container, share
  the elements" is allowed.

## 5. The design the plan converges on

Separate the three things that live in one struct today:

| today in `Value` | where it goes | why |
|---|---|---|
| `Parent`, `Data`, identity | the **value**: `*Value`, immutable once published, shared freely | the thing the policy is about |
| `pos`, `Quoted`, `Eval`, `ReachGroup`, `Undefined`, `FailedDispatch`, `asc`, `Dynamic`/`dynFrom`, `Carrier`, fn names and return anchors, `Applied`/`SigMatched` | the **occurrence**: a slot record beside the pointer in the tape cell, stack cell, arg slot, binding entry, capture entry, pool entry | every H1/H2/H4 site is a write of occurrence state through a shared value |
| `ListPayload.Elems`, `OrderedMap`, `FlexListData`, stores | the **contents**: constructed per evaluation, elements shared by pointer | value semantics stays, element copies stop |

Consequences that fall out:

- A tape cell becomes `{V *Value; occurrence}`; evaluation *replaces the
  pointer* and never writes through it. Token-run copies (family 3) turn
  into pointer copies, and the interpreter can no longer write into a
  body it did not construct (H2 closes by construction).
- A type literal is a reference value (node pointer + occurrence), so
  `NewTypeLiteral` stops copying the node and `CanonicalType` retires
  (H3 closes; the duality `type Type = Value` stays, §7 decision 5).
- Dispatch ascription (`as T`) and quote-ness become properties of the
  operand slot, which is what "match-time-only, stripped at every
  delivery boundary" already says they are; the 19 `StripAscribed`
  calls in the VM and the strips in `execMatch`/fn-param binding go away.
- Recorder identity is keyed by (event, result index) or minted by
  construction, not by rewriting `Value.ID` on a copy (H4).
- Snapshots (H5) are either immutable shared objects (nothing to
  snapshot) or an explicit, named copy-on-write at the mutation site: the
  debugger ring, `send`, `StructUtil.clone`, `memoize` stay as deliberate
  constructions of equal values, which the policy should name as its
  sanctioned exceptions.
- Every "copy then retag" helper becomes a constructor that mints from
  parts: one family (`MintRetagged`, `MintCarrierFrom`) replaces
  `ReparentValue`, `FreshenDefault`, `JoinCarriersInner`'s `out := a`,
  `ReturnsIdentity`, `RetagFlexElem` and `cloner.withPayload`; binding
  names, flex param tags and macro-operand quoting move onto `DefEntry`;
  check-mode shadows and joins get a provenance key that is not the
  Value's ID string.
- `tmeta` already follows the policy one level down: one `*typeMeta` is
  shared by every copy of a type node and mutated in place by `SetName`,
  `SetBehavior`, `SetTypeBody`, `SetOwner`. The five copy-local facet
  setters (`SetPos`, `SetDynFrom`, `SetElemConstraint`, `SetAscribed`,
  `WithModuleNS`) are exactly the ones whose semantics change.
- The two copy checks are the enforcement: `go vet`'s copylocks for
  single-value copies and the bulk-copy analyzer for `copy` and variadic
  `append` over `[]Value`. Once a module reaches zero on both it stays
  there.

## 6. Refactor plan

Each phase ships on its own, behind `make commit-gate`, `make
cover-gate`, the langspec gates and the benchmark anchors (`BenchmarkStage6`,
`BenchmarkFnKinds`, `BenchmarkPerfWords`, `TestInterpAllocCeilings`,
`TestCompiledAllocCeilings`), with benchstat against the previous phase.

**Phase 0 — enforcement and anchors (2 days).** Add the zero-size
`noCopy` field to `Value` (it costs nothing at run time; the handover
folder's `patches/vet-nocopy-marker.patch` is that change, and `Value`
stays 104 bytes with it) and a `make vet-copies` target that counts
copylocks findings per module, for every module `go.work` lists, and
fails when a module's count rises above its recorded ceiling. Two more
pieces make that ratchet hold:

- **Take copylocks out of the ordinary vet lanes first.** With the marker
  in place, the plain `go vet ./...` that `make vet` and the commit
  gate's vet lane run (`scripts/commit-gate.sh`), and golangci-lint's
  `govet` under the `standard` preset (`.golangci.yml`), would all fail on
  the 32,141 baseline findings. Those lanes run with copylocks disabled
  (`go vet -copylocks=false`, and `govet` configured to match), and
  `make vet-copies` becomes the only place copylocks runs, against its
  ceilings.
- **Count the bulk copies too.** copylocks does not see `copy` or a
  variadic `append` over `[]Value`, which are exactly the tape and
  argument-array copies the policy targets. A small `go/analysis` pass
  that reports both when the element type is `core.Value` gives the
  ratchet a second count.

Record the benchmark baselines. This is the ratchet every later phase
pulls on.

**Phase 1 — pass by pointer on the hot paths (1 week, measured 11%,
estimated 15–20% with the rest).** Pointer receivers on 20 of the 23
accessor methods, as `patches/pointer-receivers.patch` in the handover
folder does (seven non-test call sites on a non-addressable value need a
local, and so do 105 sites in 30 test files, listed beside the patch;
`Pos`, `AscribedType` and `String` stay by value until their
method-expression and non-addressable uses are rewritten). `Tape.At` returning `*Value`
for immediate reads, with the rule that a cell pointer dies at the next
`MoveGap`/`grow`; `stepToken`, `stepLiteral`, `stepWord`,
`scanBoundaryToken`, `PlanMatch`, `resolvedIndicesBeforeInto`,
`CollectCandidateScan`, `EffectiveResolved` taking `*Value`; `IsAncestor`
reading `tmeta` directly. In the VM: `vmContext.run`, `tapeCoupled`,
`stampFnResultPos`, `invokeClosureOn`, the relational and numeric
handlers' by-value parameters. Handler `args []Value` stays. No
behaviour change; the differential langspec gates are the oracle.

**Phase 2 — delete the redundant copies (1 week, 2–5%, mostly
allocation).** Family 6: the handler-side pre-`Run` copies (the engine
copies again), the read-only `Slice()` walks (add an iterator or
`Elems()` view), the double copies in `SpliceExpand`, `stepMove` and
`stepMoveCont`, `FnDefInfo` as a pointer payload (`*FnDefInfo`), the
`ForwardInfo` re-mint, the double ID mints on fresh carriers, the
per-dispatch signature views (`installedSigView`, `fnDispatchView`:
normalise at construction). Lower the alloc ceilings as each lands.

**Phase 3 — occurrence state out of the Value (4–6 weeks, the design
step).** Introduce the slot record for tape cells, stack cells, arg
slots, binding entries (`DefEntry`), capture entries and the VM's locals
and pool entries. Move `pos` stamping, `Quoted`/`Eval`, `ReachGroup`,
`Undefined`, `FailedDispatch`, `asc`, `Dynamic`/`dynFrom`, fn names and
anchors (`nameFrameFns`, `nameClosureValue`, `stampFnPos`), `Applied`/
`SigMatched` into it; replace the ~70 copy-modify-writeback sites with
slot writes; re-key the recorder on (event, index); make `DefTable.Top`
return the binding and its slot rather than a copy; make `NewTypeLiteral`
a node reference. The header that remains is `Parent`, `Data`, `tmeta`,
`elem`, `modns` and the type-node flags: about 40 bytes, which cuts the
remaining copy traffic by ~2.6× on its own (measurements §4, the
32-byte row). Gate: the families 2 and 3 tables in the inventories go
empty; vet counts for `engine.go`, `vm.go`, `carrier.go`, `emit.go`,
`kept_defs.go`, `native_definition.go`, `native_type.go` drop to the
mechanical kind only. This phase is where the `-race` suite and the
debugger ring need the sanctioned-copy list from §5.

**Phase 4 — the representation (4–8 weeks, decide after phase 3; landed
2026-10-15, as §9 describes — a handle over a shared `Datum` rather than
`[]*Value`, because phase 3 left the occurrence state in the header).** Turn
the remaining by-value flows into `*Value`: tape and stack cells, `args
[]*Value` (870 handler signatures, mechanical), list elements
`[]*Value`, `map[string]*Value` (640), struct fields (~88), `Value{}`
sentinels to `nil` (808; ~95 are `ok=false` return conventions, twelve in
core and six in the VM and method-shape tables are semantic "unbound"
markers that need an explicit sentinel), and the ~17,000 test-side copies. Allocation
model: intern small integers, booleans, `none`, the empty string and
atoms as singletons (no mint for the common scalars); mint everything
else on the heap and measure; keep a per-run slab in reserve. The alloc
ceilings must be re-anchored to the new count of values minted per op.
Go/no-go on the phase-3 benchstat: the synthetic benchmark says
heap-per-mint is ~2.7× slower than by-value on the copy-dominated loop
and slab allocation ~1.7× slower, while a 40-byte by-value header is
within noise of an arena; if phase 3 lands near the arena line, the
pointer switch buys consistency (no copies to police) rather than speed,
and that is a legitimate reason to do it, but it should be chosen with
the numbers on the table.

**Phase 5 — value semantics by construction (any time after phase 3).**
Decision 2 keeps list and map value semantics: a word returns a new
container whose elements are the receiver's own, and no spec row
changes. The alternative it rejected, in-place mutation like flex
containers, was 1–2 weeks of spec work touching every row that relies on
the receiver staying put. Value semantics without copying a `Value`
needs the elements to be references, which is phase 4, or a persistent
container representation that shares structure between versions. While
the header stays a by-value struct, building the new container copies
each unchanged element's header, a bulk copy the exceptions list
sanctions until then. `StructUtil.clone`, `send`, `memoize` and the
debugger ring are explicit constructions of equal values either way.

Order and dependencies: 0 → 1 → 2 can land in any interleaving; 3
depends on 1 (the slot type reuses the pointer plumbing); 4 depends on 3
(a pointer representation with occurrence state still inside the Value
reproduces every H1–H4 bug at once); 5 is independent but should not
land before 3, since phase 3 removes the element-array copies that make
the value-semantics column cheap.

## 7. Decisions

The review left five decisions to the maintainer. All five were made on
2026-10-12; each answer is recorded under its question.

1. **Is constructing a new container that shares its elements a
   "copy"?** The plan assumes no. If yes, list and map value semantics
   cannot survive and phase 5 is forced to in-place. Sharing elements
   for real needs reference elements (phase 4) or a persistent container
   representation, so the answer here and decision 3 go together.
   **Decided: no.** Minting a Value from parts, including a new
   container whose elements are shared, is construction (rule R4 of the
   exceptions list).
2. **Lists and maps: value semantics or in-place?** Today value
   semantics (`set` returns an updated copy); flex containers already
   mutate in place. Recommendation: keep value semantics by construction.
   **Decided: keep value semantics**, by construction (phase 5).
3. **Is phase 4 required, or is a ~40-byte immutable header passed by
   value an acceptable end state?** Recommendation: decide after phase
   3 with benchstat in hand. **Decided: as recommended.** Phase 4 is a
   go/no-go on phase 3's benchstat, and until then the header passed by
   value stays a transitional allowance (D10 in the exceptions list).
   **2026-10-15: go.** With phase 3's numbers on the table (§9: copying
   about 4% of CPU, the pointer switch buying consistency rather than
   speed), the maintainer chose phase 4. It landed the same day (§9).
4. **Sanctioned copies.** The full list, with sites, invariants and
   expiry phases, is [VALUE-NO-COPY-EXCEPTIONS.0.md](VALUE-NO-COPY-EXCEPTIONS.0.md): two
   language-level copies (`StructUtil.clone`, `send`), seven named constructions,
   seven reference-copy families that are not Value copies, ten
   transitional allowances tied to phases, and seven copies that are
   explicitly not exceptions. Approve or amend it. **Decided: approved
   as written.** A copy either check reports that matches no class A–D
   row is a defect, and a new copy needs a row before it merges.
5. **The type duality.** Keep `type Type = Value` with a node-reference
   literal, or split `Type` from `Value` (the legacy speed plan's option
   1). Phase 3 needs one of them chosen. **Decided: keep `type Type =
   Value`.** Phase 3 makes `NewTypeLiteral` a node reference and retires
   `CanonicalType`; `tmeta` and the type-node flags stay in the header.

## 8. Performance estimate

| step | basis | expected change in time |
|---|---|---|
| copy and zero traffic today | profiles | 23–25% of CPU, both lanes |
| phase 1, accessor receivers only | measured in a scratch worktree | −11% geomean (interp −0 to −18%, compiled −8 to −23%) |
| phase 1 complete (step loop, matcher, VM run loop by pointer) | the remaining `duffcopy` callers are those functions | −15 to −20% cumulative |
| phase 2 | allocation counts in the inventories | −2 to −5% more |
| phase 3 (40-byte header, no writebacks, no `StripAscribed`, no fresh-push clones) | synthetic 104-byte vs 32-byte rows; VM clone sites | −20 to −30% cumulative from today |
| phase 4 with heap-allocated values, no interning | synthetic heap row | +10 to +40% (slower) relative to phase 3 |
| phase 4 with small-scalar interning and a slab | synthetic slab row, interned mints free | −5 to +10% relative to phase 3 |

Risks that move the estimate: GC mark time (already 9–20% cumulative)
rises with object count under phase 4; the alloc ceilings and the
30-second per-variant `TestVariationDifferential` budget are sensitive
to allocation; `-race` runs get slower with more pointer traffic. The
upsides not in the table: phase 3 removes a bug class (H1–H4) rather than
a cost, and the vet ratchet keeps it removed; type identity by pointer
retires `Type.Equal`'s remaining ID-string fallback (unmeasured since its
fast paths landed) and the `ResolveWordsDeep` prepass that rebuilds both
`Unify` operands on every call (`resolve.go:75-155`).

## 9. Progress

Each phase as it lands, with what it measured. The ceilings are
`tools/vetcopies/ceilings.tsv`; "value" counts the non-test copies of a
single `Value` copylocks reports, "bulk" the non-test `copy` and variadic
`append` calls over a `[]core.Value`.

**Phase 0 — 2026-10-12.** `core.Value` carries the zero-size `noCopy`
marker (still 104 bytes). `make vet-copies` (`scripts/vet-copies.sh`)
builds `tools/vetcopies` — go vet's copylocks plus a `bulkcopy` analyzer —
runs it as the `-vettool` in all fifteen `go.work` modules (`wpg/wasm`
for js/wasm) and holds every module to its ceilings, which only go down
(`UPDATE=1` lowers them). It also fails on a copy of any other lock, since
`make vet`, every module Makefile's `vet`, the commit gate's vet lane and
golangci-lint's govet now run without copylocks. The commit gate runs the
ratchet on the touched modules (every module when the ratchet itself
changed), CI runs it as the `vet-copies` job, and `make ci-local` runs it
after `vet`. The baseline equals the census in the measurements note §3:

| module | value | bulk |
|---|---:|---:|
| core/go | 5,509 | 72 |
| lang/go | 4,902 | 56 |
| compiler/go | 1,698 | 25 |
| basic/go | 1,361 | 35 |
| check/go | 709 | 18 |
| eng/go | 606 | 132 |
| test/specfix | 337 | 10 |
| parser/go | 56 | 0 |
| cmd/go | 46 | 0 |
| calc/go | 11 | 9 |
| test/go, tools/piecetool, tools/vetcopies, test/solardemo, wpg | 0 | 0 |
| **total** | **15,235** | **357** |

**Phase 1 — 2026-10-12.** Values on the hot paths are read where they
live. Pointer receivers on Value's accessors (the handover patch plus
`Pos` and `AscribedType`); `Tape.Ref`, `CollectWindow.Ref`, `ReadList.Ref`
and `DefTable.TopRef`; 54 free functions taking `*Value` — the token-kind
predicates and payload readers the step loop and matcher ask of every
cell, the dispatch classifications (`IsConcrete`, `IsBareTypeNode`,
`SigTypeMatches`, `SigArgMatches`, …), the numeric tower's operand
readers and the relational helpers — with about 5,000 call sites
rewritten by type-checked tooling. `Run`, a sealed region's loop,
`stepToken` and `stepWord` step the cell in place; `EffectiveResolved`,
`CollectCandidateScan`, `PlanMatch` and `rearrangeForForward` read
through pointers (the last permutes forward args in place, two copies per
arg instead of four); `Value.Is` runs the default Match in place; the VM
clears ascriptions in place (`ClearAscribed`), stamps fn results in
place, and passes a closure body by pointer through its seam helpers.

Two side effects were found and fixed on the way, and are now checked.
`Payload.IsTypeContent` took the owning `*Value` through an interface,
which made every `IsTypeBody` caller's value escape (and had always cost
an allocation per `TypeContentOf`): it takes the owner's `Parent` now.
And `lang/go/native` and `basic/go` re-exported core's functions as
function VARIABLES — indirect calls, never inlined — so every `&v` handed
to one escaped to the heap: the pointer-taking ones are wrapper funcs
now, `make vet-copies` fails on a new such variable (its `fnvaralias`
analyzer), and heap escapes in every module are at or below the phase-0
build.

| | phase 0 | phase 1 |
|---|---:|---:|
| non-test single-Value copies (vet) | 15,235 | 13,005 |
| bulk copies | 357 | 357 |
| anchors, geomean time vs phase 0 (55 benchmarks, one VM) | 1.000 | 0.80 |
| interpreter lane | 1.000 | 0.73–0.76 |
| compiled lane | 1.000 | 0.87 |

The remaining copy time is dominated by the by-value representation
itself — constructors returning a `Value` (`NewValueRaw`), stack and
local pushes in the VM, binding reads (`DefTable.Top`), handler argument
arrays — which phase 3's smaller header and phase 4's representation
address.

**Phase 2 — 2026-10-12.** The copies that bought nothing go. Most of
them were a token run copied before a stage that copies it again:
`Engine.Run` copies its program onto its tape, `Tape.Splice` copies what
it splices, and `RunResolved` builds its own program, so a handler that
copied a body first copied it twice, and `append([]Value(nil),
body.Slice()...)` three times. `ReadList.Elems` is the view the plan
asked for: a list's own elements, capacity clamped so an append
reallocates, never nil (like `Slice`). A `ListPayload` array is never
written after construction, so a view of a plain list is safe even across
user code; a flex list's view is live, so a walk that runs user code over
a list that may be flex keeps `Slice`.

- The handler-side pre-`Run` copies (E1), `BodyTokens` behind the
  `InvokeBody` seam, `RunResolved`'s concatenation when there are no
  inputs, `SpliceExpand`, `stepMove`'s body copy, and the body every
  continuation mark (`for`, `while`, `if`, the VM's loop restart) copied
  into `MarkInfo.Body` although its move never replays it; about ninety
  read-only walks read through `Elems` (E2).
- `FnDefInfo` is a pointer payload (D9, now E8 in the exceptions list).
  Its `payloadMarker` moved to the pointer, so the compiler refuses to
  box a by-value one. A type-checked rewrite took all 396 assertions and
  12 type-switch cases: a binding that never writes the payload (checked
  through its callees' `*FnDefInfo` parameters) binds the pointer; a
  comma-ok binding read off the ok path goes through `FnDefOf`, whose miss
  is a shared read-only zero `FnDefInfo`, what the failed by-value
  assertion yielded; an editor copies on the path that edits and boxes
  the copy. The callback seams that copied the payload only to hand
  `InvokeCallbackFn` a pointer now pass the payload, one allocation per
  callback fewer than before the phase.
- A forward collection's marker takes each arrival's payload in its own
  cell instead of a new marker per collected argument; six check-mode
  carriers lost a second ID mint; a fn value's dispatch-form signatures
  are built once per identity and cached beside its compiled dispatch
  form (`FnDispatchSigs`); the fn-shape unifier matches its own specs
  instead of minting an `FnUndef` per test (E6); the "clone for a fresh
  ID" that cloned nothing goes (E7); a pooled engine clears every scratch
  buffer, not just `rrValues` (C2).

One trap found on the way, and worth knowing for phase 3: escape analysis
puts a local on the heap at its declaration when its address is boxed
anywhere later, so "copy the payload at the top, edit, box `&copy` at the
end" allocated a 232-byte copy for every value that passed through, the
non-functions included. Compiled recursion took two allocations per call
from `nameFrameFns` alone (5,753 → 7,755 allocs/op) until the editors
were reshaped to copy where they edit. And the phase-1 alias wrappers that
nothing called were statements the merged ADR-008 gate counted (47 of
them); they are gone.

Not done, with the reason: E5's memoised results stay copied because the
engine stamps positions into a handler's returned slice (phase 3 moves
positions out); E6's resolve rebuild is observable, not redundant (`def a
[1 2]  def p:List a  p eq a` is false because the rebuilt operand is what
binds), so changing it is a language decision; `installedSigView` still
builds its view, on the no-match diagnostic's cold path.

| | phase 1 | phase 2 |
|---|---:|---:|
| non-test single-Value copies (vet) | 13,005 | 12,993 |
| bulk copies | 357 | 327 |
| anchors, geomean time vs phase 0 (55 benchmarks, one VM) | 0.80 | 0.760 |
| interpreter lane vs phase 0 | 0.73–0.76 | 0.708 |
| compiled lane vs phase 0 | 0.87 | 0.802 |
| anchors, geomean vs phase 1 | 1.000 | 0.945 |
| interpreter allocs/op: `for_tight` / `compare_loop` / `map_get` | 6,875 / 4,240 / 6,041 | 6,673 / 4,038 / 5,939 |

The interpreter's allocation ceilings for the five loop shapes that
dropped are lowered by their drop; the compiled lane's counts are where
phase 1 left them.

**Phase 3 — 2026-10-13.** Occurrence state leaves the value for its
holder, and the inventories' families 2 and 3 have no open row. The
plan's slot record — a cell of `{V *Value; occurrence}` beside every tape
cell, stack cell, arg slot, binding entry and pool entry — presupposes
pointer cells, which is phase 4's representation; built under the
by-value header it would have been a second copy of every cell type.
Phase 3 takes the by-value header at its word instead: a slot's header IS
the slot's own, so the occurrence state goes where a copy carries it in
one pointer and a write reaches only the holder it is made through. It
landed in two passes, the second (8/n–17/n) after a review found the
first stopped short of the gate.

- **The occurrence record** (`core/go/occurrence.go`). The identity, the
  source position, the dispatch ascription (`v as T`), a gradual read's
  source binding, the name a binding gave a fn value, the recorder key
  and a quoted atom's referent live in an immutable record behind one
  pointer, nil for most runtime values. A setter builds a new record, or
  clears the pointer, for the one header it is called on; every other
  copy keeps the record it had, so a write reaches exactly its holder, as
  a write to a by-value field did (R3 under the by-value representation).
  A position is minted once together with a record that carries it alone,
  so threading a position onto a value whose occurrence holds nothing else
  shares that record and allocates nothing. The occurrence flags —
  quoted, eval, undefined, failed dispatch, reach group, dynamic, and the
  three seam marks that rode in payloads (`apply`'s one-shot mark in
  `FnDefInfo`, a compiled closure's return-trim and signature-matched
  marks in `ClosurePayload`) — are sixteen bits in the header's padding,
  read and written through `IsQuoted`/`SetQuoted` and their siblings. A
  flip is a bit write and never a payload copy. About 2,900 field
  accesses across every module were rewritten by a type-checked tool.
- **The header is 64 bytes, from 104** (`TestValueHeaderSize` pins it):
  the ascription, the source binding and six one-byte flags went behind
  the pointer first (104 → 88), the 16-byte ID second (88 → 72), the
  position third (72 → 64). Every copy the ratchet still allows moves 38%
  fewer bytes, and every `[]Value` is 38% smaller.
- **A binding is read where it lives.** `DefTable.TopValue` is `Top` by
  reference. stepWord's def substitution looks the name up once and
  copies the binding once, into the cell (`Tape.SetFrom`); the collection
  kernel's `DefTop` seat, `upsertFnDef`, the capture walks, `ResolveRef`
  and the compiler's unit memo read through the pointer.
- **A binding names its holder** (D8 → E16). `def a (f/v)` gives the
  holder the name (`SetFnName`/`FnNameOf`); the fn payload keeps the name
  it was constructed under and is never copied to carry another. A fn
  value's dispatch reads its payload by pointer and makes a view only for
  a holder another binding named, where every fn-value dispatch copied the
  232-byte payload to carry the name.
- **The recorder keys a value's producer on its holder** (D4 → E13). An
  event stamps `RecKey` — pass, generation, event, result index — on the
  holders its results flow on (`compiler/go/rec_key.go`), and a later
  event asks the holder's key, never the value's identity: one payload
  under two recorder identities is two holders, and a seated live read no
  longer turns the binding it read into a carrier. `producedBy` and the
  identity re-mints that kept two productions apart are gone.
- **Retags and fresh identities are constructions** (D6 → E14). The B6
  family in `core/go/mint.go` — `MintRetagged`, `MintLike`, `MintFresh`,
  `MintPayload`, `MintCarrierFrom`, `MintCarrierKeeping`, `MintElemTyped` —
  builds a value from its source's parts; `ReparentValue`, the
  copy-and-overwrite retags and the `x := y; SetID(&x, …)` re-mints are
  gone. The VM builds a literal's per-evaluation instance from the pooled
  constant's shared parts instead of deep-cloning it (D7 → E15).
- **Occurrence writes go to the slot.** The copy-modify-writeback
  sequences over a cell the engine owns are writes in the cell: inert type
  shapes resolve in their slot, the end-of-run sweep no longer copies
  every cell out and back, the collection kernel's flags are written in
  the window, a forward arrival is read where it lies.
- **Positions are stamped in the holder** (D2 → E12). `execMatch` stamps
  the call site's position on a handler's results in the tape cells it
  splices them into (`stampResultCells`), and the VM, when a positionless
  fn result owes the op's position, stamps a run of its own built from the
  results (`stampFnResultPos`); neither writes the handler's slice. So a
  leaf fn frame with no unnamed-arg cell is the memoized skeleton itself at
  run time, read by every call and fork; it was copied per call.
- **A token run is copied once, onto the tape.** `Tape.SpliceRuns`,
  `ReloadRuns`, `NewTapeWithRuns` and `Engine.RunParts` take a run as
  parts laid end to end. A fn frame (head, shared body, tail), a loop's
  next iteration, a `for`/`while` continuation, a sealed literal region,
  a paren or reach group, a callback with inputs, a module-fn call
  (CallBoru) and the VM's islands copy each run once, where each staged
  it in a buffer or concatenated it first; the engine's `loopTokens` and
  `peScratch` staging buffers are gone, the VM reads its stack windows
  where they lie, and compile-time body snapshots share the run nothing
  writes. A run a handler builds from parts is assembled once and copied
  by the tape (C1).
- **Three writes through shared payloads, found by the audit.** The
  run-start referent pass stamped a fn or behaviour body's nested arrays
  in place, so the first call's referent stuck for good (E4, now the
  holder's occurrence state); `upsertFnDef` merged signatures into the
  previous array's spare capacity and sorted it, reordering what an
  earlier holder dispatched on; `InstallTypeBody` completed a schema or
  surface declaration in place, so one declaration bound under two names
  renamed the first type. Each is fixed by construction, with a test that
  fails on its parent.
- **A type literal names its node** (decision 5). Every mint and
  registration points the node's shared metadata back at the node, so
  `NodeOf` answers the node from any copy, needs no registry, and cannot
  be misled by an ID another registry also minted. `CanonicalType` and
  its 57 calls are gone; the helpers that handed out a literal's `*Type`
  as the address of a copy hand out the node.

The gate §6 set holds. Every family-2 and family-3 row of the four
inventories has a disposition and none is open (each inventory's "Phase
3 dispositions" section): 405 rows (core-value 72, core-engine 102,
basic-lang 120, eng-check-compiler 111), of which 215 copies are gone —
the write made in place or in the holder, or the copy removed — 117 are
constructions (B1, B4, B6, R4), 71 are cell copies kept as C1 or C2 (a
run copied once onto a tape, a stack or an island), one is A1 and one
D10 (a read misfiled as family 2). And the listed files' copy findings
are the mechanical kind: of the 2,383 findings in `engine.go`, `vm.go`,
`carrier.go`, `emit.go`, `kept_defs.go`, `native_definition.go` and
`native_type.go`, 1,340 pass a value to a call, 330 are by-value
parameters, 201 range variables, 201 assignments, 116 bulk copies (a run
appended or copied), 110 returns and 85 literals — the by-value traffic
pointer cells would retire. None copies a value to write it back over
its source: a scan for a copied local that is later written finds 18,
each a new holder's own state — a quote, a fn name, an ascription, a
flag cleared on an argument slot.

Two findings on the way, outside the copy work. An exhaustive
differential of the compiled lane against the interpreter (30,940
programs of up to four def, read, splice, `do` and stack atoms), run to
check the recorder re-key, found a miscompile class that predates this
plan — a computed list splice's spread taken as one operand — fixed
separately (`14a8d3bac`); and 24 `add` over a list where the compiled lane
raises an internal error for the interpreter's `signature_error`, an
error-parity gap left as it is.

The cost is one allocation more per identity minted (the string and its
record, where the string was all): the check and compile benchmarks
allocate 1.2% more than phase 2's (−0.8% to +5.6% by shape), move 20%
fewer bytes, and run 9% faster (five interleaved rounds, 16/n's head).
The engine-entry census fell from 159 to 157 (`runPooledSub` 3 → 1); its
rows are not attributed, so the ceiling stays. The runtime numbers below
are 16/n's head against phase 2's, five interleaved rounds of each
binary, the minimum of each benchmark (17/n's VM change copies only
where a native's fn result owes the op's position, a rare case).

| | phase 2 | phase 3, first pass | phase 3 |
|---|---:|---:|---:|
| Value header (bytes) | 104 | 72 | 64 |
| non-test single-Value copies (vet) / bulk | 12,993 / 327 | 12,980 / 327 | 12,799 / 291 |
| anchors, geomean time vs phase 2 (55 benchmarks, interleaved runs) | 1.000 | 0.881 | 0.809 |
| interpreter lane / compiled lane vs phase 2 | 1.000 / 1.000 | 0.897 / 0.849 | 0.844 / 0.751 |
| anchors vs phase 0 (chained through phase 2's 0.760) | 0.760 | 0.670 | 0.615 |
| interpreter / compiled lane vs phase 0 (chained) | 0.708 / 0.802 | 0.635 / 0.681 | 0.598 / 0.602 |
| bytes/op, anchors geomean vs phase 2 | 1.000 | 0.788 | 0.653 |
| interpreter allocs/op: `for_tight` / `compare_loop` / `map_get` | 6,673 / 4,038 / 5,939 | 6,673 / 4,038 / 5,939 | 6,265 / 3,833 / 5,433 |
| check / compile benchmarks: time; allocs vs phase 2 | 1.000 / 1.000 | 0.938; +1.5% / +1.1% | 0.913 / 0.916; +1.4% / +1.0% |

For decision 3 (phase 4 is a go/no-go on these numbers): §8 estimated
phase 3 at −20 to −30% cumulative from the pre-policy code, and it
measures −38% on the anchors. Copying is no longer where the time goes:
profiled at 16/n's head, the interpreter's loop anchors (`for_tight`,
`compare_loop`, `map_get`) spend about 1% of the CPU in `memmove`, 1.5%
in `memclr` and 1.3% in `duffcopy`, while `Type.Equal` alone is 13%
(flat; the marker predicates' type tests) and the matcher (`PlanMatch`,
`CollectCandidateScan`, `CollectForward`: 18–32% each, cumulative and
overlapping) is most of the rest. What the pointer switch would retire
is D10 alone — every other transitional allowance is gone — so it would
buy consistency rather than speed, the case §6 anticipated; the next
speed is in `Type.Equal` and the matcher.

**Phase 4 — 2026-10-15.** The value structure leaves the holder: a `Value`
is now a 24-byte HANDLE — a pointer to the value's `Datum` and the
holder's occurrence state — and the `Datum` is what the value IS, shared
by every holder and never copied (`core/go/value.go`,
`core/go/datum_shared.go`).

The representation §6 sketched (`args []*Value`, list elements
`[]*Value`, `map[string]*Value`, `Value{}` sentinels to `nil`) assumed the
occurrence state had left the Value for a slot record beside each pointer.
Phase 3 instead kept it in the header — the record behind `occ` and the
flag bits — on the rule that a by-value header IS its holder's slot. Under
that representation a `[]*Value` cell would have shared one holder's
position, quoted mark, ascription and identity with every other, which is
the H1–H4 class §6 warned phase 4 would reproduce. So the split runs the
other way, at the same seam: what a value IS moves behind a pointer into a
`Datum` — `Data`, `Parent`, `tmeta`, `elem`, `modns`, the kind flags —
and what stays in the 24-byte handle (`d`, `occ`, the occurrence flags)
is exactly the cell record C1 describes, `{V *Value; occurrence}`, with
the handle keeping the name `Value` and the value taking the name `Datum`.
Copying a handle copies a reference and an occurrence, never the value
(R4); the slot record exists everywhere a holder does, with no second
cell type; and every API that took or returned a `Value` still does.

- **The split was a type-checked rewrite**, behaviour-preserving by
  construction: 4,877 reads of a body field became accessor calls
  (`v.Data()`, `v.Parent()`, `v.IsInternal()`, `v.Origin()`,
  `v.Carrier()`; `v.body()` in core), 161 writes became copy-on-write
  setters (`SetData`, `SetParent`, …, `cow()`), and 439 keyed literals
  became `Value{d: &Datum{…}}` in core and `ValueOf(&Datum{…})` outside
  it, over every module and five build configurations (the default,
  `borudebug specgen`, windows, darwin, js/wasm): 709 files. A
  copy-on-write setter gives the holder it is called on a datum of its own
  built from the old one's parts, so a write reaches exactly that holder,
  as a write to a by-value field did; nothing that held a value can see
  another holder's write. Every module's tests and the langspec corpus
  passed on the rewrite before any optimisation.
- **The ratchet moved with the value.** The `noCopy` marker is on
  `Datum`, the bulk-copy analyzer counts `copy`/`append` over a
  `[]core.Datum`, and `tools/vetcopies/ceilings.tsv` is ZERO in every
  module, value and bulk: no Datum is copied anywhere in the tree. A
  `[]core.Value` is an array of handles, which R4 says is neither a copy
  nor a construction.
- **Values with nothing per instance share a datum** built at init:
  booleans, none, the empty string, integers in [-1024, 4095], the paren
  and end markers, a reach's `dot`/`dotr` words, each forced-stack word
  (cached per name and arity), and the collection kernel's probes (copied
  into a local handle before they are handed out). Minting one allocates
  nothing; its handle takes its identity in a check pass as `NewValueRaw`
  gave it one.
- **The engine's per-step markers and compiled closures allocate their
  payload with their datum.** `ForwardInfo`, `MarkInfo`, `MoveInfo` and
  `ClosurePayload` are Payloads only as pointers, co-allocated with the
  datum in one object (`newCoDatum`, `setCoPayload`; `NewClosureValue`), so a forward marker costs one allocation per state
  as the by-value payload did, and the VM's closure push one. A marker that
  takes a new state takes a new datum, so a snapshot that kept the old one
  keeps the old state.
- **Type identity is read one pointer from the node.** A builtin node's
  interval labels (`in`/`out`) and every node's depth live in its datum,
  in the room the 64-byte size class leaves, so `Type.Equal`'s label fast
  path, `IsAncestor` and the LCA walk read the datum, not the datum and
  then `tmeta`. Moving the labels took five of the interpreter's loop
  anchors from +11–24% of phase 3 to −1–+15%.
- **Two escapes found on the way.** The matcher's word probes
  (`&Value{Parent: TAtom}`) had been stack temporaries; written as
  `Value{d: &Datum{…}}` they allocated per scan step (a third of
  `map_get`'s allocations) until they became shared probe datums. And the
  unify rule table's type-parameter predicate handed out `&v` of its
  by-value argument (`typeParamLitNode`), allocating per unification; it
  asks a non-escaping predicate now (`isTypeParamLit`). The "moved to
  heap" lists of core, eng, compiler, check and basic are at or below
  phase 3's, with one new entry on weak-flex revival's cold path.
- **A source gate followed the spelling.** `TestNoRawDataNilProbes`
  matched `.Data == nil`, which the accessor no longer spells; it matches
  `.Data() == nil` too, so it still bites.

| | phase 3 | phase 4 |
|---|---:|---:|
| Value (bytes) | 64 header | 24 handle + a shared 64-byte Datum |
| non-test copies of the value structure (vet) / bulk | 12,799 / 291 | 0 / 0 |
| anchors, geomean time vs phase 3 (55 benchmarks, five interleaved rounds) | 1.000 | 0.920 |
| interpreter / compiled lane vs phase 3 | 1.000 / 1.000 | 0.987 / 0.846 |
| anchors vs phase 0 (chained through phase 3's 0.615) | 0.615 | 0.566 |
| allocs/op, bytes/op, anchors geomean vs phase 3 | 1.000 / 1.000 | 0.903 / 0.659 |
| interpreter allocs/op: `for_tight` / `compare_loop` / `map_get` | 6,265 / 3,833 / 5,433 | 5,633 / 3,631 / 5,031 |
| compiled allocs/op: `for_tight` / `do_body` / `recursion_tail` | 644 / 312 / 5,753 | 413 / 312 / 6,001 |
| check / compile benchmarks: time; allocs vs phase 3 | 1.000 / 1.000 | 0.873 / 0.903; +0.7% |
| tape benchmarks (`BenchmarkTape*`), geomean vs phase 3 | 1.000 | ≈0.45 |
| kernel micro-benchmarks (`BenchmarkKernel*`, the ordered map aside) vs phase 3 | 1.000 | 0.98–1.11 |
| parse benchmarks vs phase 3 | 1.000 | 1.02 |

Every interpreter allocation guard is below its phase-3 count, so each
ceiling is lowered by its drop (`interp_allocguard_test.go`), and the
compiled `for_tight` ceiling with it.

What it costs, and where the rest is. A value whose datum is not shared
costs one allocation more than the by-value header did: every mint of a
word, an atom, a string, a list, a map or an integer outside the shared
range, which is why parsing is 2% slower, compiled `recursion_tail` (an
accumulator past 4,095) allocates 4% more, and the check and compile
passes allocate 0.7% more while moving 24% fewer bytes. A read of a body
field follows one pointer more: the kernel micro-benchmarks, which do
nothing but compare, unify and canonicalise a handful of values, run up
to 11% slower, while the interpreter lane is 1% ahead of phase 3 on the
anchors and the compiled lane, whose stacks and locals copy 24 bytes
where they copied 64, 15% ahead. Copying is gone; what remains of the
interpreter's time is where §9's phase-3 profile put it — `Type.Equal`,
the matcher and type-metadata reads (`Behavior`, `Name`, `Rank` are a
datum and a `tmeta` away from a node).

**The accessors' shape is a coverage cost.** The rewrite first spelled a
type node's metadata reads as `v.body().tmeta.F` behind a
`v.body().tmeta == nil` test — two `body()` calls, each a guarded
function — and `Type.Equal` called `body()` twice. That cost little in a
plain build, but under the merged ADR-008 gate, which instruments every
package (`-coverpkg` over the tree), each inlined accessor runs its own
coverage counters: `TestDiagnosticSurfaceParity` took 221 s instrumented
against phase 3's 128 s, test/go's profile overran its 45-minute timeout,
and `TestVariationDifferential`'s 30-second hang detector fired under
the load. Reading the datum pointer once, in one guard
(`if d := v.d; d != nil && d.tmeta != nil`), brought the instrumented
run back to 128 s and made the plain build faster too (the interpreter
lane went from 1.02–1.04 of phase 3 to 0.99). Write a hot accessor as one
guard over `v.d`, never as a chain of `body()` calls.

Not done, with the reason:

- **The naming.** The plan's prose calls the immutable part `*Value` and
  the holder a cell; the code calls them `Datum` and `Value`, so that the
  870 handler signatures, the 5,000-odd `[]Value` and every test read as
  they did. A rename (`Value` → `Cell`, `Datum` → `Value`) is mechanical
  and is the maintainer's call.
- **`WordInfo` and the other value payloads are still boxed beside the
  datum**, two allocations per mint where a pointer payload co-allocated
  with its datum is one; the marker payloads and closures show the
  pattern, at the cost of a pointer assertion at each read site (39 for
  `WordInfo`).
- **Type metadata stays one pointer further from a node.** `tmeta` is
  shared mutable metadata (`behave` rewrites a node's Behavior through
  it), so it cannot be copied into the datum the way the immutable labels
  and depth were.
- **E5's audit is moot but not recorded as done.** Handler results are
  handles; a consumer writing one writes its own handle or builds a new
  datum, never the handler's datum — but the memoised-result copies E5
  lists still copy handles, now 24 bytes each, and were left as they are.

**Phase 5 — 2026-10-15: holds by construction.** Decision 2 keeps list
and map value semantics, built as a new container whose elements are the
receiver's own, and phase 4 is what makes "the receiver's own" literal: a
container's element array is an array of handles, so `set`, `push`,
`merge`, `sort` and the rest of the value-semantics column build a new
spine of references to the same Datums and copy no value (B2's
transitional caveat — "building the new element array copies each
unchanged element's header" — is resolved, and its status says so). No
spec row changed, none needed to, and the langspec corpus passes on the
phase-4 tree. A persistent container representation, which would share
structure between versions instead of copying the reference array, is
not needed for the policy and was not built.

