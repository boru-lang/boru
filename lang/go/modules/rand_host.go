package modules

import (
	"github.com/boru-lang/boru/lang/go/native"
	randmod "github.com/boru-lang/boru/praxis/go/modules/rand"
	pure "github.com/boru-lang/boru/pure/go"
)

// randModule is boru:rand as the language offers it (praxis's,
// praxis/go/modules/rand): each import's generator is seeded from the
// run's clock (native.EffectiveClock), the wall clock unless the host
// installs another, so a host that fixes the clock — the spec runner
// does — fixes the values an unseeded program draws.
func randModule() pure.NativeModule {
	return randmod.ModuleWith(func(parent *native.Registry) int64 {
		return native.EffectiveClock(parent).Now().UnixNano()
	})
}
