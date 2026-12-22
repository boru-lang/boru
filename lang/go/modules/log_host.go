package modules

import (
	logmod "github.com/boru-lang/boru/praxis/go/modules/log"
	pure "github.com/boru-lang/boru/pure/go"
)

// logModule is boru:log as the language offers it (praxis's,
// praxis/go/modules/log): its records, a span's start and end, span
// events and measurements are stamped from the run's clock (runClock),
// the wall clock unless the host installs another, so a host that fixes
// the clock — the spec runner does — fixes every timestamp the module
// records.
func logModule() pure.NativeModule {
	return logmod.ModuleWith(runClock)
}
