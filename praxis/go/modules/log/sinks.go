package log

import (
	"fmt"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// Span is a host-facing, read-only view of a span, passed to a host
// sink's OnSpanStart / OnSpanEnd (phase 4). It exposes the W3C trace
// context, the span name and attributes, the events, the status, and
// the start/end times — everything an OTel/Datadog bridge needs to
// translate the span without reaching into the engine's internal state.
type Span struct {
	TraceID       string
	SpanID        string
	ParentID      string
	Name          string
	Attributes    map[string]any
	Events        []SpanEvent
	Status        string // "" (ok) | "error"
	StatusMessage string
	StartUnixNano int64
	EndUnixNano   int64
}

// SpanEvent is a host-facing view of a timestamped span event, so a
// host OTel/Datadog sink can export events added by boru code via
// Span.add-event.
type SpanEvent struct {
	Name       string
	Attributes map[string]any
	UnixNano   int64
}

// SpanContext is what a host OnSpanStart hook may return to take
// ownership of trace identity: when the host owns tracing (e.g. an OTel
// SDK with its own sampler), it returns the real trace/span ids it
// minted, and the module restamps the span — and every record emitted
// inside it — with those ids so boru logs correlate with the host's
// exported trace. A zero value (both empty) keeps the module's local,
// deterministic ids.
type SpanContext struct {
	TraceID string
	SpanID  string
}

// newSpanView projects internal span state into the host-facing view.
func newSpanView(sp *spanState) Span {
	v := Span{
		TraceID:       sp.traceID,
		SpanID:        sp.spanID,
		ParentID:      sp.parentID,
		Name:          sp.name,
		Attributes:    omToNative(sp.attrs),
		Status:        sp.status,
		StatusMessage: sp.statusMsg,
		StartUnixNano: sp.start.UnixNano(),
	}
	for _, e := range sp.events {
		v.Events = append(v.Events, SpanEvent{
			Name:       e.Name,
			Attributes: valToNativeMap(e.Attributes),
			UnixNano:   e.Timestamp.UnixNano(),
		})
	}
	if !sp.end.IsZero() {
		v.EndUnixNano = sp.end.UnixNano()
	}
	return v
}

// omToNative converts an *OrderedMap to a Go map for the host view.
func omToNative(m *core.OrderedMap) map[string]any {
	if m == nil {
		return nil
	}
	return valToNativeMap(core.NewMap(m))
}

// valToNativeMap converts a Map Value to a Go map, or nil.
func valToNativeMap(v core.Value) map[string]any {
	if m, ok := core.ToNative(v).(map[string]any); ok {
		return m
	}
	return nil
}

// sinks.go — phase 3 of boru:log: provider hooks. A sink is a named
// consumer of records (and, in later phases, spans and measurements).
// Beyond the three built-ins, sinks are pluggable two ways, modelled on
// the parse/emit host-registration pattern:
//
//   - from Go, a host installs a sink with RegisterHostSink, passing
//     a SinkSpec — e.g. an OpenTelemetry / Datadog bridge that
//     translates the neutral Record to its SDK. This is the seam
//     that keeps the OTel SDK a HOST dependency, never a runtime one.
//   - from boru, `Log.register FN NAME MIN` installs a boru function as a
//     sink: FN is invoked with the record Map for every admitted record.
//
// Registering a sink also attaches it (the common intent — you
// registered it because you want it live); `Log.remove-sink` detaches
// without unregistering, and `Log.add-sink` re-attaches.

// SinkSpec is the host-registration envelope (the parse/emit Spec
// shape applied to logging). OnRecord is required; OnSpanStart/OnSpanEnd
// (phase 4) and OnMeasure (phase 5) are optional, so a logs-only sink
// leaves them nil. Name is a lowercase, unprefixed kind atom; MinLevel
// drops records below it before the handler runs.
type SinkSpec struct {
	Name     string
	MinLevel Level
	OnRecord func(Record) error
	// OnSpanStart may return a SpanContext to take ownership of trace
	// identity (host-owned tracing); a zero value keeps the module's
	// local ids. Return the zero value if you only observe spans.
	OnSpanStart func(Span) SpanContext
	OnSpanEnd   func(Span)
	OnMeasure   func(Measurement)
}

// CapSinks is the capability slot that holds a registry's sinks: the
// *SinkRegistry its boru:log words fan records out through.
const CapSinks = "engine.logsinks"

// HostSinks returns the sink registry installed on r, or nil if there is
// none: the module installs one at its first import, and a host may
// install its own before that with SetHostSinks.
func HostSinks(r *core.Registry) *SinkRegistry {
	lsr, _, _ := core.Cap[*SinkRegistry](r, CapSinks)
	return lsr
}

// SetHostSinks installs lsr as r's sink registry, the one the module's
// words use once a program imports it. A host calls it to attach its
// sinks — an OpenTelemetry or Datadog bridge, say — before the program
// runs `import "boru:log"`. Under a policy that does not install the log
// scope the slot is emptied instead, so no host sink is reached; the
// policy denies every emission there anyway, and logging must never stop
// a program.
func SetHostSinks(r *core.Registry, lsr *SinkRegistry) {
	if r == nil {
		return
	}
	if pol := hostPolicy(r); pol != nil && !pol.Installed("log") {
		_, _ = r.Capabilities.Delete(CapSinks)
		return
	}
	_ = r.Capabilities.Set(CapSinks, lsr)
}

// hostPolicy is the policy installed in r's kernel policy slot
// (core.CapPolicy), or nil if there is none. The module reads the slot
// itself rather than take a function from its host, so a host that
// installs a policy cannot offer the module outside it.
func hostPolicy(r *core.Registry) policy.Policy {
	pol, _, _ := core.Cap[policy.Policy](r, core.CapPolicy)
	return pol
}

// RegisterHostSink installs a host sink on r, creating and installing a
// default SinkRegistry first if the module has not been imported yet (so
// a host can attach an OpenTelemetry sink before `import "boru:log"`).
// The sink is registered AND attached. Validation errors (bad name, nil
// OnRecord, name collision) are returned.
func RegisterHostSink(r *core.Registry, spec SinkSpec) error {
	lsr, installed := installedSinks(r)
	if !installed {
		return fmt.Errorf("log: sink registry not installed (log scope disabled by policy)")
	}
	return lsr.RegisterSink(spec)
}

// installedSinks returns r's sink registry, installing a new one first if
// r has none: one registry however many of r's forks import the module at
// once (core.CapOrStore), as every fork shares r's store. Under a policy
// that does not install the log scope nothing is installed (SetHostSinks
// empties the slot there): the registry made is the caller's alone, and
// installed is false.
func installedSinks(r *core.Registry) (lsr *SinkRegistry, installed bool) {
	if lsr := HostSinks(r); lsr != nil {
		return lsr, true
	}
	if pol := hostPolicy(r); pol != nil && !pol.Installed("log") {
		return NewSinkRegistry(), false
	}
	lsr, _ = core.CapOrStore(r, CapSinks, NewSinkRegistry)
	return lsr, true
}

// validSinkName rejects empty / non-lowercase / whitespace-bearing
// names, keeping sink atoms a clean kind namespace.
func validSinkName(name string) error {
	if name == "" {
		return fmt.Errorf("log: sink name must not be empty")
	}
	if name != strings.ToLower(name) || strings.ContainsAny(name, " \t\n") {
		return fmt.Errorf("log: sink name %q must be lowercase with no spaces", name)
	}
	return nil
}

// installSink validates a sink's name against the existing set, then
// registers and attaches it. Shared by every registration path.
func (lsr *SinkRegistry) installSink(s *logSink) error {
	if err := validSinkName(s.name); err != nil {
		return err
	}
	lsr.mu.Lock()
	defer lsr.mu.Unlock()
	if _, exists := lsr.available[s.name]; exists {
		return fmt.Errorf("log: a sink named %q is already registered", s.name)
	}
	lsr.available[s.name] = s
	lsr.attached = append(lsr.attached, s.name)
	return nil
}

// RegisterSink installs a host SinkSpec. OnRecord must be non-nil.
func (lsr *SinkRegistry) RegisterSink(spec SinkSpec) error {
	if spec.OnRecord == nil {
		return fmt.Errorf("log: sink %q has a nil OnRecord handler", spec.Name)
	}
	s := &logSink{
		name: spec.Name,
		min:  spec.MinLevel,
		emit: func(_ *core.Registry, rec Record) error { return spec.OnRecord(rec) },
	}
	if spec.OnSpanStart != nil {
		s.spanStart = func(_ *core.Registry, sp *spanState) SpanContext { return spec.OnSpanStart(newSpanView(sp)) }
	}
	if spec.OnSpanEnd != nil {
		s.spanEnd = func(_ *core.Registry, sp *spanState) { spec.OnSpanEnd(newSpanView(sp)) }
	}
	if spec.OnMeasure != nil {
		s.measure = func(_ *core.Registry, m Measurement) { spec.OnMeasure(m) }
	}
	return lsr.installSink(s)
}

// registerFnSink installs a boru function as a sink. The function is
// invoked (in a sub-engine over the live registry, so it resolves
// module / global defs) with the record Map for every admitted record.
func (lsr *SinkRegistry) registerFnSink(name string, min Level, fn core.Value) error {
	s := &logSink{
		name: name,
		min:  min,
		emit: func(r *core.Registry, rec Record) error {
			// The record map is a resolved input; the fn value is the
			// PROGRAM (stepped, so it dispatches over the record).
			if _, err := core.RunResolved(r, []core.Value{rec.toMap()}, []core.Value{fn}); err != nil {
				return fmt.Errorf("log sink %q: %w", name, err)
			}
			return nil
		},
	}
	return lsr.installSink(s)
}

// logRegisterNative is `Log.register FN NAME MIN` — install a boru
// function as a sink at the given minimum level.
func logRegisterNative(lsr *state) core.NativeFunc {
	return core.NativeFunc{
		Name: "log-register",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TFunction, core.TAtom, core.TAtom},
			Returns:    []*core.Type{},
			BarrierPos: -1,
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
				name, err := args[1].AsConcreteAtom()
				if err != nil {
					return nil, r.BoruError("log_error", "sink name must be an atom", "Log.register")
				}
				min, err := levelArg(r, args[2], "Log.register")
				if err != nil {
					return nil, err
				}
				if err := checkLogInstall(r, "Log.register", name); err != nil {
					return nil, err
				}
				if err := lsr.registerFnSink(name, min, args[0]); err != nil {
					return nil, r.BoruError("sink-exists", err.Error(), "Log.register")
				}
				return nil, nil
			}),
		}},
	}
}
