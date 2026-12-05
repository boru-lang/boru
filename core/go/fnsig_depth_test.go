package core

// A word that applies a function value — a callback, a handler, a
// predicate — chooses the signature it runs as a call would, by MatchFnSig
// (NUR535). A test of a signature tried before the first that admits the
// arguments, met by a value nested past MaxValueDepth, is no answer: the
// refused signature might have been the one, and a catch-all after it
// would take the value. MatchFnSig answers no signature for it, and
// MatchFnSigStrict raises it at the word that applies the function.

import "testing"

// fs0Fn is a function value named name over sigs.
func fs0Fn(name string, sigs ...Signature) Value {
	return NewFunction(FnDefInfo{Name: name, Signatures: sigs})
}

// fs0Shape is the map {k: v}.
func fs0Shape(v Value) Value {
	m := NewOrderedMap()
	m.Set("k", v)
	return NewMap(m)
}

func TestMatchFnSigRefusesPastBound(t *testing.T) {
	r := covRegistry(t, nil)
	deep, edge := dp0Types(t, r, "Fs0Pos")
	fn := fs0Fn("cb", dd0Sig(deep, nil, dd0Deny), dd0Sig(TAny, nil, dd0Allow))
	if sig := MatchFnSig(fn, []Value{dp0Past()}); sig != nil {
		t.Errorf("MatchFnSig: a refused test took %v, want no signature", sig.Params[0].Type)
	}
	before := ValueDepthRefusals()
	sig, err := MatchFnSigStrict(fn, []Value{dp0Past()}, "applier")
	if sig != nil || !IsValueTooDeep(err) {
		t.Errorf("MatchFnSigStrict: %v, %v; want the refusal", sig, err)
	}
	if be, ok := err.(*BoruError); !ok || be.Src != "applier" {
		t.Errorf("the refusal names %#v, want the applying word", err)
	}
	if ValueDepthRefusals() == before {
		t.Error("no refusal counted")
	}

	// A string the typed test tells apart at its tag takes the catch-all,
	// and a member at the bound the typed overload, with no refusal.
	own := fn.Data().(*FnDefInfo).OwnSigs()
	if sig, err := MatchFnSigStrict(fn, []Value{NewString("s")}, "applier"); err != nil || sig != &own[1] {
		t.Errorf("a string: %v, %v; want the catch-all", sig, err)
	}
	edged := fs0Fn("cb", dd0Sig(edge, nil, dd0Deny), dd0Sig(TAny, nil, dd0Allow))
	edgedOwn := edged.Data().(*FnDefInfo).OwnSigs()
	before = ValueDepthRefusals()
	if sig, err := MatchFnSigStrict(edged, []Value{dp0Member()}, "applier"); err != nil || sig != &edgedOwn[0] {
		t.Errorf("a member at the bound: %v, %v; want the typed overload", sig, err)
	}
	if n := ValueDepthRefusals() - before; n != 0 {
		t.Errorf("%d refusals counted reading to the bound, want 0", n)
	}

	// A signature tried first that admits the value is the answer: the
	// refused one after it is never tried.
	first := fs0Fn("cb", dd0Sig(TList, nil, dd0Allow), dd0Sig(deep, nil, dd0Deny))
	firstOwn := first.Data().(*FnDefInfo).OwnSigs()
	if sig, err := MatchFnSigStrict(first, []Value{dp0Past()}, "applier"); err != nil || sig != &firstOwn[0] {
		t.Errorf("a signature tried first: %v, %v; want it", sig, err)
	}
	// A signature of another arity is not tried, so its test is never
	// refused; a value that is no function has no signature and no refusal.
	wide := fs0Fn("cb", Signature{Params: []FnParam{{Name: "a", Type: deep}, {Name: "b", Type: TAny}},
		Returns: []*Type{TString}, Impl: Boru([]Value{dd0Deny}), BarrierPos: BarrierAllForward},
		dd0Sig(TAny, nil, dd0Allow))
	wideOwn := wide.Data().(*FnDefInfo).OwnSigs()
	if sig, err := MatchFnSigStrict(wide, []Value{dp0Past()}, "applier"); err != nil || sig != &wideOwn[1] {
		t.Errorf("another arity: %v, %v; want the one-parameter signature", sig, err)
	}
	if sig, err := MatchFnSigStrict(NewInteger(1), []Value{dp0Past()}, "applier"); sig != nil || err != nil {
		t.Errorf("no function: %v, %v; want neither", sig, err)
	}

	// A pattern is refused as a type is: a list pattern (a unification),
	// and a map shape over a map (an open unification).
	listPat, mapPat := dp0Past(), fs0Shape(dp0Past())
	for name, c := range map[string]struct {
		fn  Value
		arg Value
	}{
		"a list pattern": {fs0Fn("cb", dd0Sig(TList, &listPat, dd0Deny), dd0Sig(TAny, nil, dd0Allow)), dp0Past()},
		"a map shape":    {fs0Fn("cb", dd0Sig(TMap, &mapPat, dd0Deny), dd0Sig(TAny, nil, dd0Allow)), fs0Shape(dp0Past())},
	} {
		if sig := MatchFnSig(c.fn, []Value{c.arg}); sig != nil {
			t.Errorf("%s: MatchFnSig took %v, want no signature", name, sig.Params[0].Type)
		}
		if sig, err := MatchFnSigStrict(c.fn, []Value{c.arg}, "applier"); sig != nil || !IsValueTooDeep(err) {
			t.Errorf("%s: MatchFnSigStrict %v, %v; want the refusal", name, sig, err)
		}
	}
	// A pattern the value fails outright is no match, and the signature
	// after it is tried: a string is not the list.
	if sig, err := MatchFnSigStrict(fs0Fn("cb", dd0Sig(TAny, &listPat, dd0Deny), dd0Sig(TAny, nil, dd0Allow)),
		[]Value{NewString("s")}, "applier"); err != nil || sig == nil || sig.Params[0].Pattern != nil {
		t.Errorf("a pattern failed outright: %v, %v; want the catch-all", sig, err)
	}
}

// A matcher host is told apart by its type: the engine and the dispatch's
// pattern host over it note a refusal on the engine, a refusalFlag on
// itself, and anything else — nil among them — notes none.
func TestRefusalNoteOfHosts(t *testing.T) {
	e := NewTop(covRegistry(t, nil))
	var flag refusalFlag
	for name, c := range map[string]struct {
		h    any
		note *bool
	}{
		"the engine":           {e, &e.matchRefused},
		"the pattern host":     {patternDispatch{e}, &e.matchRefused},
		"a refusal flag":       {&flag, &flag.on},
		"nil":                  {nil, nil},
		"another kind of host": {e.Registry, nil},
	} {
		if got := refusalNoteOf(c.h); got != c.note {
			t.Errorf("%s: note %p, want %p", name, got, c.note)
		}
	}
	refuseOn(nil) // a host that notes nothing is told nothing
	if noted(nil) {
		t.Error("nil noted a refusal")
	}
	refuseOn(&flag)
	if !flag.on || !noted(&flag) {
		t.Error("a refusal flag was not told of the refusal")
	}
	refuseOn(patternDispatch{e})
	if !e.matchRefused || !noted(e) {
		t.Error("the engine was not told of its pattern host's refusal")
	}
}

// A predicate is applied to one value by the matcher a call takes: a
// signature tried first whose test was refused is the predicate's answer,
// not the next signature's (NUR535).
func TestRunPredicateRefusesPastBound(t *testing.T) {
	r := covRegistry(t, nil)
	deep, edge := dp0Types(t, r, "Fs0Pred")
	yes, no := NewBoolean(true), NewTypeLiteral(TNone)
	pred := func(typed *Type) Value {
		return fs0Fn("pred", dd0Sig(typed, nil, yes), dd0Sig(TAny, nil, no))
	}
	before := ValueDepthRefusals()
	_, matched, err := r.RunPredicate(pred(deep), dp0Past())
	if matched || !IsValueTooDeep(err) {
		t.Errorf("a refused signature: matched %v, %v; want the refusal", matched, err)
	}
	if be, ok := err.(*BoruError); !ok || be.Src != "pred" {
		t.Errorf("the refusal names %#v, want the predicate", err)
	}
	if ValueDepthRefusals() == before {
		t.Error("no refusal counted")
	}
	// A member at the bound runs the typed signature, and a string the
	// catch-all, which answers no member.
	if _, matched, err := r.RunPredicate(pred(edge), dp0Member()); err != nil || !matched {
		t.Errorf("a member at the bound: matched %v, %v; want a member", matched, err)
	}
	if _, matched, err := r.RunPredicate(pred(deep), NewString("s")); err != nil || matched {
		t.Errorf("a string: matched %v, %v; want no member", matched, err)
	}
}
