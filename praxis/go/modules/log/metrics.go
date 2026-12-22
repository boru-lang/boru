package log

import (
	"time"

	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// metrics.go — phase 5 of boru:log: the OpenTelemetry *metrics*
// signal. `Log.counter NAME`, `Log.gauge NAME`, and `Log.histogram NAME`
// return instrument handles (the loggers/spans instance shape); a
// counter's `add` and a gauge/histogram's `record` method produce a
// neutral Measurement that fans out to every attached sink's measure
// hook. The memory sink captures them for `Log.measurements`; a host
// OTel sink's OnMeasure forwards them to a Meter. Metrics carry no
// severity, so the global level threshold does not apply — only the
// `log` policy scope gates them (telemetry egress).

// instrumentState is the per-instrument binding captured by its method
// closures: the instrument name, its kind, and the shared registry.
type instrumentState struct {
	name string
	kind string // "counter" | "gauge" | "histogram"
	lsr  *state
}

// recordMeasurement fans a measurement out to every attached sink's
// measure hook, gated on the log policy scope (dropped silently when
// denied — telemetry must never abort the program).
func (lsr *SinkRegistry) recordMeasurement(r *core.Registry, m Measurement) {
	if pol := hostPolicy(r); pol != nil {
		if pol.Check("log", "emit", policy.Args{"metric": m.Instrument}) != nil {
			return
		}
	}
	lsr.mu.Lock()
	sinks := lsr.attachedSinksLocked()
	lsr.mu.Unlock()
	for _, s := range sinks {
		if s.measure != nil {
			s.measure(r, m)
		}
	}
}

// Measurements returns the measurements captured by the memory sink.
func (lsr *SinkRegistry) Measurements() []Measurement {
	lsr.mu.Lock()
	defer lsr.mu.Unlock()
	return append([]Measurement(nil), lsr.measures...)
}

// attrsOrEmpty returns v if it is a concrete Map, else a fresh empty Map.
func attrsOrEmpty(v core.Value) core.Value {
	if core.IsConcrete(&v) && v.Parent() != nil && v.Parent().Equal(core.TMap) {
		return v
	}
	return core.NewMap(core.NewOrderedMap())
}

// measurementToMap renders a Measurement as a Record-shaped Map for
// Log.measurements.
func measurementToMap(m Measurement) core.Value {
	om := core.NewOrderedMap()
	om.Set("instrument", core.NewString(m.Instrument))
	om.Set("kind", core.NewString(m.Kind))
	om.Set("value", m.Value)
	om.Set("attributes", attrsOrEmpty(m.Attributes))
	om.Set("timestamp", content.NewDateTime(m.Timestamp))
	return core.NewMap(om)
}

// renderMeasurement formats a measurement for the console sink:
//
//	2021-01-01T00:00:00Z METRIC counter requests=1 region=eu
func renderMeasurement(m Measurement) string {
	out := m.Timestamp.UTC().Format(time.RFC3339) + " METRIC " + m.Kind + " " +
		m.Instrument + "=" + core.FormatForPrint(m.Value)
	if am, err := core.AsMap(attrsOrEmpty(m.Attributes)); err == nil && am != nil {
		for _, k := range am.Keys() {
			v, _ := am.Get(k)
			out += " " + k + "=" + core.FormatForPrint(v)
		}
	}
	return out
}

// buildInstrumentInstance constructs an instrument handle: an
// OrderedMap with a "name" / "kind" field and a single method — `add`
// for a counter, `record` for a gauge or histogram.
func buildInstrumentInstance(st *instrumentState) (*core.OrderedMap, error) {
	method := instrumentMethodName(st.kind)
	n := instrumentNative("instrument-"+method, st)
	home, err := newHome(owner, n)
	if err != nil {
		return nil, err
	}
	inst := core.NewOrderedMap()
	inst.Set("name", core.NewString(st.name))
	inst.Set("kind", core.NewString(st.kind))
	inst.Set(method, wrapLoggerFnDef(n, home))
	return inst, nil
}

// instrumentMethodName picks the recording verb for a kind.
func instrumentMethodName(kind string) string {
	if kind == "counter" {
		return "add"
	}
	return "record"
}

// instrumentNative builds the recording method (add / record) closing
// over the instrument state.
func instrumentNative(word string, st *instrumentState) core.NativeFunc {
	record := func(r *core.Registry, value, attrs core.Value) {
		st.lsr.recordMeasurement(r, Measurement{
			Instrument: st.name,
			Kind:       st.kind,
			Value:      value,
			Attributes: attrs,
			Timestamp:  st.lsr.now(r),
		})
	}
	return core.NativeFunc{
		Name: word,
		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TAny, core.TMap},
				Returns:    []*core.Type{},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					record(r, args[0], args[1])
					return nil, nil
				}),
			},
			{
				Args:       []*core.Type{core.TAny},
				Returns:    []*core.Type{},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					record(r, args[0], core.NewMap(core.NewOrderedMap()))
					return nil, nil
				}),
			},
		},
	}
}

// instrumentCtor builds a top-level instrument constructor (Log.counter
// / Log.gauge / Log.histogram).
func instrumentCtor(word, kind string, lsr *state) core.NativeFunc {
	shape := func(_ []core.Value, _ *core.Registry) []core.Value {
		inst, err := buildInstrumentInstance(&instrumentState{kind: kind, lsr: lsr})
		if err != nil {
			return []core.Value{core.NewCarrier(core.TMap)}
		}
		return []core.Value{core.NewMap(inst)}
	}
	return core.NativeFunc{
		Name: word,
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString},
			Returns:    []*core.Type{core.TMap},
			BarrierPos: -1,
			ReturnsFn:  shape,
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
				name, err := args[0].AsConcreteString()
				if err != nil {
					return nil, r.BoruError("log_error", "instrument name must be a string", word)
				}
				inst, err := buildInstrumentInstance(&instrumentState{name: name, kind: kind, lsr: lsr})
				if err != nil {
					return nil, r.BoruError("log_error", err.Error(), word)
				}
				return []core.Value{core.NewMap(inst)}, nil
			}),
		}},
	}
}

func logCounterNative(lsr *state) core.NativeFunc {
	return instrumentCtor("log-counter", "counter", lsr)
}

func logGaugeNative(lsr *state) core.NativeFunc {
	return instrumentCtor("log-gauge", "gauge", lsr)
}

func logHistogramNative(lsr *state) core.NativeFunc {
	return instrumentCtor("log-histogram", "histogram", lsr)
}

// logMeasurementsNative is `Log.measurements` — the measurements
// captured by the memory sink.
func logMeasurementsNative(lsr *state) core.NativeFunc {
	return core.NativeFunc{
		Name: "log-measurements",
		Signatures: []core.Signature{{
			Args:       []*core.Type{},
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
			Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				ms := lsr.Measurements()
				out := make([]core.Value, len(ms))
				for i, m := range ms {
					out[i] = measurementToMap(m)
				}
				return []core.Value{core.NewList(out)}, nil
			}),
		}},
	}
}
