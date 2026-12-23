package test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// (Uses the testRegistry / runTestBoru helpers from helpers_test.go and the
// runTestAndGetField helper from pbt_test.go — same package.)

// tcovFailCount reads Test.fail-count as an int64.
func tcovFailCount(t *testing.T, r *core.Registry) int64 {
	t.Helper()
	out := runTestBoru(t, r, `Test.fail-count`)
	n, _ := core.AsInteger(out[len(out)-1])
	return n
}

// TestTestCovAssertNotEqualFails pins the negative arm of
// Assert.not-equal: equal values fail the enclosing case.
func TestTestCovAssertNotEqualFails(t *testing.T) {
	r := testRegistry(t)
	runTestBoru(t, r, `Test.test "same" [1 1 Assert.not-equal]`)
	if n := tcovFailCount(t, r); n != 1 {
		t.Errorf("fail-count = %d, want 1", n)
	}
}

// TestTestCovAssertOkTruthiness drives isTruthy through every arm:
// booleans, None, bare type literals, and plain truthy values.
func TestTestCovAssertOkTruthiness(t *testing.T) {
	r := testRegistry(t)
	runTestBoru(t, r, `
		Test.test "int is truthy" [1 Assert.ok]
		Test.test "string is truthy" ['x' Assert.ok]
		Test.test "true is truthy" [true Assert.ok]
		Test.test "false is falsy" [false Assert.ok]
		Test.test "none is falsy" [None Assert.ok]
		Test.test "type literal is falsy" [Integer Assert.ok]
	`)
	if n := tcovFailCount(t, r); n != 3 {
		t.Errorf("fail-count = %d, want 3 (false, None, Integer)", n)
	}
}

// TestTestCovAssertThrowsNegative pins Assert.throws' failure when the
// body does NOT throw.
func TestTestCovAssertThrowsNegative(t *testing.T) {
	r := testRegistry(t)
	runTestBoru(t, r, `Test.test "no throw" [[1 1 add] Assert.throws]`)
	if n := tcovFailCount(t, r); n != 1 {
		t.Errorf("fail-count = %d, want 1", n)
	}
}

// TestTestCovAssertMatch pins both arms of Assert.match.
func TestTestCovAssertMatch(t *testing.T) {
	r := testRegistry(t)
	runTestBoru(t, r, `
		Test.test "contains" [Assert.match 'ell' 'hello']
		Test.test "missing" [Assert.match 'zz' 'hello']
	`)
	if n := tcovFailCount(t, r); n != 1 {
		t.Errorf("fail-count = %d, want 1", n)
	}
}

// TestTestCovReset pins Test.reset: results, failures and path all clear.
func TestTestCovReset(t *testing.T) {
	r := testRegistry(t)
	runTestBoru(t, r, `Test.test "bad" [1 2 Assert.equal]`)
	if n := tcovFailCount(t, r); n != 1 {
		t.Fatalf("precondition: fail-count = %d, want 1", n)
	}
	runTestBoru(t, r, `Test.reset`)
	out := runTestBoru(t, r, `Test.summary`)
	m, _ := core.AsMap(out[0])
	totalV, _ := m.Get("total")
	total, _ := core.AsInteger(totalV)
	if total != 0 {
		t.Errorf("after reset, total = %d, want 0", total)
	}
	if n := tcovFailCount(t, r); n != 0 {
		t.Errorf("after reset, fail-count = %d, want 0", n)
	}
}

// TestTestCovFailLineOnStderr pins runCase's loud per-case FAIL line —
// named with the describe path — on the registry's ErrOutput.
func TestTestCovFailLineOnStderr(t *testing.T) {
	r, err := language()
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	r.ErrOutput = &buf
	r.SetParseFunc(parser.Parse)
	desc, err := buildTestModule(r)
	if err != nil {
		t.Fatalf("build boru:test: %v", err)
	}
	for name, exp := range desc.Exports {
		r.Defs.Push(name, core.NewMap(exp))
	}
	runTestBoru(t, r, `Test.describe "outer" [Test.test "boom" [1 2 Assert.equal]]`)
	if !strings.Contains(buf.String(), "FAIL outer / boom") {
		t.Errorf("stderr should carry the pathed FAIL line, got %q", buf.String())
	}
}

// TestTestCovDescribeBodyError pins that a non-assertion error inside a
// describe body aborts the describe loudly (the runErr branch).
func TestTestCovDescribeBodyError(t *testing.T) {
	r := testRegistry(t)
	vals, err := parser.Parse(`Test.describe "g" [no-such-word-xyz]`)
	if err != nil {
		t.Fatal(err)
	}
	if _, rerr := core.NewTop(r).Run(vals); rerr == nil {
		t.Error("a describe body error should propagate")
	}
}

// TestTestCovInvokeDotted covers Test.invoke with a dotted subject name
// (dottedWordTokens' multi-segment arm) via a module export.
func TestTestCovInvokeDotted(t *testing.T) {
	r := testRegistry(t)
	runTestBoru(t, r, `import "boru:math-util"`)
	out := runTestBoru(t, r, `Test.invoke "MathUtil.sqrt" [4.0]`)
	f, _ := core.AsNumber(out[0])
	if f != 2.0 {
		t.Errorf("Test.invoke MathUtil.sqrt [4.0] = %v, want 2.0", out[0])
	}
}

// TestTestCovInvokeAtomAndOutcomes covers the Atom overload plus the
// error-value and empty-stack outcomes of invokeSubject.
func TestTestCovInvokeAtomAndOutcomes(t *testing.T) {
	r := testRegistry(t)
	// Atom subject, plain word.
	out := runTestBoru(t, r, `Test.invoke add/q [1 2]`)
	n, _ := core.AsInteger(out[0])
	if n != 3 {
		t.Errorf("Test.invoke add/q [1 2] = %v, want 3", out[0])
	}
	// A raising subject becomes an Error VALUE, not a run error.
	out2 := runTestBoru(t, r, `Test.invoke "no-such-word-zz" [1]`)
	if !core.IsError(out2[0]) {
		t.Errorf("invoking an unknown word should return an Error value, got %v", out2[0])
	}
	// A subject that leaves nothing returns None.
	out3 := runTestBoru(t, r, `def noop fn [[] [] []]  Test.invoke noop/q []`)
	if !core.IsNone(&out3[len(out3)-1]) {
		t.Errorf("empty-stack invoke should return None, got %v", out3[len(out3)-1])
	}
}

// TestTestCovInvokeNonConcreteList pins invokeSubject's compile failure of a
// non-concrete inputs list (white-box: the type-literal carrier).
func TestTestCovInvokeNonConcreteList(t *testing.T) {
	r := testRegistry(t)
	if _, err := invokeSubject(r, "add", core.NewTypeLiteral(core.TList)); err == nil {
		t.Error("a type-literal inputs list must be declined")
	}
}

// TestTestCovCheckPropErrorArms drives runCheckProp's failure arms: a
// raising generator, a generator that produces nothing, a property that
// produces nothing, and a raising property.
func TestTestCovCheckPropErrorArms(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		errWant string
	}{
		{"gen raises", `Test.check-prop "g1" [raise 'gboom'] [true] 3 1 0`, "gboom"},
		{"gen empty", `Test.check-prop "g2" [] [true] 3 1 0`, "generator produced no value"},
		{"property empty", `Test.check-prop "g3" [42] [drop] 3 1 0`, "property produced no value"},
		{"property raises", `Test.check-prop "g4" [42] [raise 'pboom'] 3 1 5`, "pboom"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := testRegistry(t)
			res := runTestBoru(t, r, c.src)
			m, _ := core.AsMap(res[0])
			okV, _ := m.Get("ok")
			ok, _ := okV.AsConcreteBoolean()
			if ok {
				t.Fatalf("%s should fail the property", c.name)
			}
			errV, _ := m.Get("error")
			if core.IsNone(&errV) {
				t.Fatalf("%s should record an error", c.name)
			}
			if !strings.Contains(errV.String(), c.errWant) {
				t.Errorf("error %q should contain %q", errV.String(), c.errWant)
			}
		})
	}
}

// TestTestCovCheckPropUnrecordableGen covers the gen-program shrink
// fallback: a gen body the stackform recorder cannot compile (control
// flow) falls back to value-level shrinking, which still minimises.
func TestTestCovCheckPropUnrecordableGen(t *testing.T) {
	r := testRegistry(t)
	res := runTestBoru(t, r, `Test.check-prop "cf" [if true [15] [16]] [10 lt] 2 1 50`)
	m, _ := core.AsMap(res[0])
	okV, _ := m.Get("ok")
	if ok, _ := okV.AsConcreteBoolean(); ok {
		t.Fatal("15 < 10 is false — the property must fail")
	}
	failV, _ := m.Get("failing-input")
	shrunkV, _ := m.Get("shrunk-input")
	failing, _ := failV.AsConcreteInteger()
	shrunk, _ := shrunkV.AsConcreteInteger()
	if failing != 15 {
		t.Errorf("failing-input = %d, want 15", failing)
	}
	if shrunk > failing {
		t.Errorf("shrunk-input %d must be <= failing-input %d", shrunk, failing)
	}
}

// TestTestCovCheckPropFlexBodies covers check-prop over flex bodies: the
// raw-body frame runs a snapshot of a flex body's tokens (its view is
// live, and the stamped sig is cached), and the property holds or fails as
// a plain body's would.
func TestTestCovCheckPropFlexBodies(t *testing.T) {
	r := testRegistry(t)
	for _, c := range []struct {
		src  string
		want bool
	}{
		{`Test.check-prop "fx" (flex (quote [42])) (flex (quote [40 gt])) 3 1 0`, true},
		{`Test.check-prop "fy" (flex (quote [15])) (flex (quote [10 lt])) 2 1 0`, false},
	} {
		res := runTestBoru(t, r, c.src)
		m, _ := core.AsMap(res[0])
		okV, _ := m.Get("ok")
		if ok, _ := okV.AsConcreteBoolean(); ok != c.want {
			t.Errorf("%s: ok = %v, want %v (%v)", c.src, ok, c.want, res[0])
		}
	}
}

// TestTestCovShapeReturnsDirect covers the two check-mode shape hooks —
// both return exactly one record-shaped carrier.
func TestTestCovShapeReturnsDirect(t *testing.T) {
	if out := testPropResultShapeReturns(nil, nil); len(out) != 1 {
		t.Errorf("testPropResultShapeReturns returned %d values, want 1", len(out))
	}
	if out := testSummaryShapeReturns(nil, nil); len(out) != 1 {
		t.Errorf("testSummaryShapeReturns returned %d values, want 1", len(out))
	}
}

// TestTestCovBuildModuleNoParser pins the module's build failure when the
// parent registry carries no parser.
func TestTestCovBuildModuleNoParser(t *testing.T) {
	r, err := language()
	if err != nil {
		t.Fatal(err)
	}
	r.SetParseFunc(nil)
	if _, err := buildTestModule(r); err == nil ||
		!strings.Contains(err.Error(), "parser not configured") {
		t.Errorf("boru:test without a parser should decline, got %v", err)
	}
}

// TestTestCovFirstErrLineDirect pins the one-line error extraction.
func TestTestCovFirstErrLineDirect(t *testing.T) {
	if got := firstErrLine(errors.New("top\nrest")); got != "top" {
		t.Errorf("firstErrLine = %q, want top", got)
	}
	if got := firstErrLine(errors.New("solo")); got != "solo" {
		t.Errorf("firstErrLine = %q, want solo", got)
	}
}

// TestTestCovResultStringFieldDirect pins resultStringField's arms:
// absent key, None value, a String, and a non-String rendering.
func TestTestCovResultStringFieldDirect(t *testing.T) {
	m := core.NewOrderedMap()
	m.Set("none", core.NewNone())
	m.Set("str", core.NewString("hello"))
	m.Set("num", core.NewInteger(7))
	if got := resultStringField(m, "absent"); got != "" {
		t.Errorf("absent key = %q, want empty", got)
	}
	if got := resultStringField(m, "none"); got != "" {
		t.Errorf("None value = %q, want empty", got)
	}
	if got := resultStringField(m, "str"); got != "hello" {
		t.Errorf("str = %q, want hello", got)
	}
	if got := resultStringField(m, "num"); got != "7" {
		t.Errorf("num = %q, want 7 (String render)", got)
	}
}

// TestTestCovIsTruthyDirect pins the truthiness table.
func TestTestCovIsTruthyDirect(t *testing.T) {
	cases := []struct {
		v    core.Value
		want bool
	}{
		{core.NewBoolean(true), true},
		{core.NewBoolean(false), false},
		{core.NewNone(), false},
		{core.NewTypeLiteral(core.TInteger), false},
		{core.NewInteger(0), true},
		{core.NewString(""), true},
	}
	for _, c := range cases {
		if got := isTruthy(c.v); got != c.want {
			t.Errorf("isTruthy(%s) = %v, want %v", c.v.String(), got, c.want)
		}
	}
}

// TestTestCovDottedWordTokensDirect pins the token expansion for plain
// and dotted subject names.
func TestTestCovDottedWordTokensDirect(t *testing.T) {
	plain := dottedWordTokens("sqrt")
	if len(plain) != 1 || !core.IsWord(&plain[0]) {
		t.Fatalf("plain name should expand to one Word, got %v", plain)
	}
	dotted := dottedWordTokens("A.b.c")
	if len(dotted) != 5 {
		t.Fatalf("A.b.c should expand to 5 tokens, got %v", dotted)
	}
	w, _ := core.AsWord(&dotted[1])
	if w.Name != "dot" {
		t.Errorf("second token should be the dot word, got %v", dotted[1])
	}
}
