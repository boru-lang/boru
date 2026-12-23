// Package sift is boru:sift, the Sift namespace: the semi-structured-text
// tier of the parsing stack (design/legacy/SIFT.0.ignore). Between
// StringUtil / read {fmt:'lines'} (primitives) and parse json / boru:parse
// (rigid formats / grammars), sift parses the loose line- and
// field-oriented text Unix tools and /proc files emit.
//
// The module is written in boru: its body is sift.boru, embedded here, and
// [Module] is the module, built on the language a host lends
// (praxis/go/bodymod). The six format families (kv, blocks, columns, dsv,
// fixed, pattern), the spec engine, the coercion vocabulary and the seven
// Sift words are all boru.
//
// Surface (v1, design decision "Pure boru, Sift.* surface"): every kind is
// reached through the Sift namespace — `Sift.parse <kind> <src>`,
// `Sift.define`, `Sift.kinds`, etc. A module body runs on a home of its
// own, so it cannot register a global `parse <kind>` macro kind the
// importing program would see (that needs the importing registry, which
// only Go holds); the namespaced surface is the coherent pure-boru form.
package sift

import (
	_ "embed"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	pure "github.com/boru-lang/boru/pure/go"
)

//go:embed sift.boru
var source string

// body is the module's body, parsed at the first import. Its rows are a
// coverage source (boru:sift), which the boru-line coverage gate of the
// language layer (lang/go/modules, sift_coverage_test.go) reads.
var body = &bodymod.Module{Name: "sift", Body: source, Cover: true}

// Module returns boru:sift, its body run on the language h lends. Its body
// imports boru:string-util, boru:array-util and boru:minilang, which the
// language must offer.
func Module(h bodymod.Host) pure.NativeModule {
	return pure.NativeModule{
		Name:     body.Name,
		Build:    func(parent *core.Registry) (core.ModuleDesc, error) { return body.Build(h, parent) },
		Docs:     docs(),
		Examples: examples(),
	}
}
