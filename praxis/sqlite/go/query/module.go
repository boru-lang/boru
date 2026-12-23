package query

import (
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// owner is the module's reference: its home's mint owner.
const owner = "boru:query"

// newHome makes the module's home, a registry that holds its words and
// nothing else (pure.ModuleHome). A variable so a test can make it fail
// (design/TEST-SEAMS.10.md).
var newHome = pure.ModuleHome

// Module returns boru:query. A host offers it with a resolver:
//
//	r.Modules.Resolver = pure.NativeResolver(query.Module())
//
// after which `import "boru:query"` binds Query. Its words read and query
// the tables of the store the importing registry holds (sqlite.HostStore),
// so a host installs one first (sqlite.Install).
func Module() pure.NativeModule {
	return pure.NativeModule{Name: "query", Build: build, Docs: docs(), Examples: examples()}
}

// build makes boru:query for parent, the importing registry: the query
// words on a home of their own, and an export of each under Query.
//
// Each export is a trivial-delegation wrapper for one query word; the
// matched inner signature carries its own QuoteArgs and NoEvalArgs. The
// wrapper's NoEvalArgs still keeps a clause list from being evaluated while
// the wrapper collects its forward arguments. The wrapper runs its word on
// the registry of the program that calls it, so `from` finds its table in
// that program's context, and the query runs on that program's store.
func build(parent *core.Registry) (core.ModuleDesc, error) {
	home, err := newHome(owner, natives...)
	if err != nil {
		return core.ModuleDesc{}, err
	}
	exports := core.NewOrderedMap()
	for _, w := range exportTable {
		sig := pure.WrapSig{
			Params:  make([]core.FnParam, len(w.params)),
			Returns: []*core.Type{core.TList},
		}
		for i, p := range w.params {
			sig.Params[i] = core.FnParam{Type: p.typ}
			if p.noEval {
				if sig.NoEval == nil {
					sig.NoEval = make(map[int]bool)
				}
				sig.NoEval[i] = true
			}
		}
		exports.Set(w.export, pure.Wrap(w.internal, home, sig))
	}
	return pure.NativeDesc(parent, "Query", home, exports), nil
}

// qParam describes one parameter of a query word in signature order
// (top-of-stack first). quote marks a bare-name atom position that must be
// captured without evaluation (mirrors the inner native's QuoteArgs);
// noEval marks a clause-list position whose contents must not be
// auto-evaluated (mirrors the inner native's NoEvalArgs).
type qParam struct {
	typ    *core.Type
	quote  bool
	noEval bool
}

// qWord maps a module export name to the internal query native it
// delegates to, with the parameter list for its (single) signature.
type qWord struct {
	export   string
	internal string
	params   []qParam
}

// exportTable is the export table for boru:query. Each export name is the
// namespaced word (Query.<export>); internal is the underlying native word
// registered on the home (identical here).
//
// Parameter order is signature order (top-of-stack first): the forward
// clause argument sits at position 0 and the upstream query builder at
// position 1, matching each handler's args indexing. The single-source
// word `from` and the flag word `distinct` take one argument.
var exportTable = []qWord{
	{export: "select", internal: "select", params: []qParam{{typ: core.TList, noEval: true}}},
	{export: "from", internal: "from", params: []qParam{{typ: core.TAtom, quote: true}, {typ: core.TList}}},
	{export: "where", internal: "where", params: []qParam{{typ: core.TList, noEval: true}, {typ: core.TList}}},
	{export: "order", internal: "order", params: []qParam{{typ: core.TList, noEval: true}, {typ: core.TList}}},
	{export: "group", internal: "group", params: []qParam{{typ: core.TList, noEval: true}, {typ: core.TList}}},
	{export: "having", internal: "having", params: []qParam{{typ: core.TList, noEval: true}, {typ: core.TList}}},
	{export: "limit", internal: "limit", params: []qParam{{typ: core.TInteger}, {typ: core.TList}}},
	{export: "offset", internal: "offset", params: []qParam{{typ: core.TInteger}, {typ: core.TList}}},
	{export: "distinct", internal: "distinct", params: []qParam{{typ: core.TList}}},
	{export: "join", internal: "join", params: []qParam{{typ: core.TAtom, quote: true}, {typ: core.TList}}},
	{export: "innerjoin", internal: "innerjoin", params: []qParam{{typ: core.TAtom, quote: true}, {typ: core.TList}}},
	{export: "leftjoin", internal: "leftjoin", params: []qParam{{typ: core.TAtom, quote: true}, {typ: core.TList}}},
	{export: "crossjoin", internal: "crossjoin", params: []qParam{{typ: core.TAtom, quote: true}, {typ: core.TList}}},
	{export: "on", internal: "on", params: []qParam{{typ: core.TList, noEval: true}, {typ: core.TList}}},
	{export: "using", internal: "using", params: []qParam{{typ: core.TList, noEval: true}, {typ: core.TList}}},
	{export: "union", internal: "union", params: []qParam{{typ: core.TList}, {typ: core.TList}}},
	{export: "unionall", internal: "unionall", params: []qParam{{typ: core.TList}, {typ: core.TList}}},
	{export: "intersect", internal: "intersect", params: []qParam{{typ: core.TList}, {typ: core.TList}}},
	{export: "except", internal: "except", params: []qParam{{typ: core.TList}, {typ: core.TList}}},
}
