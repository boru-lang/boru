package native

import (
	"strings"
	"time"

	iomod "github.com/boru-lang/boru/praxis/go/modules/io"
	netmod "github.com/boru-lang/boru/praxis/go/modules/net"
	"github.com/boru-lang/boru/praxis/go/modules/timeutil"
	sdk "github.com/boru-lang/boru/praxis/sdk/go"
	"github.com/boru-lang/boru/pure/format/go/normalize"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// registerIOWords installs the words that were moved OUT of core into loadable
// modules (boru:io, boru:net, boru:bin bitwise, boru:type-util's
// tpartial, …) under their bare names into a test registry. The handlers are
// unchanged by the move; this helper lets the native-package behaviour tests
// keep exercising them without an explicit import. Production code must
// `import "boru:<mod>"` and use the namespace (IO.read, BinUtil.band,
// …) — proved by the module-*.tsv specs.
//
// Idempotent: a no-op if the words are already present, so it is safe to call
// from the shared runners (runBoru, …) on a registry that some test seeded.
func registerIOWords(r *Registry) {
	if r == nil || r.Lookup("read") != nil {
		return
	}
	moved := [][]NativeFunc{
		iomod.Natives(r.Types),
		netmod.FetchNatives(netmod.MintFetchTypes(r)),
		sdk.APINatives(),
		puremods.BitwiseModuleNatives(),
		pure.TPartialNatives(),
		timeutil.AsyncNatives(MintTemporalModuleTypes(r), func(r *Registry) time.Time { return EffectiveClock(r).Now() }),
		puremods.LogicModuleNatives(),
		puremods.StringModuleNatives(normalize.Unicode),
	}
	for _, slice := range moved {
		for _, n := range slice {
			r.RegisterNativeFunc(n)
		}
	}
	// list / remove are exported as word extensions, not namespaced natives:
	// transplant boru:io's Pathon overloads onto the language's list /
	// remove words, as an import of the module does, so the bare-word
	// behaviour tests can call `list`/`remove` on a Pathon.
	desc, err := iomod.Module().Build(r)
	if err != nil {
		panic(err)
	}
	for _, exportMap := range desc.Exports {
		for _, key := range exportMap.Keys() {
			v, _ := exportMap.Get(key)
			if ext, ok := IsWordExtension(v); ok {
				if err := TransplantExtension(r, ext, "boru:io", "boru:io"); err != nil {
					panic(err)
				}
			}
		}
	}
}

// pathV builds a Pathon from a slash-separated string, matching the
// engine's `make Pathon "s"` parse (segments split on "/", absolute iff it
// begins with "/"). The io words are Pathon-only, so tests pass every file
// target through this rather than a bare string.
func pathV(s string) Value {
	abs := strings.HasPrefix(s, "/")
	var parts []string
	for _, p := range strings.Split(s, "/") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return NewPathon(parts, abs)
}
