package timeutil

import (
	"fmt"
	"time"

	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
)

// AsyncNatives returns the words of boru:time-util that read the clock or
// wait on it, for the import's temporal types tt (the Timeout and Interval
// handles the timer words return carry tt's types), with now as the clock:
//
//	now       the current instant (the clock now answers)
//	sleep     block for N milliseconds
//	timeout   run a body once after a delay (returns a Timeout handle)
//	interval  run a body repeatedly every N ms (returns an Interval handle)
//	await     run bodies concurrently and wait for them
//	cancel    cancel a Timeout or Interval
//
// The module registers them on its home and exports a wrapper for each,
// which runs them on the importing program's registry. A host that wants
// them under their bare names registers them itself, as the language's
// behaviour suites do.
func AsyncNatives(tt content.TemporalModuleTypes, now func(*core.Registry) time.Time) []core.NativeFunc {
	return []core.NativeFunc{
		{
			Name: "now",
			Signatures: []core.Signature{{
				Args:    []*core.Type{},
				Impl:    core.Go(nowHandler(now)),
				Returns: []*core.Type{content.TInstant}, BarrierPos: 0,
			}},
		},
		{
			Name: "sleep",
			Signatures: []core.Signature{{
				Args:    []*core.Type{core.TInteger},
				Impl:    core.Go(sleepHandler),
				Returns: []*core.Type{}, BarrierPos: -1,
			}},
		},
		{
			// The /q'd body (a code list, or an atom naming a fn) is data the
			// handler stores in the Timeout instance; it runs when the timer
			// fires. The list body is also NoEvalArgs: the execMatch
			// auto-eval gate keys ONLY off NoEvalArgs (not QuoteArgs), so
			// without it `TimeUtil.timeout 1000 [body]` — dispatched via the
			// module wrapper's trivial delegation, which runs execMatch on
			// THIS sig — would sub-Run the body eagerly instead of storing it.
			Name: "timeout",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TInteger, core.TList}, QuoteArgs: map[int]bool{1: true}, NoEvalArgs: map[int]bool{1: true}, Impl: core.Go(timeoutListHandler(tt)), Returns: []*core.Type{tt.Timeout}, BarrierPos: -1},
				{Args: []*core.Type{core.TInteger, core.TAtom}, QuoteArgs: map[int]bool{1: true}, Impl: core.Go(timeoutWordHandler(tt)), Returns: []*core.Type{tt.Timeout}, BarrierPos: -1},
			},
		},
		{
			// Like timeout: the /q'd body is data stored in the Interval, and
			// the list body is NoEvalArgs so the wrapper does not eagerly
			// sub-Run it.
			Name: "interval",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TInteger, core.TList}, QuoteArgs: map[int]bool{1: true}, NoEvalArgs: map[int]bool{1: true}, Impl: core.Go(intervalListHandler(tt)), Returns: []*core.Type{tt.Interval}, BarrierPos: -1},
				{Args: []*core.Type{core.TInteger, core.TAtom}, QuoteArgs: map[int]bool{1: true}, Impl: core.Go(intervalAtomHandler(tt)), Returns: []*core.Type{tt.Interval}, BarrierPos: -1},
			},
		},
		{
			Name: "await",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TOptions, core.TList}, NoEvalArgs: map[int]bool{1: true}, Impl: core.Go(awaitWithOptsHandler), ReturnsFn: awaitModeMirror(), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
				{Args: []*core.Type{core.TList}, NoEvalArgs: map[int]bool{0: true}, Impl: core.Go(awaitDefaultHandler), ReturnsFn: awaitDefaultReturns, Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			},
		},
		{
			Name: "cancel",
			Signatures: []core.Signature{
				{Args: []*core.Type{tt.Timeout}, Impl: core.Go(cancelTimeoutHandler), Returns: []*core.Type{}, BarrierPos: -1},
				{Args: []*core.Type{tt.Interval}, Impl: core.Go(cancelIntervalofHandler), Returns: []*core.Type{}, BarrierPos: -1},
			},
		},
	}
}

// nowHandler is now's handler: the current instant as an Instant, read
// from the clock the host gives (ModuleWith) — the wall clock unless the
// host says otherwise, a fixed one under test and spec — so temporal
// output is reproducible when the clock is frozen.
func nowHandler(now func(*core.Registry) time.Time) core.Handler {
	return func(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return []core.Value{content.NewInstant(now(r))}, nil
	}
}

// sleepHandler pauses the current goroutine for the given milliseconds,
// or until the run's context ends (Registry.RunContext): a sleep takes no
// step, so the run's own looks at its context would not see the end until
// the sleep was over.
func sleepHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	ms, _ := args[0].AsConcreteInteger()
	if ms < 0 {
		return nil, r.BoruError("sleep_error", fmt.Sprintf("sleep: milliseconds must be non-negative, got %d", ms), "sleep")
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil, nil
	case <-r.RunContext().Done():
		return nil, r.RunCancelled()
	}
}

// intervalListHandler / intervalAtomHandler schedule a repeated callback
// (a quoted code list or word) at the given millisecond interval.
func intervalListHandler(tt content.TemporalModuleTypes) core.Handler {
	return func(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
		return startInterval(tt, args, r, true)
	}
}

func intervalAtomHandler(tt content.TemporalModuleTypes) core.Handler {
	return func(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
		return startInterval(tt, args, r, false)
	}
}

func startInterval(tt content.TemporalModuleTypes, args []core.Value, r *core.Registry, isList bool) ([]core.Value, error) {
	ms, _ := args[0].AsConcreteInteger()
	if ms <= 0 {
		return nil, r.BoruError("interval_error", fmt.Sprintf("interval: milliseconds must be positive, got %d", ms), "interval")
	}
	callback := args[1]

	id := r.GenerateID("T_")
	ticker := time.NewTicker(time.Duration(ms) * time.Millisecond)
	done := make(chan struct{})

	// Fork now, on the scheduling goroutine, so every tick runs the
	// callback on an isolated registry and never races the main
	// interpreter. The fork is reused across ticks; its private scopes
	// persist between invocations like a long-lived handler's state.
	fork := r.ForkConcurrent()
	// The ticks are the run's work: once its context ends, no callback
	// would take a step (the fork's first look refuses it), so the ticking
	// ends too.
	ended := r.RunContext().Done()
	go func() {
		for {
			select {
			case <-done:
				return
			case <-ended:
				ticker.Stop()
				return
			case <-ticker.C:
				runTimerCallback(fork, callback, isList)
			}
		}
	}()

	info := &core.IntervalInfo{
		ID:     id,
		Ms:     ms,
		Ticker: ticker,
		Done:   done,
	}
	return []core.Value{tt.NewInterval(info)}, nil
}

// cancelTimeoutHandler stops a pending Timeout timer.
func cancelTimeoutHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	ti, ok := args[0].Data().(*core.TimeoutInfo)
	if !ok {
		return nil, r.BoruError("cancel-timeout_error", fmt.Sprintf("cancel-timeout: not a Timeout value (got %s)", args[0].Parent()), "cancel-timeout")
	}
	if ti.Timer != nil {
		ti.Timer.Stop()
		ti.Timer = nil
	}
	return nil, nil
}

// cancelIntervalofHandler stops a running Interval ticker and signals its
// goroutine to exit.
func cancelIntervalofHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	ii, ok := args[0].Data().(*core.IntervalInfo)
	if !ok {
		return nil, r.BoruError("cancel-interval_error", fmt.Sprintf("cancel-interval: not an Interval value (got %s)", args[0].Parent()), "cancel-interval")
	}
	if ii.Ticker != nil {
		ii.Ticker.Stop()
		close(ii.Done)
		ii.Ticker = nil
	}
	return nil, nil
}

func timeoutListHandler(tt content.TemporalModuleTypes) core.Handler {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return doTimeout(tt, r, args, true)
	}
}

func timeoutWordHandler(tt content.TemporalModuleTypes) core.Handler {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return doTimeout(tt, r, args, false)
	}
}

func doTimeout(tt content.TemporalModuleTypes, r *core.Registry, args []core.Value, isList bool) ([]core.Value, error) {
	ms, _ := args[0].AsConcreteInteger()
	if ms < 0 {
		return nil, r.BoruError("timeout_error", fmt.Sprintf("timeout: milliseconds must be non-negative, got %d", ms), "timeout")
	}
	callback := args[1]

	id := r.GenerateID("T_")
	// Fork now, on the scheduling goroutine, so the callback runs on an
	// isolated registry and cannot race the main interpreter when it
	// fires later on the timer goroutine.
	fork := r.ForkConcurrent()
	timer := time.AfterFunc(time.Duration(ms)*time.Millisecond, func() {
		runTimerCallback(fork, callback, isList)
	})

	info := &core.TimeoutInfo{
		ID:    id,
		Ms:    ms,
		Timer: timer,
	}
	return []core.Value{tt.NewTimeout(info)}, nil
}

func awaitWithOptsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	// args[0] = Options, args[1] = List (parallels)
	return doAwait(r, awaitOptsMode(args[0]), args[1])
}

func awaitDefaultHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return doAwait(r, "all", args[0])
}

func doAwait(r *core.Registry, mode string, parallels core.Value) ([]core.Value, error) {
	if !core.IsConcrete(&parallels) {
		return nil, r.BoruError("await_error", "await: parallels must be a concrete list, got type literal", "await")
	}
	_lst, _ := core.AsList(parallels)
	elems := _lst.Slice()
	if len(elems) == 0 {
		return []core.Value{core.NewList([]core.Value{})}, nil
	}

	run := awaitRunner(mode)
	if run == nil {
		return nil, awaitUnknownMode(r, mode)
	}
	return run(r, elems)
}

// runTimerCallback executes a timer callback with do semantics.
// For lists, it runs the list elements as a sub-program.
// For words/atoms, it looks up the word and executes it.
func runTimerCallback(r *core.Registry, callback core.Value, isList bool) {
	sub := core.New(r)
	var input []core.Value
	if isList {
		if !core.IsConcrete(&callback) {
			return
		}
		_lst, _ := core.AsList(callback)
		input = _lst.Elems()
	} else {
		// Callback is an Atom (from /q) or String (quoted form);
		// either yields a word name to invoke.
		var name string
		if core.IsAtom(callback) {
			name, _ = core.AsAtom(callback)
		} else {
			name, _ = core.AsString(callback)
		}
		input = []core.Value{core.NewWord(name)}
	}
	// Execute and discard results — timer callbacks run for side effects.
	_, _ = sub.Run(input)
}
