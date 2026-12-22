package timeutil

import (
	"time"

	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// Calendar arithmetic: the add / sub / div / mod overloads boru:time-util
// exports over its temporal types. The arithmetic words themselves are
// pure's (pure/go/arithmetic.go); these handlers stay with the module
// that owns the duration types, and with the content package's temporal
// types they compute on.

// The temporal add/sub overload pairs share one implementation each: the
// sub side is the add side with the duration negated (neg=true). Each
// builder returns the Handler for one (temporal, duration) sig pair.

// dateCalArith builds the Date ± CalendarDuration → Date handler.
func dateCalArith(neg bool) core.Handler {
	sign := 1
	if neg {
		sign = -1
	}
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		t := content.AsDate(args[0])
		cd, _ := content.AsCalendarDuration(args[1])
		return []core.Value{content.NewDate(t.AddDate(sign*cd.Years, sign*cd.Months, sign*cd.Days))}, nil
	}
}

// dateTimeClkArith builds the DateTime ± ClockDuration → DateTime handler.
func dateTimeClkArith(neg bool) core.Handler {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		t := content.AsDateTime(args[0])
		d, _ := content.AsClockDuration(args[1])
		if neg {
			d = -d
		}
		return []core.Value{content.NewDateTime(t.Add(d))}, nil
	}
}

// instantClkArith builds the Instant ± ClockDuration → Instant handler.
func instantClkArith(neg bool) core.Handler {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		t := content.AsInstant(args[0])
		d, _ := content.AsClockDuration(args[1])
		if neg {
			d = -d
		}
		return []core.Value{content.NewInstant(t.Add(d))}, nil
	}
}

// addDateClkHandler (Date + ClockDuration → DateTime) has no sub
// counterpart, so it stays a plain handler.
func addDateClkHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	t := content.AsDate(args[0])
	d, _ := content.AsClockDuration(args[1])
	return []core.Value{content.NewDateTime(t.Add(d))}, nil
}

// --- affine temporal arithmetic (boru:time-util) ---
//
// The affine package: subtracting two points of the same leaf yields a
// duration, durations of the same leaf add / subtract, and a ClockDuration
// pair supports div (→ Float ratio) and mod (→ ClockDuration remainder).
// These extensions read args in FORWARD form (args[0] is the first written
// operand), matching the existing Date±Duration overloads above, so
// `sub d1 d2` is d1 − d2 and `div c1 c2` is c1 ÷ c2.

// dateSubHandler is Date − Date → CalendarDuration (whole days). The
// difference is computed over CIVIL dates — each operand's y/m/d
// reconstructed at UTC midnight — never by dividing a wall-clock
// duration: in a DST-observing location consecutive local midnights can
// be 23 or 25 hours apart (a raw /24h truncates that ±1 day to 0), and
// time.Duration saturates for pairs more than ~290 years apart. The
// UTC-midnight Unix seconds divide by 86400 exactly (PR #292 review).
func dateSubHandler(tt content.TemporalModuleTypes) core.Handler {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		days := int(civilDayNumber(content.AsDate(args[0])) - civilDayNumber(content.AsDate(args[1])))
		return []core.Value{tt.NewCalendarDuration(0, 0, days)}, nil
	}
}

// civilDayNumber is t's calendar date as a day count (its y/m/d at UTC
// midnight, in days since the Unix epoch — negative before it).
func civilDayNumber(t time.Time) int64 {
	y, m, d := t.Date()
	secs := time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix()
	// Floor division: pre-epoch midnights are negative and must round
	// toward -inf so day arithmetic stays exact across the epoch.
	if secs >= 0 {
		return secs / 86400
	}
	return (secs - 86399) / 86400
}

// dateTimeSubHandler is DateTime − DateTime → ClockDuration.
func dateTimeSubHandler(tt content.TemporalModuleTypes) core.Handler {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		return []core.Value{tt.NewClockDuration(content.AsDateTime(args[0]).Sub(content.AsDateTime(args[1])))}, nil
	}
}

// instantSubHandler is Instant − Instant → ClockDuration.
func instantSubHandler(tt content.TemporalModuleTypes) core.Handler {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		return []core.Value{tt.NewClockDuration(content.AsInstant(args[0]).Sub(content.AsInstant(args[1])))}, nil
	}
}

// timeOfDaySubHandler is TimeOfDay − TimeOfDay → ClockDuration.
func timeOfDaySubHandler(tt content.TemporalModuleTypes) core.Handler {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		return []core.Value{tt.NewClockDuration(content.AsTimeOfDay(args[0]) - content.AsTimeOfDay(args[1]))}, nil
	}
}

// clockDurArith is ClockDuration ± ClockDuration → ClockDuration. A
// ClockDuration is an int64 nanosecond count, so the arithmetic is
// CHECKED — an out-of-range result raises rather than silently wrapping
// to an unrelated duration (the WAT Exhibit K policy, uniform with the
// integer words; PR #292 review).
func clockDurArith(tt content.TemporalModuleTypes, neg bool) core.Handler {
	op := "add"
	if neg {
		op = "sub"
	}
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		a, _ := content.AsClockDuration(args[0])
		b, _ := content.AsClockDuration(args[1])
		var c int64
		var ok bool
		if neg {
			c, ok = pure.CheckedSubInt(int64(a), int64(b))
		} else {
			c, ok = pure.CheckedAddInt(int64(a), int64(b))
		}
		if !ok {
			return nil, r.BoruError("integer_overflow",
				op+": ClockDuration overflow — the result does not fit the int64 nanosecond range", op)
		}
		return []core.Value{tt.NewClockDuration(time.Duration(c))}, nil
	}
}

// calDurArith is CalendarDuration ± CalendarDuration → CalendarDuration
// (component-wise; months are NOT normalised into years — a calendar
// duration is a symbolic tuple, not a fixed span).
func calDurArith(tt content.TemporalModuleTypes, neg bool) core.Handler {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		a, _ := content.AsCalendarDuration(args[0])
		b, _ := content.AsCalendarDuration(args[1])
		s := 1
		if neg {
			s = -1
		}
		return []core.Value{tt.NewCalendarDuration(a.Years+s*b.Years, a.Months+s*b.Months, a.Days+s*b.Days)}, nil
	}
}

// clockDurDivHandler is ClockDuration ÷ ClockDuration → Float (a
// dimensionless ratio). Division by a zero duration follows IEEE-754
// (±Inf / NaN), like Float div.
func clockDurDivHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	a, _ := content.AsClockDuration(args[0])
	b, _ := content.AsClockDuration(args[1])
	return []core.Value{core.NewFloat(float64(a) / float64(b))}, nil
}

// clockDurModHandler is ClockDuration mod ClockDuration → ClockDuration.
// A zero divisor has no remainder (and integer % 0 would panic), so it is
// a hard error like integer modulo by zero.
func clockDurModHandler(tt content.TemporalModuleTypes) core.Handler {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		a, _ := content.AsClockDuration(args[0])
		b, _ := content.AsClockDuration(args[1])
		if b == 0 {
			return nil, r.BoruError("arith_error", "mod: modulo by a zero duration", "mod")
		}
		return []core.Value{tt.NewClockDuration(a % b)}, nil
	}
}

// arithmeticExtensions builds the add / sub / div / mod WORD-EXTENSION
// clones boru:time-util exports (design/OPEN-WORDS.0.md §2.4 / §6
// migration 1): the temporal overloads that historically sat on the
// core words, now anchored to types boru:time-util owns — which is
// exactly what the ownership-anchor rule (requireOwnedAnchor,
// design/OPEN-WORDS.1.md R1) verifies at transplant against the clone's
// declared owner. Only the signature tuples reference the minted types;
// the handlers do not. build places each clone in the export map under
// its base name, so importing the module transplants the overloads onto
// the importer's bare words of those names (and TimeUtil.add and the rest
// work namespaced).
func arithmeticExtensions(tt content.TemporalModuleTypes) []core.FnDefInfo {
	// Every tuple anchors on a type this module owns: the per-import
	// duration / time-of-day mints, or — for the affine POINT − POINT
	// overloads (Date − Date, DateTime − DateTime, Instant − Instant) —
	// the globally registered Date / DateTime / Instant, whose owner is
	// boru:time-util too (basic's RegisterTemporalType).
	return []core.FnDefInfo{
		core.NewWordExtension("boru:time-util", "add", []core.Signature{
			{Args: []*core.Type{content.TDate, tt.CalendarDuration}, Impl: core.Go(dateCalArith(false)), Returns: []*core.Type{content.TDate}, BarrierPos: -1},
			{Args: []*core.Type{content.TDateTime, tt.ClockDuration}, Impl: core.Go(dateTimeClkArith(false)), Returns: []*core.Type{content.TDateTime}, BarrierPos: -1},
			{Args: []*core.Type{content.TInstant, tt.ClockDuration}, Impl: core.Go(instantClkArith(false)), Returns: []*core.Type{content.TInstant}, BarrierPos: -1},
			{Args: []*core.Type{content.TDate, tt.ClockDuration}, Impl: core.Go(addDateClkHandler), Returns: []*core.Type{content.TDateTime}, BarrierPos: -1},
			// duration + duration (same leaf)
			{Args: []*core.Type{tt.ClockDuration, tt.ClockDuration}, Impl: core.Go(clockDurArith(tt, false)), Returns: []*core.Type{tt.ClockDuration}, BarrierPos: -1},
			{Args: []*core.Type{tt.CalendarDuration, tt.CalendarDuration}, Impl: core.Go(calDurArith(tt, false)), Returns: []*core.Type{tt.CalendarDuration}, BarrierPos: -1},
		}),
		core.NewWordExtension("boru:time-util", "sub", []core.Signature{
			{Args: []*core.Type{content.TDate, tt.CalendarDuration}, Impl: core.Go(dateCalArith(true)), Returns: []*core.Type{content.TDate}, BarrierPos: -1},
			{Args: []*core.Type{content.TDateTime, tt.ClockDuration}, Impl: core.Go(dateTimeClkArith(true)), Returns: []*core.Type{content.TDateTime}, BarrierPos: -1},
			{Args: []*core.Type{content.TInstant, tt.ClockDuration}, Impl: core.Go(instantClkArith(true)), Returns: []*core.Type{content.TInstant}, BarrierPos: -1},
			// point − point → duration (the affine core)
			{Args: []*core.Type{content.TDate, content.TDate}, Impl: core.Go(dateSubHandler(tt)), Returns: []*core.Type{tt.CalendarDuration}, BarrierPos: -1},
			{Args: []*core.Type{content.TDateTime, content.TDateTime}, Impl: core.Go(dateTimeSubHandler(tt)), Returns: []*core.Type{tt.ClockDuration}, BarrierPos: -1},
			{Args: []*core.Type{content.TInstant, content.TInstant}, Impl: core.Go(instantSubHandler(tt)), Returns: []*core.Type{tt.ClockDuration}, BarrierPos: -1},
			{Args: []*core.Type{tt.TimeOfDay, tt.TimeOfDay}, Impl: core.Go(timeOfDaySubHandler(tt)), Returns: []*core.Type{tt.ClockDuration}, BarrierPos: -1},
			// duration − duration (same leaf)
			{Args: []*core.Type{tt.ClockDuration, tt.ClockDuration}, Impl: core.Go(clockDurArith(tt, true)), Returns: []*core.Type{tt.ClockDuration}, BarrierPos: -1},
			{Args: []*core.Type{tt.CalendarDuration, tt.CalendarDuration}, Impl: core.Go(calDurArith(tt, true)), Returns: []*core.Type{tt.CalendarDuration}, BarrierPos: -1},
		}),
		core.NewWordExtension("boru:time-util", "div", []core.Signature{
			{Args: []*core.Type{tt.ClockDuration, tt.ClockDuration}, Impl: core.Go(clockDurDivHandler), Returns: []*core.Type{core.TFloat}, BarrierPos: -1},
		}),
		core.NewWordExtension("boru:time-util", "mod", []core.Signature{
			{Args: []*core.Type{tt.ClockDuration, tt.ClockDuration}, Impl: core.Go(clockDurModHandler(tt)), Returns: []*core.Type{tt.ClockDuration}, BarrierPos: -1},
		}),
	}
}
