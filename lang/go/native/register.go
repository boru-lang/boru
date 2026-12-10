package native

import (
	basic "github.com/boru-lang/boru/basic/go"
	"github.com/boru-lang/boru/basic/go/content"
)

// Register installs every built-in word on the given registry: each of the
// language's sets (langSets), once. Called from DefaultRegistry. Word
// definitions live in the various native_*.go and feature files alongside
// their handlers; the fundamental words are the base language's sets
// (basic/go), and its content types one more (basic/go/content), installed
// here among the language's own.
//
// Lang owns every word name. The core kernel exposes algorithm
// primitives (CoerceBoolean, TandValues, TorHandler, ...) that the
// registrations below wire into the dispatch; core does not register
// any word of its own.
//
// A word may get signatures from more than one set (add, get, dot, …), and
// a set may be installed in any order: the kernel keeps each word's list
// in the one order its signatures sort in. The two registrations that need
// every set in place first are finishing steps, run when the registry is
// marked ready: the scalar defaults on the arithmetic words (installMath)
// and def's keyword forms (basic.InstallDefinitions). So the language is
// whole once the registry is marked ready (MarkReady), as DefaultRegistry
// does.
func Register(r *Registry) {
	installLanguage(r)
	r.Modules.InitFunc = initModuleRegistry
}

// installLanguage installs each of the language's sets on r.
func installLanguage(r *Registry) {
	for _, install := range langSets() {
		_ = install(r)
	}
}

// initModuleRegistry seeds a module's sub-registry with the language. A
// sub-registry is a default registry already (newSubRegistry), so every
// set is installed and each Install here does nothing: it is here for a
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
// installs them. It is built when called, not at package initialisation:
// miscNatives is assigned in an init function.
func langSets() []func(*Registry) error {
	return []func(*Registry) error{
		nativeSet("lang/make", makeNatives),
		nativeSet("lang/inspect", inspectNatives),
		basic.InstallStack,
		installMath,
		nativeSet("lang/boolean", booleanNatives),
		// Bitwise operators (band, bor, …) moved to the boru:bin-util module.
		nativeSet("lang/comparison", comparisonNatives),
		nativeSet("lang/storage", storageNatives),
		basic.InstallDefinitions,
		// unpack: map/record destructuring into local bindings.
		nativeSet("lang/unpack", unpackNatives),
		// ref / apply: the first-class function value pipeline.
		nativeSet("lang/valof", valofNatives),
		// __folder / __file: source-location words.
		nativeSet("lang/file-info", fileInfoNatives),
		basic.InstallGenerics,
		nativeSet("lang/types", typeNatives, []NativeFunc{behaveNative}),
		// nodify moved to the boru:struct-util module (see struct_module.go).
		nativeSet("lang/sort", []NativeFunc{sortNative}),
		content.Install,
		installSet("lang/ideals", installIdeals),
		installSet("lang/sugar", bindSugarWords),
		basic.InstallControl,
		// raise, and the Error value's fields.
		nativeSet("lang/error", errorNatives),
		nativeSet("lang/accessor", accessorNatives),
		// The Bytes type: construction, conversion and slicing.
		nativeSet("lang/bytes", bytesNatives),
		// I/O, help, module, temporal. printstr / read / write / stdin /
		// stdout / stderr / trace moved to the boru:io module (see
		// io_module.go); only `print` stays here.
		nativeSet("lang/misc", miscNatives),
		nativeSet("lang/print", printNatives),
		nativeSet("lang/unify", unifyNatives),
		// Arrays, core and higher-order.
		nativeSet("lang/array", arrayNatives),
		// Map projections (keys / vals); the each/for-each/fold/filter Map
		// overloads live on those words' own signatures.
		nativeSet("lang/map", mapNatives),
		// Flex nodes (flex / node / append).
		nativeSet("lang/flex", flexNatives),
		// XML accessor and query words (elem / text / xml-attr).
		nativeSet("lang/xml", xmlNatives),
		// The macro system (gensym; macro / unquote / splice / macroexpand).
		nativeSet("lang/macro", macroNatives),
		// The data-manipulation words (the former native.Register body).
		nativeSet("lang/natives", Natives),
		// The Patrun pattern-matching dispatch table (patrun / find /
		// patterns, and add / remove over a Patrun).
		nativeSet("lang/patrun", patrunNatives),
		// BEAM-style processes (spawn / self / send / receive / register /
		// whereis / unregister); receive routes clauses through the
		// Patrun trie.
		nativeSet("lang/process", processNatives),
		// In-process services (service / add / call / send / state / wrap).
		nativeSet("lang/service", serviceNatives),
	}
}

// installMath installs the arithmetic words and the finishing step that
// gives them their scalar defaults (finishScalarOpDefaults).
func installMath(r *Registry) error {
	return r.Install("lang/math", func(r *Registry) error {
		registerNatives(r, mathNatives)
		r.AddFinisher("lang/scalar-op-defaults", finishScalarOpDefaults)
		return nil
	})
}

// nativeSet returns the set called name made of the given groups of native
// words, installed once.
func nativeSet(name string, groups ...[]NativeFunc) func(*Registry) error {
	return func(r *Registry) error {
		return r.Install(name, func(r *Registry) error {
			for _, g := range groups {
				registerNatives(r, g)
			}
			return nil
		})
	}
}

// installSet returns the set called name that install puts on a registry,
// installed once.
func installSet(name string, install func(*Registry)) func(*Registry) error {
	return func(r *Registry) error {
		return r.Install(name, func(r *Registry) error {
			install(r)
			return nil
		})
	}
}

// registerNatives registers each of the given native words.
func registerNatives(r *Registry, natives []NativeFunc) {
	for _, n := range natives {
		r.RegisterNativeFunc(n)
	}
}

// bindSugarWords binds the kernel's sugar roles to boru's word names
// (ADR-012 rule 3, 2026-08-04 amendment). The parser emits structural
// sugar markers; the engine lowers each marker through these bindings
// at step time (core/go/sugar.go). This table is the ONLY place the
// surface sugars' word names are decided.
func bindSugarWords(r *Registry) {
	r.BindSugarWord(SugarUsurp, "usurp")
	r.BindSugarWord(SugarStackArgs, "stack-args")
	r.BindSugarWord(SugarForwardArgs, "forward-args")
	r.BindSugarWord(SugarForceArity, "force-arity")
	r.BindSugarWord(SugarMini, "mini")
	r.BindSugarWord(SugarLambda, "afn")
	r.BindSugarWord(SugarGenHead, "gen")
	r.BindSugarWord(SugarGenApply, "of")
	r.BindSugarWord(SugarGenDefault, "default")
}
