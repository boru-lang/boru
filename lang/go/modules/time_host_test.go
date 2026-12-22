package modules

import (
	"testing"
	"time"

	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// boru:time-util is praxis's (praxis/go/modules/timeutil); the language
// offers it with its words reading the run's clock (timeModule). On a
// fixed clock TimeUtil.now answers its instant, and elapsed runs to it:
// an Instant taken from TimeUtil.now is zero ago and one an hour before
// it an hour, where the wall clock would answer the years between it and
// the fixed instant.
func TestTimeModuleReadsTheRunClock(t *testing.T) {
	at := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	r, err := native.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	native.SetHostClock(r, capabilities.FixedClock{T: at})
	if err := InstallTimeExports(r); err != nil {
		t.Fatal(err)
	}
	call := func(word string, args ...native.Value) native.Value {
		t.Helper()
		input := append(args, native.NewWord("TimeUtil"), native.NewWord("dot"), native.NewWord(word))
		res := runBoru(t, r, input)
		return res[len(res)-1]
	}
	now := call("now")
	if got := native.AsInstant(now); !got.Equal(at) {
		t.Fatalf("TimeUtil.now = %v, want the run's clock's %v", got, at)
	}
	for _, c := range []struct {
		from native.Value
		want time.Duration
	}{
		{now, 0},
		{native.NewInstant(at.Add(-time.Hour)), time.Hour},
		{native.NewInstant(at.Add(time.Minute)), -time.Minute},
	} {
		d := call("elapsed", c.from)
		got, ok := d.Data().(native.DurationPayload)
		if !ok || got.D != c.want {
			t.Errorf("TimeUtil.elapsed %v = %v, want %v", c.from, d, c.want)
		}
	}
}
