package grammar

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	tabnasabnf "github.com/tabnas/abnf/go"
	tabnas "github.com/tabnas/parser/go"
)

// Parse.spec's happy path: options (a fixed token, and v), a ref action
// and a rule that names it — the whole grammar as one declarative map —
// then the parser and a parse.
func TestParseSpecWholeGrammar(t *testing.T) {
	r := grammarReg(t)
	bindFn(t, r, "act7", `[[nd:Any] [Any] [7]]`)
	grammarRun(t, r, `Parse.spec g {
  v: 1
  options: {fixed:{token:{'#PL':'+'}}}
  ref: {'@hit': act7/v}
  rule: {val:{open:[{s:'#PL' a:'@hit'}]}}
}`)
	bindValue(t, r, "sfull", "Parse.parser g")
	oneInteger(t, "parse sfull '+'", grammarRun(t, r, `parse sfull '+'`), 7)
}

// A ref may name a list of functions (composeAltActions), and the abnf
// section is a String, a {src:…} map or a list of entries.
func TestParseSpecRefListAndAbnfForms(t *testing.T) {
	// Two actions on one ref run in order: the second's answer is the node.
	// (/v keeps the functions values inside the evaluated list literal.)
	r := grammarReg(t)
	bindFns(t, r, map[string]string{"act1": `[[nd:Any] [Any] [1]]`, "act2": `[[nd:Any] [Any] [2]]`})
	grammarRun(t, r, `Parse.spec g {
  ref: {'@two': [act1/v act2/v]}
  rule: {val:{open:[{s:'#NR' a:'@two'}]}}
}`)
	bindValue(t, r, "stwo", "Parse.parser g")
	oneInteger(t, "composed ref actions", grammarRun(t, r, `parse stwo '5'`), 2)

	for _, c := range []struct{ name, spec, input string }{
		{"a {src:…} map entry", `{abnf:{src:'op = "inc" / "dec"' start:'op'}}`, "inc"},
		{"a list of entries", `{abnf:[{src:'op = "inc" / "dec"' start:'op'}]}`, "dec"},
	} {
		r := grammarReg(t)
		grammarRun(t, r, `Parse.spec g `+c.spec)
		bindValue(t, r, "p", "Parse.parser g")
		if err := grammarErr(t, r, `parse p '`+c.input+`'`); err != nil {
			t.Errorf("abnf as %s should build and parse: %v", c.name, err)
		}
	}
}

// Parse.spec's matcher section: the matchers it collects are applied when
// the parser is built, and one that declines leaves the lexer as it was.
func TestParseSpecMatcherSection(t *testing.T) {
	r := grammarReg(t)
	bindFn(t, r, "mtdecline", `[[rest:String] [Any] [None]]`)
	grammarRun(t, r, `Parse.spec g {matcher:{skip:{priority:1000000 fn:mtdecline/v}}}`)
	bindValue(t, r, "smtch", "Parse.parser g")
	if err := grammarErr(t, r, `parse smtch '1'`); err != nil {
		t.Errorf("a declining spec matcher should leave normal lexing intact: %v", err)
	}
}

// The whole-grammar map's shape failures, a section at a time.
func TestParseSpecNegatives(t *testing.T) {
	cases := []struct{ name, spec, want string }{
		{"unknown section", `{bogus:1}`, "unknown section"},
		{"options non-map", `{options:'x'}`, "must be a map of"},
		{"v non-integer", `{v:'x'}`, "v must be an Integer"},
		{"v out of range", `{v:99}`, "schema version"},
		{"ref without @", `{ref:{hit:act1/v}}`, "must start with '@'"},
		{"ref non-function", `{ref:{'@x':42}}`, "must be a Function"},
		{"abnf map missing src", `{abnf:{start:'op'}}`, "src:String"},
		{"abnf wrong type", `{abnf:42}`, "must be a String"},
		{"matcher entry non-map", `{matcher:{m:42}}`, "{priority fn} map"},
		{"matcher missing priority", `{matcher:{m:{fn:mtdecline/v}}}`, "priority must be an Integer"},
		{"matcher missing fn", `{matcher:{m:{priority:1}}}`, "fn must be a Function"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := grammarReg(t)
			bindFns(t, r, map[string]string{"act1": `[[nd:Any] [Any] [1]]`, "mtdecline": `[[x:String] [Any] [None]]`})
			wantErr(t, c.name, grammarErr(t, r, `Parse.spec g `+c.spec), c.want)
		})
	}
}

// altMapToSpec's fields: b (an Integer), g, n counters, the c, u and k data
// maps with nested values, and the list-of-actions form (a function value
// followed by a '@ref').
//
// The `c` condition key is a DOTTED PATH onto a rule property, so a counter
// condition is `c:{'n.k1':0}`, not `c:{k1:0}`. The bare-name form parsed
// until tabnas/parser v0.8.0 and did nothing at all: an unrooted path can
// never resolve, so the guard failed open forever. v0.8.0 rejects it while
// the grammar is built, which is what exposed this row as vacuous.
func TestParseRuleAltFields(t *testing.T) {
	r := grammarReg(t)
	bindFns(t, r, map[string]string{"actid": `[[nd:Any] [Any] [nd]]`, "act5": `[[nd:Any] [Any] [5]]`})
	grammarRun(t, r, `Parse.action g '@hit' actid/v
Parse.rule g val {open:[
  {s:'#NR' b:1 g:'gg' n:{k1:1} c:{'n.k1':0} u:{ux:1 deep:{d:2} lx:[1 'a' 2.5]} k:{kx:'s'}}
  {s:'#TX' a:[act5/v '@hit']}
]}`)
	bindValue(t, r, "ralt", "Parse.parser g")
	oneInteger(t, "parse ralt 'xy'", grammarRun(t, r, `parse ralt 'xy'`), 5)
}

// b as a String names a backtrack function; one the grammar does not hold
// fails loudly when the parser is built.
func TestParseRuleBacktrackString(t *testing.T) {
	r := grammarReg(t)
	grammarRun(t, r, `Parse.rule g val {open:[{s:'#TX' b:'nosuch'}]}`)
	wantErr(t, "an unknown backtrack ref", grammarErr(t, r, `Parse.parser g`), "unknown backtrack")
}

// ruleMapToSpec's and altMapToSpec's compile failures.
func TestParseRuleNegatives(t *testing.T) {
	cases := []struct{ name, rule, want string }{
		{"alt non-map", `{open:[42]}`, "each alternate must be a map"},
		{"c non-map", `{open:[{s:'#NR' c:5}]}`, "condition must be a declarative map"},
		{"u non-map", `{open:[{s:'#NR' u:5}]}`, "custom props must be a map"},
		{"k non-map", `{open:[{s:'#NR' k:5}]}`, "propagated props must be a map"},
		{"a list bad element", `{open:[{s:'#NR' a:[42]}]}`, "each action must be a Function"},
		{"open non-list", `{open:'nope'}`, "must be a list of alternates"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := grammarReg(t)
			wantErr(t, c.name, grammarErr(t, r, `Parse.rule g val `+c.rule), c.want)
		})
	}
}

// Parse.token adds a fixed lexer token, and a declarative alternate can
// carry a function as its action.
func TestParseTokenAndInlineAction(t *testing.T) {
	r := grammarReg(t)
	bindFn(t, r, "act3", `[[nd:Any] [Any] [3]]`)
	grammarRun(t, r, `Parse.token g '#ZZ' 'zz'
Parse.rule g val {open:[{s:'#ZZ' a:act3/v}]}`)
	bindValue(t, r, "tk", "Parse.parser g")
	oneInteger(t, "parse tk 'zz'", grammarRun(t, r, `parse tk 'zz'`), 3)
}

// wrapMatcher's happy path: a matcher that CLAIMS a prefix. With tin it
// names a fresh token a rule alternate is gated on; without, the token is
// #TX.
func TestParseMatcherMatches(t *testing.T) {
	r := grammarReg(t)
	bindFns(t, r, map[string]string{
		"mtzed":  `[[rest:String] [Any] [({zz:{src:'zz' tin:'#ZED' val:9}} get rest)]]`,
		"actzed": `[[nd:Any] [Any] ['ZED-HIT']]`,
	})
	grammarRun(t, r, `Parse.matcher g zed 1000000 mtzed/v
Parse.rule g val {open:[{s:'#ZED' a:actzed/v}]}`)
	bindValue(t, r, "zk", "Parse.parser g")
	oneString(t, "parse zk 'zz'", grammarRun(t, r, `parse zk 'zz'`), "ZED-HIT")

	// The default token (#TX), the value riding the token.
	r2 := grammarReg(t)
	bindFns(t, r2, map[string]string{
		"mttx":  `[[rest:String] [Any] [({zz:{src:'zz' val:'ZED'}} get rest)]]`,
		"acttx": `[[nd:Any] [Any] ['TX-HIT']]`,
	})
	grammarRun(t, r2, `Parse.matcher g zed 1000000 mttx/v
Parse.rule g val {open:[{s:'#TX' a:acttx/v}]}`)
	bindValue(t, r2, "zt", "Parse.parser g")
	oneString(t, "parse zt 'zz'", grammarRun(t, r2, `parse zt 'zz'`), "TX-HIT")
}

// wrapMatcher's failures: a map without src, a src that is not a prefix of
// the rest, an answer that is no map, a callback that raises, and one that
// takes the wrong arguments.
func TestParseMatcherContract(t *testing.T) {
	cases := []struct{ name, matcher, want string }{
		{"missing src", `[[rest:String] [Any] [{tin:'#TX'}]]`, "non-empty 'src'"},
		{"src not a prefix", `[[rest:String] [Any] [{src:'qq'}]]`, "not a prefix"},
		{"non-map result", `[[rest:String] [Any] [999]]`, "must return None or a"},
		{"callback raises", `[[rest:String] [Any] [raise "boom"]]`, "parse_syntax_error"},
		{"wrong arity callback", `[[a:String b:String] [Any] [None]]`, "no matching callback signature"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := grammarReg(t)
			bindFn(t, r, "mt", c.matcher)
			grammarRun(t, r, `Parse.matcher g m 1000000 mt/v
Parse.abnf g "op = \"inc\"" {start:'op'}`)
			bindValue(t, r, "mk", "Parse.parser g")
			wantErr(t, c.name, grammarErr(t, r, `parse mk 'zzz'`), c.want)
		})
	}
}

// wrapAction captures a raising action's error: the parse fails loudly.
func TestParseActionRaises(t *testing.T) {
	r := grammarReg(t)
	bindFn(t, r, "actraise", `[[nd:Any] [Any] [raise "kaput"]]`)
	grammarRun(t, r, `Parse.action g '@op:o:INC' actraise/v
Parse.abnf g "op = \"inc\" / \"dec\"" {start:'op'}`)
	bindValue(t, r, "ar", "Parse.parser g")
	wantErr(t, "a raising action", grammarErr(t, r, `parse ar 'inc'`), "parse_syntax_error")
}

// Parse.action's ref starts with '@'.
func TestParseActionRefContract(t *testing.T) {
	r := grammarReg(t)
	bindFn(t, r, "actid", `[[nd:Any] [Any] [nd]]`)
	wantErr(t, "a ref without @", grammarErr(t, r, `Parse.action g 'hit' actid/v`), "must start with '@'")
}

// Two Parse.action calls on one mark ref compose (composeAltActions): both
// run, in order.
func TestParseMultipleActionsCompose(t *testing.T) {
	r := grammarReg(t)
	bindFns(t, r, map[string]string{"act1": `[[nd:Any] [Any] [1]]`, "actadd": `[[nd:Any] [Any] [nd add 10]]`})
	grammarRun(t, r, `Parse.action g '@op:o:INC' act1/v
Parse.action g '@op:o:INC' actadd/v
Parse.abnf g "op = \"inc\"" {start:'op'}`)
	bindValue(t, r, "comp", "Parse.parser g")
	// The first sets 1, the second adds 10.
	oneInteger(t, "composed actions", grammarRun(t, r, `parse comp 'inc'`), 11)
}

// abnfOptsFrom reads the whole option set.
func TestParseAbnfOpts(t *testing.T) {
	r := grammarReg(t)
	grammarRun(t, r, `Parse.abnf g "op = \"inc\" / \"dec\"" {start:'op' tag:'t1' builtins:true marks:false}`)
	bindValue(t, r, "ao", "Parse.parser g")
	if err := grammarErr(t, r, `parse ao 'inc'`); err != nil {
		t.Errorf("abnf with the full opts map should build and parse: %v", err)
	}
}

// ensureOpen on every builder word: a grammar Parse.parser consumed
// declines every later change, and a second parser.
func TestParseSingleUsePerWord(t *testing.T) {
	tails := []struct{ name, tail string }{
		{"abnf", `Parse.abnf g 'x = "a"' {start:'x'}`},
		{"spec", `Parse.spec g {v:1}`},
		{"rule", `Parse.rule g val {open:[{s:'#NR'}]}`},
		{"token", `Parse.token g '#ZZ' 'zz'`},
		{"matcher", `Parse.matcher g m 1000000 mtdecline/v`},
		{"action", `Parse.action g '@a' actid/v`},
		{"second parser", `Parse.parser g`},
	}
	for _, c := range tails {
		t.Run(c.name, func(t *testing.T) {
			r := grammarReg(t)
			bindFns(t, r, map[string]string{"mtdecline": `[[x:String] [Any] [None]]`, "actid": `[[nd:Any] [Any] [nd]]`})
			grammarRun(t, r, `Parse.abnf g 'op = "inc"' {start:'op'}`)
			bindValue(t, r, "su", "Parse.parser g")
			wantErr(t, c.name+" after Parse.parser", grammarErr(t, r, c.tail), "parse_grammar_done")
		})
	}
}

// Parse.parser's compile failures: a deferred grammar step that cannot
// build — malformed ABNF, or a spec token whose regexp cannot compile.
// And a parser bound to a built-in kind's name does not shadow the kind.
func TestParseParserFailures(t *testing.T) {
	r := grammarReg(t)
	grammarRun(t, r, `Parse.abnf g "= = ="`)
	wantErr(t, "malformed ABNF", grammarErr(t, r, `Parse.parser g`), "parse_bad_grammar")

	rBad := grammarReg(t)
	grammarRun(t, rBad, `Parse.spec g {options:{match:{token:{'#BX':'@/[[/'}}}}`)
	wantErr(t, "a spec token regexp that cannot compile", grammarErr(t, rBad, `Parse.parser g`), "parse_bad_grammar")

	// There is no kind-name collision: the parser is a VALUE bound to a
	// name, and a built-in kind wins the `parse <name>` lookup — the
	// binding is legal, and the sugar still reaches the built-in json.
	r2 := grammarReg(t)
	grammarRun(t, r2, `Parse.abnf g 'x = "a"' {start:'x'}`)
	bindValue(t, r2, "json", "Parse.parser g")
	oneInteger(t, "a parser named json", grammarRun(t, r2, `(parse json '{"a":1}') get 'a'`), 1)
}

// A parser refuses input its grammar does not match (parseHandler's
// syntax-error arm).
func TestParseSyntaxError(t *testing.T) {
	r := grammarReg(t)
	grammarRun(t, r, `Parse.abnf g 'op = "inc"' {start:'op'}`)
	bindValue(t, r, "se", "Parse.parser g")
	wantErr(t, "input the grammar does not match", grammarErr(t, r, `parse se 'nope'`), "parse_syntax_error")
}

// Parse.spec's check-mode hook: a concrete spec map that is wrong gives a
// diagnostic; a good one gives none.
func TestParseSpecReturnsCheckMode(t *testing.T) {
	r := testRegistry(t)
	done := r.Check.Begin()
	defer done()

	bad := core.NewOrderedMap()
	bad.Set("bogus", core.NewInteger(1))
	if out := parseSpecReturns([]core.Value{core.NewInteger(0), core.NewMap(bad)}, r); len(out) != 0 {
		t.Errorf("parseSpecReturns should answer no values, got %v", out)
	}
	found := false
	for _, d := range r.Check.Diagnostics {
		if d.Code == "parse_bad_spec" {
			found = true
		}
	}
	if !found {
		t.Errorf("a bad spec map: want a parse_bad_spec diagnostic, got %+v", r.Check.Diagnostics)
	}

	before := len(r.Check.Diagnostics)
	good := core.NewOrderedMap()
	good.Set("v", core.NewInteger(1))
	parseSpecReturns([]core.Value{core.NewInteger(0), core.NewMap(good)}, r)
	if len(r.Check.Diagnostics) != before {
		t.Errorf("a valid spec map should add no diagnostics, got %+v", r.Check.Diagnostics[before:])
	}
}

// The check-mode dry pass passes over a section, or an entry, that is no
// concrete value: no diagnostics.
func TestParseSpecReturnsLenient(t *testing.T) {
	r := testRegistry(t)
	done := r.Check.Begin()
	defer done()

	spec := core.NewOrderedMap()
	spec.Set("options", core.NewTypeLiteral(core.TMap))
	spec.Set("v", core.NewTypeLiteral(core.TInteger))
	spec.Set("abnf", core.NewTypeLiteral(core.TString))
	spec.Set("matcher", core.NewTypeLiteral(core.TMap))
	// Concrete sections whose ENTRIES are not concrete are passed over too.
	refs := core.NewOrderedMap()
	refs.Set("@x", core.NewTypeLiteral(core.TFunction))
	spec.Set("ref", core.NewMap(refs))
	rules := core.NewOrderedMap()
	rules.Set("r1", core.NewTypeLiteral(core.TMap))
	spec.Set("rule", core.NewMap(rules))

	parseSpecReturns([]core.Value{core.NewInteger(0), core.NewMap(spec)}, r)
	if len(r.Check.Diagnostics) != 0 {
		t.Errorf("sections that are not concrete are passed over, got %+v", r.Check.Diagnostics)
	}
}

// Parse.parser's check hook: the grammar is never concrete under analysis,
// so the answer is an abstract Function carrier — plain, not dynamic (the
// declared return type is exact).
func TestParseParserReturns(t *testing.T) {
	r := testRegistry(t)
	done := r.Check.Begin()
	defer done()
	out := parseParserReturns([]core.Value{core.NewInteger(0)}, r)
	if len(out) != 1 || core.IsDynamic(&out[0]) || core.IsConcrete(&out[0]) ||
		!out[0].Parent().ConformsTo(core.TFunction) {
		t.Errorf("want one plain Function carrier, got %v", out)
	}
}

// asParseGrammar refuses a value that is no grammar, with the hint.
func TestParseAsParseGrammar(t *testing.T) {
	r := testRegistry(t)
	_, err := asParseGrammar(core.NewInteger(5), "Parse.abnf", r)
	wantErr(t, "an Integer as a grammar", err, "expected a Parse grammar")
}

// setErr keeps the first error.
func TestParseSetErrFirstWins(t *testing.T) {
	g := &parseGrammar{}
	e1, e2 := errors.New("first"), errors.New("second")
	g.setErr(e1)
	g.setErr(e2)
	if g.firstErr != e1 {
		t.Errorf("firstErr = %v, want the first recorded error", g.firstErr)
	}
}

// composeAltActions passes one action through and runs several in order.
func TestParseComposeAltActions(t *testing.T) {
	var order []int
	mk := func(n int) tabnasabnf.ActionFn {
		return func(_ *tabnas.Rule, _ *tabnas.Context) { order = append(order, n) }
	}
	one := composeAltActions([]tabnasabnf.ActionFn{mk(1)})
	one(nil, nil)
	two := composeAltActions([]tabnasabnf.ActionFn{mk(2), mk(3)})
	two(nil, nil)
	if len(order) != 3 || order[0] != 1 || order[1] != 2 || order[2] != 3 {
		t.Errorf("actions ran out of order: %v", order)
	}
}

// specDataMap converts a concrete map at every depth, and declines what is
// no map.
func TestParseSpecDataMap(t *testing.T) {
	inner := core.NewOrderedMap()
	inner.Set("i", core.NewInteger(3))
	m := core.NewOrderedMap()
	m.Set("n", core.NewInteger(1))
	m.Set("s", core.NewString("x"))
	m.Set("sub", core.NewMap(inner))
	m.Set("lst", core.NewList([]core.Value{core.NewInteger(2), core.NewString("y")}))

	out, ok, err := specDataMap(core.NewMap(m), "Parse.rule")
	if !ok || err != nil {
		t.Fatalf("specDataMap should accept a concrete map: ok %v, err %v", ok, err)
	}
	if out["n"] != 1 {
		t.Errorf("n = %#v, want int 1", out["n"])
	}
	if out["s"] != "x" {
		t.Errorf("s = %#v, want \"x\"", out["s"])
	}
	sub, _ := out["sub"].(map[string]any)
	if sub == nil || sub["i"] != 3 {
		t.Errorf("sub = %#v, want a nested map with i=3", out["sub"])
	}
	lst, _ := out["lst"].([]any)
	if len(lst) != 2 || lst[0] != 2 || lst[1] != "y" {
		t.Errorf("lst = %#v, want [2 y]", out["lst"])
	}

	if _, ok, err := specDataMap(core.NewInteger(9), "Parse.rule"); ok || err != nil {
		t.Errorf("specDataMap should decline a non-map: ok %v, err %v", ok, err)
	}
}

// isCallableValue: a Function value is callable, an Integer is not.
func TestParseIsCallableValue(t *testing.T) {
	if isCallableValue(core.NewInteger(1)) {
		t.Error("an Integer is not callable")
	}
	if !isCallableValue(core.NewFunction(core.FnDefInfo{Name: "f"})) {
		t.Error("a Function value is callable")
	}
}

// tmKeys reads a nil map as no keys.
func TestParseTmKeys(t *testing.T) {
	if got := tmKeys(nil); got != nil {
		t.Errorf("tmKeys(nil) = %v, want nil", got)
	}
	m := core.NewOrderedMap()
	m.Set("a", core.NewInteger(1))
	if got := tmKeys(m); len(got) != 1 || got[0] != "a" {
		t.Errorf("tmKeys = %v, want [a]", got)
	}
}
