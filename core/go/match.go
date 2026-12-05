package core

// patternsOk runs Signature.Patterns against the matched arg
// positions. `fwd` is the count of positions filled from forward
// tokens; positions [0..fwd) are forward args and [fwd..) are stack
// args.
//
// Forward vs stack handling:
//
//   - Scalar-literal patterns (Integer, Float, String, Boolean,
//     Atom — concrete `Data != nil` payloads) are checked on EVERY
//     position. This is the §1.1 entry point: a sig with
//     `Patterns[0] = NewInteger(0)` must reject any non-zero arg
//     regardless of which side it came from.
//   - Structural patterns (record/map shapes, `OpenUnifyMap`
//     candidates) are checked ONLY on stack-matched positions.
//     The legacy semantics — that handlers may further constrain
//     forward args inside the handler body — depends on this skip.
//     Tightening it would break callers like `create` whose 1-arg
//     `(Map) Patterns={kind:"api"}` sig was previously matched on
//     non-api maps when the handler then routed by stack contents.
//
// A pending container literal at a slot whose pattern reads its contents —
// `{f: (1 add 1)}` against `m:{f:Integer}`, `[(1 add 1)]` against
// `xs:[:Integer]` — is matched as the value it evaluates to, the value the
// callee receives, not as the unevaluated tokens (NUR235). The dispatching
// engine (pe) evaluates it once, in place on the tape, the first time a
// candidate's pattern reads it; a host that is not dispatching matches the
// raw token.
func patternsOk(sig *Signature, positions []int, tape *Tape, fwd int, r *Registry, pe patternOperandHost) bool {
	for idx := 0; idx < sig.TotalArgs(); idx++ {
		pattern, ok := SigPattern(sig, idx)
		if !ok {
			continue
		}
		// A CARRIER pattern is a check-mode placeholder for a COMPUTED
		// pattern value (`fn (2 add 3) [String] ['five']` constructs its
		// input pattern from a carrier during the check pass): the real
		// value is unknown statically, so enforcement is skipped —
		// gradual, like every other unknowable check-mode operand. At
		// runtime patterns are always concrete (the construction ran
		// with live values), so this branch is check-mode-only.
		if pattern.Carrier() {
			continue
		}
		if idx >= len(positions) {
			continue
		}
		isForward := idx < fwd
		val := tape.At(positions[idx])
		// KEYWORD slot: a /q position whose pattern is a concrete Atom
		// matches the raw token NAME. A /q capture is binding-agnostic
		// ("capture trumps binding" — FnParam.Quote), so the pattern
		// must NOT unify against a resolved binding: a Defs-bound
		// native like `fn` would never match its own name (its binding
		// is an FnDefInfo, not an Atom). Word and Atom tokens compare
		// by name; anything else fails the slot. This is what lets a
		// signature admit one specific literal word — `def`'s
		// `[name/q fn/q sigs]` form, and the boru-authorable equivalent
		// for macros/binders (syntax-rules-style keyword literals).
		if sig.QuoteArgs != nil && sig.QuoteArgs[idx] && IsAtom(pattern) {
			name := ""
			if w, werr := AsWord(&val); werr == nil {
				name = w.Name
			} else if a, aerr := AsAtom(val); aerr == nil {
				name = a
			} else {
				return false
			}
			if pn, perr := AsAtom(pattern); perr != nil || pn != name {
				return false
			}
			continue
		}
		// A forward position may still hold the unresolved Word token
		// for a def-bound value (the forward scan plans against
		// Defs.Top but does not rewrite the tape). Resolve it the same
		// way before unifying — otherwise a typed-list/map pattern
		// (`xs:[:Integer]`) rejects `f zs` while accepting the literal
		// `f [1 2]`, purely by spelling.
		if isForward && r != nil && IsWord(&val) {
			if w, werr := AsWord(&val); werr == nil {
				if top, ok := r.Defs.Top(w.Name); ok {
					val = top
				}
			}
		}
		if pattern.Parent().Equal(TMap) && val.Parent().Equal(TMap) &&
			pattern.Data() != nil && val.Data() != nil &&
			!IsOptionsType(pattern) &&
			!IsRecordType(val) && !IsTypedMap(&val) && !IsOptionsType(val) {
			if isForward {
				// Legacy: structural map patterns only enforced on
				// stack positions. See doc comment.
				continue
			}
			var ok bool
			if val, ok = patternOperand(pe, sig, idx, positions[idx], val); !ok {
				return false
			}
			if !openUnifyMapOn(pe, pattern, val) {
				return false
			}
			continue
		}
		// Concrete scalar pattern? Always check.
		// *Type-literal / non-concrete pattern on a forward position?
		// Skip — handlers may further constrain inside the body.
		if isForward && !IsConcrete(&pattern) {
			continue
		}
		if patternReadsContents(pattern) {
			var ok bool
			if val, ok = patternOperand(pe, sig, idx, positions[idx], val); !ok {
				return false
			}
		}
		// A negation pattern takes the direct unifyNegation path —
		// skipping Unify's ResolveWordsDeep prepass, which deep-resolves
		// (and rebuilds) every list operand per call and dominated
		// fn-construction dispatch: each spec-list `fn [[…]]` call tests
		// the triple sig's tnot-List pattern here and at plan time. A
		// negation-of-type verdict depends only on the operand's
		// top-level shape, never on nested word resolution, so the
		// direct path is verdict-identical.
		if ni, err := AsNegation(pattern); err == nil {
			if !negationAdmitsOn(pe, ni, val) {
				return false
			}
			continue
		}
		if !unifiesOn(pe, val, pattern) {
			return false
		}
	}
	return true
}

// unifiesOn is a pattern's Unify at a dispatch: a pair refused past
// MaxValueDepth is reported to the host h, which raises it (NUR535), and is
// a no here.
func unifiesOn(h any, val, pattern Value) bool {
	_, err := UnifyExplain(val, pattern)
	if err.refused() {
		refuseOn(h)
	}
	return err == nil
}

// patternOperandHost is the dispatching engine's seat on a pending
// container operand a signature pattern reads (NUR235): it evaluates the
// literal at tape index i as the call will — the value the callee receives
// — writes it back so the evaluation happens once (every later candidate,
// and the call's own argument evaluation, see the value), and reports false
// when the evaluation raised or let a break/continue out, which rejects the
// candidate and abandons the dispatch (the engine raises the error, or its
// run resolves the signal). Only the dispatch's own host implements it
// (patternDispatch); every other host of the matcher judges the raw token.
type patternOperandHost interface {
	evalPatternOperand(i int, v Value) (Value, bool)
}

// patternReadsContents reports whether a pattern's verdict reads a
// container operand's CONTENTS — a map shape, a typed map or list — so a
// pending literal must be evaluated before it is judged (NUR235).
func patternReadsContents(pattern Value) bool {
	return pattern.Data() != nil && pattern.Parent() != nil &&
		(pattern.Parent().Equal(TMap) || pattern.Parent().Equal(TList))
}

// patternOperand is the operand a pattern at sig position idx judges: a
// pending container literal with active tokens is evaluated by the
// dispatching host (patternOperandHost) unless the slot takes it raw
// (NoEvalArgs / NoEvalMapArgs — a code body); anything else is itself.
func patternOperand(pe patternOperandHost, sig *Signature, idx, at int, val Value) (Value, bool) {
	if pe == nil || !IsPendingActiveContainer(val) {
		return val, true
	}
	if val.Parent().Equal(TMap) {
		if sig.NoEvalMapArgs[idx] {
			return val, true
		}
	} else if sig.NoEvalArgs[idx] {
		return val, true
	}
	return pe.evalPatternOperand(at, val)
}

// forwardPatternRejects reports whether a concrete forward value at sig
// position pos DEFINITELY fails the position's declared Pattern — the
// same verdict patternsOk reaches for a forward-matched position (the
// isForward branch above). resolveForwardArgs consults it to prune an
// overload from the paren-pre-evaluation viable set: a sig whose
// concrete pattern rejects the token can never be selected with that
// token at that position (matchSignature's forward scan cannot skip a
// type-matching token, and patternsOk then rejects the fill), so
// pruning keeps evaluation gating in lockstep with dispatch — without
// it, fn's `tnot List` triple sig kept a spec-list call's 3-token
// window open and pre-evaluated the NEXT statement's paren group
// (`def sub2 fn [list] (sub2/v) …` failed on the not-yet-installed
// name). Keep the skip rules here mirrored with patternsOk: structural
// map patterns and non-concrete patterns are NOT enforced on forward
// positions.
func forwardPatternRejects(sig *Signature, pos int, val Value) bool {
	pattern, ok := SigPattern(sig, pos)
	if !ok {
		return false
	}
	if pattern.Parent().Equal(TMap) && val.Parent().Equal(TMap) &&
		pattern.Data() != nil && val.Data() != nil &&
		!IsOptionsType(pattern) &&
		!IsRecordType(val) && !IsTypedMap(&val) && !IsOptionsType(val) {
		return false // structural map pattern: stack-only enforcement
	}
	if !IsConcrete(&pattern) {
		return false // type-literal / non-concrete pattern: not forward-enforced
	}
	// Direct unifyNegation path for negation patterns — see the twin
	// fast path in patternsOk: skips ResolveWordsDeep, verdict-identical.
	if ni, err := AsNegation(pattern); err == nil {
		return !negationAdmits(ni, val)
	}
	_, uOk := Unify(val, pattern)
	return !uOk
}

// OpenUnifyMap checks whether candidate contains at least the key-value pairs
// of pattern. Extra keys in candidate are allowed (open/subset matching).
//
// This is an asymmetric subset match, not a unifier — it returns only
// ok/!ok and never produces a unified value. Lives next to patternsOk
// because both are matching primitives used by signature dispatch.
//
// Missing-key rule: when a pattern key is absent on the candidate,
// synthesise an Absent value and unify the pattern's value against it.
// A pattern value containing `Absent` as a disjunct alternative (the
// `?:T` desugaring) accepts it; any other shape rejects it. This
// implements the "? means None or absent" rule via the type system —
// no out-of-band optional-key metadata required.
func OpenUnifyMap(pattern, candidate Value) bool {
	return openUnifyMapOn(nil, pattern, candidate)
}

// openUnifyMapOn is OpenUnifyMap at a dispatch: a pair refused past
// MaxValueDepth is reported to the host h, which raises it (NUR535), and is
// a no here, as it is for OpenUnifyMap, whose h is nil.
func openUnifyMapOn(h any, pattern, candidate Value) bool {
	var u unifyChain
	ok := openUnifyMap(pattern, candidate, &u)
	if u.over {
		refuseOn(h)
		return false
	}
	return ok
}

// openUnifyMap is OpenUnifyMap as a step of an enclosing unification: the
// disjunct walk (unifyDisjunct) runs the subset match on a concrete map
// alternative from INSIDE a unify, so each per-key unify keeps the chain
// armed and on its count. The public entry starts an unarmed chain.
func openUnifyMap(pattern, candidate Value, u *unifyChain) bool {
	pMap, _ := AsMap(pattern)
	cMap, _ := AsMap(candidate)

	// Non-concrete map shapes (a typed map's ChildTypeInfo, record /
	// options bodies) have no OrderedMap to walk — AsMap returns nil
	// for them. Route those pairs through the full unifier, whose map
	// family owns typed-vs-concrete and record matching, rather than
	// panicking on pMap.Keys(). Callers' guards vary; this is the
	// single defensive boundary.
	if pMap == nil || cMap == nil {
		_, uerr := unifyWithin(pattern, candidate, u)
		return uerr == nil
	}

	absentVal := NewTypeLiteral(TAbsent)
	for _, key := range pMap.Keys() {
		pVal, _ := pMap.Get(key)
		cVal, ok := cMap.Get(key)
		if !ok {
			if _, uerr := unifyWithin(pVal, absentVal, u); uerr != nil {
				return false
			}
			continue
		}
		if _, uerr := unifyWithin(pVal, cVal, u); uerr != nil {
			return false
		}
	}
	return true
}
