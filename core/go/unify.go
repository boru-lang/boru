package core

// Unify is the kernel's structural unifier — the intersection of two
// values in the lattice. Returns the unified value and true on
// success, or (Value{}, false) on failure.
//
// For callers that need a structured failure (which field, which
// element, what reason), use UnifyExplain.
//
// Dispatch model (this file):
//
//  1. ResolveWordsDeep preprocesses both sides so bare words inside
//     list/map literals participate as their semantic values.
//  2. Shape() classifies each side into one ValueShape.
//  3. The top dispatcher routes to a family handler keyed by the
//     "ruling" shape. Special degenerate roots (Never, None, Any) and
//     the Disjunct fold are handled inline; everything else routes to
//     a per-family file (unify_list.go, unify_map.go, unify_disjunct.go,
//     unify_dep.go, unify_fnsig.go).
//
// Each family handler receives both sides plus their shapes, and is
// responsible for canonicalizing the asymmetric arms (type-literal vs
// concrete, typed vs untyped, etc.) so the per-pair logic appears
// exactly once instead of mirrored.
//
// The narrowing fall-through (same type → ValuesEqual, subtype → take
// the narrower) lives at the end of this file: unifySameOrSubtype.
func Unify(a, b Value) (Value, bool) {
	v, err := UnifyExplain(a, b)
	return v, err == nil
}

// UnifyExplain is the structured-error counterpart to Unify. Returns
// (unified, nil) on success or (Value{}, *UnifyError) describing the
// failure path on mismatch. Use this when the caller needs to report
// which field/element failed (record field unification, options
// matching, `make` constraint checking, the lang-level `unify` word).
func UnifyExplain(a, b Value) (Value, *UnifyError) {
	return UnifyExplainR(a, b, nil)
}

// UnifyR is Unify with a Registry to enable predicate-FnDef
// constraint evaluation. When one side is a predicate FnDef (or a
// Disjunct/ChildType-typed-collection containing one) and a Registry
// is provided, RunPredicate handles the matching. Without a Registry,
// behaves identically to Unify.
//
// Use this from sites that already have a Registry in hand and may
// receive predicate-typed constraints — record-field check, options-
// field check, the lang-level `unify` word.
func UnifyR(a, b Value, r *Registry) (Value, bool) {
	v, err := UnifyExplainR(a, b, r)
	return v, err == nil
}

// UnifyExplainR — see UnifyR. Returns structured failure. A pair nested
// past MaxValueDepth — a flex map written into itself, unified with
// anything that walks into it — is refused: the error is the refusal
// (IsValueTooDeep), and the lenient forms, Unify and UnifyR, answer false
// for it, counted in ValueDepthRefusals.
//
// r travels EXPLICITLY through the whole unify, on the unification's
// chain (unifyChain): every step that recurses hands the chain on, so a
// nested step consults exactly the registry of the UnifyExplainR call it
// belongs to.
//
// The chain ends where the ENGINE begins. When a step re-enters the
// engine — a predicate body run by PredicateUnifier through
// RunPredicate, a `behave unify` body — the code that body executes
// (its dispatch, its typed defs, its own `is`) starts unarmed, exactly
// as the same code does at top level; the body's registry is not the
// chain's r. The old ambient stack armed those re-entries by accident,
// from whichever UnifyExplainR happened to be in flight on ANY
// goroutine, so `[1 2] is Wrap` could admit inside a predicate body a
// call `(chk [1 2])` declined at top level. lang's
// TestPredicateBodyDispatchIsUnarmedLikeTopLevel pins the consistent
// rule on both engines.
func UnifyExplainR(a, b Value, r *Registry) (Value, *UnifyError) {
	u := unifyChain{r: r}
	// Registry-armed prepass (resolve.go): user-typed words inside
	// patterns and typed-container children (`[:Foo]`) resolve to
	// their bound bodies instead of degrading to Atoms (NUR060).
	a = resolveWordsDeep(a, r, 0)
	b = resolveWordsDeep(b, r, 0)
	v, err := unifyStep(a, b, &u)
	return u.answer(a, b, v, err)
}

// unifyChain is one unification: the registry it is armed with (nil when
// it started at UnifyExplain / Unify) and how deep in the pair it is
// (depthWalk, value_depth.go). One is made where a unification starts —
// UnifyExplainR, a kernel Behavior's public Unify or Match, a walk that
// needs a unification inside it (unifyContinuing) — and every step of the
// unification takes it by pointer: each family handler, fold and kernel
// Unifier that recurses hands it back to unifyInner, so a nested step
// (list element, map field, disjunct alternative, record field, a
// Unifier's own re-entry) consults the registry of the chain it belongs
// to and is counted on its count.
//
// The registry travels explicitly, with no package-level state: the
// process runs many engines on many goroutines (timer and interval
// bodies, the net acceptor's per-connection forks, spawned forks), and
// the unifier sits on hot paths in all of them, so an ambient stack would
// race (unify_race_test.go pins that).
//
// The count is of steps into the pair: unifyInner is a step, taken for a
// component of either side — an element, a field, a child type, an
// alternative, a negation's inner type, a type's body — and the pair a
// unification starts on is at depth 0. A pair nested past MaxValueDepth
// is refused, and a unification that meets a refusal anywhere — at its
// own count, or raised by a rule it ran — stops whole (answer): a step
// that unwinds past it may answer in ways that mean nothing, a negation
// admitting what its inner type was refused, so the answer is the
// refusal, whatever the step that unwound last said.
type unifyChain struct {
	r *Registry
	depthWalk
}

// answer is a unification's result as its caller gets it: the refusal of
// the pair a and b it started on when the chain stopped anywhere, else
// the result of its top step.
func (u *unifyChain) answer(a, b Value, v Value, err *UnifyError) (Value, *UnifyError) {
	if u.over || err.refused() {
		return Value{}, unifyRefused(a, b)
	}
	return v, err
}

// unifyContinuing is UnifyExplainR for a walk that needs a unification
// inside it — the intersection `tand` takes, the type test's last resort, a
// type argument's bound. The unification starts at the walk's depth, so the
// two count as one, and a refusal stops the walk. r arms the chain as
// UnifyExplainR's does; nil is UnifyExplain's.
func unifyContinuing(w *depthWalk, r *Registry, a, b Value) (Value, *UnifyError) {
	u := unifyChain{r: r, depthWalk: depthWalk{depth: w.depth}}
	a = resolveWordsDeep(a, r, w.depth)
	b = resolveWordsDeep(b, r, w.depth)
	v, err := unifyStep(a, b, &u)
	v, err = u.answer(a, b, v, err)
	if err.refused() {
		w.stop()
	}
	return v, err
}

// unifyWithin is the plain-Unify entry for a call made from INSIDE an
// in-flight unify — a Unifier's body check, the open-map subset walk a
// disjunct alternative runs, a bound check. It runs the same unarmed
// word-resolution prepass UnifyExplain runs, but keeps the registry of
// the enclosing chain (nil when the chain started at UnifyExplain /
// Unify) instead of dropping it at the boundary, so a nested typed
// container or predicate reference is decided exactly as it would be
// at the chain's top level. The prepass resolves as deep as the chain can
// reach from here (resolveWordsDeep), and the step is the chain's, on its
// count.
func unifyWithin(a, b Value, u *unifyChain) (Value, *UnifyError) {
	a = resolveWordsDeep(a, nil, u.depth)
	b = resolveWordsDeep(b, nil, u.depth)
	return unifyInner(a, b, u)
}

// matchRoute is the chain's way into a kernel membership Behavior whose
// Match recurses into the unifier (disjunct, negation, binding body, type
// parameter, fn shape) or runs a rule that can be refused (predicate):
// each one's public Match is its matchU on a chain of its own, and a
// membership question asked from INSIDE a unification (isR) runs matchU
// on the unification's chain instead — its registry, its count. ok is
// false for any other Behavior.
//
// The route names the Behaviors by type, never through an interface or a
// func value: a chain handed to a call the compiler cannot see through
// escapes to the heap, and a unification would allocate where it
// allocated nothing. TestUnifyRoutesNameTheChainSteps holds the two
// routes to the package's matchU and unifyU methods.
func matchRoute(b TypeBehavior, v Value, t *Type, u *unifyChain) (matched, ok bool) {
	switch m := b.(type) {
	case *DisjunctUnifier:
		return m.matchU(v, t, u), true
	case *NegationUnifier:
		return m.matchU(v, t, u), true
	case *BindingBodyUnifier:
		return m.matchU(v, t, u), true
	case *FnUndefUnifier:
		return m.matchU(v, t, u), true
	case *genParamUnifier:
		return m.matchU(v, t, u), true
	case *PredicateUnifier:
		return m.matchU(v, t, u), true
	}
	return false, false
}

// unifyRoute is matchRoute for a kernel Unifier whose Unify recurses into
// the unifier: its public Unify is its unifyU on a chain of its own, and
// dispatchUnifier runs unifyU on the chain that reached it, so the rule's
// nested walk is a step of that unification. ok is false for any other
// Unifier.
func unifyRoute(x Unifier, a, b Value, u *unifyChain) (Value, *UnifyError, bool) {
	var v Value
	var err *UnifyError
	switch k := x.(type) {
	case *DisjunctUnifier:
		v, err = k.unifyU(a, b, u)
	case *NegationUnifier:
		v, err = k.unifyU(a, b, u)
	case *BindingBodyUnifier:
		v, err = k.unifyU(a, b, u)
	case *FnUndefUnifier:
		v, err = k.unifyU(a, b, u)
	default:
		return Value{}, nil, false
	}
	return v, err, true
}

// isR is Value.Is for a membership question asked from inside an
// in-flight unify. When t's Behavior — or the Behavior a `behave` wrapper
// over it delegates its Match to (MatchDelegating) — is one of the kernel
// Behaviors whose Match recurses into the unifier (matchRoute), that walk
// is a step of the chain, with its registry and its count; otherwise it
// is exactly v.Is(t) — a foreign Behavior is dispatched through Is
// unchanged.
func isR(v Value, t *Type, u *unifyChain) bool {
	if t != nil {
		for b := t.Behavior(); b != nil; {
			if matched, ok := matchRoute(b, v, t, u); ok {
				return matched
			}
			d, ok := b.(MatchDelegating)
			if !ok {
				break
			}
			b = d.DelegatesMatchTo()
		}
	}
	return v.Is(t)
}

// IsStrict is v.Is(t) with the refusal as an error: a kernel Behavior whose
// Match recurses into the unifier (matchRoute) runs on a chain of its own,
// and a pair nested past MaxValueDepth is the `evaluation_limit` refusal,
// where Is answers false for it (NUR535). Any other Behavior is asked as
// v.Is(t).
func IsStrict(v Value, t *Type) (bool, error) {
	var u unifyChain
	matched := isR(v, t, &u)
	if u.over {
		return false, ValueTooDeep("")
	}
	return matched, nil
}

// is is v.Is(t) as a step of the walk w: a Behavior whose Match recurses
// into the unifier (matchRoute) reads on a chain continued from w's depth,
// and a refusal there, counted once, stops w (NUR535). Any other Behavior
// is asked as v.Is(t).
func (w *depthWalk) is(v *Value, t *Type) bool {
	// A Behavior whose Match is the default reads the tag and no deeper:
	// it is asked in place, as Is asks it, and the route is not looked up —
	// the common case of every signature test a dispatch makes.
	if t != nil {
		if _, plain := t.Behavior().(defaultMatcher); plain {
			return defaultMatch(v, t)
		}
	}
	u := unifyChain{depthWalk: depthWalk{depth: w.depth}}
	matched := isR(*v, t, &u)
	if u.over {
		w.stop()
		return false
	}
	return matched
}

// IsDeclaredPredicateFn reports whether v is a fn value whose author
// DECLARED it a membership test with `fnpred` — the one route into the
// predicate-type branch (NUR099: the parameter-count route it replaced
// was ADR-016's arity-keyed exception, and is gone).
func IsDeclaredPredicateFn(v Value) bool {
	if v.Parent() == nil || !v.Parent().Equal(TFunction) {
		return false
	}
	info, ok := v.Data().(*FnDefInfo)
	return ok && info.Predicate
}

// MarkPredicateFn returns v with its fn payload marked a DECLARED predicate
// — `fnpred`'s half of the pair above. Total: a value carrying no FnDefInfo
// comes back unchanged, so a caller never has to guard the payload shape.
func MarkPredicateFn(v Value) Value {
	fd, ok := FnDefOf(v.Data())
	if !ok {
		return v
	}
	info := *fd
	info.Predicate = true
	return NewValueRaw(v.Parent(), &info)
}

// resolvePredicateRef returns the predicate type's lattice NODE when v
// references a predicate type via name AND the type's Behavior is the
// predicateUnifier installed by InstallType. The Behavior check is
// what distinguishes a predicate TYPE from an ordinary fn value —
// without it, any fn would look like a predicate and hijack standard
// unification (e.g. FnUndef variance checks).
//
// Returning the node (not the body) lets the unifyInner pre-pass
// route through the node's own predicateUnifier.Unify, so a predicate
// referenced by name/word/fn-body and one reached by lattice dispatch
// share ONE membership verdict (no separate run-the-body path).
//
// Accepts these reference shapes:
//   - Bare type literal of a named predicate type (Pos's *Type).
//   - Word naming a predicate-typed def (`Pos` in `[:Pos]`).
//   - Atom naming a predicate-typed def (`Pos` after quote/resolve).
//   - The predicate's FnDef body value (a record/options field
//     constraint stored as the fn, not the type literal).
func resolvePredicateRef(v Value, r *Registry) (*Type, bool) {
	if r == nil {
		return nil, false
	}
	var name string
	switch {
	case IsWord(&v):
		w, _ := AsWord(&v)
		name = w.Name
	case v.Parent() != nil && v.Parent().ConformsTo(TAtom) && v.Data() != nil:
		w, _ := AsAtom(v)
		name = w
	case IsBareTypeNode(&v) && IDOf(&v) != "" && v.Name() != "":
		name = v.Name()
	case IsDeclaredPredicateFn(v):
		// Direct FnDef body — try the FnDef's Name field. Predicate
		// types installed via `def Pos fnpred […]` carry Name="Pos" on
		// their FnDef payload after InstallType wires the binding.
		if info, ok := v.Data().(*FnDefInfo); ok {
			name = info.Name
		}
		if name == "" {
			// Anonymous fn — try reverse lookup: walk the def table
			// for a typed binding whose body is a copy of THE SAME fn
			// construction as v. This is what catches record-field
			// constraints stored as the FnDef value (not the *Type
			// literal). Identity is by shared construction (see
			// sameFnConstruction) — the previous value-ID comparison
			// (body.Equal(&v)) no longer works for runtime mints under
			// the mode-gated ID elision.
			for _, n := range r.Defs.Names() {
				body, ok := r.TopTypeBody(n)
				if !ok {
					continue
				}
				if sameFnConstruction(body, v) {
					name = n
					break
				}
			}
		}
	}
	if name == "" {
		return nil, false
	}
	def := r.LookupTypeName(name)
	if def == nil {
		return nil, false
	}
	if _, ok := def.Behavior().(*PredicateUnifier); !ok {
		return nil, false
	}
	return def, true
}

// sameFnConstruction reports whether a and b are by-value copies of ONE
// fn construction. FnDefInfo copies share the Signatures backing array,
// so the first sig's address is a construction identity that survives
// the mode-gated ID elision (runtime-minted fn VALUES carry no ID).
// Value-ID equality is kept as a secondary probe for pass-minted values
// whose payloads were rebuilt (aggregate clones re-slice Signatures).
func sameFnConstruction(a, b Value) bool {
	ai, aok := a.Data().(*FnDefInfo)
	bi, bok := FnDefOf(b.Data())
	if !aok || !bok {
		return false
	}
	if len(ai.Signatures) > 0 && len(bi.Signatures) > 0 &&
		&ai.Signatures[0] == &bi.Signatures[0] {
		return true
	}
	return IDOf(&a) != "" && IDOf(&a) == IDOf(&b)
}

// disjunctHasPredicate reports whether any alternative in the
// disjunct is a predicate fn value.
func disjunctHasPredicate(disj DisjunctInfo) bool {
	for _, alt := range disj.Alternatives {
		if IsDeclaredPredicateFn(alt) {
			return true
		}
	}
	return false
}

// unifyResolvedPredicate routes a candidate through a resolved predicate
// type's own predicateUnifier.Unify — the SINGLE predicate-membership
// path, shared with lattice dispatch. The candidate is unified against
// the node's type literal, so predicateUnifier.Unify admits it iff the
// predicate body accepts (via the shared unifyMembership contract). The
// body runs on the engine, as a leaf of the chain: a refusal it raised is
// the chain's (unifyInner).
func unifyResolvedPredicate(def *Type, candidate Value, u *unifyChain) (Value, *UnifyError) {
	pu, ok := def.Behavior().(*PredicateUnifier)
	if !ok {
		return Value{}, unifyFail("not a predicate type", candidate, NewTypeLiteral(def))
	}
	return pu.Unify(candidate, NewTypeLiteral(def), u.r)
}

// unifyInner is one step of a unification: the pair a, b is a component
// of the pair the step that called it was given, one level down. All
// recursive calls inside the family handlers use this entry so
// ResolveWordsDeep runs exactly once per top-level call. It counts the
// level on the chain's count and refuses a pair past MaxValueDepth, and a
// refusal the step's rules met — a membership body's, a Unifier's from
// outside the kernel, an equality's — stops the chain (unifyChain).
func unifyInner(a, b Value, u *unifyChain) (Value, *UnifyError) {
	if !u.enter() {
		return Value{}, unifyRefused(a, b)
	}
	v, err := unifyStep(a, b, u)
	u.leave()
	if err.refused() {
		u.stop()
	}
	return v, err
}

// unifyStep is the post-resolution dispatcher: the pair at the chain's
// current level.
//
// u.r is the registry of the enclosing UnifyExplainR chain — nil when
// the chain started at UnifyExplain / Unify — and every handler that
// recurses hands the chain back to unifyInner unchanged, so one armed
// call arms the whole structural walk beneath it.
//
// Pre-pass: if the chain is armed and either operand is a
// predicate-fn constraint (or a disjunct containing one), route
// through RunPredicate so structural contexts — typed-list child,
// typed-map child, record field, disjunct alternative — honor
// predicate types without each handler needing to know about
// Registry.
func unifyStep(a, b Value, u *unifyChain) (Value, *UnifyError) {
	if r := u.r; r != nil {
		// Two references to ONE predicate type are the same type: an atom
		// against an atom naming the same predicate (`[:Pos]` in one fn
		// shape against `[:Pos]` in another, `fnsig` against `fn`) is a
		// type comparison, not a membership test of the atom `Pos` against
		// the predicate `Pos` — which is what the pre-pass ran, and it
		// failed (NUR157: `((fn [[xs:[:Pos]] [Boolean] [true]]) unify T`
		// was ~unify-fail under a registry and admitted without one).
		if da, oka := resolvePredicateRef(a, r); oka {
			if db, okb := resolvePredicateRef(b, r); okb && da != nil && da == db {
				return a, nil
			}
		}
		if def, ok := resolvePredicateRef(a, r); ok && b.Data() != nil {
			return unifyResolvedPredicate(def, b, u)
		}
		if def, ok := resolvePredicateRef(b, r); ok && a.Data() != nil {
			return unifyResolvedPredicate(def, a, u)
		}
		if IsDisjunct(&a) {
			disj, _ := AsDisjunct(a)
			if disjunctHasPredicate(disj) {
				return unifyDisjunct(disj, b, u)
			}
		}
		if IsDisjunct(&b) {
			disj, _ := AsDisjunct(b)
			if disjunctHasPredicate(disj) {
				return unifyDisjunct(disj, a, u)
			}
		}
	}
	sa := Shape(a)
	sb := Shape(b)

	// Compound-type and degenerate-root folds, in priority order (see
	// unifyFolds). When a side is a rule's "ruling" shape the pair routes
	// to that rule's handler with the ruling side first; the asymmetric
	// handlers canonicalise internally, so a both-sides or swapped match
	// is immaterial. The TABLE ORDER is the dispatch precedence —
	// disjunct/negation/surface before the degenerate roots (so a
	// `String or None` disjunct folds before None's self-only rule),
	// object-type and type-parameter folds after. Checked before the
	// Behavior-driven LCA walk below; the bounded-type rule leads because
	// its ChildTypeInfo payload would otherwise be misread by a family
	// handler.
	// A membership NODE outranks the shape folds, mirroring the fold
	// precedence its BODY had: `OptNum unify None` must consult the
	// disjunct node's alternatives before None's self-only rule, exactly
	// as the disjunct fold preceded the None fold when the name
	// evaluated to the DisjunctInfo body (the Stage 2 flip,
	// design/legacy/TYPE-REPRESENTATION.1.ignore). One side only — a pair of
	// constraint nodes keeps the table order.
	aCons := IsBareTypeNode(&a) && HasConstraintUnify(&a)
	bCons := IsBareTypeNode(&b) && HasConstraintUnify(&b)
	if aCons != bCons {
		if v, err, hit := dispatchUnifier(a, b, u); hit {
			return v, err
		}
	}

	for i := range unifyFolds {
		f := &unifyFolds[i]
		if f.ruling(a, sa) {
			return f.kind.fold(a, b, u)
		}
		if f.ruling(b, sb) {
			return f.kind.fold(b, a, u)
		}
	}

	// Behavior-driven dispatch: walk the LCA of the two operand types
	// looking for a Unifier capability. The first non-opt-out Unifier
	// owns the result — same pattern CompareValues uses for Comparer.
	// Predicate types and refine-with-clause types auto-install
	// Unifiers (see core_type.go::InstallType) so narrowing into a
	// constrained type checks the constraint; external plugin types
	// and `behave unify/q` user installs also flow through here.
	if v, err, hit := dispatchUnifier(a, b, u); hit {
		return v, err
	}

	// Bare Node type literal: the abstract family root. A concrete
	// container would otherwise route to its family handler below,
	// which doesn't know the Node literal and would reject the pair —
	// breaking lattice transitivity (`{} is Map` is true and Map is a
	// child of Node, so `{} is Node` must be true too). Delegate to
	// the family handler with the corresponding family literal so the
	// per-family rules (Record/Table exclusions, Options projection)
	// stay in one place.
	aNodeLit := sa == ShapeTypeLiteral && denotedType(a).Equal(TNode)
	bNodeLit := sb == ShapeTypeLiteral && denotedType(b).Equal(TNode)
	if aNodeLit || bNodeLit {
		if aNodeLit && bNodeLit {
			return a, nil
		}
		other, so := b, sb
		if bNodeLit {
			other, so = a, sa
		}
		if IsMapShape(so) {
			return unifyMapFamily(NewTypeLiteral(TMap), ShapeTypeLiteral, other, so, u)
		}
		if IsListShape(so) {
			return unifyListFamily(NewTypeLiteral(TList), ShapeTypeLiteral, other, so, u)
		}
		// Node vs a narrower node-family type literal (Map, List,
		// FlexMap, FlexList, …) — the narrower literal wins.
		if so == ShapeTypeLiteral && denotedType(other).ConformsTo(TNode) {
			return other, nil
		}
		return Value{}, unifyFail("Node type literal needs a node-family value", a, b)
	}

	// Family handlers — any side in the family routes to that family's
	// owner, which canonicalizes argument order internally. A bare
	// type literal whose denoted type is List/Map also routes to the
	// corresponding family (e.g. `List unify [1,2]`).
	// nodeFamily folds the Flex literals into their family: a bare
	// `FlexList` / `FlexMap` literal routes to the same family handler,
	// which applies the nominal-subtype rule internally.
	aListLit := sa == ShapeTypeLiteral && nodeFamily(denotedType(a)).Equal(TList)
	bListLit := sb == ShapeTypeLiteral && nodeFamily(denotedType(b)).Equal(TList)
	if IsListShape(sa) || IsListShape(sb) || aListLit || bListLit {
		return unifyListFamily(a, sa, b, sb, u)
	}
	aMapLit := sa == ShapeTypeLiteral && nodeFamily(denotedType(a)).Equal(TMap)
	bMapLit := sb == ShapeTypeLiteral && nodeFamily(denotedType(b)).Equal(TMap)
	if IsMapShape(sa) || IsMapShape(sb) || aMapLit || bMapLit {
		return unifyMapFamily(a, sa, b, sb, u)
	}
	if sa == ShapeDepScalar || sb == ShapeDepScalar {
		return unifyDepScalar(a, sa, b, sb)
	}
	if sa == ShapeFnUndef || sb == ShapeFnUndef {
		return unifyFnUndefShape(a, sa, b, sb, u)
	}

	// General narrowing: type-literal-vs-concrete, same-type literal
	// compare, subtype relation. Handled together because they're all
	// just "pick the narrower side if compatible". The compare is at the
	// chain's depth.
	return unifySameOrSubtypeAt(a, b, u.depth)
}

// unifyFold is one entry in the compound-type dispatch table consulted
// near the top of unifyInner. ruling reports whether a side is this
// rule's governing shape (by ValueShape, or by a payload predicate the
// Shape enum doesn't name — bounded type, surface, type parameter); kind
// names the rule, whose fold receives the ruling side first, the other
// side second, and the enclosing chain for the folds that recurse into
// unifyInner.
type unifyFold struct {
	ruling func(Value, ValueShape) bool
	kind   foldKind
}

// foldKind names a fold rule. The rules are called through a switch on
// it (fold), not as func values in the table: a chain handed to a func
// value escapes to the heap (matchRoute).
type foldKind uint8

const (
	foldBounded foldKind = iota
	foldDisjunct
	foldNegation
	foldSurface
	foldNever
	foldNone
	foldAbsent
	foldAny
	foldObject
	foldTypeParam
)

// fold runs the rule k names on the pair, the ruling side first.
func (k foldKind) fold(ruling, other Value, u *unifyChain) (Value, *UnifyError) {
	switch k {
	case foldBounded:
		return unifyBoundedType(ruling, other, u)
	case foldDisjunct:
		disj, _ := AsDisjunct(ruling)
		return unifyDisjunct(disj, other, u)
	case foldNegation:
		neg, _ := AsNegation(ruling)
		return unifyNegation(neg, other, u)
	case foldSurface:
		return unifySurface(ruling, other)
	case foldNever:
		return foldDegenRoot("never", ShapeNever, ruling, other)
	case foldNone:
		return foldNoneRoot(ruling, other)
	case foldAbsent:
		return foldDegenRoot("absent", ShapeAbsent, ruling, other)
	case foldAny:
		// Any yields the other (more specific) side.
		return other, nil
	case foldObject:
		return unifyObjectType(ruling, other, u)
	}
	return unifyTypeParam(ruling, typeParamLitNode(ruling), other, u)
}

// unifyFolds is the priority-ordered fold table. The order reproduces
// the historical if-chain exactly: bounded type leads (its payload
// must not reach a family handler), then the union/complement/surface
// compound folds, then the degenerate roots, then the object-type and
// type-parameter folds. Each fold's rationale lives on its handler.
var unifyFolds = []unifyFold{
	{func(v Value, _ ValueShape) bool { return IsBoundedType(v) }, foldBounded},
	{func(_ Value, s ValueShape) bool { return s == ShapeDisjunct }, foldDisjunct},
	{func(_ Value, s ValueShape) bool { return s == ShapeNegation }, foldNegation},
	{func(v Value, _ ValueShape) bool { return IsSurfaceType(v) }, foldSurface},
	{func(_ Value, s ValueShape) bool { return s == ShapeNever }, foldNever},
	{func(_ Value, s ValueShape) bool { return s == ShapeNone }, foldNone},
	{func(_ Value, s ValueShape) bool { return s == ShapeAbsent }, foldAbsent},
	{func(_ Value, s ValueShape) bool { return s == ShapeAny }, foldAny},
	{func(v Value, _ ValueShape) bool { return IsClassType(&v) }, foldObject},
	{func(v Value, _ ValueShape) bool { return isTypeParamLit(&v) }, foldTypeParam},
}

// foldNoneRoot is the None root's fold: none unifies with none — and
// with the Any side of a pair (NUR069). `Any` is the top of the value
// domain: `TNone.ConformsTo(TAny)` already holds, `none is Any` is
// true, and `make`'s bare-literal field rule admits none for an `Any`
// constraint (MakeFieldValueR's ConformsTo arm) — the unifier was the
// one boundary that read `Any` as "anything except none", which split
// a record's declared-`Any` field between construction (admitted) and
// every pattern walk (declined). The intersection is the none side (the
// narrower). Stated here, not in the Any fold, because None outranks
// Any in the fold order; Never and Absent keep their self-only rule —
// in particular the `?:T` optional-key machinery depends on
// `Unify(Any, Absent)` declining (an `Any` field is required, not
// optional).
func foldNoneRoot(ruling, other Value) (Value, *UnifyError) {
	if Shape(other) == ShapeAny {
		return ruling, nil
	}
	return foldDegenRoot("none", ShapeNone, ruling, other)
}

// foldDegenRoot is the self-only fold a degenerate root (Never, None,
// Absent) uses: the pair unifies iff the other side is the same root,
// otherwise it is a definitive mismatch. The ruling side is returned on
// success (both-root pairs yield the first-checked side, matching the
// prior `if sa == sb { return a }` rule).
func foldDegenRoot(name string, root ValueShape, ruling, other Value) (Value, *UnifyError) {
	if Shape(other) != root {
		return Value{}, unifyFail(name+" only unifies with "+name, ruling, other)
	}
	// Both sides denote this root. Return the concrete inhabitant when
	// exactly one side is concrete — matching the general type-literal-
	// vs-value convention (`unify Integer 5 → 5`, not `→ Integer`). The
	// value `none` unified against the `None` type literal must yield
	// `none`, so a membership test whose winning disjunct alternative is
	// the bare `None` literal (`none is (Integer tor None)`) sees a
	// result whose Parent matches the tested value rather than the None
	// root — without this the `is` handler's post-unify parent-equality
	// check wrongly rejected the match. Two literals (or two values)
	// keep the prior first-checked (`ruling`) side.
	if IsConcrete(&other) && !IsConcrete(&ruling) {
		return other, nil
	}
	return ruling, nil
}

// unifyObjectType admits the non-ObjectType side by Is-membership in
// the object type's minted node (see the fold in unifyInner). Two
// object types unify only when they are the same type (nominal —
// matching the Record/Options exclusivity rules). The membership walk
// (isR) is a step of the enclosing chain.
func unifyObjectType(a, b Value, u *unifyChain) (Value, *UnifyError) {
	ot, other := a, b
	if !IsClassType(&ot) {
		ot, other = b, a
	}
	oi, err := AsClassType(ot)
	if err != nil || oi.Type == nil {
		return Value{}, unifyFail("object type has no minted node (declare it with def)", a, b)
	}
	if IsClassType(&other) {
		ooi, oerr := AsClassType(other)
		if oerr == nil && ooi.ID == oi.ID {
			return ot, nil
		}
		return Value{}, unifyFail("distinct object types do not unify", a, b)
	}
	// A bare node literal: the class node itself (or a subclass node).
	if IsBareTypeNode(&other) {
		if (&other).ConformsTo(oi.Type) {
			return other, nil
		}
		return Value{}, unifyFail("type does not conform to the object type", a, b)
	}
	// Concrete instance or check-mode carrier: Is-membership via the
	// node's Behavior (subclass instances conform by ancestry).
	if isR(other, oi.Type, u) {
		return other, nil
	}
	return Value{}, unifyFail("value is not an instance of the object type", a, b)
}

// unifySameOrSubtype is the general scalar-narrowing fall-through. By
// the time we reach here both sides are non-list, non-map, non-disjunct,
// non-depscalar, non-fnundef — so it's just type-literal vs concrete
// or two values along the same scalar lattice chain.
func unifySameOrSubtype(a, b Value) (Value, *UnifyError) {
	return unifySameOrSubtypeAt(a, b, 0)
}

// unifySameOrSubtypeAt is unifySameOrSubtype for a pair depth levels inside
// a unification: the comparison of two literals of one type continues the
// chain's count (value_depth.go), so a pair the two walks reach together
// past MaxValueDepth is refused, as each walk alone refuses one.
func unifySameOrSubtypeAt(a, b Value, depth int) (Value, *UnifyError) {
	aType := denotedType(a)
	bType := denotedType(b)

	// Type literal unifies with any concrete whose type matches.
	if IsBareTypeNode(&a) && b.Data() != nil && bType.ConformsTo(aType) {
		return b, nil
	}
	if IsBareTypeNode(&b) && a.Data() != nil && aType.ConformsTo(bType) {
		return a, nil
	}

	// Same type → compare literal values. The comparison is the
	// unification's answer, so a pair too deep to compare is refused,
	// not "different".
	if aType.Equal(bType) {
		w := eqWalk{depthWalk: depthWalk{depth: depth}}
		eq, err := w.endStrict(w.valuesEqual(a, b))
		if err != nil {
			return Value{}, unifyRefused(a, b)
		}
		if eq {
			return a, nil
		}
		return Value{}, unifyFail("same type, different literal values", a, b)
	}

	// Subtype relation → narrower side wins.
	if aType.IsSubtypeOf(bType) {
		return a, nil
	}
	if bType.IsSubtypeOf(aType) {
		return b, nil
	}

	return Value{}, unifyFail("incompatible types", a, b)
}

// denotedType returns the lattice type the value denotes. For a bare
// type literal it is the node the literal is a copy of; for a carrier or
// concrete value it is the Parent. A Data==nil value with an empty ID
// is a manually-constructed `Value{Parent: T}` (used in tests as a
// stand-in for a value of type T); treat its Parent as the denoted
// type since &v has no lattice identity to compare against.
func denotedType(v Value) *Type {
	if IsBareTypeNode(&v) && IDOf(&v) != "" {
		return literalNode(&v)
	}
	return v.Parent()
}
