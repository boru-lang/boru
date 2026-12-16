package formatter

import (
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The package builds nothing at init: no package variable's initialiser
// calls a function. A host that imports it and never formats — one that
// offers other modules of pure/go/modules, which imports it for boru:fmt —
// so pays nothing for it: the padding run is built on the first pad
// (blanks) and the rule table on the first format (DefaultRulesInitError).
// A map literal is data, which the linker drops when nothing reads it.
func TestNothingBuiltAtInit(t *testing.T) {
	calls, err := initCalls(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range calls {
		t.Errorf("%s: a package variable built by a call at init; build it on first use", c)
	}
}

// initCalls finds each package-level variable whose initialiser calls a
// function, in the non-test Go files in dir, as "file:line name".
func initCalls(dir string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var calls []string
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
				vs := spec.(*ast.ValueSpec)
				for i, v := range vs.Values {
					if !callsAny(v) {
						continue
					}
					n := vs.Names[min(i, len(vs.Names)-1)]
					p := fset.Position(n.Pos())
					calls = append(calls, fmt.Sprintf("%s:%d %s", filepath.Base(p.Filename), p.Line, n.Name))
				}
			}
		}
	}
	return calls, nil
}

// callsAny reports whether the expression e holds a call.
func callsAny(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if _, ok := n.(*ast.CallExpr); ok {
			found = true
		}
		return !found
	})
	return found
}

// initCalls sees a call in an initialiser, alone, in a group and inside a
// literal, and passes over a literal that calls nothing, a variable with
// no initialiser, a function's local and a test file's; a file that does
// not parse is an error.
func TestInitCalls(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.go", `package p

import "strings"

var run = strings.Repeat(" ", 4)

var (
	plain = map[string]bool{"a": true}
	none  string
	both  = []string{strings.ToUpper("x")}
)

func f() { local := strings.Repeat("x", 2); _ = local }
`)
	write("a_test.go", `package p

import "strings"

var fixture = strings.Repeat("y", 3)
`)
	got, err := initCalls(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a.go:5 run", "a.go:10 both"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("initCalls = %q, want %q", got, want)
	}
	write("b.go", "package p\nvar = \n")
	if _, err := initCalls(dir); err == nil {
		t.Error("a file that does not parse: no error")
	}
}
