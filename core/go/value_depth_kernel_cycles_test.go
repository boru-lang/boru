package core

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// The kernel's recursive functions that a sharper audit of its call graph
// found — the cycles that pass through no count (NUR535). Each now counts
// its depth on the bound the other walks keep, or reads a sequence in a
// loop: each is held here at the bound and one level past it.

// cycUnion is a union whose one alternative is a union, levels deep, leaf
// at the bottom.
func cycUnion(levels int, leaf Value) Value {
	return depthNest(levels, leaf, func(v Value) Value { return NewDisjunct([]Value{v}) })
}

// cycPositioned is the integer 1 at row 9 of a source.
func cycPositioned() Value {
	v := NewInteger(1)
	v.SetPos(SrcPos{Row: 9, Col: 3})
	return v
}

// cycRefusalCounted fails the test when no walk refused since before.
func cycRefusalCounted(t *testing.T, what string, before uint64) {
	t.Helper()
	if ValueDepthRefusals() == before {
		t.Errorf("%s: the refusal was not counted", what)
	}
}

// --- the stamp of a loaded program's atoms -------------------------------------

// A program's list is stamped for its atoms a level at a time: the cell's
// own list is where the walk starts, and each list inside it is a level. Its
// deepest list may sit at depth MaxValueDepth, and the atom in it is
// stamped; one list more is refused, and so is the run that loaded it. The
// parser refuses source nested that deep; a body a program built at run
// time is what reaches the stamp.
func TestStampAtomReferentsDepth(t *testing.T) {
	r := covRegistry(t, nil)
	r.Defs.Push("cycbound", NewInteger(7))
	program := func(levels int) Value { return depthNest(levels, NewAtom("cycbound"), inList) }

	tape := NewTape([]Value{program(MaxValueDepth + 1)}, 0)
	if err := stampAtomReferents(r, tape, 0); err != nil {
		t.Fatalf("a list whose deepest list is at the bound: %v", err)
	}
	leaf := *tape.Ref(0)
	for i := 0; i < MaxValueDepth+1; i++ {
		l, err := AsList(leaf)
		if err != nil || l.Len() != 1 {
			t.Fatalf("level %d of the stamped list is not a list of one: %v", i, err)
		}
		leaf = l.Elems()[0]
	}
	if ref, _ := AtomReferent(leaf); ref.String() != "7" {
		t.Errorf("the atom at the bottom took %v, want its binding 7", ref)
	}

	before := ValueDepthRefusals()
	if err := stampAtomReferents(r, NewTape([]Value{program(MaxValueDepth + 2)}, 0), 0); !IsValueTooDeep(err) {
		t.Errorf("a list one level deeper: %v, want the refusal", err)
	}
	cycRefusalCounted(t, "the stamp", before)

	// The run is refused before a step, and the engine runs again.
	e := NewTop(r)
	if _, err := e.Run([]Value{program(MaxValueDepth + 2)}); !IsValueTooDeep(err) {
		t.Errorf("running the list: %v, want the refusal", err)
	}
	if out, err := e.Run([]Value{NewInteger(1)}); err != nil || len(out) != 1 || out[0].String() != "1" {
		t.Errorf("the engine after the refusal ran 1 to %v, %v", out, err)
	}
}

// --- the fn bodies of a folded constant ---------------------------------------

// A folded constant's fn values are queued for the body check wherever they
// sit, each list and map a level: one at the bound is queued, one past it is
// not, and the walk stops — over a flex map that holds itself as well.
func TestNoteFoldedFnBodiesDepth(t *testing.T) {
	r := newTestRegistry(t)
	done := r.Check.Begin()
	defer done()
	queued := func(v Value) bool {
		n := len(r.Check.PendingFnBodies)
		noteFoldedFnBodies(r, v)
		return len(r.Check.PendingFnBodies) > n
	}
	fn := func(name string) Value { return NewFunction(FnDefInfo{Name: name}) }

	for _, c := range []struct {
		name string
		wrap func(Value) Value
	}{{"lists", inList}, {"maps", inMap}} {
		if !queued(depthNest(MaxValueDepth, fn("cycAt"), c.wrap)) {
			t.Errorf("a fn value in %s at the bound was not queued", c.name)
		}
		before := ValueDepthRefusals()
		if queued(depthNest(MaxValueDepth+1, fn("cycPast"), c.wrap)) {
			t.Errorf("a fn value in %s one level past the bound was queued", c.name)
		}
		cycRefusalCounted(t, c.name, before)
	}

	before := ValueDepthRefusals()
	if queued(depthSelfMap()) {
		t.Error("a flex map that holds itself, and no fn, queued a body")
	}
	cycRefusalCounted(t, "the map that holds itself", before)
}

// --- macroexpand over a form's data ---------------------------------------------

// macroexpand holds an expansion to a nesting limit of its own
// (maxMacroExpandDepth), a list's elements a level. A map's values were not:
// a form whose data a program nested deep enough in maps ended the process.
// Maps now nest to the limit as lists do, and one more is refused.
func TestExpandAllMacrosCountsMaps(t *testing.T) {
	r := covRegistry(t, nil)
	alternating := func(levels int) Value {
		i := 0
		return depthNest(levels, NewInteger(1), func(v Value) Value {
			i++
			if i%2 == 0 {
				return inList(v)
			}
			return inMap(v)
		})
	}
	for _, c := range []struct {
		name string
		v    Value
		ok   bool
	}{
		{"maps at the limit", depthMap(maxMacroExpandDepth), true},
		{"lists at the limit", depthList(maxMacroExpandDepth), true},
		{"maps and lists at the limit", alternating(maxMacroExpandDepth), true},
		{"maps past it", depthMap(maxMacroExpandDepth + 1), false},
		{"lists past it", depthList(maxMacroExpandDepth + 1), false},
		{"maps and lists past it", alternating(maxMacroExpandDepth + 1), false},
	} {
		out, err := expandAllMacros(r, []Value{c.v}, 0)
		if c.ok {
			if err != nil || len(out) != 1 || !ValuesEqual(out[0], c.v) {
				t.Errorf("%s: expanded to %d value(s), %v; want the data as it was", c.name, len(out), err)
			}
			continue
		}
		var be *BoruError
		if !errors.As(err, &be) || be.Code != "macroexpand_error" {
			t.Errorf("%s: %v, want the expansion refused as too deep", c.name, err)
		}
	}
}

// --- a union's alternatives -----------------------------------------------------

// An Options field that is a union admits a value by one of its
// alternatives, each a level of the unification, and the type at the bottom,
// unified with the value, one more: a union nested to the bound less one
// unifies, and one level more is refused. A union whose first alternative is
// too deep is refused although its second admits the value: the walk could
// not read it all, and a unification that met a refusal is refused whole.
func TestOptionsFieldUnionDepth(t *testing.T) {
	opts := func(field Value) Value {
		f := NewOrderedMap()
		f.Set("k", field)
		return NewOptionsType(f)
	}
	m := NewOrderedMap()
	m.Set("k", NewInteger(1))
	value := NewMap(m)

	got, err := UnifyExplain(opts(cycUnion(MaxValueDepth-1, NewTypeLiteral(TInteger))), value)
	if err != nil || !ValuesEqual(got, value) {
		t.Errorf("a union nested to the bound less one: %v, %v; want %v", got, err, value)
	}
	if _, err := UnifyExplain(opts(cycUnion(MaxValueDepth, NewTypeLiteral(TInteger))), value); !IsValueTooDeep(err) {
		t.Errorf("one level more: %v, want the refusal", err)
	}
	mixed := NewDisjunct([]Value{cycUnion(MaxValueDepth, NewTypeLiteral(TInteger)), NewTypeLiteral(TInteger)})
	if _, err := UnifyExplain(opts(mixed), value); !IsValueTooDeep(err) {
		t.Errorf("a union whose first alternative is too deep: %v, want the refusal", err)
	}
}

// A union carrier matches a signature slot alternative by alternative, each
// a level down: any alternative for a dynamic one (the gradual rule), every
// alternative for one that is not. A union nested to the bound matches; one
// level more does not, and the refusal is counted. A dynamic union whose
// first alternative is too deep does not match although its second would:
// what a part of it says is not the answer for the whole.
func TestSigTypeMatchesUnionDepth(t *testing.T) {
	dynamic := func(levels int) Value { return NewDynamicCarrierValue(cycUnion(levels, NewTypeLiteral(TString))) }
	strict := func(levels int) Value {
		return depthNest(levels, NewTypeLiteral(TString), func(v Value) Value {
			d := NewDisjunct([]Value{v})
			d.SetCarrier(true)
			return d
		})
	}
	for _, c := range []struct {
		name  string
		union func(int) Value
	}{{"dynamic", dynamic}, {"strict", strict}} {
		at := c.union(MaxValueDepth)
		if !SigTypeMatches(&at, TString) {
			t.Errorf("a %s union at the bound does not match String", c.name)
		}
		before := ValueDepthRefusals()
		past := c.union(MaxValueDepth + 1)
		if SigTypeMatches(&past, TString) {
			t.Errorf("a %s union one level past the bound matches String", c.name)
		}
		cycRefusalCounted(t, c.name, before)
	}
	mixed := NewDynamicCarrierValue(NewDisjunct([]Value{cycUnion(MaxValueDepth, NewTypeLiteral(TString)), NewTypeLiteral(TString)}))
	if SigTypeMatches(&mixed, TString) {
		t.Error("a dynamic union whose first alternative is too deep matches String")
	}
}

// --- a type parameter's bound ----------------------------------------------------

// A bound is read for whether it reaches its own placeholder, each
// alternative of a union a level: a union nested to the bound is read, and
// the bound attached; one level more is refused — not taken for a bound
// that does not reach, which the walk could not tell — and the placeholder
// keeps no bound.
func TestAttachGenBoundDepth(t *testing.T) {
	r := covRegistry(t, nil)
	bound := func(name string, levels int) GenParam {
		return GenParam{Name: name, HasBound: true, Bound: cycUnion(levels, NewTypeLiteral(TInteger))}
	}
	hasBound := func(node *Type) bool { return node.Behavior().(*genParamUnifier).param.HasBound }

	at := MintTypeParam(r, GenParam{Name: "T"})
	if err := AttachGenBound(r, at, bound("T", MaxValueDepth)); err != nil || !hasBound(at) {
		t.Errorf("a bound at the limit: %v, attached %v", err, hasBound(at))
	}
	before := ValueDepthRefusals()
	past := MintTypeParam(r, GenParam{Name: "U"})
	if err := AttachGenBound(r, past, bound("U", MaxValueDepth+1)); !IsValueTooDeep(err) {
		t.Errorf("a bound one level past it: %v, want the refusal", err)
	}
	if hasBound(past) {
		t.Error("a refused bound was attached")
	}
	cycRefusalCounted(t, "the bound", before)
}

// A placeholder bounded by a placeholder is a link of a chain, and a chain
// is a sequence, not a nesting: a membership question follows it in a loop,
// to the last link's bound, however long — here three times the bound — and
// through a link a `behave` wrapper hides, as isR does. (AttachGenBound's
// walk counts the links it can see; this chain is built without it.)
func TestPlaceholderBoundChainIsALoop(t *testing.T) {
	r := covRegistry(t, nil)
	link := func(i int, bound Value) *Type {
		name := fmt.Sprintf("C%d", i)
		node := MintTypeParam(r, GenParam{Name: name})
		node.Behavior().(*genParamUnifier).param = GenParam{Name: name, HasBound: true, Bound: bound}
		return node
	}
	n := 3 * MaxValueDepth
	top := link(0, NewTypeLiteral(TString))
	for i := 1; i < n; i++ {
		top = link(i, NewTypeLiteral(top))
		if i == n/2 {
			top.ensureTMeta().Behavior = matchDelegator{to: top.Behavior()}
		}
	}
	before := ValueDepthRefusals()
	s, one := NewString("s"), NewInteger(1)
	if !s.Is(top) {
		t.Error("a String is not admitted along the chain to its String bound")
	}
	if one.Is(top) {
		t.Error("an Integer is admitted along the chain to a String bound")
	}
	if ValueDepthRefusals() != before {
		t.Error("following the chain was refused")
	}
}

// --- searches for a position --------------------------------------------------------

// A signature built at run time has no positions, and the search for one
// reads it on a count, each list or map a level: a position at the bound is
// found; one level past it the search stops and finds none.
func TestSigDeclPosDepth(t *testing.T) {
	for _, c := range []struct {
		name string
		wrap func(Value) Value
	}{{"lists", inList}, {"maps", inMap}} {
		if p := sigDeclPos(depthNest(MaxValueDepth, cycPositioned(), c.wrap)); p.Row != 9 {
			t.Errorf("a position in %s at the bound was not found: %v", c.name, p)
		}
		if p := sigDeclPos(depthNest(MaxValueDepth+1, cycPositioned(), c.wrap)); p.Row != 0 {
			t.Errorf("a position in %s one level past it was found: %v", c.name, p)
		}
	}
}

// A body's end is the last position among its tokens, a token's inner
// tokens a level down: a body holding a list a program built is read to the
// bound, and past it the end is the last position the walk found.
func TestBodyEndDepth(t *testing.T) {
	body := func(levels int) []Value {
		list := depthNest(levels, cycPositioned(), inList)
		list.SetPos(SrcPos{Row: 1, Col: 1})
		return []Value{list}
	}
	if e := bodyEnd(body(MaxValueDepth)); e.Row != 9 {
		t.Errorf("a body whose last position is at the bound ends at %v, want row 9", e)
	}
	if e := bodyEnd(body(MaxValueDepth + 1)); e.Row != 1 {
		t.Errorf("one level past it the body ends at %v, want row 1, the last position read", e)
	}
}

// --- a constrained scalar whose bound is one ------------------------------------------

// A constrained scalar's bound may itself be one — `Integer gt (Integer gt
// … 1)` — and its equality and its rendering read the bound a level down,
// on their walk's count: whole at the bound; one level past it the equality
// is false (Strict: the refusal) and the rendering the marker (Strict: the
// refusal), each counted. renderDepScalar, a render of its own, keeps the
// same bound, and is "" for a value that is not one.
func TestDepScalarBoundDepth(t *testing.T) {
	dep := func(levels int) Value {
		return depthNest(levels, NewInteger(1), func(v Value) Value { return NewDepScalar(DepGT, v) })
	}
	if !ValuesEqual(dep(MaxValueDepth), dep(MaxValueDepth)) {
		t.Error("two equal constrained scalars nested to the bound are not equal")
	}
	if s := dep(MaxValueDepth).String(); !strings.HasPrefix(s, "(Integer gt (Integer gt ") {
		t.Errorf("a constrained scalar at the bound renders as %.40q…", s)
	}
	if s := renderDepScalar(dep(MaxValueDepth)); !strings.HasPrefix(s, "(Integer gt (Integer gt ") {
		t.Errorf("renderDepScalar at the bound: %.40q…", s)
	}
	if s := renderDepScalar(NewInteger(1)); s != "" {
		t.Errorf("renderDepScalar of an integer = %q, want nothing", s)
	}

	before := ValueDepthRefusals()
	if ValuesEqual(dep(MaxValueDepth+1), dep(MaxValueDepth+1)) {
		t.Error("constrained scalars one level past the bound are equal")
	}
	if _, err := ValuesEqualStrict(dep(MaxValueDepth+1), dep(MaxValueDepth+1)); !IsValueTooDeep(err) {
		t.Errorf("their Strict equality: %v, want the refusal", err)
	}
	if s := dep(MaxValueDepth + 1).String(); s != valueTooDeepText {
		t.Errorf("one level past the bound renders as %.40q…, want the marker", s)
	}
	if _, err := StringStrict(dep(MaxValueDepth + 1)); !IsValueTooDeep(err) {
		t.Errorf("its Strict render: %v, want the refusal", err)
	}
	if s := renderDepScalar(dep(MaxValueDepth + 1)); s != valueTooDeepText {
		t.Errorf("renderDepScalar one level past the bound: %.40q…, want the marker", s)
	}
	cycRefusalCounted(t, "the constrained scalar", before)
}

// --- a signature's argument types ---------------------------------------------------

// A function's signatures are described argument type by argument type, each
// a level inside the signature, on the render's count: a type String renders
// whole is described at the bound less one, and one level more gives the
// marker — in an error's description and in a function value's own text,
// where the signature is one more level inside the value.
func TestDescribeSigArgsDepth(t *testing.T) {
	sig := func(levels int) Signature {
		lt := depthListType(levels)
		return Signature{Args: []*Type{&lt}}
	}
	at := sig(MaxValueDepth - 1)
	if got, want := describeSigArgs(&at), "("+at.Args[0].String()+")"; got != want {
		t.Errorf("an argument type at the bound less one: %.40q…, want %.40q…", got, want)
	}
	past := sig(MaxValueDepth)
	if got := describeSigArgs(&past); got != valueTooDeepText {
		t.Errorf("one level more: %.40q…, want the marker", got)
	}

	fn := func(s Signature) FnDefInfo { return FnDefInfo{Name: "cycfn", Signatures: []Signature{s}} }
	fd := fn(at)
	if got := formatFnDefAs(&fd, "cycfn"); !strings.HasPrefix(got, "fn cycfn(") {
		t.Errorf("a function summary at the bound less one: %.40q…", got)
	}
	fd = fn(past)
	if got := formatFnDefAs(&fd, "cycfn"); got != valueTooDeepText {
		t.Errorf("a function summary one level more: %.40q…, want the marker", got)
	}
	inside := fn(sig(MaxValueDepth - 2))
	if got := NewFunction(inside).String(); !strings.HasPrefix(got, "fn cycfn(") {
		t.Errorf("a function value whose argument type is at the bound less two renders as %.40q…", got)
	}
	if got := NewFunction(fd).String(); got != valueTooDeepText {
		t.Errorf("a function value whose argument type is past it renders as %.40q…, want the marker", got)
	}
}

// --- the routes along a Behavior chain -------------------------------------------------

// A Behavior's chain — a wrapper over the Behavior its type had, a
// delegating Behavior naming another — is a sequence, not a nesting: the
// routes read it in a loop, to its end, however long. A chain three times
// the bound long routes as the Behavior at its end does, with no refusal.
func TestBehaviorChainsAreLoops(t *testing.T) {
	var b TypeBehavior = mapFormatBehavior{}
	for i := 0; i < 3*MaxValueDepth; i++ {
		if i%2 == 0 {
			b = routeDelegator{to: b}
		} else {
			b = &bareRefineUnifier{behaviorWrapper: routeWrap(b)}
		}
	}
	if kind, leaf := formatRouteOf(b, NewMap(NewOrderedMap())); kind != formatMap || leaf != (mapFormatBehavior{}) {
		t.Errorf("formatRouteOf along the chain = %d, %T; want the map renderer", kind, leaf)
	}
	wantKind, wantLeaf := equalRouteOf(mapFormatBehavior{})
	if kind, leaf := equalRouteOf(b); kind != wantKind || leaf != wantLeaf {
		t.Errorf("equalRouteOf along the chain = %d, %T; want %d, %T", kind, leaf, wantKind, wantLeaf)
	}
}

// --- a reach with no reach in it ------------------------------------------------------

// A value of a Reach type whose payload is not a reach's — one Go code put
// there — renders by the kernel's switch. The reach renderer handed it back
// to the render that routed it there by its Behavior, which handed it back
// again, and the Go stack ended. A dynamic one keeps its wrapper, however it
// is reached: by String, by canon, or by the Behavior's own Format.
func TestReachWithNoReachPayload(t *testing.T) {
	odd := NewValueRaw(TReach, IntPayload{N: 5})
	if got := odd.String(); got != "Reach({5})" {
		t.Errorf("String = %q, want Reach({5})", got)
	}
	if got := CanonValue(odd); got != "Reach({5})" {
		t.Errorf("canon = %q, want Reach({5})", got)
	}
	dyn := odd
	SetDynamic(&dyn, true)
	for name, got := range map[string]string{
		"String": dyn.String(),
		"canon":  CanonValue(dyn),
		"Format": TReach.Behavior().Format(dyn),
	} {
		if got != "dynamic(Reach({5}))" {
			t.Errorf("a dynamic one by %s = %q, want dynamic(Reach({5}))", name, got)
		}
	}
	// A Reach type's own node has no payload, and renders as its name.
	r := covRegistry(t, nil)
	node := NewTypeLiteral(r.Types.MintType("CycReach", TReach))
	if got, canon := node.String(), CanonValue(node); got != "CycReach" || canon != "CycReach" {
		t.Errorf("a Reach type's node renders as %q, canon %q; want its name", got, canon)
	}
}
