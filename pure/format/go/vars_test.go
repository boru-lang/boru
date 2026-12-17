package format

import (
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The module's packages keep no package variables, and have no init
// function. The format registries (DefaultFormats, DefaultExtensions,
// TabnasKinds, EmitKinds) and their tables, and each native module's
// exports and docs, are built by the functions that answer them, on each
// call: a host that never reads a format or imports a module builds
// nothing for it at init, and no host can change what another is handed,
// as a pure module keeps no state (ADR-017). Where a test once swapped a
// package variable, the function takes what it calls as a parameter
// (decodeDelimitedWith).
func TestNoPackageVariables(t *testing.T) {
	for _, dir := range []string{".", "grammar", "internal/parsesrc", "modules", "normalize"} {
		vars, err := packageVariables(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range vars {
			t.Errorf("%s/%s: package state; build it in the function that answers it", dir, v)
		}
	}
}

// packageVariables finds each package-level variable, and each init
// function, the non-test Go files in dir declare, as "file:line name". A
// blank variable (`var _ I = T{}`, an assertion that builds nothing) is
// not one.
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
		at := func(n *ast.Ident) string {
			p := fset.Position(n.Pos())
			return fmt.Sprintf("%s:%d %s", filepath.Base(p.Filename), p.Line, n.Name)
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil && d.Name.Name == "init" {
					vars = append(vars, at(d.Name))
				}
			case *ast.GenDecl:
				if d.Tok != token.VAR {
					continue
				}
				for _, spec := range d.Specs {
					for _, n := range spec.(*ast.ValueSpec).Names {
						if n.Name != "_" {
							vars = append(vars, at(n))
						}
					}
				}
			}
		}
	}
	return vars, nil
}

// packageVariables sees a package variable declared alone and in a group,
// and an init function, and passes over a blank assertion, a function's
// local, a method named init and a test file's; a file that does not parse
// is an error.
func TestPackageVariables(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.go", "package m\n\nimport \"fmt\"\n\nvar table = []int{1}\n\nvar (\n\tdocs = map[string]string{}\n\t_    fmt.Stringer = nil\n)\n\nfunc f() []int {\n\tvar local = []int{2}\n\treturn local\n}\n\nfunc init() { table = append(table, 3) }\n\ntype T struct{}\n\nfunc (T) init() {}\n")
	write("a_test.go", "package m\n\nvar fixture = 1\n")
	got, err := packageVariables(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.go:5 table", "a.go:8 docs", "a.go:17 init"}; !slices.Equal(got, want) {
		t.Errorf("packageVariables = %q, want %q", got, want)
	}
	write("b.go", "package m\n\nvar = 1\n")
	if _, err := packageVariables(dir); err == nil {
		t.Error("a file that does not parse: no error")
	}
}
