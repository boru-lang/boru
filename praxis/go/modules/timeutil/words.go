package timeutil

import (
	"fmt"
	"time"

	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
)

// --- helpers ---

// extractTime returns the time.Time from a Date, DateTime, or Instant value.
func extractTime(v core.Value) time.Time {
	if tp, ok := v.Data().(core.TimePayload); ok {
		if t, ok := tp.T.(time.Time); ok {
			return t
		}
	}
	return time.Time{}
}

// dateDiffCalendarDuration computes the CalendarDuration between two dates (from → to).
func dateDiffCalendarDuration(from, to time.Time) core.CalDurationData {
	years := to.Year() - from.Year()
	months := int(to.Month()) - int(from.Month())
	days := to.Day() - from.Day()
	if days < 0 {
		months--
		// Days in the previous month of 'to'
		prev := time.Date(to.Year(), to.Month(), 0, 0, 0, 0, 0, time.UTC)
		days += prev.Day()
	}
	if months < 0 {
		years--
		months += 12
	}
	return core.CalDurationData{Years: years, Months: months, Days: days}
}

// ISO 8601 duration parsing (parseISO8601Duration) and auto-date
// layout tables (autoDateLayouts) removed at the parser-hand-off
// step. boru no longer parses dates / times / durations from
// strings; construct via numeric helpers (cal-dur, years, months,
// days, hours, …) or via current-time sources (today, now-local,
// unix, unix-ms, unix-ns).

// --- builders for repeating shapes ---

// dateToIntNative builds a NativeFunc with a single [TDate] -> [TInteger]
// signature whose handler applies fn to the extracted time.Time.
func dateToIntNative(name string, fn func(time.Time) int64) core.NativeFunc {
	return core.NativeFunc{
		Name: name,

		Signatures: []core.Signature{{
			Args: []*core.Type{content.TDate},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				return []core.Value{core.NewInteger(fn(extractTime(args[0])))}, nil
			}),
			Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
		}},
	}
}

// dateToStringNative builds a NativeFunc with a single [TDate] -> [TString]
// signature whose handler applies fn to the extracted time.Time.
func dateToStringNative(name string, fn func(time.Time) string) core.NativeFunc {
	return core.NativeFunc{
		Name: name,

		Signatures: []core.Signature{{
			Args: []*core.Type{content.TDate},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				return []core.Value{core.NewString(fn(extractTime(args[0])))}, nil
			}),
			Returns: []*core.Type{core.TString}, BarrierPos: -1,
		}},
	}
}

// intToCalendarDurationNative builds a NativeFunc with [TInteger] -> [TCalendarDuration]
// where the handler turns the integer into a CalDurationData via fn.
func intToCalendarDurationNative(tt content.TemporalModuleTypes, name string, fn func(int) (int, int, int)) core.NativeFunc {
	return core.NativeFunc{
		Name: name,

		Signatures: []core.Signature{{
			Args: []*core.Type{core.TInteger},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				n, err := args[0].AsConcreteInteger()
				if err != nil {
					return nil, err
				}
				y, m, d := fn(int(n))
				return []core.Value{tt.NewCalendarDuration(y, m, d)}, nil
			}),
			Returns: []*core.Type{tt.CalendarDuration}, BarrierPos: -1,
		}},
	}
}

// numToClockDurationNative builds a NativeFunc with [TNumber] -> [TClockDuration]
// where the handler scales the numeric input by `unit`.
func numToClockDurationNative(tt content.TemporalModuleTypes, name string, unit time.Duration) core.NativeFunc {
	return core.NativeFunc{
		Name: name,

		Signatures: []core.Signature{{
			Args: []*core.Type{core.TNumber},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				n, err := core.AsNumber(args[0])
				if err != nil {
					return nil, err
				}
				return []core.Value{tt.NewClockDuration(time.Duration(n * float64(unit)))}, nil
			}),
			Returns: []*core.Type{tt.ClockDuration}, BarrierPos: -1,
		}},
	}
}

// clkDurationToFloatNative builds a NativeFunc with
// [TClockDuration] -> [TFloat] for a total-* extraction. `returnType`
// is exposed because total-ms historically declared TInteger even
// though the value pushed is Float.
func clkDurationToFloatNative(tt content.TemporalModuleTypes, name string, returnType *core.Type, fn func(time.Duration) float64) core.NativeFunc {
	return core.NativeFunc{
		Name: name,

		Signatures: []core.Signature{{
			Args: []*core.Type{tt.ClockDuration},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				d, _ := content.AsClockDuration(args[0])
				return []core.Value{core.NewFloat(fn(d))}, nil
			}),
			Returns: []*core.Type{returnType}, BarrierPos: -1,
		}},
	}
}

// calDurationToIntNative builds a NativeFunc with
// [TCalendarDuration] -> [TInteger] for dur-years/dur-months/dur-days.
func calDurationToIntNative(tt content.TemporalModuleTypes, name string, fn func(core.CalDurationData) int64) core.NativeFunc {
	return core.NativeFunc{
		Name: name,

		Signatures: []core.Signature{{
			Args: []*core.Type{tt.CalendarDuration},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				cd, _ := content.AsCalendarDuration(args[0])
				return []core.Value{core.NewInteger(fn(cd))}, nil
			}),
			Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
		}},
	}
}

// addDateNative builds the add-days/add-months/add-years words. The
// fn signature mirrors time.Time.AddDate's parameters so each word
// just supplies (years, months, days) shifts driven by the integer arg.
func addDateNative(name string, build func(n int) (years, months, days int)) core.NativeFunc {
	return core.NativeFunc{
		Name: name,

		Signatures: []core.Signature{{
			Args: []*core.Type{core.TInteger, content.TDate},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				n, err := args[0].AsConcreteInteger()
				if err != nil {
					return nil, err
				}
				t := extractTime(args[1])
				y, m, d := build(int(n))
				return []core.Value{content.NewDate(t.AddDate(y, m, d))}, nil
			}),
			// Every path builds a Date — the shift changes the value, never
			// the type.
			Returns: []*core.Type{content.TDate}, BarrierPos: -1,
		}},
	}
}

// --- Word definitions ---

// timeNatives builds the consolidated NativeFunc slice for the time
// module's Go-implemented words, parameterised by the per-import
// temporal type mints (tt) so every duration / timezone / time-of-day
// signature and constructed value carries that import's type identity.
func timeNatives(tt content.TemporalModuleTypes, now func(*core.Registry) time.Time) []core.NativeFunc {
	out := []core.NativeFunc{
		// --- Construction ---
		// ISO 8601 string parsers (time-date, time-datetime,
		// time-instant, time-time-of-day) were removed as a feature.
		// Construct via numeric helpers below or via the
		// extraction/conversion words.
		{
			Name: "time-tz",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					s, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					loc, err := time.LoadLocation(s)
					if err != nil {
						return nil, fmt.Errorf("tz: unknown timezone: %q", s)
					}
					return []core.Value{tt.NewTimezone(loc)}, nil
				}),
				Returns: []*core.Type{tt.Timezone}, BarrierPos: -1,
			}},
		},
		{
			Name: "time-unix",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					n, err := args[0].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					return []core.Value{content.NewInstant(time.Unix(n, 0))}, nil
				}),
				Returns: []*core.Type{content.TInstant}, BarrierPos: -1,
			}},
		},
		{
			Name: "time-unix-ms",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					n, err := args[0].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					return []core.Value{content.NewInstant(time.UnixMilli(n))}, nil
				}),
				Returns: []*core.Type{content.TInstant}, BarrierPos: -1,
			}},
		},
		{
			Name: "time-unix-ns",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					n, err := args[0].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					return []core.Value{content.NewInstant(time.Unix(0, n))}, nil
				}),
				Returns: []*core.Type{content.TInstant}, BarrierPos: -1,
			}},
		},
		// --- Current time (stack-only zero-arg words) ---
		{
			Name: "time-now-local",

			Signatures: []core.Signature{{
				Args: []*core.Type{},
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					return []core.Value{content.NewDateTime(now(r))}, nil
				}),
				Returns: []*core.Type{content.TDateTime}, BarrierPos: 0,
			}},
		},
		{
			Name: "time-today",

			Signatures: []core.Signature{{
				Args: []*core.Type{},
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					now := now(r)
					d := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
					return []core.Value{content.NewDate(d)}, nil
				}),
				Returns: []*core.Type{content.TDate}, BarrierPos: 0,
			}},
		},
		{
			Name: "time-today-utc",

			Signatures: []core.Signature{{
				Args: []*core.Type{},
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					now := now(r).UTC()
					d := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
					return []core.Value{content.NewDate(d)}, nil
				}),
				Returns: []*core.Type{content.TDate}, BarrierPos: 0,
			}},
		},
		// --- Extraction (Date -> Integer) ---
		dateToIntNative("year", func(t time.Time) int64 { return int64(t.Year()) }),
		dateToIntNative("month", func(t time.Time) int64 { return int64(t.Month()) }),
		dateToIntNative("day", func(t time.Time) int64 { return int64(t.Day()) }),
		dateToIntNative("weekday", func(t time.Time) int64 {
			wd := t.Weekday()
			iso := int64(wd)
			if wd == time.Sunday {
				iso = 7
			}
			return iso
		}),
		dateToIntNative("year-day", func(t time.Time) int64 { return int64(t.YearDay()) }),
		dateToStringNative("weekday-name", func(t time.Time) string { return t.Weekday().String() }),
		dateToStringNative("month-name", func(t time.Time) string { return t.Month().String() }),
		dateToIntNative("iso-week", func(t time.Time) int64 {
			_, week := t.ISOWeek()
			return int64(week)
		}),
		dateToIntNative("quarter", func(t time.Time) int64 {
			m := t.Month()
			return int64((int(m) + 2) / 3)
		}),
		dateToIntNative("days-in-month", func(t time.Time) int64 {
			last := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, t.Location())
			return int64(last.Day())
		}),
		dateToIntNative("days-in-year", func(t time.Time) int64 {
			y := t.Year()
			start := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)
			end := time.Date(y+1, 1, 1, 0, 0, 0, 0, time.UTC)
			return int64(end.Sub(start).Hours() / 24)
		}),
		{
			Name: "is-leap-year",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					y := extractTime(args[0]).Year()
					leap := y%4 == 0 && (y%100 != 0 || y%400 == 0)
					return []core.Value{core.NewBoolean(leap)}, nil
				}),
				Returns: []*core.Type{core.TBoolean}, BarrierPos: -1,
			}},
		},
		// to-unix / to-unix-ms (Instant -> Integer)
		{
			Name: "to-unix",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TInstant},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return []core.Value{core.NewInteger(extractTime(args[0]).Unix())}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "to-unix-ms",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TInstant},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return []core.Value{core.NewInteger(extractTime(args[0]).UnixMilli())}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		// --- Comparison (Date Date -> Boolean) ---
		{
			Name: "is-before",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TDate, content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return []core.Value{core.NewBoolean(extractTime(args[1]).Before(extractTime(args[0])))}, nil
				}),
				Returns: []*core.Type{core.TBoolean}, BarrierPos: -1,
			}},
		},
		{
			Name: "is-after",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TDate, content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return []core.Value{core.NewBoolean(extractTime(args[1]).After(extractTime(args[0])))}, nil
				}),
				Returns: []*core.Type{core.TBoolean}, BarrierPos: -1,
			}},
		},
		{
			Name: "is-equal",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TDate, content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return []core.Value{core.NewBoolean(extractTime(args[0]).Equal(extractTime(args[1])))}, nil
				}),
				Returns: []*core.Type{core.TBoolean}, BarrierPos: -1,
			}},
		},
		// --- Formatting ---
		{
			Name: "to-string",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return []core.Value{core.NewString(extractTime(args[0]).Format("2006-01-02"))}, nil
				}),
				Returns: []*core.Type{core.TString}, BarrierPos: -1,
			}},
		},
		{
			Name: "format",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString, content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					layout, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewString(extractTime(args[1]).Format(layout))}, nil
				}),
				Returns: []*core.Type{core.TString}, BarrierPos: -1,
			}},
		},
		{
			Name: "to-iso",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return []core.Value{core.NewString(extractTime(args[0]).Format("2006-01-02"))}, nil
				}),
				Returns: []*core.Type{core.TString}, BarrierPos: -1,
			}},
		},
		// --- Legacy arithmetic ---
		addDateNative("add-days", func(n int) (int, int, int) { return 0, 0, n }),
		addDateNative("add-months", func(n int) (int, int, int) { return 0, n, 0 }),
		addDateNative("add-years", func(n int) (int, int, int) { return n, 0, 0 }),
		// --- Duration construction (Integer -> CalendarDuration) ---
		intToCalendarDurationNative(tt, "years", func(n int) (int, int, int) { return n, 0, 0 }),
		intToCalendarDurationNative(tt, "months", func(n int) (int, int, int) { return 0, n, 0 }),
		intToCalendarDurationNative(tt, "weeks", func(n int) (int, int, int) { return 0, 0, n * 7 }),
		intToCalendarDurationNative(tt, "days", func(n int) (int, int, int) { return 0, 0, n }),
		// --- Duration construction (Number -> ClockDuration) ---
		numToClockDurationNative(tt, "hours", time.Hour),
		numToClockDurationNative(tt, "minutes", time.Minute),
		numToClockDurationNative(tt, "seconds", time.Second),
		numToClockDurationNative(tt, "ms", time.Millisecond),
		numToClockDurationNative(tt, "us", time.Microsecond),
		numToClockDurationNative(tt, "ns", time.Nanosecond),
		{
			// cal-dur 1 6 15 → args[0]=15 (nearest), args[1]=6, args[2]=1 (deepest)
			Name: "cal-dur",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger, core.TInteger, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					y, err := args[2].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					m, err := args[1].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					d, err := args[0].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					return []core.Value{tt.NewCalendarDuration(int(y), int(m), int(d))}, nil
				}),
				Returns: []*core.Type{tt.CalendarDuration}, BarrierPos: -1,
			}},
		},
		// time-duration (ISO 8601 P1Y2M3D parser) removed as a feature.
		// --- Duration extraction ---
		clkDurationToFloatNative(tt, "total-hours", core.TFloat, func(d time.Duration) float64 { return d.Hours() }),
		clkDurationToFloatNative(tt, "total-minutes", core.TFloat, func(d time.Duration) float64 { return d.Minutes() }),
		clkDurationToFloatNative(tt, "total-seconds", core.TFloat, func(d time.Duration) float64 { return d.Seconds() }),
		clkDurationToFloatNative(tt, "total-ms", core.TFloat, func(d time.Duration) float64 { return float64(d.Milliseconds()) }),
		calDurationToIntNative(tt, "dur-years", func(cd core.CalDurationData) int64 { return int64(cd.Years) }),
		calDurationToIntNative(tt, "dur-months", func(cd core.CalDurationData) int64 { return int64(cd.Months) }),
		calDurationToIntNative(tt, "dur-days", func(cd core.CalDurationData) int64 { return int64(cd.Days) }),
		// dur-sign — two overloads (CalendarDuration and ClockDuration), both
		// return -1/0/1 integers. Historically two separate r.Register
		// calls; here unified into one NativeFunc with two signatures.
		{
			Name: "dur-sign",

			Signatures: []core.Signature{
				{
					Args: []*core.Type{tt.CalendarDuration},
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						cd, _ := content.AsCalendarDuration(args[0])
						total := cd.Years*365 + cd.Months*30 + cd.Days
						switch {
						case total < 0:
							return []core.Value{core.NewInteger(-1)}, nil
						case total > 0:
							return []core.Value{core.NewInteger(1)}, nil
						default:
							return []core.Value{core.NewInteger(0)}, nil
						}
					}),
					Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
				},
				{
					Args: []*core.Type{tt.ClockDuration},
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						d, _ := content.AsClockDuration(args[0])
						switch {
						case d < 0:
							return []core.Value{core.NewInteger(-1)}, nil
						case d > 0:
							return []core.Value{core.NewInteger(1)}, nil
						default:
							return []core.Value{core.NewInteger(0)}, nil
						}
					}),
					Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
				},
			},
		},
		// --- Arithmetic ---
		{
			// d1 d2 until → args[0]=d2 (nearest), args[1]=d1
			Name: "until",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TDate, content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					from := extractTime(args[1])
					to := extractTime(args[0])
					cd := dateDiffCalendarDuration(from, to)
					return []core.Value{tt.NewCalendarDuration(cd.Years, cd.Months, cd.Days)}, nil
				}),
				Returns: []*core.Type{tt.CalendarDuration}, BarrierPos: -1,
			}},
		},
		{
			// d1 d2 since → args[0]=d2 (nearest), args[1]=d1
			Name: "since",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TDate, content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					from := extractTime(args[0])
					to := extractTime(args[1])
					cd := dateDiffCalendarDuration(from, to)
					return []core.Value{tt.NewCalendarDuration(cd.Years, cd.Months, cd.Days)}, nil
				}),
				Returns: []*core.Type{tt.CalendarDuration}, BarrierPos: -1,
			}},
		},
		{
			// ins1 ins2 diff → args[0]=ins2 (nearest), args[1]=ins1
			Name: "diff",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TInstant, content.TInstant},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					t1 := extractTime(args[1])
					t2 := extractTime(args[0])
					return []core.Value{tt.NewClockDuration(t2.Sub(t1))}, nil
				}),
				Returns: []*core.Type{tt.ClockDuration}, BarrierPos: -1,
			}},
		},
		{
			Name: "elapsed",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TInstant},
				// now is the clock the host gives (ModuleWith), the one
				// TimeUtil.now reads: on a fixed clock no time passes, and an
				// Instant taken from TimeUtil.now is zero ago.
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					start := extractTime(args[0])
					return []core.Value{tt.NewClockDuration(now(r).Sub(start))}, nil
				}),
				Returns: []*core.Type{tt.ClockDuration}, BarrierPos: -1,
			}},
		},
		// --- Comparison extended ---
		{
			Name: "time-compare",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TDate, content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					t1 := extractTime(args[1])
					t2 := extractTime(args[0])
					switch {
					case t1.Before(t2):
						return []core.Value{core.NewInteger(-1)}, nil
					case t1.After(t2):
						return []core.Value{core.NewInteger(1)}, nil
					default:
						return []core.Value{core.NewInteger(0)}, nil
					}
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			// d start end is-between → args[0]=end (nearest), args[1]=start, args[2]=d (deepest)
			Name: "is-between",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TDate, content.TDate, content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					d := extractTime(args[2])
					start := extractTime(args[1])
					end := extractTime(args[0])
					return []core.Value{core.NewBoolean(!d.Before(start) && !d.After(end))}, nil
				}),
				Returns: []*core.Type{core.TBoolean}, BarrierPos: -1,
			}},
		},
		{
			Name: "earliest",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TDate, content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					t1 := extractTime(args[1])
					t2 := extractTime(args[0])
					if t1.Before(t2) {
						return []core.Value{content.NewDate(t1)}, nil
					}
					return []core.Value{content.NewDate(t2)}, nil
				}),
				// Both arms return NewDate — the comparison picks which one.
				Returns: []*core.Type{content.TDate}, BarrierPos: -1,
			}},
		},
		{
			Name: "latest",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TDate, content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					t1 := extractTime(args[1])
					t2 := extractTime(args[0])
					if t1.After(t2) {
						return []core.Value{content.NewDate(t1)}, nil
					}
					return []core.Value{content.NewDate(t2)}, nil
				}),
				// Both arms return NewDate — the comparison picks which one.
				Returns: []*core.Type{content.TDate}, BarrierPos: -1,
			}},
		},
		// --- Conversion ---
		// to-date — DateTime overload + Instant overload (UTC).
		{
			Name: "to-date",

			Signatures: []core.Signature{
				{
					Args: []*core.Type{content.TDateTime},
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						t := extractTime(args[0])
						return []core.Value{content.NewDate(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()))}, nil
					}),
					Returns: []*core.Type{content.TDate}, BarrierPos: -1,
				},
				{
					Args: []*core.Type{content.TInstant},
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						t := extractTime(args[0])
						return []core.Value{content.NewDate(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC))}, nil
					}),
					Returns: []*core.Type{content.TDate}, BarrierPos: -1,
				},
			},
		},
		// to-time-of-day — DateTime + Instant overloads (identical body).
		{
			Name: "to-time-of-day",

			Signatures: []core.Signature{
				{
					Args: []*core.Type{content.TDateTime},
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						t := extractTime(args[0])
						d := time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute +
							time.Duration(t.Second())*time.Second + time.Duration(t.Nanosecond())
						return []core.Value{tt.NewTimeOfDay(d)}, nil
					}),
					Returns: []*core.Type{tt.TimeOfDay}, BarrierPos: -1,
				},
				{
					Args: []*core.Type{content.TInstant},
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						t := extractTime(args[0])
						d := time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute +
							time.Duration(t.Second())*time.Second + time.Duration(t.Nanosecond())
						return []core.Value{tt.NewTimeOfDay(d)}, nil
					}),
					Returns: []*core.Type{tt.TimeOfDay}, BarrierPos: -1,
				},
			},
		},
		{
			Name: "to-datetime",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					t := extractTime(args[0])
					return []core.Value{content.NewDateTime(t)}, nil
				}),
				Returns: []*core.Type{content.TDateTime}, BarrierPos: -1,
			}},
		},
		{
			// dt tz to-instant → args[0]=tz (nearest), args[1]=dt
			Name: "to-instant",

			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Timezone, content.TDateTime},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					dt := extractTime(args[1])
					loc := content.AsTimezone(args[0])
					if loc == nil {
						loc = time.UTC
					}
					t := time.Date(dt.Year(), dt.Month(), dt.Day(), dt.Hour(), dt.Minute(), dt.Second(), dt.Nanosecond(), loc)
					return []core.Value{content.NewInstant(t)}, nil
				}),
				Returns: []*core.Type{content.TInstant}, BarrierPos: -1,
			}},
		},
		{
			// ins tz to-local → args[0]=tz (nearest), args[1]=ins
			Name: "to-local",

			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Timezone, content.TInstant},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					t := extractTime(args[1])
					loc := content.AsTimezone(args[0])
					if loc == nil {
						loc = time.UTC
					}
					return []core.Value{content.NewDateTime(t.In(loc))}, nil
				}),
				Returns: []*core.Type{content.TDateTime}, BarrierPos: -1,
			}},
		},
		{
			Name: "to-utc",

			Signatures: []core.Signature{{
				Args: []*core.Type{content.TInstant},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					t := extractTime(args[0])
					return []core.Value{content.NewDateTime(t.UTC())}, nil
				}),
				Returns: []*core.Type{content.TDateTime}, BarrierPos: -1,
			}},
		},
		// --- Rounding ---
		{
			Name: "start-of",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString, content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					unit, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					t := extractTime(args[1])
					var result time.Time
					switch unit {
					case "year":
						result = time.Date(t.Year(), 1, 1, 0, 0, 0, 0, t.Location())
					case "quarter":
						q := (int(t.Month()) + 2) / 3
						m := time.Month((q-1)*3 + 1)
						result = time.Date(t.Year(), m, 1, 0, 0, 0, 0, t.Location())
					case "month":
						result = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
					case "week":
						wd := t.Weekday()
						if wd == time.Sunday {
							wd = 7
						}
						result = t.AddDate(0, 0, -int(wd-time.Monday))
						result = time.Date(result.Year(), result.Month(), result.Day(), 0, 0, 0, 0, t.Location())
					case "day":
						result = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
					default:
						return nil, fmt.Errorf("start-of: unknown unit %q", unit)
					}
					return []core.Value{content.NewDate(result)}, nil
				}),
				// Every unit arm builds a Date; an unknown unit raises instead.
				Returns: []*core.Type{content.TDate}, BarrierPos: -1,
			}},
		},
		{
			Name: "end-of",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString, content.TDate},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					unit, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					t := extractTime(args[1])
					var result time.Time
					switch unit {
					case "year":
						result = time.Date(t.Year(), 12, 31, 0, 0, 0, 0, t.Location())
					case "quarter":
						q := (int(t.Month()) + 2) / 3
						endMonth := time.Month(q * 3)
						last := time.Date(t.Year(), endMonth+1, 0, 0, 0, 0, 0, t.Location())
						result = last
					case "month":
						result = time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, t.Location())
					case "week":
						wd := t.Weekday()
						if wd == time.Sunday {
							wd = 7
						}
						daysToSunday := 7 - int(wd)
						result = t.AddDate(0, 0, daysToSunday)
						result = time.Date(result.Year(), result.Month(), result.Day(), 0, 0, 0, 0, t.Location())
					case "day":
						result = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
					default:
						return nil, fmt.Errorf("end-of: unknown unit %q", unit)
					}
					return []core.Value{content.NewDate(result)}, nil
				}),
				// Every unit arm builds a Date; an unknown unit raises instead.
				Returns: []*core.Type{content.TDate}, BarrierPos: -1,
			}},
		},
		// --- Timezone ---
		{
			Name: "tz-utc",

			Signatures: []core.Signature{{
				Args: []*core.Type{},
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return []core.Value{tt.NewTimezone(time.UTC)}, nil
				}),
				Returns: []*core.Type{tt.Timezone}, BarrierPos: 0,
			}},
		},
		{
			Name: "tz-local",

			Signatures: []core.Signature{{
				Args: []*core.Type{},
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return []core.Value{tt.NewTimezone(time.Local)}, nil
				}),
				Returns: []*core.Type{tt.Timezone}, BarrierPos: 0,
			}},
		},
		{
			Name: "tz-name",

			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Timezone},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					loc := content.AsTimezone(args[0])
					if loc == nil {
						return []core.Value{core.NewString("UTC")}, nil
					}
					return []core.Value{core.NewString(loc.String())}, nil
				}),
				Returns: []*core.Type{core.TString}, BarrierPos: -1,
			}},
		},
		{
			// ins tz tz-offset → args[0]=tz (nearest), args[1]=ins
			Name: "tz-offset",

			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Timezone, content.TInstant},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					t := extractTime(args[1])
					loc := content.AsTimezone(args[0])
					if loc == nil {
						loc = time.UTC
					}
					_, offset := t.In(loc).Zone()
					h := offset / 3600
					m := (offset % 3600) / 60
					if m < 0 {
						m = -m
					}
					sign := "+"
					if h < 0 {
						sign = "-"
						h = -h
					}
					return []core.Value{core.NewString(fmt.Sprintf("%s%02d:%02d", sign, h, m))}, nil
				}),
				Returns: []*core.Type{core.TString}, BarrierPos: -1,
			}},
		},
		{
			// ins tz is-dst → args[0]=tz (nearest), args[1]=ins
			Name: "is-dst",

			Signatures: []core.Signature{{
				Args: []*core.Type{tt.Timezone, content.TInstant},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					t := extractTime(args[1])
					loc := content.AsTimezone(args[0])
					if loc == nil {
						loc = time.UTC
					}
					name, _ := t.In(loc).Zone()
					// Heuristic: standard zone names don't end in "DT" or "ST",
					// but DST zones typically contain "DT" (e.g. EDT, CDT, PDT).
					// A more robust check: compare January offset vs current offset.
					jan := time.Date(t.Year(), 1, 1, 0, 0, 0, 0, loc)
					jul := time.Date(t.Year(), 7, 1, 0, 0, 0, 0, loc)
					_, janOff := jan.Zone()
					_, julOff := jul.Zone()
					_, curOff := t.In(loc).Zone()
					_ = name
					// If offsets differ between Jan and Jul, the larger offset is DST.
					if janOff == julOff {
						return []core.Value{core.NewBoolean(false)}, nil
					}
					stdOff := janOff
					if julOff < janOff {
						stdOff = julOff // Southern hemisphere
					}
					return []core.Value{core.NewBoolean(curOff != stdOff)}, nil
				}),
				Returns: []*core.Type{core.TBoolean}, BarrierPos: -1,
			}},
		},
		// --- Parsing ---
		// parse-date, parse-datetime, auto-date removed as a feature.
		// Date construction is via numeric helpers / current-time
		// sources (today, now-local, unix, unix-ms, unix-ns), not
		// string parsing.
	}

	return out
}
