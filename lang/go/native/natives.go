package native

import (
	"fmt"
	"time"
)

// Natives holds the SDK entity words — list, create, load, update and
// remove over an SDK resource entity, an API map, or a table or record of
// plain data — which lang installs as the set lang/natives. The
// language's other data words are pure's sets (pure/go): the list words
// (pure.InstallList), quote and its siblings (pure.InstallQuote), walk
// (pure.InstallWalk) and istype (pure.InstallTypes).
var Natives = []NativeFunc{
	// ---- list (table query) ----
	{
		Name: "list",

		Signatures: []Signature{
			// Every form — entity, API, table, record — builds a NewList.
			{Args: []*Type{TMap, TResourceEntity}, Impl: Go(listEntityOptsHandler), Returns: []*Type{TList}, BarrierPos: -1},
			{Args: []*Type{TResourceEntity}, Impl: Go(listEntityHandler), Returns: []*Type{TList}, BarrierPos: -1},
			{Args: []*Type{TMap, TMap}, Impl: Go(listAPIOptsHandler), Patterns: map[int]Value{1: apiPatternValue()}, Returns: []*Type{TList}, BarrierPos: -1},
			{Args: []*Type{TMap}, Impl: Go(listAPIHandler), Patterns: map[int]Value{0: apiPatternValue()}, Returns: []*Type{TList}, BarrierPos: -1},
			{Args: []*Type{TMap, TList}, Impl: Go(listFilterHandler), Returns: []*Type{TList}, BarrierPos: -1},
			{Args: []*Type{TList}, Impl: Go(listAllHandler), Returns: []*Type{TList}, BarrierPos: -1},
			{Args: []*Type{TMap, TMap}, Impl: Go(listRecordFilterHandler), Returns: []*Type{TList}, BarrierPos: -1},
			{Args: []*Type{TMap}, Impl: Go(listRecordAllHandler), Returns: []*Type{TList}, BarrierPos: -1},
		},
	},

	// ---- create ----
	{
		Name: "create",

		Signatures: []Signature{
			// Entity / API forms return whatever the SDK yields (convertResultItem): Any.
			{Args: []*Type{TMap, TResourceEntity}, Impl: Go(createEntityOptsHandler), Returns: []*Type{TAny}, BarrierPos: -1},
			{Args: []*Type{TResourceEntity}, Impl: Go(createEntityHandler), Returns: []*Type{TAny}, BarrierPos: -1},
			{Args: []*Type{TMap, TMap}, Impl: Go(createAPIOptsHandler), Patterns: map[int]Value{1: apiPatternValue()}, Returns: []*Type{TAny}, BarrierPos: -1},
			{Args: []*Type{TMap}, Impl: Go(createAPIHandler), Patterns: map[int]Value{0: apiPatternValue()}, Returns: []*Type{TAny}, BarrierPos: -1},
			// Table / record forms always build a NewList.
			{Args: []*Type{TMap, TList}, Impl: Go(createHandler), Returns: []*Type{TList}, BarrierPos: -1},
			{Args: []*Type{TMap, TMap}, Impl: Go(createRecordHandler), Returns: []*Type{TList}, BarrierPos: -1},
		},
	},

	// ---- load ----
	{
		Name: "load",

		Signatures: []Signature{
			// Entity / API forms return whatever the SDK yields (convertResultItem): Any.
			{Args: []*Type{TMap, TResourceEntity}, Impl: Go(loadEntityOptsHandler), Returns: []*Type{TAny}, BarrierPos: -1},
			{Args: []*Type{TResourceEntity}, Impl: Go(loadEntityHandler), Returns: []*Type{TAny}, BarrierPos: -1},
			{Args: []*Type{TMap, TMap}, Impl: Go(loadAPIOptsHandler), Patterns: map[int]Value{1: apiPatternValue()}, Returns: []*Type{TAny}, BarrierPos: -1},
			{Args: []*Type{TMap}, Impl: Go(loadAPIHandler), Patterns: map[int]Value{0: apiPatternValue()}, Returns: []*Type{TAny}, BarrierPos: -1},
			// The table form returns the matched Map row (non-map rows are
			// skipped; no match raises); the record form an empty Map.
			{Args: []*Type{TMap, TList}, Impl: Go(loadHandler), Returns: []*Type{TMap}, BarrierPos: -1},
			{Args: []*Type{TMap, TMap}, Impl: Go(loadRecordHandler), Returns: []*Type{TMap}, BarrierPos: -1},
		},
	},

	// ---- update ----
	{
		Name: "update",

		Signatures: []Signature{
			// Entity / API forms return whatever the SDK yields (convertResultItem): Any.
			{Args: []*Type{TMap, TResourceEntity}, Impl: Go(updateEntityOptsHandler), Returns: []*Type{TAny}, BarrierPos: -1},
			{Args: []*Type{TResourceEntity}, Impl: Go(updateEntityHandler), Returns: []*Type{TAny}, BarrierPos: -1},
			{Args: []*Type{TMap, TMap}, Impl: Go(updateAPIOptsHandler), Patterns: map[int]Value{1: apiPatternValue()}, Returns: []*Type{TAny}, BarrierPos: -1},
			{Args: []*Type{TMap}, Impl: Go(updateAPIHandler), Patterns: map[int]Value{0: apiPatternValue()}, Returns: []*Type{TAny}, BarrierPos: -1},
			// Table / record forms always build a NewList.
			{Args: []*Type{TMap, TList}, Impl: Go(updateHandler), Returns: []*Type{TList}, BarrierPos: -1},
			{Args: []*Type{TMap, TMap}, Impl: Go(updateRecordHandler), Returns: []*Type{TList}, BarrierPos: -1},
		},
	},

	// ---- remove ----
	{
		Name: "remove",

		Signatures: []Signature{
			// Entity / API forms return whatever the SDK yields (convertResultItem): Any.
			{Args: []*Type{TMap, TResourceEntity}, Impl: Go(removeEntityOptsHandler), Returns: []*Type{TAny}, BarrierPos: -1},
			{Args: []*Type{TResourceEntity}, Impl: Go(removeEntityHandler), Returns: []*Type{TAny}, BarrierPos: -1},
			{Args: []*Type{TMap, TMap}, Impl: Go(removeAPIOptsHandler), Patterns: map[int]Value{1: apiPatternValue()}, Returns: []*Type{TAny}, BarrierPos: -1},
			{Args: []*Type{TMap}, Impl: Go(removeAPIHandler), Patterns: map[int]Value{0: apiPatternValue()}, Returns: []*Type{TAny}, BarrierPos: -1},
			// Table / record forms always build a NewList.
			{Args: []*Type{TMap, TList}, Impl: Go(removeHandler), Returns: []*Type{TList}, BarrierPos: -1},
			{Args: []*Type{TMap, TMap}, Impl: Go(removeRecordHandler), Returns: []*Type{TList}, BarrierPos: -1},
		},
	},
}

// apiPatternValue returns the pattern map {kind:"api"} used by signature
// matching to discriminate API maps from plain maps.
func apiPatternValue() Value {
	apiPattern := NewOrderedMap()
	apiPattern.Set("kind", NewString("api"))
	return NewMap(apiPattern)
}

// ---- handlers extracted from per-word RegisterFoo closures ----

// impliesHandler implements the "implies" boolean operator. Args[1] is
// the antecedent (left), args[0] is the consequent (right): !left||right.
func impliesHandler(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
	left := CoerceBoolean(args[1])
	right := CoerceBoolean(args[0])
	return []Value{NewBoolean(!left || right)}, nil
}

// folderOptsHandler implements `folder` with a leading {parents:bool} options map.
func folderOptsHandler(args []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
	optsVal := args[0]
	pathVal := args[1]
	if !IsPathon(pathVal) {
		return nil, fmt.Errorf("folder: expected Path, got %s", pathVal.Parent().String())
	}
	parents := true
	if optsMap, _ := AsMap(optsVal); optsMap != nil {
		if v, ok := optsMap.Get("parents"); ok && v.Parent().ConformsTo(TBoolean) {
			parents, _ = AsBoolean(v)
		}
	}
	_as0, _ := AsPathon(pathVal)
	return doFolder(_as0, parents, reg)
}

// folderHandler implements `folder` with a single Path arg (parents=true).
func folderHandler(args []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
	pathVal := args[0]
	if !IsPathon(pathVal) {
		return nil, fmt.Errorf("folder: expected Path, got %s", pathVal.Parent().String())
	}
	_as1, _ := AsPathon(pathVal)
	return doFolder(_as1, true, reg)
}

// doFolder is the shared body for both folder signatures; resolves and
// creates a directory via the configured FileOps.
func doFolder(p PathonInfo, parents bool, reg *Registry) ([]Value, error) {
	ops := EffectiveFileOps(reg)
	pathStr := p.String()

	if parents {
		if err := ops.MkdirAll(pathStr, 0755); err != nil {
			return []Value{NewError(fmt.Errorf("folder: %w", err))}, nil
		}
	} else {
		resolved, err := ops.ResolvePath(pathStr)
		if err != nil {
			return []Value{NewError(fmt.Errorf("folder: %w", err))}, nil
		}
		if err := ops.MkdirAll(resolved, 0755); err != nil {
			return []Value{NewError(fmt.Errorf("folder: %w", err))}, nil
		}
	}

	return []Value{NewPathonVol(p.Volume, p.Parts, p.Abs)}, nil
}

// nowHandler returns the current instant as an Instant value, read from
// the registry's Clock capability (a wall clock by default; a FixedClock
// under test/spec) so temporal output is reproducible when frozen.
func nowHandler(_ []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
	return []Value{NewInstant(EffectiveClock(r).Now())}, nil
}

// sleepHandler pauses the current goroutine for the given milliseconds,
// or until the run's context ends (Registry.RunContext): a sleep takes no
// step, so the run's own looks at its context would not see the end until
// the sleep was over.
func sleepHandler(args []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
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
func intervalListHandler(tt TemporalModuleTypes) Handler {
	return func(args []Value, ctx map[string]Value, stack []Value, r *Registry) ([]Value, error) {
		return startInterval(tt, args, r, true)
	}
}

func intervalAtomHandler(tt TemporalModuleTypes) Handler {
	return func(args []Value, ctx map[string]Value, stack []Value, r *Registry) ([]Value, error) {
		return startInterval(tt, args, r, false)
	}
}

func startInterval(tt TemporalModuleTypes, args []Value, r *Registry, isList bool) ([]Value, error) {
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
				RunTimerCallback(fork, callback, isList)
			}
		}
	}()

	info := &IntervalInfo{
		ID:     id,
		Ms:     ms,
		Ticker: ticker,
		Done:   done,
	}
	return []Value{tt.NewInterval(info)}, nil
}

// cancelTimeoutHandler stops a pending Timeout timer.
func cancelTimeoutHandler(args []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
	ti, ok := args[0].Data().(*TimeoutInfo)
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
func cancelIntervalofHandler(args []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
	ii, ok := args[0].Data().(*IntervalInfo)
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
