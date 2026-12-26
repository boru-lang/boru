package native

import (
	basic "github.com/boru-lang/boru/basic/go"
	"github.com/boru-lang/boru/basic/go/content"
	host "github.com/boru-lang/boru/host/go"
	"github.com/boru-lang/boru/praxis/go/describe"
	"github.com/boru-lang/boru/praxis/go/fileinfo"
	"github.com/boru-lang/boru/praxis/go/loader"
	"github.com/boru-lang/boru/praxis/go/output"
	"github.com/boru-lang/boru/praxis/go/process"
	sdk "github.com/boru-lang/boru/praxis/sdk/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// Register installs every built-in word on the given registry: each of the
// language's sets (langSets), once. Called from DefaultRegistry. A set is
// defined where its words are: the base language's (basic/go) and its
// content types (basic/go/content), the pure words (pure/go), praxis's
// (praxis/go, praxis/sdk/go). lang defines none of its own: it is the
// umbrella that installs them all. Each set binds the sugar roles of the
// words it defines (ADR-012 rule 3): basic's definitions bind `=>` to
// afn, its generics `Name<T>` to gen and of and a parameter's default to
// default, pure's function-value set the four modifiers `/u /s /f /N`,
// and its macro set the mini-language literal to mini.
//
// The core kernel registers no word of its own. It exposes algorithm
// primitives (CoerceBoolean, TandValues, TorHandler, ...) that the sets
// wire into the dispatch.
//
// A word may get signatures from more than one set (add, get, dot, …), and
// a set may be installed in any order: the kernel keeps each word's list
// in the one order its signatures sort in. The two registrations that need
// every set in place first are finishing steps, run when the registry is
// marked ready: the scalar defaults on the arithmetic words
// (pure.InstallArithmetic) and def's keyword forms
// (basic.InstallDefinitions). So the language is whole once the registry
// is marked ready (MarkReady), as DefaultRegistry does.
func Register(r *Registry) {
	for _, install := range Sets() {
		_ = install(r)
	}
}

// Sets returns the language as an engine takes it (host/go, Options.Install):
// every set of words (langSets), then the loader of the modules a file
// holds (loads). They are what Register installs, so a registry an engine
// builds from them has the language a default registry has. The list is
// built when called, and is the caller's to add to.
//
// An engine built from them fails where the language's own types did not
// register: the error recorded at package import instead of a panic
// (TypeInitError, basic's typeinit.go; ADR-005), which the content types'
// set returns (content.Install).
func Sets() []host.Set {
	return append(langSets(), loads)
}

// loads is the set that gives r the loader of the modules a file holds
// (praxis/go/loader), with the registry a module body runs on (moduleHost).
func loads(r *Registry) error {
	r.Modules.InitFunc = initModuleRegistry
	loader.Install(r, moduleHost(r))
	return nil
}

// installLanguage installs each of the language's sets on r.
func installLanguage(r *Registry) {
	for _, install := range langSets() {
		_ = install(r)
	}
}

// initModuleRegistry seeds a module's sub-registry with the language. A
// sub-registry has the language already (newSubRegistry), so every set is
// installed and each Install here does nothing: it is here for a
// sub-registry built some other way. Before the sets were installed once
// per registry, this registered the list words and def's keyword forms a
// second time, and a module's registry carried those signatures twice
// (def: 95 for 47).
//
// It leaves the sub-registry's module configuration as the importer's
// (InheritConfig): a host that wraps this function to add words of its own
// has them in a module's modules too.
func initModuleRegistry(child *Registry) {
	installLanguage(child)
	child.MarkReady()
}

// langSets returns the language's sets of words, in the order Register
// installs them. It is built when called, not at package initialisation.
func langSets() []func(*Registry) error {
	return []func(*Registry) error{
		pure.InstallMake,
		pure.InstallInspect,
		basic.InstallStack,
		pure.InstallArithmetic,
		pure.InstallBoolean,
		// Bitwise operators (band, bor, …) moved to the boru:bin-util module.
		pure.InstallComparison,
		// The storage words (get / dot / set / del / context).
		pure.InstallStorage,
		basic.InstallDefinitions,
		// unpack: map/record destructuring into local bindings.
		pure.InstallUnpack,
		// valof / apply: the first-class function value pipeline.
		pure.InstallValof,
		// __folder / __file: source-location words (praxis/go/fileinfo).
		fileinfo.Install,
		basic.InstallGenerics,
		// The type words and behave, with the type-level constructors of the
		// kernel's Object, Record and Table Ideals that refine reaches.
		pure.InstallTypes,
		pure.InstallSort,
		// The content types, with a Micron's rows of the storage and
		// accessor words (basic/go/content).
		content.Install,
		basic.InstallControl,
		// raise, and the Error value's fields.
		pure.InstallError,
		// The strict and presence readers (getr / dotr / has).
		pure.InstallAccessor,
		// The bytes words: conversion, slicing, concatenation and the
		// binary frames.
		pure.InstallBytes,
		// help and describe, which write the language's documentation
		// (praxis/go/describe). referent is pure's quote set's (below);
		// printstr, read, write, stdin, stdout, stderr and trace are the
		// boru:io module's (praxis/go/modules/io), and print is praxis's
		// (below).
		describe.Install,
		// The module words (module / import / export). A module body runs
		// on a default registry of its own, and the modules a file holds are
		// the loader's (praxis/go/loader); Register installs both.
		pure.InstallModule,
		// print, which writes to the run's output (praxis/go/output).
		output.InstallPrint,
		pure.InstallUnify,
		// Arrays, core and higher-order.
		pure.InstallArray,
		// Map projections (keys / vals); the each/for-each/fold/filter Map
		// overloads live on those words' own signatures.
		pure.InstallMap,
		// Flex nodes (flex / node / append).
		pure.InstallFlex,
		// XML accessor and query words (xml-elem / xml-text / xml-attr).
		pure.InstallXml,
		// The macro system (gensym; macro / unquote / splice / macroexpand;
		// mini / parse / emit), which pure.Register leaves out.
		pure.InstallMacro,
		// The list words (slice / stack / size / flatten / filter / join and
		// the list mutators), quote and its siblings (referent among them),
		// and walk.
		pure.InstallList,
		pure.InstallQuote,
		pure.InstallWalk,
		// The entity words (list / create / load / update / remove) over an
		// SDK entity, a table or a record type (praxis/sdk/go).
		sdk.Install,
		// The Patrun pattern-matching dispatch table (patrun / find /
		// patterns, and add / remove over a Patrun).
		process.InstallPatrun,
		// BEAM-style processes (spawn / self / send / receive / register /
		// whereis / unregister); receive routes clauses through the
		// Patrun trie.
		process.InstallProcess,
		// In-process services (service / add / call / send / state-of /
		// wrap).
		process.InstallService,
	}
}
