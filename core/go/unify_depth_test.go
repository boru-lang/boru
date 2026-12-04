package core

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"
	"testing"
)

// testChain is a unification chain for a test that calls one of the
// unifier's internal steps directly: armed with r (nil for unarmed), at
// depth 0, as UnifyExplainR starts one.
func testChain(r *Registry) *unifyChain { return &unifyChain{r: r} }

// The unifier counts its depth (NUR535): every step into the pair — an
// element, a field, a child type, an alternative, a negation's inner type, a
// type's body — is a level, and a pair nested past MaxValueDepth is refused
// with evaluation_limit, whole. Before it counted, `m unify m` over a flex
// map that holds itself ended the process with a Go stack overflow.

// isUnifyRefusal reports whether err is the unifier's refusal at the bound:
// the refusal of the pair, readable through the error chain.
func isUnifyRefusal(err *UnifyError) bool {
	if err == nil || !err.refused() {
		return false
	}
	var be *BoruError
	return errors.As(err, &be) && be.Code == "evaluation_limit" && err.Error() == valueTooDeepDetail
}

// depthPair is a pair the unifier is held to, made afresh at each call.
type depthPair struct {
	name string
	a, b func() Value
}

// depthStringList is the string "s" inside levels lists: a value of the
// shape of depthList that no rule over Integer admits.
func depthStringList(levels int) Value {
	return depthNest(levels, NewString("s"), func(v Value) Value { return NewList([]Value{v}) })
}

// depthBottom is what sits innermost in a value of nested lists.
func depthBottom(v Value) Value {
	for IsConcrete(&v) && v.Parent().Equal(TList) && !IsTypedList(&v) {
		l, err := AsList(v)
		if err != nil || l.Len() != 1 {
			return v
		}
		v = l.Get(0)
	}
	return v
}

// The deepest pairs a unification walks: the innermost level at the bound.
func TestUnifyAtTheBoundAnswers(t *testing.T) {
	r := x5reg(t)
	pairs := []depthPair{
		{"lists", func() Value { return depthList(MaxValueDepth) }, func() Value { return depthList(MaxValueDepth) }},
		{"maps", func() Value { return depthMap(MaxValueDepth) }, func() Value { return depthMap(MaxValueDepth) }},
		{"list type and list", func() Value { return depthListType(MaxValueDepth) }, func() Value { return depthList(MaxValueDepth) }},
		{"elements", func() Value { return depthXml(MaxValueDepth) }, func() Value { return depthXml(MaxValueDepth) }},
	}
	for _, p := range pairs {
		if depthRefused(func() {
			if _, err := UnifyExplainR(p.a(), p.b(), nil); err != nil {
				t.Errorf("%s at the bound: %v", p.name, err)
			}
			if _, err := UnifyExplainR(p.a(), p.b(), r); err != nil {
				t.Errorf("%s at the bound, armed: %v", p.name, err)
			}
		}) {
			t.Errorf("%s at the bound: a walk was refused", p.name)
		}
	}
	// At the bound a verdict is still the rule's: a list of strings is not
	// a list of integers.
	if _, err := UnifyExplainR(depthListType(MaxValueDepth), depthStringList(MaxValueDepth), nil); err == nil || err.refused() {
		t.Errorf("a string at the bound fails the integer type, not refused: %v", err)
	}
	// A disjunct reads the whole value it is handed, to tell a value from a
	// type (isPlainValue): at the bound it reads it through, and no
	// alternative admits a list.
	if _, err := UnifyExplainR(depthScalarAlts(), depthList(MaxValueDepth), nil); err == nil || err.refused() {
		t.Errorf("a list at the bound is no scalar alternative, not refused: %v", err)
	}
}

// depthScalarAlts is the disjunct (Integer tor String).
func depthScalarAlts() Value {
	return NewDisjunct([]Value{NewTypeLiteral(TInteger), NewTypeLiteral(TString)})
}

// A failure deep in a pair names the outermost levels of where it failed,
// and elides the rest: its path is not grown, a segment at a time, to the
// depth it unwound through.
func TestUnifyDeepFailureElidesItsPath(t *testing.T) {
	_, err := UnifyExplainR(depthListType(MaxValueDepth-1), depthStringList(MaxValueDepth-1), nil)
	if err == nil || err.refused() {
		t.Fatalf("a string at the bottom fails the integer type: %v", err)
	}
	if len(err.Path) != maxUnifyPath || err.Path[0] != "[0]" || err.Path[maxUnifyPath-1] != unifyPathElided {
		t.Errorf("the path keeps %d outermost segments and elides the rest, got %d: %v…", maxUnifyPath, len(err.Path), err.Path[:2])
	}
	// A shallow failure's path is whole.
	_, err = UnifyExplainR(depthListType(3), depthStringList(3), nil)
	if err == nil || strings.Join(err.Path, ".") != "[0].[0].[0]" {
		t.Errorf("a shallow failure keeps its whole path, got %v", err)
	}
}

// One level deeper, and the values that hold themselves: the unification is
// refused, with evaluation_limit, and the forms with no error answer false
// and count the refusal.
func TestUnifyPastTheBoundIsRefused(t *testing.T) {
	r := x5reg(t)
	pairs := []depthPair{
		{"lists", func() Value { return depthList(MaxValueDepth + 1) }, func() Value { return depthList(MaxValueDepth + 1) }},
		{"maps", func() Value { return depthMap(MaxValueDepth + 1) }, func() Value { return depthMap(MaxValueDepth + 1) }},
		{"list type and list", func() Value { return depthListType(MaxValueDepth + 1) }, func() Value { return depthList(MaxValueDepth + 1) }},
		{"elements", func() Value { return depthXml(MaxValueDepth + 1) }, func() Value { return depthXml(MaxValueDepth + 1) }},
		// An element compared by equality inside a list: the comparison
		// continues the unification's count, so the two are one bound.
		{"elements in lists", func() Value { return NewList([]Value{depthXml(MaxValueDepth)}) }, func() Value { return NewList([]Value{depthXml(MaxValueDepth)}) }},
		{"self-map", depthSelfMap, depthSelfMap},
		{"self-map with itself", func() Value { return selfMapOnce }, func() Value { return selfMapOnce }},
		{"self-map twice", depthSelfMapTwice, depthSelfMapTwice},
		{"self-list", depthSelfList, depthSelfList},
		{"map-list cycle", depthMapListCycle, depthMapListCycle},
		// The disjunct's read of the value it is handed is a walk of the
		// unification's: one level deeper, it is refused with the rest.
		{"disjunct and list", depthScalarAlts, func() Value { return depthList(MaxValueDepth + 1) }},
	}
	for _, p := range pairs {
		for _, reg := range []*Registry{nil, r} {
			if !depthRefused(func() {
				if _, err := UnifyExplainR(p.a(), p.b(), reg); !isUnifyRefusal(err) {
					t.Errorf("%s (armed %v): want the refusal, got %v", p.name, reg != nil, err)
				}
			}) {
				t.Errorf("%s (armed %v): the refusal was not counted", p.name, reg != nil)
			}
		}
		if !depthRefused(func() {
			if _, ok := Unify(p.a(), p.b()); ok {
				t.Errorf("%s: Unify must answer false for a refused pair", p.name)
			}
			if _, ok := UnifyR(p.a(), p.b(), r); ok {
				t.Errorf("%s: UnifyR must answer false for a refused pair", p.name)
			}
			if _, err := UnifyExplain(p.a(), p.b()); !isUnifyRefusal(err) {
				t.Errorf("%s: UnifyExplain must give the refusal, got %v", p.name, err)
			}
		}) {
			t.Errorf("%s: the lenient forms' refusals were not counted", p.name)
		}
	}
}

// selfMapOnce is one map that holds itself, unified with itself: the pair is
// the same value on both sides, as `m unify m` has it.
var selfMapOnce = depthSelfMap()

// A refusal is of the pair the unification was handed, not of a path inside
// it: a step that unwinds past the refusal may answer in a way that means
// nothing, so the whole answer is the refusal.
func TestUnifyRefusalIsOfThePair(t *testing.T) {
	a, b := NewList([]Value{NewInteger(1), depthList(MaxValueDepth)}), NewList([]Value{NewInteger(1), depthList(MaxValueDepth)})
	_, err := UnifyExplainR(a, b, nil)
	if !isUnifyRefusal(err) {
		t.Fatalf("want the refusal, got %v", err)
	}
	if len(err.Path) != 0 {
		t.Errorf("the refusal is of the pair, not of %v", err.Path)
	}
	// The pair is the one the unification started on (its words
	// resolved): two lists of two, each led by 1.
	for _, side := range []Value{err.A, err.B} {
		l, lerr := AsList(side)
		if lerr != nil || l.Len() != 2 {
			t.Fatalf("the refusal names the pair it was handed, got %v", side)
		}
		if n, _ := AsInteger(l.Get(0)); n != 1 {
			t.Errorf("the refusal names the pair it was handed, got %v", side)
		}
	}
	// The refusal unwraps to evaluation_limit; nil unwraps to nil.
	if !IsValueTooDeep(err) || !IsValueTooDeep(err.Unwrap()) {
		t.Errorf("the refusal must unwrap to evaluation_limit: %v", err.Unwrap())
	}
	var none *UnifyError
	if none.Unwrap() != nil || none.refused() {
		t.Error("a nil failure wraps nothing and is no refusal")
	}
	if plain := unifyFail("x", a, b); plain.refused() || plain.Unwrap() != nil || IsValueTooDeep(plain) {
		t.Error("a failure is not a refusal")
	}
	// A path keeps what the failure wraps.
	if !unifyRefused(a, b).withPath("[0]").refused() {
		t.Error("withPath must keep the wrapped refusal")
	}
}

// A negation admits what its inner type refuses, and its inner test is a
// step of the chain: a refused inner test is no answer, so the negation is
// refused, not admitted.
func TestUnifyNegationRefusalIsNotInverted(t *testing.T) {
	r := x5reg(t)
	deep := func() Value { return depthListType(MaxValueDepth + 1) }
	val := func() Value { return depthList(MaxValueDepth + 1) }

	if _, err := UnifyExplainR(NewNegation(deep()), val(), nil); !isUnifyRefusal(err) {
		t.Errorf("tnot D over a value too deep to test: want the refusal, got %v", err)
	}
	if negationAdmits(NegationInfo{Inner: deep()}, val()) {
		t.Error("the dispatch fast path must not admit a value the inner test refused")
	}
	// The inner type is a level of the pair: the inner test of a value at
	// the bound is past it, and refused.
	if _, err := UnifyExplainR(NewNegation(depthListType(MaxValueDepth)), depthStringList(MaxValueDepth), nil); !isUnifyRefusal(err) {
		t.Errorf("the inner test is a level in: want the refusal, got %v", err)
	}
	// One level short, the complement answers as the rule says.
	if negationAdmits(NegationInfo{Inner: depthListType(MaxValueDepth - 1)}, depthList(MaxValueDepth-1)) {
		t.Error("a member of the inner type is not admitted by its complement")
	}
	if !negationAdmits(NegationInfo{Inner: depthListType(MaxValueDepth - 1)}, depthStringList(MaxValueDepth-1)) {
		t.Error("a value outside the inner type is admitted by its complement")
	}
	if _, err := UnifyExplainR(NewNegation(depthListType(MaxValueDepth-1)), depthList(MaxValueDepth-1), nil); err == nil || err.refused() {
		t.Errorf("a member of the inner type fails its complement, without a refusal: %v", err)
	}

	// The named negation: Match, Unify and the chain.
	if err := InstallType(r, "DepthNot", NewNegation(deep())); err != nil {
		t.Fatalf("InstallType(DepthNot): %v", err)
	}
	def := r.LookupTypeName("DepthNot")
	n, ok := def.Behavior().(*NegationUnifier)
	if !ok {
		t.Fatalf("a negation carries a NegationUnifier, got %T", def.Behavior())
	}
	if n.Match(val(), def) {
		t.Error("Match must not admit a value the inner test refused")
	}
	if _, err := n.Unify(NewTypeLiteral(def), val(), r); !isUnifyRefusal(err) {
		t.Errorf("Unify: want the refusal, got %v", err)
	}
	if _, err := UnifyExplainR(NewTypeLiteral(def), val(), r); !isUnifyRefusal(err) {
		t.Errorf("the node in a unification: want the refusal, got %v", err)
	}
}

// A binding body is a level of the unification that reaches it: the body
// of a node in a typed list is unified two levels in.
func TestUnifyBindingBodyIsALevel(t *testing.T) {
	r := x5reg(t)
	install := func(name string, body Value) (*Type, *BindingBodyUnifier) {
		t.Helper()
		if err := InstallType(r, name, body); err != nil {
			t.Fatalf("InstallType(%s): %v", name, err)
		}
		def := r.LookupTypeName(name)
		bb, ok := def.Behavior().(*BindingBodyUnifier)
		if !ok {
			t.Fatalf("%s: a typed-list binding carries a BindingBodyUnifier, got %T", name, def.Behavior())
		}
		return def, bb
	}
	// The body is one level below the node: a value one less than the
	// bound deep is the deepest the node admits.
	okDef, okBB := install("DepthBodyOk", depthListType(MaxValueDepth-1))
	if _, err := okBB.Unify(NewTypeLiteral(okDef), depthList(MaxValueDepth-1), r); err != nil {
		t.Errorf("a body one level in, at the bound: %v", err)
	}
	if !okBB.Match(depthList(MaxValueDepth-1), okDef) {
		t.Error("Match at the bound must admit")
	}
	if _, err := okBB.Unify(NewTypeLiteral(okDef), depthStringList(MaxValueDepth-1), r); err == nil || err.refused() {
		t.Errorf("a non-member at the bound fails, and is not refused: %v", err)
	}
	deepDef, deepBB := install("DepthBodyDeep", depthListType(MaxValueDepth))
	if _, err := deepBB.Unify(NewTypeLiteral(deepDef), depthList(MaxValueDepth), r); !isUnifyRefusal(err) {
		t.Errorf("a body that takes the pair past the bound: want the refusal, got %v", err)
	}
	if deepBB.Match(depthList(MaxValueDepth), deepDef) {
		t.Error("Match must not admit a value its body was refused over")
	}
	if _, err := UnifyExplainR(NewTypeLiteral(deepDef), depthList(MaxValueDepth), r); !isUnifyRefusal(err) {
		t.Errorf("the node in a unification: want the refusal, got %v", err)
	}
}

// depthRefuseWord is a native that raises the refusal, as a predicate body
// that walked a value past the bound raises it.
const depthRefuseWord = "depth-refuse"

func depthRegisterRefuse(r *Registry) {
	r.Register(depthRefuseWord, Signature{
		Returns: []*Type{TBoolean},
		Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return nil, ValueTooDeep("")
		}),
	})
}

// depthRefusingPredicate is a predicate over Integer whose body raises the
// refusal.
func depthRefusingPredicate() Value {
	sig := Signature{
		Params:  []FnParam{{Name: "x", Type: TInteger}},
		Returns: []*Type{TBoolean},
		Impl:    Boru([]Value{NewWord(depthRefuseWord)}),
	}
	return MarkPredicateFn(NewValueRaw(TFunction, &FnDefInfo{Signatures: []Signature{sig}}))
}

// A predicate body is run on the engine, a leaf of the chain: when it is
// refused at the bound, the test was not decided, and the unification that
// asked it is refused — whether it asked through the predicate's Unify or
// through a membership question inside the chain (a type parameter's bound).
func TestUnifyPredicateRefusalStopsTheChain(t *testing.T) {
	r := x5reg(t)
	depthRegisterRefuse(r)
	if err := InstallType(r, "DepthPred", depthRefusingPredicate()); err != nil {
		t.Fatalf("InstallType(DepthPred): %v", err)
	}
	def := r.LookupTypeName("DepthPred")
	p, ok := def.Behavior().(*PredicateUnifier)
	if !ok {
		t.Fatalf("a predicate carries a PredicateUnifier, got %T", def.Behavior())
	}
	if _, err := UnifyExplainR(NewTypeLiteral(def), NewInteger(5), r); !isUnifyRefusal(err) {
		t.Errorf("the predicate's node: want the refusal, got %v", err)
	}
	if p.Match(NewInteger(5), def) {
		t.Error("Match must not admit what the body was refused over")
	}
	// A type parameter bounded by the predicate asks the membership
	// question inside the chain.
	pn := MintTypeParam(r, GenParam{Name: "T", HasBound: true, Bound: NewTypeLiteral(def)})
	if _, err := UnifyExplainR(NewTypeLiteral(pn), NewInteger(5), r); !isUnifyRefusal(err) {
		t.Errorf("T extends DepthPred: want the refusal, got %v", err)
	}
	// Gate 1 still answers before the body runs: a String is no member.
	if _, err := UnifyExplainR(NewTypeLiteral(pn), NewString("s"), r); err == nil || err.refused() {
		t.Errorf("a String fails the predicate's input type, not refused: %v", err)
	}
}

// matchDelegator is a Behavior from outside the kernel whose Match is the
// Behavior beneath it (MatchDelegating), as a `behave` wrapper's is.
type matchDelegator struct{ to TypeBehavior }

func (d matchDelegator) Match(v Value, t *Type) bool    { return d.to.Match(v, t) }
func (d matchDelegator) Format(v Value) string          { return d.to.Format(v) }
func (d matchDelegator) Equal(a, b Value) bool          { return d.to.Equal(a, b) }
func (d matchDelegator) DelegatesMatchTo() TypeBehavior { return d.to }

// A type parameter's bound is a membership question asked inside the
// unification (isR): each kernel Behavior whose Match walks a value is run
// on the chain (matchRoute), so a bound too deep to decide refuses the
// unification instead of answering that the value is no member.
func TestUnifyBoundMembershipIsAStepOfTheChain(t *testing.T) {
	r := x5reg(t)
	deepType := func() Value { return depthListType(MaxValueDepth + 1) }
	val := func() Value { return depthList(MaxValueDepth + 1) }
	node := func(name string, body Value) *Type {
		t.Helper()
		if err := InstallType(r, name, body); err != nil {
			t.Fatalf("InstallType(%s): %v", name, err)
		}
		return r.LookupTypeName(name)
	}
	negation := node("DepthBoundNot", NewNegation(deepType()))
	binding := node("DepthBoundBody", deepType())

	// A named fn shape whose parameter pattern nests past the bound: the
	// signature rule's pattern unify is the chain's.
	specPat := deepType()
	fnPat := deepType()
	spec := FnSigSpec{Params: []FnParam{{Name: "xs", Type: TList, Pattern: &specPat}}, Returns: []*Type{TBoolean}}
	shape := MintTestType("FunctionSignature/DepthBoundShape")
	installFnUndefUnifier(shape, []FnSigSpec{spec}, "DepthBoundShape")
	fn := fnValueWith("deep", []FnParam{{Name: "xs", Type: TList, Pattern: &fnPat}}, []*Type{TBoolean})

	// A `behave`-style wrapper over the negation: the walk reads through
	// it to the Behavior it delegates its Match to.
	wrapped := MintTestType("Ideal/DepthBoundWrapped")
	wrapped.ensureTMeta().Behavior = matchDelegator{to: negation.Behavior()}

	depthRegisterRefuse(r)
	pred := node("DepthBoundPred", depthRefusingPredicate())

	cases := []struct {
		name  string
		bound *Type
		cand  Value
	}{
		{"negation", negation, val()},
		{"binding body", binding, val()},
		{"fn shape", shape, fn},
		{"delegating wrapper", wrapped, val()},
		{"predicate", pred, NewInteger(5)},
	}
	for _, c := range cases {
		pn := MintTypeParam(r, GenParam{Name: "T", HasBound: true, Bound: NewTypeLiteral(c.bound)})
		if !depthRefused(func() {
			if _, err := UnifyExplainR(NewTypeLiteral(pn), c.cand, r); !isUnifyRefusal(err) {
				t.Errorf("T extends %s: want the refusal, got %v", c.name, err)
			}
		}) && c.name != "predicate" {
			t.Errorf("T extends %s: the refusal was not counted", c.name)
		}
	}

	// At the bound the same questions answer, each as its rule says.
	okNeg := node("DepthBoundNotOk", NewNegation(depthListType(MaxValueDepth-2)))
	pn := MintTypeParam(r, GenParam{Name: "T", HasBound: true, Bound: NewTypeLiteral(okNeg)})
	if _, err := UnifyExplainR(NewTypeLiteral(pn), depthStringList(MaxValueDepth-2), r); err != nil {
		t.Errorf("T extends (tnot D) admits a non-member of D at the bound: %v", err)
	}
	if _, err := UnifyExplainR(NewTypeLiteral(pn), depthList(MaxValueDepth-2), r); err == nil || err.refused() {
		t.Errorf("T extends (tnot D) declines a member of D at the bound, without a refusal: %v", err)
	}
}

// unifyDelegator is a Behavior from outside the kernel whose Unify is the
// Behavior beneath it (UnifyDelegating), as `behave`'s wrapper is wherever
// no unify body runs. leaf says it is not: its Unify is a rule of its own,
// which starts a unification of its own.
type unifyDelegator struct {
	to   TypeBehavior
	leaf bool
}

func (d unifyDelegator) Match(v Value, t *Type) bool { return d.to.Match(v, t) }
func (d unifyDelegator) Format(v Value) string       { return d.to.Format(v) }
func (d unifyDelegator) Equal(a, b Value) bool       { return d.to.Equal(a, b) }
func (d unifyDelegator) Unify(a, b Value, r *Registry) (Value, *UnifyError) {
	return d.to.(Unifier).Unify(a, b, r)
}
func (d unifyDelegator) DelegatesUnifyTo() TypeBehavior {
	if d.leaf {
		return nil
	}
	return d.to
}
func (unifyDelegator) ContentMembership() {}

// A wrapper whose Unify is a kernel rule's is read through: the rule runs
// as a step of the unification that reached it, on its count. A Unifier of
// its own is a leaf, which counts from nothing.
func TestUnifyFollowsUnifyDelegation(t *testing.T) {
	r := x5reg(t)
	// A node whose body is a list type N deep, in a typed list: the body
	// is unified two levels into the pair, so its innermost level is at
	// N+2 on the chain's count.
	n := MaxValueDepth - 1
	if err := InstallType(r, "DepthDelegated", depthListType(n)); err != nil {
		t.Fatalf("InstallType: %v", err)
	}
	inner := r.LookupTypeName("DepthDelegated").Behavior()
	if _, ok := inner.(*BindingBodyUnifier); !ok {
		t.Fatalf("want a BindingBodyUnifier, got %T", inner)
	}
	stepNode := MintTestType("Ideal/DepthDelegatedStep")
	stepNode.ensureTMeta().Behavior = unifyDelegator{to: inner}
	leafNode := MintTestType("Ideal/DepthDelegatedLeaf")
	leafNode.ensureTMeta().Behavior = unifyDelegator{to: inner, leaf: true}

	if x, ok := unifierOf(stepNode.Behavior()); !ok || x != inner.(Unifier) {
		t.Fatalf("unifierOf must read through the delegation to the kernel rule, got %T", x)
	}
	if x, ok := unifierOf(leafNode.Behavior()); !ok || x != (unifyDelegator{to: inner, leaf: true}) {
		t.Fatalf("a wrapper that delegates nothing is its own Unifier, got %T", x)
	}

	val := NewList([]Value{depthList(n)})
	if _, err := UnifyExplainR(NewTypedList(NewTypeLiteral(stepNode)), val, r); !isUnifyRefusal(err) {
		t.Errorf("the delegated rule is a step on the chain's count: want the refusal, got %v", err)
	}
	if _, err := UnifyExplainR(NewTypedList(NewTypeLiteral(leafNode)), val, r); err != nil {
		t.Errorf("a leaf counts from nothing, and the pair is inside its bound: %v", err)
	}
	shallow := NewList([]Value{depthList(n - 1)})
	if _, err := UnifyExplainR(NewTypedList(NewTypeLiteral(stepNode)), shallow, r); err == nil {
		t.Error("a list one level short of the body's type is no member")
	} else if err.refused() {
		t.Errorf("a list one level short is declined, not refused: %v", err)
	}
}

// hostRefuser is a host's Unifier: one whose rule ran something that was
// refused at the bound, and says so in its failure's Err.
type hostRefuser struct{ refuse bool }

func (hostRefuser) Match(Value, *Type) bool { return true }
func (hostRefuser) Format(Value) string     { return "<host>" }
func (hostRefuser) Equal(_, _ Value) bool   { return false }
func (h hostRefuser) Unify(a, b Value, _ *Registry) (Value, *UnifyError) {
	if h.refuse {
		return Value{}, &UnifyError{Reason: "the host's walk was refused", A: a, B: b, Err: ValueTooDeep("")}
	}
	return Value{}, unifyFail("the host declines", a, b)
}

// A Unifier from outside the kernel that fails because something it ran was
// refused stops the chain: the unification that reached it is refused, not
// failed at a path.
func TestUnifyLeafRefusalStopsTheChain(t *testing.T) {
	refusing := MintTestType("Ideal/DepthHostRefuses")
	refusing.ensureTMeta().Behavior = hostRefuser{refuse: true}
	declining := MintTestType("Ideal/DepthHostDeclines")
	declining.ensureTMeta().Behavior = hostRefuser{}

	pair := NewList([]Value{NewInteger(5), NewInteger(6)})
	if _, err := UnifyExplainR(NewTypedList(NewTypeLiteral(refusing)), pair, nil); !isUnifyRefusal(err) {
		t.Errorf("a host's refusal stops the chain: want the refusal, got %v", err)
	}
	if _, err := UnifyExplainR(NewTypeLiteral(refusing), NewInteger(5), nil); !isUnifyRefusal(err) {
		t.Errorf("a host's refusal at the top: want the refusal, got %v", err)
	}
	_, err := UnifyExplainR(NewTypedList(NewTypeLiteral(declining)), pair, nil)
	if err == nil || err.refused() {
		t.Fatalf("a host that declines fails the unification, without a refusal: %v", err)
	}
	if len(err.Path) == 0 {
		t.Error("a failure inside the list names where it failed")
	}
}

// The intersection walks the pair — a disjunct's alternatives, a map's
// values, the unification it falls back to — on one count: past the bound
// the form with no error answers Never, and the strict form, and the words
// built on it, give the refusal.
func TestTandAtTheBound(t *testing.T) {
	deepType := func() Value { return depthListType(MaxValueDepth + 1) }
	pairs := []depthPair{
		{"self-map", depthSelfMap, depthSelfMap},
		{"maps", func() Value { return depthMap(MaxValueDepth + 1) }, func() Value { return depthMap(MaxValueDepth + 1) }},
		{"list types", deepType, deepType},
		// The first pair of alternatives is refused; the walk is over, and
		// the pairs after it are not taken.
		{"alternatives", func() Value { return NewDisjunct([]Value{deepType(), NewTypeLiteral(TString)}) },
			func() Value { return NewDisjunct([]Value{deepType(), NewTypeLiteral(TBoolean)}) }},
	}
	for _, p := range pairs {
		if !depthRefused(func() {
			if got := TandValues(p.a(), p.b()); !IsNeverShape(got) {
				t.Errorf("%s: TandValues answers Never past the bound, got %v", p.name, got)
			}
		}) {
			t.Errorf("%s: the refusal was not counted", p.name)
		}
		if _, err := TandValuesStrict(p.a(), p.b()); !IsValueTooDeep(err) {
			t.Errorf("%s: TandValuesStrict gives the refusal, got %v", p.name, err)
		}
		if _, err := TandHandler([]Value{p.b(), p.a()}, nil, nil, nil); !IsValueTooDeep(err) {
			t.Errorf("%s: tand raises the refusal, got %v", p.name, err)
		}
	}
	// At the bound the intersection is computed.
	meet, err := TandValuesStrict(depthMap(MaxValueDepth), depthMap(MaxValueDepth))
	if err != nil || !DeepEqual(meet, depthMap(MaxValueDepth)) {
		t.Errorf("maps at the bound intersect to themselves: %v %v", meet, err)
	}
	if got := TandValues(depthListType(MaxValueDepth), depthListType(MaxValueDepth)); IsNeverShape(got) {
		t.Error("list types at the bound intersect")
	}

	// The check pass's forms know nothing of a refused result.
	carrier := func(out []Value) bool {
		return len(out) == 1 && out[0].Carrier() && out[0].Parent().Equal(TAny)
	}
	if out := TandReturnsFn([]Value{deepType(), deepType()}, nil); !carrier(out) {
		t.Errorf("TandReturnsFn over a refused pair: want an Any carrier, got %v", out)
	}
	negs := []Value{NewNegation(deepType()), NewNegation(deepType())}
	if out := TorReturnsFn(negs, nil); !carrier(out) {
		t.Errorf("TorReturnsFn over two refused complements: want an Any carrier, got %v", out)
	}
	// De Morgan: the union of two complements is the complement of the
	// intersection, which is refused.
	if _, err := TorHandler(negs, nil, nil, nil); !IsValueTooDeep(err) {
		t.Errorf("tor of two complements raises the refusal, got %v", err)
	}
	// (tnot Integer) tor (tnot Number) is tnot (Integer tand Number).
	okNegs := []Value{NewNegation(NewTypeLiteral(TInteger)), NewNegation(NewTypeLiteral(TNumber))}
	if out, err := TorHandler(okNegs, nil, nil, nil); err != nil || len(out) != 1 || !IsNegation(out[0]) {
		t.Errorf("tor of two shallow complements is a complement: %v %v", out, err)
	}
}

// The word-resolution prepass walks as deep as a unification can look and
// no further: a word past the bound is left as it is, and nothing is
// refused — a deep value whose deep part no rule reads unifies as any value
// does.
func TestResolveWordsDeepStopsAtTheBound(t *testing.T) {
	word := func(levels int) Value {
		return depthNest(levels, NewWord("true"), func(v Value) Value { return NewList([]Value{v}) })
	}
	if depthRefused(func() {
		at := depthBottom(ResolveWordsDeep(word(MaxValueDepth)))
		if b, err := AsBoolean(at); err != nil || !b {
			t.Errorf("a word at the bound resolves, got %v", at)
		}
		past := depthBottom(ResolveWordsDeep(word(MaxValueDepth + 1)))
		if !IsWord(&past) {
			t.Errorf("a word past the bound is left as it is, got %v", past)
		}
		// A list type matched against a value nested past the bound reads
		// only the list's top.
		if _, err := UnifyExplainR(NewTypeLiteral(TList), depthList(MaxValueDepth+5), nil); err != nil {
			t.Errorf("List admits a deep list without walking it: %v", err)
		}
	}) {
		t.Error("the prepass refused a walk")
	}
}

// make's field checks, and a type argument's bound, are words whose answer
// is the unification: a pair refused at the bound is the refusal, not a
// field that does not match.
func TestMakeAndBoundRefusals(t *testing.T) {
	r := x5reg(t)
	deepType := func() Value { return depthListType(MaxValueDepth + 1) }
	deepVal := func() Value { return depthList(MaxValueDepth + 1) }
	bare := func(err error) bool {
		be, ok := err.(*BoruError)
		return ok && IsValueTooDeep(be)
	}

	if _, err := MakeFieldValueR(deepVal(), deepType(), r); !bare(err) {
		t.Errorf("MakeFieldValueR: want the refusal, got %v", err)
	}
	if err := InstallType(r, "DepthField", deepType()); err != nil {
		t.Fatalf("InstallType: %v", err)
	}
	node := NewTypeLiteral(r.LookupTypeName("DepthField"))
	if _, err := MakeFieldValueR(deepVal(), node, r); !bare(err) {
		t.Errorf("MakeFieldValueR over a membership node: want the refusal, got %v", err)
	}
	if _, err := MakeClassFieldValue(deepVal(), deepType(), r); !bare(err) {
		t.Errorf("MakeClassFieldValue: want the refusal, got %v", err)
	}
	// The negatives: a value of the wrong shape is a field that does not
	// match, as before.
	if _, err := MakeFieldValueR(NewString("s"), deepType(), r); err == nil || IsValueTooDeep(err) {
		t.Errorf("a string for a list field fails, without a refusal: %v", err)
	}
	if _, err := MakeClassFieldValue(NewString("s"), deepType(), r); err == nil || IsValueTooDeep(err) {
		t.Errorf("a string for a list field fails, without a refusal: %v", err)
	}

	// A record and a table pass the refusal up as it is.
	fields := NewOrderedMap()
	fields.Set("a", deepType())
	rec := RecordTypeInfo{Fields: fields}
	src := NewOrderedMap()
	src.Set("a", deepVal())
	if _, err := MakeRecordR(rec, NewMap(src), false, r); !bare(err) {
		t.Errorf("MakeRecordR: want the refusal as it is, got %v", err)
	}
	if _, err := MakeRecordR(rec, NewList([]Value{deepVal()}), false, r); !bare(err) {
		t.Errorf("MakeRecordR, positional: want the refusal as it is, got %v", err)
	}
	tt := TableTypeInfo{Record: rec}
	if _, err := MakeTableR(tt, NewList([]Value{NewList([]Value{deepVal()})}), r); !bare(err) {
		t.Errorf("MakeTableR: want the refusal as it is, got %v", err)
	}
	if _, err := MakeTableR(tt, NewList([]Value{NewList([]Value{NewMap(src)})}), r); !bare(err) {
		t.Errorf("MakeTableR, named: want the refusal as it is, got %v", err)
	}
	// A field that does not match keeps its code and its row and field.
	bad := NewOrderedMap()
	bad.Set("a", NewString("s"))
	if _, err := MakeTableR(tt, NewList([]Value{NewList([]Value{NewMap(bad)})}), r); err == nil || IsValueTooDeep(err) ||
		!strings.Contains(err.Error(), `table row 0: field "a"`) {
		t.Errorf("a field that does not match names its row and field: %v", err)
	}

	// A type argument whose bound the unifier refuses to decide.
	info := &TypeSchemaInfo{
		Name:   "DepthSchema",
		Type:   r.Types.MintType("DepthSchema", TType),
		Params: []GenParam{{Name: "T", HasBound: true, Bound: deepType()}},
		Body:   NewTypeLiteral(TInteger),
	}
	// A value argument: the scan for a placeholder does not read into it,
	// so the bound is what meets the bound.
	if _, err := InstantiateSchema(r, info, []Value{deepVal()}); !bare(err) {
		t.Errorf("InstantiateSchema: want the refusal, got %v", err)
	}
	if _, err := InstantiateSchema(r, info, []Value{NewTypeLiteral(TString)}); err == nil || IsValueTooDeep(err) {
		t.Errorf("a type argument outside its bound is a constraint_violation: %v", err)
	}
}

// A unification of two scalars allocates nothing: its chain lives on the
// stack, which it does only while every call it is handed to is one the
// compiler can see through (matchRoute, unifyRoute, foldKind).
func TestUnifyChainDoesNotEscape(t *testing.T) {
	a, b := NewInteger(5), NewTypeLiteral(TInteger)
	if n := testing.AllocsPerRun(100, func() { _, _ = UnifyExplainR(a, b, nil) }); n != 0 {
		t.Errorf("a scalar unification allocated %v times", n)
	}
}

// The routes into the kernel's membership Behaviors name every Behavior
// that has a step form: a matchU the route does not name runs on a chain
// of its own, with a count from nothing, and a Behavior the route names
// without one does not compile. The same for unifyU.
func TestUnifyRoutesNameTheChainSteps(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read the package directory: %v", err)
	}
	fset := token.NewFileSet()
	steps := map[string][]string{}  // matchU / unifyU → the types with one
	routed := map[string][]string{} // matchRoute / unifyRoute → the types its switch names
	typeName := func(e ast.Expr) string {
		if star, ok := e.(*ast.StarExpr); ok {
			e = star.X
		}
		if id, ok := e.(*ast.Ident); ok {
			return id.Name
		}
		return ""
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range file.Decls {
			d, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if d.Recv != nil && len(d.Recv.List) == 1 {
				if d.Name.Name == "matchU" || d.Name.Name == "unifyU" {
					steps[d.Name.Name] = append(steps[d.Name.Name], typeName(d.Recv.List[0].Type))
				}
				continue
			}
			if d.Name.Name != "matchRoute" && d.Name.Name != "unifyRoute" {
				continue
			}
			ast.Inspect(d.Body, func(n ast.Node) bool {
				if cc, ok := n.(*ast.CaseClause); ok {
					for _, e := range cc.List {
						if tn := typeName(e); tn != "" {
							routed[d.Name.Name] = append(routed[d.Name.Name], tn)
						}
					}
				}
				return true
			})
		}
	}
	for step, route := range map[string]string{"matchU": "matchRoute", "unifyU": "unifyRoute"} {
		want, got := steps[step], routed[route]
		sort.Strings(want)
		sort.Strings(got)
		if len(want) < 4 {
			t.Fatalf("found %d %s methods (%v): the scan is not reading the package", len(want), step, want)
		}
		if strings.Join(want, " ") != strings.Join(got, " ") {
			t.Errorf("%s names %v; the package's %s methods are on %v", route, got, step, want)
		}
	}
}
