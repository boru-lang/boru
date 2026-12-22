package timeutil

import (
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"

	"testing"
	"time"
)

// Seam-9 coverage (W9_nativeC) for arith.go: the date and clock arithmetic
// handlers.

func w9ClockDur(d time.Duration) core.Value {
	return core.NewValueRaw(content.TTime, core.DurationPayload{D: d})
}

func TestW9DateTimeClockArith(t *testing.T) {
	base := time.Unix(0, 0).UTC()
	dur := w9ClockDur(90 * time.Second)

	// DateTime - ClockDuration: the neg branch negates the duration
	// (369.10,371.4).
	sub := dateTimeClkArith(true)
	out, err := sub([]core.Value{content.NewDateTime(base), dur}, nil, nil, nil)
	if err != nil || len(out) != 1 {
		t.Fatalf("dateTimeClkArith(neg): %v / %v", out, err)
	}
	got := content.AsDateTime(out[0])
	if !got.Equal(base.Add(-90 * time.Second)) {
		t.Fatalf("DateTime - 90s = %v, want %v", got, base.Add(-90*time.Second))
	}
}

func TestW9AddDateClock(t *testing.T) {
	base := time.Unix(0, 0).UTC()
	dur := w9ClockDur(3600 * time.Second)

	// Date + ClockDuration → DateTime (390.99,394.2).
	out, err := addDateClkHandler([]core.Value{content.NewDate(base), dur}, nil, nil, nil)
	if err != nil || len(out) != 1 {
		t.Fatalf("addDateClkHandler: %v / %v", out, err)
	}
	if !content.AsDateTime(out[0]).Equal(base.Add(3600 * time.Second)) {
		t.Fatalf("Date + 1h = %v", content.AsDateTime(out[0]))
	}
}
