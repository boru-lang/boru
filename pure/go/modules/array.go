package modules

import (
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// buildArray builds the "boru:array-util" native module. It registers the
// Go-implemented array words into an isolated sub-registry and returns a
// ModuleDesc with an "array" export containing FnDef wrappers for each word.
//
// After import, words are accessed via dot notation: ArrayUtil.shape,
// ArrayUtil.reshape, ArrayUtil.where, etc.
//
// The everyday array words remain built-in and do NOT require this module:
// the constructors iota/range, the basic slicing words take/shed/reverse,
// and the higher-order combinators each/fold/scan/outer/inner. This module
// holds the specialised APL-style data vocabulary — shape/structure,
// selection/ordering, membership/grouping, and neighborhood words.
//
// Per ADR-001 (ADR.md in the repo root) no export here shadows a core word.
// Deep flatten is not duplicated here — it is the core `flatten -1`. The
// list-membership lookup lives here as `ArrayUtil.indices` (for each
// needle, its index in the haystack, or -1 when absent); it is a distinct
// name, not a shadow of the string word `indexof` (which is string-only,
// in boru:string-util).
func buildArray(parent *core.Registry) (core.ModuleDesc, error) {
	// The specialised array words live only in the module's home
	// registry; they are deliberately absent from the registry
	// pure.Register fills (see pure/go/array.go).
	return pure.BuildNative(parent, "boru:array-util", "ArrayUtil", pure.ArrayModuleNatives(), arrayExportMap)
}

// arrayExportMap builds ArrayUtil's exports over the module's home.
func arrayExportMap(subReg *core.Registry) *core.OrderedMap {
	exports := core.NewOrderedMap()
	for _, w := range arrayExports() {
		sigs := make([]pure.WrapSig, len(w.sigs))
		for i, s := range w.sigs {
			sigs[i] = pure.TypeSig(s.params, s.returns...)
			sigs[i].NoEval = w.noEval
		}
		exports.Set(w.export, pure.Wrap(w.internal, subReg, sigs...))
	}

	return exports
}

// arrSig describes one signature of an array word: argument types (in sig
// order, top-of-stack first) and the static return type(s).
type arrSig struct {
	params  []*core.Type
	returns []*core.Type
}

// arrWord maps a module export name to the internal native word it
// delegates to, with one or more signatures. noEval marks the sig
// positions that hold a quoted code body (mirrors the inner native's
// NoEvalArgs) so the wrapper does not auto-evaluate them during forward
// collection.
type arrWord struct {
	export   string
	internal string
	sigs     []arrSig
	noEval   map[int]bool
}

// arrayExports returns the export table for boru:array-util. export is the clean
// namespaced name (array.<export>); internal is the underlying native
// word registered in the sub-registry — identical except for the three
// collision-avoiding "arr-" words, which reclaim their clean names here.
func arrayExports() []arrWord {
	return []arrWord{
		// --- shape / structure ---
		{export: "shape", internal: "shape", sigs: sig1(core.TList, core.TList)},
		{export: "rank", internal: "rank", sigs: sig1(core.TList, core.TInteger)},
		{export: "reshape", internal: "reshape", sigs: sig2(core.TList, core.TList, core.TList)},
		{export: "transpose", internal: "transpose", sigs: sig1(core.TList, core.TList)},

		// --- selection / ordering ---
		{export: "where", internal: "where", sigs: sig1(core.TList, core.TList)},
		{export: "grade", internal: "grade", sigs: sig1(core.TList, core.TList)},
		{export: "at", internal: "at", sigs: sig2(core.TList, core.TList, core.TList)},
		{export: "sortby", internal: "sortby", sigs: sig2(core.TList, core.TList, core.TList)},
		{export: "replicate", internal: "replicate", sigs: sig2(core.TList, core.TList, core.TList)},
		{export: "expand", internal: "expand", sigs: sig2(core.TList, core.TList, core.TList)},
		{export: "compress", internal: "compress", sigs: sig2(core.TList, core.TList, core.TList)},

		// --- rank polymorphism (quoted code body at position 1) ---
		{export: "eachrank", internal: "eachrank",
			sigs:   []arrSig{{[]*core.Type{core.TInteger, core.TList, core.TList}, []*core.Type{core.TList}}},
			noEval: map[int]bool{1: true}},
		{export: "foldaxis", internal: "foldaxis",
			sigs:   []arrSig{{[]*core.Type{core.TInteger, core.TList, core.TList}, []*core.Type{core.TList}}},
			noEval: map[int]bool{1: true}},

		// --- editing (copy-returning single-element edits) ---
		{export: "insert-at", internal: "insert-at",
			sigs: []arrSig{{[]*core.Type{core.TInteger, core.TAny, core.TList}, []*core.Type{core.TList}}}},
		{export: "remove-at", internal: "remove-at", sigs: sig2(core.TInteger, core.TList, core.TList)},

		// --- membership / grouping ---
		{export: "member", internal: "member", sigs: sig2(core.TList, core.TList, core.TList)},
		{export: "unique", internal: "unique", sigs: sig1(core.TList, core.TList)},
		// indices: forward form is `indices <needles> <haystack>` — the
		// haystack (the larger reference collection) is the final argument.
		{export: "indices", internal: "indices", sigs: sig2(core.TList, core.TList, core.TList)},
		{export: "group", internal: "group", sigs: []arrSig{
			{[]*core.Type{core.TList, core.TList}, []*core.Type{core.TMap}},
			{[]*core.Type{core.TList}, []*core.Type{core.TMap}},
		}},

		// --- neighborhoods ---
		{export: "window", internal: "window", sigs: sig2(core.TInteger, core.TList, core.TList)},
		{export: "pairs", internal: "pairs", sigs: sig1(core.TList, core.TList)},
	}
}

// sig1 builds a single one-argument signature: [a] -> [ret].
func sig1(a, ret *core.Type) []arrSig {
	return []arrSig{{[]*core.Type{a}, []*core.Type{ret}}}
}

// sig2 builds a single two-argument signature: [a, b] -> [ret].
func sig2(a, b, ret *core.Type) []arrSig {
	return []arrSig{{[]*core.Type{a, b}, []*core.Type{ret}}}
}
