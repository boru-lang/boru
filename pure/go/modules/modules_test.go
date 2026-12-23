package modules

import (
	"errors"
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// All holds the eleven pure native modules in name order, each documented
// and binding the one namespace its import names; the slice is the
// caller's to keep.
func TestAll(t *testing.T) {
	want := []struct{ name, namespace string }{
		{"array-util", "ArrayUtil"},
		{"bin-util", "BinUtil"},
		{"fmt", "Fmt"},
		{"fn-util", "FnUtil"},
		{"logic-util", "LogicUtil"},
		{"math-util", "MathUtil"},
		{"matrix-util", "MatrixUtil"},
		{"report", "Report"},
		{"scry", "Scry"},
		{"string-util", "StringUtil"},
		{"type-util", "TypeUtil"},
	}
	all := All()
	if len(all) != len(want) {
		t.Fatalf("All() holds %d modules, want %d", len(all), len(want))
	}
	r := testRegistry(t)
	resolve := pure.NativeResolver(all...)
	for i, m := range all {
		if m.Name != want[i].name {
			t.Errorf("All()[%d] is %s, want %s", i, m.Name, want[i].name)
			continue
		}
		if len(m.Docs) == 0 || len(m.Examples) == 0 {
			t.Errorf("%s: %d docs and %d examples, want some of each", m.Name, len(m.Docs), len(m.Examples))
		}
		desc, err := resolve(m.Name, r)
		if err != nil {
			t.Errorf("%s: %v", m.Name, err)
			continue
		}
		if got := slices.Sorted(maps.Keys(desc.Exports)); !slices.Equal(got, []string{want[i].namespace}) {
			t.Errorf("%s exports %v, want [%s]", m.Name, got, want[i].namespace)
		}
	}
	all[0] = pure.NativeModule{}
	if All()[0].Name != "array-util" {
		t.Error("a write to the slice All returned reached the next call's")
	}
	for i, mk := range []func() pure.NativeModule{ArrayUtil, BinUtil, Fmt, FnUtil, LogicUtil, MathUtil, MatrixUtil, Report, Scry, StringUtil, TypeUtil} {
		m := mk()
		if m.Name != want[i].name {
			t.Errorf("function %d makes %s, want %s", i, m.Name, want[i].name)
			continue
		}
		clear(m.Docs)
		if len(mk().Docs) == 0 {
			t.Errorf("%s: clearing one call's docs reached the next call's", m.Name)
		}
	}
}

// A module the language holds elsewhere is none of these: lang's resolver
// answers it, this one refuses it.
func TestAllHoldsNoOtherModule(t *testing.T) {
	r := testRegistry(t)
	resolve := pure.NativeResolver(All()...)
	for _, name := range []string{"io", "time-util", "math", "net"} {
		if _, err := resolve(name, r); err == nil || !strings.Contains(err.Error(), "unknown native module: boru:"+name) {
			t.Errorf("%s: %v, want the resolver's refusal", name, err)
		}
	}
}

// The package builds no table when it initialises: every table a module
// needs is built by a function its own function reaches, so a host links
// the modules it names and no others. A package variable is built at
// initialisation, whichever modules the host offers, and keeps linked all
// it reaches.
func TestNoPackageVariables(t *testing.T) {
	vars, err := packageVariables(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vars {
		t.Errorf("%s: a package variable; build it in a function, so a host that does not offer its module does not link it", v)
	}
}

// packageVariables finds each package-level variable the non-test Go files
// in dir declare, as "file:line name". A blank one (`var _ I = T{}`, an
// assertion that builds nothing) is not one.
func packageVariables(dir string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var vars []string
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := goparser.ParseFile(fset, path, nil, goparser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.VAR {
				continue
			}
			for _, spec := range g.Specs {
				for _, n := range spec.(*ast.ValueSpec).Names {
					if n.Name != "_" {
						p := fset.Position(n.Pos())
						vars = append(vars, fmt.Sprintf("%s:%d %s", filepath.Base(p.Filename), p.Line, n.Name))
					}
				}
			}
		}
	}
	return vars, nil
}

// packageVariables sees a package variable declared alone and in a group,
// and passes over a blank assertion, a function's local and a test file's;
// a file that does not parse is an error.
func TestPackageVariables(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.go", "package m\n\nimport \"fmt\"\n\nvar table = []int{1}\n\nvar (\n\tdocs = map[string]string{}\n\t_    fmt.Stringer = nil\n)\n\nfunc f() []int {\n\tvar local = []int{2}\n\treturn local\n}\n")
	write("a_test.go", "package m\n\nvar fixture = 1\n")
	got, err := packageVariables(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.go:5 table", "a.go:8 docs"}; !slices.Equal(got, want) {
		t.Errorf("packageVariables = %q, want %q", got, want)
	}
	write("b.go", "package m\n\nvar = 1\n")
	if _, err := packageVariables(dir); err == nil {
		t.Error("a file that does not parse: no error")
	}
}

// Every function a module exports carries its provenance and a summary
// for `describe`, and its docs and examples hold nothing stale or broken
// (docProblems): the ratchet lang's TestModuleExportDocs and
// TestModuleExamples keep for its own modules.
func TestDocsAndExamples(t *testing.T) {
	r := testRegistry(t)
	for _, m := range All() {
		problems, err := docProblems(m, r)
		if err != nil {
			t.Errorf("%s: %v", m.Name, err)
		}
		for _, p := range problems {
			t.Errorf("%s: %s", m.Name, p)
		}
	}
}

// docProblems names each rule a module breaks, in order, and answers a
// module that does not build with its error.
func TestDocProblems(t *testing.T) {
	r := testRegistry(t)
	got, err := docProblems(badDocsModule(), r)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		`Bad.v: provenance boru:other Bad, want boru:bad Bad`,
		`Bad.v: no summary`,
		`Docs["gone"]: no function export of that name`,
		`Examples["gone"]: no function export of that name`,
		`Examples["v"]: empty`,
		`Examples["w"][1]: blank`,
		`Examples["w"]: describe shows ["Bad.w 2"]`,
		`Examples["w"]: does not parse: `,
	}
	if len(got) != len(want) {
		t.Fatalf("docProblems = %q, want %d problems", got, len(want))
	}
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			t.Errorf("problem %d = %q, want %q…", i, got[i], want[i])
		}
	}

	broken := pure.NativeModule{Name: "broken", Build: func(*core.Registry) (core.ModuleDesc, error) {
		return core.ModuleDesc{}, errors.New("no home")
	}}
	if _, err := docProblems(broken, r); err == nil || err.Error() != "no home" {
		t.Errorf("docProblems(broken) = %v, want its build error", err)
	}
}

// docProblems lists what is wrong with the docs and examples m resolves
// with on r: a function export with the wrong provenance or no summary, a
// Docs or Examples key that names no function export, an empty example
// list or a blank line in one, examples that are not what `describe`
// shows, and examples that do not parse once their `;#` commentary is off
// (the cheap half of the promise that they are what a user types). A type
// export needs no summary.
func docProblems(m pure.NativeModule, r *core.Registry) ([]string, error) {
	desc, err := m.Resolve(r)
	if err != nil {
		return nil, err
	}
	var problems []string
	fns := map[string]core.FnDefInfo{}
	for _, ns := range slices.Sorted(maps.Keys(desc.Exports)) {
		om := desc.Exports[ns]
		for _, key := range om.Keys() {
			v, _ := om.Get(key)
			fn, ok := core.FnDefCopy(v.Data())
			if !ok {
				continue
			}
			fns[key] = fn
			if fn.Module != desc.Ref || fn.Export != ns {
				problems = append(problems, fmt.Sprintf("%s.%s: provenance %s %s, want %s %s",
					ns, key, fn.Module, fn.Export, desc.Ref, ns))
			}
			if fn.Doc == "" {
				problems = append(problems, fmt.Sprintf("%s.%s: no summary", ns, key))
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(m.Docs)) {
		if _, ok := fns[key]; !ok {
			problems = append(problems, fmt.Sprintf("Docs[%q]: no function export of that name", key))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(m.Examples)) {
		lines := m.Examples[key]
		fn, ok := fns[key]
		if !ok {
			problems = append(problems, fmt.Sprintf("Examples[%q]: no function export of that name", key))
			continue
		}
		if len(lines) == 0 {
			problems = append(problems, fmt.Sprintf("Examples[%q]: empty", key))
		}
		for i, line := range lines {
			if strings.TrimSpace(line) == "" {
				problems = append(problems, fmt.Sprintf("Examples[%q][%d]: blank", key, i))
			}
		}
		if !slices.Equal(fn.Examples, lines) {
			problems = append(problems, fmt.Sprintf("Examples[%q]: describe shows %q", key, fn.Examples))
		}
		if src := exampleSource(lines); src != "" {
			if _, err := parser.Parse(src); err != nil {
				problems = append(problems, fmt.Sprintf("Examples[%q]: does not parse: %v", key, err))
			}
		}
	}
	return problems, nil
}

// exampleSource reassembles example lines into boru source: the `;#`
// commentary comes off (it is prose, and a multi-line example puts it
// mid-literal), and lines that were only a comment drop out.
func exampleSource(lines []string) string {
	var kept []string
	for _, line := range lines {
		if i := strings.Index(line, ";#"); i >= 0 {
			line = line[:i]
		}
		if strings.TrimSpace(line) != "" {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// badDocsModule exports w and v (Integer words that answer their
// argument) under Bad and breaks each rule docProblems checks: v has no
// summary and another module's provenance, w's examples hold a blank
// line, do not parse and are not what its builder gave `describe`, v's
// are empty, and Docs and Examples name gone, which it does not export.
func badDocsModule() pure.NativeModule {
	w := core.NativeFunc{
		Name: "w",
		Signatures: []core.Signature{{
			Args:    []*core.Type{core.TInteger},
			Returns: []*core.Type{core.TInteger},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				return args, nil
			}),
			BarrierPos: -1,
		}},
	}
	v := w
	v.Name = "v"
	return pure.NativeModule{
		Name: "bad",
		Build: func(parent *core.Registry) (core.ModuleDesc, error) {
			desc, err := pure.DelegatingModule(parent, "boru:bad", "Bad", []core.NativeFunc{w, v})
			if err != nil {
				return desc, err
			}
			om := desc.Exports["Bad"]
			set := func(key string, edit func(*core.FnDefInfo)) {
				x, _ := om.Get(key)
				fn, _ := core.FnDefCopy(x.Data())
				edit(&fn)
				om.Set(key, core.NewFunction(fn))
			}
			set("w", func(fn *core.FnDefInfo) { fn.Examples = []string{"Bad.w 2"} })
			set("v", func(fn *core.FnDefInfo) { fn.Module = "boru:other" })
			return desc, nil
		},
		Docs:     map[string]string{"w": "Its argument.", "gone": "A word it no longer exports."},
		Examples: map[string][]string{"w": {"Bad.w 1", " ", "Bad.w ["}, "v": {}, "gone": {"Bad.gone 1"}},
	}
}
