package native

import (
	"time"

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
func dateCalArith(neg bool) Handler {
	sign := 1
	if neg {
		sign = -1
	}
	return func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
		t := AsDate(args[0])
		cd, _ := AsCalendarDuration(args[1])
		return []Value{NewDate(t.AddDate(sign*cd.Years, sign*cd.Months, sign*cd.Days))}, nil
	}
}

// dateTimeClkArith builds the DateTime ± ClockDuration → DateTime handler.
func dateTimeClkArith(neg bool) Handler {
	return func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
		t := AsDateTime(args[0])
		d, _ := AsClockDuration(args[1])
		if neg {
			d = -d
		}
		return []Value{NewDateTime(t.Add(d))}, nil
	}
}

// instantClkArith builds the Instant ± ClockDuration → Instant handler.
func instantClkArith(neg bool) Handler {
	return func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
		t := AsInstant(args[0])
		d, _ := AsClockDuration(args[1])
		if neg {
			d = -d
		}
		return []Value{NewInstant(t.Add(d))}, nil
	}
}

// addDateClkHandler (Date + ClockDuration → DateTime) has no sub
// counterpart, so it stays a plain handler.
func addDateClkHandler(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
	t := AsDate(args[0])
	d, _ := AsClockDuration(args[1])
	return []Value{NewDateTime(t.Add(d))}, nil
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
func dateSubHandler(tt TemporalModuleTypes) Handler {
	return func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
		days := int(civilDayNumber(AsDate(args[0])) - civilDayNumber(AsDate(args[1])))
		return []Value{tt.NewCalendarDuration(0, 0, days)}, nil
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
func dateTimeSubHandler(tt TemporalModuleTypes) Handler {
	return func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
		return []Value{tt.NewClockDuration(AsDateTime(args[0]).Sub(AsDateTime(args[1])))}, nil
	}
}

// instantSubHandler is Instant − Instant → ClockDuration.
func instantSubHandler(tt TemporalModuleTypes) Handler {
	return func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
		return []Value{tt.NewClockDuration(AsInstant(args[0]).Sub(AsInstant(args[1])))}, nil
	}
}

// timeOfDaySubHandler is TimeOfDay − TimeOfDay → ClockDuration.
func timeOfDaySubHandler(tt TemporalModuleTypes) Handler {
	return func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
		return []Value{tt.NewClockDuration(AsTimeOfDay(args[0]) - AsTimeOfDay(args[1]))}, nil
	}
}

// clockDurArith is ClockDuration ± ClockDuration → ClockDuration. A
// ClockDuration is an int64 nanosecond count, so the arithmetic is
// CHECKED — an out-of-range result raises rather than silently wrapping
// to an unrelated duration (the WAT Exhibit K policy, uniform with the
// integer words; PR #292 review).
func clockDurArith(tt TemporalModuleTypes, neg bool) Handler {
	op := "add"
	if neg {
		op = "sub"
	}
	return func(args []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
		a, _ := AsClockDuration(args[0])
		b, _ := AsClockDuration(args[1])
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
		return []Value{tt.NewClockDuration(time.Duration(c))}, nil
	}
}

// calDurArith is CalendarDuration ± CalendarDuration → CalendarDuration
// (component-wise; months are NOT normalised into years — a calendar
// duration is a symbolic tuple, not a fixed span).
func calDurArith(tt TemporalModuleTypes, neg bool) Handler {
	return func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
		a, _ := AsCalendarDuration(args[0])
		b, _ := AsCalendarDuration(args[1])
		s := 1
		if neg {
			s = -1
		}
		return []Value{tt.NewCalendarDuration(a.Years+s*b.Years, a.Months+s*b.Months, a.Days+s*b.Days)}, nil
	}
}

// clockDurDivHandler is ClockDuration ÷ ClockDuration → Float (a
// dimensionless ratio). Division by a zero duration follows IEEE-754
// (±Inf / NaN), like Float div.
func clockDurDivHandler(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
	a, _ := AsClockDuration(args[0])
	b, _ := AsClockDuration(args[1])
	return []Value{NewFloat(float64(a) / float64(b))}, nil
}

// clockDurModHandler is ClockDuration mod ClockDuration → ClockDuration.
// A zero divisor has no remainder (and integer % 0 would panic), so it is
// a hard error like integer modulo by zero.
func clockDurModHandler(tt TemporalModuleTypes) Handler {
	return func(args []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
		a, _ := AsClockDuration(args[0])
		b, _ := AsClockDuration(args[1])
		if b == 0 {
			return nil, r.BoruError("arith_error", "mod: modulo by a zero duration", "mod")
		}
		return []Value{tt.NewClockDuration(a % b)}, nil
	}
}

// TemporalArithmeticExtensions builds the add / sub WORD-EXTENSION
// clones boru:time-util exports (design/OPEN-WORDS.0.md §2.4 / §6
// migration 1): the temporal overloads that historically sat on the
// core words, now anchored to types boru:time-util owns — which is
// exactly what the ownership-anchor rule (requireOwnedAnchor,
// design/OPEN-WORDS.1.md R1) verifies at transplant against the clone's
// declared owner. The handlers stay here beside the other math handlers;
// only the signature tuples reference the minted types. BuildTimeModule
// places each clone in the export map under its base name, so importing
// the module transplants the overloads onto the importer's bare
// add / sub (and TimeUtil.add / TimeUtil.sub work namespaced).
func TemporalArithmeticExtensions(tt TemporalModuleTypes) []FnDefInfo {
	// Every tuple anchors on a type this module owns: the per-import
	// duration / time-of-day mints, or — for the affine POINT − POINT
	// overloads (Date − Date, DateTime − DateTime, Instant − Instant) —
	// the globally registered Date / DateTime / Instant, whose owner is
	// boru:time-util too (basic's RegisterTemporalType).
	return []FnDefInfo{
		NewWordExtension("boru:time-util", "add", []Signature{
			{Args: []*Type{TDate, tt.CalendarDuration}, Impl: Go(dateCalArith(false)), Returns: []*Type{TDate}, BarrierPos: -1},
			{Args: []*Type{TDateTime, tt.ClockDuration}, Impl: Go(dateTimeClkArith(false)), Returns: []*Type{TDateTime}, BarrierPos: -1},
			{Args: []*Type{TInstant, tt.ClockDuration}, Impl: Go(instantClkArith(false)), Returns: []*Type{TInstant}, BarrierPos: -1},
			{Args: []*Type{TDate, tt.ClockDuration}, Impl: Go(addDateClkHandler), Returns: []*Type{TDateTime}, BarrierPos: -1},
			// duration + duration (same leaf)
			{Args: []*Type{tt.ClockDuration, tt.ClockDuration}, Impl: Go(clockDurArith(tt, false)), Returns: []*Type{tt.ClockDuration}, BarrierPos: -1},
			{Args: []*Type{tt.CalendarDuration, tt.CalendarDuration}, Impl: Go(calDurArith(tt, false)), Returns: []*Type{tt.CalendarDuration}, BarrierPos: -1},
		}),
		NewWordExtension("boru:time-util", "sub", []Signature{
			{Args: []*Type{TDate, tt.CalendarDuration}, Impl: Go(dateCalArith(true)), Returns: []*Type{TDate}, BarrierPos: -1},
			{Args: []*Type{TDateTime, tt.ClockDuration}, Impl: Go(dateTimeClkArith(true)), Returns: []*Type{TDateTime}, BarrierPos: -1},
			{Args: []*Type{TInstant, tt.ClockDuration}, Impl: Go(instantClkArith(true)), Returns: []*Type{TInstant}, BarrierPos: -1},
			// point − point → duration (the affine core)
			{Args: []*Type{TDate, TDate}, Impl: Go(dateSubHandler(tt)), Returns: []*Type{tt.CalendarDuration}, BarrierPos: -1},
			{Args: []*Type{TDateTime, TDateTime}, Impl: Go(dateTimeSubHandler(tt)), Returns: []*Type{tt.ClockDuration}, BarrierPos: -1},
			{Args: []*Type{TInstant, TInstant}, Impl: Go(instantSubHandler(tt)), Returns: []*Type{tt.ClockDuration}, BarrierPos: -1},
			{Args: []*Type{tt.TimeOfDay, tt.TimeOfDay}, Impl: Go(timeOfDaySubHandler(tt)), Returns: []*Type{tt.ClockDuration}, BarrierPos: -1},
			// duration − duration (same leaf)
			{Args: []*Type{tt.ClockDuration, tt.ClockDuration}, Impl: Go(clockDurArith(tt, true)), Returns: []*Type{tt.ClockDuration}, BarrierPos: -1},
			{Args: []*Type{tt.CalendarDuration, tt.CalendarDuration}, Impl: Go(calDurArith(tt, true)), Returns: []*Type{tt.CalendarDuration}, BarrierPos: -1},
		}),
		NewWordExtension("boru:time-util", "div", []Signature{
			{Args: []*Type{tt.ClockDuration, tt.ClockDuration}, Impl: Go(clockDurDivHandler), Returns: []*Type{TFloat}, BarrierPos: -1},
		}),
		NewWordExtension("boru:time-util", "mod", []Signature{
			{Args: []*Type{tt.ClockDuration, tt.ClockDuration}, Impl: Go(clockDurModHandler(tt)), Returns: []*Type{tt.ClockDuration}, BarrierPos: -1},
		}),
	}
}
