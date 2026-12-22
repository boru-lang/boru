package log

import core "github.com/boru-lang/boru/core/go"

// logger.go — phase 2 of boru:log: contextual / named loggers.
//
// `Log.logger NAME` and `Log.with NAME FIELDS` return a logger instance
// (an OrderedMap of method closures, the same shape as a Rand.with-seed
// instance) bound to a name and a set of default attributes that are
// merged into every record it emits. `Logger.child FIELDS` derives a
// child logger layering more defaults. The instance methods are the six
// severity levels plus `child`; they share the module build's single
// sink registry, so an instance emit fans out through the same sinks
// and obeys the same global threshold as the top-level Log.* words.

// loggerState is the per-instance binding captured by a logger's method
// closures: its name, its default attributes, and the shared sink
// registry.
type loggerState struct {
	name  string
	attrs *core.OrderedMap // default attributes merged under each call's fields
	lsr   *state
}

// buildLoggerInstance constructs the OrderedMap of method FnDefs for one
// logger, each closing over st. Mirrors boru:rand's homeAndMethods
// (praxis/go/modules/rand): a home of the logger's own holds its methods
// and nothing else (newHome), and the exported FnDef wrappers carry that
// home so dot-access dispatch finds them.
func buildLoggerInstance(st *loggerState) (*core.OrderedMap, error) {
	methods := loggerNatives(st)
	home, err := newHome(owner, methods...)
	if err != nil {
		return nil, err
	}
	exports := core.NewOrderedMap()
	for _, n := range methods {
		exports.Set(loggerExportName(n.Name), wrapLoggerFnDef(n, home))
	}
	return exports, nil
}

// loggerExportName maps an inner native name (`logger-info`) to the
// dotted method a user types (`info`).
func loggerExportName(inner string) string {
	return inner[len("logger-"):]
}

// wrapLoggerFnDef builds the trivial-delegation FnDef wrapper for one
// logger method, carrying the instance's home.
func wrapLoggerFnDef(n core.NativeFunc, home *core.Registry) core.Value {
	sigs := make([]core.FnSig, len(n.Signatures))
	for i, s := range n.Signatures {
		params := make([]core.FnParam, len(s.Args))
		for j, t := range s.Args {
			params[j] = core.FnParam{Type: t}
		}
		sigs[i] = core.FnSig{
			Params:     params,
			Returns:    s.Returns,
			Impl:       core.Boru([]core.Value{core.NewWord(n.Name)}),
			BarrierPos: -1,
		}
	}
	return core.NewFunction(core.FnDefInfo{Name: n.Name, Signatures: sigs, Registry: home})
}

// loggerNatives builds the instance methods closing over st.
func loggerNatives(st *loggerState) []core.NativeFunc {
	funcs := []core.NativeFunc{loggerChildNative(st)}
	for _, lvl := range []struct {
		word  string
		level Level
	}{
		{"logger-trace", LevelTrace},
		{"logger-debug", LevelDebug},
		{"logger-info", LevelInfo},
		{"logger-warn", LevelWarn},
		{"logger-error", LevelError},
		{"logger-fatal", LevelFatal},
	} {
		funcs = append(funcs, loggerLevelNative(st, lvl.word, lvl.level))
	}
	return funcs
}

// loggerLevelNative builds one severity method (l.info, …) that emits
// with the logger's name and its defaults merged under the call fields.
func loggerLevelNative(st *loggerState, word string, level Level) core.NativeFunc {
	return core.NativeFunc{
		Name: word,
		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TAny, core.TMap},
				Returns:    []*core.Type{},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					emitWith(st.lsr, r, level, args[0], mergeAttrs(st.attrs, args[1]), st.name)
					return nil, nil
				}),
			},
			{
				Args:       []*core.Type{core.TAny},
				Returns:    []*core.Type{},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					emitWith(st.lsr, r, level, args[0], mergeAttrs(st.attrs, core.Value{}), st.name)
					return nil, nil
				}),
			},
		},
	}
}

// loggerChildNative builds `child FIELDS` — a new logger with the same
// name whose defaults are the parent's overlaid with FIELDS. Its
// check-mode shape is a logger instance like the parent's
// (loggerShapeReturns — the method SHAPE is state-independent), so a
// derived child's own method reads resolve statically too
// (`def c (l.child {y:2}) ; c.info "m"`, module-log.tsv:55).
func loggerChildNative(st *loggerState) core.NativeFunc {
	return core.NativeFunc{
		Name: "logger-child",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TMap},
			Returns:    []*core.Type{core.TMap},
			ReturnsFn:  loggerShapeReturns(st.lsr),
			BarrierPos: -1,
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
				merged := asConcreteOrderedMap(mergeAttrs(st.attrs, args[0]))
				inst, err := buildLoggerInstance(&loggerState{name: st.name, attrs: merged, lsr: st.lsr})
				if err != nil {
					return nil, r.BoruError("log_error", "child logger: "+err.Error(), "Logger.child")
				}
				return []core.Value{core.NewMap(inst)}, nil
			}),
		}},
	}
}

// logLoggerNative is the top-level `Log.logger NAME` — a logger with no
// default attributes.
func logLoggerNative(lsr *state) core.NativeFunc {
	return core.NativeFunc{
		Name: "log-logger",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString},
			Returns:    []*core.Type{core.TMap},
			BarrierPos: -1,
			ReturnsFn:  loggerShapeReturns(lsr),
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
				name, err := args[0].AsConcreteString()
				if err != nil {
					return nil, r.BoruError("log_error", "logger name must be a string", "Log.logger")
				}
				inst, err := buildLoggerInstance(&loggerState{name: name, attrs: core.NewOrderedMap(), lsr: lsr})
				if err != nil {
					return nil, r.BoruError("log_error", err.Error(), "Log.logger")
				}
				return []core.Value{core.NewMap(inst)}, nil
			}),
		}},
	}
}

// logWithNative is the top-level `Log.with NAME FIELDS` — a logger
// carrying default attributes.
func logWithNative(lsr *state) core.NativeFunc {
	return core.NativeFunc{
		Name: "log-with",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString, core.TMap},
			Returns:    []*core.Type{core.TMap},
			BarrierPos: -1,
			ReturnsFn:  loggerShapeReturns(lsr),
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
				name, err := args[0].AsConcreteString()
				if err != nil {
					return nil, r.BoruError("log_error", "logger name must be a string", "Log.with")
				}
				inst, err := buildLoggerInstance(&loggerState{
					name:  name,
					attrs: asConcreteOrderedMap(args[1]),
					lsr:   lsr,
				})
				if err != nil {
					return nil, r.BoruError("log_error", err.Error(), "Log.with")
				}
				return []core.Value{core.NewMap(inst)}, nil
			}),
		}},
	}
}

// loggerShapeReturns is the check-mode shape for Log.logger / Log.with.
// The handler does not run during static analysis, so without this the
// result is a shapeless Map carrier and `l.info` could not resolve the
// method wrapper. This returns a CONCRETE instance Map (built from a
// shape-only loggerState) so the field read resolves the closure-bearing
// wrapper — identical to boru:rand's withSeedReturns. The method SHAPE is
// state-independent, so no per-call behaviour is baked.
func loggerShapeReturns(lsr *state) func([]core.Value, *core.Registry) []core.Value {
	return func(_ []core.Value, _ *core.Registry) []core.Value {
		inst, err := buildLoggerInstance(&loggerState{name: "", attrs: core.NewOrderedMap(), lsr: lsr})
		if err != nil {
			return []core.Value{core.NewCarrier(core.TMap)}
		}
		core.MarkShapeModel(inst) // a model named "", never the run's logger
		return []core.Value{core.NewMap(inst)}
	}
}
