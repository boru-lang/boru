package grammar

// A custom grammar hands Go code a token's value, a node and a result, and
// reads its declarative maps (Parse.spec's options, a rule alt's c, u and
// k) a member at a time. Each converts with the form that refuses a value
// nested past core.MaxValueDepth, or one that holds itself
// (`evaluation_limit`), and the refusal goes up as it is, not as a syntax
// error. Before the count a value that holds itself ran each walk until
// the Go stack ran out, which ends the process (NUR535). (The check pass's
// fold test for a pure parser, which reads its operands the same way, is
// boru:parselang's: package modules tests it.)

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	tabnas "github.com/tabnas/parser/go"
)

// A token value that holds itself is refused, and the refusal goes up as
// it is, not as a syntax error. A node handed to an action, and the
// parse's result, are refused one level past the bound.
func TestCustomGrammarRefusesDataPastTheBound(t *testing.T) {
	r := grammarReg(t)
	core.InstallDef(r, "p", depthSelfMap())
	bindFns(t, r, map[string]string{
		"mtself": `[[rest:String] [Any] [({zz:{src:'zz' val:p}} get rest)]]`,
		"acttx":  `[[nd:Any] [Any] ['TX-HIT']]`,
	})
	grammarRun(t, r, `Parse.matcher g zed 1000000 mtself/v
Parse.rule g val {open:[{s:'#TX' a:acttx/v}]}`)
	bindValue(t, r, "zt", "Parse.parser g")
	err := grammarErr(t, r, `parse zt 'zz'`)
	if !isRefusal(err) || strings.Contains(err.Error(), "parse_syntax_error") {
		t.Fatalf("a token value that holds itself: %v, want the refusal, not a syntax error", err)
	}

	_, g := bareGrammar()
	g.r = r
	act := g.wrapAction(filterFn())
	act(&tabnas.Rule{Node: depthAnyNest(core.MaxValueDepth + 1)}, nil)
	if !core.IsValueTooDeep(g.firstErr) {
		t.Fatalf("a node a level past the bound: %v, want the refusal", g.firstErr)
	}

	if out, err := parseResult(depthAnyNest(core.MaxValueDepth)); err != nil || len(out) != 1 {
		t.Fatalf("a result at the bound: %v, %v", out, err)
	}
	if _, err := parseResult(depthAnyNest(core.MaxValueDepth + 1)); !core.IsValueTooDeep(err) {
		t.Fatalf("a result a level past the bound: %v, want the refusal", err)
	}
}

// A grammar's declarative maps are converted a member at a time: a map
// that ends at the bound is converted; one a level deeper, and one that
// holds itself, are refused — by the conversion, and by Parse.spec.
func TestGrammarSpecDepth(t *testing.T) {
	at := core.NewOrderedMap()
	at.Set("k", depthNestList(core.MaxValueDepth-1))
	if _, err := specAnyMap(at, "Parse.spec"); err != nil {
		t.Fatalf("a map that ends at the bound: %v", err)
	}
	for name, v := range map[string]core.Value{
		"a list a level past the bound": depthNestList(core.MaxValueDepth),
		"a map that holds itself":       depthSelfMap(),
	} {
		m := core.NewOrderedMap()
		m.Set("k", v)
		before := core.ValueDepthRefusals()
		_, err := specAnyMap(m, "Parse.spec")
		refusedOnce(t, name, err, before)
		out, ok, err := specDataMap(core.NewMap(m), "Parse.rule")
		if out != nil || !ok || !core.IsValueTooDeep(err) {
			t.Fatalf("specDataMap: %s: %v %v %v", name, out, ok, err)
		}
	}

	refused := func(spec string) {
		t.Helper()
		r := grammarReg(t)
		core.InstallDef(r, "p", depthSelfMap())
		bindFn(t, r, "actgot", `[[nd:Any] [Any] ['got']]`)
		if err := grammarErr(t, r, `Parse.spec g `+spec); !isRefusal(err) {
			t.Fatalf("Parse.spec g %s\n: %v, want the refusal", spec, err)
		}
	}
	refused(`{options:{rule:{start:'top'} x:p} rule:{top:{open:[{s:'#TX' a:actgot/v}]}}}`)
	for _, field := range []string{"c", "u", "k"} {
		refused(`{options:{rule:{start:'top'}} rule:{top:{open:[{s:'#TX' ` + field + `:{q:p} a:actgot/v}]}}}`)
	}
}

// A grammar's action and matcher are applied as a call would apply them
// (callParseFn): a test of a signature tried before the first that admits
// the arguments, refused past core.MaxValueDepth, is the parse's error
// (NUR535), where the refusal read as no and the catch-all took the value.
// Deep is a predicate type whose test compares x, a list nested levels
// deep, with itself: within the bound every value is a member, and past it
// the test is refused. (lang's twins for its own modules' callbacks are in
// lang/go/modules/callback_depth_test.go.)
func TestParseCallbackRefusesPastBound(t *testing.T) {
	for _, c := range []struct {
		name, callback, grammar, input string
		atBound                        int64
	}{
		{"Parse.action", `[[nd:Deep] [Any] [7] [nd:Any] [Any] [8]]`,
			`Parse.action g '@op:o:INC' cb/v  Parse.abnf g 'op = "inc" / "dec"' {start:'op'}`, "inc", 7},
		// The matcher over Deep claims the source; the catch-all claims none.
		{"Parse.matcher", `[[rest:Deep] [Any] [{src:'zz' tin:'#ZED' val:9}] [rest:Any] [Any] [None]]`,
			`Parse.matcher g zed 1000000 cb/v  Parse.rule g val {open:[{s:'#ZED' a:act42/v}]}`, "zz", 42},
	} {
		for _, levels := range []int{core.MaxValueDepth - 1, core.MaxValueDepth + 1} {
			r := grammarReg(t)
			r.Defs.Push("x", depthNestList(levels))
			if err := core.InstallType(r, "Deep", core.MarkPredicateFn(fnValue(t, r, `[[v:Any] [Any] [x deq x]]`))); err != nil {
				t.Fatal(err)
			}
			bindFns(t, r, map[string]string{"cb": c.callback, "act42": `[[nd:Any] [Any] [42]]`})
			grammarRun(t, r, c.grammar)
			bindValue(t, r, "p", "Parse.parser g")
			if levels < core.MaxValueDepth {
				oneInteger(t, c.name+" at the bound", grammarRun(t, r, `parse p '`+c.input+`'`), c.atBound)
				continue
			}
			if err := grammarErr(t, r, `parse p '`+c.input+`'`); !core.IsValueTooDeep(err) {
				t.Errorf("%s past the bound: %v, want the refusal", c.name, err)
			}
		}
	}
}
