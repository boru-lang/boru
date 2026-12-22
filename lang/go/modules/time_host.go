package modules

import (
	"time"

	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/praxis/go/modules/timeutil"
	pure "github.com/boru-lang/boru/pure/go"
)

// timeModule is boru:time-util as the language offers it (praxis's,
// praxis/go/modules/timeutil): its words that read the time it is —
// TimeUtil.now, now-local, today, today-utc and elapsed — read the run's
// clock (native.EffectiveClock), the wall clock unless the host installs
// another, so a host that fixes the clock — the spec runner does — fixes
// what they answer.
func timeModule() pure.NativeModule {
	return timeutil.ModuleWith(runClock)
}

// runClock is the time it is on r's clock (native.EffectiveClock): the
// clock boru:time-util's words read, the one boru:log stamps its records
// from (logModule), and the one the language's harnesses give the bare
// temporal words (timeutil.AsyncNatives).
func runClock(r *native.Registry) time.Time {
	return native.EffectiveClock(r).Now()
}
