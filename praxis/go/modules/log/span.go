package log

import (
	"fmt"

	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// span.go — phase 4 of boru:log: the OpenTelemetry *traces* signal.
//
// `Log.span NAME [ATTRS]` starts a span and returns a Span instance (an
// OrderedMap carrying the trace/span ids plus method closures). The span
// is pushed onto the registry's active-span stack, so any record emitted
// while it is open is stamped with its trace-id / span-id (the neutral
// trace-context propagation — no separate machinery). `Log.with-span
// NAME BODY` brackets a body: it starts a span, runs the body, records a
// raised error as the span status, ends the span, and re-raises. Span
// methods — `set-attr`, `add-event`, `record-error`, `end` — mutate the
// shared span state. Ended spans fan out to every attached sink's
// span-end hook (the memory sink captures them for `Log.traces`); a host
// OTel sink's OnSpanEnd translates them to OTel spans.

// startSpan mints a span, pushes it active, and notifies span-start
// hooks. A child (started while another span is open) inherits the
// parent's trace-id and records the parent's span-id; a root mints a new
// trace-id. Ids are derived from a per-registry counter so they are
// deterministic under a frozen clock.
func (lsr *state) startSpan(r *core.Registry, name string, attrs *core.OrderedMap) *spanState {
	if attrs == nil {
		attrs = core.NewOrderedMap()
	}
	lsr.mu.Lock()
	lsr.spanSeq++
	seq := lsr.spanSeq
	st := &spanState{
		spanID: fmt.Sprintf("%016x", seq),
		name:   name,
		attrs:  attrs,
		start:  lsr.now(r),
	}
	if n := len(lsr.spanStack); n > 0 {
		parent := lsr.spanStack[n-1]
		st.traceID = parent.traceID
		st.parentID = parent.spanID
	} else {
		st.traceID = fmt.Sprintf("%032x", seq)
	}
	lsr.spanStack = append(lsr.spanStack, st)
	// Gate span egress on the same log:emit policy as records and
	// measurements: when telemetry is denied, the span is tracked
	// internally (so propagation/bookkeeping stay consistent) but no sink
	// hook fires — a preattached host trace sink cannot exfiltrate span
	// names/attributes a sandbox forbade.
	var sinks []*logSink
	if policyAllowsEmit(r, policy.Args{"span": name}) {
		sinks = lsr.attachedSinksLocked()
	}
	lsr.mu.Unlock()
	// A host sink that owns tracing may return the real trace/span ids it
	// minted; the first non-empty context wins and restamps the span, so
	// records emitted inside it (and child spans) correlate with the
	// host's exported trace rather than the local deterministic ids.
	var host SpanContext
	for _, s := range sinks {
		if s.spanStart == nil {
			continue
		}
		ctx := s.spanStart(r, st)
		if host.TraceID == "" && host.SpanID == "" && (ctx.TraceID != "" || ctx.SpanID != "") {
			host = ctx
		}
	}
	if host.TraceID != "" || host.SpanID != "" {
		lsr.mu.Lock()
		if host.TraceID != "" {
			st.traceID = host.TraceID
		}
		if host.SpanID != "" {
			st.spanID = host.SpanID
		}
		lsr.mu.Unlock()
	}
	return st
}

// endSpan finalises a span (idempotent), removes it from the active
// stack wherever it sits, and notifies span-end hooks. Removing a
// non-top span (an out-of-order `s.finish`) rather than only popping the
// top prevents an already-ended span from resurfacing as
// Log.current-span and stamping stale ids onto later records.
func (lsr *state) endSpan(r *core.Registry, st *spanState) {
	lsr.mu.Lock()
	if st.ended {
		lsr.mu.Unlock()
		return
	}
	st.ended = true
	st.end = lsr.now(r)
	for i := len(lsr.spanStack) - 1; i >= 0; i-- {
		if lsr.spanStack[i] == st {
			lsr.spanStack = append(lsr.spanStack[:i], lsr.spanStack[i+1:]...)
			break
		}
	}
	var sinks []*logSink
	if policyAllowsEmit(r, policy.Args{"span": st.name}) {
		sinks = lsr.attachedSinksLocked()
	}
	lsr.mu.Unlock()
	for _, s := range sinks {
		if s.spanEnd != nil {
			s.spanEnd(r, st)
		}
	}
}

// attachedSinksLocked returns the attached sinks in order. Caller holds
// lsr.mu.
func (lsr *SinkRegistry) attachedSinksLocked() []*logSink {
	out := make([]*logSink, 0, len(lsr.attached))
	for _, n := range lsr.attached {
		if s := lsr.available[n]; s != nil {
			out = append(out, s)
		}
	}
	return out
}

// Traces returns the ended spans captured by the memory sink (a copy).
func (lsr *SinkRegistry) Traces() []*spanState {
	lsr.mu.Lock()
	defer lsr.mu.Unlock()
	return append([]*spanState(nil), lsr.spans...)
}

// spanToMap renders a span as a Record-shaped Map for Log.traces.
func spanToMap(st *spanState) core.Value {
	m := core.NewOrderedMap()
	m.Set("trace-id", core.NewString(st.traceID))
	m.Set("span-id", core.NewString(st.spanID))
	m.Set("parent-id", core.NewString(st.parentID))
	m.Set("name", core.NewString(st.name))
	m.Set("attributes", core.NewMap(cloneOrderedMap(st.attrs)))
	status := st.status
	if status == "" {
		status = "ok"
	}
	m.Set("status", core.NewString(status))
	m.Set("status-message", core.NewString(st.statusMsg))
	events := make([]core.Value, len(st.events))
	for i, e := range st.events {
		em := core.NewOrderedMap()
		em.Set("name", core.NewString(e.Name))
		em.Set("timestamp", content.NewDateTime(e.Timestamp))
		em.Set("attributes", e.Attributes)
		events[i] = core.NewMap(em)
	}
	m.Set("events", core.NewList(events))
	m.Set("start", content.NewDateTime(st.start))
	m.Set("end", content.NewDateTime(st.end))
	return core.NewMap(m)
}

// cloneOrderedMap returns a shallow copy, or a fresh empty map for nil.
func cloneOrderedMap(m *core.OrderedMap) *core.OrderedMap {
	out := core.NewOrderedMap()
	if m != nil {
		for _, k := range m.Keys() {
			v, _ := m.Get(k)
			out.Set(k, v)
		}
	}
	return out
}

// buildSpanInstance constructs the Span value: an OrderedMap carrying
// the trace/span ids and name as fields, plus the method closures
// (set-attr / add-event / record-error / end), all sharing st.
func buildSpanInstance(st *spanState, lsr *state) (*core.OrderedMap, error) {
	methods := spanNatives(st, lsr)
	home, err := newHome(owner, methods...)
	if err != nil {
		return nil, err
	}
	inst := core.NewOrderedMap()
	inst.Set("trace-id", core.NewString(st.traceID))
	inst.Set("span-id", core.NewString(st.spanID))
	inst.Set("name", core.NewString(st.name))
	for _, n := range methods {
		inst.Set(spanExportName(n.Name), wrapLoggerFnDef(n, home))
	}
	return inst, nil
}

func spanExportName(inner string) string { return inner[len("span-"):] }

// spanNatives builds the span instance methods closing over st (+lsr for
// end).
func spanNatives(st *spanState, lsr *state) []core.NativeFunc {
	return []core.NativeFunc{
		{
			Name: "span-set-attr",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TAtom, core.TAny},
				Returns:    []*core.Type{},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					key, err := args[0].AsConcreteAtom()
					if err != nil {
						return nil, r.BoruError("log_error", "attribute key must be an atom", "Span.set-attr")
					}
					lsr.mu.Lock()
					if !st.ended { // an ended span is frozen — its captured history is immutable
						st.attrs.Set(key, args[1])
					}
					lsr.mu.Unlock()
					return nil, nil
				}),
			}},
		},
		{
			Name: "span-add-event",
			Signatures: []core.Signature{
				{
					Args:       []*core.Type{core.TString, core.TMap},
					Returns:    []*core.Type{},
					BarrierPos: -1,
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
						return spanAddEvent(lsr, r, st, args[0], args[1])
					}),
				},
				{
					Args:       []*core.Type{core.TString},
					Returns:    []*core.Type{},
					BarrierPos: -1,
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
						return spanAddEvent(lsr, r, st, args[0], core.NewMap(core.NewOrderedMap()))
					}),
				},
			},
		},
		{
			Name: "span-record-error",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TAny},
				Returns:    []*core.Type{},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					lsr.mu.Lock()
					if !st.ended { // an ended span is frozen
						st.status = "error"
						st.statusMsg = core.FormatForPrint(args[0])
					}
					lsr.mu.Unlock()
					return nil, nil
				}),
			}},
		},
		{
			// Exported as `finish`, not `end`: `end` is the statement
			// separator token, so a `.end` dot-access would terminate the
			// statement instead of reading the method.
			Name: "span-finish",
			Signatures: []core.Signature{{
				Args:       []*core.Type{},
				Returns:    []*core.Type{},
				BarrierPos: -1,
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					lsr.endSpan(r, st)
					return nil, nil
				}),
			}},
		},
	}
}

func spanAddEvent(lsr *state, r *core.Registry, st *spanState, name, attrs core.Value) ([]core.Value, error) {
	n, err := name.AsConcreteString()
	if err != nil {
		return nil, r.BoruError("log_error", "event name must be a string", "Span.add-event")
	}
	lsr.mu.Lock()
	if !st.ended { // an ended span is frozen
		st.events = append(st.events, spanEvent{Name: n, Timestamp: lsr.now(r), Attributes: attrs})
	}
	lsr.mu.Unlock()
	return nil, nil
}

// --- top-level span words ---------------------------------------------------

func logSpanNative(lsr *state) core.NativeFunc {
	start := func(r *core.Registry, name string, attrs *core.OrderedMap) ([]core.Value, error) {
		st := lsr.startSpan(r, name, attrs)
		inst, err := buildSpanInstance(st, lsr)
		if err != nil {
			return nil, r.BoruError("log_error", err.Error(), "Log.span")
		}
		return []core.Value{core.NewMap(inst)}, nil
	}
	return core.NativeFunc{
		Name: "log-span",
		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TString, core.TMap},
				Returns:    []*core.Type{core.TMap},
				BarrierPos: -1,
				ReturnsFn:  spanShapeReturns(lsr),
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					name, err := args[0].AsConcreteString()
					if err != nil {
						return nil, r.BoruError("log_error", "span name must be a string", "Log.span")
					}
					return start(r, name, asConcreteOrderedMap(args[1]))
				}),
			},
			{
				Args:       []*core.Type{core.TString},
				Returns:    []*core.Type{core.TMap},
				BarrierPos: -1,
				ReturnsFn:  spanShapeReturns(lsr),
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					name, err := args[0].AsConcreteString()
					if err != nil {
						return nil, r.BoruError("log_error", "span name must be a string", "Log.span")
					}
					return start(r, name, nil)
				}),
			},
		},
	}
}

// withSpanReturnsFn is the check-mode shape for Log.with-span: it walks
// the BODY through the static analyser (like `do`'s ReturnsFn) so
// `boru check` catches undefined words / type errors inside a span body
// instead of only failing at runtime. The result is the body's top
// residual, matching the runtime (with-span returns the body's last
// value). args[1] is the body (args[0] is the span name).
func withSpanReturnsFn(args []core.Value, r *core.Registry) []core.Value {
	body := args[1]
	// A computed body the checker can't run statically gets a bounded
	// gradual dynamic(Any), same hatch `do` uses.
	if !(core.IsConcrete(&body) && body.Parent().ConformsTo(core.TList)) {
		return []core.Value{core.NewDynamicCarrier(core.TAny)}
	}
	stk := core.RunCarrierBody(r, body)
	if len(stk) == 0 {
		// NOTHING, matching the handler's `return nil, nil` for an empty
		// body residual. Claiming one Any here was an ARITY over-claim,
		// not merely an imprecise type: check modelled a value the run
		// never pushes, so a trailing word consumed the phantom
		// statically and starved at run time —
		// `Log.with-span "s" [Log.info "x"] Log.info` faulted under
		// -force-compile with CALL_NATIVE underflow at log-info, while
		// the interpreter left the un-dispatched Function on the stack.
		//
		// Deliberately NOT `do`'s rule. do's ReturnsFn yields
		// NewCarrier(TError) for a non-empty body with an empty residual
		// (basic/go/native_control.go) because do CATCHES: the raise is a
		// value it can hand back. with-span RE-RAISES (the runErr path
		// below), so there is no such value, and copying do's shape here
		// would reinstate the phantom. If with-span is ever made to catch,
		// this needs revisiting with it.
		return nil
	}
	return []core.Value{stk[len(stk)-1]}
}

// logWithSpanNative is `Log.with-span NAME BODY` — run BODY inside a
// span, record a raised error, end the span, and re-raise on error.
func logWithSpanNative(lsr *state) core.NativeFunc {
	return core.NativeFunc{
		Name: "log-with-span",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString, core.TList},
			Returns:    []*core.Type{core.TAny},
			NoEvalArgs: map[int]bool{1: true},
			BarrierPos: -1,
			ReturnsFn:  withSpanReturnsFn,
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
				name, err := args[0].AsConcreteString()
				if err != nil {
					return nil, r.BoruError("log_error", "span name must be a string", "Log.with-span")
				}
				// Validate BEFORE the span starts, so a malformed body raises
				// without leaving a span open.
				body, err := core.RequireConcreteList(args[1], "Log.with-span body")
				if err != nil {
					return nil, err
				}
				st := lsr.startSpan(r, name, nil)
				out, runErr := core.New(r).Run(body.Elems())
				if runErr != nil {
					lsr.mu.Lock()
					st.status = "error"
					st.statusMsg = runErr.Error()
					lsr.mu.Unlock()
					lsr.endSpan(r, st)
					return nil, runErr
				}
				lsr.endSpan(r, st)
				if len(out) > 0 {
					return []core.Value{out[len(out)-1]}, nil
				}
				return nil, nil
			}),
		}},
	}
}

// logEndNative is `Log.end SPAN` — end a span given its instance.
func logEndNative(lsr *state) core.NativeFunc {
	return core.NativeFunc{
		Name: "log-end",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TMap},
			Returns:    []*core.Type{},
			BarrierPos: -1,
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
				m, err := core.RequireConcreteMap(args[0], "Log.end")
				if err != nil {
					return nil, err
				}
				sidVal, ok := m.Get("span-id")
				if !ok {
					return nil, r.BoruError("log_error", "Log.end expects a span (no span-id field)", "Log.end")
				}
				sid, _ := sidVal.AsConcreteString()
				lsr.mu.Lock()
				var target *spanState
				if n := len(lsr.spanStack); n > 0 && lsr.spanStack[n-1].spanID == sid {
					target = lsr.spanStack[n-1]
				}
				lsr.mu.Unlock()
				if target == nil {
					return nil, r.BoruError("span-mismatch", "Log.end: span "+sid+" is not the active span", "Log.end")
				}
				lsr.endSpan(r, target)
				return nil, nil
			}),
		}},
	}
}

// logCurrentSpanNative is `Log.current-span` — the active span instance,
// or None.
func logCurrentSpanNative(lsr *state) core.NativeFunc {
	return core.NativeFunc{
		Name: "log-current-span",
		Signatures: []core.Signature{{
			Args:       []*core.Type{},
			Returns:    []*core.Type{core.TAny},
			BarrierPos: -1,
			Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
				lsr.mu.Lock()
				var st *spanState
				if n := len(lsr.spanStack); n > 0 {
					st = lsr.spanStack[n-1]
				}
				lsr.mu.Unlock()
				if st == nil {
					return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
				}
				inst, err := buildSpanInstance(st, lsr)
				if err != nil {
					return nil, r.BoruError("log_error", err.Error(), "Log.current-span")
				}
				return []core.Value{core.NewMap(inst)}, nil
			}),
		}},
	}
}

// logTracesNative is `Log.traces` — the ended spans captured by the
// memory sink.
func logTracesNative(lsr *state) core.NativeFunc {
	return core.NativeFunc{
		Name: "log-traces",
		Signatures: []core.Signature{{
			Args:       []*core.Type{},
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
			Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				spans := lsr.Traces()
				out := make([]core.Value, len(spans))
				for i, st := range spans {
					out[i] = spanToMap(st)
				}
				return []core.Value{core.NewList(out)}, nil
			}),
		}},
	}
}

// spanShapeReturns is the check-mode shape for Log.span: a concrete Span
// instance Map (shape-only) so a downstream `s.set-attr` / `s.end`
// resolves the method wrapper statically. Mirrors loggerShapeReturns.
func spanShapeReturns(lsr *state) func([]core.Value, *core.Registry) []core.Value {
	return func(_ []core.Value, _ *core.Registry) []core.Value {
		inst, err := buildSpanInstance(&spanState{attrs: core.NewOrderedMap()}, lsr)
		if err != nil {
			return []core.Value{core.NewCarrier(core.TMap)}
		}
		core.MarkShapeModel(inst) // a model span, never the run's
		return []core.Value{core.NewMap(inst)}
	}
}
