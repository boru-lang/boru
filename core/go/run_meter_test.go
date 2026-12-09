package core

import (
	"strconv"
	"strings"
	"testing"
)

// meterReg is a registry with words that run bodies the way the language's
// do: rmburn runs a body of rmSteps literals on a sub-engine of its own — a
// scope of its own, as a `do` body or a callback is — and rmtrap does the
// same and swallows the body's error, as `do` traps one. rmfork and rmnest
// run the body on a fork of the registry, as `await` and a timer do, and
// rmcheck runs it as a check pass on a registry nested in the run, as
// Vm.check does, which reports what it finds as data. rmone is 1, and
// rmprobe leaves the meter its run is charged to in *meterSeen.
func meterReg(t *testing.T, meterSeen **runMeter) *Registry {
	t.Helper()
	body := func(reg *Registry) error {
		prog := make([]Value, rmSteps)
		for i := range prog {
			prog[i] = NewInteger(1)
		}
		_, err := New(reg).Run(prog)
		return err
	}
	word := func(name string, impl Handler) NativeFunc {
		return NativeFunc{Name: name, Signatures: []Signature{{
			Args: []*Type{}, Impl: Go(impl, RunInCheck()), Returns: []*Type{},
		}}}
	}
	return covRegistry(t, func(r *Registry) {
		r.RegisterNativeFunc(word("rmburn", func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			return nil, body(reg)
		}))
		r.RegisterNativeFunc(word("rmtrap", func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			_ = body(reg)
			return nil, nil
		}))
		r.RegisterNativeFunc(word("rmfork", func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			return nil, body(reg.ForkConcurrent())
		}))
		r.RegisterNativeFunc(word("rmnest", func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			return nil, body(reg.ForkNested())
		}))
		r.RegisterNativeFunc(word("rmcheck", func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			sub := reg.ForkNested()
			defer sub.Check.Begin()()
			_ = body(sub)
			return nil, nil
		}))
		r.RegisterNativeFunc(NativeFunc{Name: "rmone", Signatures: []Signature{{
			Args: []*Type{},
			Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
				return []Value{NewInteger(1)}, nil
			}),
			Returns: []*Type{TInteger},
		}}})
		r.RegisterNativeFunc(word("rmprobe", func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			*meterSeen = reg.nesting().meter.Load()
			return nil, nil
		}))
	})
}

// rmSteps is the literals in one body: a body is a scope of rmSteps+1
// steps (the literals, and the step that finds the body done).
const rmSteps = 400

// times is a program of n calls of word.
func times(n int, word string) []Value {
	prog := make([]Value, n)
	for i := range prog {
		prog[i] = NewWord(word)
	}
	return prog
}

// wantRunLimit fails unless err is the run's refusal, naming limit.
func wantRunLimit(t *testing.T, err error, limit int) {
	t.Helper()
	be, ok := err.(*BoruError)
	if !ok || be.Code != "evaluation_limit" ||
		!strings.Contains(be.Detail, "the run's step limit of "+strconv.Itoa(limit)) ||
		!strings.Contains(be.Hint, "run:steps") {
		t.Fatalf("err = %v, want the run's evaluation_limit at %d", err, limit)
	}
}

// Each body is a scope well under its limit, so a scope's limit never ends
// a run that hands it ten of them. The run's limit counts them together:
// ten bodies are some 4,000 steps, past a run limit of 2,000 and inside one
// of 5,000, which every run on the registry starts afresh.
func TestRunStepLimitBoundsTheWholeRun(t *testing.T) {
	var seen *runMeter
	r := meterReg(t, &seen)
	r.StepLimit = 1000
	if _, err := NewTop(r).Run(times(10, "rmburn")); err != nil {
		t.Fatalf("with no run limit, no scope is past its own: %v", err)
	}

	r.SetRunStepLimit(2000)
	_, err := NewTop(r).Run(times(10, "rmburn"))
	wantRunLimit(t, err, 2000)
	if stack, runs := r.EvalNesting(); stack != 0 || runs != 0 || r.evalStack.meter.Load() != nil {
		t.Fatalf("the run's count and meter are given back: %d bytes, %d runs, meter %v",
			stack, runs, r.evalStack.meter.Load())
	}

	r.SetRunStepLimit(5000)
	for range 2 {
		if _, err := NewTop(r).Run(times(10, "rmburn")); err != nil {
			t.Fatalf("each run is metered from its start: %v", err)
		}
	}
}

// A trap does not go on past the run's limit: going on is a step. The body
// the trap runs uses the run up and its error is swallowed; the next step
// of the run is refused.
func TestRunStepLimitHoldsPastATrap(t *testing.T) {
	var seen *runMeter
	r := meterReg(t, &seen)
	prog := append(times(5, "rmtrap"), NewWord("rmone"))
	out, err := NewTop(r).Run(prog)
	if err != nil || len(out) != 1 {
		t.Fatalf("with no run limit the program ends: %v, %v", out, err)
	}
	r.SetRunStepLimit(1000)
	_, err = NewTop(r).Run(prog)
	wantRunLimit(t, err, 1000)
}

// A fork's steps are its maker's run's: one made during the run charges
// that run's meter, nested in the maker or not. One made between runs is
// charged to nothing that has ended, and meters its own runs.
func TestRunStepLimitChargesForks(t *testing.T) {
	for _, word := range []string{"rmfork", "rmnest"} {
		var seen *runMeter
		r := meterReg(t, &seen)
		if _, err := NewTop(r).Run(times(10, word)); err != nil {
			t.Fatalf("%s: with no run limit the program ends: %v", word, err)
		}
		r.SetRunStepLimit(2000)
		_, err := NewTop(r).Run(times(10, word))
		wantRunLimit(t, err, 2000)
	}

	var seen *runMeter
	r := meterReg(t, &seen)
	r.SetRunStepLimit(2000)
	fork := r.ForkConcurrent()
	if fork.RunStepLimit() != 2000 || fork.evalStack.meterFixed {
		t.Fatalf("a fork made between runs takes the limit and no run's meter: %d, fixed %v",
			fork.RunStepLimit(), fork.evalStack.meterFixed)
	}
	if _, err := NewTop(fork).Run(times(3, "rmburn")); err != nil {
		t.Fatalf("the fork's run is metered from its own start: %v", err)
	}
	_, err := NewTop(fork).Run(times(10, "rmburn"))
	wantRunLimit(t, err, 2000)
}

// A check pass the host runs is not a run of the program: it has a step
// budget of its own, and starts no meter. A run of the program with a
// limit set does.
func TestRunStepLimitExemptsTheCheckPass(t *testing.T) {
	var seen *runMeter
	r := meterReg(t, &seen)
	r.SetRunStepLimit(2000)
	if _, err := NewTop(r).Run(times(1, "rmprobe")); err != nil || seen == nil || seen.limit != 2000 {
		t.Fatalf("a run of the program is metered: %v, meter %v", err, seen)
	}
	// The probe overwrites the sentinel only if it runs in the pass.
	sentinel := &runMeter{}
	seen = sentinel
	r.Check.Mode = true
	_, err := NewTop(r).Run(times(1, "rmprobe"))
	r.Check.Mode = false
	if err != nil || seen != nil {
		t.Fatalf("a check pass starts no meter: %v, meter %v (sentinel %v)", err, seen, sentinel)
	}
}

// A check pass the program starts is the program's work, and the run's
// count sees it: each body the check runs is charged to the run that asked
// for it. Exempt, a check would cost the run the few steps of its call and
// spend up to its own budget uncharged, and a loop of them would run as
// long as it liked under any limit. Three checks of a body fit in 2,000
// steps; ten do not, though the check swallows its own refusal — the
// program's next step is past the limit too.
func TestRunStepLimitChargesACheckTheProgramStarts(t *testing.T) {
	var seen *runMeter
	r := meterReg(t, &seen)
	r.SetRunStepLimit(2000)
	if _, err := NewTop(r).Run(times(3, "rmcheck")); err != nil {
		t.Fatalf("three checks fit in the run's limit: %v", err)
	}
	_, err := NewTop(r).Run(times(10, "rmcheck"))
	wantRunLimit(t, err, 2000)
}

// A call that completes at the end of the input — a usurped call, whose
// arguments never all came — runs its body there, on a loop of its own:
// the body is the program's, and its steps are charged to the run. The
// body here is some 300 steps after a run of 20: inside a limit of 1,000,
// and past one of 100.
func TestRunStepLimitChargesALateCall(t *testing.T) {
	expr := "run def un fn( _ Any Any [ 5 " + strings.Repeat("negq/s ", 150) + "] ) ; un/u negq/uv"
	for _, c := range []struct {
		limit int
		want  string
	}{
		{1000, "5"},
		{100, "ERROR:evaluation_limit"},
	} {
		r := coreSpecRegistry(t)
		r.SetRunStepLimit(c.limit)
		if got := evalCoreSpec(t, r, expr); got != c.want {
			t.Errorf("a late call under a run limit of %d: got %s, want %s", c.limit, got, c.want)
		}
	}
}

// The run's limit holds at each place the engine takes a step: an argument
// group stepped off the main loop, a sealed literal, a group's re-run at
// its close, and the steps after a call completed at the end of the input
// — the last two of which had no limit of their own until the meter came.
func TestRunStepLimitAtEachStepSite(t *testing.T) {
	spent := func() *runMeter {
		m := &runMeter{limit: 3}
		m.used.Store(3)
		return m
	}

	r := covRegistry(t, nil)
	e := NewTop(r)
	e.Tape = NewTape([]Value{NewOpenParen(), NewInteger(1), NewInteger(2), NewCloseParen()}, StackHeadroom)
	e.meter = spent()
	wantRunLimit(t, e.evalParenGroupAt(0), 3)

	var seen *runMeter
	r = meterReg(t, &seen)
	r.SetRunStepLimit(30)
	_, err := NewTop(r).Run([]Value{NewEvalList(times(60, "rmone"))})
	wantRunLimit(t, err, 30)

	e = w8scpEng(t, []Value{NewOpenParen(), w8scpFwd("cadd", 2), NewInteger(9), NewCloseParen()}, 3)
	e.meter = spent()
	wantRunLimit(t, e.stepCloseParen(true, false), 3)
	// The re-run is bounded by its scope's limit as well.
	e = w8scpEng(t, []Value{NewOpenParen(), w8scpFwd("cadd", 2), NewInteger(9), NewCloseParen()}, 3)
	e.stepLimit, e.stepsTaken = 5, 5
	if be, ok := e.stepCloseParen(true, false).(*BoruError); !ok || be.Code != "evaluation_limit" ||
		!strings.Contains(be.Detail, "the step limit of 5") {
		t.Fatalf("err = %v, want the scope's evaluation_limit", be)
	}

	// The steps after a call completed at the end of the input, and those
	// are bounded by the scope's limit too.
	late := func() *Engine {
		e := NewTop(covRegistry(t, nil))
		e.Tape = NewTape([]Value{NewInteger(9), NewForward(ForwardInfo{FuncName: "cadd", FuncIndex: 0})}, StackHeadroom)
		return e
	}
	e = late()
	e.meter = spent()
	wantRunLimit(t, e.resolveOrphanedForwards(), 3)
	e = late()
	e.stepLimit, e.stepsTaken = 5, 5
	if be, ok := e.resolveOrphanedForwards().(*BoruError); !ok || be.Code != "evaluation_limit" ||
		!strings.Contains(be.Detail, "the step limit of 5") {
		t.Fatalf("err = %v, want the scope's evaluation_limit", be)
	}
}

// A scope that meets its own limit while the run has steps left is refused
// with the scope's message, not the run's.
func TestScopeLimitUnderARunLimit(t *testing.T) {
	r := covRegistry(t, registerSpin)
	r.SetRunStepLimit(1_000_000)
	e := NewTop(r)
	e.stepLimit = 500
	_, err := e.Run([]Value{NewWord("spin")})
	if be, ok := err.(*BoruError); !ok || be.Code != "evaluation_limit" ||
		!strings.Contains(be.Detail, "the step limit of 500") {
		t.Fatalf("err = %v, want the scope's evaluation_limit", err)
	}
}

// The limit is the count's, read without making one, and below 1 is none.
func TestRunStepLimitSetting(t *testing.T) {
	var none *runMeter
	if !none.left() {
		t.Fatal("no meter has steps left")
	}
	r := &Registry{}
	if r.RunStepLimit() != 0 || r.evalStack != nil {
		t.Fatal("a registry that has not counted has no run limit, and reading makes no count")
	}
	r.SetRunStepLimit(5)
	if r.RunStepLimit() != 5 {
		t.Fatalf("the limit set is %d", r.RunStepLimit())
	}
	r.SetRunStepLimit(-3)
	if r.RunStepLimit() != 0 {
		t.Fatalf("a limit below 1 is none, got %d", r.RunStepLimit())
	}
	// A registry nested under another counts on its count, and is under
	// its limit.
	caller, nested := &Registry{}, &Registry{}
	caller.SetRunStepLimit(7)
	nested.NestUnder(caller)
	if nested.RunStepLimit() != 7 {
		t.Fatalf("a nested registry is under its caller's limit, got %d", nested.RunStepLimit())
	}
}
