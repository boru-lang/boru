package debug

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// The arms of boru:debug's words that a program cannot reach through
// dispatch: every per-argument concrete-value rejection (the signatures
// shield the handlers from wrong-typed values, so the handlers are called
// directly), the parser-not-configured and body-error arms of the words
// that run a body, and the small helpers (lastOrNone, isBreakAt,
// sizeOfValue's map walk, the dashboard's render fallbacks). The
// self-knowledge words' own helpers are tested where their constructor
// lives (pure/go/modules, puremods.SelfKnowledge).

// TestDebugArgRejections drives the per-argument AsConcrete* /
// RequireConcreteList rejection arm of every debug word: a wrong-typed or
// non-concrete value at any position errors loudly, never panics.
func TestDebugArgRejections(t *testing.T) {
	r, _ := debugRegistry(t)
	i1 := core.NewInteger(1)
	s1 := core.NewString("x")
	bt := core.NewBoolean(true)
	listLit := core.NewTypeLiteral(core.TList)
	body := core.NewList([]core.Value{core.NewInteger(1)})

	cases := []struct {
		word string
		args []core.Value
	}{
		{"debug-label", []core.Value{i1, i1}},
		{"debug-assert", []core.Value{s1, s1}},
		{"debug-assert", []core.Value{bt, i1}},
		{"debug-todo", []core.Value{i1}},
		{"debug-parse", []core.Value{i1}},
		{"debug-deps", []core.Value{listLit}},
		{"debug-explain", []core.Value{i1}},
		{"debug-sig", []core.Value{i1}},
		{"debug-body", []core.Value{i1}},
		{"debug-watch", []core.Value{i1}},
		{"debug-bench", []core.Value{body, s1}},
		{"debug-trace", []core.Value{listLit}},
		{"debug-profile", []core.Value{listLit}},
		{"debug-disasm", []core.Value{listLit}},
		{"debug-step", []core.Value{listLit}},
		{"debug-break-when", []core.Value{i1}},
		{"debug-run-stepped", []core.Value{i1}},
		{"debug-dashboard", []core.Value{listLit}},
		{"debug-widget", []core.Value{i1, s1}},
		{"debug-widget", []core.Value{s1, i1}},
	}
	for _, c := range cases {
		n := nativeNamed(t, c.word)
		if _, err := callHandler(t, n, 0, r, c.args...); err == nil {
			t.Errorf("%s with %v: expected rejection, got nil", c.word, c.args)
		}
	}
}

// TestDebugParserNotConfigured pins the parser-not-configured arms of
// Debug.parse and Debug.run-stepped on a registry without a ParseFunc.
func TestDebugParserNotConfigured(t *testing.T) {
	r, err := bare()
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"debug-parse", "debug-run-stepped"} {
		n := nativeNamed(t, word)
		_, herr := callHandler(t, n, 0, r, core.NewString("1 add 2"))
		if herr == nil || !strings.Contains(herr.Error(), "parser not configured") {
			t.Errorf("%s without parser: got %v, want 'parser not configured'", word, herr)
		}
	}
}

// TestDebugRunSteppedParseError pins Debug.run-stepped's parse-error
// arm (its sibling Debug.parse arm is pinned in debug_test.go).
func TestDebugRunSteppedParseError(t *testing.T) {
	r, _ := debugRegistry(t)
	n := nativeNamed(t, "debug-run-stepped")
	_, err := callHandler(t, n, 0, r, core.NewString("("))
	if err == nil || !strings.Contains(err.Error(), "parse_error") {
		t.Errorf("run-stepped of malformed source: got %v, want parse_error", err)
	}
}

// TestDebugBodyErrorArms drives the body-execution error arm of every
// body-running debug word with a body whose word is undefined.
func TestDebugBodyErrorArms(t *testing.T) {
	bad := core.NewList([]core.Value{core.NewWord("dbg-undefined-word")})
	one := core.NewInteger(1)
	cases := []struct {
		word string
		args []core.Value
	}{
		{"debug-time", []core.Value{bad}},
		{"debug-bench", []core.Value{bad, one}},
		{"debug-trace", []core.Value{bad}},
		{"debug-profile", []core.Value{bad}},
		{"debug-step", []core.Value{bad}},
	}
	for _, c := range cases {
		r, _ := debugRegistry(t)
		n := nativeNamed(t, c.word)
		if _, err := callHandler(t, n, 0, r, c.args...); err == nil ||
			!strings.Contains(err.Error(), "undefined_word") {
			t.Errorf("%s with an erroring body: got %v, want undefined_word", c.word, err)
		}
	}
}

// TestDebugBodyUnknownWord pins Debug.body's no-such-word arm.
func TestDebugBodyUnknownWord(t *testing.T) {
	r, _ := debugRegistry(t)
	n := nativeNamed(t, "debug-body")
	_, err := callHandler(t, n, 0, r, core.NewString("dbg-nope"))
	if err == nil || !strings.Contains(err.Error(), "no such word") {
		t.Errorf("Debug.body of unknown word: got %v, want 'no such word'", err)
	}
}

// TestDebugWatchUnbound pins Debug.watch's unbound-name fallback: it
// prints and returns None rather than erroring.
func TestDebugWatchUnbound(t *testing.T) {
	r, buf := debugRegistry(t)
	n := nativeNamed(t, "debug-watch")
	out, err := callHandler(t, n, 0, r, core.NewString("dbg-unbound"))
	if err != nil {
		t.Fatalf("watch of unbound name: %v", err)
	}
	if len(out) != 1 || !out[0].Is(core.TNone) {
		t.Errorf("watch of unbound name = %v, want None", out)
	}
	if !strings.Contains(buf.String(), "dbg-unbound = ") {
		t.Errorf("watch must print the binding line, output = %q", buf.String())
	}
}

// TestDebugDepsRepeatedWords pins the dedup arm of Debug.deps: a word
// referenced twice appears once.
func TestDebugDepsRepeatedWords(t *testing.T) {
	r, _ := debugRegistry(t)
	n := nativeNamed(t, "debug-deps")
	body := core.NewList([]core.Value{core.NewWord("add"), core.NewWord("add")})
	out, err := callHandler(t, n, 0, r, body)
	if err != nil {
		t.Fatalf("deps: %v", err)
	}
	lst, lerr := core.AsList(out[0])
	if lerr != nil || lst.Len() != 1 {
		t.Errorf("deps of [add add] = %v, want exactly [add]", out[0])
	}
}

// TestDebugDisasmArms pins Debug.disasm's registry-construction and
// compile-failure arms.
func TestDebugDisasmArms(t *testing.T) {
	r, _ := debugRegistry(t)
	n := nativeNamed(t, "debug-disasm")

	// Compile failure: the body's word is undefined in the fresh sub-registry.
	bad := core.NewList([]core.Value{core.NewWord("dbg-undefined-word")})
	if _, err := callHandler(t, n, 0, r, bad); err == nil ||
		!strings.Contains(err.Error(), "Debug.disasm") {
		t.Errorf("disasm of uncompilable body: got %v, want Debug.disasm error", err)
	}

	// A host that cannot build the registry: its error is the word's.
	failing := disasmNative(Host{NewRegistry: func(*core.Registry) (*core.Registry, error) { return nil, errBoom }})
	good := core.NewList([]core.Value{core.NewInteger(1)})
	if _, err := callHandler(t, failing, 0, r, good); !errors.Is(err, errBoom) {
		t.Errorf("disasm when the host cannot build its registry: got %v, want the host's error", err)
	}
}

// TestDebugProfileHappy runs Debug.profile end-to-end so the
// per-word count rows are actually built and sorted.
func TestDebugProfileHappy(t *testing.T) {
	r, _ := debugRegistry(t)
	res := runDebug(t, r, "[1 2 add] Debug.profile")
	lst, err := core.AsList(res[len(res)-1])
	if err != nil || lst.IsNil() || lst.Len() == 0 {
		t.Fatalf("profile rows = %v (err %v), want non-empty list", res, err)
	}
	row, merr := core.AsMap(lst.Get(0))
	if merr != nil || row == nil {
		t.Fatalf("profile row not a map: %v", lst.Get(0))
	}
	if _, ok := row.Get("word"); !ok {
		t.Error("profile row missing 'word'")
	}
	if _, ok := row.Get("steps"); !ok {
		t.Error("profile row missing 'steps'")
	}
}

// TestDebugSizeofShapeMaps drives the map branches of sizeOfValue and
// of Debug.shape's census (with a string leaf inside the map).
func TestDebugSizeofShapeMaps(t *testing.T) {
	r, _ := debugRegistry(t)
	res := runDebug(t, r, "{a: 1, b: 'xy'} Debug.sizeof")
	nbytes, err := res[len(res)-1].AsConcreteInteger()
	if err != nil || nbytes <= 0 {
		t.Errorf("sizeof map = %v (err %v), want > 0", res[len(res)-1], err)
	}

	res = runDebug(t, r, "{a: 'xy'} Debug.shape")
	m, merr := core.AsMap(res[len(res)-1])
	if merr != nil || m == nil {
		t.Fatalf("shape result not a map: %v", res[len(res)-1])
	}
	maps, _ := m.Get("maps")
	if n, _ := maps.AsConcreteInteger(); n != 1 {
		t.Errorf("shape maps = %v, want 1", maps)
	}
	strs, _ := m.Get("strings")
	if n, _ := strs.AsConcreteInteger(); n != 1 {
		t.Errorf("shape strings = %v, want 1", strs)
	}
}

// TestDebugSmallHelpers pins the pure helpers directly:
// runCounted's non-concrete-body rejection, lastOrNone's empty fallback,
// and isBreakAt's bounds guard.
func TestDebugSmallHelpers(t *testing.T) {
	r, _ := debugRegistry(t)
	if _, _, cerr := runCounted(r, core.NewTypeLiteral(core.TList), "arms"); cerr == nil {
		t.Error("runCounted of a List type literal must be rejected")
	}

	if v := lastOrNone(nil); !v.Is(core.TNone) {
		t.Errorf("lastOrNone(nil) = %v, want None", v)
	}

	if isBreakAt(nil, 0) {
		t.Error("isBreakAt(nil, 0) must be false")
	}
	if isBreakAt([]core.Value{core.NewInteger(1)}, -1) {
		t.Error("isBreakAt(_, -1) must be false")
	}
}

// TestDashboardRenderArms pins the dashboard render fallbacks: a
// non-map widget, an empty sample, a missing parser, a failing sample, and
// a sample that leaves nothing on the stack.
func TestDashboardRenderArms(t *testing.T) {
	r, _ := debugRegistry(t)

	// Non-map widget → untitled panel with an empty sample.
	out := renderDashboard(r, []core.Value{core.NewInteger(42)})
	if !strings.Contains(out, "(untitled)") || !strings.Contains(out, "(empty)") {
		t.Errorf("non-map widget rendered %q, want untitled/empty", out)
	}

	// No parser installed.
	unparsed, err := bare()
	if err != nil {
		t.Fatal(err)
	}
	if got := sampleResult(unparsed, "1 add 2"); got != "(no parser)" {
		t.Errorf("sampleResult without parser = %q, want (no parser)", got)
	}

	// Sample that errors at run time.
	if got := sampleResult(r, "dbg-undefined-word"); !strings.Contains(got, "(error:") {
		t.Errorf("sampleResult of erroring source = %q, want (error: …)", got)
	}

	// Sample that leaves nothing on the stack renders None.
	if got := sampleResult(r, "def dbgx 1"); got != core.FormatForPrint(core.NewNone()) {
		t.Errorf("sampleResult of empty-result source = %q, want None render", got)
	}
}

// TestDashboardWidgetHappy pins the widget + dashboard happy path
// end-to-end (parse, run, snapshot) through the module surface.
func TestDashboardWidgetHappy(t *testing.T) {
	r, buf := debugRegistry(t)
	r.SetParseFunc(parser.Parse)
	res := runDebug(t, r, `[(Debug.widget "t1" "1 add 2")] Debug.dashboard`)
	s, err := res[len(res)-1].AsConcreteString()
	if err != nil {
		t.Fatalf("dashboard result not a string: %v", err)
	}
	if !strings.Contains(s, "t1") || !strings.Contains(s, "3") {
		t.Errorf("dashboard snapshot %q must contain the title and the sample result", s)
	}
	if !strings.Contains(buf.String(), "t1") {
		t.Errorf("dashboard must print the snapshot, output = %q", buf.String())
	}
}

// Debug.stack asked with no run in progress — no engine publishes a stack
// view — answers an empty list; inside a run it answers the live stack.
func TestDebugStackWithNoRunIsEmpty(t *testing.T) {
	r, _ := debugRegistry(t)
	out, err := callHandler(t, nativeNamed(t, "debug-stack"), 0, r)
	if err != nil || len(out) != 1 || out[0].String() != "[]" {
		t.Fatalf("Debug.stack with no run: %v / %v, want [[]]", out, err)
	}
	if got := fmt.Sprint(runDebug(t, r, `1 2 Debug.stack`)); got != "[1 2 [1 2]]" {
		t.Fatalf("Debug.stack inside a run = %s, want [1 2 [1 2]]", got)
	}
}

// Debug.profile's rows come in descending step count, a tie in the
// words' order.
func TestProfileRowsOrder(t *testing.T) {
	got := core.Canon([]core.Value{profileRows(map[string]int{"b": 2, "a": 2, "c": 5})})
	if want := `[{word:'c' steps:5} {word:'a' steps:2} {word:'b' steps:2}]`; got != want {
		t.Errorf("profile rows %s, want %s", got, want)
	}
}
