package model

import (
	"errors"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// boru:model resolves to the Model namespace: its five words in the order
// the module gives them, each a wrapper over its home's inner word with
// the word's own signature. Model.new over a Map answers a Model;
// Model.run, Model.start and Model.model over a Model answer a Map; and
// Model.stop over a Model answers nothing — an empty list of results,
// which the check pass reads as "answers nothing", where a nil one would
// read as unknown.
func TestExports(t *testing.T) {
	r := newRegistry(t)
	desc, err := Module().Resolve(r)
	if err != nil {
		t.Fatal(err)
	}
	if desc.Ref != owner || desc.Kind != "native" {
		t.Errorf("ref %q kind %q, want %s native", desc.Ref, desc.Kind, owner)
	}
	om, ok := desc.Exports["Model"]
	if !ok || len(desc.Exports) != 1 {
		t.Fatalf("exports %v, want Model alone", desc.Exports)
	}
	if got := om.Keys(); !slices.Equal(got, []string{"new", "run", "start", "model", "stop"}) {
		t.Fatalf("Model's words %v, want new run start model stop", got)
	}
	tModel := desc.Src.Types.Lookup("Model")
	if tModel == nil {
		v, _ := om.Get("new")
		fn, _ := core.FnDefCopy(v.Data())
		tModel = fn.Signatures[0].Returns[0]
	}
	want := map[string]struct {
		param   *core.Type
		returns []*core.Type
	}{
		"new":   {core.TMap, []*core.Type{tModel}},
		"run":   {tModel, []*core.Type{core.TMap}},
		"start": {tModel, []*core.Type{core.TMap}},
		"model": {tModel, []*core.Type{core.TMap}},
		"stop":  {tModel, []*core.Type{}},
	}
	for _, key := range om.Keys() {
		v, _ := om.Get(key)
		fn, ok := core.FnDefCopy(v.Data())
		if !ok {
			t.Fatalf("Model.%s is not a function: %v", key, v)
		}
		if fn.Name != "model-"+key || fn.Registry != desc.Src {
			t.Errorf("Model.%s wraps %q on %p, want model-%s on the module's home %p", key, fn.Name, fn.Registry, key, desc.Src)
		}
		if len(fn.Signatures) != 1 {
			t.Fatalf("Model.%s has %d signatures, want 1", key, len(fn.Signatures))
		}
		sig, w := fn.Signatures[0], want[key]
		if len(sig.Params) != 1 || !sig.Params[0].Type.Equal(w.param) {
			t.Errorf("Model.%s takes %v, want one %s", key, sig.Params, w.param.Name())
		}
		if sig.Returns == nil || len(sig.Returns) != len(w.returns) {
			t.Errorf("Model.%s answers %#v, want %v", key, sig.Returns, w.returns)
			continue
		}
		for i, rt := range w.returns {
			if !sig.Returns[i].Equal(rt) {
				t.Errorf("Model.%s answers %v, want %v", key, sig.Returns, w.returns)
			}
		}
		if sig.BarrierPos != -1 {
			t.Errorf("Model.%s's barrier is %d, want -1 (every argument forward)", key, sig.BarrierPos)
		}
	}
	// The home holds the module's words and nothing else: no core word.
	if desc.Src.IsBuiltinWord("size") || desc.Src.IsBuiltinWord("def") {
		t.Error("the module's home holds words besides its own")
	}
}

// The module mints Model on its own home, so the type is the module's: a
// program that imports it cannot extend a core word with a signature
// anchored on it (extend_owner), as it cannot on any other module's type.
// (Before the move the module's home was the language's whole default
// registry, whose mint owner is the program's, so a program could.) The
// home takes its type ids from the importing registry's counter, so a type
// the program mints after the import does not share Model's id.
func TestModelTypeIsTheModules(t *testing.T) {
	r, _ := memRegistry(t)
	run(t, r, imp+`def m (Model.new {src:'a: 1'})`)
	tM := run(t, r, `m`)[0].Parent()
	if tM.Name() != "Model" || tM.OwnerID() != owner {
		t.Fatalf("a model's type is %s, owned by %q; want Model, owned by %s", tM.Name(), tM.OwnerID(), owner)
	}
	tP := r.Types.MintType("After", core.TIdeal)
	if core.IDOf(tP) == core.IDOf(tM) {
		t.Errorf("a type minted after the import shares Model's id %q", core.IDOf(tM))
	}
	if other := r.Types.LookupByID(core.IDOf(tM)); other != nil && other != tM {
		t.Errorf("the importer's table holds %s under Model's id %q", other.Name(), core.IDOf(tM))
	}
	run(t, r, `def MT (typeof m)`)
	toks, err := parser.Parse(`[[x:MT] [Integer] [42]]`)
	if err != nil {
		t.Fatal(err)
	}
	lst, err := core.AsList(toks[0])
	if err != nil {
		t.Fatal(err)
	}
	info, err := core.ParseFnDef(r, lst.Elems())
	if err != nil {
		t.Fatal(err)
	}
	if !r.IsBuiltinWord("size") {
		t.Fatal("size is not a core word here, so this does not test an extension")
	}
	if err := core.InstallWordExtension(r, "size", info); err == nil || !strings.Contains(err.Error(), "extend_owner") {
		t.Errorf("extending size on Model: %v, want extend_owner", err)
	}
}

// A home the module cannot make fails its build, and the import with it:
// no half-built module is offered.
func TestBuildFailsWithItsHome(t *testing.T) {
	errHome := errors.New("home declined")
	orig := newHome
	newHome = func(string, ...core.NativeFunc) (*core.Registry, error) { return nil, errHome }
	t.Cleanup(func() { newHome = orig })
	r := newRegistry(t)
	if _, err := Module().Build(r); !errors.Is(err, errHome) {
		t.Errorf("build: %v, want the home's failure", err)
	}
	if err := errOf(t, r, imp); err == nil || !strings.Contains(err.Error(), "home declined") {
		t.Errorf("import: %v, want the home's failure", err)
	}
}
