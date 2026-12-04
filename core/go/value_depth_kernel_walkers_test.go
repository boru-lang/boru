package core

import (
	"strings"
	"testing"
)

// The kernel walkers a program reached the end of the Go stack through
// before they counted their depth (NUR535): the trace renderer, the
// resolution of a fn signature's record pattern, the walks of a fn body,
// the deep clone, and the freshening of a class or options default. Each
// is held here to the bound — refused one level past it, whole at it — and
// to a value that holds itself.

// capturesOf is ComputeCaptures for a test's own body, shallow enough that no
// walk refuses it.
func capturesOf(r *Registry, sig *FnSig) []CapturedBinding {
	c, _ := ComputeCaptures(r, sig)
	return c
}

// cloned is CloneValue for a value a test builds shallow: a refusal fails the
// test.
func cloned(t *testing.T, v Value) Value {
	t.Helper()
	c, err := CloneValue(v)
	if err != nil {
		t.Fatalf("CloneValue refused a shallow value: %v", err)
	}
	return c
}

// freshened is FreshenDefault for a value a test builds shallow.
func freshened(t *testing.T, v Value) Value {
	t.Helper()
	f, err := FreshenDefault(v)
	if err != nil {
		t.Fatalf("FreshenDefault refused a shallow value: %v", err)
	}
	return f
}

// optionsFilled is FillConcreteOptionDefaults for a shallow pattern and map.
func optionsFilled(t *testing.T, pattern, m Value) Value {
	t.Helper()
	out, err := FillConcreteOptionDefaults(pattern, m)
	if err != nil {
		t.Fatalf("FillConcreteOptionDefaults refused a shallow default: %v", err)
	}
	return out
}

// inList wraps a value in a list.
func inList(v Value) Value { return NewList([]Value{v}) }

// inMap wraps a value in a map, under the key k.
func inMap(v Value) Value {
	m := NewOrderedMap()
	m.Set("k", v)
	return NewMap(m)
}

// depthBody is a fn body whose one token is a list that holds inner, levels
// lists deep: the token is at the body's level, and inner at depth levels.
func depthBody(levels int, inner Value) []Value {
	return []Value{depthNest(levels, inner, inList)}
}

// --- the trace renderer -------------------------------------------------------

// `trace` only shows a value, so TraceColorize is a renderer with no error to
// return: over a value that holds itself, or one that ends past the bound, it
// gives the marker for the whole of it and counts the refusal. It recursed
// with no count before, and tracing a step that left such a value on the
// stack ended the process.
func TestTraceColorizeTooDeep(t *testing.T) {
	for _, shape := range append(append([]depthShape{}, depthCycles...), depthOverDeep...) {
		t.Run(shape.name, func(t *testing.T) {
			v := shape.make()
			var got string
			if !depthRefused(func() { got = TraceColorize(v) }) {
				t.Fatalf("no walk stopped at the limit; got %.80q", got)
			}
			if got != ValueTooDeepText() {
				t.Errorf("TraceColorize = %.80q…, want the marker alone", got)
			}
		})
	}
}

// At the bound the value is coloured whole.
func TestTraceColorizeAtTheBound(t *testing.T) {
	for _, shape := range depthAtBound {
		t.Run(shape.name, func(t *testing.T) {
			v := shape.make()
			var got string
			if depthRefused(func() { got = TraceColorize(v) }) {
				t.Fatal("a walk stopped at the limit on a value at the bound")
			}
			if got == "" || strings.Contains(got, ValueTooDeepText()) {
				t.Errorf("TraceColorize = %.80q…, want the value coloured", got)
			}
		})
	}
}

// What the trace has no colour for it renders as plain text, on its own
// count: an element two levels deep, inside lists that bring its last child
// one level past the bound, is refused — and one list fewer is coloured. A
// plain-text render that started a count of its own would take both.
func TestTraceColorizeCountsThroughItsPlainText(t *testing.T) {
	if got := TraceColorize(depthNest(MaxValueDepth-1, depthXml(2), inList)); got != ValueTooDeepText() {
		t.Errorf("an element ending past the bound = %.80q…, want the marker", got)
	}
	if got := TraceColorize(depthNest(MaxValueDepth-2, depthXml(2), inList)); strings.Contains(got, ValueTooDeepText()) {
		t.Errorf("an element ending at the bound = %.80q…, want it coloured", got)
	}
}

// --- a fn signature's record pattern -------------------------------------------

// depthRecord is the record pattern `{k:{k: … {k:Integer}}}`, levels maps
// deep, the type name at the bottom.
func depthRecord(levels int) Value {
	return depthNest(levels, NewWord("Integer"), inMap)
}

// A record pattern is resolved field by field, each nested record a level
// down. At the bound the innermost type name resolves; one level past it the
// pattern is refused and comes back as it was. A pattern is data a program
// computes (`fn p [Integer] [7]`), so it can hold a flex map that holds
// itself, which has no end to resolve: before the count it ended the process
// at `fn`.
func TestResolveSigRecordFieldsDepth(t *testing.T) {
	r := newTestRegistry(t)

	got, err := ResolveSigRecordFields(r, depthRecord(MaxValueDepth))
	if err != nil {
		t.Fatalf("a pattern at the bound: %v", err)
	}
	leaf := got
	for i := 0; i < MaxValueDepth; i++ {
		m, merr := AsMap(leaf)
		if merr != nil || m == nil {
			t.Fatalf("level %d of the resolved pattern is not a map: %v", i, merr)
		}
		leaf, _ = m.Get("k")
	}
	if !IsBareTypeNode(&leaf) || !leaf.Equal(TInteger) {
		t.Errorf("the field at the bound resolved to %v, want Integer", leaf)
	}

	over := depthRecord(MaxValueDepth + 1)
	got, err = ResolveSigRecordFields(r, over)
	if !IsValueTooDeep(err) {
		t.Errorf("a pattern past the bound: error %v, want the refusal", err)
	}
	if got.d != over.d {
		t.Error("a refused pattern did not come back as it was")
	}

	if _, err := ResolveSigRecordFields(r, inMap(depthSelfMap())); !IsValueTooDeep(err) {
		t.Errorf("a pattern holding a flex map that holds itself: error %v, want the refusal", err)
	}
}

// --- the walks of a fn body -------------------------------------------------------

// bodyWords is the names WalkBodyWords gives over body.
func bodyWords(body []Value, strict bool) ([]string, error) {
	var seen []string
	cb := func(w WordInfo, _ Value) { seen = append(seen, w.Name) }
	if strict {
		err := WalkBodyWordsStrict(body, cb)
		return seen, err
	}
	WalkBodyWords(body, cb)
	return seen, nil
}

// A body is a value, and one a program builds can nest without end. The word
// walk reads it to the bound; past the bound it stops whole — the word past
// it is not given, nor is a word after the deep token — and the walk is
// counted, or with the Strict form, refused.
func TestWalkBodyWordsDepth(t *testing.T) {
	at := depthBody(MaxValueDepth, NewWord("x"))
	var got []string
	if depthRefused(func() { got, _ = bodyWords(at, false) }) {
		t.Error("a body at the bound was refused")
	}
	if len(got) != 1 || got[0] != "x" {
		t.Errorf("words of a body at the bound = %v, want [x]", got)
	}
	if got, err := bodyWords(at, true); err != nil || len(got) != 1 {
		t.Errorf("Strict over a body at the bound = %v, %v", got, err)
	}

	for name, body := range map[string][]Value{
		"list": append(depthBody(MaxValueDepth+1, NewWord("x")), NewWord("y")),
		"map":  {depthNest(MaxValueDepth+1, NewWord("x"), inMap), NewWord("y")},
	} {
		t.Run(name, func(t *testing.T) {
			if !depthRefused(func() { got, _ = bodyWords(body, false) }) {
				t.Error("a body past the bound was walked whole")
			}
			if len(got) != 0 {
				t.Errorf("a walk that stopped gave %v", got)
			}
			got, err := bodyWords(body, true)
			if !IsValueTooDeep(err) || len(got) != 0 {
				t.Errorf("Strict over a body past the bound = %v, %v; want the refusal", got, err)
			}
		})
	}
}

// depthXmlTmpl is an interpolation skeleton whose element holds an element,
// levels deep, the innermost holding the hole `${w}`.
func depthXmlTmpl(levels int) XmlTmpl {
	t := XmlTmpl{Tag: "e", Cren: []XmlCren{{Kind: XmlCrenExpr, Expr: []Value{NewWord("w")}}}}
	for i := 0; i < levels; i++ {
		inner := t
		t = XmlTmpl{Tag: "e", Cren: []XmlCren{{Kind: XmlCrenChild, Child: &inner}}}
	}
	return t
}

// In an XML literal a child element is a level inside its parent, and a
// hole's tokens a level inside the element that holds them.
func TestWalkXmlTmplExprsDepth(t *testing.T) {
	for _, tc := range []struct {
		levels        int
		seen, refused bool
	}{
		{MaxValueDepth - 1, true, false}, // the hole's word at the bound
		{MaxValueDepth, false, true},     // the hole's word past it
		{MaxValueDepth + 1, false, true}, // the innermost element past it
	} {
		var w depthWalk
		seen := false
		walkXmlTmplExprs(&w, depthXmlTmpl(tc.levels), func(wi WordInfo, _ Value) {
			seen = seen || wi.Name == "w"
		}, nil)
		if seen != tc.seen || w.over != tc.refused {
			t.Errorf("%d elements deep: seen %v refused %v, want %v %v", tc.levels, seen, w.over, tc.seen, tc.refused)
		}
	}
}

// A body that might bind keeps its frame state, so one the walk could not
// read to its end keeps it.
func TestBodyNeedsFrameStateDepth(t *testing.T) {
	r := newTestRegistry(t)
	if bodyNeedsFrameState(r, depthBody(MaxValueDepth, NewInteger(1))) {
		t.Error("a body of integers at the bound needs frame state")
	}
	if !bodyNeedsFrameState(r, depthBody(MaxValueDepth+1, NewInteger(1))) {
		t.Error("a body past the bound was read as needing no frame state")
	}
}

// The captures are part of what a fn IS, and a word past the bound still
// runs: a body past it is refused rather than given the captures of the part
// the walk reached. The local-def scan, which reads lists and parens, refuses
// a list nested past the bound; the word walk, which reads maps too, a map.
func TestComputeCapturesDepth(t *testing.T) {
	r := newTestRegistry(t)
	r.PushFnBaseline(map[string]int{})
	r.Defs.Push("outer", NewInteger(7))
	defer func() {
		r.Defs.Pop("outer")
		r.PopFnBaseline()
	}()

	caps, err := ComputeCaptures(r, &FnSig{Impl: Boru(depthBody(MaxValueDepth, NewWord("outer")))})
	if err != nil || len(caps) != 1 || caps[0].Name != "outer" {
		t.Fatalf("captures of a body at the bound = %v, %v; want [outer]", caps, err)
	}

	for name, body := range map[string][]Value{
		"list": depthBody(MaxValueDepth+1, NewWord("outer")),
		"map":  {depthNest(MaxValueDepth+1, NewWord("outer"), inMap)},
	} {
		caps, err := ComputeCaptures(r, &FnSig{Impl: Boru(body)})
		if !IsValueTooDeep(err) || caps != nil {
			t.Errorf("%s past the bound: captures %v, error %v; want the refusal", name, caps, err)
		}
	}
}

// The local-def scan reads a list's tokens a level inside it: a `def` at the
// bound is a local, and past it the scan stops whole — the def past the
// bound is not collected, nor a def after the deep token.
func TestCollectBodyLocalDefsDepth(t *testing.T) {
	defJ := NewList([]Value{NewWord("def"), NewWord("j"), NewInteger(1)})

	locals := map[string]bool{}
	if err := collectBodyLocalDefsStrict(depthBody(MaxValueDepth-1, defJ), locals); err != nil || !locals["j"] {
		t.Errorf("a def at the bound: locals %v, error %v; want j", locals, err)
	}

	over := append(depthBody(MaxValueDepth, defJ), NewWord("def"), NewWord("z"), NewInteger(2))
	locals = map[string]bool{}
	if err := collectBodyLocalDefsStrict(over, locals); !IsValueTooDeep(err) {
		t.Errorf("a def past the bound: error %v, want the refusal", err)
	}
	if len(locals) != 0 {
		t.Errorf("a scan that stopped collected %v", locals)
	}
	locals = map[string]bool{}
	if !depthRefused(func() { CollectBodyLocalDefs(over, locals) }) {
		t.Error("the lenient scan was not counted as refused")
	}
	if len(locals) != 0 {
		t.Errorf("the lenient scan that stopped collected %v", locals)
	}
}

// A container's computed value is folded at construction only when it has
// no effect. An expression the walk could not read to its end is declined.
func TestExprHasEffectDepth(t *testing.T) {
	r := covRegistry(t, nil)
	e := s5aEng(t, r, nil, 0)
	if e.exprHasEffect(depthBody(MaxValueDepth, NewInteger(1))) {
		t.Error("an expression of integers at the bound has an effect")
	}
	if !e.exprHasEffect(depthBody(MaxValueDepth, NewWord("print"))) {
		t.Error("print at the bound was not seen")
	}
	var has bool
	if !depthRefused(func() { has = e.exprHasEffect(depthBody(MaxValueDepth+1, NewInteger(1))) }) {
		t.Error("an expression past the bound was walked whole")
	}
	if !has {
		t.Error("an expression past the bound was read as having no effect")
	}
}

// --- the deep clone ---------------------------------------------------------------

// A value that ends past the bound has no copy the clone could finish: it is
// refused, and comes back as it was. Before the count, a list a loop wrapped
// past the Go stack ended the process at `clone` or at a message `send`.
func TestCloneValueTooDeep(t *testing.T) {
	for _, shape := range []depthShape{
		{"list", func() Value { return depthList(MaxValueDepth + 1) }},
		{"map", func() Value { return depthMap(MaxValueDepth + 1) }},
		{"flex-list", func() Value { return depthFlexList(MaxValueDepth + 1) }},
	} {
		t.Run(shape.name, func(t *testing.T) {
			v := shape.make()
			got, err := CloneValue(v)
			if !IsValueTooDeep(err) {
				t.Errorf("error %v, want the refusal", err)
			}
			if got.d != v.d {
				t.Error("a refused value did not come back as it was")
			}
		})
	}
}

// At the bound the clone is whole, and a mutable container is a container
// of its own. A value that holds itself through a pointer-backed node is no
// deeper than its cycle: the clone copies each node once, and holds itself
// as the original does.
func TestCloneValueAtTheBoundAndCycles(t *testing.T) {
	for _, shape := range depthAtBound {
		t.Run(shape.name, func(t *testing.T) {
			v := shape.make()
			var c Value
			if depthRefused(func() { c = cloned(t, v) }) {
				t.Fatal("a value at the bound was refused")
			}
			if shape.name == "flex-list" && c.Data() == v.Data() {
				t.Error("the clone of a flex list shares its store")
			}
		})
	}
	for _, shape := range depthCycles {
		t.Run(shape.name, func(t *testing.T) {
			v := shape.make()
			if depthRefused(func() { cloned(t, v) }) {
				t.Error("a cycle was refused")
			}
		})
	}
	c := cloned(t, depthSelfMap())
	m, err := AsMap(c)
	if err != nil || m == nil {
		t.Fatalf("the clone is not a map: %v", err)
	}
	self, _ := m.Get("self")
	if !sameContainer(self.Data(), c.Data()) {
		t.Error("the clone of a map that holds itself does not hold itself")
	}
}

// A store's prototype chain is a sequence of layers, one a write, and not a
// nesting: a loop of writes makes it as long as the loop runs. A chain far
// longer than the bound is cloned whole, each layer once with its data and
// its tombstones, and a layer the head holds in its data is the same clone
// as the one in the chain.
func TestCloneStoreChainIsNoDepth(t *testing.T) {
	const layers = 3*MaxValueDepth + 1
	v := NewStore(nil)
	head := v.Data().(*StoreInstanceInfo)
	var mid *StoreInstanceInfo
	si := head
	for i := 0; i < layers; i++ {
		p := &StoreInstanceInfo{
			Data:    map[string]Value{"k": NewInteger(int64(i))},
			Deleted: map[string]bool{"gone": true},
		}
		si.Prototype = p
		si = p
		if i == layers/2 {
			mid = p
		}
	}
	head.Data["mid"] = NewStoreValue(nil, mid)

	var c Value
	if depthRefused(func() { c = cloned(t, v) }) {
		t.Fatal("a chain of layers was refused")
	}
	ci, ok := c.Data().(*StoreInstanceInfo)
	if !ok || ci == head {
		t.Fatal("the clone is not a store of its own")
	}
	n := 0
	var cmid *StoreInstanceInfo
	for o, p := ci.Prototype, head.Prototype; p != nil; o, p = o.Prototype, p.Prototype {
		if o == nil || o == p {
			t.Fatalf("layer %d was not cloned", n)
		}
		if k, ok := o.Data["k"]; !ok || !ValuesEqual(k, NewInteger(int64(n))) || !o.Deleted["gone"] {
			t.Fatalf("layer %d lost its data or its tombstone", n)
		}
		if p == mid {
			cmid = o
		}
		n++
	}
	if n != layers {
		t.Errorf("the clone has %d layers, want %d", n, layers)
	}
	if held, ok := ci.Data["mid"].Data().(*StoreInstanceInfo); !ok || held != cmid {
		t.Error("the layer the head holds is not the clone in its chain")
	}

	// A store held twice is cloned once, and the copy is held twice.
	twice, err := AsList(cloned(t, NewList([]Value{v, v})))
	if err != nil || twice.Len() != 2 {
		t.Fatalf("the clone of a list of one store twice: %v", err)
	}
	a, _ := twice.Get(0).Data().(*StoreInstanceInfo)
	b, _ := twice.Get(1).Data().(*StoreInstanceInfo)
	if a == nil || a != b || a == head {
		t.Error("a store held twice was not cloned once and held twice")
	}
}

// A refused clone is discarded whole and leaves the original as it was. A
// store nested in stores past the bound comes back from the walk as it was,
// and keeps its own parent link: the clone used to point it at the copy it
// was abandoning, and the next write through it went there.
func TestCloneRefusedLeavesStoreLinks(t *testing.T) {
	type link struct{ child, parent *StoreInstanceInfo }
	var links []link
	child := &StoreInstanceInfo{Data: map[string]Value{}}
	for i := 0; i <= MaxValueDepth+1; i++ {
		parent := &StoreInstanceInfo{Data: map[string]Value{"c": NewStoreValue(nil, child)}}
		child.Parent, child.ParentKey = parent, "c"
		links = append(links, link{child, parent})
		child = parent
	}
	if _, err := CloneValue(NewStoreValue(nil, child)); !IsValueTooDeep(err) {
		t.Fatalf("error %v, want the refusal", err)
	}
	for i, l := range links {
		if l.child.Parent != l.parent || l.child.ParentKey != "c" {
			t.Fatalf("a refused clone changed the parent link of store %d", i)
		}
	}
}

// --- a class or options default ------------------------------------------------------

// Each instance gets its own copy of a mutable default. A default that holds
// itself has no end to copy, and one past the bound no copy the walk could
// finish: both are refused, and the default comes back as it was. Before the
// count, the first `make` of a class whose default held itself ended the
// process.
func TestFreshenDefaultTooDeep(t *testing.T) {
	for _, shape := range []depthShape{
		{"self-map", depthSelfMap},
		{"self-map-twice", depthSelfMapTwice},
		{"self-list", depthSelfList},
		{"map-list-cycle", depthMapListCycle},
		{"store-cycle", depthStoreCycle},
		{"instance-cycle", depthInstanceCycle},
		{"list", func() Value { return depthList(MaxValueDepth + 1) }},
		{"map", func() Value { return depthMap(MaxValueDepth + 1) }},
		{"flex-list", func() Value { return depthFlexList(MaxValueDepth + 1) }},
	} {
		t.Run(shape.name, func(t *testing.T) {
			v := shape.make()
			got, err := FreshenDefault(v)
			if !IsValueTooDeep(err) {
				t.Errorf("error %v, want the refusal", err)
			}
			if got.d != v.d {
				t.Error("a refused default did not come back as it was")
			}
		})
	}
}

// At the bound a default with nothing mutable inside is the same value, and
// a mutable one is a copy of its own.
func TestFreshenDefaultAtTheBound(t *testing.T) {
	for _, shape := range depthAtBound {
		t.Run(shape.name, func(t *testing.T) {
			v := shape.make()
			got := freshened(t, v)
			if fresh := shape.name == "flex-list"; fresh != (got.d != v.d) {
				t.Errorf("a %s default at the bound: rebuilt %v, want %v", shape.name, got.d != v.d, fresh)
			}
		})
	}
}

// The walk reads each member once, and rebuilds a container only on the
// path down to what it copies: the members before the first mutable one,
// and after it, are carried over as they are.
func TestFreshenDefaultRebuildsOnlyThePath(t *testing.T) {
	flex := NewFlexList([]Value{NewInteger(1)})
	a, s := NewInteger(1), NewString("s")

	fields := NewOrderedMap()
	fields.Set("a", a)
	fields.Set("flex", flex)
	fields.Set("s", s)
	orig := NewMap(fields)
	m, err := AsMap(freshened(t, orig))
	if err != nil || m == nil {
		t.Fatalf("the freshened map is not a map: %v", err)
	}
	if keys := m.Keys(); strings.Join(keys, " ") != "a flex s" {
		t.Errorf("keys = %v, want [a flex s]", keys)
	}
	gotA, _ := m.Get("a")
	gotFlex, _ := m.Get("flex")
	gotS, _ := m.Get("s")
	if gotA.d != a.d || gotS.d != s.d {
		t.Error("an immutable member was not carried over as it was")
	}
	if !IsFlexList(gotFlex) || gotFlex.Data() == flex.Data() {
		t.Errorf("the flex member was not copied: %v", gotFlex)
	}

	l, err := AsList(freshened(t, NewList([]Value{a, flex, s})))
	if err != nil || l.Len() != 3 {
		t.Fatalf("the freshened list = %v, %v", l, err)
	}
	if e0, e2 := l.Get(0), l.Get(2); e0.d != a.d || e2.d != s.d {
		t.Error("an immutable element was not carried over as it was")
	}
	if e1 := l.Get(1); !IsFlexList(e1) || e1.Data() == flex.Data() {
		t.Errorf("the flex element was not copied: %v", e1)
	}

	plain := inMap(inList(a))
	if got := freshened(t, plain); got.d != plain.d {
		t.Error("a default with nothing mutable inside was rebuilt")
	}
}

// An options default is freshened for each call, and a class or resource
// default for each instance: a default that holds itself is the refusal at
// each, and the call or `make` does not go on.
func TestDefaultsThatDoNotEndAreRefused(t *testing.T) {
	schema := w8opts(NewString("m"), depthSelfMap())
	in := NewMap(NewOrderedMap())
	got, err := FillConcreteOptionDefaults(schema, in)
	if !IsValueTooDeep(err) {
		t.Errorf("FillConcreteOptionDefaults: error %v, want the refusal", err)
	}
	if got.d != in.d {
		t.Error("the refused call's map did not come back as it was")
	}

	r := covRegistry(t, nil)
	called := false
	h := func([]Value, map[string]Value, []Value, *Registry) ([]Value, error) {
		called = true
		return nil, nil
	}
	sig := &Signature{Args: []*Type{TMap}, Patterns: map[int]Value{0: schema}, Impl: Go(h)}
	e := s5aEng(t, r, []Value{in, NewWord("depth-opts")}, 1)
	if err := e.execMatch(&MatchResult{Sig: sig, Name: "depth-opts", Args: []Value{in}, Positions: []int{0}}); !IsValueTooDeep(err) {
		t.Errorf("a dispatch filling the default: error %v, want the refusal", err)
	}
	if called {
		t.Error("the handler ran with a default that was refused")
	}

	reg := newTestRegistry(t)
	fields := NewOrderedMap()
	fields.Set("m", depthSelfMap())
	if _, err := MakeObject(ClassTypeInfo{Name: "Ideal/DepthC", Fields: fields}, NewMap(NewOrderedMap()), reg); !IsValueTooDeep(err) {
		t.Errorf("make of a class: error %v, want the refusal", err)
	}
	if _, err := MakeResource(ResourceTypeInfo{Name: "DepthR", Fields: fields}, NewOrderedMap(), reg); !IsValueTooDeep(err) {
		t.Errorf("make of a resource: error %v, want the refusal", err)
	}

	// A mutable default at the bound is each instance's own.
	def := depthFlexList(MaxValueDepth)
	deep := NewOrderedMap()
	deep.Set("m", def)
	out, err := MakeObject(ClassTypeInfo{Name: "Ideal/DepthD", Fields: deep}, NewMap(NewOrderedMap()), reg)
	if err != nil {
		t.Fatalf("make of a class whose default is at the bound: %v", err)
	}
	inst, err := AsClassInstance(out[0])
	if err != nil {
		t.Fatalf("the instance: %v", err)
	}
	if fv, ok := inst.GetField("m"); !ok || !IsFlexList(fv) || fv.Data() == def.Data() {
		t.Errorf("the instance's default = %.60v, want a flex list of its own", fv)
	}
}

// An inline record pattern in a signature resolves through the same walk,
// and its refusal is the signature's error.
func TestResolveSigTypeRefusesARecordPatternThatDoesNotEnd(t *testing.T) {
	r := newTestRegistry(t)
	if _, _, err := ResolveSigType(r, inMap(depthSelfMap())); !IsValueTooDeep(err) {
		t.Errorf("error %v, want the refusal", err)
	}
	if got, pat, err := ResolveSigType(r, inMap(NewWord("Integer"))); err != nil || got != TMap || pat == nil {
		t.Errorf("a record pattern that ends = %v, %v, %v", got, pat, err)
	}
}

// containsSharedMutable is no longer FreshenDefault's first pass; it still
// answers for the engine's const fold, list and map alike.
func TestContainsSharedMutableListWalk(t *testing.T) {
	if !containsSharedMutable(NewList([]Value{NewInteger(1), NewFlexList(nil)})) {
		t.Error("a list holding a flex node is not shared-mutable")
	}
	if containsSharedMutable(NewList([]Value{NewInteger(1), NewString("s")})) {
		t.Error("a list of immutable scalars is shared-mutable")
	}
}

// A store's prototype is cloned only when it has one, so cloneStore meets nil
// only as a typed-nil store payload, which clones to itself.
func TestCloneStoreNil(t *testing.T) {
	v := Value{d: &Datum{Parent: TStore, Data: (*StoreInstanceInfo)(nil)}}
	if si, ok := cloned(t, v).Data().(*StoreInstanceInfo); !ok || si != nil {
		t.Errorf("the clone of a typed-nil store = %v, want a typed-nil store", si)
	}
}
