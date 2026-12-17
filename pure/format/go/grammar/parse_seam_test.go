package grammar

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	tabnas "github.com/tabnas/parser/go"
)

// Every builder word's handler declines a first argument that is no
// grammar (asParseGrammar).
func TestParseBuilderBadGrammar(t *testing.T) {
	r := testRegistry(t)
	bad := core.NewInteger(0)
	if _, err := parseAbnfHandler([]core.Value{bad, core.NewString("x")}, nil, nil, r); err == nil {
		t.Error("Parse.abnf: non-grammar should error")
	}
	if _, err := parseSpecHandler([]core.Value{bad, emptyOpts()}, nil, nil, r); err == nil {
		t.Error("Parse.spec: non-grammar should error")
	}
	if _, err := parseRuleHandler([]core.Value{bad, core.NewAtom("v"), emptyOpts()}, nil, nil, r); err == nil {
		t.Error("Parse.rule: non-grammar should error")
	}
	if _, err := parseTokenHandler([]core.Value{bad, core.NewString("#Z"), core.NewString("z")}, nil, nil, r); err == nil {
		t.Error("Parse.token: non-grammar should error")
	}
	if _, err := parseMatcherHandler([]core.Value{bad, core.NewAtom("m"), core.NewInteger(1), filterFn()}, nil, nil, r); err == nil {
		t.Error("Parse.matcher: non-grammar should error")
	}
	if _, err := parseActionHandler([]core.Value{bad, core.NewString("@a"), filterFn()}, nil, nil, r); err == nil {
		t.Error("Parse.action: non-grammar should error")
	}
}

// The builder words' handlers decline an argument that passes the
// signature but is not concrete (a type literal).
func TestParseBuilderBadArgs(t *testing.T) {
	r := testRegistry(t)
	gv, _ := bareGrammar()

	if _, err := parseAbnfHandler([]core.Value{gv, stringLit()}, nil, nil, r); err == nil {
		t.Error("Parse.abnf: non-concrete src should error")
	}
	if _, err := parseRuleHandler([]core.Value{gv, core.NewTypeLiteral(core.TAtom), emptyOpts()}, nil, nil, r); err == nil {
		t.Error("Parse.rule: non-concrete name should error")
	}
	if _, err := parseTokenHandler([]core.Value{gv, stringLit(), core.NewString("z")}, nil, nil, r); err == nil {
		t.Error("Parse.token: non-concrete name should error")
	}
	if _, err := parseTokenHandler([]core.Value{gv, core.NewString("#Z"), stringLit()}, nil, nil, r); err == nil {
		t.Error("Parse.token: non-concrete literal should error")
	}
	if _, err := parseMatcherHandler([]core.Value{gv, core.NewTypeLiteral(core.TAtom), core.NewInteger(1), filterFn()}, nil, nil, r); err == nil {
		t.Error("Parse.matcher: non-concrete name should error")
	}
	if _, err := parseMatcherHandler([]core.Value{gv, core.NewAtom("m"), core.NewTypeLiteral(core.TInteger), filterFn()}, nil, nil, r); err == nil {
		t.Error("Parse.matcher: non-concrete priority should error")
	}
	if _, err := parseActionHandler([]core.Value{gv, stringLit(), filterFn()}, nil, nil, r); err == nil {
		t.Error("Parse.action: non-concrete ref should error")
	}
}

// Parse.parser's handler declines a value that is no grammar.
func TestParseParserHandlerArgs(t *testing.T) {
	r := testRegistry(t)
	h := parseParserHandlerFor(r)
	if _, err := h([]core.Value{core.NewInteger(5)}, nil, nil, r); err == nil {
		t.Error("Parse.parser: non-grammar should error")
	}
}

// A parser's handler declines a source that is not concrete.
func TestParseHandlerSrcError(t *testing.T) {
	r := testRegistry(t)
	_, g := bareGrammar()
	h := g.parseHandler("k")
	if _, err := h([]core.Value{stringLit()}, nil, nil, r); err == nil {
		t.Error("parseHandler: non-concrete src should error")
	}
}

// applySpecMap's failures for a spec that is not concrete and for ref,
// rule and matcher sections that are no maps; and the abnf section as a
// bare String.
func TestParseApplySpecMapArms(t *testing.T) {
	r := testRegistry(t)

	if _, g := bareGrammar(); applySpecMap(g, core.NewTypeLiteral(core.TMap), r, false) == nil {
		t.Error("applySpecMap: non-concrete spec should error")
	}
	for _, section := range []string{"ref", "rule", "matcher"} {
		bad := core.NewOrderedMap()
		bad.Set(section, core.NewInteger(5))
		if _, g := bareGrammar(); applySpecMap(g, core.NewMap(bad), r, false) == nil {
			t.Errorf("applySpecMap: a %s section that is no map should error", section)
		}
	}

	abnfStr := core.NewOrderedMap()
	abnfStr.Set("abnf", core.NewString(`op = "inc"`))
	_, g := bareGrammar()
	if err := applySpecMap(g, core.NewMap(abnfStr), r, false); err != nil {
		t.Errorf("applySpecMap: a bare-String abnf entry should apply, got %v", err)
	}
	if len(g.steps) == 0 {
		t.Error("applySpecMap: a bare-String abnf entry should defer a step")
	}
}

// The lenient dry pass passes over a concrete section whose ENTRIES are
// not concrete.
func TestParseApplySpecMapLenientEntrySkips(t *testing.T) {
	r := testRegistry(t)
	spec := core.NewOrderedMap()
	// abnf: a concrete LIST holding an element that is not concrete.
	spec.Set("abnf", core.NewList([]core.Value{core.NewTypeLiteral(core.TString)}))
	// matcher: a concrete MAP whose entry is not concrete.
	mm := core.NewOrderedMap()
	mm.Set("m", core.NewTypeLiteral(core.TMap))
	spec.Set("matcher", core.NewMap(mm))

	_, g := bareGrammar()
	if err := applySpecMap(g, core.NewMap(spec), r, true); err != nil {
		t.Errorf("entries that are not concrete should be passed over, got %v", err)
	}
}

// A spec rule's deferred step fails when it is replayed: here, an alternate
// whose backtrack ref the grammar does not hold.
func TestParseApplySpecMapRuleStepError(t *testing.T) {
	r := testRegistry(t)
	alt := core.NewOrderedMap()
	alt.Set("s", core.NewString("#TX"))
	alt.Set("b", core.NewString("nosuch"))
	val := core.NewOrderedMap()
	val.Set("open", core.NewList([]core.Value{core.NewMap(alt)}))
	rule := core.NewOrderedMap()
	rule.Set("val", core.NewMap(val))
	spec := core.NewOrderedMap()
	spec.Set("rule", core.NewMap(rule))

	_, g := bareGrammar()
	if err := applySpecMap(g, core.NewMap(spec), r, false); err != nil {
		t.Fatalf("applySpecMap defers, and should not error yet: %v", err)
	}
	var stepErr error
	for _, s := range g.steps {
		if e := s(); e != nil {
			stepErr = e
		}
	}
	if stepErr == nil {
		t.Error("a rule with an unknown backtrack ref should fail at step replay")
	}
}

// ruleMapToSpec refuses a spec it cannot read as a map and a close that is
// no list, and altMapToSpec takes the p and r fields.
func TestParseRuleMapToSpecArms(t *testing.T) {
	r := testRegistry(t)
	_, g := bareGrammar()

	if _, err := ruleMapToSpec(g, "val", core.NewExtension(core.TMap, "unreadable"), r); err == nil ||
		!strings.Contains(err.Error(), "parse_bad_rule") {
		t.Errorf("ruleMapToSpec: a spec AsMap cannot read: %v, want parse_bad_rule", err)
	}

	closeBad := core.NewOrderedMap()
	closeBad.Set("close", core.NewString("nope"))
	if _, err := ruleMapToSpec(g, "val", core.NewMap(closeBad), r); err == nil {
		t.Error("ruleMapToSpec: a close that is no list should error")
	}

	alt := core.NewOrderedMap()
	alt.Set("s", core.NewString("#TX"))
	alt.Set("p", core.NewString("child"))
	alt.Set("r", core.NewString("child"))
	rule := core.NewOrderedMap()
	rule.Set("open", core.NewList([]core.Value{core.NewMap(alt)}))
	if _, err := ruleMapToSpec(g, "val", core.NewMap(rule), r); err != nil {
		t.Errorf("ruleMapToSpec: the p and r fields should be accepted, got %v", err)
	}
}

// An action outside a parse (no live registry) does nothing.
func TestParseWrapActionGuard(t *testing.T) {
	_, g := bareGrammar() // g.r == nil
	act := g.wrapAction(filterFn())
	act(nil, nil) // must not panic: the guard returns at once
}

// A matcher outside a parse (no live registry) claims nothing, and so does
// one whose cursor is at the end of the source.
func TestParseWrapMatcherGuards(t *testing.T) {
	r := testRegistry(t)
	_, g := bareGrammar()

	mt := g.wrapMatcher(filterFn())
	if tok := mt(nil, nil); tok != nil {
		t.Error("wrapMatcher: with no live registry it should claim nothing")
	}

	g.r = r
	mtEmpty := g.wrapMatcher(filterFn())
	if tok := mtEmpty(tabnas.NewLex("", g.j.Config()), nil); tok != nil {
		t.Error("wrapMatcher: at the end of the source it should claim nothing")
	}
}

// A matcher whose callback answers nothing, or None, claims nothing, and
// neither is an error.
func TestParseWrapMatcherResults(t *testing.T) {
	r := testRegistry(t)

	_, ge := bareGrammar()
	ge.r = r
	mtEmpty := ge.wrapMatcher(fnValue(t, r, `[[rest:String] [] []]`))
	if tok := mtEmpty(tabnas.NewLex("abc", ge.j.Config()), nil); tok != nil {
		t.Error("wrapMatcher: a callback that answers nothing should not match")
	}
	if ge.firstErr != nil {
		t.Errorf("wrapMatcher: an answer of nothing is not an error, got %v", ge.firstErr)
	}

	_, gn := bareGrammar()
	gn.r = r
	mtNone := gn.wrapMatcher(fnValue(t, r, `[[rest:String] [Any] [None]]`))
	if tok := mtNone(tabnas.NewLex("abc", gn.j.Config()), nil); tok != nil {
		t.Error("wrapMatcher: a None answer should not match")
	}
	if gn.firstErr != nil {
		t.Errorf("wrapMatcher: a None answer is not an error, got %v", gn.firstErr)
	}
}

// applyMatchers leaves Config.CustomMatchers sorted by priority even when
// the matchers were added out of order: the tabnas lexer interleaves them
// with its own bands by priority, so an entry out of order would run too
// late to claim its tokens. (Nothing calls the functions, only wraps them,
// so a zero Value is enough.)
func TestParseMatcherSort(t *testing.T) {
	g := &parseGrammar{j: tabnas.Make()}
	// Added high, low, middle: not in order.
	g.matchers = []pendingMatcher{
		{name: "high", prio: 1000002, fn: core.Value{}},
		{name: "low", prio: 1000000, fn: core.Value{}},
		{name: "mid", prio: 1000001, fn: core.Value{}},
	}

	g.applyMatchers()

	got := g.j.Config().CustomMatchers
	if len(got) < 3 {
		t.Fatalf("want at least the 3 custom matchers, got %d", len(got))
	}
	prev := got[0].Priority
	for i, m := range got {
		if m.Priority < prev {
			t.Fatalf("CustomMatchers not sorted by priority at index %d: %d after %d", i, m.Priority, prev)
		}
		prev = m.Priority
	}
}
