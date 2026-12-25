package host_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

// checked is an engine that checks what it evaluates, with two words of
// the host's: `fire`, which gives nothing back, and `fetch`, which gives a
// string. calls records each call a handler receives, and whether it was
// part of a static check.
func checked(t *testing.T) (e *host.Engine, calls *[]string) {
	t.Helper()
	calls = new([]string)
	record := func(c *host.Call) {
		entry := c.Name()
		if c.Modelled() {
			entry += " (modelled)"
		}
		*calls = append(*calls, entry)
	}
	e = engine(t, host.Options{Check: true})
	must(t, e.Command("fire", host.Args(core.TString), func(c *host.Call) error {
		record(c)
		return nil
	}))
	must(t, e.Command("fetch", host.Args(core.TString).Returns(core.TString), func(c *host.Call) error {
		record(c)
		c.Return(core.NewString("fetched"))
		return nil
	}))
	must(t, e.Command("fail", host.Args(), func(*host.Call) error {
		return errors.New("failed while running")
	}))
	return e, calls
}

// A source the check refuses does not run: no word of it is called, and
// the error is the check's first, at its place in the source.
func TestCheckRefusesBeforeRunning(t *testing.T) {
	e, calls := checked(t)
	be := fails(t, e, `fire "now"  nosuch 1`)
	if be.Code != "undefined_word" || be.Row != 1 || be.Col != 13 {
		t.Errorf("refusal: [%s] at %d:%d, want undefined_word at 1:13", be.Code, be.Row, be.Col)
	}
	if !errors.Is(be, host.ErrRefused) {
		t.Error("the refusal is not marked ErrRefused")
	}
	if !strings.Contains(be.Error(), "^^^^^^ undefined word: nosuch") ||
		!strings.Contains(be.Error(), "= note: the static check refused the program; nothing was run") {
		t.Errorf("report:\n%s", be.Error())
	}
	if len(*calls) != 0 {
		t.Errorf("the refused program ran: %v", *calls)
	}
	if got := codes(e.Diagnostics()); got != "error:undefined_word" {
		t.Errorf("Diagnostics: %s", got)
	}

	// An error raised while running is not a refusal.
	be = fails(t, e, `fail`)
	if be.Code != "host_error" || errors.Is(be, host.ErrRefused) {
		t.Errorf("a runtime error: %v", be)
	}

	// And a source the check passes runs.
	if got := eval(t, e, `fire "now"  fetch "it"`); got != `'fetched'` || strings.Join(*calls, ",") != "fire,fetch" {
		t.Errorf("got %s after calls %v", got, *calls)
	}
}

func TestCheckCountsItsErrors(t *testing.T) {
	e, _ := checked(t)
	be := fails(t, e, `nosuch 1  fetch 2`)
	if be.Code != "undefined_word" {
		t.Errorf("first error: %s, want undefined_word", be.Code)
	}
	if want := "= note: the static check found 2 errors, of which this is the first; nothing was run"; !strings.Contains(be.Error(), want) {
		t.Errorf("report:\n%s\nwant the line %q", be.Error(), want)
	}
	if got := codes(e.Diagnostics()); got != "error:undefined_word error:no_signature" {
		t.Errorf("Diagnostics: %s", got)
	}
}

// A warning does not refuse a source: the program runs, and the host can
// read what the check said.
func TestCheckWarningsDoNotRefuse(t *testing.T) {
	e, _ := checked(t)
	if got := eval(t, e, `def spare 5  1`); got != "1" {
		t.Errorf("got %s", got)
	}
	if got := codes(e.Diagnostics()); got != "warning:unused_def" {
		t.Errorf("Diagnostics: %s", got)
	}
}

// What one source defines, the check of the next knows: the check's
// registry follows the program's.
func TestCheckFollowsWhatWasEvaluated(t *testing.T) {
	e, _ := checked(t)
	eval(t, e, `def x 1`)
	if got := eval(t, e, `x add 2`); got != "3" {
		t.Errorf("x add 2 = %s", got)
	}
	eval(t, e, `def twice fn [[n:Integer] [Integer] [n mul 2]]`)
	if got := eval(t, e, `twice 21`); got != "42" {
		t.Errorf("twice 21 = %s", got)
	}
	if be := fails(t, e, `twice "s"`); be.Code != "no_signature" || !errors.Is(be, host.ErrRefused) {
		t.Errorf("a call the definition does not take: %v", be)
	}
	eval(t, e, `import module [export "M" {x: 40}]`)
	if got := eval(t, e, `M.x add 2`); got != "42" {
		t.Errorf("M.x add 2 = %s", got)
	}
}

// A source the check refused never ran, so nothing it defined is known to
// the next check either.
func TestARefusedSourceLeavesNothingBehind(t *testing.T) {
	e, _ := checked(t)
	fails(t, e, `def y 1  nosuch`)
	if be := fails(t, e, `y`); be.Code != "undefined_word" || !errors.Is(be, host.ErrRefused) {
		t.Errorf("y after a refused definition of it: %v", be)
	}
}

// A type a refused source defined is gone with the source: its name is
// free for the source that defines it next. (Putting the definitions back
// without the types left the name taken, and refused the corrected source
// with "conflicts with an existing type name".)
func TestARefusedSourceLeavesNoTypeBehind(t *testing.T) {
	const types = `def Color (enum [ red green blue ])  def Pt (refine Record [ { x:Integer } { y:Integer } ])  def Uid Integer`
	e, _ := checked(t)
	if be := fails(t, e, types+`  nosuch`); !errors.Is(be, host.ErrRefused) {
		t.Fatalf("the source with an error in it: %v", be)
	}
	eval(t, e, types)
	if got := eval(t, e, `(make Uid 7) is Uid`); got != "true" {
		t.Errorf("a value of the type: %s", got)
	}

	// Nor does a check alone keep a type: the same source checks the same
	// way each time, and then runs.
	e, _ = checked(t)
	for range 3 {
		if diags, err := e.Check(context.Background(), types); err != nil || len(diags) != 0 {
			t.Fatalf("Check: %s / %v", codes(diags), err)
		}
	}
	eval(t, e, types)
}

// A value of a type a program defined can be bound back in: the check
// knows it as the program does.
func TestCheckKnowsABoundValueOfAProgramsType(t *testing.T) {
	e, _ := checked(t)
	eval(t, e, `def Uid Integer  def Pt (refine Record [ { x:Integer } { y:Integer } ])`)
	out, err := e.Eval(context.Background(), `make Uid 7`)
	if err != nil || len(out) != 1 {
		t.Fatalf("make Uid 7: %s / %v", render(out), err)
	}
	must(t, e.Bind("id", out[0]))
	if got := eval(t, e, `def f fn [[u:Uid] [Integer] [1]]  f id`); got != "1" {
		t.Errorf("f id = %s", got)
	}
	if be := fails(t, e, `def g fn [[p:Pt] [Integer] [1]]  g id`); !errors.Is(be, host.ErrRefused) {
		t.Errorf("g id: %v", be)
	}
}

// After a source that failed while it ran, the check knows the whole
// source: the definitions the run made, and those it did not reach.
func TestCheckAfterARunThatFailed(t *testing.T) {
	e, _ := checked(t)
	if be := fails(t, e, `def made 1  fail  def unreached 2`); be.Code != "host_error" {
		t.Fatalf("%v", be)
	}
	if got := eval(t, e, `made`); got != "1" {
		t.Errorf("made = %s", got)
	}
	// The check passes the name; the run finds it was never defined.
	if be := fails(t, e, `unreached`); be.Code != "undefined_word" || errors.Is(be, host.ErrRefused) {
		t.Errorf("unreached: %v", be)
	}
}

// Check alone runs nothing and keeps nothing.
func TestCheckAlone(t *testing.T) {
	e, calls := checked(t)
	ctx := context.Background()

	diags, err := e.Check(ctx, `fire "now"  def z (fetch "it")  z`)
	if err != nil || len(diags) != 0 {
		t.Fatalf("a sound source: %s / %v", codes(diags), err)
	}
	if len(*calls) != 0 {
		t.Errorf("Check called a handler: %v", *calls)
	}

	diags, err = e.Check(ctx, `z`)
	if err != nil || codes(diags) != "error:undefined_word" {
		t.Errorf("z after a check that defined it: %s / %v", codes(diags), err)
	}
	if got := codes(e.Diagnostics()); got != "error:undefined_word" {
		t.Errorf("Diagnostics: %s", got)
	}

	// The diagnostics are the caller's: changing them changes no one else's.
	diags[0].Code = "changed"
	if got := codes(e.Diagnostics()); got != "error:undefined_word" {
		t.Errorf("Diagnostics after the caller wrote its copy: %s", got)
	}
}

// A source that cannot be read at all is an error of Check, and leaves no
// diagnostics from the check before it.
func TestCheckOfASourceThatDoesNotParse(t *testing.T) {
	e, _ := checked(t)
	ctx := context.Background()
	if _, err := e.Check(ctx, `nosuch`); err != nil {
		t.Fatal(err)
	}
	_, err := e.Check(ctx, `[1 2`)
	if err == nil || coded(t, err).Code != "unfinished_input" {
		t.Errorf("Check: %v", err)
	}
	if got := e.Diagnostics(); got != nil {
		t.Errorf("Diagnostics after a source that does not parse: %s", codes(got))
	}
	if be := fails(t, e, `[1 2`); be.Code != "unfinished_input" || errors.Is(be, host.ErrRefused) {
		t.Errorf("Eval: %v", be)
	}
}

// The check sees the host's binds and words, whenever they were made.
func TestCheckSeesBindsAndWordsMadeLater(t *testing.T) {
	e, _ := checked(t)
	must(t, e.Bind("early", core.NewInteger(40)))
	if got := eval(t, e, `early add 2`); got != "42" {
		t.Errorf("a bind before the first check: %s", got)
	}
	must(t, e.Bind("late", core.NewInteger(1)))
	must(t, e.Bind("early", core.NewString("now text")))
	must(t, e.Command("shout", host.Args(core.TString).Returns(core.TString), func(c *host.Call) error {
		s, _ := core.AsString(c.Arg(0))
		c.Return(core.NewString(strings.ToUpper(s)))
		return nil
	}))
	if got := eval(t, e, `late add 2  shout early`); got != `3 'NOW TEXT'` {
		t.Errorf("a bind and a word after the first check: %s", got)
	}
	// The check types a bound value as what it now is.
	if be := fails(t, e, `early sub 2`); !errors.Is(be, host.ErrRefused) {
		t.Errorf("text sub 2: %v", be)
	}
}

// The one place a check runs a program's code is a module body it has to
// load. There a word that gives nothing back is not called, and one that
// gives a value back is told the call is modelled.
func TestCheckLoadsAModuleBodyWithoutItsEffects(t *testing.T) {
	e, calls := checked(t)
	const src = `import module [fire "at load"  def k (fetch "key")  export "M" {name: k}]  M.name`
	diags, err := e.Check(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(diags); got != "info:module_body_executed_in_check" {
		t.Errorf("diagnostics: %s", got)
	}
	if got := strings.Join(*calls, ","); got != "fetch (modelled)" {
		t.Errorf("calls during the check: %s", got)
	}

	*calls = nil
	if got := eval(t, e, src); got != `'fetched'` {
		t.Errorf("got %s", got)
	}
	// Eval checks, then runs: the body is loaded twice, once each way.
	if got := strings.Join(*calls, ","); got != "fetch (modelled),fire,fetch" {
		t.Errorf("calls during a checked Eval: %s", got)
	}
}

// A module body that fails to load fails the check itself: the check
// cannot type what the module would have exported.
func TestCheckFailsWhenAModuleBodyFails(t *testing.T) {
	e, _ := checked(t)
	ctx := context.Background()
	_, err := e.Check(ctx, `def before 1  import module [nosuch 1]`)
	if err == nil || !strings.Contains(err.Error(), "undefined word: nosuch") {
		t.Fatalf("Check: %v", err)
	}
	coded(t, err)
	// Eval refuses on the same ground, and the check is whole afterwards.
	if be := fails(t, e, `def before 1  import module [nosuch 1]`); errors.Is(be, host.ErrRefused) {
		t.Errorf("a check that failed is not a refusal of the program: %v", be)
	}
	if diags, err := e.Check(ctx, `before`); err != nil || codes(diags) != "error:undefined_word" {
		t.Errorf("after a failed check: %s / %v", codes(diags), err)
	}
	if got := eval(t, e, `1 add 2`); got != "3" {
		t.Errorf("after a failed check: %s", got)
	}
}

// The context bounds the check as it bounds the run.
func TestCheckEndsWithItsContext(t *testing.T) {
	e, _ := checked(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := e.Check(ctx, `1 add 2`)
	if err == nil || coded(t, err).Code != "cancelled" || !errors.Is(err, context.Canceled) {
		t.Errorf("Check: %v", err)
	}
	if _, err := e.Eval(ctx, `1 add 2`); err == nil || coded(t, err).Code != "cancelled" {
		t.Errorf("Eval: %v", err)
	}
	if got := eval(t, e, `1 add 2`); got != "3" {
		t.Errorf("after a cancelled check: %s", got)
	}
}

// On an engine that does not check what it evaluates, Check knows the
// host's words and binds, and nothing an evaluated source defined.
func TestCheckOnAnEngineThatDoesNotCheck(t *testing.T) {
	e := engine(t, host.Options{})
	must(t, e.Bind("input", core.NewInteger(1)))
	eval(t, e, `def x 1`)
	if diags, err := e.Check(context.Background(), `input add 1`); err != nil || len(diags) != 0 {
		t.Errorf("Check of a bound name: %s / %v", codes(diags), err)
	}
	if diags, err := e.Check(context.Background(), `x`); err != nil || codes(diags) != "error:undefined_word" {
		t.Errorf("Check of a name an evaluated source defined: %s / %v", codes(diags), err)
	}
	if got := eval(t, e, `input add x`); got != "2" {
		t.Errorf("Eval: %s", got)
	}
}
