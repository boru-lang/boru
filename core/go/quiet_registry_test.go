package core

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
)

// A registry a host builds is quiet (library manners,
// design/CLI-BASE-LAYER.0.md §4.2 and §6.5). The kernel reads nothing from
// the environment and writes nothing to the process's streams: a program's
// streams are the registry's, quiet until the host passes its own, and the
// kernel's warnings go to a hook the host sets, or nowhere.

// TestNewRegistryIsQuiet: a new registry's writers discard, its input is at
// its end, and it has no warning hook. A stream the host passes is the one
// a program writes to.
func TestNewRegistryIsQuiet(t *testing.T) {
	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	if r.Output != io.Discard || r.ErrOutput != io.Discard {
		t.Errorf("a new registry's writers must discard, got %T and %T", r.Output, r.ErrOutput)
	}
	if n, err := r.Input.Read(make([]byte, 8)); n != 0 || err != io.EOF {
		t.Errorf("a new registry's input must be at its end, got %d bytes and %v", n, err)
	}
	if r.Warn != nil {
		t.Error("a new registry must have no warning hook")
	}
	var out bytes.Buffer
	r.Output = &out
	if _, err := PrintHandler([]Value{NewInteger(7)}, nil, nil, r); err != nil {
		t.Fatalf("print: %v", err)
	}
	if out.String() != "7\n" {
		t.Errorf("print wrote %q to the host's writer, want %q", out.String(), "7\n")
	}
}

// registerFive registers cfive, a 0-arg native that answers five values: a
// word whose results grow a small tape.
func registerFive(r *Registry) {
	r.RegisterNativeFunc(NativeFunc{
		Name: "cfive",
		Signatures: []Signature{{
			Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
				return []Value{NewInteger(1), NewInteger(2), NewInteger(3), NewInteger(4), NewInteger(5)}, nil
			}),
			Returns:    []*Type{TInteger, TInteger, TInteger, TInteger, TInteger},
			BarrierPos: -1,
		}},
	})
}

// TestTapeWarningsGoToTheHook: the kernel's warning, a run's tape nearing its
// ceiling, goes to the registry's Warn hook — once for each of 90, 95 and 99
// percent, with the registry of the run that warned, a fork's when the run
// is on a fork — and nowhere else. Without a hook the run is the same and
// the warning is dropped. Nothing reaches the registry's streams either way.
func TestTapeWarningsGoToTheHook(t *testing.T) {
	for _, c := range []struct {
		name           string
		hooked, onFork bool
	}{
		{"hooked", true, false},
		{"hooked, on a fork", true, true},
		{"no hook", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := covRegistry(t, registerFive)
			// A tape of 8 entries that may grow once, to 16: the second
			// cfive grows it to its ceiling.
			r.TapeConfig = TapeConfig{InitialSize: 8, MaxGrows: 1, GrowthFactor: 2}
			var out, errOut bytes.Buffer
			r.Output, r.ErrOutput = &out, &errOut
			var from []*Registry
			var msgs []string
			if c.hooked {
				r.Warn = func(wr *Registry, msg string) {
					from = append(from, wr)
					msgs = append(msgs, msg)
				}
			}
			runOn := r
			if c.onFork {
				runOn = r.ForkConcurrent()
			}
			res, err := NewTop(runOn).Run([]Value{NewWord("cfive"), NewWord("cfive")})
			if err != nil || len(res) != 10 {
				t.Fatalf("got %d values and %v, want ten values", len(res), err)
			}
			if out.Len() != 0 || errOut.Len() != 0 {
				t.Errorf("the kernel wrote to the registry's streams: %q, %q", out.String(), errOut.String())
			}
			if !c.hooked {
				return
			}
			if len(msgs) != 3 {
				t.Fatalf("want three warnings, at 90, 95 and 99 percent; got %q", msgs)
			}
			for i, pct := range []string{"90", "95", "99"} {
				if want := "tape at " + pct + "% of its 16-entry ceiling"; !strings.HasPrefix(msgs[i], want) {
					t.Errorf("warning %d = %q, want it to start %q", i, msgs[i], want)
				}
				if from[i] != runOn {
					t.Errorf("warning %d came with another registry than the run's", i)
				}
			}
		})
	}
}

// TestKernelHasNoAmbientEffect: no non-test source in the kernel imports a
// package that reads the environment, touches the process's streams or
// reaches past the process — os and its children, io/ioutil, syscall, net
// and its children, log and its children — or calls what writes to the
// process's streams without one (fmt.Print, fmt.Printf, fmt.Println, the
// print and println builtins). A program's streams and the kernel's
// warnings are the registry's, which the host sets. The scan is shown to
// find each kind first, so a clean answer means the sources hold none.
func TestKernelHasNoAmbientEffect(t *testing.T) {
	fset := token.NewFileSet()
	sample, err := parser.ParseFile(fset, "sample.go", `package p

import (
	"fmt"
	"os"
)

func f() { fmt.Println(os.Getenv("X")); println("x") }
`, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse the sample: %v", err)
	}
	if got := ambientEffects(fset, sample); len(got) != 3 {
		t.Fatalf("the scan found %q in the sample, want the import of os, fmt.Println and println", got)
	}
	for _, file := range kernelSources(t, fset) {
		for _, at := range ambientEffects(fset, file) {
			t.Errorf("%s: the kernel uses only what a host passes it", at)
		}
	}
}

// ambientEffects answers where file reaches past what a host passed the
// kernel.
func ambientEffects(fset *token.FileSet, file *ast.File) []string {
	var at []string
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err == nil && ambientImport(path) {
			at = append(at, fmt.Sprintf("%s: imports %s", fset.Position(imp.Pos()), path))
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fn := call.Fun.(type) {
		case *ast.Ident:
			if fn.Name == "print" || fn.Name == "println" {
				at = append(at, fmt.Sprintf("%s: calls %s", fset.Position(call.Pos()), fn.Name))
			}
		case *ast.SelectorExpr:
			if pkg, ok := fn.X.(*ast.Ident); ok && pkg.Name == "fmt" &&
				(fn.Sel.Name == "Print" || fn.Sel.Name == "Printf" || fn.Sel.Name == "Println") {
				at = append(at, fmt.Sprintf("%s: calls fmt.%s", fset.Position(call.Pos()), fn.Sel.Name))
			}
		}
		return true
	})
	return at
}

// ambientImport reports whether an import reaches the environment, the
// process's streams or past the process.
func ambientImport(path string) bool {
	for _, p := range []string{"os", "io/ioutil", "syscall", "net", "log"} {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

// kernelSources parses the package's non-test sources.
func kernelSources(t *testing.T, fset *token.FileSet) []*ast.File {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read the package directory: %v", err)
	}
	var files []*ast.File
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		files = append(files, file)
	}
	return files
}
