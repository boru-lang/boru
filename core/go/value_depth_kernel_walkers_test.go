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

// --- the generics walkers ------------------------------------------------------

// placeholderT is the literal of a fresh type parameter named T, as a
// schema's body holds it.
func placeholderT(t *testing.T, r *Registry) Value {
	t.Helper()
	spec := &GenSpecInfo{Params: []GenParam{{Name: "T"}}}
	PushGenBindings(r, spec)
	defer PopGenBindings(r, spec)
	return NewTypeLiteral(spec.Params[0].Node)
}

// growingSchema is `def Name gen [T] refine Record {v:T next:(Self of
// [[:[: … T]]])}`, the argument by levels lists bigger than T: a schema whose
// body instantiates itself at a bigger argument, so that no two of its
// instantiations are the same one (NUR474).
func growingSchema(t *testing.T, r *Registry, name string, levels int) *TypeSchemaInfo {
	return w4bSchema(t, r, name, []GenParam{{Name: "T"}}, func(spec *GenSpecInfo) Value {
		fields := NewOrderedMap()
		fields.Set("v", NewTypeLiteral(spec.Params[0].Node))
		fields.Set("next", NewGenInstRef(GenInstRef{
			Head: NewTypeLiteral(TSelf),
			Args: []Value{depthNest(levels, NewTypeLiteral(spec.Params[0].Node), NewTypedList)},
		}))
		return NewRecordType(fields)
	})
}

// The scan for a placeholder, which defers an instantiation, reads a type
// argument to the bound. Past it the answer is no and the walk is over,
// which the instantiation reads as the refusal.
func TestContainsTypeParamDepth(t *testing.T) {
	r := newTestRegistry(t)
	lit := placeholderT(t, r)

	var w depthWalk
	if !containsTypeParam(&w, depthNest(MaxValueDepth, lit, NewTypedList)) || w.over {
		t.Error("a placeholder at the bound was not found")
	}
	w = depthWalk{}
	if containsTypeParam(&w, depthNest(MaxValueDepth+1, lit, NewTypedList)) || !w.over {
		t.Error("a placeholder past the bound was found, or the walk went on")
	}
	// The walk is the instantiation's: a deferred argument past the bound
	// is the refusal, not a deferral.
	info := w4bSchema(t, r, "DepthDefer", []GenParam{{Name: "U"}}, w4bRecordBody("value"))
	if _, err := InstantiateSchema(r, info, []Value{depthNest(MaxValueDepth+1, lit, NewTypedList)}); !IsValueTooDeep(err) {
		t.Errorf("an argument whose placeholder is past the bound: %v, want the refusal", err)
	}
	if got, err := InstantiateSchema(r, info, []Value{depthNest(3, lit, NewTypedList)}); err != nil || !IsGenInstRef(got) {
		t.Errorf("an argument holding a placeholder = %v, %v, want the deferral", got, err)
	}
}

// Substitution rebuilds a schema's body to the bound, and refuses a body
// that nests past it.
func TestSubstituteTypeParamsDepth(t *testing.T) {
	r := newTestRegistry(t)
	lit := placeholderT(t, r)
	bindings := map[string]Value{"T": NewTypeLiteral(TString)}

	got, err := SubstituteTypeParams(r, depthNest(MaxValueDepth, lit, NewTypedList), bindings, nil)
	if err != nil {
		t.Fatalf("a body at the bound: %v", err)
	}
	leaf := got
	for i := 0; i < MaxValueDepth; i++ {
		ci, cerr := AsChildType(leaf)
		if cerr != nil {
			t.Fatalf("level %d of the substituted body is not a typed list: %v", i, cerr)
		}
		leaf = ci.Child
	}
	if !leaf.Equal(TString) {
		t.Errorf("the placeholder at the bound became %v, want String", leaf)
	}
	_, err = SubstituteTypeParams(r, depthNest(MaxValueDepth+1, lit, NewTypedList), bindings, nil)
	if be, ok := err.(*BoruError); !ok || !IsValueTooDeep(be) {
		t.Errorf("a body past the bound: %v, want the refusal as it is", err)
	}
}

// An instantiation whose body, or a default, nests past the bound is
// refused, and leaves nothing behind: the in-flight node is unbound and
// retired, so the same arguments instantiate afresh, and are refused again.
func TestInstantiateSchemaBodyAndDefaultDepth(t *testing.T) {
	r := newTestRegistry(t)
	info := w4bSchema(t, r, "DepthDeepBody", []GenParam{{Name: "T"}}, func(spec *GenSpecInfo) Value {
		return depthNest(MaxValueDepth+1, NewTypeLiteral(spec.Params[0].Node), NewTypedList)
	})
	key := genMemoKey(IDOf(info.Type), "Integer")
	for i := 0; i < 2; i++ {
		_, err := InstantiateSchema(r, info, []Value{NewTypeLiteral(TInteger)})
		if be, ok := err.(*BoruError); !ok || !IsValueTooDeep(be) {
			t.Errorf("a body past the bound, call %d: %v, want the refusal as it is", i, err)
		}
		if _, ok := r.TopTypeBody(key); ok {
			t.Errorf("call %d left the in-flight instantiation in the memo", i)
		}
	}

	defaulted := w4bSchema(t, r, "DepthDeepDefault", []GenParam{{Name: "T", HasDefault: true, Default: depthListType(MaxValueDepth + 1)}},
		w4bRecordBody("value"))
	_, err := InstantiateSchema(r, defaulted, nil)
	if be, ok := err.(*BoruError); !ok || !IsValueTooDeep(be) {
		t.Errorf("a default past the bound: %v, want the refusal as it is", err)
	}
	if got, err := InstantiateSchema(r, defaulted, []Value{NewTypeLiteral(TInteger)}); err != nil || !IsRecordType(got) {
		t.Errorf("the same schema given its argument = %v, %v", got, err)
	}
}

// A schema whose body instantiates itself at a bigger argument has no end:
// each instantiation is a new one, a level below the last. The walk runs
// through them all on one count, so the recursion is refused at the bound —
// it had no end before (NUR474) — and every in-flight node is
// unbound on the way out. (The schema here grows its argument 2,500 levels
// at a time, so it meets the bound in four instantiations; one that grows a
// level at a time meets it after some five thousand, each rendering its
// argument's canon, which is what NUR474 measures.)
func TestInstantiateSchemaThatGrowsIsRefused(t *testing.T) {
	r := newTestRegistry(t)
	info := growingSchema(t, r, "DepthGrow", 2500)
	before := len(r.Defs.Names())

	_, err := InstantiateSchema(r, info, []Value{NewTypeLiteral(TInteger)})
	if be, ok := err.(*BoruError); !ok || !IsValueTooDeep(be) {
		t.Fatalf("a schema that grows: %v, want the refusal as it is", err)
	}
	if after := len(r.Defs.Names()); after != before {
		t.Errorf("the refused recursion left %d binding(s) behind", after-before)
	}
	// The schema that ties its knot instead is instantiated as before.
	link := w4bSchema(t, r, "DepthLink", []GenParam{{Name: "T"}}, func(spec *GenSpecInfo) Value {
		fields := NewOrderedMap()
		fields.Set("next", NewGenInstRef(GenInstRef{
			Head: NewTypeLiteral(TSelf),
			Args: []Value{NewTypeLiteral(spec.Params[0].Node)},
		}))
		return NewRecordType(fields)
	})
	if _, err := InstantiateSchema(r, link, []Value{NewTypeLiteral(TInteger)}); err != nil {
		t.Errorf("a schema that ties its knot: %v", err)
	}
}

// A signature's typed-container pattern resolves to the bound, and one
// nested past it is refused and comes back as it was.
func TestResolveSigChildParamDepth(t *testing.T) {
	r := newTestRegistry(t)

	got, err := ResolveSigChildParam(r, depthNest(MaxValueDepth+1, NewWord("Integer"), NewTypedList))
	if err != nil {
		t.Fatalf("a pattern whose deepest container is at the bound: %v", err)
	}
	leaf := got
	for i := 0; i <= MaxValueDepth; i++ {
		ci, cerr := AsChildType(leaf)
		if cerr != nil {
			t.Fatalf("level %d of the resolved pattern is not a typed list: %v", i, cerr)
		}
		leaf = ci.Child
	}
	if !IsBareTypeNode(&leaf) || !leaf.Equal(TInteger) {
		t.Errorf("the child at the bound resolved to %v, want Integer", leaf)
	}

	over := depthNest(MaxValueDepth+2, NewWord("Integer"), NewTypedList)
	got, err = ResolveSigChildParam(r, over)
	if !IsValueTooDeep(err) {
		t.Errorf("a pattern past the bound: error %v, want the refusal", err)
	}
	if got.d != over.d {
		t.Error("a refused pattern did not come back as it was")
	}
	// The signature it is part of is refused with it, a list pattern or a
	// map one.
	if _, _, err := ResolveSigType(r, over); !IsValueTooDeep(err) {
		t.Errorf("ResolveSigType over the pattern: %v, want the refusal", err)
	}
	if _, _, err := ResolveSigType(r, depthNest(MaxValueDepth+2, NewWord("Integer"), NewTypedMap)); !IsValueTooDeep(err) {
		t.Errorf("ResolveSigType over a map pattern: %v, want the refusal", err)
	}
}

// --- the walk of a macro's template ---------------------------------------------

// A macro's template is a value its body computes, and the walk for its
// binders reads it to the bound: a template nested past it — in lists, or in
// maps — is refused, at a call of the macro and at macroexpand alike.
func TestMacroTemplateDepth(t *testing.T) {
	r := covRegistry(t, func(r *Registry) {
		installMacro(r, "mbound", nil, depthList(MaxValueDepth+1))
		installMacro(r, "mdeep", nil, depthList(MaxValueDepth+2))
		installMacro(r, "mdeepmap", nil, inList(depthNest(MaxValueDepth+1, NewInteger(1), inMap)))
	})
	form := func(name string) Value { return NewParenExpr([]Value{NewWord(name)}) }
	expand := func(name string) ([]Value, error) {
		fd, _ := macroByName(r, name)
		return expandMacroWith(r, &fd, nil)
	}

	// (macroexpand holds what it expands to a nesting limit of its own,
	// maxMacroExpandDepth, so the expansion at the bound is read here.)
	got, err := expand("mbound")
	if err != nil || len(got) != 1 {
		t.Fatalf("a template whose deepest value is at the bound = %d token(s), %v", len(got), err)
	}
	leaf := got[0]
	for i := 0; i < MaxValueDepth; i++ {
		l, lerr := AsList(leaf)
		if lerr != nil || l.Len() != 1 {
			t.Fatalf("level %d of the expansion is not a list of one: %v", i, lerr)
		}
		leaf = l.Elems()[0]
	}
	if n, _ := AsInteger(leaf); n != 1 {
		t.Errorf("the expansion's value at the bound = %v, want 1", leaf)
	}

	for _, name := range []string{"mdeep", "mdeepmap"} {
		if _, err := expand(name); !IsValueTooDeep(err) {
			t.Errorf("the expansion of %s: %v, want the refusal", name, err)
		}
		if _, err := ExpandMacroForm(r, form(name)); !IsValueTooDeep(err) {
			t.Errorf("macroexpand (%s): %v, want the refusal", name, err)
		}
		if _, err := NewTop(r).Run([]Value{NewWord(name)}); !IsValueTooDeep(err) {
			t.Errorf("%s: %v, want the refusal", name, err)
		}
	}
}

// --- the tests over a default or a const -----------------------------------------

// inDisjunct is a union of String and v.
func inDisjunct(v Value) Value { return NewDisjunct([]Value{NewTypeLiteral(TString), v}) }

// The tests the check pass's const fold asks of a value — does it hold a
// closure, a shared mutable value, a token that runs, is it inert — read it
// to the bound, and answer carefully for one they cannot read to its end, or
// one that holds itself: it may hold a closure, a mutable value or a token,
// and it is not inert, so nothing is folded or baked. Before the count, each
// recursed with nothing to stop it, and the const tests follow a flex map.
func TestConstTestsDepth(t *testing.T) {
	type answer struct {
		name string
		test func(Value) bool
		// at is the answer for a value whose deepest member is at the bound,
		// which holds nothing the test looks for.
		at bool
	}
	answers := []answer{
		{"containsCapturingFn", containsCapturingFn, false},
		{"containsSharedMutable", containsSharedMutable, false},
		{"BearsActiveTokens", BearsActiveTokens, false},
		{"IsInertConst", func(v Value) bool { return IsInertConst(&v) }, true},
		{"IsInertConstMember", IsInertConstMember, true},
	}
	shapes := []struct {
		name string
		at   Value
		past Value
	}{
		{"lists", depthList(MaxValueDepth), depthList(MaxValueDepth + 1)},
		{"maps", depthNest(MaxValueDepth, NewInteger(1), inMap), depthNest(MaxValueDepth+1, NewInteger(1), inMap)},
	}
	for _, a := range answers {
		for _, sh := range shapes {
			if got := a.test(sh.at); got != a.at {
				t.Errorf("%s over %s at the bound = %v, want %v", a.name, sh.name, got, a.at)
			}
			if got := a.test(sh.past); got == a.at {
				t.Errorf("%s over %s past the bound = %v, want %v", a.name, sh.name, got, !a.at)
			}
		}
	}
	// A list that holds a flex map that holds itself: a closure, a token or
	// an inert value may lie anywhere in it, and none is found or read.
	self := inList(depthSelfMap())
	if !containsCapturingFn(self) || !BearsActiveTokens(self) || IsInertConst(&self) {
		t.Error("a value that holds itself is read as one that ends")
	}
}

// A type body is inert when its members are, read to the bound: a typed
// container's child types, and a refinement's bound, are a level down.
func TestInertConstTypeBodyDepth(t *testing.T) {
	at, past := depthListType(MaxValueDepth), depthListType(MaxValueDepth+1)
	if !IsInertConst(&at) {
		t.Error("a type body at the bound is not inert")
	}
	if IsInertConst(&past) {
		t.Error("a type body past the bound is inert")
	}
	// A refinement at the bound reads its bound a level below it.
	gt0 := NewDepScalar(DepGT, NewInteger(0))
	if v := depthNest(MaxValueDepth-1, gt0, inList); !IsInertConst(&v) {
		t.Error("a refinement whose bound is at the bound is not inert")
	}
	if v := depthNest(MaxValueDepth, gt0, inList); IsInertConst(&v) {
		t.Error("a refinement whose bound is past the bound is inert")
	}
}

// The check pass's test for an annotation only the run computes reads a type
// to the bound, and leaves one it cannot read to its end to the run.
func TestAnnotationRunDependentDepth(t *testing.T) {
	if AnnotationRunDependent(depthListType(MaxValueDepth)) {
		t.Error("a typed container at the bound is run-dependent")
	}
	if !AnnotationRunDependent(depthListType(MaxValueDepth + 1)) {
		t.Error("a typed container past the bound is not left to the run")
	}
	if AnnotationRunDependent(depthNest(MaxValueDepth, NewTypeLiteral(TInteger), inDisjunct)) {
		t.Error("a union at the bound is run-dependent")
	}
	if !AnnotationRunDependent(depthNest(MaxValueDepth+1, NewTypeLiteral(TInteger), inDisjunct)) {
		t.Error("a union past the bound is not left to the run")
	}
}

// A union's alternatives are flattened to the bound; past it, the part the
// walk could not read stands as Any.
func TestFlattenAlternativesDepth(t *testing.T) {
	at := FlattenAlternatives(depthNest(MaxValueDepth, NewTypeLiteral(TInteger), inDisjunct))
	if len(at) != MaxValueDepth+1 || !at[len(at)-1].Equal(TInteger) {
		t.Errorf("a union at the bound flattens to %d alternative(s) ending %v, want %d ending Integer",
			len(at), at[len(at)-1], MaxValueDepth+1)
	}
	for _, alt := range at {
		if alt.Equal(TAny) {
			t.Fatal("a union at the bound has Any among its alternatives")
		}
	}
	past := FlattenAlternatives(depthNest(MaxValueDepth+1, NewTypeLiteral(TInteger), inDisjunct))
	if last := past[len(past)-1]; !last.Equal(TAny) {
		t.Errorf("a union past the bound ends %v, want Any", last)
	}
}

// --- the shape and type tests ---------------------------------------------------

// The record-shape test and the type test read their value to the bound.
// Past it the forms with no error answer no and count the refusal, and the
// Strict forms — for `is Type` and `enum`, whose answer each is — raise it.
func TestTypeTestsDepth(t *testing.T) {
	shapeAt := depthNest(MaxValueDepth+1, NewTypeLiteral(TInteger), inMap)
	shapePast := depthNest(MaxValueDepth+2, NewTypeLiteral(TInteger), inMap)
	if !IsRecordShape(shapeAt) {
		t.Error("a record shape whose deepest map is at the bound is not a shape")
	}
	if ok, err := IsRecordShapeStrict(shapeAt); !ok || err != nil {
		t.Errorf("IsRecordShapeStrict at the bound = %v, %v", ok, err)
	}
	before := ValueDepthRefusals()
	if IsRecordShape(shapePast) {
		t.Error("a record shape past the bound is a shape")
	}
	if ValueDepthRefusals() == before {
		t.Error("the refused shape test was not counted")
	}
	if _, err := IsRecordShapeStrict(shapePast); !IsValueTooDeep(err) {
		t.Errorf("IsRecordShapeStrict past the bound: %v, want the refusal", err)
	}

	if !IsValueOfType(depthList(MaxValueDepth), depthListType(MaxValueDepth)) {
		t.Error("a list at the bound is not of its type")
	}
	if ok, err := IsValueOfTypeStrict(depthList(MaxValueDepth), depthListType(MaxValueDepth)); !ok || err != nil {
		t.Errorf("IsValueOfTypeStrict at the bound = %v, %v", ok, err)
	}
	if IsValueOfType(depthList(MaxValueDepth+1), depthListType(MaxValueDepth+1)) {
		t.Error("a list past the bound is of its type")
	}
	if _, err := IsValueOfTypeStrict(depthList(MaxValueDepth+1), depthListType(MaxValueDepth+1)); !IsValueTooDeep(err) {
		t.Errorf("IsValueOfTypeStrict past the bound: %v, want the refusal", err)
	}
	// A pair that is not of the type, without reaching the bound, is a plain
	// no.
	if ok, err := IsValueOfTypeStrict(NewString("s"), depthListType(3)); ok || err != nil {
		t.Errorf("IsValueOfTypeStrict of a string against a list type = %v, %v", ok, err)
	}
	// `is Type` reads a record shape on the same count.
	if !IsValueOfType(shapeAt, NewTypeLiteral(TType)) {
		t.Error("a record shape at the bound is not a Type")
	}
	if _, err := IsValueOfTypeStrict(shapePast, NewTypeLiteral(TType)); !IsValueTooDeep(err) {
		t.Errorf("is Type over a record shape past the bound: %v, want the refusal", err)
	}
}

// --- the chains ------------------------------------------------------------------

// A type's parents, a class's or a resource's, and a store's prototypes are
// chains — a program makes one as long as it likes, a refinement or a write
// at a time — and not nestings: each is read by a loop, to its end, however
// far past the bound it runs.
func TestChainsAreSequences(t *testing.T) {
	const links = 3*MaxValueDepth + 1
	r := newTestRegistry(t)

	// A type's path names every type above it. (The chain is built here
	// whole: a mint reads its parent's branch from the root, so a loop of
	// mints is quadratic in the chain's length.)
	ty := TInteger
	for i := 0; i < links; i++ {
		ty = &Type{d: &Datum{Parent: ty, tmeta: &typeMeta{Name: "c"}}}
	}
	want := TInteger.Path() + strings.Repeat("/c", links)
	if got := ty.Path(); got != want {
		t.Errorf("the path of a chain of %d types has length %d, want %d", links, len(got), len(want))
	}
	if got := r.Types.MintType("Root", nil).Path(); got != "Root" {
		t.Errorf("the path of a type with no parent = %q", got)
	}

	// A class's fields are its parents' and its own, the nearest winning.
	// Asked first in the middle of the chain, the rest of the chain is
	// merged over that answer.
	fields := func(k string, v int64) *OrderedMap {
		m := NewOrderedMap()
		m.Set(k, NewInteger(v))
		return m
	}
	root := &ClassTypeInfo{Fields: fields("root", -1)}
	cls, mid := root, root
	for i := 0; i < links; i++ {
		cls = &ClassTypeInfo{Fields: fields("k", int64(i)), Parent: cls}
		if i == links/2 {
			mid = cls
		}
	}
	if got, _ := mid.AllFields().Get("k"); !ValuesEqual(got, NewInteger(int64(links/2))) {
		t.Errorf("the middle class's k = %v", got)
	}
	all := cls.AllFields()
	if k, _ := all.Get("k"); all.Len() != 2 || !ValuesEqual(k, NewInteger(links-1)) {
		t.Errorf("the class at the end of the chain has %d fields, k = %v", all.Len(), k)
	}
	if r, ok := all.Get("root"); !ok || !ValuesEqual(r, NewInteger(-1)) {
		t.Error("the class at the end of the chain lost the root's field")
	}
	if cls.AllFields() != all {
		t.Error("a class's merged fields were not kept")
	}

	res := &ResourceTypeInfo{Fields: fields("root", -1)}
	for i := 0; i < links; i++ {
		res = &ResourceTypeInfo{Fields: fields("k", int64(i)), Parent: res}
	}
	if k, _ := res.AllFields().Get("k"); res.AllFields().Len() != 2 || !ValuesEqual(k, NewInteger(links-1)) {
		t.Errorf("the resource at the end of the chain has k = %v", k)
	}

	// A store's lookup reads its layers to the first that holds the key or
	// deleted it.
	head := &StoreInstanceInfo{Data: map[string]Value{}}
	si := head
	for i := 0; i < links; i++ {
		p := &StoreInstanceInfo{Data: map[string]Value{}}
		if i == links/2 {
			p.Deleted = map[string]bool{"shadowed": true}
		}
		si.Prototype = p
		si = p
	}
	si.Data["deep"] = NewInteger(7)
	si.Data["shadowed"] = NewInteger(8)
	if v, ok := head.Get("deep"); !ok || !ValuesEqual(v, NewInteger(7)) {
		t.Errorf("the deepest layer's key = %v, %v", v, ok)
	}
	if _, ok := head.Get("shadowed"); ok {
		t.Error("a key deleted part way down the chain was found beneath")
	}
	if _, ok := head.Get("absent"); ok {
		t.Error("a key no layer holds was found")
	}
}
