package modules

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// newTestRegistry is what this package's tests run on: a kernel registry
// with pure's sets and nothing else, these modules behind import, ready to
// run. It has no def, dup or print — words a host gets from lang — so a
// test program binds a name from Go (bind) or passes a value inline.
func newTestRegistry() (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	r.InitRootContext()
	if err := pure.Register(r); err != nil {
		return nil, err
	}
	r.SetParseFunc(parser.Parse)
	r.Modules.Resolver = pure.NativeResolver(All()...)
	r.MarkReady()
	return r, r.Err()
}

// testRegistry is newTestRegistry; a failure fails the test.
func testRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := newTestRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// installExports imports m on r the way a program does, with
// `import "boru:<name>"`: its namespace is bound and its word extensions
// are transplanted.
func installExports(r *core.Registry, m pure.NativeModule) error {
	toks, err := parser.Parse(`import "boru:` + m.Name + `"`)
	if err != nil {
		return err
	}
	_, err = core.NewTop(r).Run(toks)
	return err
}

// moduleRegistry is testRegistry with m imported.
func moduleRegistry(t *testing.T, m pure.NativeModule) *core.Registry {
	t.Helper()
	r := testRegistry(t)
	if err := installExports(r, m); err != nil {
		t.Fatal(err)
	}
	return r
}

// bindSrc binds name to the one value src answers on r, as
// `def name (src)` does on the whole language.
func bindSrc(t *testing.T, r *core.Registry, name, src string) {
	t.Helper()
	out, err := runSrc(t, r, src)
	if err != nil || len(out) != 1 {
		t.Fatalf("%s = %v (%v), want one value", src, out, err)
	}
	core.InstallDef(r, name, out[0])
}

// specList is the elements of the one list literal spec spells.
func specList(t *testing.T, spec string) []core.Value {
	t.Helper()
	toks, err := parser.Parse(spec)
	if err != nil || len(toks) != 1 {
		t.Fatalf("parse %q: %v", spec, err)
	}
	lst, err := core.AsList(toks[0])
	if err != nil {
		t.Fatalf("%q is not a list: %v", spec, err)
	}
	return lst.Elems()
}

// fnsigOf is the function type `fnsig spec` builds on the whole language.
func fnsigOf(t *testing.T, r *core.Registry, spec string) core.Value {
	t.Helper()
	info, err := core.ParseFnUndefSpec(r, specList(t, spec))
	if err != nil {
		t.Fatal(err)
	}
	return core.NewFnUndef(info)
}

// fnOf is the function `fn spec` builds on the whole language.
func fnOf(t *testing.T, r *core.Registry, spec string) core.Value {
	t.Helper()
	info, err := core.ParseFnDef(r, specList(t, spec))
	if err != nil {
		t.Fatal(err)
	}
	return core.NewFunction(info)
}

// runBoru runs tokens on r and answers the result stack; an error fails
// the test.
func runBoru(t *testing.T, r *core.Registry, tokens []core.Value) []core.Value {
	t.Helper()
	result, err := core.NewTop(r).Run(tokens)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return result
}

// runSrc parses and runs src on r.
func runSrc(t *testing.T, r *core.Registry, src string) ([]core.Value, error) {
	t.Helper()
	toks, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	return core.NewTop(r).Run(toks)
}

// typeRegistry is testRegistry with boru:type-util imported.
func typeRegistry(t *testing.T) *core.Registry {
	t.Helper()
	return moduleRegistry(t, TypeUtil())
}

// runType runs expr on a fresh typeRegistry; an error fails the test.
func runType(t *testing.T, expr string) []core.Value {
	t.Helper()
	out, err := runSrc(t, typeRegistry(t), expr)
	if err != nil {
		t.Fatalf("run %q: %v", expr, err)
	}
	return out
}

// formatResults is values' spellings, space-separated, or "(empty)".
func formatResults(values []core.Value) string {
	if len(values) == 0 {
		return "(empty)"
	}
	out := ""
	for i, v := range values {
		if i > 0 {
			out += " "
		}
		out += v.String()
	}
	return out
}

// w4Handler invokes the idx-th signature's Go handler directly, asserting it
// never panics (ADR-005: bad args are errors, not crashes).
func w4Handler(t *testing.T, n core.NativeFunc, idx int, r *core.Registry, args ...core.Value) ([]core.Value, error) {
	t.Helper()
	var out []core.Value
	var err error
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				t.Fatalf("%s sig %d panicked: %v", n.Name, idx, rec)
			}
		}()
		h := n.Signatures[idx].DispatchHandler()
		if h == nil {
			t.Fatalf("%s sig %d has no Go handler", n.Name, idx)
		}
		out, err = h(args, nil, nil, r)
	}()
	return out, err
}

// w4MismatchSweep drives every signature of every native with one
// wrong-typed argument at each position (valid values elsewhere): the
// per-argument AsConcrete* error arms must reject loudly, never panic.
func w4MismatchSweep(t *testing.T, r *core.Registry, natives []core.NativeFunc, valid func(*core.Type) core.Value) {
	t.Helper()
	for _, n := range natives {
		for si, sig := range n.Signatures {
			if len(sig.Args) == 0 || sig.DispatchHandler() == nil {
				continue
			}
			for bad := 0; bad < len(sig.Args); bad++ {
				args := make([]core.Value, len(sig.Args))
				for i, tp := range sig.Args {
					if i == bad {
						if tp == core.TString {
							args[i] = core.NewInteger(9)
						} else {
							args[i] = core.NewString("bad")
						}
						continue
					}
					args[i] = valid(tp)
				}
				_, _ = w4Handler(t, n, si, r, args...) // must not panic
			}
		}
	}
}

// addrOf is a pointer to a copy of v, for a method with a pointer receiver
// on a value a call answers.
func addrOf[T any](v T) *T { return &v }
