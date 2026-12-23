package modules

import (
	"github.com/boru-lang/boru/lang/go/native"
	pure "github.com/boru-lang/boru/pure/go"
)

// wrap.go — the home registry behind lang's own native modules.
//
// lang's native modules build their exports with pure's wrapper kit
// (pure/go/native_module.go): pure.WrapNative derives a wrapper from an
// inner native's own signatures, pure.Wrap / pure.WrapTyped take explicit
// ones for a surface that differs on purpose (Query's clause lists,
// Rand's quoted bodies), and pure.NativeDesc assembles the descriptor.
// The trivial-delegation contract and the invariants every wrapper keeps
// are written there, beside the code that keeps them; the "Module FnDef
// Wrappers" notes in lang/go/CLAUDE.md say how the engine dispatches one.
//
// What differs from pure's modules is the home. pure.ModuleHome holds the
// module's natives and nothing else; the home of each of lang's own
// modules, boru:query (newModuleRegistry) and boru:model, is a whole
// default registry (newDefaultRegistry). (boru:debug, praxis's, has a home
// of its own, and Debug.disasm compiles on a registry the language lends
// it, debugModule; the modules written in boru, boru:test's runner among
// them, run on the language bodyHost lends, and boru:vm's sandboxes on the
// registries vmSandbox builds.)

// --- Build*Module scaffold pieces ---

// newModuleRegistry creates a module's isolated sub-registry (a fresh
// DefaultRegistry) and registers the given natives into it. Builders
// that must adopt the parent's type-ID sequence or mint module-owned
// types BEFORE registering their words keep constructing the registry
// by hand and register with a plain loop.
func newModuleRegistry(owner string, natives []native.NativeFunc) (*native.Registry, error) {
	subReg, err := newDefaultRegistry()
	if err != nil {
		return nil, err
	}
	// Types minted in this module's registry carry its owner id — the
	// provenance the ownership-anchored signature rules check
	// (design/OPEN-WORDS.1.md §4).
	subReg.Types.MintOwner = owner
	for _, n := range natives {
		subReg.RegisterNativeFunc(n)
	}
	return subReg, nil
}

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
