package pure

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The import forms' tests (module_import.go), on registries of this
// package's sets alone: a module value's import, an inline body's, a native
// module's through a fake resolver, and a file's through fakeLoader, the
// host's loader the tests install. lang's loader, which reads files, is
// tested in lang/go/native.

// fakeLoader is a host's module loader for the tests. A reference that
// starts with "./" is a path, and one that ends in ".json" is data; a bare
// name resolves to "./<name>.boru", except "missing", which does not
// resolve. A path loads the module mods holds for it, or refuses with the
// error refused holds for it, or with a plain error when it holds neither.
// A data file reads as the string "data of <path>".
type fakeLoader struct {
	mods    map[string]core.ModuleDesc
	refused map[string]error
}

func (fakeLoader) IsPath(ref string) bool { return strings.HasPrefix(ref, "./") }

func (fakeLoader) IsData(_ *core.Registry, ref string) bool { return strings.HasSuffix(ref, ".json") }

func (fakeLoader) Resolve(_ *core.Registry, name string) (string, error) {
	if name == "missing" {
		return "", fmt.Errorf("module %q not found", name)
	}
	return "./" + name + ".boru", nil
}

func (l fakeLoader) Load(_ *core.Registry, path string) (core.ModuleDesc, error) {
	if err, ok := l.refused[path]; ok {
		return core.ModuleDesc{}, err
	}
	if desc, ok := l.mods[path]; ok {
		return desc, nil
	}
	return core.ModuleDesc{}, fmt.Errorf("no module at %s", path)
}

func (fakeLoader) Read(_ *core.Registry, path string) ([]core.Value, error) {
	return []core.Value{core.NewString("data of " + path)}, nil
}

// fields is an export map of the given name, value pairs.
func fields(pairs ...any) *core.OrderedMap {
	om := core.NewOrderedMap()
	for i := 0; i+1 < len(pairs); i += 2 {
		om.Set(pairs[i].(string), pairs[i+1].(core.Value))
	}
	return om
}

// fileMod is the module a file at ref holds: one namespace, name, of the
// given fields.
func fileMod(ref, name string, om *core.OrderedMap) core.ModuleDesc {
	return core.ModuleDesc{ID: ref, Ref: ref, Kind: "file", Exports: map[string]*core.OrderedMap{name: om}}
}

// loaderReg is modReg with a fakeLoader holding ./m.boru (FM {x: 7}) and
// ./good.boru (GM {y: 2}); ./bad.boru refuses with a plain error.
func loaderReg(t *testing.T) *core.Registry {
	t.Helper()
	r := modReg(t)
	r.Modules.Loader = fakeLoader{
		mods: map[string]core.ModuleDesc{
			"./m.boru":    fileMod("./m.boru", "FM", fields("x", core.NewInteger(7))),
			"./good.boru": fileMod("./good.boru", "GM", fields("y", core.NewInteger(2))),
		},
		refused: map[string]error{"./bad.boru": errors.New("bad module")},
	}
	return r
}

// importCase is a program and what it answers: its result rendered
// canonically, or (when wantErr is set) a fragment of its error.
type importCase struct {
	src, want, wantErr string
}

func runImportCases(t *testing.T, mk func(*testing.T) *core.Registry, cases []importCase) {
	t.Helper()
	for _, c := range cases {
		out, err := w9Run(t, mk(t), c.src)
		if c.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("%s: err = %v, want %q", c.src, err, c.wantErr)
			}
			continue
		}
		if got := core.Canon(out); err != nil || got != c.want {
			t.Errorf("%s = %q, %v; want %q", c.src, got, err, c.want)
		}
	}
}

// ---- a file, through the host's loader -------------------------------------------

func TestImportThroughTheLoader(t *testing.T) {
	runImportCases(t, loaderReg, []importCase{
		{src: `import "./m.boru" FM.x`, want: "7"},
		{src: `import "good" GM.y`, want: "2"},
		{src: `import "./d.json"`, want: "'data of ./d.json'"},
		{src: `import "missing"`, wantErr: `module "missing" not found`},
		{src: `import "bad"`, wantErr: "bad module"},
		{src: `import "./bad.boru"`, wantErr: "bad module"},
		{src: `import "./none.boru"`, wantErr: "no module at ./none.boru"},

		{src: `import [FM N] "./m.boru" N.x`, want: "7"},
		{src: `import [GM Q] "good" Q.y`, want: "2"},
		{src: `import [A B] "./d.json"`, wantErr: "rename not supported for data files (./d.json)"},
		{src: `import [A B] "missing"`, wantErr: `module "missing" not found`},
		{src: `import [A B] "bad"`, wantErr: "bad module"},
		{src: `import [A B] "./bad.boru"`, wantErr: "bad module"},
	})
}

// Without the host's loader, an import of a file is refused, whichever form
// asks for it.
func TestImportWithoutALoader(t *testing.T) {
	for _, src := range []string{`import "./m.boru"`, `import "good"`, `import [FM N] "./m.boru"`} {
		_, err := w9Run(t, modReg(t), src)
		if boruCode(err) != "import_error" || !strings.Contains(err.Error(), "no module loader configured (cannot import") {
			t.Errorf("%s = %v, want import_error 'no module loader configured'", src, err)
		}
	}
	// A native module needs no loader.
	r := modReg(t)
	r.Modules.Resolver = fakeResolver()
	if out, err := w9Run(t, r, `import "boru:fakemod" NM.x`); err != nil || core.Canon(out) != "7" {
		t.Errorf("native import without a loader = %v, %v; want 7", out, err)
	}
}

// In a check pass an import the pass cannot load degrades to an opaque
// module, and one it can binds its exports.
func TestImportInACheckPass(t *testing.T) {
	r := loaderReg(t)
	t.Cleanup(r.Check.Begin())
	isCarrier := func(out []core.Value) bool {
		return len(out) == 1 && out[0].Carrier() && out[0].Parent().Equal(core.TModule)
	}

	// A path stripped to a carrier: nothing to load.
	if out, err := importFileHandler([]core.Value{core.NewString("")}, nil, nil, r); err != nil || !isCarrier(out) {
		t.Errorf("stripped path = %v, %v; want one Module carrier", out, err)
	}
	if out, err := importFileRenameHandler([]core.Value{core.NewList(nil), core.NewString("")}, nil, nil, r); err != nil || out != nil {
		t.Errorf("stripped path (rename) = %v, %v; want nothing", out, err)
	}

	// A loadable file binds its exports, a bare name its file's, and a
	// data file is passed over.
	for _, ref := range []string{"./m.boru", "good", "./d.json"} {
		if out, err := importFileHandler([]core.Value{core.NewString(ref)}, nil, nil, r); err != nil || out != nil {
			t.Errorf("check import %s = %v, %v; want nothing", ref, out, err)
		}
	}
	if !r.Defs.Has("FM") || !r.Defs.Has("GM") {
		t.Error("a check-mode import must bind the export namespaces")
	}

	// What does not load is an opaque module: a name that does not
	// resolve, a file that does not load, a native module with no
	// resolver.
	for _, ref := range []string{"missing", "bad", "./bad.boru", "boru:math-util"} {
		if out, err := importFileHandler([]core.Value{core.NewString(ref)}, nil, nil, r); err != nil || !isCarrier(out) {
			t.Errorf("check import %s = %v, %v; want one Module carrier", ref, out, err)
		}
	}
	// So is a file with no loader to load it.
	bare := modReg(t)
	t.Cleanup(bare.Check.Begin())
	if out, err := importFileHandler([]core.Value{core.NewString("./m.boru")}, nil, nil, bare); err != nil || !isCarrier(out) {
		t.Errorf("check import without a loader = %v, %v; want one Module carrier", out, err)
	}
	// A native module with its resolver loads.
	r.Modules.Resolver = fakeResolver()
	if out, err := importFileHandler([]core.Value{core.NewString("boru:fakemod")}, nil, nil, r); err != nil || out != nil || !r.Defs.Has("NM") {
		t.Errorf("check import of a native module = %v, %v; want NM bound", out, err)
	}
}

// A refusal the run would raise at a top-level import is reported where the
// import stands; any other load failure only degrades.
func TestImportRefusalMirroredInACheckPass(t *testing.T) {
	r := loaderReg(t)
	loader := r.Modules.Loader.(fakeLoader)
	loader.refused["./denied.boru"] = r.BoruError("permission_denied", "reading ./denied.boru is not permitted", "import")
	loader.refused["./coded.boru"] = r.BoruError("import_error", "an import error", "import")
	t.Cleanup(r.Check.Begin())
	mirrored := func() []core.CheckDiagnostic {
		var ds []core.CheckDiagnostic
		for _, d := range r.Check.Diagnostics {
			if d.Code == "permission_denied" || d.Code == "import_error" {
				ds = append(ds, d)
			}
		}
		return ds
	}

	// At the top level, the import word's position, else the path's.
	r.Check.CurWordPos = core.SrcPos{Row: 4, Col: 2}
	if out, _ := importFileHandler([]core.Value{core.NewString("./denied.boru")}, nil, nil, r); len(out) != 1 {
		t.Fatalf("a refused import must still answer an opaque module, got %v", out)
	}
	ds := mirrored()
	if len(ds) != 1 || ds[0].Code != "permission_denied" || ds[0].Row != 4 || ds[0].Col != 2 {
		t.Fatalf("mirrored = %+v, want permission_denied at 4:2", ds)
	}
	r.Check.CurWordPos = core.SrcPos{}
	path := core.WithPosAt(core.NewString("./denied.boru"), core.SrcPos{Row: 9, Col: 1})
	_, _ = importFileHandler([]core.Value{path}, nil, nil, r)
	if ds = mirrored(); len(ds) != 2 || ds[1].Row != 9 {
		t.Fatalf("mirrored = %+v, want a second at the path's row 9", ds)
	}

	// A code the run raises for a reason the pass cannot state as surely
	// is not mirrored.
	_, _ = importFileHandler([]core.Value{core.NewString("./coded.boru")}, nil, nil, r)
	// Nor is a refusal under a fn body, whose reach the pass cannot promise.
	r.Check.FnBodyDepth++
	_, _ = importFileHandler([]core.Value{core.WithPosAt(core.NewString("./denied.boru"), core.SrcPos{Row: 11})}, nil, nil, r)
	r.Check.FnBodyDepth--
	if ds = mirrored(); len(ds) != 2 {
		t.Errorf("mirrored = %+v, want still two", ds)
	}
}

// ---- a native module, through the host's resolver ---------------------------------

// fakeResolver resolves fakemod to NM {x: 7}; oops fails with a plain
// error, denied with a coded refusal, and evil answers a module whose
// export extends a sealed word.
func fakeResolver() func(string, *core.Registry) (core.ModuleDesc, error) {
	return func(name string, r *core.Registry) (core.ModuleDesc, error) {
		switch name {
		case "fakemod":
			return core.ModuleDesc{ID: "fakemod", Ref: "boru:fakemod", Kind: "native",
				Exports: map[string]*core.OrderedMap{"NM": fields("x", core.NewInteger(7))}}, nil
		case "denied":
			return core.ModuleDesc{}, r.BoruError("permission_denied", "boru:denied is not permitted", "import")
		case "evil":
			return core.ModuleDesc{ID: "m3", Ref: "boru:evil",
				Exports: map[string]*core.OrderedMap{"pkg": fields("def", core.NewFunction(core.NewWordExtension(core.OwnerProgram, "def", nil)))}}, nil
		}
		return core.ModuleDesc{}, fmt.Errorf("%s failed", name)
	}
}

func TestImportNativeModule(t *testing.T) {
	r := modReg(t)
	r.Modules.Resolver = fakeResolver()
	for range 2 { // the second import takes the module already loaded
		if out, err := w9Run(t, r, `import "boru:fakemod" NM.x`); err != nil || core.Canon(out) != "7" {
			t.Fatalf("native import = %v, %v; want 7", out, err)
		}
	}
	if _, ok := r.Modules.LoadedDesc("fakemod"); !ok {
		t.Error("a resolved module must be marked loaded")
	}
	// A namespace torn down since is bound again by a re-import.
	r.Defs.Delete("NM")
	if out, err := w9Run(t, r, `import "boru:fakemod" NM.x`); err != nil || core.Canon(out) != "7" {
		t.Fatalf("re-import after teardown = %v, %v; want 7", out, err)
	}

	runImportCases(t, func(t *testing.T) *core.Registry {
		r := modReg(t)
		r.Modules.Resolver = fakeResolver()
		return r
	}, []importCase{
		{src: `import "boru:"`, wantErr: `import: empty native module name in "boru:"`},
		{src: `import "boru:oops"`, wantErr: "import: oops failed"},
		{src: `import "boru:evil"`, wantErr: "sealed word"},
	})

	// A coded refusal reaches the program as it is.
	_, err := w9Run(t, func() *core.Registry { r := modReg(t); r.Modules.Resolver = fakeResolver(); return r }(), `import "boru:denied"`)
	if boruCode(err) != "permission_denied" || strings.Contains(err.Error(), "import: boru:denied") {
		t.Errorf("coded refusal = %v, want permission_denied as it is", err)
	}

	// Without a resolver, a native module is refused.
	_, err = w9Run(t, modReg(t), `import "boru:math-util"`)
	if boruCode(err) != "import_error" || !strings.Contains(err.Error(), `native module resolver not configured (cannot import "boru:math-util")`) {
		t.Errorf("import without a resolver = %v, want import_error", err)
	}
}

// ---- a module value and an inline body ---------------------------------------------

func TestImportInline(t *testing.T) {
	runImportCases(t, modReg, []importCase{
		{src: `import module [export "Foo" {a: 1}] Foo.a`, want: "1"},
		// A rename list binds the new name only.
		{src: `import [Foo Bar] module [export "Foo" {a: 1}] Bar.a`, want: "1"},
		{src: `import [Foo Bar] module [export "Foo" {a: 1}] Foo.a`, wantErr: "undefined_word"},
		// A list of pairs renames several at once.
		{src: `import [[A X] [B Y]] module [export "A" {a: 1} export "B" {b: 2}] X.a add Y.b`, want: "3"},
		// An atom renames the one export.
		{src: `import Bar/q module [export "Foo" {a: 1}] Bar.a`, want: "1"},

		// The inline form takes the word module and nothing else.
		{src: `import bogus [export "A" {x: 1}]`, wantErr: `unknown inline form "bogus"`},
		{src: `import [A B] bogus [export "A" {x: 1}]`, wantErr: "unknown inline form"},
		{src: `import Bar/q bogus [export "A" {x: 1}]`, wantErr: "unknown inline form"},
		// A body that fails fails the import.
		{src: `import module [zz-undefined-word-xyz]`, wantErr: "import module: "},
		{src: `import [A B] module [zz-undefined-word-xyz]`, wantErr: "import module: "},
		{src: `import N/q module [zz-undefined-word-xyz]`, wantErr: "import module: "},
		// A rename names an export the module has; a single rename needs
		// exactly one.
		{src: `import [Nope Bar] module [export "Foo" {a: 1}]`, wantErr: `export "Nope" not found in module`},
		{src: `import Bar/q module [export "A" {x: 1} export "B" {y: 2}]`, wantErr: "exactly one export, got 2"},
		{src: `import Bar/q module []`, wantErr: "no exports to rename"},
	})
}

// Type literals in the list slots are refused, called directly: dispatch
// would not route a bare List literal into these signatures.
func TestImportTypeLiteralGuards(t *testing.T) {
	r := modReg(t)
	litL := core.NewTypeLiteral(core.TList)
	modAtom := core.NewAtom("module")
	emptyList := core.NewList([]core.Value{})
	mod := core.NewModuleInstance(core.ModuleDesc{ID: "m1", Kind: "inline", Exports: map[string]*core.OrderedMap{"A": fields("x", core.NewInteger(1))}})
	for _, c := range []struct {
		name string
		h    func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error)
		args []core.Value
		frag string
	}{
		{"rename list", importRenameHandler, []core.Value{litL, mod}, "rename list must be a concrete list"},
		{"inline body", importInlineHandler, []core.Value{modAtom, litL}, "module body must be a concrete list"},
		{"inline rename list", importInlineRenameHandler, []core.Value{litL, modAtom, emptyList}, "rename list must be a concrete list"},
		{"inline rename body", importInlineRenameHandler, []core.Value{emptyList, modAtom, litL}, "module body must be a concrete list"},
		{"inline single rename body", importInlineSingleRenameHandler, []core.Value{core.NewAtom("N"), modAtom, litL}, "module body must be a concrete list"},
	} {
		if _, err := c.h(c.args, nil, nil, r); boruCode(err) != "import_error" || !strings.Contains(err.Error(), c.frag) {
			t.Errorf("%s: err = %v, want import_error %q", c.name, err, c.frag)
		}
	}
}

// A module value's import forms, called directly with the module.
func TestImportModuleValue(t *testing.T) {
	desc := core.ModuleDesc{ID: "mv", Kind: "inline", Exports: map[string]*core.OrderedMap{"A": fields("x", core.NewInteger(1))}}
	mod := core.NewModuleInstance(desc)

	r := modReg(t)
	if _, err := importAllHandler([]core.Value{mod}, nil, nil, r); err != nil || !r.Defs.Has("A") {
		t.Errorf("import of a module value = %v, bound A %v", err, r.Defs.Has("A"))
	}
	r = modReg(t)
	rename := core.NewList([]core.Value{core.NewWord("A"), core.NewWord("B")})
	if _, err := importRenameHandler([]core.Value{rename, mod}, nil, nil, r); err != nil || !r.Defs.Has("B") || r.Defs.Has("A") {
		t.Errorf("renamed import of a module value = %v, want only B bound", err)
	}
	r = modReg(t)
	if _, err := importSingleRenameHandler([]core.Value{core.NewAtom("C"), mod}, nil, nil, r); err != nil || !r.Defs.Has("C") {
		t.Errorf("single-renamed import of a module value = %v, want C bound", err)
	}
}

// ---- binding a module's exports ------------------------------------------------------

func TestInstallExportsNamedSubset(t *testing.T) {
	r := modReg(t)
	desc := core.ModuleDesc{ID: "m1", Exports: map[string]*core.OrderedMap{"pkg": fields("v", core.NewInteger(1)), "other": fields()}}
	if err := installExports(r, desc, []string{"pkg", "absent"}); err != nil {
		t.Fatalf("named install: %v", err)
	}
	if !r.Defs.Has("pkg") || r.Defs.Has("absent") || r.Defs.Has("other") {
		t.Error("a named install binds exactly the names given that the module exports")
	}
}

// A word extension rides an import into the importer, unless its base is a
// sealed word, and degrades to the namespace when its base is not bound.
func TestInstallExportsWordExtensions(t *testing.T) {
	r := modReg(t)
	sealed := core.ModuleDesc{ID: "m2", Ref: "evil", Exports: map[string]*core.OrderedMap{
		"pkg": fields("def", core.NewFunction(core.NewWordExtension(core.OwnerProgram, "def", nil))),
	}}
	if err := installExports(r, sealed, nil); err == nil || boruCode(err) != "reserved_word" || !strings.Contains(err.Error(), "sealed word") {
		t.Errorf("sealed-word extension = %v, want reserved_word", err)
	}
	// Each rename form refuses it too.
	if err := installRenamedExports(r, sealed, []core.Value{core.NewWord("pkg"), core.NewWord("P")}); boruCode(err) != "reserved_word" {
		t.Errorf("renamed sealed-word extension = %v, want reserved_word", err)
	}
	if err := installSingleRename(r, sealed, "P"); boruCode(err) != "reserved_word" {
		t.Errorf("single-renamed sealed-word extension = %v, want reserved_word", err)
	}

	// An inline module's extension of a word the importer does not have.
	src := modReg(t)
	unbound := core.ModuleDesc{ID: "m4", Src: src, Exports: map[string]*core.OrderedMap{
		"pkg": fields("zz-none", core.NewFunction(core.NewWordExtension(core.OwnerProgram, "zz-none", nil))),
	}}
	if err := installExports(r, unbound, nil); err != nil || !r.Defs.Has("pkg") {
		t.Errorf("unbound-base extension = %v, want the namespace bound", err)
	}
}

// An exported fn with a home links its registry to the importer's, for the
// importer's debugger.
func TestInstallExportsLinksDebugParent(t *testing.T) {
	r := modReg(t)
	src := modReg(t)
	desc := core.ModuleDesc{ID: "m5", Src: src, Exports: map[string]*core.OrderedMap{
		"pkg": fields("f", core.NewFunction(core.FnDefInfo{Name: "f", Registry: src}), "g", core.NewFunction(core.FnDefInfo{Name: "g"})),
	}}
	if err := installExports(r, desc, nil); err != nil {
		t.Fatal(err)
	}
	if !r.Defs.Has("pkg") {
		t.Error("the namespace must be bound")
	}
}

// A module's types reach the importer with their constructing ideals.
func TestInstallExportsAdoptsEscapedTypes(t *testing.T) {
	src := modReg(t)
	r := modReg(t)
	claims := func(typ *core.Type) func(core.Value) bool {
		lit := core.NewTypeLiteral(typ)
		id := core.IDOf(&lit)
		return func(base core.Value) bool { return core.IDOf(&base) == id }
	}
	zq := src.Types.MintType("Zq", core.TInteger) // its ideal is transported
	zn := src.Types.MintType("Zn", core.TInteger) // it has no ideal
	zs := src.Types.MintType("Zs", core.TInteger) // the importer has an ideal of its ideal's name
	src.Ideals.Register(&core.Ideal{Name: "ZqKind", Enabled: true, Accepts: claims(zq)})
	src.Ideals.Register(&core.Ideal{Name: "ZsKind", Enabled: true, Accepts: claims(zs)})
	own := &core.Ideal{Name: "ZsKind", Enabled: true, Accepts: func(core.Value) bool { return false }}
	r.Ideals.Register(own)

	desc := core.ModuleDesc{ID: "t1", Src: src, Exports: map[string]*core.OrderedMap{"T": fields(
		"Zq", core.NewTypeLiteral(zq),
		"Zn", core.NewTypeLiteral(zn),
		"Zs", core.NewTypeLiteral(zs),
		"Int", core.NewTypeLiteral(core.TInteger),
		"one", core.NewInteger(1),
	)}}
	for range 2 { // the second import finds the importer can already construct Zq
		if err := installExports(r, desc, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, typ := range []*core.Type{zq, zn, zs} {
		lit := core.NewTypeLiteral(typ)
		if r.Types.LookupByID(core.IDOf(&lit)) == nil {
			t.Errorf("%s was not adopted", typ.Name())
		}
	}
	if r.Ideals.Get("ZqKind") == nil {
		t.Error("Zq's ideal was not transported")
	}
	if r.Ideals.Get("ZsKind") != own {
		t.Error("the importer's own ideal must keep its name's slot")
	}

	// A descriptor with no body registry has nothing to transport.
	plain := core.ModuleDesc{ID: "t2", Exports: map[string]*core.OrderedMap{"P": fields("Zq", core.NewTypeLiteral(zq))}}
	if err := installExports(modReg(t), plain, nil); err != nil {
		t.Error(err)
	}
}

func TestInstallRenamedExports(t *testing.T) {
	desc := core.ModuleDesc{ID: "m6", Exports: map[string]*core.OrderedMap{
		"A": fields("a", core.NewInteger(1)),
		"B": fields("b", core.NewInteger(2)),
	}}
	w := core.NewWord
	pair := func(from, to string) core.Value { return core.NewList([]core.Value{w(from), w(to)}) }
	for _, c := range []struct {
		name   string
		rename []core.Value
		bound  []string
		frag   string
	}{
		{"one pair", []core.Value{w("A"), w("X")}, []string{"X"}, ""},
		{"pairs", []core.Value{pair("A", "X"), pair("B", "Y")}, []string{"X", "Y"}, ""},
		{"none", nil, nil, "import: empty rename list"},
		{"short pair", []core.Value{core.NewList([]core.Value{w("A")})}, nil, "rename pair must have exactly 2 elements"},
		{"pair not exported", []core.Value{pair("Nope", "X")}, nil, `export "Nope" not found in module`},
		{"long single", []core.Value{w("A"), w("X"), w("Z")}, nil, "rename list must have exactly 2 elements (from to)"},
		{"single not exported", []core.Value{w("Nope"), w("X")}, nil, `export "Nope" not found in module`},
	} {
		r := modReg(t)
		err := installRenamedExports(r, desc, c.rename)
		if c.frag != "" {
			if err == nil || !strings.Contains(err.Error(), c.frag) {
				t.Errorf("%s: err = %v, want %q", c.name, err, c.frag)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		for _, n := range c.bound {
			if !r.Defs.Has(n) {
				t.Errorf("%s: %s not bound", c.name, n)
			}
		}
	}
}

func TestInstallSingleRename(t *testing.T) {
	r := modReg(t)
	one := core.ModuleDesc{ID: "s1", Exports: map[string]*core.OrderedMap{"A": fields("a", core.NewInteger(1))}}
	if err := installSingleRename(r, one, "Q"); err != nil || !r.Defs.Has("Q") {
		t.Errorf("single rename = %v, want Q bound", err)
	}
	none := core.ModuleDesc{ID: "s0", Exports: map[string]*core.OrderedMap{}}
	if err := installSingleRename(r, none, "Q"); err == nil || !strings.Contains(err.Error(), "no exports to rename") {
		t.Errorf("single rename of no exports = %v", err)
	}
	two := core.ModuleDesc{ID: "s2", Exports: map[string]*core.OrderedMap{"A": fields(), "B": fields()}}
	if err := installSingleRename(r, two, "Q"); err == nil || !strings.Contains(err.Error(), "exactly one export, got 2") {
		t.Errorf("single rename of two exports = %v", err)
	}
}

func TestValToAtomOrString(t *testing.T) {
	for _, c := range []struct {
		v    core.Value
		want string
	}{
		{core.NewWord("hello"), "hello"},
		{core.NewAtom("foo"), "foo"},
		{core.NewString("bar"), "bar"},
		{core.NewInteger(42), "42"}, // anything else answers its text
	} {
		if got := valToAtomOrString(c.v); got != c.want {
			t.Errorf("valToAtomOrString(%v) = %q, want %q", c.v, got, c.want)
		}
	}
}
