package core

// A dispatch that could not read a candidate's test to its end took the no
// and tried the next signature (NUR535): with a parameter whose type is a
// list nested past MaxValueDepth and an `Any` overload after it, a value as
// deep took the `Any` overload, which no shallow value of that type reaches.
// A refusal while a dispatch tests its candidates is the dispatch's answer:
// the word raises `evaluation_limit` at its own token, before it acts on the
// signature the match went on to take.

import "testing"

// dd0Deny and dd0Allow are a two-signature word's bodies: the typed
// overload answers deny, the catch-all allow.
var dd0Deny, dd0Allow = NewString("deny"), NewString("allow")

// dd0Says reports whether got is the string body answers.
func dd0Says(got, body Value) bool {
	g, gerr := AsString(got)
	b, berr := AsString(body)
	return gerr == nil && berr == nil && g == b
}

// dd0Sig is a one-parameter signature of type want, and pattern pat when
// it is not nil, whose body answers body.
func dd0Sig(want *Type, pat *Value, body Value) Signature {
	return Signature{Params: []FnParam{{Name: "p", Type: want, Pattern: pat}}, Returns: []*Type{TString},
		Impl: Boru([]Value{body}), BarrierPos: BarrierAllForward}
}

// dd0Word installs name over sigs and returns the word's token, placed at
// row 1, column 1.
func dd0Word(r *Registry, name string, sigs ...Signature) Value {
	InstallFnDef(r, name, FnDefInfo{Name: name, Signatures: sigs})
	w := NewWord(name)
	setPosRef(&w, newPosition(SrcPos{Row: 1, Col: 1, Src: name}))
	return w
}

// dd0Calls is a call of word over arg written forward, and on the stack.
func dd0Calls(word, arg Value) map[string][]Value {
	return map[string][]Value{"forward": {word, arg}, "stack": {arg, word}}
}

// dd0Answer runs the program and reports its one result.
func dd0Answer(t *testing.T, r *Registry, name string, prog []Value) Value {
	t.Helper()
	out, err := NewTop(r).Run(prog)
	if err != nil || len(out) != 1 {
		t.Fatalf("%s: %v, %v", name, out, err)
	}
	return out[0]
}

// dd0Lead runs the program and reports its first result: what the call
// answered, where a word after it adds another.
func dd0Lead(t *testing.T, r *Registry, name string, prog []Value) Value {
	t.Helper()
	out, err := NewTop(r).Run(prog)
	if err != nil || len(out) == 0 {
		t.Fatalf("%s: %v, %v", name, out, err)
	}
	return out[0]
}

// dd0Refused asserts the program is refused at the word's token.
func dd0Refused(t *testing.T, r *Registry, name string, prog []Value) {
	t.Helper()
	before := ValueDepthRefusals()
	_, err := NewTop(r).Run(prog)
	be, ok := err.(*BoruError)
	if !IsValueTooDeep(err) || !ok || be.Row != 1 || be.Col != 1 {
		t.Errorf("%s: %#v, want the refusal at the word", name, err)
	}
	if ValueDepthRefusals() == before {
		t.Errorf("%s: no refusal counted", name)
	}
}

func TestDispatchRefusedPastBound(t *testing.T) {
	r := covRegistry(t, nil)
	deep := installDeepType(t, r, "Dd0Deep", depthList(MaxValueDepth+1))
	check := dd0Word(r, "dd0check", dd0Sig(deep, nil, dd0Deny), dd0Sig(TAny, nil, dd0Allow))
	one := dd0Word(r, "dd0one", dd0Sig(deep, nil, dd0Deny))
	// Past the bound the typed overload's test is refused, and the word
	// raises the refusal: it neither takes the catch-all nor reports no
	// signature.
	for form, prog := range dd0Calls(check, depthList(MaxValueDepth+1)) {
		dd0Refused(t, r, "a catch-all after the typed overload, "+form, prog)
	}
	for form, prog := range dd0Calls(one, depthList(MaxValueDepth+1)) {
		dd0Refused(t, r, "the typed overload alone, "+form, prog)
	}
	// A value the test reads no further than its tag is answered: a
	// string is no deep list, and takes the catch-all.
	for form, prog := range dd0Calls(check, NewString("s")) {
		if got := dd0Answer(t, r, form, prog); !dd0Says(got, dd0Allow) {
			t.Errorf("a string, %s: %v, want allow", form, got)
		}
	}
	// A type read to its end answers either way: deny for a member, allow
	// for a value it tells apart. (A type's body is a level of the read, so
	// the deepest member it reads is one level short of the bound.)
	bound := installDeepType(t, r, "Dd0Bound", depthList(MaxValueDepth-1))
	edge := dd0Word(r, "dd0edge", dd0Sig(bound, nil, dd0Deny), dd0Sig(TAny, nil, dd0Allow))
	before := ValueDepthRefusals()
	for form, prog := range dd0Calls(edge, depthList(MaxValueDepth-1)) {
		if got := dd0Answer(t, r, form, prog); !dd0Says(got, dd0Deny) {
			t.Errorf("a member at the bound, %s: %v, want deny", form, got)
		}
	}
	for form, prog := range dd0Calls(edge, unionLeafList(MaxValueDepth-1, 2)) {
		if got := dd0Answer(t, r, form, prog); !dd0Says(got, dd0Allow) {
			t.Errorf("a value that differs at the bottom of the bound, %s: %v, want allow", form, got)
		}
	}
	if n := ValueDepthRefusals() - before; n != 0 {
		t.Errorf("%d refusals counted reading to the bound, want 0", n)
	}
}

// A pattern the match cannot read to its end is refused as a type is: a
// list pattern (a unification), a map shape (an open unification, asked of
// a stack argument), and a negation (the complement of a refused test is no
// answer either).
func TestDispatchPatternRefusedPastBound(t *testing.T) {
	r := covRegistry(t, nil)
	deep := installDeepType(t, r, "Dd0Neg", depthList(MaxValueDepth+1))
	listPat := depthList(MaxValueDepth + 1)
	shape := func(v Value) Value {
		m := NewOrderedMap()
		m.Set("k", v)
		return NewMap(m)
	}
	mapPat := shape(depthList(MaxValueDepth + 1))
	negPat := NewNegation(NewTypeLiteral(deep))
	list := dd0Word(r, "dd0list", dd0Sig(TList, &listPat, dd0Deny), dd0Sig(TAny, nil, dd0Allow))
	shaped := dd0Word(r, "dd0map", dd0Sig(TMap, &mapPat, dd0Deny), dd0Sig(TAny, nil, dd0Allow))
	neg := dd0Word(r, "dd0neg", dd0Sig(TList, &negPat, dd0Allow), dd0Sig(TAny, nil, dd0Deny))
	for form, prog := range dd0Calls(list, depthList(MaxValueDepth+1)) {
		dd0Refused(t, r, "a list pattern, "+form, prog)
	}
	dd0Refused(t, r, "a map shape", []Value{shape(depthList(MaxValueDepth + 1)), shaped})
	for form, prog := range dd0Calls(neg, depthList(MaxValueDepth+1)) {
		dd0Refused(t, r, "a negation, "+form, prog)
	}
	// Each answers a value it reads no deeper than its first level.
	for name, c := range map[string]struct {
		prog []Value
		want Value
	}{
		"a list that differs at its top":    {[]Value{list, NewList([]Value{NewInteger(2)})}, dd0Allow},
		"a map without the shape's key":     {[]Value{shape(NewInteger(1)), shaped}, dd0Allow},
		"a list the negated type rules out": {[]Value{neg, NewList([]Value{NewInteger(2)})}, dd0Allow},
		"a string the negation cannot take": {[]Value{neg, NewString("s")}, dd0Deny},
	} {
		if got := dd0Answer(t, r, name, c.prog); !dd0Says(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// The arrival decision — does the value reaching the pointer fill the
// parked word's next slot — is refused as the plan's match is: the value
// may fill the slot or end the collection, and only the test could tell.
func TestArrivalRefusedPastBound(t *testing.T) {
	r := covRegistry(t, nil)
	deep := installDeepType(t, r, "Dd0Arrive", depthList(MaxValueDepth+1))
	shallow := installDeepType(t, r, "Dd0ArriveOk", depthList(2))
	parked := func(want *Type, arrival Value) *Engine {
		sig := dd0Sig(want, nil, dd0Deny)
		word := dd0Word(r, "dd0arrive", sig)
		e := NewTop(r)
		e.Tape = NewTape([]Value{
			word,
			NewForward(ForwardInfo{FuncName: "dd0arrive", FuncIndex: 0, ExpectedArgs: 1, Sig: &sig}),
			arrival,
		}, StackHeadroom)
		e.Pointer = 2
		return e
	}
	before := ValueDepthRefusals()
	err := parked(deep, depthList(MaxValueDepth+1)).stepLiteral()
	if be, ok := err.(*BoruError); !IsValueTooDeep(err) || !ok || be.Row != 1 || be.Col != 1 || be.Src != "dd0arrive" {
		t.Errorf("an arrival past the bound: %#v, want the refusal at the word", err)
	}
	if n := ValueDepthRefusals() - before; n != 1 {
		t.Errorf("an arrival past the bound: %d refusals counted, want 1", n)
	}
	// A shallow arrival is collected, and one the slot tells apart ends
	// the collection, as before.
	e := parked(shallow, depthList(2))
	if err := e.stepLiteral(); err != nil || IsForward(e.Tape.Ref(1)) {
		t.Errorf("a member arriving: %v; want it collected and the forward complete", err)
	}
	if err := parked(shallow, unionLeafList(2, 2)).stepLiteral(); err != nil {
		t.Errorf("a value the slot tells apart: %v; want the implicit end", err)
	}
}

// A refusal is the match's own: a decision sets aside the note an enclosing
// one holds, and hands it back.
func TestMatchRefusalNests(t *testing.T) {
	e := NewTop(covRegistry(t, nil))
	outer := e.beginMatch()
	refuseOn(e)
	inner := e.beginMatch()
	if e.endMatch(inner) {
		t.Error("a nested match that met no refusal reported the enclosing one")
	}
	if !e.endMatch(outer) {
		t.Error("the enclosing match lost its refusal across a nested match")
	}
	if e.matchRefused {
		t.Error("the note was not handed back clear")
	}
	// A sealed region a pattern evaluates sets the holder's note aside and
	// hands it back.
	refuseOn(e)
	drv := &sealedDriver{}
	h := e.holdForSealed(drv)
	if e.matchRefused {
		t.Error("a sealed region began with the holder's note")
	}
	e.releaseSealed(drv, h)
	if !e.matchRefused {
		t.Error("a sealed region lost the holder's note")
	}
}

// dd0Order asserts the order the word name's signatures are tried in, by
// each signature's first parameter type.
func dd0Order(t *testing.T, r *Registry, name string, want ...*Type) {
	t.Helper()
	top, _ := r.Defs.TopValue(name)
	fn, _ := FnDefOf(top.Data())
	for i, w := range want {
		if got := fn.Signatures[i].Params[0].Type; !got.Equal(w) {
			t.Fatalf("%s tries %v at %d, want %v", name, got, i, w)
		}
	}
}

// The refusals that bear on the signature a plan takes are those of the
// candidates it might have taken. Where a word follows the call, a
// candidate without the /q head is deferred: the plan takes the first that
// matches only when no preferred candidate matches. A refusal met after
// that match, or by a deferred candidate where a preferred one matches, is
// no refusal of the dispatch's; one met before it, or by a preferred
// candidate, is.
func TestDispatchRefusalBearsOnTheChoice(t *testing.T) {
	r := covRegistry(t, nil)
	deep := installDeepType(t, r, "Dd0Far", depthList(MaxValueDepth+1))
	if err := InstallType(r, "Dd0NotStr", NewNegation(NewTypeLiteral(TString))); err != nil {
		t.Fatal(err)
	}
	notStr := r.LookupTypeName("Dd0NotStr")
	r.Defs.Push("dd0x", depthList(MaxValueDepth+1))
	// A word after the call defers the candidates again where the call
	// completes, where the word is dispatched once more over the arguments
	// it collected, on the stack; and after a call on the stack. A function
	// word is no argument: it bounds the forward collection.
	InstallFnDef(r, "dd0after", FnDefInfo{Name: "dd0after", Signatures: []Signature{
		{Returns: []*Type{TInteger}, Impl: Boru([]Value{NewInteger(7)}), BarrierPos: BarrierAllForward}}})
	x, after := NewWord("dd0x"), NewWord("dd0after")
	quoted := func(body Value) Signature {
		s := dd0Sig(TAtom, nil, body)
		s.QuoteArgs = map[int]bool{0: true}
		return s
	}
	// A deferred match found before the refused candidate is the answer,
	// as it is with the value on the stack, where the plan takes the first
	// match and tries no candidate after it.
	wide := dd0Word(r, "dd0wide", dd0Sig(deep, nil, dd0Deny), dd0Sig(notStr, nil, dd0Allow))
	dd0Order(t, r, "dd0wide", notStr, deep)
	for name, prog := range map[string][]Value{
		"a word after the call": {wide, x}, "and another after it": {wide, x, after},
		"on the stack": {x, wide}, "on the stack, a word after it": {x, wide, after},
	} {
		if got := dd0Lead(t, r, name, prog); !dd0Says(got, dd0Allow) {
			t.Errorf("a deferred match before the refusal, %s: %v, want allow", name, got)
		}
	}
	// A preferred candidate that matches is the answer, whatever a deferred
	// candidate before it met.
	named := dd0Word(r, "dd0named", quoted(dd0Allow), dd0Sig(deep, nil, dd0Deny))
	dd0Order(t, r, "dd0named", deep, TAtom)
	if got := dd0Answer(t, r, "named", []Value{named, x}); !dd0Says(got, dd0Allow) {
		t.Errorf("a preferred match after a deferred refusal: %v, want allow", got)
	}
	// A deferred candidate refused before the deferred match was found
	// might have been taken.
	first := dd0Word(r, "dd0first", dd0Sig(deep, nil, dd0Deny), dd0Sig(TAny, nil, dd0Allow))
	dd0Order(t, r, "dd0first", deep, TAny)
	for name, prog := range map[string][]Value{
		"a word after the call": {first, x, after}, "on the stack, a word after it": {x, first, after},
	} {
		dd0Refused(t, r, "a deferred refusal before the match, "+name, prog)
	}
	// So might a preferred candidate, wherever it is refused: it is taken
	// over any deferred match.
	pairSig := func(k, v *Type, body Value) Signature {
		return Signature{Params: []FnParam{{Name: "k", Type: k}, {Name: "v", Type: v}}, Returns: []*Type{TString},
			Impl: Boru([]Value{body}), BarrierPos: BarrierAllForward}
	}
	held := pairSig(TAtom, deep, dd0Deny)
	held.QuoteArgs = map[int]bool{0: true}
	pair := dd0Word(r, "dd0pair", held, pairSig(TAny, TAny, dd0Allow))
	dd0Order(t, r, "dd0pair", TAtom, TAny)
	dd0Refused(t, r, "a preferred refusal", []Value{pair, NewWord("dd0name"), x})
}
