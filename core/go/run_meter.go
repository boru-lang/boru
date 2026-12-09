package core

import "sync/atomic"

// runMeter counts the steps of one run, every scope's together (NUR529).
//
// A step limit bounds a SCOPE: the run loop, a group handed to a word as its
// argument, a driven loop's iteration — each meters the engine's steps from
// its own entry (Engine.budgetBase), and a scope's steps are never charged
// to the scope that holds it. So scopes nest, and a program takes the limit
// once for every group it hands to a word: with the limit at 100,000,
// `for [0 3000] [ print (for [0 10000] [ 5 drop ] 5) ] 7` ran some thousand
// times the limit, to the end. The limit could not bound a run, and a host
// that set it to stop a script had not stopped this one.
//
// The meter is the run's bound. Every step of the run is charged to it —
// the run loop's, a sealed region's, an argument group's, a group's re-run
// at its close, the steps of a call that completes at the end of the input
// (resolveOrphanedForwards), on every engine the run makes, on every
// registry nested in it (NestUnder) and on every goroutine it forks
// (ForkNested, ForkConcurrent) — and nothing restarts it. Past its limit no
// engine of the run takes another step: each meets the scope-limit exit it
// already has, and evalLimitError names the run's limit. A trap cannot go on
// past it, for going on is a step.
//
// It belongs to the nesting count (evalStack), which knows a run's start:
// the outermost run on a count starts a meter when a limit is set
// (Registry.SetRunStepLimit) and ends it when it leaves. Unset — the
// default — there is no meter, and a step costs one nil test more. Forks
// charge their maker's meter from other goroutines, so the count is atomic.
// A check pass the host runs is not a run of the program: it has a step
// budget of its own (CheckState.StepBudget), and starts no meter. One the
// program starts — Vm.check — is the program's work, and its steps are
// charged like the rest: exempt, a check would cost the run the few steps of
// its call and spend up to its own budget uncharged, and a loop of them
// would run as long as it liked under any limit.
type runMeter struct {
	limit int64        // the steps the run may take
	used  atomic.Int64 // the steps it has taken
}

// left reports whether the run may take another step. Every nil meter has
// steps left: no limit is set, or no run of the program is in progress.
func (m *runMeter) left() bool {
	return m == nil || m.used.Load() < m.limit
}

// scopeLeft reports whether the scope the engine runs has steps left
// under limit.
func (e *Engine) scopeLeft(limit int) bool {
	return e.stepsTaken-e.budgetBase < limit
}

// tick counts the step about to be taken, the engine's own and the run's,
// and reports whether the run may take it: false once the run is past its
// limit, when the step is not taken. With no meter it is one test.
func (e *Engine) tick() bool {
	e.stepsTaken++
	if m := e.meter; m != nil {
		return m.used.Add(1) <= m.limit
	}
	return true
}

// SetRunStepLimit sets the steps a whole run may take, every scope's
// together; below 1, a run may take any number (the default), bounded only
// scope by scope (StepLimit). It is the nesting count's, as the run's depth
// and stack limits are (SetRunDepthLimit): it holds for every registry that
// nests under r or that r nests under, and a fork takes it. A run started
// before the call keeps the limit it started with.
func (r *Registry) SetRunStepLimit(steps int) { r.nesting().maxSteps = max(steps, 0) }

// RunStepLimit is the steps a whole run on r may take; zero when no limit
// is set (the default).
func (r *Registry) RunStepLimit() int {
	if s := r.evalStack; s != nil {
		return s.maxSteps
	}
	return 0
}

// startMeter begins the meter of a run starting on the count: a fresh one
// when a limit is set and the run is metered, else none. A fork's count
// keeps its maker's meter (inheritMeter), whatever run starts on it.
func (s *evalStack) startMeter(metered bool) {
	if s.meterFixed {
		return
	}
	var m *runMeter
	if metered && s.maxSteps > 0 {
		m = &runMeter{limit: int64(s.maxSteps)}
	}
	s.meter.Store(m)
}

// endMeter ends the meter of the run leaving the count, so that a fork made
// between runs is charged to no finished run.
func (s *evalStack) endMeter() {
	if !s.meterFixed {
		s.meter.Store(nil)
	}
}

// inheritMeter makes the count, a fork's, charge its steps to the meter of
// the run in progress on maker, if one is: a fork's work is its maker's
// run's, wherever it runs and however long it outlives the call that made
// it. A fork made between runs inherits none, and its own runs are metered
// as any run is.
func (s *evalStack) inheritMeter(maker *evalStack) {
	s.maxSteps = 0
	if maker == nil {
		return
	}
	s.maxSteps = maker.maxSteps
	if m := maker.meter.Load(); m != nil {
		s.meter.Store(m)
		s.meterFixed = true
	}
}
