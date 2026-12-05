package core

// Negation (complement) types — the set-theoretic complement that
// closes the type algebra under Boolean operations alongside
// DisjunctInfo (union) and TandValues (intersection). A value satisfies
// `tnot Inner` iff it does NOT satisfy Inner.
//
// Two matching paths, mirroring unify_disjunct.go:
//
//   1. Anonymous constraint value (`5 is (tnot String)`): the negation
//      value is the RHS; Unify's negation fold dispatches here via
//      unifyNegation.
//   2. Named negation type (`def NotStr (tnot String); 5 is NotStr`):
//      InstallType attaches a negationUnifier Behavior carrying the
//      inner type, so every Is/Match call site consults the complement.

// unifyNegation admits val against `tnot Inner`. Asymmetric by design:
// neg is always the negation side. Returns val (the admitted value) on
// success, or a failure when val satisfies the negated inner type. The
// inner membership test is a step of the enclosing chain — and so a
// refusal there stops the chain, whatever this answers for it: the
// complement of a refused test is no answer either (unifyChain).
func unifyNegation(neg NegationInfo, val Value, u *unifyChain) (Value, *UnifyError) {
	// Any narrows to the negation constraint itself: Any tand (tnot T)
	// = tnot T (the top intersected with the complement is the
	// complement).
	if !IsConcrete(&val) && Shape(val) == ShapeAny {
		return NewNegation(neg.Inner), nil
	}

	// Concrete value: membership is exact. val satisfies `tnot Inner`
	// iff it does NOT unify with Inner. unifyInner carries the full
	// membership test — scalar subtyping, disjunct alternatives, nested
	// negation, DepScalar bounds — so a refined inner like (Integer gt
	// 0) is checked pointwise against the value.
	if IsConcrete(&val) {
		// The complement of a refinement over a bound the analysis pass
		// does not know: the refinement admits every value (depBoundCheck),
		// so its complement would refuse every value, and neither verdict
		// is the bound's. The pass admits, gradually; the run decides
		// (NUR308).
		if HasUnknownRefinement(neg.Inner) {
			return val, nil
		}
		if _, err := unifyInner(neg.Inner, val, u); err != nil {
			return val, nil
		}
		return Value{}, unifyFail("value satisfies the negated type", NewNegation(neg.Inner), val)
	}

	// Abstract operand (type literal / carrier): this is the type-level
	// intersection `val tand tnot Inner`. Unlike a concrete value, "val
	// unifies with Inner" only means their denotations *overlap*, not
	// that val ⊆ Inner — so the unify test would wrongly prove
	// emptiness for a supertype (e.g. Number tand tnot Integer). The
	// intersection is empty (Never) only when val is *wholly* contained
	// in Inner, which the lattice subtype check decides exactly for a
	// plain-type Inner. For a refined or compound Inner (DepScalar /
	// disjunct / negation) a plain abstract val is not wholly contained,
	// so admit it: boru has no positive representation for an exact set
	// difference, and admitting val is the sound over-approximation (it
	// never wrongly proves emptiness).
	// ConformsTo is the containment test (val is Inner or a descendant
	// of Inner — i.e. val ⊆ Inner), unlike the strict IsSubtypeOf which
	// excludes the equal case.
	if isPlainTypeRef(neg.Inner) && denotedType(val).ConformsTo(denotedType(neg.Inner)) {
		return Value{}, unifyFail("type is wholly contained in the negated type", NewNegation(neg.Inner), val)
	}
	return val, nil
}

// negationAdmits is unifyNegation as a unification of its own, for the
// negation fast path of signature dispatch (patternsOk and its twins): a
// value refused at the depth bound is not admitted, as Unify admits
// nothing it was refused.
func negationAdmits(neg NegationInfo, val Value) bool {
	return negationAdmitsOn(nil, neg, val)
}

// negationAdmitsOn is negationAdmits at a dispatch: an operand refused past
// MaxValueDepth is reported to the host h, which raises it (NUR535), and is
// a no here, as it is for negationAdmits, whose h is nil.
func negationAdmitsOn(h any, neg NegationInfo, val Value) bool {
	var u unifyChain
	_, err := unifyNegation(neg, val, &u)
	if u.over {
		refuseOn(h)
		return false
	}
	return err == nil
}

// isPlainTypeRef reports whether v denotes a plain lattice type — not a
// refinement (DepScalar), disjunct, or negation. For a plain Inner,
// lattice subtyping decides negation emptiness exactly; for a compound
// Inner it does not, and unifyNegation falls back to admitting the
// abstract operand.
func isPlainTypeRef(v Value) bool {
	return !v.IsDepScalar() && !IsDisjunct(&v) && !IsNegation(v)
}

// negationUnifier is the kernel-installed Behavior for named negation
// types — `def NotStr (tnot String)`. Like disjunctUnifier, it lives on
// the minted lattice node so every "is v a NotStr?" path consults the
// complement.
type NegationUnifier struct {
	behaviorWrapper
	inner    Value
	typeName string
}

// Match admits v iff v does not satisfy the inner type. A bare type
// literal (the type itself, not an inhabitant) passes through to the
// prev/Default walk — mirroring disjunctUnifier.
func (*NegationUnifier) ContentMembership() {}

func (n *NegationUnifier) Match(v Value, t *Type) bool {
	var u unifyChain
	return n.matchU(v, t, &u) && !u.over
}

// matchU is Match as a step of the enclosing unification: the
// complement walk is the chain's (see isR).
func (n *NegationUnifier) matchU(v Value, t *Type, u *unifyChain) bool {
	if IsBareTypeNode(&v) {
		return baseBehavior(n.prev).Match(v, t)
	}
	_, err := unifyNegation(NegationInfo{Inner: n.inner}, v, u)
	return err == nil
}

// Unify admits a concrete candidate iff it does NOT satisfy the inner
// type, yielding the candidate; a concrete member of the inner type
// fails definitively, and a type-level pair defers to the structural
// rule — the Unify capability every membership kind carries
// (design/legacy/TYPE-REPRESENTATION.1.ignore §N3).
func (n *NegationUnifier) Unify(a, b Value, r *Registry) (Value, *UnifyError) {
	u := unifyChain{r: r}
	v, err := n.unifyU(a, b, &u)
	return u.answer(a, b, v, err)
}

// unifyU is Unify as a step of the enclosing unification.
func (n *NegationUnifier) unifyU(a, b Value, u *unifyChain) (Value, *UnifyError) {
	// The complement rule decides whenever exactly one side IS this
	// negation's node — concrete, carrier, or type-level candidate
	// alike, exactly as the payload fold decided them for the body.
	aSelf := IsBareTypeNode(&a) && a.Behavior() == TypeBehavior(n)
	bSelf := IsBareTypeNode(&b) && b.Behavior() == TypeBehavior(n)
	if aSelf == bSelf {
		return unifySameOrSubtype(a, b)
	}
	candidate := a
	if aSelf {
		candidate = b
	}
	return unifyNegation(NegationInfo{Inner: n.inner}, candidate, u)
}

// installNegationUnifier attaches a negationUnifier to def, wrapping any
// existing Behavior. Called by InstallType when minting a negation type
// so the complement drives every Is/Match call site.
func installNegationUnifier(def *Type, inner Value, name string) {
	def.ensureTMeta().Behavior = &NegationUnifier{
		behaviorWrapper: behaviorWrapper{prev: def.Behavior()},
		inner:           inner,
		typeName:        name,
	}
}
