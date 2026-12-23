// Check-accuracy ratchet (design/legacy/checker-accuracy-review.10.ignore §5).
//
// Runs `boru check` semantics (Registry.Check.Begin + a normal engine
// run) over every row of the production language spec at lang/spec/
// and counts two things:
//
//   - FALSE POSITIVES: rows whose expectation is a VALUE (the program
//     is correct and runs) but where the checker reports an
//     error-severity diagnostic or a hard error. Target: 0.
//   - UNFLAGGED ERROR ROWS: rows whose expectation is ERROR:* but
//     where the checker is silent. This will never reach 0 — many
//     spec errors are value-dependent (overflow, missing keys,
//     division by zero) and are the runtime's job — so the count is
//     a trend metric, not a target. It is pinned PER SPEC FILE
//     (unflaggedPins), so a change touching one file edits one line.
//
// The pins are ratchets: a change that pushes a count above its pin is
// a checker-accuracy regression and fails this test. When a fix lowers
// a count, lower the pin in the same commit so the gain is locked in.
// The long historical rationale for each pin's value lives in
// design/CHECK-ACCURACY-RATCHET.10.md (moved out of inline comments so
// routine pin bumps stop producing 20 KB single-line merge conflicts).
package langspec

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/modules"
	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/test/specfix"
)

// pinnedFalsePositives is the whole-corpus count of VALUE rows the checker
// wrongly errors on. A ratchet held at zero: any rise is a checker regression.
// The historical rationale that used to live here inline moved to
// design/CHECK-ACCURACY-RATCHET.10.md (§ "False positives").
const pinnedFalsePositives = 13 // LOWERED 16 -> 13 (2026-09-25, the reverse-order NUR run: the predicate runs for real over a concrete candidate, NUR141, and the do-body raise watch, NUR134, clear three value rows the checker used to flag). Before: RAISED 15 -> 16 (2026-09-17, NUR152's corpus rows): module-composition.tsv:L144 `M.run ([x:Integer] => [x add secret])` — the checker reports `no_signature: cannot call f` for a `=>` lambda passed to a module fn's f:Function param, the exact shape of the already-pinned callbacks.tsv:L147 (`M.apply2 ([n:Integer] => [n mul 4]) 3`); its `fn`-word twin (L143) is clean, and the row compiles and runs with parity on both engines (6). One more instance of family (1) below, not a new family. RAISED 0 -> 15 (2026-09-17) by the corpus expansion. Fifteen new rows that RUN CORRECTLY on the interpreter are wrongly rejected by the checker. They are checker DEFECTS, not bad rows — every row was verified against the interpreter before it was written. Two families dominate: (1) fn VALUES crossing a boundary — a higher-order fn taking a f:Function (callbacks L139), a module-exported callback (L147), FnUtil.compose fed to each (L154), a branch-selected fn returned as Function (fold-map-filter L229); (2) DYNAMIC-SCOPE reads across a fn boundary — a callee reading the caller's local (fn-locals-scope L178-L181, L194), which is how boru scoping works and which the checker rejects outright. This pin matters more than its size suggests: a checker finding makes the emitter decline the WHOLE program through the "check diagnostics" sentinel, and that sentinel blocks 13 of the 27 real programs in TestRealProgramsCompile. Checker accuracy is a gating constraint on compilation, not a separate concern. Lower this by fixing the checker, never by deleting rows.

// unflaggedPins is the PER-SPEC-FILE count of `ERROR:` rows the checker leaves
// silent — overwhelmingly runtime-only / value-dependent errors (malformed
// sources fed to registered parsers, division by zero, missing keys, builder
// and registration state) that are the runtime's job, not statically flaggable.
//
// It replaces a single global pin so a change touching one spec file edits ONE
// line here instead of a 20 KB shared line — two branches adding rows to
// different files no longer conflict. Ratchet rules, per entry:
//   - adding spec rows that raise a file's count: bump that file's entry and
//     say why in the commit message;
//   - a checker improvement that lowers a count: lower the entry to lock it in
//     (the test logs the suggestion);
//   - a file absent from this map is expected to have ZERO unflagged rows; the
//     first unflagged row in it fails the test until you add an entry.
//
// Keep entries sorted by filename so new files slot in predictably. The
// aggregate history is archived in design/CHECK-ACCURACY-RATCHET.10.md.
var unflaggedPins = map[string]int{
	// refine-flex.tsv: the `Sorted` predicate over a map BUILT by `set`
	// (L29) — the candidate reaches the predicate-typed param as a check
	// CARRIER, which the predicate unifier admits since NUR102 (only the
	// run can tell a carrier's membership; rejecting it committed the
	// wrong arm — `we (f 2)` answered int-arm for even-arm). The runtime's
	// param guard raises the signature_error; added 2026-09-25.
	"refine-flex.tsv":    1,
	"edge-modules-2.tsv": 1, // 2026-09-25 (NUR191): a module fn's return-count row raises only at run time (the frame's count is the runtime contract)
	// callbacks.tsv: 3 ERROR rows, added 2026-09-25 with NUR261 (a named fn
	// value's no-match on the callback seam raises uncalled_function as the
	// interpreter's step of `h/v` does) — runtime raises over the callback's
	// per-element candidates, which the checker's static pass cannot see.
	"callbacks.tsv": 3,
	// fn-locals-scope.tsv: 4 ERROR rows, added 2026-09-22 with the
	// branch-carried def (compiler/go/branch_carried.go), NUR110's closure —
	// a name bound inside ONE arm of a branch the checker cannot decide,
	// read after the merge, on the path that skipped the arm: the
	// interpreter and the compiled program both raise undefined_word at the
	// read (the compiled lane used to bake the arm's value). The checker
	// binds the name after the branch — its model has no third state
	// between bound and unbound (design/SESSION-HANDOVER.0.md, NUR110's
	// record) — so it cannot flag the read; that is the checker's T4 debt,
	// not the rows'. Falls when the checker learns a conditional binding.
	"fn-locals-scope.tsv": 4,
	// fold-map-filter.tsv: 2 ERROR rows the checker cannot statically flag,
	// added 2026-09-17 with the corpus expansion. Both are RUNTIME-only
	// failures of a callback the checker cannot resolve statically — the
	// same fn-value-crossing-a-boundary family behind that file's
	// false positives. They are pinned here because the checker genuinely
	// cannot decide them today, not because the rows are wrong.
	"fold-map-filter.tsv": 2,
	// each-variants.tsv: 1 ERROR row, added 2026-09-18 with NUR153's ruling —
	// the pin that an anonymous `=>` whose body is a single BARE container
	// defers, so its param is unbound and the row raises `undefined_word` at
	// RUN time. The checker cannot flag it statically: the body is well-typed
	// and the name is a bound param where the checker reads it; only the
	// residual rule, applied when the container leaves the frame, makes it
	// unbound. Pinned because the checker genuinely cannot decide it.
	"each-variants.tsv": 1,
	// accessor.tsv: both unflagged rows are STORE misses (get + the NUR021
	// getr twin) — deliberately unproven: the context store is open-world
	// (a prototype layer / another scope may bind the key), so
	// getStoreReturnsFn stays optimistic on a static miss by design. The
	// Xml strict-miss row in the same batch IS flagged (getrXmlReturns).
	"accessor.tsv": 2,
	// bytecode-migrated.tsv: 0 → 1 on 2026-09-07 (the twenty-sixth
	// increment's graduation of frontier-hof-audit.tsv's §9 mk0 row): a
	// 0-arg apply of a 1-arg captured fn inside a returned lambda raises
	// signature_error at RUNTIME, when the closure is applied — the checker
	// sees a Function-typed capture and cannot know its arity statically.
	// (The twenty-seventh increment's graduated apply-over-a-gradual-lead
	// negative twin is NOT among these: the plain check flags its no-match
	// at the call over the concrete rule map.)
	"bytecode-migrated.tsv": 1,
	// bytes.tsv: the bytes words' refusals of a value — a byte out of range
	// or not an Integer, bytes that are not UTF-8 — and the frames' refusals
	// at run time: a class with no layout given to convert Bytes or unpack,
	// too few bytes, a field its segment cannot hold, a size field holding a
	// negative Integer (given or decoded), a bits field decoded past the
	// Integer range, a frame past the cap on what one word builds. Each
	// turns on a value the check pass does not compute, or on a class it
	// does not tell from a frame type (the frame words take a Class and
	// decline one with no layout). 8 -> 12 on 2026-12-10, with the frame
	// sizes tested as Integers: the four refusals are new rows.
	"bytes.tsv": 12,
	// fnpred.tsv: ONE unflagged class, and every unflagged row is in it — a
	// CONCRETE value failing a predicate (`def q:Even 5`, and the typed-param
	// twin `f 5`). Running a user predicate over a literal is decidable in
	// principle, but the check pass does not, so the membership failure
	// surfaces at runtime. record.tsv carries the same gap for the same
	// shape, and the capitalised-fn form `fnpred` replaces is unflagged
	// identically — so this is not a regression the word introduced.
	//
	// 6 -> 5, 2026-08-25: the pin and its comment were written from reasoning
	// rather than measurement when the word landed, and named two further
	// classes that the checker in fact DOES flag — the malformed spec lists
	// (`fnpred_invalid_spec`) and the unknown param type. Measured with
	// BORU_LOG_UNFLAGGED=1; only the five membership rows remain.
	//
	// 5 -> 0, 2026-09-25 (NUR141): the check pass RUNS a pure predicate over
	// a concrete candidate instead of admitting it, so the five membership
	// rows are flagged statically now.

	// fn-value.tsv: the §7 bare read of a Function param (NUR123) — the
	// checker binds a CARRIER for the param, which no signature can
	// dispatch, so the no-match a 1-arg lambda raises when read with no
	// argument is the runtime's (both lanes raise it; the interpreter's own
	// word dispatch under the binding name).
	"fn-value.tsv": 1,
	// as.tsv: the weak-payload guard row is a RUNTIME-only compile failure by
	// design — the ascribed dispatch statically commits the base FlexMap
	// overload (sound: the interpreter takes the same widened match), and
	// the base handler's own payload-kind check (`set: expected a FlexMap,
	// got WeakFlexMap`) fires over the real runtime value; the check-mode
	// carrier has no payload to inspect. The second unflagged row is the
	// gradual §7 one: a dynamic(Any) value ascribed to Map passes the
	// check optimistically (the tree lattice cannot refute it) and the
	// as handler's runtime validation raises as_error over the concrete
	// Integer.
	"as.tsv":                2,
	"case.tsv":              2,
	"class.tsv":             1,
	"compare-restrict.tsv":  2,
	"control.tsv":           1,
	"edge-containers-2.tsv": 64, // 5 -> 14 (2026-12-04, NUR535): the value-depth rows, and two of a type with a `behave` slot. A value is nested past the bound by the rounds of a loop, or holds itself through a write in place, and is refused where a word walks it; the check pass runs no loop and writes no container, so it sees no value to refuse. 14 -> 22 (2026-12-04, NUR535): the unifier's rows, refused by unify, is, tand, tall and case for the same reason. 22 -> 27 (2026-12-04, NUR535): the rows of the kernel's other walks — a fn's computed record pattern, the captures of a computed fn or lambda body, the deep copy, a class's default — refused for the same reason. 27 -> 30 (2026-12-04, NUR535): a Micron and a Patrun that hold themselves through a flex map, refused by deq and cmp for the same reason. 30 -> 37 (2026-12-04, NUR535): the words whose answer is an order or an equality — sort, grade, sortby and teq — refused for the same reason. 37 -> 42 (2026-12-05, NUR535): the words whose answer is a union — tor, tany, and tand over two complements — refused for the same reason. 42 -> 49 (2026-12-05, NUR535): a unification that is one test among others — a declared return, a write into a typed list or map, a child class's field against its parent's, TypeUtil.merge's fields — refused for the same reason (five rows), and two shallow controls the check pass does not flag: a declared return that is no member, and two record fields that do not unify. 49 -> 55 (2026-12-05, NUR535): a dispatch that cannot read a signature's test to its end — written forward, on the stack, as a group, through a union, with the typed overload alone, and on the stack where a quoted head takes nothing — refused for the same reason. 55 -> 57 (2026-12-05, NUR535): the engine's probes — a word parked with its value at a statement boundary, and a value call that finished collecting and is asked whether it widens — refused for the same reason. 57 -> 67 (2026-12-05, NUR535): a callback's choice of its signature — filter, each and fold over a map, walk's hook, a combinator's operand, StructUtil.walk's callback, a service's handler — `is` over a predicate's refused signature and a predicate type's body, and a walk's tree that a callback's answer made deeper than the bound, refused for the same reason. 67 -> 64 (2026-12-17): boru:struct-util was removed from boru, and with it three of those rows — StructUtil.walk's callback, the tree its callback's answer made deeper than the bound, and StructUtil.clone's deep copy.
	"edge-containers-3.tsv": 5,
	"edge-dispatch-2.tsv":   0,
	// 3 -> 6: the three string-option leniency rows became ERROR rows when
	// unknown option keys and out-of-domain values started being rejected.
	// They are RUNTIME rejections — the option map is a plain Map at a Map
	// slot, so the checker cannot see the key set statically — hence
	// unflagged rather than a checker regression.
	//
	// 6 -> 11: NUR127 declared the five enumerated option domains that had
	// none (style, tgt, quote, form, norm), so a mistyped VALUE for those
	// keys is declined instead of silently taking a switch's default arm.
	// The five new rows are the same shape as the three above and unflagged
	// for the same reason — the key set and its domains live in the handler,
	// not in the Map's type — so this is corpus growth, not lost checker
	// coverage. The false-positive count is unmoved at 0.
	"edge-dispatch-3.tsv": 11,
	"edge-errors-1.tsv":   3,
	"edge-errors-2.tsv":   1,
	"edge-forward-1.tsv":  1,
	"edge-forward-2.tsv":  1,
	// edge-quote-1.tsv / edge-quote-3.tsv: one row each, the same shape —
	// a WORD element pulled out of a quoted list bare (`quote [add 1 2] get
	// 0`, and its macroexpand twin) re-fires at the pointer and raises
	// `signature_error` at run time. Newly unflagged 2026-08-26, and the
	// flag they lost was a PHANTOM: check mode's `get` yields a Word-typed
	// CARRIER, which the step loop used to dispatch as a token even though
	// a carrier has no WordInfo and therefore no name — so what "flagged"
	// these rows was `undefined_word` naming no word, at no position
	// (NUR103). With that arm fixed the checker types the row `Word`, which
	// is exactly right; whether the word it stands for dispatches cleanly
	// depends on WHICH word and is not decidable from the carrier.
	"edge-quote-1.tsv": 1,
	"edge-quote-3.tsv": 1,
	// edge-scalars-3.tsv: the pad byte-cap PROJECTION row (PR #306
	// review — a multi-byte fill exceeding maxStringResultBytes) is a
	// value-dependent resource bound, the runtime's job.
	"edge-scalars-3.tsv": 1,
	// edge-types-2.tsv: 3 -> 0 (2026-09-25, NUR141 — the predicate rows,
	// run for real over their concrete candidates, are flagged).
	"edge-types-3.tsv": 3,
	"error.tsv":        1,
	// flex.tsv: 9 -> 10 with the NUR022 `del` rows. The tenth is the Store
	// delete-then-read row, unflagged for exactly the reason accessor.tsv's
	// entry above gives — a context store is OPEN-WORLD, so a static miss
	// is never proven. delStoreReturnsFn widens the deleted key to dynamic
	// Any rather than recording it absent, because the shape model is
	// join-only monotone: "definitely gone" is a narrowing claim a later
	// set on another path would falsify. The five `del` COMPILE FAILURE rows in
	// the same batch (Class, Micron, List, FlexList, WeakFlexList) ARE all
	// flagged by their guaranteed-error mirrors. 10 -> 12 (2026-12-04): a
	// flex container handed to a map or list pattern it fails — `f (flex
	// {b:1})` for `x:{a:Integer}`, `f (flex ['s'])` for `x:[Integer]`. The
	// check pass's carrier for a flex container holds the container's store
	// shape, not its entries, so it meets a pattern gradually and the run
	// reads the entries; read as entries it was a nil map (an internal_error
	// on the matching row) and an empty list (a no_signature on it).
	"flex.tsv":            12,
	"forward-barrier.tsv": 1,
	"generics-class.tsv":  2, // 3 -> 2 (2026-12-17): boru:struct-util was removed from boru, and with it the row whose reify named another instantiation than the value's $class.
	"generics-fn.tsv":     1,
	"generics.tsv":        3,
	"higher-order.tsv":    4,
	"list-words.tsv":      1, // 0 -> 1 (2026-12-10, slice 11 of pure): `stack` refuses a count deeper than the stack it is given, read as the whole Integer (4294967297, not the 1 a 32-bit int would wrap it to), at run time — a fact of the count's value and the stack's depth
	"macro.tsv":           1,
	"micron.tsv":          0,
	// module-array.tsv: 0 → 6, all six from NUR030's fix. `group`'s keys
	// are Strings only, and the compile failure is a RUNTIME check on each key's
	// type — it cannot be static, because the signature is `[TList]` /
	// `[TList TList]` and a List's ELEMENT types are not part of it. A
	// list whose elements are statically Integer is still a well-typed
	// argument; only walking it finds the bad key. Flagging these would
	// need element-type carriers on the list slots, which the checker
	// does not have and this record did not open.
	"module-array.tsv":    6,
	"module-debug.tsv":    5, // 3 -> 5 (2026-12-04, NUR535): Debug.sizeof and Debug.shape refuse a value that holds itself as they walk it, at run time; the check pass writes no container
	"module-emitlang.tsv": 8,
	"module-fmt.tsv":      7, // 3 -> 7 (2026-12-04, NUR535): Fmt.render refuses a doc that is its own body and a body that holds itself, and names a body that is no doc, as it reads the doc; Fmt.tree refuses source whose tree ends past the bound as it builds it — all run-time facts of the value
	// module-fn.tsv: the two `FnUtil.curry` compile failure rows. Both are the
	// native's own RUNTIME shape checks over the operand it received — a
	// multi-overload function, and a unary one — and the checker sees a
	// well-typed Function argument at a Function slot with nothing to prove
	// wrong: overload count and parameter count are payload facts, not
	// signature facts. (They graduated here from the frontier ledger on
	// 2026-08-25, when the fn-util family declared CompileStoresFn and the
	// Stage 3 fn-operand wall in front of them lifted; they were unflagged
	// there for the same reason.)
	"module-fn.tsv": 2,
	// 34 → 35: C2's read-line declines an OUTPUT stream at runtime — stdout is
	// a perfectly good StreamKind, so the shape checks out statically and only
	// the handler knows it is the wrong direction. Its two sibling negatives
	// (a String where a stream is required, an Integer where a stream is
	// required) ARE shape compile failures, so the checker flags them and they do not
	// move this count. That split is the rule: shape is static, value and
	// direction are not.
	//
	// 29 → 34: C1 added five ERROR: rows the STATIC checker cannot see.
	// boru/exit is raised by the exit handler at RUNTIME (IO.exit 3 / 0, and
	// the one crossing a handler-less `do`), and the 0..125 range check is
	// a runtime guard on a value the checker treats as an ordinary Integer
	// (IO.exit 126 / 200). The two rows the checker DOES flag — the String
	// code and the non-String env name — are signature errors, which is
	// exactly the line between the two: shape is static, value is not.
	"module-io.tsv":        31, // 30 -> 31 (2026-12-18, NUR561): a jsonic include that names no in-memory file is refused when the read runs; which files exist is a run-time fact, and the check pass reads no document
	"module-log.tsv":       6,
	"module-matrix.tsv":    9,  // 0 -> 2 (2026-12-04, NUR535): make refuses a list that holds itself, and convert a list view past the bound, as each walks the value at run time. 2 -> 9 (2026-12-16): a size, index or shape is tested as the Integer it is against its bounds or the element cap, a nested list's shape against the cap and each sub-tensor's length against its level's — all values the run has, not the checker
	"module-minilang.tsv":  25, // 20 -> 25 (2026-12-04, NUR535): jq, jp, sp and xp refuse a subject that holds itself, and jq data built past the bound, as they convert it at run time
	"module-net.tsv":       2,
	"module-parse.tsv":     8,  // 4 -> 5 (2026-12-04, NUR535): a custom matcher's token value that holds itself is refused when the parser RUNS; the check pass runs no parser, and writes no container. 5 -> 8 (2026-12-04, NUR535): an option, and an alt's custom and propagated props, holding a map that holds itself are refused as the grammar is built, at run time
	"module-parselang.tsv": 15, // 13 -> 15 (2026-12-17, NUR560): an aontu include is refused where the program put an in-memory file system over its file access, which it does at run time; the check pass refuses the include too, and folds to the dynamic type
	"module-query.tsv":     4,  // 1 -> 2 (2026-12-23, NUR564): a cast's type is refused when select reads it, unless it is one of the few the store knows; the type is a string's content, which the check pass does not read. 2 -> 4 (2026-12-23): a parenthesised expression in a condition runs when where builds the clause, so an error in it, and an empty parenthesis, are refused there; the check pass does not run a module's clause words
	// module-rand.tsv: 0 -> 1. `Rand.list-of [] 2` — an EMPTY generator
	// body with a positive count. The emptiness is visible statically, but
	// whether it is an error depends on the COUNT, which is a plain Integer
	// slot: n=0 runs the body zero times and answers [], n>0 raises. A
	// value-dependent error the checker cannot decide without the value.
	// path-modifier.tsv: 1 -> 2, and BOTH rows are the same undecidable shape —
	// a division by a zero the checker sees only as an Integer. The second is
	// `def m {d:div/v} end 10 0 m.d/s`, added with the /s trailing-apply fast
	// lane to cover that lane's ERROR arm, which cover-gate had flagged as
	// unreached. Writing it is what exposed NUR113: the compiled lane answered
	// with the right error and NO caret where the island it replaced had one.
	// Both engines now report 1:26, so the row pins the position as well as
	// the taxonomy.
	//
	// path-modifier.tsv: the first row, `def m {d:div/v} end m.d 0 10` — a division
	// by zero reached through a parked native. The divisor is a plain Integer
	// literal, and whether dividing by it errors is a fact about its VALUE, not
	// its type; the checker types the row and stops there. Genuinely
	// undecidable statically — unlike the retired fn-value.tsv entry, which
	// pinned an error the checker merely declined to look for (NUR111).
	//
	// It is in the corpus for its DIAGNOSTIC, not its taxonomy: both engines
	// have always agreed this raises arith_error, and what the row pins is that
	// the compiled lane still points at 1:10. That is invisible to every gate
	// but the compile-or-fallback walk, which compares positions.
	//
	// path-modifier.tsv: 2 -> 3, and the third is the SAME undecidable shape
	// once more — `def m {d:div/v} end m.d/u 4 0`, a division by a zero the
	// checker sees only as an Integer. It exists for the same reason the /s row
	// above does: cover-gate flagged the USURP lane's error arm as unreached
	// once that lane stopped islanding, and the arm is only reachable through a
	// handler that actually raises. Three rows, one shape, three lanes — parked
	// native, trailing apply, usurp — which is the pattern to expect as each
	// remaining lane graduates off the island.
	"path-modifier.tsv": 3,
	"module-rand.tsv":   1,
	"module-scry.tsv":   3, // the two unknown-word rows: Scry.sig / Scry.body look the NAME up at run time, as their Debug twins do (NUR063). 2 -> 3 (2026-12-04, NUR535): Scry.shape refuses a value that holds itself as it walks it
	"module-sift.tsv":   24,
	// module-test.tsv: 0 -> 3. The three check-prop count guards
	// (runs < 1, max-shrinks < 0) are RUNTIME value checks — the
	// signature slots are plain Integer, so the checker cannot see
	// the domain statically.
	"module-test.tsv": 7, // 3 -> 5 (2026-09-25, NUR081): two `Test.skip` count rows raise range_error at run time, a value contract the checker does not model. 5 -> 7 (2026-12-04, NUR535): Assert.equal and Assert.not-equal refuse two values past the depth bound at run time; the check pass runs no loop, so it sees no such value

	"module-time.tsv":      2,
	"module-type.tsv":      2, // 0 -> 2 (2026-12-04, NUR535): TypeUtil.exclude and TypeUtil.extract refuse two alternatives past the depth bound at run time; the check pass runs no loop, so it sees no such value
	"module-tui.tsv":       6, // 5 -> 6 (2026-12-04, NUR535): Tui.focusable refuses a widget that is its own child as it walks the tree, at run time
	"module-vault-tui.tsv": 1,
	"module-vault.tsv":     45, // 43 -> 45 (2026-12-04, NUR535): an option with a value reaches the backend lookup, and one holding a map that holds itself is refused before it, both at run time; the check pass writes no container
	"module-vm.tsv":        7,  // 0 -> 4 (2026-12-04, NUR536): the sandbox-depth rows. A sandbox past the policy's depth is refused when the program asking for it RUNS inside a sandbox; the check pass runs no sandboxed program. 4 -> 7 (2026-12-04, NUR535): a deny policy refuses the code as it runs, and a policy holding a map that holds itself is refused as it is read, at run time
	"open-words.tsv":       3,
	"patrun.tsv":           1,
	"reach.tsv":            3,
	// record.tsv: 2 → 3 with NUR069's enforcement rows. Three ERROR rows
	// were added (a module fn returning the wrong type in each direction,
	// and a predicate's failing branch); the checker statically flags two
	// of them and misses one — the enforcement itself is a RUNTIME check
	// on the CallBoru dispatch path, so a violation the static pass
	// cannot resolve to a concrete return value stays the runtime's job.
	// 3 -> 2 (2026-09-25, NUR141): the predicate's failing branch is
	// flagged now that the pure predicate runs over the concrete candidate.
	"record.tsv":            2,
	"scalar-micron-ops.tsv": 1,
	"storage.tsv":           1,
	// string.tsv: pad's refusals of a negative width (for a value and
	// for a string), of a width past the cap on one string, and of a
	// list that holds itself — each read off the value pad is given,
	// the runtime's job; added with pad on values (pure slice 16).
	"string.tsv":     4,
	"usurp.tsv":      1,
	"user-types.tsv": 5,
	// valof.tsv (was ref.tsv, pinned at 1): 1 → 2 with the /v totality
	// rows, then 2 → 0 with NUR073's BROAD park (2026-08-24). §2's
	// paren rows were rewritten from "the paren re-steps and fires" to
	// "the paren PLACES the held value", which retired the two
	// unbound-name ERROR rows the old spellings carried — nothing in
	// the file is left for the static pass to miss.
	"valof.tsv": 0,
	// The weak set/append compile failures and typed weak writes are check-
	// mirrored (WeakValueMirror + CheckTypedWrite, pure/go/writes.go). The
	// residue is make's own errors — source-family mismatch and a
	// declined CONSTRUCTION entry (no make mirror) — plus an
	// out-of-bounds index the static length tracker cannot see.
	"weak-flex.tsv": 4,
}

func TestCheckAccuracyRatchet(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var falsePositives, unflagged, valueRows, errorRows int
	unflaggedByFile := map[string]int{}
	// rowLogs holds the per-row UNFLAGGED (BORU_LOG_UNFLAGGED), FALSEPOS
	// (BORU_LOG_FALSEPOS) and FALSE POSITIVE lines until the walk is done:
	// workers see rows in no promised order, and a listing a reader diffs
	// between two runs has to read the same every time, so it is sorted into
	// file-then-line order before it is printed.
	var rowLogs []checkLogRow

	specWalk(t, func(t testing.TB, r specRow) {
		// bytecode-combinations.tsv is a compiled-vs-interpreter PARITY
		// fixture (validated by the differential / whole-corpus / spec
		// gates), not a checker-accuracy spec — its rows deliberately
		// exercise dynamic/island shapes the gradual checker widens, so
		// it must not move the false-positive / soundness baselines.
		if r.File == "bytecode-combinations.tsv" {
			return
		}
		if len(r.Cells) < 2 {
			return // malformed rows are TestSpecProd's problem
		}
		input := r.Input
		expected := strings.TrimSpace(r.Cells[1])
		expectError := strings.HasPrefix(expected, "ERROR:")

		flagged := checkFlagsError(t, input)

		mu.Lock()
		defer mu.Unlock()
		if expectError {
			errorRows++
			if !flagged {
				unflagged++
				unflaggedByFile[r.File]++
				if os.Getenv("BORU_LOG_UNFLAGGED") != "" {
					rowLogs = append(rowLogs, checkLogRow{r.File, r.Line,
						fmt.Sprintf("UNFLAGGED %s: %s", r.Key(), input)})
				}
			}
			return
		}
		valueRows++
		if flagged {
			falsePositives++
			if os.Getenv("BORU_LOG_FALSEPOS") != "" {
				rowLogs = append(rowLogs, checkLogRow{r.File, r.Line,
					fmt.Sprintf("FALSEPOS %s: %s", r.File, strings.TrimSpace(r.Cells[0]))})
			}
			rowLogs = append(rowLogs, checkLogRow{r.File, r.Line,
				fmt.Sprintf("FALSE POSITIVE %s: %s", r.Key(), input)})
		}
	})
	for _, line := range sortedCheckLogRows(rowLogs) {
		t.Log(line)
	}

	t.Logf("check-accuracy: %d/%d value rows falsely flagged; %d/%d error rows unflagged",
		falsePositives, valueRows, unflagged, errorRows)

	if falsePositives > pinnedFalsePositives {
		t.Errorf("false positives rose to %d (pin %d) — the checker now wrongly rejects correct spec rows",
			falsePositives, pinnedFalsePositives)
	} else if falsePositives < pinnedFalsePositives {
		t.Logf("false positives improved to %d — lower pinnedFalsePositives to lock it in", falsePositives)
	}

	// Per-file unflagged comparison: a file above its pin is a REGRESSION
	// (lost coverage, or spec rows added without bumping its entry); a file
	// below its pin is an IMPROVEMENT to lock in. Localizing to the file keeps
	// each change editing one line of unflaggedPins.
	var over, under, unknown []string
	for name, got := range unflaggedByFile {
		pin, ok := unflaggedPins[name]
		switch {
		case !ok && got > 0:
			unknown = append(unknown, itoaKV(name, got))
		case got > pin:
			over = append(over, itoaKV(name, got)+" (pin "+itoa(pin)+")")
		case got < pin:
			under = append(under, itoaKV(name, got)+" (pin "+itoa(pin)+")")
		}
	}
	// A pin whose file no longer produces any unflagged row is fully stale.
	for name, pin := range unflaggedPins {
		if _, seen := unflaggedByFile[name]; !seen && pin > 0 {
			under = append(under, itoaKV(name, 0)+" (pin "+itoa(pin)+")")
		}
	}
	sort.Strings(over)
	sort.Strings(under)
	sort.Strings(unknown)

	if len(unknown) > 0 {
		t.Errorf("%d spec file(s) have unflagged ERROR rows but no unflaggedPins entry — "+
			"add an entry (these are runtime-only errors the checker cannot statically flag):\n  %s",
			len(unknown), strings.Join(unknown, "\n  "))
	}
	if len(over) > 0 {
		t.Errorf("%d spec file(s) regressed above their unflaggedPins entry — the checker lost "+
			"coverage, or spec rows were added without bumping the entry:\n  %s",
			len(over), strings.Join(over, "\n  "))
	}
	for _, u := range under {
		t.Logf("unflagged improved: %s — lower its unflaggedPins entry to lock it in", u)
	}
}

// checkLogRow is one per-row log line a walk in this file holds back until
// the walk is done, keyed by the row it names so the listing can be printed
// in file-then-line order whichever worker saw the row first.
type checkLogRow struct {
	file string
	line int
	text string
}

// sortedCheckLogRows returns the lines in file-then-line order; a row's own
// lines (FALSEPOS then FALSE POSITIVE) keep the order they were recorded in.
func sortedCheckLogRows(rows []checkLogRow) []string {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].file != rows[j].file {
			return rows[i].file < rows[j].file
		}
		return rows[i].line < rows[j].line
	})
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.text
	}
	return out
}

// itoaKV formats a "name=n" pair.
func itoaKV(name string, n int) string { return name + "=" + itoa(n) }

func itoa(n int) string { return strconv.Itoa(n) }

// checkFlagsError runs one spec row in check mode against a fresh
// production registry (the same setup as runSpecProd) and reports
// whether the checker flags it: a parse failure, a hard run error, or
// any error-severity diagnostic.
func checkFlagsError(t testing.TB, input string) bool {
	t.Helper()
	values, err := parser.Parse(input)
	if err != nil {
		return true // parse errors are flagged by definition
	}
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	specfix.RegisterQFixtures(reg)
	reg.SetParseFunc(parser.Parse)
	modules.InstallResolver(reg)
	native.SetHostClock(reg, specClock)

	done := reg.Check.Begin()
	_, runErr := native.NewTop(reg).Run(values)
	// Mirror lang.(*Boru).Check: a fn-body forward reference to a name defined
	// LATER in the same program (mutual recursion isod/isev, a body referencing
	// a sibling def below it) is flagged undefined_word at eager body-analysis
	// time, then rescued once the def exists. The real checker drops these
	// before reporting; the ratchet must too, or it over-counts forward-ref
	// false positives the CLI never shows.
	reg.RescueForwardRefDiagnostics()
	diags := reg.Check.Diagnostics
	done()

	if runErr != nil {
		return true
	}
	for _, d := range diags {
		if d.Severity == core.SeverityError {
			return true
		}
	}
	return false
}

// ---- type-soundness differential (checker-accuracy-review.10.md §5,
// follow-on): for every value row that BOTH checks clean and runs,
// the runtime result's type must be covered by the checked carrier —
// `typeof(actual) ⊑ checked`. This is the assertion that catches
// wrong-TYPE checker bugs (A1, A4), which the value-pinning ratchet
// cannot see. Violations are pinned and may only decrease.

// pinnedTypeSoundnessViolations is the whole-corpus count of clean value rows
// whose runtime result type is NOT covered by the checked carrier (a wrong-TYPE
// checker bug the value-pinning ratchet can't see). Held at zero. History:
// design/CHECK-ACCURACY-RATCHET.10.md (§ "Type-soundness violations").
const pinnedTypeSoundnessViolations = 6 // the REGRESSION ceiling (lanes_test.go; end state 0): 7 (main) / 3 (#518) -> 6 on 2026-09-28 (the merge of main e8702ac into #518): #518's numeric-result fix (fold-map-filter.tsv:L53, the Number accumulator) carries onto main's seven (measured live 6). #518's history: 4 -> 3 on 2026-09-27 — fold-map-filter.tsv:L53 (`0 fold [add] [1 2.5 3]`) is sound: ReturnsNumericBinary (check/go carrier.go) typed any operand pair that was not BigDecimal / BigInteger / Float as Integer, so a Number accumulator summed as [Integer] while it returns 6.5; the result is now Integer only when both numeric operands are Integers, else Number (dynamic over a gradual operand; a strict non-Number operand, reached only through the no-match recovery, keeps the old Integer model — see the note there). The three left are code-bodies.tsv:L137/L141/L219. Before: 5 -> 4 on 2026-09-22 — NUR156: module-composition.tsv:L102 (`5 M.inc/v apply`) is sound now that the check model of `apply` delivers a `/v`-marked reach group unquoted and the re-step dispatches it on the pass. Before: 5 on 2026-09-17, all five rows of the corpus expansion (checker debt the new fn-value and code-body idioms exposed); 0 before it Main's history: 4 -> 7 on 2026-09-25 (the merge with the reverse-order NUR run): three ROWS THAT RUN ADDED, no existing row moved (measured against main's merge base 00ec530, whose four stand): fn-locals-scope.tsv L240 and L241 (NUR201's pins: `do [g]` over a fn that always raises checks as g's declared [Integer] where the run leaves the caught Error — the do's raise watch sees a raise at its own level, not one inside the callee's body) and edge-modules-2.tsv L101 (`3 M.d1 10 typeof`, the parked module closure: the pass models the returned closure applied over the 3 beneath it, [Type] for the run's [Integer Type]). Checker debt the new pins exposed, each row's value pinned on both lanes. Before: 5 -> 4 on 2026-09-22 — NUR156: module-composition.tsv:L102 (`5 M.inc/v apply`) is sound now that the check model of `apply` delivers a `/v`-marked reach group unquoted and the re-step dispatches it on the pass. Before: 5 on 2026-09-17, all five rows of the corpus expansion (checker debt the new fn-value and code-body idioms exposed); 0 before it

func TestCheckTypeSoundness(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var violations, compared int
	// unsound holds the TYPE UNSOUND lines until the walk is done, sorted
	// into file-then-line order before they are printed (see
	// TestCheckAccuracyRatchet).
	var unsound []checkLogRow

	specWalk(t, func(t testing.TB, r specRow) {
		// bytecode-combinations.tsv is a compiled-vs-interpreter PARITY
		// fixture (validated by the differential / whole-corpus / spec
		// gates), not a checker-accuracy spec — its rows deliberately
		// exercise dynamic/island shapes the gradual checker widens, so
		// it must not move the false-positive / soundness baselines.
		if r.File == "bytecode-combinations.tsv" {
			return
		}
		if len(r.Cells) < 2 {
			return
		}
		input := r.Input
		expected := strings.TrimSpace(r.Cells[1])
		if strings.HasPrefix(expected, "ERROR:") {
			return
		}

		checked, flagged := checkRow(t, input)
		if flagged {
			return // counted by the FP ratchet, not here
		}
		actual, ok := runRow(t, input)
		if !ok {
			return // runtime-environment rows (fixtures etc.)
		}
		covered := stackTypeCovered(checked, actual)
		var logLine string
		if !covered {
			logLine = fmt.Sprintf("TYPE UNSOUND %s: %s\n  checked=%s actual=%s",
				r.Key(), input, stackTypes(checked), stackTypes(actual))
		}

		mu.Lock()
		defer mu.Unlock()
		compared++
		if !covered {
			violations++
			unsound = append(unsound, checkLogRow{r.File, r.Line, logLine})
		}
	})
	for _, line := range sortedCheckLogRows(unsound) {
		t.Log(line)
	}

	t.Logf("type-soundness: %d violations across %d compared rows", violations, compared)
	gate(t, "type-soundness violations", violations, 0, pinnedTypeSoundnessViolations, false,
		"clean value rows whose checked residual type does not cover the actual — a wrong-TYPE checker finding")
}

// checkRow runs one row in check mode and returns the residual
// carrier stack plus whether the checker flagged it.
func checkRow(t testing.TB, input string) ([]core.Value, bool) {
	t.Helper()
	values, err := parser.Parse(input)
	if err != nil {
		return nil, true
	}
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	specfix.RegisterQFixtures(reg)
	reg.SetParseFunc(parser.Parse)
	modules.InstallResolver(reg)
	native.SetHostClock(reg, specClock)

	done := reg.Check.Begin()
	out, runErr := native.NewTop(reg).Run(values)
	diags := reg.Check.Diagnostics
	done()
	if runErr != nil {
		return nil, true
	}
	for _, d := range diags {
		if d.Severity == core.SeverityError {
			return nil, true
		}
	}
	return out, false
}

// runRow executes one row at runtime; ok=false when the row needs an
// environment this harness doesn't provide (it errored at runtime
// although the spec expects a value — fixtures, network, files).
func runRow(t testing.TB, input string) ([]core.Value, bool) {
	t.Helper()
	values, err := parser.Parse(input)
	if err != nil {
		return nil, false
	}
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	specfix.RegisterQFixtures(reg)
	reg.SetParseFunc(parser.Parse)
	modules.InstallResolver(reg)
	native.SetHostClock(reg, specClock)
	out, runErr := native.NewTop(reg).Run(values)
	if runErr != nil {
		return nil, false
	}
	return out, true
}

// stackTypeCovered checks the runtime stack against the checked
// carrier stack position-for-position from the TOP. A checked stack
// may be longer (None padding from branch joins); a runtime stack
// longer than the checked one is a violation.
func stackTypeCovered(checked, actual []core.Value) bool {
	// Variadic-spread carrier — ONE checked slot standing for 0-or-more runtime
	// values (a `[]`-declared recursive fn whose depth is a runtime value,
	// recursion.tsv:53; `while`'s trip count; await's winner-takes-all
	// residual, NUR067). The fixed entries BELOW it align with the BOTTOM of
	// the runtime stack and the fixed entries ABOVE it with the TOP; everything
	// between is absorbed, and each absorbed entry must still pass the real
	// typeCovered(elem, ·). So this adds COUNT flexibility only, never TYPE
	// flexibility: a wrong-typed leak is still flagged.
	//
	// The spread used to be recognised only at checked[0], which is where the
	// recursive-fn residual puts it. `99 await {mode:'first'} [[1 2 3]]` puts
	// it on TOP of a fixed Integer instead — checked [Integer, spread(Any)]
	// against a runtime [99 1 2 3] — and the fixed-length path below then
	// rejected a residual that says exactly what happens. Reading the spread
	// wherever it sits is what the carrier already claims; it admits nothing
	// the claim does not.
	for k := range checked {
		elem, ok := core.IsVariadicSpread(checked[k])
		if !ok {
			continue
		}
		below, above := checked[:k], checked[k+1:]
		if len(actual) < len(below)+len(above) {
			return false
		}
		for i := range below {
			if !typeCovered(below[i], actual[i]) {
				return false
			}
		}
		for i := range above {
			if !typeCovered(above[len(above)-1-i], actual[len(actual)-1-i]) {
				return false
			}
		}
		for _, a := range actual[len(below) : len(actual)-len(above)] {
			if !typeCovered(elem, a) {
				return false
			}
		}
		return true
	}
	if len(actual) > len(checked) {
		return false
	}
	for i := 0; i < len(actual); i++ {
		c := checked[len(checked)-1-i]
		a := actual[len(actual)-1-i]
		if !typeCovered(c, a) {
			return false
		}
	}
	return true
}

// typeCovered reports whether one checked carrier admits the runtime
// value's type.
func typeCovered(checked, actual core.Value) bool {
	if core.IsDynamic(&checked) {
		return true
	}
	// A type-as-value actual (typeof / type-algebra / `make`-of-a-type /
	// enum) is covered when its DENOTED node conforms to the checked node —
	// tested BEFORE the disjunct decomposition below. Without this, a checked
	// Enum/Disjunct value (whose DisjunctInfo toCarrier preserves) would be
	// split into its per-alternative atoms and matched against the whole
	// runtime enum value, which is nonsensical (corpus-core.tsv:61 — the two
	// enum mints share members and differ only by ID).
	if actualIsTypeValue(actual) {
		cnode := checked.Parent()
		if core.IsBareTypeNode(&checked) {
			cnode = core.ValueType(checked)
		}
		if cnode != nil && core.TType.ConformsTo(cnode) {
			return true
		}
		if dn := core.ValueType(actual); dn != nil && cnode != nil && dn.ConformsTo(cnode) {
			return true
		}
	}
	if core.IsDisjunct(&checked) {
		di, err := core.AsDisjunct(checked)
		if err != nil {
			return false
		}
		for _, alt := range di.Alternatives {
			if typeCovered(alt, actual) {
				return true
			}
		}
		return false
	}
	node := checked.Parent()
	if core.IsBareTypeNode(&checked) {
		node = core.ValueType(checked)
	}
	if node == nil {
		return false
	}
	// The type-as-value case (typeof / type-algebra / make-of-a-type / enum)
	// is handled at the top of the function, before the disjunct branch.
	//
	// Tag-conformance OR runtime membership. For an ordinary carrier the
	// tag test suffices, but for a subset/singleton carrier the runtime value
	// keeps its BASE tag while genuinely inhabiting the checked type — the
	// checker's real promise is `runtime is checked`, not tag-subtyping. So a
	// predicate-refine (`Big` = Integer gt 10, whose Parent IS Integer, so a
	// concrete Integer's tag never conforms) and a const singleton (a member
	// subtype of ProperString) are covered via Value.Is, which runs the real
	// predicate / equality on the concrete value — still rejecting a genuine
	// non-member (user-types.tsv:124, class.tsv:85).
	return actual.Parent().ConformsTo(node) || actual.Is(node)
}

// actualIsTypeValue mirrors the runtime `is Type` membership rule
// (pure/go types.go isHandler): a value is itself a type when it is a
// bare type node, a structural type body, an (explicit-map) record
// shape, or a Type/-rooted value (Function / Disjunct / Enum). Used by
// typeCovered so a `typeof`/type-algebra result is judged by its
// type-membership, not by its denoted type's lattice parent.
func actualIsTypeValue(v core.Value) bool {
	return core.IsBareTypeNode(&v) || core.IsTypeBody(&v) ||
		core.IsRecordShape(v) || v.Parent().ConformsTo(core.TType)
}

func stackTypes(vs []core.Value) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = v.Parent().Leaf()
		if core.IsDynamic(&v) {
			parts[i] = "dynamic(" + parts[i] + ")"
		}
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// ---- Any-frontier metric (the "narrow types instead of Any" goal):
// counts clean value rows whose residual carrier stack still contains an
// Any-bounded carrier — strict Carry<Any> or dynamic(Any), the two shapes
// where the checker gave up to Any instead of a narrow type. (A dynamic
// carrier with a real bound — dynamic(Integer) — is NOT counted; it has a
// useful type.) Pinned as a ratchet (only decreases) so return-annotation
// / ReturnsFn narrowing work is measured and an Any-widening regression is
// caught. Unlike type-soundness this is a PRECISION metric, not a
// soundness one: a high count is imprecise, not unsound.

// The Any-frontier COUNT is informational (logged, not pinned — pinning it churned
// on every corpus addition); only the RATIO is gated (anyFrontierRatioCeilingPct).
// Frontier-count history: design/CHECK-ACCURACY-RATCHET.10.md.

func TestCheckAnyFrontier(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var anyRows, valueRows int
	byFile := map[string]int{}
	// frontierRows holds the BORU_LOG_ANYFRONTIER lines until the walk is
	// done, sorted into file-then-line order before they are printed (see
	// TestCheckAccuracyRatchet).
	var frontierRows []checkLogRow

	specWalk(t, func(t testing.TB, r specRow) {
		if r.File == "bytecode-combinations.tsv" {
			return
		}
		if len(r.Cells) < 2 || strings.HasPrefix(strings.TrimSpace(r.Cells[1]), "ERROR:") {
			return
		}
		checked, flagged := checkRow(t, r.Input)
		if flagged {
			return
		}
		frontier := residualHasAnyFrontier(checked)

		mu.Lock()
		defer mu.Unlock()
		valueRows++
		if frontier {
			if os.Getenv("BORU_LOG_ANYFRONTIER") != "" {
				frontierRows = append(frontierRows, checkLogRow{r.File, r.Line,
					fmt.Sprintf("ANYFRONTIER %s: %s", r.File, r.Input)})
			}
			anyRows++
			byFile[r.File]++
		}
	})
	for _, line := range sortedCheckLogRows(frontierRows) {
		t.Log(line)
	}

	t.Logf("any-frontier: %d/%d clean value rows end with an Any carrier", anyRows, valueRows)
	for _, kv := range topFiles(byFile, 10) {
		t.Logf("  %3d  %s", kv.n, kv.name)
	}
	// The Any-frontier COUNT is informational (pinning it turns every corpus
	// addition into pin churn), but its RATIO is gated: the fraction of clean
	// rows that end at an Any carrier must not grow past the ceiling below.
	// New corpus rows move both numerator and denominator, so ordinary corpus
	// growth passes; only a systemic precision REGRESSION (a fix that widens
	// results to Any across the board) trips it. Lower the ceiling as
	// precision fronts land; never raise it without a documented decision.
	t.Logf("any-frontier %d/%d — count informational, ratio gated", anyRows, valueRows)
	// anyFrontierRatioCeilingPct gates the FRACTION of clean rows ending at an Any
	// carrier — corpus growth moves numerator and denominator together, so only a
	// systemic precision regression trips it. Lower as precision fronts land; never
	// raise without a decision. History: design/CHECK-ACCURACY-RATCHET.10.md.
	const anyFrontierRatioCeilingPct = 7
	// Under BORU_SPEC_FILES the ratio is a subset's, not the corpus's, so it
	// is reported and not asserted — the same rule gate() (lanes_test.go)
	// applies to every absolute count.
	if filteredCorpus() {
		t.Logf("any-frontier ratio %d/%d against the %d%% ceiling (filtered: not asserted)",
			anyRows, valueRows, anyFrontierRatioCeilingPct)
	}
	if !filteredCorpus() && valueRows > 0 && anyRows*100 > valueRows*anyFrontierRatioCeilingPct {
		t.Errorf("any-frontier ratio %d/%d (%.1f%%) exceeds the %d%% ceiling — a systemic "+
			"precision regression widened results to Any; find the change that grew the "+
			"frontier instead of raising the ceiling",
			anyRows, valueRows, float64(anyRows)*100/float64(valueRows), anyFrontierRatioCeilingPct)
	}
}

// residualHasAnyFrontier reports whether any carrier in a residual stack
// is Any-bounded (strict Any carrier or dynamic(Any)) — the "gave up to
// Any" shape the frontier metric counts.
func residualHasAnyFrontier(stk []core.Value) bool {
	for _, v := range stk {
		if v.Parent() != nil && v.Parent().Equal(core.TAny) {
			return true
		}
	}
	return false
}

type fileCount struct {
	name string
	n    int
}

// topFiles returns the n spec files with the most Any-frontier rows,
// most first — a worklist of where narrowing would pay off most.
func topFiles(byFile map[string]int, n int) []fileCount {
	out := make([]fileCount, 0, len(byFile))
	for name, c := range byFile {
		out = append(out, fileCount{name, c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].n != out[j].n {
			return out[i].n > out[j].n
		}
		return out[i].name < out[j].name
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}
