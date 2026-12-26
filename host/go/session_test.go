package host_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// conversation is a session on an engine of the pure tier, with pure's
// modules to import and four words of the host's: `leave`, which asks to
// exit with a status; `fail`, which fails as it runs, where the static
// check sees nothing wrong; `boom`, which panics; and `wait`, which says
// it has started and returns when its run is cancelled.
func conversation(t *testing.T, check, keep bool) (s *host.Session, started chan struct{}) {
	t.Helper()
	e := engine(t, host.Options{Check: check, Modules: pure.NativeResolver(puremods.All()...)})
	started = make(chan struct{}, 1)
	must(t, e.Command("leave", host.Args(core.TInteger), func(c *host.Call) error {
		status, err := core.AsInteger(c.Arg(0))
		if err != nil {
			return err
		}
		return core.NewExitError(status, "", core.SrcPos{})
	}))
	must(t, e.Command("fail", host.Args(), func(c *host.Call) error {
		if c.Modelled() {
			return nil
		}
		return errors.New("the host's word failed")
	}))
	must(t, e.Command("boom", host.Args(), func(c *host.Call) error {
		if c.Modelled() {
			return nil
		}
		panic("the host's word panicked")
	}))
	must(t, e.Command("wait", host.Args(), func(c *host.Call) error {
		if c.Modelled() {
			return nil
		}
		started <- struct{}{}
		<-c.Context().Done()
		return nil
	}))
	return e.Session(host.SessionOptions{KeepStack: keep}), started
}

// line evaluates src on s, which is to run to its end, and returns what it
// left, rendered.
func line(t *testing.T, s *host.Session, src string) string {
	t.Helper()
	out, err := s.Eval(context.Background(), src)
	if err != nil {
		t.Fatalf("Eval(%q): %v", src, err)
	}
	return render(out)
}

// undone evaluates src on s, which is not to run to its end, and returns
// its error.
func undone(t *testing.T, s *host.Session, src string) *core.BoruError {
	t.Helper()
	out, err := s.Eval(context.Background(), src)
	if err == nil {
		t.Fatalf("Eval(%q) = %s, want an error", src, render(out))
	}
	if out != nil {
		t.Errorf("Eval(%q) returned values with its error: %s", src, render(out))
	}
	return coded(t, err)
}

// absent reports the names of names that the session's engine still has.
func absent(t *testing.T, s *host.Session, names ...string) {
	t.Helper()
	for _, name := range names {
		if v, ok := s.Engine().Lookup(name); ok {
			t.Errorf("%s is still defined, as %s", name, v.String())
		}
	}
}

// A line that fails as it runs leaves nothing it had defined: not a name,
// not a type, not a module. The line before it stands, and the names are
// free for the next line to define otherwise.
func TestALineThatFailsLeavesNoDefinition(t *testing.T) {
	for _, check := range []bool{false, true} {
		s, _ := conversation(t, check, false)
		line(t, s, `def kept 1`)

		be := undone(t, s, `def gone 2 def T (refine Integer) import "boru:math-util" def f fn [[n:T] [T] [n]] fail`)
		if be.Code != "host_error" || errors.Is(be, host.ErrRefused) {
			t.Fatalf("check=%v: the line failed with %v, want the failure of its last word, as it ran", check, be)
		}
		absent(t, s, "gone", "T", "MathUtil", "f")
		if s.Engine().Registry().Modules.IsLoaded("math-util") {
			t.Errorf("check=%v: the module the line imported is still loaded", check)
		}
		if got := line(t, s, `kept`); got != "1" {
			t.Errorf("check=%v: kept = %s, want the line before the failure to stand", check, got)
		}

		// The names are free again: a type of another kind under T, the
		// module imported anew, f with another signature.
		got := line(t, s, `def T (refine String) def v:T 'a' import "boru:math-util" def f fn [[n:Float] [Float] [MathUtil.sqrt n]] (v is T) (f 16.0)`)
		if got != "true 4.0" {
			t.Errorf("check=%v: after the failure, the names defined anew gave %s, want true 4.0", check, got)
		}
	}
}

// The static check knows a source whole, the definitions past the point
// its run failed at among them. A session takes those back too: the next
// line that uses one is refused by the check, as it would be had the line
// never been read.
func TestAFailedLineIsTakenBackFromTheCheckToo(t *testing.T) {
	s, _ := conversation(t, true, false)
	undone(t, s, `fail def later 5 def after fn [[n:Integer] [Integer] [n]]`)

	for _, use := range []string{`later`, `after 1`} {
		be := undone(t, s, use)
		if be.Code != "undefined_word" || !errors.Is(be, host.ErrRefused) {
			t.Errorf("%q after the failed line: %v; want the check to refuse it as undefined", use, be)
		}
	}
	// An engine's own Eval keeps what a failed source had defined, and
	// the check's knowledge of the rest with it.
	e := s.Engine()
	if _, err := e.Eval(context.Background(), `def early 1 fail def unreached 2`); err == nil {
		t.Fatal("the source was to fail")
	}
	if got := eval(t, e, `early`); got != "1" {
		t.Errorf("Engine.Eval took back what a failed source defined: early = %s", got)
	}
	if be := fails(t, e, `unreached`); errors.Is(be, host.ErrRefused) {
		t.Errorf("Engine.Eval took the failed source back from the check: %v", be)
	}
}

// Whatever ends a line before its end takes its definitions back: the
// parser's refusal and the check's, a host word's panic, a request to
// exit, a cancellation.
func TestEveryWayALineEndsEarlyUndoesIt(t *testing.T) {
	for _, check := range []bool{false, true} {
		s, _ := conversation(t, check, true)
		line(t, s, `7`)
		for _, tc := range []struct{ src, code string }{
			{`def a 1 [2`, "unfinished_input"},
			{`def a 1 nosuch`, "undefined_word"},
			{`def a 1 fail`, "host_error"},
			{`def a 1 boom`, "host_error"},
			{`def a 1 leave 3`, "exit"},
			{`def a 1 swap`, ""},
		} {
			be := undone(t, s, tc.src)
			if tc.code != "" && be.Code != tc.code {
				t.Errorf("check=%v %q: failed with %s, want %s", check, tc.src, be.Code, tc.code)
			}
			absent(t, s, "a")
			if got := render(s.Stack()); got != "7" {
				t.Errorf("check=%v %q: the stack is %s after the failure, want it as it was, 7", check, tc.src, got)
			}
		}
		if got := host.ExitCode(undone(t, s, `leave 3`)); got != 3 {
			t.Errorf("check=%v: the exit status is %d, want 3", check, got)
		}
	}
}

// Cancel ends the line that is running, from another goroutine, and what
// the line had defined is taken back. Between two lines it does nothing.
func TestCancelEndsTheLineInProgress(t *testing.T) {
	s, started := conversation(t, false, false)
	if s.Cancel() {
		t.Error("Cancel reported an evaluation with none in progress")
	}
	cancelled := make(chan bool)
	go func() {
		<-started
		cancelled <- s.Cancel()
	}()
	be := undone(t, s, `def half 1 wait`)
	if !<-cancelled {
		t.Error("Cancel did not report the evaluation it ended")
	}
	if be.Code != "cancelled" || !errors.Is(be, context.Canceled) {
		t.Errorf("the cancelled line failed with %v, want the cancelled error over context.Canceled", be)
	}
	absent(t, s, "half")
	if s.Cancel() {
		t.Error("Cancel reported an evaluation after the line had ended")
	}
	// The next line runs: a cancellation is the line's, not the session's.
	if got := line(t, s, `1 add 2`); got != "3" {
		t.Errorf("the line after a cancelled one gave %s, want 3", got)
	}
}

// The context a line is given ends it as Cancel does.
func TestALinesContextEndsIt(t *testing.T) {
	s, started := conversation(t, false, false)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-started
		cancel()
	}()
	_, err := s.Eval(ctx, `def half 1 wait`)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("the line ended with %v, want its context's cancellation", err)
	}
	absent(t, s, "half")
}

// Under KeepStack a line starts with the stack the last one left, and the
// static check is given the values on it.
func TestKeepStackCarriesTheStackToTheNextLine(t *testing.T) {
	for _, check := range []bool{false, true} {
		s, _ := conversation(t, check, true)
		for _, step := range []struct{ src, stack string }{
			{`1 2`, "1 2"},
			{`add`, "3"},
			{`def x 10`, "3"},
			{`x mul 2`, "3 20"},
			{`swap`, "20 3"},
			{`sub`, "17"},
			{`'a'`, "17 'a'"},
		} {
			if got := line(t, s, step.src); got != step.stack {
				t.Fatalf("check=%v: after %q the line returned %s, want %s", check, step.src, got, step.stack)
			}
			if got := render(s.Stack()); got != step.stack {
				t.Errorf("check=%v: after %q Stack is %s, want %s", check, step.src, got, step.stack)
			}
		}
		// The stack holds a number and a text, which `sub` does not take.
		be := undone(t, s, `sub`)
		if check != errors.Is(be, host.ErrRefused) {
			t.Errorf("check=%v: sub over 17 'a' failed with %v; the check is to refuse it where it runs", check, be)
		}
		if got := render(s.Stack()); got != "17 'a'" {
			t.Errorf("check=%v: the stack is %s after the failed line, want 17 'a'", check, got)
		}

		// What Stack returns is the caller's.
		mine := s.Stack()
		mine[0] = mine[1]
		if got := render(s.Stack()); got != "17 'a'" {
			t.Errorf("check=%v: a change to what Stack returned reached the session: %s", check, got)
		}
		s.Clear()
		if got := s.Stack(); len(got) != 0 {
			t.Errorf("check=%v: after Clear the stack is %s", check, render(got))
		}
		if be := undone(t, s, `add`); be.Code == "" {
			t.Errorf("check=%v: add ran on a cleared stack", check)
		}
	}
}

// A value of a type a program defined stays that on the stack, for the
// run and for the check: the next line may ask what it is.
func TestTheKeptStackKeepsItsTypes(t *testing.T) {
	for _, check := range []bool{false, true} {
		s, _ := conversation(t, check, true)
		line(t, s, `def T (refine Integer) def U (refine Integer) def v:T 5 v`)
		if got := line(t, s, `is T`); got != "true" {
			t.Errorf("check=%v: the kept value `is T` gave %s, want true", check, got)
		}
		line(t, s, `drop v`)
		if got := line(t, s, `is U`); got != "false" {
			t.Errorf("check=%v: the kept value `is U` gave %s, want false", check, got)
		}
	}
}

// The lines of a session that keeps its stack leave what the same lines
// leave as the statements of one program (`;` ends a statement, as the
// end of a line does). The values kept are the stack as it stood: a
// function left there is a function when the next line starts, not a call
// of it, and a text that spells a word is a text. What a word does with
// them is what it does in one program — `swap` puts the function on top,
// where it is called.
func TestAKeptStackIsTheStackOfOneProgram(t *testing.T) {
	const double = `def double fn [[n:Integer] [Integer] [n mul 2]] double/v`
	for _, tc := range []struct {
		lines []string
		want  string
	}{
		{[]string{`1 2`, `add`}, "3"},
		{[]string{double, `21`}, "fn double(Integer) 21"},
		{[]string{double, `21`, `swap`}, "42"},
		{[]string{`'add'`, `1 2`}, "'add' 1 2"},
		{[]string{`[1 2 3]`, `size`, `dup`, `mul`}, "9"},
		{[]string{`def T (refine Integer) def v:T 5 v`, `is T`}, "true"},
		{[]string{`{a: 1}`, `'a'`, `get`}, "1"},
	} {
		for _, check := range []bool{false, true} {
			s, _ := conversation(t, check, true)
			var got string
			for _, src := range tc.lines {
				got = line(t, s, src)
			}
			whole, _ := conversation(t, check, false)
			one := line(t, whole, strings.Join(tc.lines, " ; "))
			if got != tc.want || one != tc.want {
				t.Errorf("check=%v: the lines %q leave %s, and as one program %s; want %s for both", check, tc.lines, got, one, tc.want)
			}
		}
	}
}

// Without KeepStack a line starts with nothing, and Stack is what the
// last line left.
func TestWithoutKeepStackALineStartsEmpty(t *testing.T) {
	s, _ := conversation(t, false, false)
	if got := line(t, s, `1 2`); got != "1 2" {
		t.Fatalf("the line returned %s", got)
	}
	undone(t, s, `add`)
	if got := render(s.Stack()); got != "1 2" {
		t.Errorf("Stack is %s after a failed line, want what the last good line left", got)
	}
	line(t, s, `def x 1`)
	if got := s.Stack(); len(got) != 0 {
		t.Errorf("Stack is %s after a line that left nothing", render(got))
	}
}

// Two sessions on one engine share its definitions, and each has its own
// stack.
func TestSessionsShareAnEnginesDefinitions(t *testing.T) {
	first, _ := conversation(t, false, true)
	second := first.Engine().Session(host.SessionOptions{KeepStack: true})
	if second.Engine() != first.Engine() {
		t.Fatal("a session's engine is not the one it was started on")
	}
	line(t, first, `def shared 4 1`)
	if got := line(t, second, `shared`); got != "4" {
		t.Errorf("the second session's line gave %s, want the first's definition alone, 4", got)
	}
	if got := render(first.Stack()); got != "1" {
		t.Errorf("the first session's stack is %s, want 1", got)
	}
}

// Unfinished is true for a source a further line could close.
func TestUnfinished(t *testing.T) {
	s, _ := conversation(t, false, false)
	for src, want := range map[string]bool{
		`[1 2`:              true,
		`{a: 1`:             true,
		`(1 add`:            true,
		"`a template":       true,
		"`a ${1 add":        true,
		`/* a comment`:      true,
		"def f fn [[n] [":   true,
		"[1\n2\n":           true,
		`1 add 2`:           false,
		``:                  false,
		`[1 2]`:             false,
		`'a string left`:    false, // no line break fits in a quoted string
		`"another`:          false,
		`[1 2] ]`:           false, // wrong, and no line would right it
		`// a line comment`: false,
	} {
		if got := s.Unfinished(src); got != want {
			t.Errorf("Unfinished(%q) = %v, want %v", src, got, want)
		}
	}
}

// Complete lists the names that begin with a prefix — a word, a
// definition, a type, a constant — and after a dot the members of what
// the name before it holds.
func TestComplete(t *testing.T) {
	s, _ := conversation(t, false, false)
	line(t, s, `def zapple 1 def zapricot 2 def m {key: 1, kind: {deep: 2}, other: 3} import "boru:math-util"`)
	// null is a word the kernel answers when nothing defines it, and a
	// program may define it: it is then a name twice over, and is
	// listed once.
	line(t, s, `def ZapType (refine Integer) def null 0`)
	line(t, s, `def odd {'a b': 1, 'Ok-key_2': 2, "\u001b[2J": 3, '': 4, '$x': 5, '7': 6, 'é': 7, 'a.b': 8}`)
	for prefix, want := range map[string]string{
		"zap":            "zapple zapricot",
		"zapple":         "zapple",
		"nosuchprefix":   "",
		"m.k":            "m.key m.kind",
		"m.kind.":        "m.kind.deep",
		"m.kind.d":       "m.kind.deep",
		"m.":             "m.key m.kind m.other",
		"zapple.":        "", // a number has no members
		"nosuch.":        "",
		"m.nosuch.":      "",
		"m.key.":         "",
		"MathUtil.sqr":   "MathUtil.sqrt",
		"MathUtil.nosuc": "",
		// A type's name and a constant's are written as a word is, and
		// are no definition: a kernel type, a type the program defined,
		// and the words for true, false and none.
		"Intege": "Integer",
		"Zap":    "ZapType",
		"tru":    "true",
		"fals":   "false",
		"non":    "none",
		"nul":    "null",
		// Only the keys a program writes after a dot: not one with a
		// space in it, an empty one, or one a terminal would act on.
		"odd.": "odd.$x odd.7 odd.Ok-key_2",
	} {
		if got := strings.Join(s.Complete(prefix), " "); got != want {
			t.Errorf("Complete(%q) = %q, want %q", prefix, got, want)
		}
	}
	all := s.Complete("")
	if !slices.IsSorted(all) || !slices.Contains(all, "add") || !slices.Contains(all, "zapple") || !slices.Contains(all, "leave") {
		t.Errorf("Complete(\"\") is to list every name in order, the host's words among them; got %d names", len(all))
	}
	if once := slices.Compact(slices.Clone(all)); len(once) != len(all) {
		t.Errorf("Complete(\"\") lists %d names, %d of them more than once", len(all), len(all)-len(once))
	}
}

// Lookup reads a name without running anything.
func TestLookup(t *testing.T) {
	s, _ := conversation(t, false, false)
	e := s.Engine()
	line(t, s, `def n 5 def m {key: 1, kind: {deep: 2}} def T (refine Integer) def f fn [[a:Integer] [Integer] [a]] import "boru:math-util"`)
	for name, want := range map[string]string{
		"n":           "5",
		"m.key":       "1",
		"m.kind.deep": "2",
		"m.kind":      "{deep:2}",
		"T":           "T",
	} {
		v, ok := e.Lookup(name)
		if !ok || v.String() != want {
			t.Errorf("Lookup(%q) = %s, %v; want %s", name, v.String(), ok, want)
		}
	}
	for _, name := range []string{"f", "add", "MathUtil.sqrt", "wait"} {
		v, ok := e.Lookup(name)
		if _, isFn := core.FnDefOf(v.Data()); !ok || !isFn {
			t.Errorf("Lookup(%q) is to be the function, not its result; got %s, %v", name, v.String(), ok)
		}
	}
	for _, name := range []string{"nosuch", "m.nosuch", "n.key", "m.key.deeper", "nosuch.key", ""} {
		if v, ok := e.Lookup(name); ok || v != (core.Value{}) {
			t.Errorf("Lookup(%q) = %s, %v; want nothing", name, v.String(), ok)
		}
	}
}

// within gives s two words of a host that evaluates on its own session:
// `again`, which evaluates its argument as a line and gives back the last
// value it left, failing as the line fails; and `attempt`, which gives 0
// for a line that fails.
func within(t *testing.T, s *host.Session) {
	t.Helper()
	nested := func(c *host.Call) ([]core.Value, error) {
		src, err := core.AsString(c.Arg(0))
		if err != nil {
			return nil, err
		}
		return s.Eval(c.Context(), src)
	}
	must(t, s.Engine().Command("again", host.Args(core.TString).Returns(core.TAny), func(c *host.Call) error {
		out, err := nested(c)
		if err != nil {
			return err
		}
		c.Return(out[len(out)-1])
		return nil
	}))
	must(t, s.Engine().Command("attempt", host.Args(core.TString).Returns(core.TAny), func(c *host.Call) error {
		out, err := nested(c)
		if err != nil {
			c.Return(core.NewInteger(0))
			return nil
		}
		c.Return(out[len(out)-1])
		return nil
	}))
}

// A host word may evaluate on its session while a line is in progress: a
// line within the line. It is a transaction of its own, and part of the
// line it is in: what it defined is taken back with that line, and the
// stack a failed line leaves is the stack before it, whatever the line
// within left.
func TestALineWithinALine(t *testing.T) {
	for _, check := range []bool{false, true} {
		start := func() *host.Session {
			s, _ := conversation(t, check, true)
			within(t, s)
			line(t, s, `7`)
			return s
		}

		// Both run to their end: both stand, and the stack is the outer
		// line's.
		s := start()
		if got := line(t, s, `def zout 1  again 'def zin 5  zin add 1'  zout`); got != "7 6 1" {
			t.Errorf("check=%v: the line left %s, want 7 6 1", check, got)
		}
		if got := line(t, s, `drop drop drop  zin zout`); got != "5 1" {
			t.Errorf("check=%v: after it, zin zout = %s, want 5 1", check, got)
		}

		// The line within fails, and the line with it.
		s = start()
		// The error is the line within's own, drawn on its own text.
		be := undone(t, s, `def zout 1  again 'def zin 5  nosuch'  zout`)
		if be.Code != "undefined_word" || be.FullSource != `def zin 5  nosuch` {
			t.Errorf("check=%v: the line failed with %v, want the failure of the line within", check, be)
		}
		absent(t, s, "zin", "zout")
		if got := render(s.Stack()); got != "7" {
			t.Errorf("check=%v: the stack is %s, want it as it was: 7", check, got)
		}

		// The line within fails and the host goes on: what the line
		// within defined is gone, and the outer line stands.
		s = start()
		if got := line(t, s, `def zout 1  attempt 'def zin 5  nosuch'  zout`); got != "7 0 1" {
			t.Errorf("check=%v: the line left %s, want 7 0 1", check, got)
		}
		absent(t, s, "zin")
		if got := line(t, s, `zout`); got != "7 0 1 1" {
			t.Errorf("check=%v: after it, the stack and zout = %s, want 7 0 1 1", check, got)
		}

		// The line within runs to its end, and the line it is in fails
		// after it: both are taken back, from the check too, and the
		// stack is not what the line within left.
		s = start()
		be = undone(t, s, `def zout 1  again 'def zin 5  zin'  fail`)
		if be.Code != "host_error" || errors.Is(be, host.ErrRefused) {
			t.Errorf("check=%v: the line failed with %v, want the failure of its last word, as it ran", check, be)
		}
		absent(t, s, "zin", "zout")
		if got := render(s.Stack()); got != "7" {
			t.Errorf("check=%v: the stack is %s, want it as it was: 7", check, got)
		}
		for _, name := range []string{"zin", "zout"} {
			if be := undone(t, s, name); be.Code != "undefined_word" || errors.Is(be, host.ErrRefused) != check {
				t.Errorf("check=%v: %s after the failure: %v", check, name, be)
			}
		}
		if got := line(t, s, `1 add 2`); got != "7 3" {
			t.Errorf("check=%v: the next line left %s, want 7 3", check, got)
		}
	}
}

// The running source is the outer line's again when a line within it has
// ended: a function the outer line defines after it is declared in the
// outer line's text, which is where its error is drawn.
func TestALineWithinALineLeavesTheRunningSource(t *testing.T) {
	s, _ := conversation(t, false, false)
	within(t, s)
	line(t, s, `again '1 add 2'  drop  `+per)
	_, report := drawn(t, s, `per 10 0`)
	want := "[boru/arith_error]: division by zero\n" +
		"  --> 1:79\n" +
		"  1 | again '1 add 2'  drop  " + per + "\n" +
		"    " + strings.Repeat(" ", 80) + "^^^ division by zero"
	if report != want {
		t.Errorf("the report is\n%s\nwant\n%s", report, want)
	}
}

// Cancel ends every line in progress: the line within, and the line it is
// in though the host's word went on from the cancelled one.
func TestCancelEndsALineWithinALine(t *testing.T) {
	s, started := conversation(t, false, false)
	within(t, s)
	cancelled := make(chan bool)
	go func() {
		<-started
		cancelled <- s.Cancel()
	}()
	done := make(chan error, 1)
	go func() {
		_, err := s.Eval(context.Background(), `def half 1  attempt 'wait'  wait  2`)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || coded(t, err).Code != "cancelled" || !errors.Is(err, context.Canceled) {
			t.Errorf("the line failed with %v, want the cancelled error: Cancel is to end the line the cancelled one was in", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the outer line went on after Cancel: its second wait never ended")
	}
	if !<-cancelled {
		t.Error("Cancel did not report the evaluation it ended")
	}
	absent(t, s, "half")
	if s.Cancel() {
		t.Error("Cancel reported an evaluation after the lines had ended")
	}
	if got := line(t, s, `1 add 2`); got != "3" {
		t.Errorf("the line after the cancelled ones gave %s, want 3", got)
	}
}

// A line within a line that has ended leaves the line it was in still to
// be cancelled.
func TestCancelEndsTheLineALineWithinItHasLeft(t *testing.T) {
	s, started := conversation(t, false, false)
	within(t, s)
	cancelled := make(chan bool)
	go func() {
		<-started
		cancelled <- s.Cancel()
	}()
	done := make(chan error, 1)
	go func() {
		_, err := s.Eval(context.Background(), `def half 1  again '1 add 2'  wait  2`)
		done <- err
	}()
	select {
	case ended := <-cancelled:
		if !ended {
			t.Fatal("Cancel found no evaluation in progress, and the line is waiting")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the line never reached its wait")
	}
	select {
	case err := <-done:
		if err == nil || coded(t, err).Code != "cancelled" {
			t.Errorf("the line failed with %v, want the cancelled error", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the line went on after Cancel")
	}
	absent(t, s, "half")
}
