package test

import (
	"time"

	core "github.com/boru-lang/boru/core/go"
	lang "github.com/boru-lang/boru/lang/go"
	"github.com/boru-lang/boru/lang/go/native"
	iomod "github.com/boru-lang/boru/praxis/go/modules/io"
	netmod "github.com/boru-lang/boru/praxis/go/modules/net"
	"github.com/boru-lang/boru/praxis/go/modules/timeutil"
	sdk "github.com/boru-lang/boru/praxis/sdk/go"
	"github.com/boru-lang/boru/pure/format/go/normalize"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// seedBoru installs the words that moved out of core into loadable modules
// under their bare names on a lang.Boru test instance, so behaviour/typecheck
// tests can keep using `upper`, `now`, `band`, … without an explicit import.
// Production requires `import "boru:<mod>"` (proved by the module-*.tsv specs).
func seedBoru(a *lang.Boru) {
	moved := [][]native.NativeFunc{
		iomod.Natives(core.NewDynamicTypeTable()),
		netmod.FetchNatives(netmod.MintFetchTypes(a.NativeRegistry())),
		sdk.APINatives(),
		puremods.BitwiseModuleNatives(),
		pure.TPartialNatives(),
		timeutil.AsyncNatives(native.MintTemporalModuleTypes(a.NativeRegistry()), runClock),
		puremods.LogicModuleNatives(),
		puremods.StringModuleNatives(normalize.Unicode),
	}
	for _, slice := range moved {
		for _, n := range slice {
			a.RegisterNativeFunc(n)
		}
	}
}

// runClock is the time it is on r's clock (native.EffectiveClock), the one
// the language's boru:time-util reads: the clock the harnesses give the
// bare temporal words.
func runClock(r *native.Registry) time.Time { return native.EffectiveClock(r).Now() }
