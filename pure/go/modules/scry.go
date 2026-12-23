package modules

import (
	"fmt"
	"slices"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// scryBuild builds the "boru:scry" native module (Scry namespace) — a boru
// system's knowledge of itself, as plain data (design/BORU-SCRY.0.md).
// Scry is the canonical home of the seven self-knowledge words boru:debug
// shipped first (`words`, `defs`, `modules`, `sig`, `body`, `deps`,
// `shape`): both modules build them from ONE constructor (SelfKnowledge),
// so the two surfaces cannot fork, and the debug copies are frozen and
// deprecated (NUR063). New self-knowledge lands here only. names is the
// host's list of its native modules (SelfKnowledge.ModuleNames); without
// one the module has no `modules` word.
//
//	import "boru:scry"
//	Scry.words                        # every dispatchable word
//	"add" Scry.sig                    # [{args returns} …]
//	[1 add 2 mul 3] Scry.deps         # ['add' 'mul']
func scryBuild(names func() []string) func(*core.Registry) (core.ModuleDesc, error) {
	sk := SelfKnowledge{Prefix: "scry", Namespace: "Scry", Code: "scry_unknown_word", ModuleNames: names}
	return func(parent *core.Registry) (core.ModuleDesc, error) {
		natives := sk.Natives()
		return pure.BuildNative(parent, "boru:scry", "Scry", natives, func(home *core.Registry) *core.OrderedMap {
			exports := core.NewOrderedMap()
			for _, n := range natives {
				exports.Set(sk.exportName(n.Name), pure.WrapNative(n, home))
			}
			return exports
		})
	}
}

// SelfKnowledge makes the self-knowledge words for one module's
// namespace: words, defs, modules, sig, body, deps and shape. A word's
// registered name is Prefix-<word> (`scry-sig`), its errors name
// Namespace.<word> — the word the user wrote — and sig and body refuse a
// word they cannot find with the error code Code. The words are the same
// Go code on every surface: boru:scry's canonical ones and boru:debug's
// frozen copies (NUR063). Each runs on the registry of the program that
// calls it, so it answers what that program can see.
//
// ModuleNames answers the bare names (`io`, not `boru:io`) of the native
// modules a program may import: what the modules word lists. Only the
// host knows them. Without ModuleNames, Natives leaves the modules word
// out, and the word Modules makes lists none.
type SelfKnowledge struct {
	Prefix      string
	Namespace   string
	Code        string
	ModuleNames func() []string
}

// name is the registered name of the word word: scry-sig.
func (s SelfKnowledge) name(word string) string { return s.Prefix + "-" + word }

// op is the word word as the user writes it: Scry.sig.
func (s SelfKnowledge) op(word string) string { return s.Namespace + "." + word }

// exportName strips the prefix off a word's registered name: scry-sig is
// exported as sig.
func (s SelfKnowledge) exportName(internal string) string {
	return internal[len(s.Prefix)+1:]
}

// Natives answers the seven, in the census → per-word → value order of
// design/BORU-SCRY.0.md §4; without ModuleNames, the six other than
// modules.
func (s SelfKnowledge) Natives() []core.NativeFunc {
	natives := []core.NativeFunc{s.Words(), s.Defs()}
	if s.ModuleNames != nil {
		natives = append(natives, s.Modules())
	}
	return append(natives, s.Sig(), s.Body(), s.Deps(), s.Shape())
}

// Deps is the deps word: the distinct word names a quoted body
// references, sorted. The names are the whole body's, so a body nested
// past the bound, which the walk cannot read to its end, is refused
// (NUR535): the names of the part it read are not the answer.
func (s SelfKnowledge) Deps() core.NativeFunc {
	return core.NativeFunc{
		Name: s.name("deps"),
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TList},
			Returns:    []*core.Type{core.TList},
			NoEvalArgs: map[int]bool{0: true},
			BarrierPos: -1,
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				body, err := core.RequireConcreteList(args[0], s.op("deps"))
				if err != nil {
					return nil, err
				}
				seen := map[string]bool{}
				var names []string
				if err := core.WalkBodyWordsStrict(body.Elems(), func(w core.WordInfo, _ core.Value) {
					if w.Name == "" || seen[w.Name] {
						return
					}
					seen[w.Name] = true
					names = append(names, w.Name)
				}); err != nil {
					return nil, err
				}
				slices.Sort(names)
				return []core.Value{stringsToList(names)}, nil
			}),
		}},
	}
}

// Words is the words word: every word the calling program can dispatch
// (its live natives and host words, and its def-bound names) — not the
// static help catalog, which can list words that are documented but not
// registered (moved to a module not imported, say) and would fail with
// undefined_word.
func (s SelfKnowledge) Words() core.NativeFunc {
	return core.NativeFunc{
		Name: s.name("words"),
		Signatures: []core.Signature{{
			Args:       []*core.Type{},
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
			Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
				return []core.Value{stringsToList(r.RegisteredWordNames())}, nil
			}),
		}},
	}
}

// Defs is the defs word: the calling program's def-bound names, sorted,
// mapped to their active top binding.
func (s SelfKnowledge) Defs() core.NativeFunc {
	return core.NativeFunc{
		Name: s.name("defs"),
		Signatures: []core.Signature{{
			Args:       []*core.Type{},
			Returns:    []*core.Type{core.TMap},
			BarrierPos: -1,
			Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
				names := slices.Clone(r.Defs.Names())
				slices.Sort(names)
				om := core.NewOrderedMap()
				for _, name := range names {
					if v, ok := r.Defs.Top(name); ok {
						om.Set(name, v)
					}
				}
				return []core.Value{core.NewMap(om)}, nil
			}),
		}},
	}
}

// Modules is the modules word: the native modules a program may import,
// as ModuleNames answers them, sorted, each as `boru:<name>`. It sorts a
// copy: the slice ModuleNames answers is the host's. Without ModuleNames
// it lists none.
func (s SelfKnowledge) Modules() core.NativeFunc {
	return core.NativeFunc{
		Name: s.name("modules"),
		Signatures: []core.Signature{{
			Args:       []*core.Type{},
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
			Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				var names []string
				if s.ModuleNames != nil {
					names = slices.Clone(s.ModuleNames())
				}
				slices.Sort(names)
				out := make([]string, len(names))
				for i, n := range names {
					out[i] = "boru:" + n
				}
				return []core.Value{stringsToList(out)}, nil
			}),
		}},
	}
}

// Shape is the shape word: a structural census of a value — its node
// count, its lists, maps, strings and scalars, and its depth. A value
// nested past the bound, or one that holds itself, has no census, and is
// refused (NUR535).
func (s SelfKnowledge) Shape() core.NativeFunc {
	return core.NativeFunc{
		Name: s.name("shape"),
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TAny},
			Returns:    []*core.Type{core.TMap},
			BarrierPos: -1,
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				var c shapeCensus
				c.walk(args[0], 0)
				if c.w.Over() {
					return nil, core.ValueTooDeep(s.op("shape"))
				}
				om := core.NewOrderedMap()
				om.Set("nodes", core.NewInteger(int64(c.nodes)))
				om.Set("lists", core.NewInteger(int64(c.lists)))
				om.Set("maps", core.NewInteger(int64(c.maps)))
				om.Set("strings", core.NewInteger(int64(c.strings)))
				om.Set("scalars", core.NewInteger(int64(c.scalars)))
				om.Set("max-depth", core.NewInteger(int64(c.maxDepth)))
				return []core.Value{core.NewMap(om)}, nil
			}),
		}},
	}
}

// Sig is the sig word: the signatures of the word the calling program
// finds by the name it is given, as structured data — a map of the
// argument and result type names for each.
func (s SelfKnowledge) Sig() core.NativeFunc {
	return core.NativeFunc{
		Name: s.name("sig"),
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString},
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
				name, err := args[0].AsConcreteString()
				if err != nil {
					return nil, err
				}
				fn := r.Lookup(name)
				if fn == nil {
					return nil, r.BoruError(s.Code, fmt.Sprintf("%s: no such word %q", s.op("sig"), name), s.op("sig"))
				}
				var sigs []core.Value
				for _, sig := range fn.Signatures {
					sm := core.NewOrderedMap()
					sm.Set("args", typeLeavesToList(sig.ArgTypes()))
					sm.Set("returns", typeLeavesToList(sig.Returns))
					sigs = append(sigs, core.NewMap(sm))
				}
				return []core.Value{core.NewList(sigs)}, nil
			}),
		}},
	}
}

// Body is the body word: the quoted body of the boru-defined word the
// calling program finds by the name it is given, or the atom `native` for
// a word written in Go.
func (s SelfKnowledge) Body() core.NativeFunc {
	return core.NativeFunc{
		Name: s.name("body"),
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString},
			Returns:    []*core.Type{core.TAny},
			BarrierPos: -1,
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
				name, err := args[0].AsConcreteString()
				if err != nil {
					return nil, err
				}
				fn := r.Lookup(name)
				if fn == nil {
					return nil, r.BoruError(s.Code, fmt.Sprintf("%s: no such word %q", s.op("body"), name), s.op("body"))
				}
				for _, sig := range fn.OwnSigs() {
					if len(sig.Body()) > 0 {
						body := core.NewList(slices.Clone(sig.Body()))
						core.SetQuoted(&body, true)
						return []core.Value{body}, nil
					}
				}
				return []core.Value{core.NewAtom("native")}, nil
			}),
		}},
	}
}

// typeLeavesToList renders types as a List of their leaf names, passing
// over a nil.
func typeLeavesToList(types []*core.Type) core.Value {
	out := make([]core.Value, 0, len(types))
	for _, t := range types {
		if t == nil {
			continue
		}
		out = append(out, core.NewString(t.Leaf()))
	}
	return core.NewList(out)
}

// stringsToList builds a List of Strings.
func stringsToList(ss []string) core.Value {
	out := make([]core.Value, len(ss))
	for i, s := range ss {
		out[i] = core.NewString(s)
	}
	return core.NewList(out)
}

// shapeCensus accumulates a structural census during a value walk. The
// walk counts its depth (w): a value nested past core.MaxValueDepth, or
// one that holds itself, stops it, and the census is refused (NUR535).
type shapeCensus struct {
	nodes, lists, maps, strings, scalars, maxDepth int
	w                                              core.ValueWalk
}

// walk counts v, depth levels down, and what it holds a level below it.
// It classifies a concrete value by kind with v.Is (Behavior.Match), so a
// string, list or map literal subtype (ProperString, whose parent is not
// exactly String) counts as its kind; a carrier or a bare type literal,
// which is not concrete though it shares the kind's parent, counts as a
// scalar and never reaches an accessor.
func (c *shapeCensus) walk(v core.Value, depth int) {
	c.nodes++
	if depth > c.maxDepth {
		c.maxDepth = depth
	}
	concrete := core.IsConcrete(&v)
	switch {
	case concrete && v.Is(core.TList):
		c.lists++
		if lst, lerr := core.AsList(v); lerr == nil && !lst.IsNil() {
			for _, e := range lst.Elems() {
				if !c.w.Enter() {
					return
				}
				c.walk(e, depth+1)
				c.w.Leave()
			}
		}
	case concrete && v.Is(core.TMap):
		c.maps++
		if m, merr := core.AsMap(v); merr == nil && m != nil {
			for _, k := range m.Keys() {
				if ev, has := m.Get(k); has {
					if !c.w.Enter() {
						return
					}
					c.walk(ev, depth+1)
					c.w.Leave()
				}
			}
		}
	case concrete && v.Is(core.TString):
		c.strings++
	default:
		c.scalars++
	}
}
