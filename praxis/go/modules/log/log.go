// Package log is boru:log, structured logging for a program: six
// severity levels over a global threshold, records with structured
// fields fanned out to sinks, named loggers that stamp default fields on
// every record, spans that tie the records emitted inside them to a
// trace, and counter, gauge and histogram instruments
// (design/LOG-MODULE.10.md). Three sinks come with it: console, on Go's
// standard log package, writing a line per record to the error stream of
// the registry a word runs on and attached by default; memory, which
// keeps records, ended spans and measurements for Log.dump, Log.traces
// and Log.measurements; and null.
//
// It is praxis's, not pure's (design/CLI-BASE-LAYER.0.md §3.3): its words
// write to the host's error stream, read the time it is, and answer to
// the host's policy. Which clock stamps a record is its host's to say.
// [Module] reads the wall clock; [ModuleWith] takes a function the host
// gives it, which the language answers with the run's clock — a clock a
// host or a test can fix (praxis.SetHostClock), so that every timestamp
// the module records is the same on every run under it. The policy is
// the one installed in the kernel's policy slot (core.CapPolicy), which
// the module reads for itself: it asks the policy whether a record, a
// span's start and end, or a measurement may be emitted (scope log,
// operation emit), dropping what is denied, and whether a sink may be
// added, removed or registered (log, install), refusing what is denied.
//
// A host offers the module with a resolver:
//
//	r.Modules.Resolver = pure.NativeResolver(log.Module())
//
// after which `import "boru:log"` binds Log. The sinks are the importing
// registry's: a host installs a registry of its own with [SetHostSinks]
// before the import, or reaches the one the import made with
// [HostSinks], and adds a sink of Go callbacks with [RegisterHostSink] —
// an OpenTelemetry or Datadog bridge, say, which keeps that SDK a
// dependency of the host's and never of the module's.
//
// The package imports the kernel, praxis's policy package, basic's
// content types and pure, and nothing of praxis's root, so a host offers
// it without linking the capability implementations (test/go/tiergate
// holds it there). It is not for the static tiers
// (design/CLI-BASE-LAYER.0.md §3.4) yet: a record's timestamp is a
// DateTime, one of basic's content types, whose structured scalars
// validate what they hold with net, so a host that offers the module
// links the network packages until those types leave content. A registry
// builds the module at its first import, over a home registry of its own
// that holds the module's words and nothing else (pure.ModuleHome); each
// logger, span and instrument is a Map of methods over a home of the
// same kind, and its methods, like the module's words, run on the
// registry of the program that calls them.
package log

import (
	"time"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// owner is the module's reference: the mint owner of its home and of
// every logger's, span's and instrument's.
const owner = "boru:log"

// newHome makes a home registry that holds the given natives and nothing
// else: the module's home, and each logger's, span's and instrument's. A
// variable so a test can make it fail (design/TEST-SEAMS.10.md).
var newHome = pure.ModuleHome

// Module returns boru:log with its words stamping times from the wall
// clock.
func Module() pure.NativeModule { return ModuleWith(nil) }

// ModuleWith returns boru:log with its words stamping records, a span's
// start and end, span events and measurements with the time now answers
// for the registry a word runs on. A nil now is the wall clock's, as
// Module's. The language passes the run's clock (lang/go/modules), so a
// fixed clock fixes every timestamp the module records.
func ModuleWith(now func(r *core.Registry) time.Time) pure.NativeModule {
	if now == nil {
		now = wallClock
	}
	return pure.NativeModule{
		Name: "log",
		Build: func(parent *core.Registry) (core.ModuleDesc, error) {
			return build(parent, now)
		},
		Docs:     docs(),
		Examples: examples(),
	}
}

// wallClock is Module's clock: the wall clock's time.
func wallClock(*core.Registry) time.Time { return time.Now() }

// state is what one build of the module closes its words over: the sink
// registry of the registry that imported it, and the clock the build
// stamps times from. It embeds the sink registry, so a word reaches the
// registry's level, sinks and buffers through it. The clock is the
// build's, not the sink registry's, since a host may install one sink
// registry for builds that read different clocks.
type state struct {
	*SinkRegistry
	now func(*core.Registry) time.Time
}

// exportNames maps each word's inner name to the name a program types
// after `Log.`; the inner names carry a `log-` prefix to stay clear of
// any same-named word.
var exportNames = map[string]string{
	"log-trace":        "trace",
	"log-debug":        "debug",
	"log-info":         "info",
	"log-warn":         "warn",
	"log-error":        "error",
	"log-fatal":        "fatal",
	"log-log":          "log",
	"log-set-level":    "set-level",
	"log-get-level":    "get-level",
	"log-enabled":      "enabled",
	"log-set-format":   "set-format",
	"log-get-format":   "get-format",
	"log-add-sink":     "add-sink",
	"log-remove-sink":  "remove-sink",
	"log-sinks":        "sinks",
	"log-dump":         "dump",
	"log-clear":        "clear",
	"log-logger":       "logger",
	"log-with":         "with",
	"log-register":     "register",
	"log-span":         "span",
	"log-with-span":    "with-span",
	"log-end":          "end-span",
	"log-current-span": "current-span",
	"log-traces":       "traces",
	"log-counter":      "counter",
	"log-gauge":        "gauge",
	"log-histogram":    "histogram",
	"log-measurements": "measurements",
}

// build makes boru:log for parent, its words stamping times from now.
//
// The wrappers dispatch to each inner native's handler through the
// trivial-delegation short-circuit, which runs it on the live registry of
// the calling program — so a handler reaches that registry's error
// stream, clock and policy as the core `print` word does.
func build(parent *core.Registry, now func(*core.Registry) time.Time) (core.ModuleDesc, error) {
	// One sink registry per importing registry, captured by every word
	// closure (the boru:rand state pattern). A host may install one with
	// SetHostSinks before the program imports the module — to attach an
	// OpenTelemetry sink, say — and the module uses it; otherwise the
	// module makes one (console attached) and installs it on parent, so a
	// host that calls RegisterHostSink after the import reaches this same
	// registry (HostSinks would otherwise answer nil, and the late sink
	// would land on a second registry the imported words never use).
	lsr := HostSinks(parent)
	if lsr == nil {
		lsr = NewSinkRegistry()
		SetHostSinks(parent, lsr)
	}
	words := natives(&state{SinkRegistry: lsr, now: now})
	home, err := newHome(owner, words...)
	if err != nil {
		return core.ModuleDesc{}, err
	}
	exports := core.NewOrderedMap()
	for _, n := range words {
		exports.Set(exportNames[n.Name], pure.WrapNative(n, home))
	}
	return pure.NativeDesc(parent, "Log", home, exports), nil
}
