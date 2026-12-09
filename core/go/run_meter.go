package core

import (
	"context"
	"errors"
	"math"
	"sync/atomic"
)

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
//
// The meter is also how a host stops a run (Engine.RunContext): the run's
// context rides on it, and the count it keeps says when to look. Every
// pollEvery steps of the run, whichever engine takes the step looks at the
// context — a select that does not wait — and once the context is done the
// meter halts: no engine of the run takes another step, and the run ends
// with the `cancelled` error, whose Unwrap reaches the context's error and
// its cause. A step is some 400 ns, so a run is stopped within a fraction of
// a millisecond of its context's end, wherever its steps are taken — a
// callback's few steps on an engine of their own are counted with the
// rest. A host's check pass started under a context has a meter too: it
// charges no limit, and stops when the context ends.
//
// A wait takes no step, so a word that waits — a sleep, a mailbox's
// receive, a terminal's next event — waits on the run's context as well
// (Registry.RunContext), and once that ends it stops the run itself
// (Registry.RunCancelled). And a fork's work that starts after the end —
// a timer's callback, a process's body — looks before it takes its first
// step, for a few steps of its own might pass no look at all.
type runMeter struct {
	limit int64        // the steps the run may take; unbounded for none
	used  atomic.Int64 // the steps it has taken; halted once it was stopped
	// ctx is the run's context, and done its Done channel: nil when the run
	// has none, or one that is never done.
	ctx  context.Context
	done <-chan struct{}
}

// The meter's counts. A run with a context and no limit is bounded at
// unbounded, which no run reaches. A stopped run's count is set to halted,
// past every limit, so the steps of every engine of the run are refused —
// and an atomic add a fork made meanwhile only takes it further past.
const (
	unbounded = math.MaxInt64 >> 2
	halted    = math.MaxInt64 >> 1
	// pollEvery is how many of the run's steps pass between two looks at
	// its context: a power of two, so the test is a mask.
	pollEvery = 1024
)

// left reports whether the run may take another step. Every nil meter has
// steps left: no limit is set, or no run of the program is in progress.
func (m *runMeter) left() bool {
	return m == nil || m.used.Load() < m.limit
}

// stopped reports whether the run's context ended it.
func (m *runMeter) stopped() bool {
	return m != nil && m.used.Load() >= halted
}

// poll looks at the run's context without waiting, and halts the run when
// the context is done. It reports whether the run may go on.
func (m *runMeter) poll() bool {
	select {
	case <-m.done:
		m.used.Store(halted)
		return false
	default:
		return true
	}
}

// ended looks at the run's context once more, as tick does every pollEvery
// steps, and reports whether the context is done — halting the run if it
// is. The outermost run looks as it returns (Engine.run): a context that
// ended after the run's last look, among its last few steps or in a wait
// that takes none, has ended the run all the same.
func (m *runMeter) ended() bool {
	return m != nil && m.done != nil && !m.poll()
}

// cancelledError is the error a run its context ended ends with. Its Unwrap
// reaches the context's error, so errors.Is(err, context.Canceled) — or
// context.DeadlineExceeded — holds, and the cause the context was given
// (context.WithCancelCause) when there is one. It names no place in the
// source: the program did not fail at one, and a run its context ended
// before it began has no tape to point into.
func cancelledError(m *runMeter) *BoruError {
	cause := m.ctx.Err()
	if c := context.Cause(m.ctx); c != cause {
		cause = errors.Join(cause, c)
	}
	detail := "the run was cancelled"
	if errors.Is(cause, context.DeadlineExceeded) {
		detail = "the run passed its deadline"
	}
	be := makeBoruErrorAt("cancelled", detail, "", "",
		"the host ended the run through its context (Engine.RunContext); the program did not fail", SrcPos{})
	be.Cause = cause
	return be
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
		n := m.used.Add(1)
		return n <= m.limit && (n&(pollEvery-1) != 0 || m.done == nil || m.poll())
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

// RunContext is the context the run in progress on r was given
// (Engine.RunContext), for a word that waits on something other than a
// step — a timer, a mailbox, the network — to wait on as well, so that the
// host's cancel ends the wait. It is the run's on every registry nested in
// the run and on every fork it made; context.Background() when the run was
// given none, or none is in progress — on a nil registry, none is.
func (r *Registry) RunContext() context.Context {
	if m := r.runMeter(); m != nil && m.ctx != nil {
		return m.ctx
	}
	return context.Background()
}

// RunCancelled is nil while the run in progress on r may go on. Once the
// run's context is done, it stops the run — no engine of it takes another
// step, as when the step loop finds the end itself — and is the run's
// `cancelled` error: what a word that left a wait because the context ended
// returns.
func (r *Registry) RunCancelled() error {
	m := r.runMeter()
	if !m.stopped() && !m.ended() {
		return nil
	}
	return cancelledError(m)
}

// runMeter is the meter of the run in progress on r, read without writing
// r: nil when no run is, on a registry no run has counted on, and on a nil
// registry — a word's Go code called directly, with no run around it.
func (r *Registry) runMeter() *runMeter {
	if r == nil || r.evalStack == nil {
		return nil
	}
	return r.evalStack.meter.Load()
}

// OnRunEnd is for a word whose wait cannot be given a context — a read on
// a socket, an accept on a listener. It calls interrupt, which makes the
// wait return (a deadline in the past, say), if the context of the run in
// progress on r ends while the word waits. Call the function it returns,
// once, when the wait is over: it reports whether the context ended, and
// if it did, the word returns RunCancelled. By then interrupt has run to its
// end, so the word may undo what interrupt did — clear the deadline —
// without racing it. Under a context that cannot end no watch is set, and
// the wait costs nothing more.
func (r *Registry) OnRunEnd(interrupt func()) (ended func() bool) {
	ctx := r.RunContext()
	if ctx.Done() == nil {
		return notEnded
	}
	finished := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		interrupt()
		close(finished)
	})
	return func() bool {
		if stop() {
			return false
		}
		<-finished
		return true
	}
}

// notEnded is OnRunEnd's answer under a context that cannot end.
func notEnded() bool { return false }

// startMeter begins the meter of a run starting on the count: a fresh one
// when a limit is set and the run is metered, or when the run has a context
// that can end; else none. A check pass the host runs is not metered, and
// its meter, if it has a context, bounds it at no count. A context already
// done starts the meter halted, and the run takes no step. A fork's count
// keeps its maker's meter (inheritMeter), whatever run starts on it.
func (s *evalStack) startMeter(metered bool, ctx context.Context) {
	if s.meterFixed {
		// The fork's work is its maker's run's, and starts only while that
		// run may go on: a look now stops it if the run's context ended.
		s.meter.Load().ended()
		return
	}
	var limit int64
	if metered && s.maxSteps > 0 {
		limit = int64(s.maxSteps)
	}
	var done <-chan struct{}
	if ctx != nil {
		done = ctx.Done()
	}
	var m *runMeter
	switch {
	case done != nil:
		if limit == 0 {
			limit = unbounded
		}
		m = &runMeter{limit: limit, ctx: ctx, done: done}
		if ctx.Err() != nil {
			m.used.Store(halted)
		}
	case limit > 0:
		m = &runMeter{limit: limit}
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
