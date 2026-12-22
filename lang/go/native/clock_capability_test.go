package native

import (
	"testing"
	"time"

	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// TestEffectiveClockFixed: an installed FixedClock is honored, so `now`
// becomes deterministic.
func TestEffectiveClockFixed(t *testing.T) {
	r, err := DefaultRegistry()
	registerIOWords(r)
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	registerIOWords(r) // `now` moved to boru:time-util; seed it bare for this clock test
	fixed := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	SetHostClock(r, capabilities.FixedClock{T: fixed})
	if got := EffectiveClock(r).Now(); !got.Equal(fixed) {
		t.Errorf("EffectiveClock.Now() = %v, want %v", got, fixed)
	}
	res, err := NewTop(r).Run(mustParseClock(t, "now"))
	if err != nil {
		t.Fatalf("run now: %v", err)
	}
	if got := res[len(res)-1].String(); got != "2021-01-01T00:00:00Z" {
		t.Errorf("now under FixedClock = %q, want 2021-01-01T00:00:00Z", got)
	}
}

func mustParseClock(t *testing.T, src string) []Value {
	t.Helper()
	v, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return v
}
