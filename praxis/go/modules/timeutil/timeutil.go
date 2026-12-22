// Package timeutil is boru:time-util, time for a program: Instants,
// Dates and DateTimes from the clock or from Unix time, the calendar and
// clock durations between them and the arithmetic over them (the add,
// sub, div and mod overloads an import gives the bare words), time zones,
// formatting, and the words that wait — TimeUtil.sleep, TimeUtil.timeout,
// TimeUtil.interval, TimeUtil.await and TimeUtil.cancel.
//
// It is praxis's, not pure's (design/CLI-BASE-LAYER.0.md §3.3): its words
// read the time it is, and wait for time to pass. Which clock is its
// host's to say. [Module] reads the wall clock; [ModuleWith] takes a
// function the host gives it, which the language answers with the run's
// clock — a clock a host or a test can fix (praxis.SetHostClock), so that
// TimeUtil.now, now-local, today, today-utc and elapsed answer the same on
// every run under it. The waits are real time on every host.
//
// A host offers the module with a resolver:
//
//	r.Modules.Resolver = pure.NativeResolver(timeutil.Module())
//
// after which `import "boru:time-util"` binds TimeUtil and gives the bare
// add, sub, div and mod its temporal overloads. The package imports the kernel,
// basic's content types and pure, and nothing of praxis's root, so a host
// offers it without linking the capability implementations
// (test/go/tiergate holds it there). It is not for the static tiers
// (design/CLI-BASE-LAYER.0.md §3.4) yet: the temporal types are basic's
// content package's, whose structured scalars validate what they hold with
// net, so a host that offers the module links the network packages until
// those types leave content. A registry builds the module at its first
// import, over a home registry of its own that holds the module's words
// and nothing else (pure.ModuleHome), with the temporal types minted there
// from the importing registry's counter; a body that TimeUtil.await,
// TimeUtil.timeout or TimeUtil.interval runs goes on a fork of the
// importing program's registry.
package timeutil

import (
	"time"

	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// owner is the module's reference: its home's mint owner, and the owner
// of the temporal types it mints.
const owner = "boru:time-util"

// Module returns boru:time-util with its words reading the wall clock.
func Module() pure.NativeModule { return ModuleWith(nil) }

// ModuleWith returns boru:time-util with its words reading the time now
// answers for the registry a word runs on: TimeUtil.now, now-local, today,
// today-utc and elapsed. A nil now is the wall clock's, as Module's. The
// language passes the run's clock (lang/go/modules), so a fixed clock
// fixes what those words answer.
func ModuleWith(now func(r *core.Registry) time.Time) pure.NativeModule {
	if now == nil {
		now = wallClock
	}
	return pure.NativeModule{
		Name: "time-util",
		Build: func(parent *core.Registry) (core.ModuleDesc, error) {
			return build(parent, now)
		},
		Docs:     docs(),
		Examples: examples(),
	}
}

// wallClock is Module's clock: the wall clock's time.
func wallClock(*core.Registry) time.Time { return time.Now() }

// build makes boru:time-util for parent, with its words reading now.
func build(parent *core.Registry, now func(*core.Registry) time.Time) (core.ModuleDesc, error) {
	home, err := pure.ModuleHome(owner)
	if err != nil { //covergate:allow ModuleHome given no natives fails only where core.NewRegistry does, which ModuleHome's own guard proves unreachable
		return core.ModuleDesc{}, err
	}
	// The module-owned temporal types (TimeOfDay, Duration, CalendarDuration,
	// ClockDuration, Timezone, Timeout, Interval) escape to the importer — as
	// exported type literals, as the Parent tag on every value of theirs the
	// words produce, and inside the add/sub word-extension signatures — so
	// they draw IDs from the importing tree's counter (core TypeTable.mintID;
	// boru:matrix-util's tensor types are minted the same way).
	home.Types.AdoptSeqFrom(parent.Types)
	tt := content.MintTemporalModuleTypes(home)

	async := AsyncNatives(tt, now)
	if err := pure.RegisterNatives(home, append(timeNatives(tt, now), async...)...); err != nil { //covergate:allow the natives' names are fixed literals that core.ValidateWordName accepts, the only refusal RegisterNativeFunc records
		return core.ModuleDesc{}, err
	}

	exports := pure.WrapNatives(async, home)

	// Construction — numeric and IANA-zone only. ISO 8601 date /
	// datetime / instant / time-of-day / duration string parsing
	// was removed as a feature; construct dates from `now-local`,
	// `today`, `today-utc`, `unix`, `unix-ms`, `unix-ns`, the
	// numeric duration constructors (`years`, `months`, `days`,
	// `hours`, `minutes`, `seconds`, …), or `cal-dur` directly.
	exports.Set("tz", pure.WrapTyped("time-tz", home, tt.Timezone, core.TString))
	exports.Set("unix", pure.WrapTyped("time-unix", home, content.TInstant, core.TInteger))
	exports.Set("unix-ms", pure.WrapTyped("time-unix-ms", home, content.TInstant, core.TInteger))
	exports.Set("unix-ns", pure.WrapTyped("time-unix-ns", home, content.TInstant, core.TInteger))

	// Current time
	exports.Set("now-local", pure.WrapTyped("time-now-local", home, content.TDateTime))
	exports.Set("today", pure.WrapTyped("time-today", home, content.TDate))
	exports.Set("today-utc", pure.WrapTyped("time-today-utc", home, content.TDate))

	// Extraction (Date -> Integer)
	for _, name := range []string{"year", "month", "day", "weekday", "year-day", "iso-week", "quarter", "days-in-month", "days-in-year"} {
		exports.Set(name, pure.WrapTyped(name, home, core.TInteger, content.TDate))
	}
	for _, name := range []string{"weekday-name", "month-name"} {
		exports.Set(name, pure.WrapTyped(name, home, core.TString, content.TDate))
	}
	exports.Set("is-leap-year", pure.WrapTyped("is-leap-year", home, core.TBoolean, content.TDate))

	// Extraction from Instant
	exports.Set("to-unix", pure.WrapTyped("to-unix", home, core.TInteger, content.TInstant))
	exports.Set("to-unix-ms", pure.WrapTyped("to-unix-ms", home, core.TInteger, content.TInstant))

	// Comparison (Date Date -> Boolean)
	for _, name := range []string{"is-before", "is-after", "is-equal"} {
		exports.Set(name, pure.WrapTyped(name, home, core.TBoolean, content.TDate, content.TDate))
	}

	// Formatting
	exports.Set("to-string", pure.WrapTyped("to-string", home, core.TString, content.TDate))
	// Params match the inner native's Args (sig order: top-first).
	// stack `date layout`: Params[0]=layout (top, String), Params[1]=date (deeper, Date).
	exports.Set("format", pure.WrapTyped("format", home, core.TString, core.TString, content.TDate))
	exports.Set("to-iso", pure.WrapTyped("to-iso", home, core.TString, content.TDate))

	// Duration construction
	for _, name := range []string{"years", "months", "weeks", "days"} {
		exports.Set(name, pure.WrapTyped(name, home, tt.CalendarDuration, core.TInteger))
	}
	for _, name := range []string{"hours", "minutes", "seconds", "ms", "us", "ns"} {
		exports.Set(name, pure.WrapTyped(name, home, tt.ClockDuration, core.TNumber))
	}
	exports.Set("cal-dur", pure.WrapTyped("cal-dur", home, tt.CalendarDuration, core.TInteger, core.TInteger, core.TInteger))
	// ISO 8601 duration string parsing (`"P1Y2M3D" duration`)
	// removed as a feature. Use cal-dur or the years/months/days
	// constructors directly.

	// Duration extraction
	for _, name := range []string{"total-hours", "total-minutes", "total-seconds", "total-ms"} {
		exports.Set(name, pure.WrapTyped(name, home, core.TFloat, tt.ClockDuration))
	}
	for _, name := range []string{"dur-years", "dur-months", "dur-days"} {
		exports.Set(name, pure.WrapTyped(name, home, core.TInteger, tt.CalendarDuration))
	}
	exports.Set("dur-sign", pure.WrapTyped("dur-sign", home, core.TInteger, tt.CalendarDuration))

	// Arithmetic
	exports.Set("until", pure.WrapTyped("until", home, tt.CalendarDuration, content.TDate, content.TDate))
	exports.Set("since", pure.WrapTyped("since", home, tt.CalendarDuration, content.TDate, content.TDate))
	exports.Set("diff", pure.WrapTyped("diff", home, tt.ClockDuration, content.TInstant, content.TInstant))
	exports.Set("elapsed", pure.WrapTyped("elapsed", home, tt.ClockDuration, content.TInstant))

	// Comparison extended
	exports.Set("compare", pure.WrapTyped("time-compare", home, core.TInteger, content.TDate, content.TDate))
	exports.Set("is-between", pure.WrapTyped("is-between", home, core.TBoolean, content.TDate, content.TDate, content.TDate))
	exports.Set("earliest", pure.WrapTyped("earliest", home, content.TDate, content.TDate, content.TDate))
	exports.Set("latest", pure.WrapTyped("latest", home, content.TDate, content.TDate, content.TDate))

	// Conversion
	exports.Set("to-date", pure.WrapTyped("to-date", home, content.TDate, content.TDateTime))
	exports.Set("to-time-of-day", pure.WrapTyped("to-time-of-day", home, tt.TimeOfDay, content.TDateTime))
	exports.Set("to-datetime", pure.WrapTyped("to-datetime", home, content.TDateTime, content.TDate))
	// Wrapper Params match the inner native Args (sig order, top-first).
	exports.Set("to-instant", pure.WrapTyped("to-instant", home, content.TInstant, tt.Timezone, content.TDateTime))
	exports.Set("to-local", pure.WrapTyped("to-local", home, content.TDateTime, tt.Timezone, content.TInstant))
	exports.Set("to-utc", pure.WrapTyped("to-utc", home, content.TDateTime, content.TInstant))

	// Rounding
	exports.Set("start-of", pure.WrapTyped("start-of", home, content.TDate, core.TString, content.TDate))
	exports.Set("end-of", pure.WrapTyped("end-of", home, content.TDate, core.TString, content.TDate))

	// Timezone
	exports.Set("tz-utc", pure.WrapTyped("tz-utc", home, tt.Timezone))
	exports.Set("tz-local", pure.WrapTyped("tz-local", home, tt.Timezone))
	exports.Set("tz-name", pure.WrapTyped("tz-name", home, core.TString, tt.Timezone))
	exports.Set("tz-offset", pure.WrapTyped("tz-offset", home, core.TString, tt.Timezone, content.TInstant))
	exports.Set("is-dst", pure.WrapTyped("is-dst", home, core.TBoolean, tt.Timezone, content.TInstant))

	// Parsing — removed as a feature. parse-date / parse-datetime
	// (layout-based) and auto-date (auto-format-detecting) are gone.

	// Wrapper Params match inner native Args (sig order, top-first):
	// stack `date n add-days` → top=n (Integer)=sig[0], deeper=date (Date)=sig[1].
	for _, name := range []string{"add-days", "add-months", "add-years"} {
		exports.Set(name, pure.WrapTyped(name, home, content.TDate, core.TInteger, content.TDate))
	}

	// The module-owned temporal types, exported as type literals so the
	// importer can reference them — `x is TimeUtil.CalendarDuration`,
	// `def d:(TimeUtil.ClockDuration) …` — mirroring IO.StreamKind.
	exports.Set("TimeOfDay", core.NewTypeLiteral(tt.TimeOfDay))
	exports.Set("Duration", core.NewTypeLiteral(tt.Duration))
	exports.Set("CalendarDuration", core.NewTypeLiteral(tt.CalendarDuration))
	exports.Set("ClockDuration", core.NewTypeLiteral(tt.ClockDuration))
	exports.Set("Timezone", core.NewTypeLiteral(tt.Timezone))
	exports.Set("Timeout", core.NewTypeLiteral(tt.Timeout))
	exports.Set("Interval", core.NewTypeLiteral(tt.Interval))

	// The temporal add / sub / div / mod overloads, exported as WORD
	// EXTENSIONS (design/OPEN-WORDS.0.md): import transplants them onto
	// the importer's bare words of those names, and TimeUtil.add and the
	// rest work namespaced. Every tuple carries a type boru:time-util owns (this
	// import's duration mints, or Date / DateTime / Instant), which is
	// what the ownership-anchor rule requires (design/OPEN-WORDS.1.md R1).
	for _, ext := range arithmeticExtensions(tt) {
		exports.Set(ext.Extends, core.NewFunction(ext))
	}

	return pure.NativeDesc(parent, "TimeUtil", home, exports), nil
}
