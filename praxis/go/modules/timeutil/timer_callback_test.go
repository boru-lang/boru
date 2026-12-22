package timeutil

import (
	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"

	"strings"
	"testing"
	"time"
)

// Seam-7 coverage for the timer handlers in async.go
// (design/TEST-SEAMS.10.md). All times are fixed literals — no real
// clock is read.

var seam7FixedTime = time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)

func TestSeam7TemporalAccessorFallbacks(t *testing.T) {
	// Valid payloads round-trip.
	if got := content.AsDate(content.NewDate(seam7FixedTime)); !got.Equal(seam7FixedTime) {
		t.Fatalf("AsDate valid: %v", got)
	}
	if got := content.AsDateTime(content.NewDateTime(seam7FixedTime)); !got.Equal(seam7FixedTime) {
		t.Fatalf("AsDateTime valid: %v", got)
	}
	if got := content.AsInstant(content.NewInstant(seam7FixedTime)); !got.Equal(seam7FixedTime.UTC()) {
		t.Fatalf("AsInstant valid: %v", got)
	}
	tod := core.NewValueRaw(content.TTime, core.DurationPayload{D: 90 * time.Minute})
	if got := content.AsTimeOfDay(tod); got != 90*time.Minute {
		t.Fatalf("AsTimeOfDay valid: %v", got)
	}

	// Wrong payloads fall back to the zero value.
	notTemporal := core.NewInteger(1)
	if !content.AsDate(notTemporal).IsZero() {
		t.Fatal("AsDate fallback must be zero")
	}
	if !content.AsDateTime(notTemporal).IsZero() {
		t.Fatal("AsDateTime fallback must be zero")
	}
	if !content.AsInstant(notTemporal).IsZero() {
		t.Fatal("AsInstant fallback must be zero")
	}
	if content.AsTimeOfDay(notTemporal) != 0 {
		t.Fatal("AsTimeOfDay fallback must be 0")
	}

	// CalendarDuration / ClockDuration / Timezone accessors.
	cd := core.NewValueRaw(content.TTime, core.CalDurationData{Years: 1, Months: 2, Days: 3})
	if d, ok := content.AsCalendarDuration(cd); !ok || d.Years != 1 {
		t.Fatalf("AsCalendarDuration valid: %v / %v", d, ok)
	}
	if _, ok := content.AsCalendarDuration(notTemporal); ok {
		t.Fatal("AsCalendarDuration fallback must be false")
	}
	clk := core.NewValueRaw(content.TTime, core.DurationPayload{D: 5 * time.Second})
	if d, ok := content.AsClockDuration(clk); !ok || d != 5*time.Second {
		t.Fatalf("AsClockDuration valid: %v / %v", d, ok)
	}
	if _, ok := content.AsClockDuration(notTemporal); ok {
		t.Fatal("AsClockDuration fallback must be false")
	}
	tz := core.NewValueRaw(content.TTime, core.TimezonePayload{Loc: time.UTC})
	if content.AsTimezone(tz) == nil {
		t.Fatal("AsTimezone valid must be non-nil")
	}
	if content.AsTimezone(notTemporal) != nil {
		t.Fatal("AsTimezone fallback must be nil")
	}
}

func TestSeam7TemporalFormatBehaviors(t *testing.T) {
	bad := core.NewInteger(1)

	// Each Format renders a valid payload and falls back to "T(nil)".
	if got := (content.DateFormatBehavior{}).Format(content.NewDate(seam7FixedTime)); got != "2020-01-02" {
		t.Fatalf("date format: %q", got)
	}
	if got := (content.DateFormatBehavior{}).Format(bad); got != "Date(nil)" {
		t.Fatalf("date nil: %q", got)
	}
	if got := (content.DateTimeFormatBehavior{}).Format(content.NewDateTime(seam7FixedTime)); !strings.HasPrefix(got, "2020-01-02T") {
		t.Fatalf("datetime format: %q", got)
	}
	if got := (content.DateTimeFormatBehavior{}).Format(bad); got != "DateTime(nil)" {
		t.Fatalf("datetime nil: %q", got)
	}
	if got := (content.InstantFormatBehavior{}).Format(content.NewInstant(seam7FixedTime)); !strings.HasPrefix(got, "2020-01-02T") {
		t.Fatalf("instant format: %q", got)
	}
	if got := (content.InstantFormatBehavior{}).Format(bad); got != "Instant(nil)" {
		t.Fatalf("instant nil: %q", got)
	}

	// TimeOfDay: whole seconds, with-nanoseconds, and the two nil arms.
	todWhole := core.NewValueRaw(content.TTime, core.DurationPayload{D: 3*time.Hour + 30*time.Minute})
	if got := (content.TimeOfDayFormatBehavior{}).Format(todWhole); got != "03:30:00" {
		t.Fatalf("tod whole: %q", got)
	}
	todNS := core.NewValueRaw(content.TTime, core.DurationPayload{D: time.Hour + 500*time.Nanosecond})
	if got := (content.TimeOfDayFormatBehavior{}).Format(todNS); !strings.Contains(got, ".") {
		t.Fatalf("tod ns: %q", got)
	}
	if got := (content.TimeOfDayFormatBehavior{}).Format(bad); got != "TimeOfDay(nil)" {
		t.Fatalf("tod nil (non-duration payload): %q", got)
	}
	todBadInner := core.NewValueRaw(content.TTime, core.DurationPayload{D: "not-a-duration"})
	if got := (content.TimeOfDayFormatBehavior{}).Format(todBadInner); got != "TimeOfDay(nil)" {
		t.Fatalf("tod nil (bad inner): %q", got)
	}

	// CalendarDuration / ClockDuration / Timezone formats + nil arms.
	cd := core.NewValueRaw(content.TTime, core.CalDurationData{Years: 1, Months: 2, Days: 3})
	if got := (content.CalDurationFormatBehavior{}).Format(cd); got != "P1Y2M3D" {
		t.Fatalf("cal format: %q", got)
	}
	if got := (content.CalDurationFormatBehavior{}).Format(bad); got != "CalendarDuration(nil)" {
		t.Fatalf("cal nil: %q", got)
	}
	clk := core.NewValueRaw(content.TTime, core.DurationPayload{D: 90 * time.Second})
	if got := (content.ClkDurationFormatBehavior{}).Format(clk); got == "" {
		t.Fatalf("clk format empty")
	}
	if got := (content.ClkDurationFormatBehavior{}).Format(bad); got != "ClockDuration(nil)" {
		t.Fatalf("clk nil: %q", got)
	}
	tz := core.NewValueRaw(content.TTime, core.TimezonePayload{Loc: time.UTC})
	if got := (content.TimezoneFormatBehavior{}).Format(tz); got != "UTC" {
		t.Fatalf("tz format: %q", got)
	}
	if got := (content.TimezoneFormatBehavior{}).Format(bad); got != "Timezone(nil)" {
		t.Fatalf("tz nil: %q", got)
	}
}

func TestSeam7TemporalBehaviorMethods(t *testing.T) {
	a := content.NewDate(seam7FixedTime)
	b := content.NewDate(seam7FixedTime.Add(24 * time.Hour))

	// Match / Equal delegate to the default behavior.
	if !(content.DateTimeFormatBehavior{}).Match(content.NewDateTime(seam7FixedTime), content.TDateTime) {
		t.Fatal("datetime Match")
	}
	if !(content.DateTimeFormatBehavior{}).Equal(a, a) {
		t.Fatal("datetime Equal identical")
	}
	if !(content.InstantFormatBehavior{}).Match(content.NewInstant(seam7FixedTime), content.TInstant) {
		t.Fatal("instant Match")
	}
	if (content.InstantFormatBehavior{}).Equal(a, b) {
		t.Fatal("instant Equal distinct must be false")
	}
	if !(content.TimeOfDayFormatBehavior{}).Match(a, content.TTime) {
		t.Fatal("tod Match")
	}

	// Per-leaf Comparers order chronologically.
	if c, _ := (content.DateFormatBehavior{}).Compare(a, b); c != -1 {
		t.Fatalf("date compare a<b: %d", c)
	}
	if c, _ := (content.DateTimeFormatBehavior{}).Compare(b, a); c != 1 {
		t.Fatalf("datetime compare b>a: %d", c)
	}
	if c, _ := (content.InstantFormatBehavior{}).Compare(a, a); c != 0 {
		t.Fatalf("instant compare equal: %d", c)
	}
	tod1 := core.NewValueRaw(content.TTime, core.DurationPayload{D: time.Hour})
	if c, _ := (content.TimeOfDayFormatBehavior{}).Compare(tod1, tod1); c != 0 {
		t.Fatalf("tod compare equal: %d", c)
	}
	if c, _ := (content.ClkDurationFormatBehavior{}).Compare(tod1, tod1); c != 0 {
		t.Fatalf("clk compare equal: %d", c)
	}

	// timeCompareBehavior: chronological across leaves + ErrNoComparer.
	tc := content.TimeCompareBehavior{}
	if !tc.Match(a, content.TTime) {
		t.Fatal("timeCompare Match")
	}
	if !tc.Equal(a, a) {
		t.Fatal("timeCompare Equal")
	}
	if tc.Format(a) == "" {
		t.Fatal("timeCompare Format empty")
	}
	if c, err := tc.Compare(b, a); err != nil || c != 1 {
		t.Fatalf("timeCompare after: %d / %v", c, err)
	}
	if c, err := tc.Compare(a, b); err != nil || c != -1 {
		t.Fatalf("timeCompare before: %d / %v", c, err)
	}
	if _, err := tc.Compare(core.NewInteger(1), a); err == nil {
		t.Fatal("timeCompare non-time must decline with ErrNoComparer")
	}

	// durationFromValue fallbacks (non-payload and bad inner type).
	if content.DurationFromValue(core.NewInteger(1)) != 0 {
		t.Fatal("durationFromValue non-payload must be 0")
	}
	if content.DurationFromValue(core.NewValueRaw(content.TTime, core.DurationPayload{D: "x"})) != 0 {
		t.Fatal("durationFromValue bad inner must be 0")
	}
}

func TestSeam7RegisterTemporalTypeDuplicate(t *testing.T) {
	saved := basic.SwapTypeInitErrs(nil)
	t.Cleanup(func() { basic.SwapTypeInitErrs(saved) })
	// Re-registering an existing FixedID records an init error rather than
	// panicking (ADR-005).
	content.RegisterTemporalType("Scalar/Time", 1000, content.TimeCompareBehavior{})
	if err := basic.TypeInitError(); err == nil ||
		!strings.Contains(err.Error(), "register Scalar/Time") {
		t.Fatalf("expected recorded init error, got %v", err)
	}
}

func TestSeam7runTimerCallback(t *testing.T) {
	r := wordsRegistry(t)

	// List callback, concrete: runs the elements (side effects discarded).
	runTimerCallback(r, core.NewList([]core.Value{core.NewInteger(1), core.NewWord("dup")}), true)

	// List callback, non-concrete: early return, no panic.
	runTimerCallback(r, core.NewTypeLiteral(core.TList), true)

	// Atom callback: resolves to a word name.
	runTimerCallback(r, core.NewAtom("dup"), false)

	// String callback: also yields a word name (the else branch).
	runTimerCallback(r, core.NewString("dup"), false)
}
