package pure

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// valofNatives registers the words over function values (the set
// pure/valof):
//
//   - `valof name` — resolves a name to its bound VALUE, disabling any
//     call the name would otherwise induce; the companion of the `/v`
//     word suffix, which the parser and the kernel's stepWord handle. It
//     is total over every binding kind: for a fn binding it suppresses
//     the call, and for any other binding it is the identity. That
//     totality is the point — it is the one spelling that reads a slot
//     whose kind is not known statically (NUR085).
//   - `apply fn` — invokes a captured function value against the
//     preceding stack args; `receiver lens apply` reads through a Reach.
//     The opposite-direction complement of `valof`: valof converts a
//     call site into a value, apply converts a value back into a call
//     site.
//   - `rebind lens receiver` — a new Reach with the receiver bound.
//   - `usurp`, `stack-args`, `force-arity` and `forward-args` — the
//     function-form companions of the `/u`, `/s`, `/N` and `/f`
//     modifiers: each wraps a function value, or the function a name is
//     bound to, in a new Function that dispatches as its modifier says.
//
// The name-resolution algorithm lives in core.ResolveRef, so that
// stepWord's `/v` short-circuit and this `valof` handler share one
// definition.
var valofNatives = []core.NativeFunc{
	{
		Name: "valof",

		Signatures: []core.Signature{{
			// /q on the name slot lets the parser capture the upcoming
			// Word as an Atom rather than executing it. `valof add` then
			// arrives here with args[0] = Atom(add).
			Args:      []*core.Type{core.TAtom},
			QuoteArgs: map[int]bool{0: true},
			Impl:      core.Go(valofHandler, core.RunInCheck(), core.Park()),
			Returns:   []*core.Type{core.TAny},
			// ParkResult: leave the resolved Function value as inert data at
			// the call site instead of re-stepping it — so `valof f` behaves
			// exactly like `f/v`, never auto-invoking (not even a 0-arg fn).
			// The value still dispatches when re-stepped elsewhere (from a
			// map, a paren), matching `(f/v)` / `ops.f a b`.
			BarrierPos: -1,
		}},
	},
	{
		Name: "apply",
		// Stack-only — across BOTH overloads, with no per-overload
		// exception (NUR098's fix, 2026-08-24): `args... fn apply` reads
		// as "take the function off the stack and apply it to the
		// preceding values," and the lens form is `receiver lens apply`.
		// Forward collection would force callers to put fn-args after
		// the fn, which fights boru's left-to-right stack flow.

		Signatures: []core.Signature{
			{
				Args: []*core.Type{core.TFunction},
				Impl: core.Go(applyHandler),
				// Check mode: return the applied fn VALUE concrete (identity,
				// not widened to Any) so the check engine re-steps it exactly as
				// runtime — the fn then dispatches against its preceding stack
				// args and records as an ordinary CALL_USER, letting the bytecode
				// compiler lower `…args fn apply`. Runtime is unchanged
				// (applyHandler still re-steps the fn).
				ReturnsFn: applyReturns,
				Returns:   []*core.Type{core.TAny}, BarrierPos: 0,
			},
			// Apply a Reach (a lens) to a receiver: `person $.name apply`
			// rebinds the reach's receiver to `person` and evaluates it —
			// the lens "get". Stack-only like the Function overload
			// (NUR098's fix): the lens on top, its receiver beneath.
			{
				Args:    []*core.Type{core.TReach, core.TAny},
				Impl:    core.Go(applyReachHandler),
				Returns: []*core.Type{core.TAny}, BarrierPos: 0,
			},
		},
	},
	{
		Name: "rebind",
		// Compose, don't evaluate: `rebind $.name person` returns a NEW
		// Reach with `person` as the receiver (inert data — a bound lens).
		// Apply it / read it later with `apply` or `getpath`. For an
		// already-bound reach it swaps the receiver. Forward-eligible.
		Signatures: []core.Signature{{
			Args:    []*core.Type{core.TReach, core.TAny},
			Impl:    core.Go(rebindHandler),
			Returns: []*core.Type{core.TReach}, BarrierPos: -1,
		}},
	},
	{
		Name: "usurp",
		// Forward-eligible: `usurp fn` reads as "wrap this fn". Returns a
		// Function value, so it dispatches immediately when args follow
		// (`usurp (valof f) a b`) and stays inert under quote.
		//
		// Two overloads, mirroring how `valof` and `/u` accept a name:
		//   - [Function]      `usurp (valof f)` / `usurp (f/v)` — a value.
		//   - [Atom] (/q)     `usurp f` — capture the word as a name and
		//                     resolve it to its bound function (the
		//                     function-form companion of the `/u` suffix).
		// When the next token is a Word, matchSignature prefers the /q
		// Atom sig; a parenthesised Function value takes the [Function] sig.
		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TFunction},
				Impl:       core.Go(usurpHandler, core.RunInCheck()),
				Returns:    []*core.Type{core.TFunction},
				BarrierPos: -1,
			},
			{
				Args:       []*core.Type{core.TAtom},
				QuoteArgs:  map[int]bool{0: true},
				Impl:       core.Go(usurpAtomHandler, core.RunInCheck()),
				Returns:    []*core.Type{core.TFunction},
				BarrierPos: -1,
			},
		},
	},
	{
		Name: "stack-args",
		// The function-form companion of the `/s` modifier: wrap a function
		// so it dispatches in STACK form. Like `usurp`, returns a new
		// Function and accepts a value ([Function]) or a name ([Atom] /q).
		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TFunction},
				Impl:       core.Go(stackArgsHandler, core.RunInCheck()),
				Returns:    []*core.Type{core.TFunction},
				BarrierPos: -1,
			},
			{
				Args:       []*core.Type{core.TAtom},
				QuoteArgs:  map[int]bool{0: true},
				Impl:       core.Go(stackArgsAtomHandler, core.RunInCheck()),
				Returns:    []*core.Type{core.TFunction},
				BarrierPos: -1,
			},
		},
	},
	{
		Name: "force-arity",
		// The function-form companion of the `/N` modifier: wrap a function
		// so it dispatches with exactly N args. `force-arity N fn` returns a
		// new Function. Like usurp, accepts a function value or a name:
		//   - [Integer, Function]  `force-arity 2 (f/v)`
		//   - [Integer, Atom] (/q) `force-arity 2 f`
		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TInteger, core.TFunction},
				Impl:       core.Go(forceArityHandler, core.RunInCheck()),
				Returns:    []*core.Type{core.TFunction},
				BarrierPos: -1,
			},
			{
				Args:       []*core.Type{core.TInteger, core.TAtom},
				QuoteArgs:  map[int]bool{1: true},
				Impl:       core.Go(forceArityAtomHandler, core.RunInCheck()),
				Returns:    []*core.Type{core.TFunction},
				BarrierPos: -1,
			},
		},
	},
	{
		Name: "forward-args",
		// The function-form companion of the `/f` modifier: wrap a function
		// so it dispatches in FORWARD form.
		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TFunction},
				Impl:       core.Go(forwardArgsHandler, core.RunInCheck()),
				Returns:    []*core.Type{core.TFunction},
				BarrierPos: -1,
			},
			{
				Args:       []*core.Type{core.TAtom},
				QuoteArgs:  map[int]bool{0: true},
				Impl:       core.Go(forwardArgsAtomHandler, core.RunInCheck()),
				Returns:    []*core.Type{core.TFunction},
				BarrierPos: -1,
			},
		},
	},
}

// stack-args / forward-args mirror usurp: a value form (wrap a Function) and
// a by-name form (resolve a function word, then wrap).
func stackArgsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	return rebarrierResult(core.ForceStackFunction, args[0], "stack-args", reg)
}
func forwardArgsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	return rebarrierResult(core.ForceForwardFunction, args[0], "forward-args", reg)
}
func stackArgsAtomHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	return rebarrierAtom(core.ForceStackFunction, args, "stack-args", reg)
}
func forwardArgsAtomHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	return rebarrierAtom(core.ForceForwardFunction, args, "forward-args", reg)
}

// forceArityHandler wraps a function value so it dispatches with exactly N
// arguments. The wrapper's signature holds one parameter per argument, so
// the arity is tested as the Integer it is before anything is built: past
// the arguments a signature may declare (core.MaxArgs), or past the
// function's own longest signature when that is longer, it is refused —
// a wrapper of a billion parameters is never one a call could fill, and
// a 32-bit int would wrap the count into a small one first.
func forceArityHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	arity, _ := args[0].AsConcreteInteger()
	detail := "force-arity requires a non-negative arity and a function value"
	n := -1 // what ForceArityFunction refuses: no arity in range
	limit, isFn := forceArityLimit(args[1])
	switch {
	case isFn && arity > int64(limit):
		detail = fmt.Sprintf("force-arity: arity %d is more than the %d arguments a signature may take", arity, limit)
	case arity >= 0 && arity <= int64(limit):
		n = int(arity)
	}
	wrapped, ok := core.ForceArityFunction(args[1], n)
	if !ok {
		if out, gradual := checkModeGradualFn(reg, args[1]); gradual {
			return out, nil
		}
		if reg != nil {
			return nil, reg.BoruError("illegal_ref", detail, "force-arity")
		}
		return nil, fmt.Errorf("%s", detail)
	}
	return []core.Value{wrapped}, nil
}

// forceArityLimit is the largest arity force-arity takes for v: the
// arguments a signature may declare (core.MaxArgs), or the length of v's
// own longest signature when a boru definition declared a longer one.
// isFn reports whether v is a function value ForceArityFunction can wrap;
// for anything else the wrap is refused whatever the arity.
func forceArityLimit(v core.Value) (limit int, isFn bool) {
	limit = core.MaxArgs
	if !v.Parent().Equal(core.TFunction) {
		return limit, false
	}
	fnDef, isFn := v.Data().(*core.FnDefInfo)
	if !isFn {
		return limit, false
	}
	for _, sig := range fnDef.OwnSigs() {
		limit = max(limit, sig.TotalArgs())
	}
	return limit, true
}

// forceArityAtomHandler is the by-name form `force-arity N foo`: it
// resolves the captured atom to its bound function (sharing usurp's rules)
// and wraps it. The function-form companion of the `/N` suffix.
// unboundNameError raises undefined_word for a by-name reference whose
// atom resolves to nothing, with the same did-you-mean the bare-word
// path offers (diagnostics phase 4).
func unboundNameError(reg *core.Registry, detail, name string) error {
	err := reg.BoruError("undefined_word", detail, name)
	if ae, ok := err.(*core.BoruError); ok {
		if s := core.DidYouMean(name, reg.SuggestionCandidates()); s != "" {
			ae.Suggestions = append(ae.Suggestions, core.DiagSuggestion{Message: s})
		}
	}
	return err
}

func forceArityAtomHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	name, err := core.AsAtom(args[1])
	if err != nil {
		return nil, fmt.Errorf("force-arity: expected an atom name, got %s", args[1].Parent().String())
	}
	v, ok := core.ResolveRef(reg, name)
	if !ok {
		if reg != nil {
			return nil, unboundNameError(reg, "force-arity: name "+name+" is not bound", name)
		}
		return nil, fmt.Errorf("force-arity: name %s is not bound", name)
	}
	if !core.IsFunctionRef(v) {
		// reg is provably non-nil here: ResolveRef only returns ok for a
		// non-nil registry, so a resolved-but-non-fn binding cannot occur
		// with reg == nil (design/TEST-SEAMS.10.md dead-guard removal).
		detail := "force-arity requires a function word: " + name + " is bound to " + v.Parent().String()
		return nil, reg.BoruError("illegal_ref", detail, name)
	}
	return forceArityHandler([]core.Value{args[0], v}, nil, nil, reg)
}

func rebarrierResult(wrap func(core.Value) (core.Value, bool), v core.Value, word string, reg *core.Registry) ([]core.Value, error) {
	wrapped, ok := wrap(v)
	if !ok {
		if out, gradual := checkModeGradualFn(reg, v); gradual {
			return out, nil
		}
		detail := word + " requires a function value, got " + v.Parent().String()
		if reg != nil {
			return nil, reg.BoruError("illegal_ref", detail, word)
		}
		return nil, fmt.Errorf("%s", detail)
	}
	return []core.Value{wrapped}, nil
}

func rebarrierAtom(wrap func(core.Value) (core.Value, bool), args []core.Value, word string, reg *core.Registry) ([]core.Value, error) {
	if len(args) < 1 {
		return nil, fmt.Errorf("%s: missing name", word)
	}
	name, err := core.AsAtom(args[0])
	if err != nil {
		return nil, fmt.Errorf("%s: expected an atom name, got %s", word, args[0].Parent().String())
	}
	v, ok := core.ResolveRef(reg, name)
	if !ok {
		if reg != nil {
			return nil, unboundNameError(reg, word+": name "+name+" is not bound", name)
		}
		return nil, fmt.Errorf("%s: name %s is not bound", word, name)
	}
	if !core.IsFunctionRef(v) {
		// reg is provably non-nil here (ResolveRef only returns ok for a
		// non-nil registry); the former reg==nil arm was dead.
		detail := word + " requires a function word: " + name + " is bound to " + v.Parent().String()
		return nil, reg.BoruError("illegal_ref", detail, name)
	}
	return rebarrierResult(wrap, v, word, reg)
}

// usurpAtomHandler is the by-name form `usurp foo`: it resolves the
// captured atom to its bound function value. Unlike `valof`, which is
// total over binding kinds, usurp still gates on fn-ness: an unbound name
// raises undefined_word and a non-fn binding raises illegal_ref (there is
// no reversed wrapper to build over a non-fn value) and then returns the argument-reversed wrapper. It is the
// function-form companion of the `/u` word suffix; `usurp (valof foo)` /
// `usurp (foo/v)` pass the value directly via the [Function] overload.
func usurpAtomHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	if len(args) < 1 {
		return nil, fmt.Errorf("usurp: missing name")
	}
	name, err := core.AsAtom(args[0])
	if err != nil {
		return nil, fmt.Errorf("usurp: expected an atom name, got %s", args[0].Parent().String())
	}
	v, ok := core.ResolveRef(reg, name)
	if !ok {
		if reg != nil {
			return nil, unboundNameError(reg, "usurp: name "+name+" is not bound", name)
		}
		return nil, fmt.Errorf("usurp: name %s is not bound", name)
	}
	if !core.IsFunctionRef(v) {
		// reg is provably non-nil here (ResolveRef only returns ok for a
		// non-nil registry); the former reg==nil arm was dead.
		detail := "usurp requires a function word: " + name + " is bound to " + v.Parent().String()
		return nil, reg.BoruError("illegal_ref", detail, name)
	}
	return usurpHandler([]core.Value{v}, nil, nil, reg)
}

// refHandler resolves the captured atom name to its bound value and
// returns it. Failure to bind raises an undefined_word error, the
// same code stepWord raises for an unbound bare word — so the two
// surfaces report identical errors.
func valofHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	if len(args) < 1 {
		return nil, fmt.Errorf("valof: missing name")
	}
	name, err := core.AsAtom(args[0])
	if err != nil {
		return nil, fmt.Errorf("valof: expected an atom name, got %s", args[0].Parent().String())
	}
	v, ok := core.ResolveRef(reg, name)
	if !ok {
		if reg != nil {
			return nil, unboundNameError(reg, "valof: name "+name+" is not bound", name)
		}
		return nil, fmt.Errorf("valof: name %s is not bound", name)
	}
	// `valof` is the function-form companion of the `/v` suffix and shares
	// its rule: it yields the binding's VALUE whatever kind it is. For a
	// fn binding that suppresses the call; for any other binding it is
	// the identity. No kind gate — that is what makes one spelling able
	// to read a slot whose kind is not known statically (NUR085).
	return []core.Value{v}, nil
}

// applyHandler unquotes the captured Function value and returns it.
// The engine's stepLiteral check then fires execFnDefLiteral, which
// dispatches the function against whatever stack args precede it.
//
// For boru-defined fns the dispatch uses the captured FnDef's own
// Sigs table, so the call is stable even when the original binding
// has been redefined or undef'd.
//
// For native fns the captured payload has Signatures but no Sigs,
// and execFnDefLiteral's pure-stack path is FnSig-based — those will
// reach apply, unquote, but fall back to passing through. Native fn
// captures still serve as TFunction-slot args to higher-order words
// (filter, walk, behave) where the consumer's handler calls into the
// engine directly via CallBoru.
// applyReturns is `apply`'s check-mode model: ReturnsIdentity(0), so the
// check engine re-steps the fn value exactly as runtime does and an
// arg-taking callee records as an ordinary call and lowers.
//
// The 0-arg shape needs no special case here, and that is the point of
// marking rather than calling (applyHandler below). Because the mark is
// consumed by the re-step, the check engine walks the SAME gate the
// interpreter does: it dispatches the applied fn and carries its result
// forward, so a downstream consumer — `f/v apply add 1` — type-checks
// against the RESULT rather than against the Function. An earlier revision
// applied at the handler and had to declare the shape uncompilable to stay
// honest; re-stepping models it exactly instead, so there is nothing left
// to decline.
func applyReturns(args []core.Value, r *core.Registry) []core.Value {
	out := core.ReturnsIdentity(0)(args, r)
	if len(out) == 1 {
		// The handler hands the value back UNQUOTED (applyHandler below), and
		// the model must too: a `/v`-marked reach group (`M.inc/v`) arrives
		// Quoted from the marker's consumption at the group's collapse, and
		// a quoted CONCRETE lead parks on the check pass — the re-step
		// dispatches nothing, records nothing, and `5 M.inc/v apply`
		// compiled to `[5 fn]` for the interpreter's 6 (NUR156). A word's
		// own `/v` read (`inc/v`) is delivered unquoted and never met this.
		core.SetQuoted(&out[0], false)
		out[0] = markApplied(out[0])
	}
	return out
}

// markApplied stamps `apply`'s one-shot application signal on a fn value
// whose only signatures are 0-arg. The decision lives in core.MarkApplied,
// the SINGLE source the runtime handler, the check-mode model and the VM's
// apply-word op share, so no two engines can disagree about which values
// the re-step's inert-lambda gate must yield for. That is the whole reason
// the mark is a value stamp rather than a call — a handler runs only at
// runtime, and the check pass would have had to guess.
func markApplied(v core.Value) core.Value { return core.MarkApplied(v) }

func applyHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	v := args[0]
	if !v.Parent().Equal(core.TFunction) {
		return nil, fmt.Errorf("apply: expected Function, got %s", v.Parent().String())
	}
	if _, ok := v.Data().(*core.FnDefInfo); !ok {
		return nil, fmt.Errorf("apply: function value carries no FnDefInfo (got %T)", v.Data())
	}
	core.SetQuoted(&v, false)
	// ADR-016 (NUR077 §5 Hole 1): a fn whose ONLY signatures are 0-arg
	// must apply the same way whatever its ORIGIN. The re-step reaches
	// execFnDefLiteral's data gate, which parks a 0-arg ANONYMOUS value —
	// and that gate is load-bearing (it is what makes `def f ([] => [42])`
	// bind f to the FUNCTION), so it stays. But letting it also answer
	// "was a call asked for?" made origin decide the outcome:
	//
	//	def z fn [[] [Integer] [42]]   z/v apply  ->  42
	//	def f ([] => [42])             f/v apply  ->  fn f   (was)
	//
	// So state the application instead of performing it: mark the value
	// Applied and hand it back. The gate reads the mark and yields, and
	// the call runs down the ONE dispatch path every other arity already
	// uses. Calling here instead — through the since-retired CallBoruFn — was a
	// SECOND path,
	// and it diverged from the first in three ways the re-step gets right
	// by construction: a native 0-arg fn (`valof context apply`) kept its
	// Go handler instead of running an empty body; a body mutating the
	// context (`context set x/q 2`) landed those mutations in the caller's
	// frame instead of a sub-engine's; and the check pass modelled the
	// RESULT, because ReturnsIdentity(0) re-steps exactly as runtime does
	// — so `f/v apply add 1` type-checks as `43` rather than failing
	// no_signature over (Function, Integer).
	//
	// Restricted to fns with no arg-taking overload, so a nullary
	// signature can never eclipse an arg-taking sibling the stack was
	// about to satisfy (the NUR035 hazard). Macros are excluded by the
	// gate itself — applying a macro is never a stack-value dispatch
	// (design/legacy/MACROS-PHASE1.10.ignore §5, D4).
	return []core.Value{markApplied(v)}, nil
}

// applyReachHandler applies a Reach (a lens) to a receiver value: it rebinds
// the reach's receiver to args[1] and evaluates the segment walk (the lens
// "get"). getr strictness and computed keys behave exactly as bare m.a.b.
func applyReachHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	info, err := core.AsReach(&args[0])
	if err != nil {
		return nil, fmt.Errorf("apply: %w", err)
	}
	out, err := core.ApplyReach(r, info, args[1])
	if err != nil {
		return nil, err
	}
	return []core.Value{out}, nil
}

// rebindHandler returns a new inert Reach with its receiver swapped to
// args[1] — composition, not evaluation. The result is a bound lens (data);
// `apply` / `getpath` read through it.
func rebindHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	info, err := core.AsReach(&args[0])
	if err != nil {
		return nil, fmt.Errorf("rebind: %w", err)
	}
	bound := core.ReachInfo{
		Receiver: []core.Value{args[1]},
		Segments: info.Segments,
		Eval:     false,
	}
	return []core.Value{core.NewReach(bound)}, nil
}

// usurpHandler wraps a Function value so its signature argument order is
// reversed: the wrapper called `usurped a b c` dispatches the original as
// `f c b a`. Mirrors the /u modifier (core.UsurpFunction). The wrapper is
// returned unquoted, so — like a bare function word — it dispatches
// immediately when args follow, and stays inert when captured with quote.
func usurpHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	wrapped, ok := core.UsurpFunction(args[0])
	if !ok {
		if out, gradual := checkModeGradualFn(reg, args[0]); gradual {
			return out, nil
		}
		detail := "usurp requires a function value, got " + args[0].Parent().String()
		if reg != nil {
			return nil, reg.BoruError("illegal_ref", detail, "usurp")
		}
		return nil, fmt.Errorf("%s", detail)
	}
	return []core.Value{wrapped}, nil
}

// checkModeGradualFn handles a dispatch-modifier word (usurp / stack-args /
// forward-args / force-arity) applied to a NON-CONCRETE function-value carrier
// in check mode. A stored fn-ref read via dot-access (`m.a` where
// `m = {a:add/v}`) is statically dynamic(Any) — getNodeReturns deliberately
// cannot narrow a dispatch-bearing field — but a real Function at run time.
// Rather than the strict handler rejecting the Any carrier (a false no_signature
// / illegal_ref, path-modifier.tsv), return a gradual Function carrier so the
// downstream arg dispatch types optimistically. Only fires for a carrier the
// real wrapper already declined (a concrete Function still wraps normally).
func checkModeGradualFn(reg *core.Registry, v core.Value) ([]core.Value, bool) {
	if reg == nil || !reg.Check.IsActive() || core.IsConcrete(&v) || v.Parent() == nil {
		return nil, false
	}
	// Only a STATICALLY-UNKNOWN carrier (a dynamic Any from a dispatch-bearing
	// field read like `m.a`) or an actual Function-typed carrier is plausibly a
	// function at run time. A concrete-TYPED carrier (an Integer / String
	// binding, e.g. `def x 5 x/u`) is provably NOT a function — let the strict
	// handler flag it (a real illegal_ref), so the fallback never masks a
	// genuine non-fn modifier error.
	if (core.IsDynamic(&v) && v.Parent().Equal(core.TAny)) || v.Parent().ConformsTo(core.TFunction) {
		return []core.Value{core.NewDynamicCarrier(core.TFunction)}, true
	}
	return nil, false
}
