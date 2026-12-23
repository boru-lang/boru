// Package modules provides built-in native boru modules that are imported
// using names of the form "boru:<name>". Each native module contains both
// Go-implemented words and boru code definitions.
//
// Native modules produce a ModuleDesc with exports, just like file-based
// modules. The exported words are accessed via dot notation:
//
//	import "boru:math-util"
//	0.5 MathUtil.sin          # access sin via the math export
//	3 MathUtil.min 7          # min of 3 and 7
package modules

import (
	"github.com/boru-lang/boru/lang/go/native"
	iomod "github.com/boru-lang/boru/praxis/go/modules/io"
	tuimod "github.com/boru-lang/boru/praxis/go/modules/tui"
	vaultmod "github.com/boru-lang/boru/praxis/go/modules/vault"
	"github.com/boru-lang/boru/praxis/go/policy"
	sqlquery "github.com/boru-lang/boru/praxis/sqlite/go/query"
	"github.com/boru-lang/boru/pure/format/go/grammar"
	fmtmods "github.com/boru-lang/boru/pure/format/go/modules"
	"github.com/boru-lang/boru/pure/format/go/normalize"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
	querymods "github.com/boru-lang/boru/pure/query/go/modules"
)

// modules maps the names of lang's own native modules to their builders.
// Each builder creates a sub-registry with the module's words and returns
// a ModuleDesc whose exports contain FnDef wrappers for those words. The
// pure ones — array-util, bin-util, fmt, fn-util, logic-util, math-util,
// matrix-util, report, scry, string-util and type-util — are
// pure/go/modules'; emitlang
// and parselang are the format family's (pure/format/go/modules), and
// parse is its too, in a package of its own (pure/format/go/grammar);
// minilang is the query family's (pure/query/go/modules); query is the
// SQLite store's (praxis/sqlite/go/query); rand,
// time-util, log, io, net, tui, vault, vm and debug are praxis's
// (praxis/go/modules/rand, praxis/go/modules/timeutil,
// praxis/go/modules/log, praxis/go/modules/io, praxis/go/modules/net,
// praxis/go/modules/tui, praxis/go/modules/vault, praxis/go/modules/vm
// and praxis/go/modules/debug), and so are cli, sift, vault-tui, test and repl,
// which are written in boru (praxis/go/modules/cli,
// praxis/go/modules/sift, praxis/go/modules/vaulttui,
// praxis/go/modules/test and praxis/go/modules/repl, on
// praxis/go/bodymod); find answers all of them.
var modules = map[string]func(parent *native.Registry) (native.ModuleDesc, error){
	"model": BuildModelModule,
}

// Resolve resolves a native module name and returns a ModuleDesc.
// The parent registry is used to generate module IDs and inherit context.
// This function is intended to be called from the import handler.
//
// Consults the policy installed on parent (if any). The modules
// scope must allow the "import" op with the resolved module ID; if
// the policy has modules.install=false, all imports are declined with
// modules_disabled.
func Resolve(name string, parent *native.Registry) (native.ModuleDesc, error) {
	moduleID := "boru:" + name
	if pol := native.HostPolicy(parent); pol != nil {
		// kind is always supplied: a where-predicate on an ABSENT arg passes
		// vacuously, so without it a profile's `where: {kind: ["file"]}`
		// admission (NUR079's file-module gate) would admit every native
		// module too. A refusal carries its policy code (PolicyRefusal), as
		// the file-module gate's does; the scope-level install:false is
		// Check's own first step.
		args := policy.Args{"module": moduleID, "kind": "native"}
		if err := pol.Check("modules", "import", args); err != nil {
			return native.ModuleDesc{}, native.PolicyRefusal(parent, "import", err)
		}
		// Per-module install:false check via the subscope.
		if !pol.Scope("modules").Scopes[moduleID].Installed() {
			return native.ModuleDesc{}, native.PolicyRefusal(parent, "import", &policy.Denied{
				Code:    policy.CodeCapabilityNotInstalled,
				Scope:   "modules",
				Op:      "import",
				Profile: pol.Name(),
				Blame:   "modules.scopes." + moduleID + ".install=false",
				Args:    args,
			})
		}
	}
	m, ok := find(name)
	if !ok {
		return native.ModuleDesc{}, pure.UnknownNativeModule(name)
	}
	return m.Resolve(parent)
}

// find answers the native module name names: one of lang's own, carrying
// the docs and examples docs.go registers for it, or one of the layers'
// below lang — pure's (pure/go/modules), the format family's
// (pure/format/go/modules), the query family's (pure/query/go/modules),
// praxis's (praxis/go/modules) or the SQLite store's
// (praxis/sqlite/go/query) — which carry their own. Resolving it
// stamps each exported function with its provenance and docs
// (pure.NativeModule).
func find(name string) (pure.NativeModule, bool) {
	if build, ok := modules[name]; ok {
		ref := "boru:" + name
		return pure.NativeModule{Name: name, Build: build, Docs: moduleDocs[ref], Examples: moduleExamples[ref]}, true
	}
	m, ok := layerModules[name]
	return m, ok
}

// layerModules are the native modules of the layers below lang, by name:
// pure's (pure/go/modules), the format family's (pure/format/go/modules,
// and boru:parse from pure/format/go/grammar), the query family's
// (pure/query/go/modules), the SQLite store's boru:query
// (praxis/sqlite/go/query) and praxis's (praxis/go/modules/rand,
// praxis/go/modules/timeutil, praxis/go/modules/log, praxis/go/modules/io,
// praxis/go/modules/net, praxis/go/modules/tui, praxis/go/modules/vault,
// praxis/go/modules/vm and praxis/go/modules/debug, and the modules
// written in boru:
// praxis/go/modules/cli, praxis/go/modules/sift,
// praxis/go/modules/vaulttui, praxis/go/modules/test and
// praxis/go/modules/repl). The language offers them all, so it makes them
// once. Its boru:string-util normalises Unicode, with x/text's
// normaliser (normalize.Unicode), which pure does not link; its
// boru:minilang reads Micron literals and answers jq's clock and
// time-zone functions with what the language gives it (miniLangHost); its
// boru:parselang parses aontu too, after the tabnas kinds (aontuKind); its
// boru:rand seeds each import's generator from the run's clock
// (randModule), its boru:time-util reads the time from that clock
// (timeModule), its boru:log stamps its records from it (logModule), its
// boru:net has the API words after fetch (netModule), its boru:vm runs
// each sandbox on the language under the sandbox's policy (vmModule), its
// boru:scry lists the language's modules (scryModule), and its boru:debug
// lists them too and compiles Debug.disasm's body on the language
// (debugModule); the bodies of
// boru:cli, boru:sift, boru:vault-tui, boru:test and boru:repl run on the
// language (bodyModules).
var layerModules = func() map[string]pure.NativeModule {
	byName := map[string]pure.NativeModule{}
	for _, m := range append(append(append(puremods.All(), fmtmods.All()...), grammar.Parse(), iomod.Module(), tuimod.Module(), vaultmod.Module(), sqlquery.Module()), bodyModules()...) {
		byName[m.Name] = m
	}
	str := puremods.StringUtilWith(normalize.Unicode)
	byName[str.Name] = str
	mini := querymods.MiniLangWith(miniLangHost())
	byName[mini.Name] = mini
	pl := fmtmods.ParseLangWith(aontuKind())
	byName[pl.Name] = pl
	rnd := randModule()
	byName[rnd.Name] = rnd
	tu := timeModule()
	byName[tu.Name] = tu
	vm := vmModule()
	byName[vm.Name] = vm
	sc := scryModule()
	byName[sc.Name] = sc
	dbg := debugModule()
	byName[dbg.Name] = dbg
	lg := logModule()
	byName[lg.Name] = lg
	nt := netModule()
	byName[nt.Name] = nt
	return byName
}()

// InstallResolver wires the native-module resolver onto reg — the single
// production point where `import "boru:<name>"` is enabled. lang.New calls
// it, and any test harness that wants to mirror production module
// resolution must call it too. Centralising the wiring here keeps a test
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
// the language: bodyModules) and installs its exports as defs.
func InstallTestExports(r *native.Registry) error {
	desc, err := layerModules["test"].Build(r)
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

// Names returns the list of available native module names: lang's own and
// the layers' below it.
func Names() []string {
	names := make([]string, 0, len(modules)+len(layerModules))
	for name := range modules {
		names = append(names, name)
	}
	for name := range layerModules {
		names = append(names, name)
	}
	return names
}
