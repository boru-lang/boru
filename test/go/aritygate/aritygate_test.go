// aritygate_test.go gates the tree against arity-keyed exceptions.
//
// ADR-016: "Every function behaves the same way whatever its arity and
// wherever it came from … this record forbids exceptions keyed on arity or
// origin." Accepted 2026-08-15, and ruled ABSOLUTE by the maintainer on
// 2026-08-25 — "everything everywhere every time and always".
//
// An absolute rule with no gate is a rule nobody can enforce. NUR100 recorded
// two live sites that contradicted the ADR (both closed 2026-09-26: the
// predicate role keys on a one-value APPLICATION through the matcher, the
// poly decline on an overload's declared re-step); a THIRD was found on
// 2026-08-28 —
// the compiler's ARITY-1 BOUNDARY, which decided that a one-input callback
// could compile and a two-input one could not — and it was found while fixing
// something else, not by looking. It had survived unrecorded because it read
// as a compile-coverage limit rather than a semantic exception. A site nobody
// is counting is a site nobody finds.
//
// WHAT THIS GATE COUNTS, and what it deliberately does not. It flags a
// comparison one of whose sides is the ARITY OF A FUNCTION BEING INSPECTED —
// len(sig.Params), len(fd.Signatures), x.Arity, sig.TotalArgs(). It does NOT
// flag a handler bounds-checking the args IT received (`len(args) < 2`): that
// is a function reading its own declared positions, which every handler does
// and which is not an exception to anything. The distinction is the whole
// design of the predicate — an earlier draft that counted bare `len(args)`
// found 298 sites across 100 files and would have been noise.
//
// A PIN IS NOT AN ACCUSATION. Most entries below are the matcher and its
// machinery — engine.go, signature.go, match.go, carrier.go — reading arities
// in order to MATCH a signature. That IS the one argument rule; implementing
// it is not an exception to it. The pins exist so that a CHANGE in the count
// forces someone to look and say which kind it is. The two entries that
// were known divergences (NUR100) are closed; their files' remaining pins are
// the argument rule's own reads.
//
// If this test failed because a count ROSE: say which kind the new site is. If
// it implements the argument rule (matching, dispatch, canon), raise the pin
// and note why. If it decides behaviour BY arity — whether a function may act
// as a predicate, whether a body may compile, which overload is admitted —
// that is what ADR-016 forbids, and the fix is to key on the thing you
// actually mean (a role, a declaration, a container) rather than on a count.
//
// If it failed because a count FELL: that is the ratchet tightening. Lower it.
package aritygate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// countSel names the SELECTORS whose length is a function's arity. A selector
// is required — a bare `len(args)` is a handler reading its own positions, not
// an inspection of some other function's shape.
var countSel = map[string]bool{
	"Params": true, "Signatures": true, "OwnSigs": true, "ArgTypes": true, "Args": true,
}

// arityNames are the direct arity accessors — no len() involved.
var arityNames = map[string]bool{
	"Arity": true, "NParams": true, "NArgs": true, "TotalArgs": true, "ArgCount": true,
}

// pinnedAritySites is the exhaustive census, repo-relative file → number of
// arity comparisons. See the header for what a pin means.
var pinnedAritySites = map[string]int{
	// ── The matcher and its machinery: reading arities to MATCH a signature
	//    is the one argument rule (core/go/CLAUDE.md, "Signature Ordering"),
	//    not an exception to it.
	// 33 -> 28: the plan-level matcher moved to core/go/collect_plan.go
	// (PlanMatch, the sixty-fourth increment) with its five comparisons —
	// the per-candidate arity reads that fill positions from the forward
	// scan and the stack, the argument rule itself. The sites did not
	// change; the file did.
	// 28 -> 27 (the sixty-sixth increment): barrierReceiverWord's one
	// comparison (`s.BarrierPos < s.TotalArgs()` — does any overload read a
	// slot from the enclosing stack, for the strict-barrier diagnostic's
	// sequential-spelling note) moved to core/go/region_diag.go as
	// BarrierReceiverWord, where the routed dispatch raises the same
	// diagnostic from its window. The site did not change; the file did.
	// 27 -> 29 (2026-09-23, the trailing value's re-step, NUR184): two
	// reads of the argument rule at the paren collapse —
	// trailingFnCollectsPastClose skips a signature with no position to
	// collect into (`sig.TotalArgs() == 0`) before asking whether the
	// token after the close matches its first forward position, and
	// parenFeedsPendingForward asks whether a parked Forward is still
	// collecting (`fwd.CollectedArgs < fwd.Sig.TotalArgs()`, the same test
	// hasPendingForwardCollecting makes). Both decide where a value's
	// arguments COME FROM, never what a fn may do by its count.
	// 29 -> 27 (2026-09-26, NUR078 closed): the retired clause-2 sites took
	// their two reads with them — sigWantsFunctionAt's bounds check on the
	// slot it asked about (`pos >= sig.TotalArgs()`) and
	// hasPendingForwardExpectingFunction's still-collecting test
	// (`nextIdx < fwd.Sig.TotalArgs()`). No site was added: a bare fn name
	// now calls at every slot, so nothing asks which slot is open.
	// 27 -> 28 (2026-09-26, the merge of main's #509): TryRecoverUserFn
	// refuses a recovered window shorter than the sole sig (`len(window) <
	// sig.TotalArgs()`) — the matcher's own arity rule, mirrored so the
	// guarded CALL_USER never binds a partial window the interpreter's
	// signature_error refuses; it decides whether the arguments are THERE,
	// not what the fn does by their count (main's 29 -> 30).
	// 28 -> 30 (2026-09-26, the merge of main's #510): main's two sites
	// (its 30 -> 32, the last real programs, the fn-value recovery) —
	// narrowOverloadShadowed's window-arity candidate filter
	// (`s.TotalArgs() != len(window)`), which proves which overload the
	// interpreter's first match takes over a fixed operand window — the
	// matcher's own rule — and fnValueNoMatchRecovers' empty-table guard
	// (`len(fn.Signatures) == 0`, no overload to recover into). No function
	// behaves differently by its count.
	// 30 -> 32 (2026-09-26, NUR241 closed as a sound decline):
	// noteWordLedArrival skips a slot past the deferred signature's own
	// arity (`slot >= fwd.Sig.TotalArgs()`) — whether the window HAS that
	// slot — and narrowerWindowFits skips a 0-arg signature
	// (`TotalArgs() == 0`), which takes no window and so cannot be the
	// narrower one that fits the stack beneath the word. Both ask which
	// window the matcher's own rule collects, never what a fn does by its
	// count. 32 -> 33 (NUR329, 2026-09-29): forwardReach clamps a
	// signature's barrier to its argument count (`b > s.TotalArgs()`) —
	// the forward/stack split the argument rule makes, read to know how
	// many written operands a forward phase may take.
	// 26 -> 23 (2026-10-16, the compiler lane's removal,
	// design/COMPILER-LANE-REMOVAL.0.md): the three reads whose only
	// callers the lane took with it — trailingFnCollectsPastClose's
	// 0-position skip and parenFeedsPendingForward's still-collecting test
	// (the NUR184 pair) and forwardReach's barrier clamp (the NUR329
	// site) — are deleted with their functions. No site changed meaning;
	// the ratchet tightens.
	"core/go/engine.go":      23,
	"core/go/region_diag.go": 1,
	// BarrierBars (NUR362) asks whether an overload's barrier stops its
	// forward collection short of its own argument count (`s.BarrierPos <
	// s.TotalArgs()`) — the forward/stack split the argument rule makes.
	// 2 -> 1, the file renamed from forward_fit.go (2026-11-27, the
	// compiler residue pass): ForwardValueFits' slot bounds check is
	// deleted with the forward-fit test only the compiled call ran.
	"core/go/barrier_bars.go": 1,
	// 5 -> 8 (NUR305): laterCandidateCollectsPast compared FORWARD-WINDOW
	// counts (a later candidate's limit and scan against the selected fill)
	// — the argument rule over two candidates, not behaviour by arity.
	// 8 -> 5 (2026-10-16, the compiler lane's removal): that comparison
	// served the recording pass's gradual-stack poly plan and is deleted
	// with it; the five that remain are PlanMatch's own per-candidate
	// reads.
	"core/go/collect_plan.go": 5,
	// The dispatch-plan cache (2026-10-17): tagDeterminedSig walks a
	// signature's positions (`idx < s.TotalArgs()`) to ask whether each
	// slot's match is decided by the operand's tag — TagDeterminedSigs'
	// question, below, for one signature. It decides whether PlanMatch's
	// answer may be remembered, never which overload is admitted: a word
	// that cannot plan from memory takes the same full match.
	"core/go/dispatch_plan.go": 1,
	// 12 -> 13 on 2026-09-27 (the poly inline cache): TagDeterminedSigs
	// considers only the n-argument overloads (`s.TotalArgs() != n`) — the
	// ones MatchSignature's own ArgCount filter considers for an n-operand
	// window — to prove the first match is decided by the operands' tags.
	// The argument rule, not behaviour by arity: a cache miss takes the
	// same full match every arity takes.
	"core/go/signature.go":   13,
	"core/go/match.go":       1,
	"core/go/fnsig.go":       3,
	"core/go/word_extend.go": 6,
	// 4 -> 2 (2026-09-25, NUR099 closed): PredicateInputType lost the
	// parameter-COUNT route (`!info.Predicate && len(sig.Params) != 1`) —
	// ADR-016's arity-keyed exception, a fn body read as a membership test
	// because it took one parameter — and its first-signature guard now
	// reads the declared predicate's params once. Only `fnpred` declares a
	// predicate; what remains guards the declared signature's first slot.
	"core/go/core_helpers.go": 2,
	"core/go/core_ref.go":     3,
	// 3 -> 2 (2026-09-25, NUR099 closed): isPredicateFnValue — "looks like
	// a predicate because it takes one parameter", the deprecated route —
	// is deleted; IsDeclaredPredicateFn reads the `fnpred` mark instead.
	"core/go/unify.go":   2,
	"core/go/deadsig.go": 1,
	"core/go/canon.go":   1,
	"core/go/value.go":   1,
	// NoteFnShape rejects a NEGATIVE claim (`FnShape.Arity < 0`) — a shape a
	// producing word could not build (`partial` over a 0-param fn raises) —
	// a validity guard on the claim itself, not a decision keyed on a
	// function's parameter count (the thirty-fifth increment).
	"core/go/check_state.go":  1,
	"core/go/boru_error.go":   2,
	"core/go/macro_expand.go": 1,

	// ── The checker's mirrors of that same matching.
	// 13 -> 15 on 2026-09-26 (the last real programs):
	// reachableUnknownReturnSibling's same-arity candidate filter
	// (`s.TotalArgs() != len(args)`) and its single-overload early out
	// (`len(fn.Signatures) < 2`) — dynamicReachableReturns' own
	// reachability rule, read to know whether a dynamic operand reaches an
	// overload whose return the union cannot name. Matching, not
	// arity-keyed behaviour.
	// 15 -> 16 (2026-09-28, the stranded `if` — formerly NUR332):
	// declaredReturnCarriers never calls a ReturnsFn with fewer operands
	// than its signature declares (`len(args) < sig.TotalArgs()`) — the
	// recovery's best-fit overload over a SHORT window answers its declared
	// Returns instead. A bounds check against the signature the argument
	// rule matched, never behaviour keyed on a function's count.
	// 16 -> 12 (2026-11-27, the compiler residue pass): the four reads in
	// FnPredicateOverloadHazard and DynamicReachableOverloadCount — each
	// a same-arity candidate filter and a single-overload early out — are
	// deleted with those functions, which only the compiler lane called.
	// No site changed meaning; the ratchet tightens.
	"check/go/carrier.go": 12,
	// 1 -> 2 (2026-09-24, the written argument's fit, NUR194):
	// shapedFnReadWindow guards `i-1 < len(shape.Params)` — a BOUNDS check
	// on the claim's parameter-type slice, which may be shorter than the
	// arity (nil where only the arity is known) — before asking whether a
	// written token fits that parameter. It reads where the types END,
	// never what a function of a given arity may do: every arity takes the
	// same path, and the matching itself is SigTypeMatches, the argument
	// rule's own arm.
	// 2 -> 3 (2026-09-25, NUR096 closed): tryFnShapeTypedWindow stands
	// aside for an ARITY-0 shape (`shape.Arity == 0`). The model it guards
	// consumes a shape's window by the argument rule; a 0-parameter shape
	// has no window, and whether a stored 0-arg fn FIRES is the runtime's
	// anonymous-0-arg park (ADR-016's one kept gate, decided by the stored
	// fn, not the shape) — so the pass leaves the carrier as it was rather
	// than guess. It decides nothing by count: it declines to model.
	"check/go/method_shape.go": 3,
	// 1 -> 2 (2026-09-25, the strict-Any dyn-body recovery):
	// widestSatisfiableOverload compares `n > best.TotalArgs()` to pick,
	// among a word's overloads whose FULL operand window exists at the
	// call site, the one of greatest arity — the matching rule's own
	// choice (the interpreter's first match consumes the widest window it
	// can: fold's seeded form over its seedless one), never a decision
	// about what a function of a given arity may do; the run-time poly
	// re-match over that window then matches by type exactly as
	// CALL_NATIVE_POLY does.
	// 2 -> 1 (2026-10-16, the compiler lane's removal):
	// widestSatisfiableOverload was reached only from the armed-recorder
	// branch of that recovery and is deleted with it.
	"check/go/check_recovery.go": 1,

	// ── NUR100 §1, CLOSED 2026-09-26. 3 -> 2: RunPredicate no longer decides
	//    whether a function may act as a predicate by counting its
	//    parameters ("predicate must take exactly one argument"). Membership
	//    is a one-value APPLICATION — the candidate is matched against the
	//    predicate's signatures by MatchFnSig, the one matcher every call
	//    takes, and a candidate no signature takes is not a member. What
	//    remains is the argument rule's own: Register's MaxArgs bound and the
	//    0-arg courtesy dispatch of a call that collected nothing.
	"core/go/registry.go": 2,

	// ── Generics: instantiation matches a declaration's shape.
	// tryFoldScalarConst (check) folds a pure value-level word over concrete
	// operands only when the operand count equals the matched signature's
	// declared arity — the argument rule, applied before the fold.
	"check/go/scalar_fold.go":         2,
	"core/go/generics_unify.go":       1,
	"core/go/generics_instantiate.go": 1,
	"core/go/guard_predicate.go":      1,

	// ── Native words and modules reading a user fn's declared shape to
	//    present it (help text, macro expansion, behaviour install, codecs).
	"pure/go/behave.go": 8,
	// SigReturnNames' inference names a builtin signature's return types
	// for help and inspect from its declared shape (two operands of an
	// arithmetic word, one of a unary math word) — presentation, never
	// behaviour. It moved here from native_help.go with inspect.
	"pure/go/sigreturns.go": 1,
	// The help library moved here from lang/go/native/help; no site
	// changed meaning.
	"pure/go/help/help.go": 8,
	// 5 -> 4 (2026-09-25): the runtime `parse <fn>` dispatch's overload-list
	// presence test now reads the value's own signature list through a
	// local (`len(own) == 0`, the list a fn-shaped value resolves to) — the
	// same OVERLOAD-LIST presence test as before, which the walker no
	// longer sees as a selector; no site changed meaning.
	// 4 -> 5 (2026-09-26, the merge of main's #510; main's 5 -> 6, the
	// sweep's last cells): recordMacroFnDispatch picks the emit / mini
	// fn-dispatch native's signature whose arg count is the macro call's
	// SURFACE operand count — overload selection by the declared
	// signature, the argument rule, never behaviour by arity. It moved here
	// from lang/go/native/native_macro.go with the macro words; no site
	// changed meaning.
	"pure/go/macro.go": 4,
	// 3 -> 2: the return-type inference's site moved to pure/go/sigreturns.go
	// with inspect, unchanged; no site changed meaning. The file moved here
	// from lang/go/native/native_help.go with help and describe (praxis,
	// slice 13); no site changed meaning.
	"praxis/go/describe/help.go": 2,
	// The codec's site moved here from lang/go/modules/net_codec.go with
	// boru:net (praxis, slice 10); no site changed meaning.
	"praxis/go/modules/net/codec.go": 1,
	// A StackForm replays a RECORDED call: its Arity is how many operands
	// the recorder saw the call take, the argument rule as it ran, never a
	// function's parameter count. walk.go's structural equality compares
	// it for a named Call and (1 -> 2, 2026-09-25, NUR077) for the new
	// Apply of a fn value; eval.go's Replayable declines an Apply over
	// more than two recorded operands, which no stack shuffle (swap, rot)
	// can lift the applied value above — how the replay DELIVERS the
	// arguments, not what a fn may do by its count. Both moved here from
	// lang/go/stackform with the package (praxis, slice 2); no site changed
	// meaning.
	"praxis/go/stackform/walk.go": 2,
	"praxis/go/stackform/eval.go": 1,
	// 1 -> 2 (2026-09-27, NUR222's shuffle-only `do` body): shuffleOnlyBody
	// admits a stack-shuffle word only while its registered native carries
	// exactly its one signature (`len(fd.Signatures) != 1`) — a user overload
	// appended to `drop` may raise. An OVERLOAD-LIST presence test on a
	// native basic itself registers, never a decision about a user fn's
	// shape; the shuffle's stack effect is the word's own table.
	// 2 -> 3 (2026-09-28, the user `drop` in a `do` body): shuffleDispatchSafe
	// admits a user overload that only CONSUMES its arguments with the
	// shuffle's own stack effect — its param count must equal the effect's
	// input count (`len(s.Params) != eff[0]`). Matching the word's stack
	// effect against the parameters it binds, the argument rule's own
	// question, not a choice of behaviour by arity.
	"basic/go/native_control.go":    2,
	"basic/go/native_definition.go": 1,

	"test/specfix/control.go": 1,
}

// selectorCount reports whether e is `<something>.Params`-shaped — a selector,
// never a bare identifier. See the header for why the distinction carries the
// whole design.
func selectorCount(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.SelectorExpr:
		return countSel[x.Sel.Name]
	case *ast.CallExpr:
		if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
			return countSel[sel.Sel.Name]
		}
	case *ast.IndexExpr:
		return selectorCount(x.X)
	}
	return false
}

func isArityExpr(e ast.Expr) bool {
	if c, ok := e.(*ast.CallExpr); ok {
		if id, isIdent := c.Fun.(*ast.Ident); isIdent && id.Name == "len" && len(c.Args) == 1 {
			return selectorCount(c.Args[0])
		}
		if sel, isSel := c.Fun.(*ast.SelectorExpr); isSel {
			return arityNames[sel.Sel.Name]
		}
	}
	if s, ok := e.(*ast.SelectorExpr); ok {
		return arityNames[s.Sel.Name]
	}
	return false
}

func TestArityKeyedSitesArePinned(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	found := map[string]int{}

	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			// Agent scratch directories can contain whole other checkouts.
			// Match the refusal census: audit this tree, not nested worktrees.
			case ".git", ".claude", ".codex", "node_modules", "vendor", "coverage":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		file, parseErr := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if parseErr != nil {
			// A file the Go toolchain itself would reject is someone else's
			// failure; the gate only counts what compiles.
			return nil
		}
		ast.Inspect(file, func(n ast.Node) bool {
			be, ok := n.(*ast.BinaryExpr)
			if !ok {
				return true
			}
			switch be.Op {
			case token.EQL, token.NEQ, token.LSS, token.GTR, token.LEQ, token.GEQ:
			default:
				return true
			}
			if isArityExpr(be.X) || isArityExpr(be.Y) {
				found[rel]++
			}
			return true
		})
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walking repo: %v", walkErr)
	}

	for _, rel := range sortedKeys(found) {
		n := found[rel]
		pinned, ok := pinnedAritySites[rel]
		if !ok {
			t.Errorf("arity comparison in UNPINNED file %s (%d site(s)): ADR-016 forbids deciding "+
				"behaviour by a function's parameter count. If this site MATCHES a signature it "+
				"implements the argument rule and belongs in the table with that note; if it "+
				"decides whether a function may act as a predicate, whether a body may compile, "+
				"or which overload is admitted, it is the exception the ADR forbids — key on the "+
				"role or declaration you actually mean", rel, n)
			continue
		}
		if n != pinned {
			t.Errorf("%s has %d arity comparison(s), pinned %d: say which kind the change is "+
				"(matching the argument rule, or deciding behaviour BY arity — ADR-016 / NUR100) "+
				"before moving the number", rel, n, pinned)
		}
	}
	for rel, pinned := range pinnedAritySites {
		if _, ok := found[rel]; !ok && pinned != 0 {
			t.Errorf("pinned site %s (%d) no longer compares an arity — if the special case was "+
				"retired, tighten the table (that is the ratchet working)", rel, pinned)
		}
	}
}

func sortedKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
