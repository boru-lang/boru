package core

// A dispatch asks the matcher more than which signature a call takes
// (NUR535). A word parked with the values it claimed is asked, at a
// statement boundary, whether it would run with them alone
// (commitBarrierForward). A word whose forward window closed is asked
// whether it runs on the stack or is curried for an outer word
// (curryOrStack). A fn value is matched over the stack (ExecFnDefSigStackMatch).
// A reach-read fn value is asked whether it would claim the token after it,
// which decides where a forward walk stops and whether an arrival is a call
// (ReachFnWouldClaim). A value call that finished collecting is asked
// whether a wider overload claims the next token (fnValueWouldWiden). Each
// answer changes what the program does, so a test the probe could not read
// to its end is no answer: the decision asking raises it at its word,
// before it acts.

import "testing"

// dp0Any is a match over any arity.
var dp0Any = WordInfo{ArgCount: -1}

// dp0Past is a list nested past MaxValueDepth; dp0Member is one a type over
// a list as deep reads to its end.
func dp0Past() Value   { return depthList(MaxValueDepth + 1) }
func dp0Member() Value { return depthList(MaxValueDepth - 1) }

// dp0Types installs the type whose test of dp0Past is refused, and the one
// whose test of dp0Member reads to the bound and answers yes.
func dp0Types(t *testing.T, r *Registry, name string) (deep, edge *Type) {
	t.Helper()
	return installDeepType(t, r, name, dp0Past()), installDeepType(t, r, name+"Edge", dp0Member())
}

// dp0Engine is an engine over r, its tape vals and its pointer at p.
func dp0Engine(r *Registry, vals []Value, p int) *Engine {
	e := NewTop(r)
	e.Tape = NewTape(vals, StackHeadroom)
	e.Pointer = p
	return e
}

// dp0At places v's token at row 1, column 1 of the source name.
func dp0At(v Value, name string) Value {
	setPosRef(&v, newPosition(SrcPos{Row: 1, Col: 1, Src: name}))
	return v
}

// dp0Refused asserts err is the refusal at word's token, row 1 column 1,
// and that a refusal was counted since before.
func dp0Refused(t *testing.T, what, word string, before uint64, err error) {
	t.Helper()
	be, ok := err.(*BoruError)
	if !IsValueTooDeep(err) || !ok || be.Row != 1 || be.Col != 1 || be.Src != word {
		t.Errorf("%s: %#v, want the refusal at %s", what, err, word)
	}
	if ValueDepthRefusals() == before {
		t.Errorf("%s: no refusal counted", what)
	}
}

// dp0Probe runs probe inside a decision's match and reports its answer and
// whether a test it asked was refused.
func dp0Probe(e *Engine, probe func() bool) (answer, refused bool) {
	held := e.beginMatch()
	answer = probe()
	return answer, e.endMatch(held)
}

// The positional match fails closed: a refused test is no match, not a no
// that hands the call to the signature after it.
func TestMatchSignatureRefusesPastBound(t *testing.T) {
	r := covRegistry(t, nil)
	deep, edge := dp0Types(t, r, "Dp0Pos")
	sigs := []Signature{dd0Sig(deep, nil, dd0Deny), dd0Sig(TAny, nil, dd0Allow)}
	if m := MatchSignature(sigs, []Value{dp0Past()}, dp0Any); m != nil {
		t.Errorf("a refused test took %v, want no match", m.Sig.Params[0].Type)
	}
	// A string the typed test tells apart at its tag takes the catch-all,
	// and a member at the bound the typed overload, with no refusal.
	if m := MatchSignature(sigs, []Value{NewString("s")}, dp0Any); m == nil || m.Sig != &sigs[1] {
		t.Errorf("a string: %v, want the catch-all", m)
	}
	before := ValueDepthRefusals()
	edged := []Signature{dd0Sig(edge, nil, dd0Deny), dd0Sig(TAny, nil, dd0Allow)}
	if m := MatchSignature(edged, []Value{dp0Member()}, dp0Any); m == nil || m.Sig != &edged[0] {
		t.Errorf("a member at the bound: %v, want the typed overload", m)
	}
	if n := ValueDepthRefusals() - before; n != 0 {
		t.Errorf("%d refusals counted reading to the bound, want 0", n)
	}
	// A signature tried first that matches is the answer: the refused one
	// after it is never tried.
	first := []Signature{dd0Sig(TList, nil, dd0Allow), dd0Sig(deep, nil, dd0Deny)}
	if m := MatchSignature(first, []Value{dp0Past()}, dp0Any); m == nil || m.Sig != &first[0] {
		t.Errorf("a match tried first: %v, want it", m)
	}
	// A pattern is refused as a type is: a list pattern (a unification) and
	// a map shape (an open unification).
	shape := func(v Value) Value {
		m := NewOrderedMap()
		m.Set("k", v)
		return NewMap(m)
	}
	listPat, mapPat := dp0Past(), shape(dp0Past())
	for name, c := range map[string]struct {
		sigs []Signature
		arg  Value
	}{
		"a list pattern": {[]Signature{dd0Sig(TList, &listPat, dd0Deny), dd0Sig(TAny, nil, dd0Allow)}, dp0Past()},
		"a map shape":    {[]Signature{dd0Sig(TMap, &mapPat, dd0Deny), dd0Sig(TAny, nil, dd0Allow)}, shape(dp0Past())},
	} {
		if m := MatchSignature(c.sigs, []Value{c.arg}, dp0Any); m != nil {
			t.Errorf("%s: took %v, want no match", name, m.Sig.Params[0].Type)
		}
	}
	// FlexibleMatch is a test with no decision behind it: a refused test
	// is a no.
	if _, ok := FlexibleMatch([]Value{dp0Past()}, &sigs[0]); ok {
		t.Error("FlexibleMatch took a value its test could not read")
	}
}

// The registry's call by name: Match answers no match for a refusal, and
// MatchStrict tells the refusal apart as the error it is.
func TestRegistryMatchStrictRefusesPastBound(t *testing.T) {
	r := covRegistry(t, nil)
	deep, _ := dp0Types(t, r, "Dp0Reg")
	InstallFnDef(r, "dp0reg", FnDefInfo{Name: "dp0reg", Signatures: []Signature{
		dd0Sig(deep, nil, dd0Deny), dd0Sig(TAny, nil, dd0Allow)}})
	before := ValueDepthRefusals()
	m, err := r.MatchStrict("dp0reg", []Value{dp0Past()}, dp0Any)
	if be, ok := err.(*BoruError); m != nil || !IsValueTooDeep(err) || !ok || be.Src != "dp0reg" {
		t.Errorf("MatchStrict past the bound: %v, %#v; want the refusal at dp0reg", m, err)
	}
	if ValueDepthRefusals() == before {
		t.Error("MatchStrict: no refusal counted")
	}
	if m := r.Match("dp0reg", []Value{dp0Past()}, dp0Any); m != nil {
		t.Errorf("Match past the bound took %v, want no match", m.Sig.Params[0].Type)
	}
	// A string takes the catch-all, and a word with no definition answers
	// nothing, with no error either way.
	if m, err := r.MatchStrict("dp0reg", []Value{NewString("s")}, dp0Any); err != nil || m == nil || !m.Sig.Params[0].Type.Equal(TAny) {
		t.Errorf("MatchStrict over a string: %v, %v; want the catch-all", m, err)
	}
	if m, err := r.MatchStrict("dp0none", []Value{dp0Past()}, dp0Any); m != nil || err != nil {
		t.Errorf("MatchStrict of an undefined word: %v, %v; want nothing", m, err)
	}
}

// A word parked with the value it claimed is asked at a statement boundary
// whether it would run with that value alone: it commits now, or waits for
// the next statement's value.
func TestCommitBarrierRefusesPastBound(t *testing.T) {
	r := covRegistry(t, nil)
	deep, edge := dp0Types(t, r, "Dp0Park")
	pair := Signature{Params: []FnParam{{Name: "p", Type: TAny}, {Name: "q", Type: TAny}}, Returns: []*Type{TString},
		Impl: Boru([]Value{dd0Allow}), BarrierPos: BarrierAllForward}
	park := dd0Word(r, "dp0park", dd0Sig(deep, nil, dd0Deny), pair)
	parkOk := dd0Word(r, "dp0parkok", dd0Sig(edge, nil, dd0Deny), pair)
	parked := func(word Value, claimed Value) *Engine {
		w, _ := AsWord(&word)
		return dp0Engine(r, []Value{fwdMarker(w.Name, 2, 1, 0), claimed, word}, 3)
	}
	before := ValueDepthRefusals()
	committed, err := parked(park, dp0Past()).commitBarrierForward()
	if committed {
		t.Error("a refused probe committed the parked word")
	}
	dp0Refused(t, "the parked word's probe", "dp0park", before, err)
	// A member at the bound commits, as before; a value the one-parameter
	// overload tells apart leaves the word waiting.
	if !committedBarrier(t, parked(parkOk, dp0Member())) {
		t.Error("a member at the bound did not commit")
	}
	if committedBarrier(t, parked(park, NewString("s"))) {
		t.Error("a string committed the parked word")
	}
}

// A word whose forward window closed is asked whether it runs on the stack,
// or is curried for the outer word waiting on its result.
func TestCurryOrStackRefusesPastBound(t *testing.T) {
	r := covRegistry(t, nil)
	deep, edge := dp0Types(t, r, "Dp0Cur")
	// Native words, with no 0-arg fallback to take what their one
	// signature tells apart.
	native := func(name string, want *Type) Value {
		r.RegisterNativeFunc(NativeFunc{Name: name, Signatures: []Signature{{
			Args: []*Type{want}, Returns: []*Type{TString}, BarrierPos: -1,
			Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
				return []Value{dd0Deny}, nil
			}),
		}}})
		return dp0At(NewWord(name), name)
	}
	cur, curOk := native("dp0cur", deep), native("dp0curok", edge)
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	outer := func() Value { return NewForward(ForwardInfo{FuncName: "cmul", FuncIndex: 2}) }
	for name, tape := range map[string][]Value{
		"no outer word":    {dp0Past(), cur},
		"an outer forward": {outer(), dp0Past(), cur},
	} {
		before := ValueDepthRefusals()
		e := dp0Engine(r, tape, len(tape)-1)
		dp0Refused(t, "the closed window's probe, "+name, "dp0cur", before, e.curryOrStack(len(tape)-1, 1, 0))
	}
	// A pending word's window closes at the end of the input, and at a
	// paren's close: each asks the same probe.
	before := ValueDepthRefusals()
	e := dp0Engine(r, []Value{dp0Past(), cur, NewForward(ForwardInfo{FuncName: "dp0cur", FuncIndex: 1})}, 3)
	dp0Refused(t, "the end of the input", "dp0cur", before, e.resolveOrphanedForwards())
	before = ValueDepthRefusals()
	e = dp0Engine(r, []Value{NewOpenParen(), dp0Past(), cur,
		NewForward(ForwardInfo{FuncName: "dp0cur", FuncIndex: 2}), NewCloseParen()}, 4)
	dp0Refused(t, "a paren's close", "dp0cur", before, e.stepCloseParen(false, false))
	// Under an outer forward a member at the bound runs on the stack, and a
	// value the overload tells apart is curried, as before.
	e = dp0Engine(r, []Value{outer(), dp0Member(), curOk}, 2)
	if err := e.curryOrStack(2, 1, 0); err != nil || e.Pointer != 2 || e.Tape.Len() != 3 {
		t.Errorf("a member at the bound: %v, pointer %d, %d cells; want it run on the stack", err, e.Pointer, e.Tape.Len())
	}
	e = dp0Engine(r, []Value{outer(), NewString("s"), cur}, 2)
	if err := e.curryOrStack(2, 1, 0); err != nil || e.Tape.Len() != 2 || !e.Tape.At(1).Parent().Equal(TList) {
		t.Errorf("a string: %v, %d cells; want the word curried", err, e.Tape.Len())
	}
}

// A fn value matched over the stack raises a refusal at the value, before
// any signature runs.
func TestFnValueStackMatchRefusesPastBound(t *testing.T) {
	r := covRegistry(t, nil)
	deep, _ := dp0Types(t, r, "Dp0Fv")
	fd := FnDefInfo{Name: "dp0fv", Signatures: []Signature{dd0Sig(deep, nil, dd0Deny), dd0Sig(TAny, nil, dd0Allow)}}
	fnv := dp0At(NewFunction(fd), "dp0fv")
	before := ValueDepthRefusals()
	e := dp0Engine(r, []Value{dp0Past(), fnv}, 1)
	dp0Refused(t, "the fn value's stack match", "dp0fv", before, e.ExecFnDefSigStackMatch(1, &fd, []Value{dp0Past()}))
	// The selection stops at the refused signature: no later one is an
	// answer.
	var note refusalFlag
	if i, _ := stackMatchSigOn(&note, fd.Signatures, []Value{dp0Past()}); i != -1 || !note.on {
		t.Errorf("the selection past a refusal: %d, noted %v; want -1, noted", i, note.on)
	}
	// A string the typed test tells apart takes the catch-all.
	e = dp0Engine(r, []Value{NewString("s"), fnv}, 1)
	if err := e.ExecFnDefSigStackMatch(1, &fd, []Value{NewString("s")}); err != nil {
		t.Errorf("a string: %v, want the catch-all run", err)
	}
}

// A reach-read fn value's claim on the token after it is any signature's:
// one that claims it answers yes whatever another's test met, and where none
// claims it a refused test is the claim's answer.
func TestReachClaimRefusesPastBound(t *testing.T) {
	r := covRegistry(t, nil)
	deep, _ := dp0Types(t, r, "Dp0Reach")
	claimant := NewFunction(FnDefInfo{Name: "dp0r", Signatures: []Signature{{Args: []*Type{deep}, BarrierPos: -1}}})
	either := NewFunction(FnDefInfo{Name: "dp0e", Signatures: []Signature{
		{Args: []*Type{deep}, BarrierPos: -1}, {Args: []*Type{TList}, BarrierPos: -1}}})
	e := dp0Engine(r, []Value{dp0Past()}, 0)
	if claims, refused := dp0Probe(e, func() bool { return e.ReachFnWouldClaim(claimant, 0) }); claims || !refused {
		t.Errorf("a refused claim: claims %v, refused %v; want no claim, refused", claims, refused)
	}
	if claims, refused := dp0Probe(e, func() bool { return e.ReachFnWouldClaim(either, 0) }); !claims || refused {
		t.Errorf("another signature's claim: claims %v, refused %v; want the claim", claims, refused)
	}
	// The lenient form has no decision behind it: a refused claim is a no.
	if claims, refused := dp0Probe(e, func() bool { return ReachFnWouldClaimOn(e.Tape, e.Registry, claimant, 0) }); claims || refused {
		t.Errorf("the lenient claim: claims %v, refused %v; want a plain no", claims, refused)
	}
	// The call-head barrier asks the same claim of the token after the head.
	head := claimant
	SetReachGroup(&head, true)
	e = dp0Engine(r, []Value{head, dp0Past()}, 0)
	if stops, refused := dp0Probe(e, func() bool { return e.reachCallHeadBarrier(head, 0) }); stops || !refused {
		t.Errorf("the call-head barrier: stops %v, refused %v; want no stop, refused", stops, refused)
	}
	if stops, refused := dp0Probe(e, func() bool { return ReachCallHeadBarrierOn(e.Tape, e.Registry, head, 0) }); stops || refused {
		t.Errorf("the lenient barrier: stops %v, refused %v; want a plain no", stops, refused)
	}
	// The forward walk stops at a call head that claims the next token and
	// scans on past one that does not: a claim it could not read is raised
	// at the word whose walk asked.
	outer := dd0Word(r, "dp0outer", dd0Sig(TAny, nil, dd0Allow))
	walk := func(head, next Value) error {
		e := dp0Engine(r, []Value{outer, head, next}, 0)
		return e.resolveForwardArgs(r.Lookup("dp0outer"), WordInfo{Name: "dp0outer", ArgCount: -1})
	}
	before := ValueDepthRefusals()
	dp0Refused(t, "the forward walk's call-head stop", "dp0outer", before, walk(head, dp0Past()))
	stopper := either
	SetReachGroup(&stopper, true)
	for name, err := range map[string]error{
		"a head another signature makes a call": walk(stopper, dp0Past()),
		"a head that claims nothing":            walk(head, NewString("s")),
	} {
		if err != nil {
			t.Errorf("%s: %v, want the walk answered", name, err)
		}
	}
	// An arrival that is a reach-read fn is a call where it claims the next
	// token: a claim it could not read is raised at the parked word.
	sig := dd0Sig(TAny, nil, dd0Allow)
	take := dd0Word(r, "dp0take", sig)
	before = ValueDepthRefusals()
	e = dp0Engine(r, []Value{take,
		NewForward(ForwardInfo{FuncName: "dp0take", FuncIndex: 0, ExpectedArgs: 1, Sig: &sig}), head, dp0Past()}, 2)
	dp0Refused(t, "an arriving call head's claim", "dp0take", before, e.stepLiteral())
}

// A value call that finished collecting with its narrower overload is
// asked whether a wider one claims the next token: it widens, or seals.
func TestWidenRefusesPastBound(t *testing.T) {
	r := covRegistry(t, nil)
	deep, _ := dp0Types(t, r, "Dp0Wide")
	shallow := installDeepType(t, r, "Dp0WideOk", depthList(2))
	one := Signature{Params: []FnParam{{Name: "a", Type: TInteger}}, Returns: []*Type{TString},
		Impl: Boru([]Value{NewString("one")}), BarrierPos: BarrierAllForward}
	wide := func(want *Type) Value {
		two := Signature{Params: []FnParam{{Name: "p", Type: want}, {Name: "a", Type: TInteger}}, Returns: []*Type{TString},
			Impl: Boru([]Value{NewString("two")}), BarrierPos: BarrierAllForward}
		return dp0At(NewFunction(FnDefInfo{Name: "dp0wide", Signatures: []Signature{one, two}}), "dp0wide")
	}
	// The call collects forward with its one-argument overload; 1 arrives
	// at the pointer and completes it, and next follows.
	completing := func(fnv, next Value) *Engine {
		return dp0Engine(r, []Value{fnv,
			NewForward(ForwardInfo{FuncName: "dp0wide", FuncIndex: 0, ExpectedArgs: 1, Sig: &one}), NewInteger(1), next}, 2)
	}
	before := ValueDepthRefusals()
	e := completing(wide(deep), dp0Past())
	dp0Refused(t, "the widening test", "dp0wide", before, e.stepLiteral())
	if e.sealFnValue {
		t.Error("a refused widening test sealed the call")
	}
	// A token the wider overload tells apart at its first level seals the
	// call; one it takes keeps the collection open.
	e = completing(wide(deep), NewString("s"))
	if err := e.stepLiteral(); err != nil || !e.sealFnValue || e.sealFnValueIdx != 1 {
		t.Errorf("a string: %v, seal %v at %d; want the call sealed at 1", err, e.sealFnValue, e.sealFnValueIdx)
	}
	e = completing(wide(shallow), depthList(2))
	if err := e.stepLiteral(); err != nil || e.sealFnValue {
		t.Errorf("a member of the wider overload's type: %v, seal %v; want it widened", err, e.sealFnValue)
	}
}
