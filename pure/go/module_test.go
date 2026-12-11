package pure

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// The module words' tests (module.go): module, export and the body runner,
// on registries of this package's sets alone. A module body runs on the
// registry the host's Modules.NewBody makes; here that is newPureBody, a
// registry of this package's sets again. lang's makes one of the whole
// language, and its tests (lang/go/native) cover what that registry
// inherits from the importer. The import forms' tests are in
// module_import_test.go.

// newPureBody is the Modules.NewBody the tests install: a registry of this
// package's sets, ready to run a module body.
func newPureBody(*core.Registry) (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	r.InitRootContext()
	if err := Register(r); err != nil {
		return nil, err
	}
	r.SetParseFunc(parser.Parse)
	r.MarkReady()
	return r, r.Err()
}

// modReg is opsReg with newPureBody as its Modules.NewBody.
func modReg(t *testing.T) *core.Registry {
	t.Helper()
	r := opsReg(t)
	r.Modules.NewBody = newPureBody
	return r
}

// modRender runs src on a fresh modReg and answers its result stack,
// rendered canonically, and its error.
func modRender(t *testing.T, src string) (string, error) {
	t.Helper()
	out, err := w9Run(t, modReg(t), src)
	return core.Canon(out), err
}

// boruCode is the code of the BoruError err holds, or "" when it holds
// none.
func boruCode(err error) string {
	var be *core.BoruError
	if errors.As(err, &be) {
		return be.Code
	}
	return ""
}

// exportsOf is the module m answers: its descriptor.
func exportsOf(t *testing.T, m core.Value) core.ModuleDesc {
	t.Helper()
	desc, ok := core.AsModuleDesc(m)
	if !ok {
		t.Fatalf("not a module: %v", m)
	}
	return desc
}

// ---- module -------------------------------------------------------------------

func TestModuleWordAnswersAModule(t *testing.T) {
	out, err := w9Run(t, modReg(t), `module [export "A" {x: 1} export "B" {y: 2}]`)
	if err != nil || len(out) != 1 {
		t.Fatalf("module = %v, %v; want one value", out, err)
	}
	if !out[0].Parent().Equal(core.TModule) {
		t.Fatalf("module answered %v, want a Module", out[0].Parent())
	}
	desc := exportsOf(t, out[0])
	if desc.Kind != "inline" || desc.Src == nil || desc.ID == "" {
		t.Errorf("module descriptor = kind %q, src %v, id %q", desc.Kind, desc.Src, desc.ID)
	}
	if len(desc.Exports) != 2 {
		t.Fatalf("module exports = %v, want A and B", desc.Exports)
	}
	if x, ok := desc.Exports["A"].Get("x"); !ok || mustI(x) != 1 {
		t.Errorf("A.x = %v, want 1", x)
	}

	// typeof names the kind.
	if got, err := modRender(t, `typeof (module [export "A" {x: 1}])`); err != nil || got != "Module" {
		t.Errorf("typeof module = %q, %v; want Module", got, err)
	}
}

func TestModuleWordRefusals(t *testing.T) {
	// A body that fails to run fails the module.
	_, err := modRender(t, `module [zz-undefined-word-xyz]`)
	if err == nil || !strings.HasPrefix(err.Error(), "module: ") || !strings.Contains(err.Error(), "zz-undefined-word-xyz") {
		t.Errorf("module body error = %v, want the body's error under 'module:'", err)
	}

	// A type literal where the body goes is refused, not run.
	r := modReg(t)
	if _, herr := moduleHandler([]core.Value{core.NewTypeLiteral(core.TList)}, nil, nil, r); herr == nil ||
		boruCode(herr) != "module_error" || !strings.Contains(herr.Error(), "concrete list") {
		t.Errorf("moduleHandler(type literal) = %v, want module_error 'concrete list'", herr)
	}
	// Dispatch refuses one too, without a panic.
	for _, src := range []string{`module List`, `import module List`, `import [A B] module List`, `import Bar/q module List`, `import List module [export "A" {x: 1}]`} {
		t.Run(src, func(t *testing.T) {
			defer func() {
				if rec := recover(); rec != nil {
					t.Fatalf("panic on %q: %v", src, rec)
				}
			}()
			if _, err := modRender(t, src); err == nil {
				t.Errorf("%s: no error", src)
			}
		})
	}
}

// Without a host's NewBody there is no registry to run a body on: the body
// is refused, and nothing runs.
func TestModuleBodyNeedsTheHostsRegistry(t *testing.T) {
	r := opsReg(t) // no Modules.NewBody
	_, err := RunModuleBody(r, []core.Value{core.NewWord("zz-never-run")})
	if boruCode(err) != "module_error" || !strings.Contains(err.Error(), "no registry to run a module body on") {
		t.Fatalf("RunModuleBody without NewBody = %v, want module_error", err)
	}
	if r.Modules.NextID() != "mod_1" {
		t.Error("a refused body must not draw a module ID")
	}

	// The words that run a body say so too.
	for _, src := range []string{`module [export "A" {x: 1}]`, `import module [export "A" {x: 1}]`} {
		if _, err := w9Run(t, opsReg(t), src); boruCode(err) != "module_error" {
			t.Errorf("%s without NewBody = %v, want module_error", src, err)
		}
	}

	// A NewBody that fails fails the body with its error.
	r2 := opsReg(t)
	r2.Modules.NewBody = func(*core.Registry) (*core.Registry, error) { return nil, errors.New("no body here") }
	if _, err := RunModuleBody(r2, nil); err == nil || err.Error() != "no body here" {
		t.Errorf("RunModuleBody with a failing NewBody = %v, want its error", err)
	}

	// The positive pair: with NewBody, the body runs.
	if _, err := RunModuleBody(modReg(t), nil); err != nil {
		t.Errorf("RunModuleBody with NewBody: %v", err)
	}
}

// What every body takes from its importer, whoever built its registry.
func TestModuleBodyInheritsFromItsImporter(t *testing.T) {
	parent := modReg(t)
	parent.BaseDir, parent.BaseFile, parent.Source = "/proj", "/proj/main.boru", "the source"
	parent.TCO.Disable = true
	inits := 0
	parent.Modules.InitFunc = func(*core.Registry) { inits++ }
	loader := &fakeLoader{}
	parent.Modules.Loader = loader

	desc, err := RunModuleBody(parent, nil)
	if err != nil {
		t.Fatal(err)
	}
	body := desc.Src
	if body == nil || body == parent {
		t.Fatalf("the body ran on %p, want a registry of its own (parent %p)", body, parent)
	}
	if body.BaseDir != "/proj" || body.BaseFile != "/proj/main.boru" || body.Source != "the source" {
		t.Errorf("the body's base = %q %q %q, want its importer's", body.BaseDir, body.BaseFile, body.Source)
	}
	if !body.TCO.Disable {
		t.Error("the TCO switch must follow module code")
	}
	if inits != 1 {
		t.Errorf("InitFunc ran %d times, want once", inits)
	}
	if body.Modules.NewBody == nil || body.Modules.Loader != core.ModuleLoader(loader) {
		t.Error("the body must inherit its importer's module configuration")
	}
	if body.Types.MintOwner != "module#"+desc.ID {
		t.Errorf("the body's mint owner = %q, want module#%s", body.Types.MintOwner, desc.ID)
	}
	if body.Check.ModelEffects {
		t.Error("a body run outside a check pass must not be modelled")
	}
}

// The streams and the hooks that observe a run are the host's to give a
// body (ADR-017: a pure word reaches neither). The body keeps what its
// host's NewBody gave it, in a run and in a check pass, and the module
// words give it none of the importer's.
func TestModuleBodyStreamsAreTheHosts(t *testing.T) {
	var out, errOut bytes.Buffer
	in := strings.NewReader("")
	hostBody := func(parent *core.Registry) (*core.Registry, error) {
		r, err := newPureBody(parent)
		if err != nil {
			return nil, err
		}
		r.Output, r.ErrOutput, r.Input = &out, &errOut, in
		return r, nil
	}
	for _, check := range []bool{false, true} {
		parent := opsReg(t)
		parent.Modules.NewBody = hostBody
		if check {
			t.Cleanup(parent.Check.Begin())
		}
		desc, err := RunModuleBody(parent, nil)
		if err != nil {
			t.Fatal(err)
		}
		body := desc.Src
		if body.Output != io.Writer(&out) || body.ErrOutput != io.Writer(&errOut) || body.Input != io.Reader(in) {
			t.Errorf("check pass %v: the body's streams are not the ones its host gave it", check)
		}
		if body.Check.ModelEffects != check {
			t.Errorf("check pass %v: the body's ModelEffects = %v", check, body.Check.ModelEffects)
		}
	}

	// The negative pair: a host that gives a body nothing of the
	// importer's gets nothing from the module words either.
	parent := modReg(t)
	parent.Output, parent.ErrOutput = &out, &errOut
	t.Cleanup(parent.ArmCoverageHook(func(string, int) {}))
	desc, err := RunModuleBody(parent, nil)
	if err != nil {
		t.Fatal(err)
	}
	if desc.Src.Output == parent.Output || desc.Src.ErrOutput == parent.ErrOutput {
		t.Error("the module words must not give a body its importer's streams")
	}
	if desc.Src.CoverageArmed() {
		t.Error("the module words must not give a body its importer's observe hooks")
	}
}

// A body run by a check pass runs for real, with its effects modelled, and
// the pass says so.
func TestModuleBodyInACheckPass(t *testing.T) {
	executed := func(r *core.Registry) []core.CheckDiagnostic {
		var ds []core.CheckDiagnostic
		for _, d := range r.Check.Diagnostics {
			if d.Code == "module_body_executed_in_check" {
				ds = append(ds, d)
			}
		}
		return ds
	}

	parent := modReg(t)
	t.Cleanup(parent.Check.Begin())
	desc, err := RunModuleBody(parent, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !desc.Src.Check.ModelEffects {
		t.Error("a body run by a check pass must have its effects modelled")
	}
	ds := executed(parent)
	if len(ds) != 1 || !strings.Contains(ds[0].Detail, "check executed an inline module body for real") {
		t.Fatalf("diagnostics = %+v, want one naming the inline body", ds)
	}
	// A file's body is named by its reference.
	if _, err := RunModuleBodyCover(parent, nil, "lib.boru", "export \"L\" {}"); err != nil {
		t.Fatal(err)
	}
	if ds = executed(parent); len(ds) != 2 || !strings.Contains(ds[1].Detail, "check executed lib.boru for real") {
		t.Errorf("diagnostics = %+v, want a second naming lib.boru", ds)
	}

	// An importer that models its effects without a check pass (a body
	// itself, importing) passes the modelling on, and reports nothing.
	modelled := modReg(t)
	modelled.Check.ModelEffects = true
	desc, err = RunModuleBody(modelled, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !desc.Src.Check.ModelEffects {
		t.Error("a modelled importer's body must be modelled")
	}
	if len(executed(modelled)) != 0 {
		t.Error("only a check pass reports a body it ran")
	}
}

// A coverage run tags the body of a file it imports, and only a coverage
// run does.
func TestModuleBodyCoverageTagging(t *testing.T) {
	parent := modReg(t)
	t.Cleanup(parent.ArmCoverageHook(func(string, int) {}))
	desc, err := RunModuleBodyCover(parent, nil, "cov.boru", "the text")
	if err != nil {
		t.Fatal(err)
	}
	if desc.Src.CoverID() != "cov.boru" {
		t.Errorf("the body's cover id = %q, want cov.boru", desc.Src.CoverID())
	}
	if src, ok := parent.CoverSource("cov.boru"); !ok || src != "the text" {
		t.Errorf("cover source = %q, %v; want the text", src, ok)
	}

	// Unarmed, a reference tags nothing.
	quiet := modReg(t)
	desc, err = RunModuleBodyCover(quiet, nil, "cov.boru", "the text")
	if err != nil {
		t.Fatal(err)
	}
	if desc.Src.CoverID() != "" {
		t.Errorf("an unarmed run tagged the body %q", desc.Src.CoverID())
	}
}

// ---- export inside a body -------------------------------------------------------

func TestModuleExportCollects(t *testing.T) {
	parent := modReg(t)
	t.Cleanup(parent.Check.Begin())
	om := core.NewOrderedMap()
	om.Set("v", core.NewInteger(7))
	om.Set("f", core.NewFunction(core.FnDefInfo{Name: "f"}))
	pending := len(parent.Check.PendingFnBodies)
	// Both name forms: an atom and a string.
	desc, err := RunModuleBody(parent, []core.Value{
		core.NewWord("export"), core.NewAtom("ns"), core.NewMap(om),
		core.NewWord("export"), core.NewString("NS2"), core.NewMap(core.NewOrderedMap()),
	})
	if err != nil {
		t.Fatal(err)
	}
	ns, ok := desc.Exports["ns"]
	if !ok || len(desc.Exports) != 2 {
		t.Fatalf("exports = %v, want ns and NS2", desc.Exports)
	}
	if v, _ := ns.Get("v"); mustI(v) != 7 {
		t.Errorf("ns.v = %v, want 7", v)
	}
	// An exported fn is homed in the body's registry, and queued for the
	// importing pass's body check (NUR128).
	f, _ := ns.Get("f")
	if fd, isFn := core.FnDefOf(f.Data()); !isFn || fd.Registry != desc.Src {
		t.Errorf("exported fn = %v, want it homed in the body's registry", f)
	}
	if len(parent.Check.PendingFnBodies) != pending+1 {
		t.Errorf("pending fn bodies = %d, want %d", len(parent.Check.PendingFnBodies), pending+1)
	}

	// A Map carrier satisfies dispatch but is not a map to export, under
	// either name form.
	for _, name := range []core.Value{core.NewAtom("ns"), core.NewString("ns")} {
		_, err := RunModuleBody(modReg(t), []core.Value{core.NewWord("export"), name, core.NewCarrier(core.TMap)})
		if boruCode(err) != "export_error" || !strings.Contains(err.Error(), "must be a concrete map") {
			t.Errorf("export %v <carrier> = %v, want export_error", name, err)
		}
	}
}

// ---- export at the top level ------------------------------------------------------

func TestExportAtTheTopLevelIsANoOp(t *testing.T) {
	got, err := modRender(t, `export "X" {a: 1}`)
	if err != nil || got != "" {
		t.Fatalf("top-level export = %q, %v; want no value", got, err)
	}
	got, err = modRender(t, `export X/q {a: 1}`)
	if err != nil || got != "" {
		t.Fatalf("top-level export (atom) = %q, %v; want no value", got, err)
	}
}

// In a check pass the no-op records the names it exports as used, so a
// standalone module file's public words are not reported unused.
func TestExportNoopRecordsUsesInACheckPass(t *testing.T) {
	r := modReg(t)
	t.Cleanup(r.Check.Begin())
	om := core.NewOrderedMap()
	om.Set("f", core.NewFunction(core.FnDefInfo{Name: "fcov"}))
	om.Set("anon", core.NewFunction(core.FnDefInfo{}))
	om.Set("w", core.NewWord("some-word"))
	om.Set("a", core.NewAtom("some-atom"))
	om.Set("s", core.NewString("some-name"))
	om.Set("c", core.NewCarrier(core.TString))
	om.Set("n", core.NewInteger(1))
	out, err := exportNoopHandler([]core.Value{core.NewString("M"), core.NewMap(om)}, nil, nil, r)
	if err != nil || out != nil {
		t.Fatalf("exportNoopHandler = %v, %v; want nothing", out, err)
	}
	for _, name := range []string{"fcov", "some-word", "some-atom", "some-name"} {
		if !r.Check.DefsUsed[name] {
			t.Errorf("%s was not recorded as used", name)
		}
	}
	if len(r.Check.DefsUsed) != 4 {
		t.Errorf("uses = %v, want only the four names", r.Check.DefsUsed)
	}

	// What it cannot read it passes over: a type literal, a value that is
	// not a map, too few arguments, no registry.
	for _, args := range [][]core.Value{
		{core.NewString("M"), core.NewTypeLiteral(core.TMap)},
		{core.NewString("x"), core.NewInteger(1)},
		{core.NewString("M")},
	} {
		if out, err := exportNoopHandler(args, nil, nil, r); err != nil || out != nil {
			t.Errorf("exportNoopHandler(%v) = %v, %v; want nothing", args, out, err)
		}
	}
	if out, err := exportNoopHandler([]core.Value{core.NewString("M"), core.NewMap(om)}, nil, nil, nil); err != nil || out != nil {
		t.Errorf("exportNoopHandler(no registry) = %v, %v; want nothing", out, err)
	}

	// Outside a check pass it records nothing.
	run := modReg(t)
	if _, err := exportNoopHandler([]core.Value{core.NewString("M"), core.NewMap(om)}, nil, nil, run); err != nil {
		t.Fatal(err)
	}
	if len(run.Check.DefsUsed) != 0 {
		t.Errorf("a run recorded uses %v", run.Check.DefsUsed)
	}
}

// ---- resolveModuleExport --------------------------------------------------------

func TestResolveModuleExport(t *testing.T) {
	r := modReg(t)
	homed := func(v core.Value, label string) {
		t.Helper()
		if fd, ok := core.FnDefOf(v.Data()); !ok || fd.Registry != r {
			t.Errorf("%s: %v, want a fn homed in the module's registry", label, v)
		}
	}

	// A fn value is homed in the module's registry.
	homed(resolveModuleExport(r, core.NewFunction(core.FnDefInfo{Name: "f0"})), "fn value")

	// A name resolves through the module's types, then its defs.
	r.Defs.PushType("T1", core.TInteger, core.NewFunction(core.FnDefInfo{Name: "T1"}))
	homed(resolveModuleExport(r, core.NewString("T1")), "type body")
	r.Defs.PushType("T3", core.TInteger, core.NewInteger(7))
	if got := resolveModuleExport(r, core.NewString("T3")); mustI(got) != 7 {
		t.Errorf("non-fn type body = %v, want 7", got)
	}
	r.Defs.Push("g1", core.NewFunction(core.FnDefInfo{Name: "g1"}))
	homed(resolveModuleExport(r, core.NewWord("g1")), "def (word)")
	r.Defs.Push("k", core.NewInteger(3))
	if got := resolveModuleExport(r, core.NewAtom("k")); mustI(got) != 3 {
		t.Errorf("def (atom) = %v, want 3", got)
	}

	// An unbound name, and a value that is not a name, are answered as
	// they are.
	if got := resolveModuleExport(r, core.NewAtom("unbound-atom-export")); !core.IsAtom(got) {
		t.Errorf("unbound atom = %v, want itself", got)
	}
	if got := resolveModuleExport(r, core.NewInteger(5)); mustI(got) != 5 {
		t.Errorf("integer = %v, want itself", got)
	}
}

func TestNewModuleNamespace(t *testing.T) {
	mod := core.NewModuleInstance(core.ModuleDesc{ID: "m"})
	empty := NewModuleNamespace("E", nil, mod)
	if f := ModuleNSFields(empty); f == nil || len(f.Keys()) != 0 {
		t.Errorf("a namespace over no fields = %v, want an empty one", empty)
	}
	if core.ModuleNSOf(empty) == nil || !empty.Parent().Equal(core.TMap) {
		t.Errorf("a namespace = %v, want a plain Map with the namespace facet", empty)
	}
	om := core.NewOrderedMap()
	om.Set("x", core.NewInteger(1))
	ns := NewModuleNamespace("N", om, mod)
	if f := ModuleNSFields(ns); f == nil || len(f.Keys()) != 1 {
		t.Errorf("namespace fields = %v, want x", f)
	}
}
