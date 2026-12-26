// Package bodymod builds a native module whose words are written in boru.
//
// Such a module is a body of boru source that its Go package carries
// (boru:cli, boru:sift and boru:vault-tui embed a .boru file; boru:test and
// boru:repl hold theirs in a constant). Importing the module runs the body
// on a registry of its own, its home, and the body's `export` calls make
// the module's namespaces: `export "Cli" {parse: cli-w-parse/v …}` exports
// Cli.parse, a function that runs on the home when it is called.
//
// The home holds the whole language a program has, so a body is written
// as a program is: it defines words, imports other modules and exports
// what it made. This package does not build that language; the host lends
// it ([Host]). The language layer (lang/go) lends its own: the registry it
// builds for a program's module, the words it installs, and the capability
// slots a module body inherits.
//
// A home runs code for the program that imported its module, so it is
// built for that program ([Host.NewRegistry] takes the importing
// registry): it holds the importer's policy and reaches what the importer
// reaches, and a word of the module does nothing the program's policy
// refuses the program. The body itself is the host's own text, and the
// modules it imports are its implementation: a host admits those imports
// whatever the importer's policy says of them ([Host.Loading]), while what
// the imported words do stays held to the policy.
//
// A body is parsed once, by the language's parser as it is, and run again
// for each import, so each importing registry has a home of its own. The
// body is its host's text and not a source a program hands over, so it is
// not read by an importer's parser: one that keeps a limit of its host's
// on a program's sources would refuse the module for that limit, and the
// one parse would hold the refusal for every registry that imported it
// afterwards.
package bodymod

import (
	"fmt"
	"sync"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// Host is what a module written in boru takes from its host: the language
// its body runs in.
type Host struct {
	// NewRegistry builds a module's home for parent, the importing
	// registry: a registry of the whole language, built as the host builds
	// the one a module body of parent's runs on — holding parent's policy
	// and the capabilities parent has, and none of its own (praxis/go's
	// loader.Host.Body builds one so). A home built without them runs the
	// module's words outside the program's policy. Its error refuses the
	// import.
	NewRegistry func(parent *core.Registry) (*core.Registry, error)
	// Install gives a home the language's words when the importing
	// registry's module configuration has no InitFunc of its own
	// (core.ModuleRegistry.InitFunc), which otherwise does. Nil installs
	// nothing.
	Install func(*core.Registry)
	// Inherited names the capability slots a home takes from its importer
	// when its module asks for them ([Module.Inherit]): the backends a
	// body reaches as the importing program does, such as the environment
	// or a terminal. A home whose module does not ask has none of them,
	// whatever NewRegistry gave it. It is read at each import. Nil names
	// none.
	Inherited func() []string
	// Loading is called with a home before its module's body runs, and
	// the function it answers is called when the run is over: the host's
	// bracket round the load of its own code. The language layer admits
	// the body's own imports with it (praxis.LibraryLoad), which the
	// importer's policy may refuse a program. Nil does nothing.
	Loading func(home *core.Registry) (done func())
}

// Module is a native module written in boru.
type Module struct {
	// Name is the module's name: `import "boru:<Name>"`. The module's
	// errors begin with it, and its coverage id is boru:<Name>.
	Name string
	// Body is the module's boru source. It runs on the module's home,
	// and its `export "<Namespace>" {…}` calls (a namespace may be an
	// atom too) make the module's exports: each value is resolved on the
	// home, so a word names the function, type or value the body bound
	// to it, and a function runs on the home when it is called.
	Body string
	// Cover tags the home as the coverage source boru:<Name> and
	// registers Body on the importing registry as its text, so a coverage
	// run (boru test --coverage) reports the body's rows as the importer
	// executed them.
	Cover bool
	// Inherit gives the home the importer's capability slots the host
	// names (Host.Inherited), before the language's words are installed:
	// a body that reads the environment, the terminal or a vault reads
	// the importing program's. Without it the home has none of those
	// slots.
	Inherit bool
	// Natives answers words written in Go that the home has beside the
	// language, registered after the language and before the body runs.
	// It is given the importing registry. Nil adds none.
	Natives func(parent *core.Registry) []core.NativeFunc

	once   sync.Once
	parsed []core.Value
	err    error
}

// Build makes the module for parent, the importing registry, on the
// language h lends: it builds the home for parent, gives it parent's
// streams, the hooks that observe parent's run, its parser, its base
// directory and its module configuration, installs the language, then the
// module's own words, and runs the body inside the host's bracket
// (Host.Loading). The descriptor carries the namespaces the body
// exported, a module ID drawn from parent's counter, and the home
// (core.ModuleDesc.Src), from which an import adopts the types the body
// exports.
//
// Build refuses an importer with no parser (the home reads what its words
// are handed with it), a body that does not parse, a home h cannot build
// and a body that fails as it runs.
func (m *Module) Build(h Host, parent *core.Registry) (core.ModuleDesc, error) {
	if parent.ParseFunc == nil {
		return core.ModuleDesc{}, fmt.Errorf("%s: parser not configured", m.Name)
	}
	m.once.Do(func() {
		// The parse is every importer's, so it is none's: parent's parser
		// may refuse what another's would read.
		m.parsed, m.err = parser.Parse(m.Body)
	})
	if m.err != nil {
		return core.ModuleDesc{}, fmt.Errorf("%s: parse preamble: %w", m.Name, m.err)
	}

	home, err := h.NewRegistry(parent)
	if err != nil {
		return core.ModuleDesc{}, fmt.Errorf("%s: init: %w", m.Name, err)
	}
	home.Output = parent.Output
	home.ErrOutput = parent.ErrOutput
	home.Input = parent.Input
	home.InheritObserveHooks(parent)
	if m.Cover {
		// The body's functions run on the home, so a coverage run
		// attributes the rows they execute to boru:<Name>; the source on
		// the importer is boru:test's denominator. Inert unless a
		// coverage hook is armed.
		ref := "boru:" + m.Name
		home.SetCoverID(ref)
		parent.RegisterCoverSource(ref, m.Body)
	}
	home.ParseFunc = parent.ParseFunc
	home.BaseDir = parent.BaseDir
	home.Modules.InheritConfig(parent.Modules)
	if h.Inherited != nil {
		// The slots ride into the home by pointer, so the body reaches the
		// backends the importing program does, as a file module's body
		// does (praxis/go/loader). A slot the module does not ask for, or
		// the importer has not, is not the home's: one the host's registry
		// came with would be a backend the program has not.
		for _, name := range h.Inherited() {
			if v, ok, gerr := parent.Capabilities.Get(name); m.Inherit && gerr == nil && ok {
				_ = home.Capabilities.Set(name, v)
				continue
			}
			_, _ = home.Capabilities.Delete(name)
		}
	}
	if home.Modules.InitFunc != nil {
		home.Modules.InitFunc(home)
	} else if h.Install != nil {
		h.Install(home)
	}
	if m.Natives != nil {
		for _, fn := range m.Natives(parent) {
			home.RegisterNativeFunc(fn)
		}
	}

	exports := map[string]*core.OrderedMap{}
	// The language's `export` (pure's module set) does nothing outside a
	// module's run; the home's collects instead. RegisterNativeFunc adds
	// signatures to a word that has some, and the language's would match
	// first, so it goes before the collector comes.
	home.Defs.Delete("export")
	home.RegisterNativeFunc(core.NativeFunc{
		Name: "export",
		Signatures: []core.Signature{
			{
				Args: []*core.Type{core.TAtom, core.TMap},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					name, _ := args[0].AsConcreteAtom()
					return nil, collect(m.Name, home, exports, name, args[1])
				}),
				Returns: []*core.Type{}, BarrierPos: -1,
			},
			{
				Args: []*core.Type{core.TString, core.TMap},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					name, _ := args[0].AsConcreteString()
					return nil, collect(m.Name, home, exports, name, args[1])
				}),
				Returns: []*core.Type{}, BarrierPos: -1,
			},
		},
	})

	loaded := func() {}
	if h.Loading != nil {
		loaded = h.Loading(home)
	}
	_, err = core.New(home).Run(m.parsed)
	loaded()
	if err != nil {
		return core.ModuleDesc{}, fmt.Errorf("%s: run preamble: %w", m.Name, err)
	}
	return core.ModuleDesc{
		Src:     home,
		ID:      parent.Modules.NextID(),
		Exports: exports,
	}, nil
}

// collect records the namespace name of exports as the map exported,
// each value resolved on home (resolve).
func collect(module string, home *core.Registry, exports map[string]*core.OrderedMap, name string, exported core.Value) error {
	if !core.IsConcrete(&exported) {
		return fmt.Errorf("%s/export: value must be a concrete map", module)
	}
	given, _ := core.AsMap(exported)
	resolved := core.NewOrderedMap()
	for _, key := range given.Keys() {
		v, _ := given.Get(key)
		resolved.Set(key, resolve(home, v))
	}
	exports[name] = resolved
	return nil
}

// resolve is what an exported value names on home: a function value
// homed there, so it runs on home when it is called; for a word, a string
// or an atom, the type body or the value home binds to that name, homed
// there when it is a function; anything else as it is.
func resolve(home *core.Registry, v core.Value) core.Value {
	if homed, isFn := core.HomeExportedFn(v, home); isFn {
		return homed
	}
	var name string
	switch {
	case core.IsWord(&v):
		w, _ := core.AsWord(&v)
		name = w.Name
	case v.Parent().ConformsTo(core.TString):
		name, _ = core.AsString(v)
	case core.IsAtom(v):
		name, _ = core.AsAtom(v)
	default:
		return v
	}
	if tv, ok := home.TopTypeBody(name); ok {
		homed, _ := core.HomeExportedFn(tv, home)
		return homed
	}
	if val, ok := home.Defs.Top(name); ok {
		homed, _ := core.HomeExportedFn(val, home)
		return homed
	}
	return v
}
