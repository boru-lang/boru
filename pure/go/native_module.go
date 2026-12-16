package pure

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// A NativeModule is a module written in Go that a program imports by name:
// `import "boru:<Name>"`. Build makes the module for the registry that
// imports it — the module's Go words on a registry of their own, its home
// (ModuleHome), and the exports the import binds — and Docs and Examples
// are what its exported functions carry for `describe`, by export key.
//
// A host offers native modules to a registry with a resolver over the
// ones it chooses (NativeResolver); pure/go/modules holds pure's.
type NativeModule struct {
	// Name is the name an import gives: `import "boru:<Name>"`.
	Name string
	// Build makes the module for parent, the importing registry.
	Build func(parent *core.Registry) (core.ModuleDesc, error)
	// Docs is each exported function's one-line summary, by export key.
	Docs map[string]string
	// Examples is each exported function's examples, by export key: the
	// lines `describe` shows under "Examples:", as a user would type them.
	Examples map[string][]string
}

// Resolve builds m for parent, as an import of it does. The descriptor
// carries m's reference (`boru:<Name>`) and the kind "native", and each
// exported function its provenance — the module and the namespace it is
// exported under — and m's summary and examples of it, where the builder
// gave it none. A namespace the builder gave no map is an empty one: the
// import reads every namespace's map.
func (m NativeModule) Resolve(parent *core.Registry) (core.ModuleDesc, error) {
	desc, err := m.Build(parent)
	if err != nil {
		return desc, err
	}
	desc.Ref = "boru:" + m.Name
	desc.Kind = "native"
	for ns, om := range desc.Exports {
		if om == nil {
			desc.Exports[ns] = core.NewOrderedMap()
		}
	}
	m.stampExports(desc)
	return desc, nil
}

// stampExports gives each exported function its provenance and m's docs of
// it, as a new function value in the export map: Module (desc.Ref) and
// Export (the namespace), so `describe Namespace.word` shows where the word
// comes from, and Doc and Examples. What the builder already set stays.
// Type exports and other values that are not functions are left alone.
func (m NativeModule) stampExports(desc core.ModuleDesc) {
	for ns, om := range desc.Exports {
		for _, key := range om.Keys() {
			v, _ := om.Get(key)
			fn, ok := core.FnDefCopy(v.Data())
			if !ok {
				continue
			}
			changed := false
			if fn.Module == "" {
				fn.Module, changed = desc.Ref, true
			}
			if fn.Export == "" {
				fn.Export, changed = ns, true
			}
			if d := m.Docs[key]; fn.Doc == "" && d != "" {
				fn.Doc, changed = d, true
			}
			if ex := m.Examples[key]; len(fn.Examples) == 0 && len(ex) > 0 {
				fn.Examples, changed = ex, true
			}
			if changed {
				om.Set(key, core.NewFunction(fn))
			}
		}
	}
}

// NativeResolver answers a resolver over mods, for a registry's
// Modules.Resolver: `import "boru:<name>"` resolves the module of mods that
// name names (NativeModule.Resolve), and refuses a name none of them has
// (UnknownNativeModule). Of two modules with one name, the later is the
// one resolved.
func NativeResolver(mods ...NativeModule) func(name string, parent *core.Registry) (core.ModuleDesc, error) {
	byName := make(map[string]NativeModule, len(mods))
	for _, m := range mods {
		byName[m.Name] = m
	}
	return func(name string, parent *core.Registry) (core.ModuleDesc, error) {
		m, ok := byName[name]
		if !ok {
			return core.ModuleDesc{}, UnknownNativeModule(name)
		}
		return m.Resolve(parent)
	}
}

// UnknownNativeModule is a resolver's refusal of a name it has no module
// for. It carries no code: the word that asked gives it its own (`import`
// prefixes it, `unpack` answers unpack_error).
func UnknownNativeModule(name string) error {
	return fmt.Errorf("unknown native module: boru:%s", name)
}

// ---- writing a native module ----
//
// A native module registers its Go words on its home and exports a
// wrapper for each: a function value whose every signature has the body
// [Word(name)] and lives on the home (FnDefInfo.Registry). The engine
// dispatches such a wrapper as the word it names, found on the home, and
// runs it as a word of its caller's: on the caller's registry, so a code
// body or a function the word is handed sees the caller's words, and a
// type it mints is the caller's (core/go/engine.go, execFnDefLiteral).
//
// Invariants every wrapper made here keeps:
//
//   - The wrapper's name IS the body word: the dispatch finds the inner
//     word by the wrapper's name on the home, so an inner name chosen to
//     avoid a clash (TypeUtil's "_t_merge") is the wrapper's name too, and
//     the user-facing spelling is the export key.
//   - The parameters are declared in the inner word's Signature.Args order
//     — top-first, signature order. They are what the check pass and
//     `describe` read; the dispatch matches the inner word's own
//     signatures.
//   - A wrapper signature is all-forward (BarrierPos -1) unless it asks to
//     be stack-only: the inner word's signature governs the dispatch, and
//     the wrapper's must not veto the infix form (`a Pkg.word b`). An inner
//     word registered on a home uses BarrierPos -1 itself.

// ModuleHome makes the home of a native module's Go words: a registry of
// their own that holds natives and nothing else, and on which a type the
// module mints carries owner — the module's reference, `boru:<name>` — as
// its mint owner (design/OPEN-WORDS.1.md §4). A native that cannot be
// registered (a name that is not a word's) is refused, with the kernel's
// error.
func ModuleHome(owner string, natives ...core.NativeFunc) (*core.Registry, error) {
	home, err := core.NewRegistry()
	if err != nil { //covergate:allow core.NewRegistry fails only on the process's init-time tables, which the importing registry's own construction proved sound (§modules)
		return nil, err
	}
	home.Types.MintOwner = owner
	for _, n := range natives {
		home.RegisterNativeFunc(n)
	}
	home.MarkReady()
	if err := home.Err(); err != nil {
		return nil, err
	}
	home.InitRootContext()
	return home, nil
}

// RegisterNatives registers natives on home and answers the first refusal
// among them: a module that mints types for its words' signatures
// registers them once it has.
func RegisterNatives(home *core.Registry, natives ...core.NativeFunc) error {
	for _, n := range natives {
		home.RegisterNativeFunc(n)
	}
	return home.Err()
}

// WrapNative makes the export of the native n registered on home: a
// wrapper whose signatures are n's own — the same argument types, returns,
// unevaluated positions, barrier and check-mode result function.
func WrapNative(n core.NativeFunc, home *core.Registry) core.Value {
	fnSigs := make([]core.FnSig, len(n.Signatures))
	for i, s := range n.Signatures {
		params := make([]core.FnParam, len(s.Args))
		for j, t := range s.Args {
			params[j] = core.FnParam{Type: t}
		}
		fnSigs[i] = core.FnSig{
			Params:     params,
			Returns:    s.Returns,
			Impl:       core.Boru([]core.Value{core.NewWord(n.Name)}),
			NoEvalArgs: s.NoEvalArgs,
			BarrierPos: s.BarrierPos,
			// The check pass reads a dotted module call's results from the
			// inner word's ReturnsFn, as it reads the word's own: a word that
			// runs a quoted body has that body analysed.
			ReturnsFn: s.ReturnsFn,
		}
	}
	return core.NewFunction(core.FnDefInfo{
		Name:       n.Name,
		Signatures: fnSigs,
		Registry:   home,
	})
}

// WrapNatives makes an export map of natives registered on home: each
// native's wrapper (WrapNative), keyed by its name.
func WrapNatives(natives []core.NativeFunc, home *core.Registry) *core.OrderedMap {
	exports := core.NewOrderedMap()
	for _, n := range natives {
		exports.Set(n.Name, WrapNative(n, home))
	}
	return exports
}

// WrapSig is one signature of a wrapper Wrap makes, for a wrapper whose
// declared surface differs on purpose from its inner word's: MathUtil's
// Number facade over per-type overloads, say, or a word with Any
// parameters that checks its arguments itself. Params are in the inner
// word's Signature.Args order (top-first); Returns is the result the check
// pass reads. NoEval, NoEvalMap and Quote mirror the FnSig fields of those
// names, so the wrapper's own forward collection leaves a quoted body, a
// schema map or a bare word as the inner word takes it.
type WrapSig struct {
	Params    []core.FnParam
	Returns   []*core.Type
	NoEval    map[int]bool // FnSig.NoEvalArgs: quoted list-shaped code bodies
	NoEvalMap map[int]bool // FnSig.NoEvalMapArgs: quoted map-shaped schemas
	Quote     map[int]bool // FnSig.QuoteArgs: positions that take a bare word
	StackOnly bool         // BarrierPos 0, all from the stack, for -1's all-forward
}

// Wrap makes the export of the word registered on home under word, with
// one signature per WrapSig. word is both the wrapper's name and its body
// word, so it is the inner word's registered name; the user-facing
// spelling is the export key the caller sets it under.
func Wrap(word string, home *core.Registry, sigs ...WrapSig) core.Value {
	fnSigs := make([]core.FnSig, len(sigs))
	for i, s := range sigs {
		barrier := -1 // all-forward; see the invariants above
		if s.StackOnly {
			barrier = 0
		}
		fnSigs[i] = core.FnSig{
			Params:        s.Params,
			Returns:       s.Returns,
			Impl:          core.Boru([]core.Value{core.NewWord(word)}),
			NoEvalArgs:    s.NoEval,
			NoEvalMapArgs: s.NoEvalMap,
			QuoteArgs:     s.Quote,
			BarrierPos:    barrier,
		}
	}
	return core.NewFunction(core.FnDefInfo{
		Name:       word,
		Signatures: fnSigs,
		Registry:   home,
	})
}

// TypeSig is a WrapSig of unnamed parameters of the types params, in the
// inner word's signature order (top-first), with the results returns.
func TypeSig(params []*core.Type, returns ...*core.Type) WrapSig {
	fp := make([]core.FnParam, len(params))
	for i, t := range params {
		fp[i] = core.FnParam{Type: t}
	}
	return WrapSig{Params: fp, Returns: returns}
}

// WrapTyped is Wrap with one signature: unnamed parameters of the types
// params, in the inner word's signature order (top-first), and the one
// result ret.
func WrapTyped(word string, home *core.Registry, ret *core.Type, params ...*core.Type) core.Value {
	return Wrap(word, home, TypeSig(params, ret))
}

// NativeDesc assembles a native module's descriptor: its home as the
// module's own registry (ModuleDesc.Src, from which an import adopts the
// types it exports and their constructors), a module ID drawn from the
// importing registry's counter, and the export map under the module's
// namespace.
func NativeDesc(parent *core.Registry, namespace string, home *core.Registry, exports *core.OrderedMap) core.ModuleDesc {
	return core.ModuleDesc{
		Src:     home,
		ID:      parent.Modules.NextID(),
		Exports: map[string]*core.OrderedMap{namespace: exports},
	}
}

// BuildNative is a native module's whole scaffold for the importing
// registry parent: a home for natives (ModuleHome) and the exports
// exports makes on it, under namespace.
func BuildNative(parent *core.Registry, owner, namespace string, natives []core.NativeFunc, exports func(home *core.Registry) *core.OrderedMap) (core.ModuleDesc, error) {
	home, err := ModuleHome(owner, natives...)
	if err != nil {
		return core.ModuleDesc{}, err
	}
	return NativeDesc(parent, namespace, home, exports(home)), nil
}

// DelegatingModule is BuildNative for a module that exports each of its
// natives as it is, keyed by the native's name (WrapNatives).
func DelegatingModule(parent *core.Registry, owner, namespace string, natives []core.NativeFunc) (core.ModuleDesc, error) {
	return BuildNative(parent, owner, namespace, natives, func(home *core.Registry) *core.OrderedMap {
		return WrapNatives(natives, home)
	})
}
