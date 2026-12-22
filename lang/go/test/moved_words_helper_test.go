package test

import (
	"time"

	lang "github.com/boru-lang/boru/lang/go"
	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/praxis/go/modules/timeutil"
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
		native.IOModuleNativeFuncs(native.IOModuleTypes{StreamKind: native.NewStreamKind(), FileType: native.NewFileType(), Watcher: native.NewWatcherType(), File: native.NewFileHandleType(), Lock: native.NewLockType(), Mmap: native.NewMmapType()}),
		native.NetModuleNatives(native.MintFetchTypes(a.NativeRegistry())),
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
