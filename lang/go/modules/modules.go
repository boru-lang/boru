// Package modules offers the language's native boru modules, those
// imported by names of the form "boru:<name>". Every one is built by a
// layer below lang — pure, the format and query families, praxis, the
// SQLite store or the SDK — and lang builds none of its own: this
// package lists the ones the language offers (All), resolves a name to
// one behind the run's policy (Resolve, InstallResolver) and gives the
// modules that need it what the language supplies (its *_host.go files,
// and the aontu kind of parselang_aontu.go).
//
// A native module produces a ModuleDesc with exports, just like a
// file-based module. The exported words are accessed via dot notation:
//
//	import "boru:math-util"
//	0.5 MathUtil.sin          # access sin via the math export
//	3 MathUtil.min 7          # min of 3 and 7
package modules

import (
	"slices"
	"strings"
	"sync"

	"github.com/boru-lang/boru/lang/go/native"
	praxis "github.com/boru-lang/boru/praxis/go"
	climod "github.com/boru-lang/boru/praxis/go/modules/cli"
	iomod "github.com/boru-lang/boru/praxis/go/modules/io"
	replmod "github.com/boru-lang/boru/praxis/go/modules/repl"
	siftmod "github.com/boru-lang/boru/praxis/go/modules/sift"
	testmod "github.com/boru-lang/boru/praxis/go/modules/test"
	tuimod "github.com/boru-lang/boru/praxis/go/modules/tui"
	vaultmod "github.com/boru-lang/boru/praxis/go/modules/vault"
	vaulttuimod "github.com/boru-lang/boru/praxis/go/modules/vaulttui"
	modelmod "github.com/boru-lang/boru/praxis/sdk/go/model"
	sqlquery "github.com/boru-lang/boru/praxis/sqlite/go/query"
	"github.com/boru-lang/boru/pure/format/go/grammar"
	fmtmods "github.com/boru-lang/boru/pure/format/go/modules"
	"github.com/boru-lang/boru/pure/format/go/normalize"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
	querymods "github.com/boru-lang/boru/pure/query/go/modules"
)

// All returns the native modules the language offers, each once, in
// name order — the list lang.New's resolver is built from (Resolve). A
// host that offers a list of its own builds its resolver the same way:
//
//	r.Modules.Resolver = praxis.PolicyResolver(pure.NativeResolver(mods...))
//
// The list is pure's modules (pure/go/modules); the format family's
// (pure/format/go/modules, and boru:parse from pure/format/go/grammar);
// the query family's (pure/query/go/modules); praxis's
// (praxis/go/modules/…), five of them written in boru — boru:cli,
// boru:sift, boru:vault-tui, boru:test and boru:repl, whose bodies run
// on the language (bodyHost); the SQLite store's boru:query
// (praxis/sqlite/go/query) and the SDK's boru:model
// (praxis/sdk/go/model). Several take what the language gives them: its
// boru:string-util normalises Unicode with x/text's normaliser
// (normalize.Unicode), which pure does not link; its boru:minilang reads
// Micron literals and answers jq's clock and time-zone functions
// (miniLangHost); its boru:parselang parses aontu too, after the tabnas
// kinds (aontuKind); its boru:rand seeds each import's generator from
// the run's clock (randModule), its boru:time-util reads the time from
// that clock (timeModule) and its boru:log stamps its records from it
// (logModule); its boru:net has the SDK's API words after fetch
// (netModule); its boru:vm runs each sandbox on the language under the
// sandbox's policy (vmModule); its boru:scry lists the language's
// modules (scryModule), and its boru:debug lists them too and compiles
// Debug.disasm's body on the language (debugModule).
//
// Each call builds the list afresh; building a module only describes
// it, and an import builds what it exports (pure.NativeModule).
func All() []pure.NativeModule {
	h := bodyHost()
	mods := []pure.NativeModule{
		puremods.ArrayUtil(), puremods.BinUtil(), puremods.Fmt(), puremods.FnUtil(),
		puremods.LogicUtil(), puremods.MathUtil(), puremods.MatrixUtil(), puremods.Report(),
		scryModule(), puremods.StringUtilWith(normalize.Unicode), puremods.TypeUtil(),
		fmtmods.EmitLang(), fmtmods.ParseLangWith(aontuKind()), grammar.Parse(),
		querymods.MiniLangWith(miniLangHost()),
		randModule(), timeModule(), logModule(), iomod.Module(), netModule(),
		tuimod.Module(), vaultmod.Module(), vmModule(), debugModule(),
		climod.Module(h), siftmod.Module(h), vaulttuimod.Module(h), testmod.Module(h), replmod.Module(h),
		sqlquery.Module(), modelmod.Module(),
	}
	slices.SortFunc(mods, func(a, b pure.NativeModule) int { return strings.Compare(a.Name, b.Name) })
	return mods
}

// offered is the language's modules as an import reaches them, built
// from All the first time Resolve or Names asks (offer): the resolver,
// behind the run's policy, and the names, in order. Building on first
// use spares a process that imports no module the building, and leaves
// the modules that reach the language's modules — boru:vm's sandboxes
// resolve through Resolve, boru:scry and boru:debug list Names — free
// to name them where they are built: neither variable has an
// initialiser for theirs to depend on. Nothing All builds may call
// Resolve or Names while it builds (offerOnce would wait on itself);
// they call them only as a program runs.
var (
	offerOnce sync.Once
	offered   struct {
		resolve func(name string, parent *native.Registry) (native.ModuleDesc, error)
		names   []string
	}
)

// offer builds offered once.
func offer() {
	offerOnce.Do(func() {
		mods := All()
		offered.resolve = praxis.PolicyResolver(pure.NativeResolver(mods...))
		offered.names = make([]string, len(mods))
		for i, m := range mods {
			offered.names[i] = m.Name
		}
	})
}

// Resolve resolves a native module name for parent, the importing
// registry, and returns its descriptor — the resolver an engine is given
// as its modules (lang.Modules, which lang.New hands its own) and
// InstallResolver sets. The module is one of the language's (All), and the
// policy installed on parent, if any, must let a program import it
// (praxis.PolicyResolver): the modules scope must allow the "import" op
// with the module's id and the kind "native", and neither the scope nor
// the module's own subscope may be uninstalled. A refusal carries its
// policy code; a name the language offers no module for is refused
// uncoded (pure.UnknownNativeModule), and the import gives it its code.
func Resolve(name string, parent *native.Registry) (native.ModuleDesc, error) {
	offer()
	return offered.resolve(name, parent)
}

// InstallResolver wires the native-module resolver onto reg, a registry
// built without it: a default registry (native.DefaultRegistry), which
// offers no module until a caller says which. lang.New has no need of it —
// its engine is given the same resolver (lang.Modules) — and the callers
// that build a default registry themselves do: the REPL, describe, the
// spec generator, and any test harness that wants to mirror production
// module resolution. Centralising the wiring here keeps a test
// registry from silently diverging from production, the gap that hid the
// dropped sub-import Resolver: a file imported via "./lib.boru" could not
// itself import a native module because RunModuleBody never propagated the
// Resolver, and the test harnesses never installed one to begin with.
func InstallResolver(reg *native.Registry) {
	reg.Modules.Resolver = Resolve
}

// InstallMathExports builds the math module and installs its exports as defs
// in the given registry. This is a convenience for test setup — equivalent to
// what happens when boru code runs import "boru:math-util".
func InstallMathExports(r *native.Registry) error {
	return installModuleExports(r, puremods.MathUtil())
}

// InstallArrayExports builds the array module and installs its exports as defs
// in the given registry. This is a convenience for test setup — equivalent to
// what happens when boru code runs import "boru:array-util".
func InstallArrayExports(r *native.Registry) error {
	return installModuleExports(r, puremods.ArrayUtil())
}

// InstallTimeExports builds the time module (timeModule) and installs its
// exports as defs, with its word extensions (the temporal add, sub, div
// and mod overloads), so the bare words gain them as under the real
// import.
func InstallTimeExports(r *native.Registry) error {
	return installModuleExports(r, timeModule())
}

// InstallMatrixExports builds the matrix module and installs its exports as
// defs, with its word extensions (the matrix add / sub / mul overloads).
func InstallMatrixExports(r *native.Registry) error {
	return installModuleExports(r, puremods.MatrixUtil())
}

// installModuleExports builds the native module m of a layer below lang
// for r and installs its exports as defs, then transplants its word
// extensions onto r's bare words as the real import path does — the test
// and host shim for `import "boru:<m.Name>"`.
func installModuleExports(r *native.Registry, m pure.NativeModule) error {
	desc, err := m.Build(r)
	if err != nil { //covergate:allow called only with MathUtil, ArrayUtil, MatrixUtil, boru:rand, boru:time-util, boru:log, boru:io, boru:net, boru:query and boru:debug, whose builds fail only where pure.ModuleHome or pure.RegisterNatives does — on a native name core.ValidateWordName refuses, and their natives' names (boru:net's API words, prepare and direct, among them) are fixed literals it accepts, or where core.NewRegistry does, which ModuleHome's own guard proves unreachable
		return err
	}
	for name, exportMap := range desc.Exports {
		r.Defs.Push(name, native.NewMap(exportMap))
	}
	ref := "boru:" + m.Name
	for _, exportMap := range desc.Exports {
		for _, key := range exportMap.Keys() {
			v, _ := exportMap.Get(key)
			if ext, ok := native.IsWordExtension(v); ok {
				if err := transplantExtension(r, ext, ref, ref); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// InstallRandExports builds the rand module (randModule) and installs its
// exports as defs.
func InstallRandExports(r *native.Registry) error {
	return installModuleExports(r, randModule())
}

// InstallTestExports builds the test module (praxis/go/modules/test, on
// the language: bodyHost) and installs its exports as defs.
func InstallTestExports(r *native.Registry) error {
	desc, err := testmod.Module(bodyHost()).Build(r)
	if err != nil {
		return err
	}
	for name, exportMap := range desc.Exports {
		r.Defs.Push(name, native.NewMap(exportMap))
	}
	return nil
}

// InstallIOExports builds the io module (praxis/go/modules/io) and
// installs its exports as defs, with its word extensions (the Pathon list
// and remove) — the convenience equivalent of running `import "boru:io"`
// in test setup, so `IO.read` etc. resolve without wiring the full
// resolver.
func InstallIOExports(r *native.Registry) error {
	return installModuleExports(r, iomod.Module())
}

// InstallNetExports builds the net module (netModule) and installs its
// exports as defs, with its word extensions (the Fetch accessor
// overloads, so a Response answers `.status` as under the real import) —
// the convenience equivalent of running `import "boru:net"` in test
// setup, so `Net.fetch` etc. resolve without wiring the full resolver.
func InstallNetExports(r *native.Registry) error {
	return installModuleExports(r, netModule())
}

// InstallQueryExports builds the query module and installs its exports as
// defs — the convenience equivalent of running `import "boru:query"` in
// test setup, so `Query.select` etc. resolve without wiring the full
// resolver.
func InstallQueryExports(r *native.Registry) error {
	return installModuleExports(r, sqlquery.Module())
}

// InstallLogExports builds the log module (logModule) and installs its
// exports as defs — the convenience equivalent of running
// `import "boru:log"` in test setup, so `Log.info` etc. resolve without
// wiring the full resolver.
func InstallLogExports(r *native.Registry) error {
	return installModuleExports(r, logModule())
}

// InstallDebugExports builds the debug module (debugModule) and installs
// its exports as defs — the convenience equivalent of running
// `import "boru:debug"` in test setup, so `Debug.tap` etc. resolve without
// wiring the full resolver.
func InstallDebugExports(r *native.Registry) error {
	return installModuleExports(r, debugModule())
}

// Names returns the names of the native modules the language offers
// (All), in order: a copy of its own, the caller's to change.
func Names() []string {
	offer()
	return slices.Clone(offered.names)
}
