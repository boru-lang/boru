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
// module's natives and nothing else; a lang module's home is a whole
// default registry (newDefaultRegistry), because some of lang's modules
// run boru code on their home — boru:vm's sandbox, boru:test's runner,
// boru:repl and boru:debug.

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

// buildDelegatingModule is the whole scaffold for a fully-delegating
// native module: an isolated sub-registry holding the given natives,
// and one derived FnDef wrapper per native exported under the
// module's namespace, keyed by the native's own name.
func buildDelegatingModule(parent *native.Registry, owner, namespace string, natives []native.NativeFunc) (native.ModuleDesc, error) {
	subReg, err := newModuleRegistry(owner, natives)
	if err != nil {
		return native.ModuleDesc{}, err
	}
	return pure.NativeDesc(parent, namespace, subReg, pure.WrapNatives(natives, subReg)), nil
}
