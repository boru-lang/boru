package modules

import (
	"github.com/boru-lang/boru/lang/go/native"
	pure "github.com/boru-lang/boru/pure/go"
)

// wrap.go — the wrapper behind lang's own native module.
//
// boru:model, the native module lang still builds itself, makes its
// exports with pure's wrapper kit (pure/go/native_module.go): pure.Wrap
// takes explicit signatures, which wrapMiniFnDef below spells for a
// multi-overload table. The trivial-delegation contract and the invariants
// every wrapper keeps are written there, beside the code that keeps them;
// the "Module FnDef Wrappers" notes in lang/go/CLAUDE.md say how the
// engine dispatches one.
//
// What differs from pure's modules is the home. pure.ModuleHome holds the
// module's natives and nothing else; boru:model's home is a whole default
// registry (newDefaultRegistry). (boru:query, praxis/sqlite/go/query's,
// and boru:debug, praxis's, have homes of their own, and Debug.disasm
// compiles on a registry the language lends it, debugModule; the modules
// written in boru, boru:test's runner among them, run on the language
// bodyHost lends, and boru:vm's sandboxes on the registries vmSandbox
// builds.)

// wrapMiniFnDef builds the module FnDef wrapper for an inner native —
// pure.Wrap's trivial-delegation shape, spelled for the language
// builders' multi-overload tables (every overload shares one returns tuple
// and one QuoteArgs map).
func wrapMiniFnDef(wordName string, overloads [][]native.FnParam, returns []*native.Type, quoteArgs map[int]bool, subReg *native.Registry) native.Value {
	sigs := make([]pure.WrapSig, len(overloads))
	for i, params := range overloads {
		sigs[i] = pure.WrapSig{Params: params, Returns: returns, Quote: quoteArgs}
	}
	return pure.Wrap(wordName, subReg, sigs...)
}
