package check

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The check pass's walks of a value count their depth (value_depth.go): each
// reads a value at the bound to its end, and gives its careful answer for one
// a level past it, counting the refusal.

// nestIn is inner inside levels containers made by wrap.
func nestIn(levels int, inner core.Value, wrap func(core.Value) core.Value) core.Value {
	v := inner
	for i := 0; i < levels; i++ {
		v = wrap(v)
	}
	return v
}

func depthInList(v core.Value) core.Value { return core.NewList([]core.Value{v}) }

func depthInMap(v core.Value) core.Value {
	om := core.NewOrderedMap()
	om.Set("k", v)
	return core.NewMap(om)
}

func depthInUnion(v core.Value) core.Value { return core.NewDisjunct([]core.Value{v}) }

// refusedSince fails the test when no walk refused since before.
func refusedSince(t *testing.T, what string, before uint64) {
	t.Helper()
	if core.ValueDepthRefusals() == before {
		t.Errorf("%s: the refusal was not counted", what)
	}
}

var depthWraps = []struct {
	name string
	wrap func(core.Value) core.Value
}{
	{"lists", depthInList},
	{"maps", depthInMap},
}

// --- the sentinel scan -----------------------------------------------------------

// The sentinel scan reads a body a container at a time: what a container
// holds is a level below it, and a child element a level below its parent.
// Each kind of container is put where its contents sit at the bound — read to
// their end, with no sentinel — and then a list deeper, where the scan is
// refused, counts it, and answers that there is a sentinel: the code-effect
// analysis it gates declines.
func TestValueHasSentinelDepth(t *testing.T) {
	one := core.NewInteger(1)
	om := core.NewOrderedMap()
	om.Set("k", one)
	child := core.XmlTmpl{Tag: "i", Cren: []core.XmlCren{{Kind: core.XmlCrenExpr, Expr: []core.Value{one}}}}
	childOnly := core.NewXmlInterp(core.XmlTmpl{Tag: "p", Cren: []core.XmlCren{{Kind: core.XmlCrenChild, Child: &child}}})
	for _, c := range []struct {
		name      string
		container core.Value
		in        int // the levels from the container down to the integer
	}{
		{"list", depthInList(one), 1},
		{"map", core.NewMap(om), 1},
		{"paren", core.NewParenExpr([]core.Value{one}), 1},
		{"interpolation", core.NewInterpString([]core.InterpPart{{Lit: "x="}, {Expr: []core.Value{one}}}), 1},
		{"xml attribute", core.NewXmlInterp(core.XmlTmpl{Tag: "p", Attr: []core.XmlAttrTmpl{{
			Name: "a", Parts: []core.InterpPart{{Expr: []core.Value{one}}}}}}), 1},
		{"xml hole", core.NewXmlInterp(core.XmlTmpl{Tag: "p", Cren: []core.XmlCren{{Kind: core.XmlCrenExpr, Expr: []core.Value{one}}}}), 1},
		{"xml child", childOnly, 2},
	} {
		if valueHasSentinel(nestIn(core.MaxValueDepth-c.in, c.container, depthInList)) {
			t.Errorf("%s: a body read to its end has no sentinel", c.name)
		}
		before := core.ValueDepthRefusals()
		if !valueHasSentinel(nestIn(core.MaxValueDepth-c.in+1, c.container, depthInList)) {
			t.Errorf("%s: a body nested past the bound has a sentinel", c.name)
		}
		refusedSince(t, c.name, before)
	}
	// The child element is itself the level past the bound.
	before := core.ValueDepthRefusals()
	if !valueHasSentinel(nestIn(core.MaxValueDepth, childOnly, depthInList)) {
		t.Error("a child element past the bound has a sentinel")
	}
	refusedSince(t, "xml child element", before)
	// A sentinel at the bound is found where it is.
	if !valueHasSentinel(nestIn(core.MaxValueDepth, core.NewWord("break"), depthInList)) {
		t.Error("a break at the bound is a sentinel")
	}
}

// --- the carrier tests -----------------------------------------------------------

// A tree is read for carriers a member at a time. An integer at the bound is
// read, and the tree has no carriers; a carrier there is found. One level
// more is refused and counted, and the tree has carriers: the construction's
// validation defers to the runtime constructor.
func TestValueTreeHasCarriersDepth(t *testing.T) {
	for _, s := range depthWraps {
		if valueTreeHasCarriers(nestIn(core.MaxValueDepth, core.NewInteger(1), s.wrap)) {
			t.Errorf("%s: a tree read to its end has no carriers", s.name)
		}
		if !valueTreeHasCarriers(nestIn(core.MaxValueDepth, core.NewCarrier(core.TInteger), s.wrap)) {
			t.Errorf("%s: a carrier at the bound is found", s.name)
		}
		before := core.ValueDepthRefusals()
		if !valueTreeHasCarriers(nestIn(core.MaxValueDepth+1, core.NewInteger(1), s.wrap)) {
			t.Errorf("%s: a tree nested past the bound has carriers", s.name)
		}
		refusedSince(t, "valueTreeHasCarriers "+s.name, before)
	}
}

// The interpolation's probe reads the same way: past the bound the value
// carries a carrier, so the interpolation stays dynamic.
func TestValueCarriesCarrierDepth(t *testing.T) {
	for _, s := range depthWraps {
		if valueCarriesCarrier(nestIn(core.MaxValueDepth, core.NewInteger(1), s.wrap)) {
			t.Errorf("%s: a value read to its end carries no carrier", s.name)
		}
		if !valueCarriesCarrier(nestIn(core.MaxValueDepth, core.NewCarrier(core.TInteger), s.wrap)) {
			t.Errorf("%s: a carrier at the bound is found", s.name)
		}
		before := core.ValueDepthRefusals()
		if !valueCarriesCarrier(nestIn(core.MaxValueDepth+1, core.NewInteger(1), s.wrap)) {
			t.Errorf("%s: a value nested past the bound carries a carrier", s.name)
		}
		refusedSince(t, "valueCarriesCarrier "+s.name, before)
	}
}

// --- the shaped-method window ----------------------------------------------------

// A window token is read for an evaluation-fixed value a member at a time. A
// token whose integer sits at the bound is fixed; one level more is refused
// and counted, and the token is not fixed: the model declines the window.
func TestEvalFixedWindowTokenDepth(t *testing.T) {
	for _, s := range depthWraps {
		if !evalFixedWindowToken(nestIn(core.MaxValueDepth, core.NewInteger(1), s.wrap)) {
			t.Errorf("%s: a token read to its end is fixed", s.name)
		}
		before := core.ValueDepthRefusals()
		if evalFixedWindowToken(nestIn(core.MaxValueDepth+1, core.NewInteger(1), s.wrap)) {
			t.Errorf("%s: a token nested past the bound is not fixed", s.name)
		}
		refusedSince(t, "evalFixedWindowToken "+s.name, before)
	}
}

// --- the fold's veto ---------------------------------------------------------------

// A folded expression is read for a carrier-bound word as its kernel twin
// reads it for an effect: what a token holds is a level down. An expression
// whose word sits at the bound is read to its end, and its word is no
// carrier's; one list more is refused and counted, and the fold is declined.
// The token after the refused one is not read.
func TestExprRefsCarrierDepth(t *testing.T) {
	r := newTestRegistry(t)
	e := core.NewTop(r)
	done := r.Check.Begin()
	defer done()
	r.Defs.Push("kw", core.NewInteger(7))
	for _, s := range depthWraps {
		items := func(levels int) []core.Value {
			return []core.Value{nestIn(levels, core.NewWord("kw"), s.wrap), core.NewInteger(2)}
		}
		if exprRefsCarrier(e, items(core.MaxValueDepth)) {
			t.Errorf("%s: an expression read to its end refs no carrier", s.name)
		}
		before := core.ValueDepthRefusals()
		if !exprRefsCarrier(e, items(core.MaxValueDepth+1)) {
			t.Errorf("%s: an expression nested past the bound declines the fold", s.name)
		}
		refusedSince(t, "exprRefsCarrier "+s.name, before)
	}
}

// --- a declared return's refinement, and the residual's disjointness ------------

// A residual union is read for disjointness an alternative at a time. A
// String residual whose alternatives nest to the bound is read to its end,
// and is provably outside Integer. One union more is refused and counted, and
// the residual is not provably disjoint: the run's RET check decides.
func TestResidualProvablyDisjointDepth(t *testing.T) {
	str := core.NewCarrier(core.TString)
	if !residualProvablyDisjoint(nestIn(core.MaxValueDepth, str, depthInUnion), core.TInteger) {
		t.Error("a residual read to its end is provably outside Integer")
	}
	before := core.ValueDepthRefusals()
	if residualProvablyDisjoint(nestIn(core.MaxValueDepth+1, str, depthInUnion), core.TInteger) {
		t.Error("a residual nested past the bound is not provably disjoint")
	}
	refusedSince(t, "residualProvablyDisjoint", before)
}

// A return pattern's union is read for a refinement an alternative at a time,
// and the residual's alternatives on the same count. A plain type at the
// bound is read, and decides; one union more is refused and counted, and the
// pattern is undecided. A refinement of String halfway down, over an Integer
// residual whose own alternatives take the count the rest of the way, is read
// to its end and decides (the residual is outside String); one alternative
// more in the residual is refused, and the refinement is undecided.
func TestRefinementUndecidedDepth(t *testing.T) {
	got := core.NewCarrier(core.TInteger)
	plain := core.NewTypeLiteral(core.TString)
	if refinementUndecided(nestIn(core.MaxValueDepth, plain, depthInUnion), got) {
		t.Error("a pattern read to its end with no refinement decides")
	}
	before := core.ValueDepthRefusals()
	if !refinementUndecided(nestIn(core.MaxValueDepth+1, plain, depthInUnion), got) {
		t.Error("a pattern nested past the bound is undecided")
	}
	refusedSince(t, "refinementUndecided", before)

	refined := core.NewDepScalar(core.DepGT, core.NewString("a"))
	half := core.MaxValueDepth / 2
	pattern := nestIn(half, refined, depthInUnion)
	if refinementUndecided(pattern, nestIn(core.MaxValueDepth-half, got, depthInUnion)) {
		t.Error("a residual outside the refinement's base, read to its end, decides")
	}
	before = core.ValueDepthRefusals()
	if !refinementUndecided(pattern, nestIn(core.MaxValueDepth-half+1, got, depthInUnion)) {
		t.Error("a residual that takes the count past the bound leaves the refinement undecided")
	}
	refusedSince(t, "refinementUndecided over the residual", before)
}

// --- a body's span ----------------------------------------------------------------

// A body's span ends at its last token at any depth. A token at the bound is
// read, and the span ends there. One list more is refused and counted, and
// the walk stops whole: the span ends at the last position read, and the
// token after the refused one is not read.
func TestBodySpanEndDepth(t *testing.T) {
	at := func(v core.Value, row int) core.Value {
		v.SetPos(core.SrcPos{Row: row, Col: 1})
		return v
	}
	body := func(levels int) []core.Value {
		return []core.Value{
			at(core.NewInteger(1), 2),
			nestIn(levels, at(core.NewInteger(2), 7), depthInList),
			at(core.NewInteger(3), 3),
		}
	}
	if end := bodySpanEnd(body(core.MaxValueDepth)); end.Row != 7 {
		t.Errorf("a body read to its end ends at its deepest token's row 7, got %d", end.Row)
	}
	before := core.ValueDepthRefusals()
	if end := bodySpanEnd(body(core.MaxValueDepth + 1)); end.Row != 2 {
		t.Errorf("a body past the bound ends at the last position read, row 2, got %d", end.Row)
	}
	refusedSince(t, "bodySpanEnd", before)
}
