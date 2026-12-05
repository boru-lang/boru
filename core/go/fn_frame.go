package core

import "fmt"

// This file is the single home of the fn-frame tape protocol: the
// marked open paren that starts a spliced fn-body frame, the canonical
// cleanup tail that ends it, and the Go-side expression of what the
// tail's markers do. Every site that splices a frame onto the tape
// (buildFnBodyHandler, compileFnDef via buildFnBodyHandler, and
// execFnDefSig's no-captured-registry branch) builds its frame from
// these pieces, so the on-tape frame shape cannot diverge between
// dispatch paths. See design/legacy/TCO-STAGED.10.ignore Stage 1.
//
// A frame on the tape is:
//
//	(ₘ  unnamed-args…  body…  __DC  [__RC]  )
//
// where (ₘ is a FrameOpenInfo-marked open paren, __DC is the frame's
// DefCleanup marker and __RC is the ReturnCheck when returns are
// declared. Stepping __DC closes the frame in one Go-side pass
// (stepDefCleanup): the in-frame residual evaluates, body-local defs
// truncate to the entry snapshot, the per-call Args list and FnBaseline
// pop, and the captures+params (DefCleanupInfo.Names) uninstall in
// reverse install order. Until 2026-10-08 the pop was a `__pa` word and
// each uninstall an `undef name` pair stepped as tokens — a full word
// dispatch per name per call, the largest per-call cost left on every
// kind of fn call once the frame's snapshots were gone; the marker does
// the same work as structure, and a frame with k named params is k·2+1
// tokens shorter.

// FnFrameMeta identifies one compiled fn overload across the frames it
// splices. The SAME pointer is attached to the compiled Signature
// (Signature.FnFrame) and stamped on the open paren of every frame
// that signature splices, so "is this dispatch a self-recursive call
// of the enclosing frame's fn?" is a pointer comparison — no name
// lookup, no structural sig equality.
type FnFrameMeta struct {
	// Name is the fn's registered name; "<fn>" for frames spliced from
	// an unregistered Function value (execFnDefSig's splice branch).
	Name string
	// HasGen marks a generic fn (the handler installs inferred
	// type-parameter bindings per call). The eager-teardown gate
	// declines generic frames until the bind/teardown/Retire
	// interaction is separately proven (design/legacy/TCO-STAGED.10.ignore
	// Stage 4).
	HasGen bool
	// InstallNames are the binding names this overload's handler
	// installs at every call: capture names plus named params — the
	// same list the synthesized undef tail tears down. The
	// eager-teardown gate requires the CALLER frame's removed names to
	// be a subset of the CALLEE's InstallNames: bindings are then
	// rebound before the callee body runs, so a dynamic read anywhere
	// in the callee chain sees exactly what it would have seen under
	// nesting (where the callee's bindings shadow the caller's).
	// Without this, tearing down a frame whose body-locals or params
	// the callee reads dynamically — the recursive-local-fn idiom
	// (`def go fn […] go 3`), a loop-carried base-branch read —
	// breaks with undefined_word.
	InstallNames []string
}

// fnInstallNames computes the binding names a fn-body handler installs
// per call — captures first, then named params, mirroring
// buildFnBodyHandler's install order — for FnFrameMeta.InstallNames.
func fnInstallNames(s FnSig, captured []CapturedBinding) []string {
	names := make([]string, 0, len(captured)+len(s.Params))
	for _, cb := range captured {
		names = append(names, cb.Name)
	}
	for _, p := range s.Params {
		if p.Name != "" {
			names = append(names, p.Name)
		}
	}
	return names
}

// fnValueFrameMeta marks frames spliced by execFnDefSig for a Function
// value dispatched straight off the tape. No registered Signature
// carries this meta, so such frames anchor probe scans but never
// satisfy a sig-identity gate.
// FnValueFrameName is the name a nameless fn value's frame carries: its
// diagnostics (a return-contract error) say `<fn>`.
const FnValueFrameName = "<fn>"

var fnValueFrameMeta = &FnFrameMeta{Name: FnValueFrameName}

// FrameOpenInfo is the payload on a fn frame's open paren. The token
// remains an ordinary OpenParen for every structural purpose (IsOpenParen
// is Parent-based, rendering is "(", collapse removes it like any paren);
// the payload adds provenance — which fn overload opened this frame —
// and the frame's resolved-argument span.
type FrameOpenInfo struct {
	Meta *FnFrameMeta
	// ArgSpan is the number of unnamed-argument values spliced at the
	// frame head, immediately after this paren. They were RESOLVED at
	// the call site (forward collection / auto-eval), so the step loop
	// skips the pointer past them — they enter the frame as stack data,
	// exactly like a named binding, and are never re-stepped. Without
	// the skip, an argument with active step semantics (a Function
	// value, an __SP marker) fires on PLACEMENT, making its behaviour
	// depend on which siblings happen to sit beside it — the
	// named/unnamed asymmetry of design/legacy/ARG-SEMANTICS-UNIFICATION.0.ignore.
	ArgSpan int
}

// NewFrameOpen creates the open paren of a spliced fn-body frame,
// carrying the splicing overload's identity.
func NewFrameOpen(meta *FnFrameMeta) Value {
	return NewValueRaw(TOpenParen, FrameOpenInfo{Meta: meta})
}

// NewFrameOpenSpan is NewFrameOpen with the frame's resolved-argument
// span: the count of unnamed args the builder splices directly after
// the paren, which the step loop skips (see FrameOpenInfo.ArgSpan).
func NewFrameOpenSpan(meta *FnFrameMeta, argSpan int) Value {
	return NewValueRaw(TOpenParen, FrameOpenInfo{Meta: meta, ArgSpan: argSpan})
}

// IsFrameOpen reports whether v is a fn frame's open paren (as opposed
// to a plain grouping paren).
func IsFrameOpen(v *Value) bool {
	if !IsOpenParen(v) {
		return false
	}
	_, ok := v.Data().(FrameOpenInfo)
	return ok
}

// AsFrameOpen returns the FrameOpenInfo carried by a frame-open paren.
func AsFrameOpen(v *Value) (FrameOpenInfo, error) {
	info, ok := v.Data().(FrameOpenInfo)
	if !ok {
		return FrameOpenInfo{}, fmt.Errorf("AsFrameOpen: not a frame-open paren (got %T)", v.Data())
	}
	return info, nil
}

// FrameTailSpec describes one frame's synthesized cleanup tail.
type FrameTailSpec struct {
	// Registry receives the DefCleanup truncation and the frame's pops.
	Registry *Registry
	// Snapshot is the def-depth snapshot taken AFTER captures+params
	// were installed (so DefCleanup tears down only body-local defs —
	// and the generic type-param bindings installed after it, see
	// buildFnBodyHandler). Nil when SkipCleanup is set.
	Snapshot map[string]int
	// SkipCleanup marks a body that provably installs no body-local defs:
	// the DefCleanup marker is still emitted (frame shape unchanged) but
	// carries SkipCleanup so stepDefCleanup and TCO short-circuit without a
	// Snapshot map. See buildFnBodyHandler's bodyNeedsFrameState.
	SkipCleanup bool
	// Names are the installed captures+params in install order; the
	// marker uninstalls them in reverse.
	Names []string
	// Returns / UnnamedCount / FuncName / Pos populate the ReturnCheck;
	// no ReturnCheck is emitted when Returns is empty. A zero Pos means
	// "stamp later": execMatch stamps handler-produced ReturnChecks
	// with the call-site position (stampResultCells keys on Pos.Row == 0).
	Returns []*Type
	// ReturnPatterns mirrors Returns positionally: the structural
	// constraint for a declared return whose *Type degraded to Any.
	ReturnPatterns []*Value
	UnnamedCount   int
	FuncName       string
	Pos            SrcPos
	// Decl is the return contract's declaration site (FnSig.Decl),
	// forwarded onto the ReturnCheck for two-span return errors.
	Decl DeclSite
	// EvalResidual marks a COMPUTING body (BodyEvalsResidual) — the
	// DefCleanup marker evaluates the frame's residual pending
	// containers in-frame before the truncation (see
	// DefCleanupInfo.EvalResidual).
	EvalResidual bool
}

// BodyEvalsResidual reports whether a fn body's residual pending
// containers evaluate IN-frame at the DefCleanup marker: any
// multi-token body, and a single paren-expression token — a
// COMPUTATION whose grouping must not change where residual names
// resolve (`[(def z 0 {a: c1})]` binds the param exactly like
// `[def z 0 {a: c1}]`). A single bare literal stays consumer-evaluated:
// that is the pinned no-closures node-binding transparency
// (def-node-binding.tsv §3). Every frame-tail builder and the
// compile-side residual-recording admission route through this ONE
// predicate so the engines cannot disagree about the timing.
func BodyEvalsResidual(body []Value) bool {
	return len(body) > 1 || (len(body) == 1 && IsParenExpr(&body[0]))
}

// ResidualEvalsInFrame is THE residual rule (NUR153, ruled 2026-09-18):
// a fn body's residual pending containers evaluate in the live frame —
// against the bound params and captures — unless the fn is an anonymous
// `=>` lambda whose body is a single bare container literal, which
// DEFERS: the container leaves the frame unevaluated and resolves where
// its consumer evaluates it (module scope; the pinned no-closures
// transparency of def-node-binding.tsv §3). One value means one thing
// wherever it goes (design/FUNCTION-VALUE-SCOPE.0.md §11), so every
// seam that applies a fn value asks this — the spliced frame tail
// (AppendFrameTail's EvalResidual), the CallBoru sub-run, and the
// compiler's residual-recording admission — and none of them may spell
// the rule for itself.
func ResidualEvalsInFrame(anonymous bool, body []Value) bool {
	return !anonymous || BodyEvalsResidual(body)
}

// AppendFrameTail appends the canonical frame cleanup tail to tokens:
// the frame's DefCleanup marker (carrying the snapshot, the Args/baseline
// pop and the captures+params to uninstall) and the ReturnCheck when
// returns are declared. The frame's close paren is NOT appended —
// callers own the (ₘ … ) pair.
func AppendFrameTail(tokens []Value, spec FrameTailSpec) []Value {
	tokens = append(tokens, NewDefCleanup(DefCleanupInfo{
		Snapshot:     spec.Snapshot,
		Registry:     spec.Registry,
		SkipCleanup:  spec.SkipCleanup,
		EvalResidual: spec.EvalResidual,
		PopFrame:     true,
		Names:        spec.Names,
	}))
	if len(spec.Returns) > 0 {
		tokens = append(tokens, NewReturnCheck(ReturnCheckInfo{
			FuncName:       spec.FuncName,
			Returns:        spec.Returns,
			ReturnPatterns: spec.ReturnPatterns,
			UnnamedCount:   spec.UnnamedCount,
			Pos:            spec.Pos,
			Decl:           spec.Decl,
		}))
	}
	return tokens
}

// spentFrameMarker is what a frame's DefCleanup marker becomes once it
// has closed its frame (stepDefCleanup): a truncation-only marker with
// nothing left to do, so the close-paren sweep and any replay over the
// region step it as a no-op. One shared Value — the cell is overwritten
// by copy, and nothing keys on a marker's identity (the probe declines
// it on PopFrame, the unwind and the sweep step it to nothing).
var spentFrameMarker = NewDefCleanup(DefCleanupInfo{SkipCleanup: true})

// PopFrameArgs pops the per-call Args list and, in lockstep, the
// enclosing-fn baseline pushed at fn entry (closure-capture detection on
// subsequent fn constructions reads the baseline, so the two must move
// together — see core/go/CLAUDE.md "Per-Call Stacks"). The frame marker
// (stepDefCleanup) and CallBoru's inline cleanup call it; the `__pa`
// word's handler delegates here too.
func PopFrameArgs(r *Registry) error {
	if _, err := r.Args.Pop(); err != nil {
		return err
	}
	r.PopFnBaseline()
	return nil
}

// unwindLiveFrames executes the cleanup tails of fn frames that are OPEN
// inside the tape region [from, to) — their frame-open paren already
// stepped (below the pointer) but their synthesized tail not yet reached —
// before a flow-control rewrite (break/continue) discards the region.
// Without this, a break/continue escaping a spliced fn body discards the
// frame's `__DC` marker unexecuted, LEAKING the per-call Args list,
// FnBaseline, and param/capture bindings: the enclosing loop's next
// iteration then reads the dead callee's `args` and bindings (found via
// the module-fnvalue-boundary continue row — the callee's leaked args
// list shadowed the caller's for the rest of the loop).
//
// Frames unwind innermost-first so the per-call stacks pop in the same
// LIFO order normal tail execution produces.
//
// One pass over the region finds them. It pairs every paren with its close
// on a stack, and notes each cleanup marker that is a DIRECT child of a
// frame: the frame is the innermost paren open where the marker stands. A
// frame is live iff it opened below the pointer and closes at or after it
// — the tail between them has not executed — or does not close inside the
// region at all. The pass is linear in the region. A scan from each frame's
// open to its close, and another to replay its tail, went through every
// frame inside it, so n frames nested on one tape cost n²: a function whose
// body is a usurped call completing at its frame's end nests one a call
// (stepCloseParen), and the nesting count's refusal of the 262,144th left
// that many open, which unwound for hours.
func (e *Engine) unwindLiveFrames(from, to int) {
	if to > e.Tape.Len() {
		to = e.Tape.Len()
	}
	type paren struct {
		frame   bool  // a frame's open, below the pointer
		markers []int // the frame's own cleanup markers, in tape order
	}
	var open []paren // the parens open where the pass stands, innermost last
	var live []paren // innermost first
	for j := from; j < to; j++ {
		v := e.Tape.Ref(j)
		switch {
		case IsOpenParen(v):
			open = append(open, paren{frame: j < e.Pointer && IsFrameOpen(v)})
		case IsCloseParen(v):
			if len(open) == 0 {
				continue // the close of a paren opened before the region
			}
			p := open[len(open)-1]
			open = open[:len(open)-1]
			if p.frame && j >= e.Pointer {
				live = append(live, p)
			}
		case len(open) > 0 && IsDefCleanup(v):
			if p := &open[len(open)-1]; p.frame {
				p.markers = append(p.markers, j)
			}
		}
	}
	// The live frames that closed all hold the pointer, so they nest, and
	// closed innermost first. A frame the region never closes opened before
	// every one of them — a close pairs with the innermost paren open — and
	// the deepest of those is the last left on the stack.
	for k := len(open) - 1; k >= 0; k-- {
		if open[k].frame {
			live = append(live, open[k])
		}
	}
	for _, p := range live {
		e.unwindFrameTail(p.markers)
	}
}

// unwindFrameTail replays the cleanup markers of one live frame —
// body-local def truncation, the Args + FnBaseline pop, the capture/param
// teardown — exactly as stepping them would. The markers are the frame's
// DIRECT children (unwindLiveFrames): a nested live frame's marker is
// unwound by its own entry, innermost-first. The __DC anchor is
// unambiguous: DefCleanupInfo is a machine-generated payload no user
// source can produce, so user-written tokens in the (skipped) body region
// — an `undef name` among them — are never executed. A marker the main
// loop already stepped is SPENT in place (stepDefCleanup) and replays as a
// no-op, so a frame abandoned between its marker and its close paren pops
// nothing twice. The ReturnCheck, if any, is deliberately NOT executed —
// an aborted body has no returns to check. A replay writes nothing to the
// tape, so each marker is where the pass found it.
func (e *Engine) unwindFrameTail(markers []int) {
	for _, m := range markers {
		// Registry-balance replay of a DISCARDED frame: the region's
		// values (any pending residual included) are dropped by the
		// flow resolver, so the in-frame residual eval is skipped —
		// markerIdx -1 disables the scan and no error is possible.
		_ = e.stepDefCleanup(e.Tape.At(m), -1)
	}
}
