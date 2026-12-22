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

// BuildSeededRandRegistry returns a fresh registry of the whole language
// whose word table also holds boru:rand's words, bound to a generator of
// their own seeded with seed, under the names its methods dispatch to
// (rand-int, rand-bool, …; randmod.Natives). boru:test's shrinker replays
// a generator body's stack form on it: the form calls the rand words by
// those names, which a registry without them could not dispatch, and the
// language's other words (arithmetic, comparison, the stack words), which
// a gen body may mix with them.
func BuildSeededRandRegistry(seed int64) (*native.Registry, error) {
	r, err := newDefaultRegistry()
	if err != nil {
		return nil, err
	}
	for _, n := range randmod.Natives(seed) {
		r.RegisterNativeFunc(n)
	}
	return r, nil
}
