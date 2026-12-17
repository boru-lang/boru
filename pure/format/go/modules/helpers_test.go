package modules

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// newTestRegistry is what this package's tests run on: a kernel registry
// with pure's sets and its macro words (emit among them), these modules
// behind import, ready to run. It has no def or fn — words a host gets
// from lang — so a test program binds a name from Go (bindValue, bindFn)
// or passes a value inline.
func newTestRegistry() (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	r.InitRootContext()
	if err := pure.Register(r); err != nil {
		return nil, err
	}
	if err := pure.InstallMacro(r); err != nil {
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

// runOn parses src and runs it on r through a nested engine (core.New),
// answering the canonical render of the result, or the error.
func runOn(t *testing.T, r *core.Registry, src string) (string, error) {
	t.Helper()
	values, err := parser.Parse(src)
	if err != nil {
		return "", err
	}
	out, err := core.New(r).Run(values)
	if err != nil {
		return "", err
	}
	return core.Canon(out), nil
}

// runEmit runs src on a fresh test registry; see runOn.
func runEmit(t *testing.T, src string) (string, error) {
	t.Helper()
	return runOn(t, testRegistry(t), src)
}

// runEmitTop is runEmit through a TOP-LEVEL engine (core.NewTop — the CLI /
// spec-runner shape), the surface the dispatch-rejection pins are written
// against: a call whose args match no signature raises uncalled_function
// at the dispatch site.
func runEmitTop(t *testing.T, r *core.Registry, src string) (string, error) {
	t.Helper()
	values, err := parser.Parse(src)
	if err != nil {
		return "", err
	}
	out, err := core.NewTop(r).Run(values)
	if err != nil {
		return "", err
	}
	return core.Canon(out), nil
}

// bindValue binds name to the one value src answers on r, as
// `def name (src)` does on the whole language.
func bindValue(t *testing.T, r *core.Registry, name, src string) {
	t.Helper()
	values, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	out, err := core.NewTop(r).Run(values)
	if err != nil || len(out) != 1 {
		t.Fatalf("%s = %v (%v), want one value", src, out, err)
	}
	core.InstallDef(r, name, out[0])
}

// bindFn binds name to the function `fn spec` builds on the whole
// language, as `def name (fn spec)` does there.
func bindFn(t *testing.T, r *core.Registry, name, spec string) {
	t.Helper()
	core.InstallDef(r, name, fnValue(t, r, spec))
}

// fnValue is the function `fn spec` builds on the whole language: spec is
// `[[params] [returns] [body]]`.
func fnValue(t *testing.T, r *core.Registry, spec string) core.Value {
	t.Helper()
	toks, err := parser.Parse(spec)
	if err != nil || len(toks) != 1 {
		t.Fatalf("parse %q: %v", spec, err)
	}
	lst, err := core.AsList(toks[0])
	if err != nil {
		t.Fatalf("%q is not a list: %v", spec, err)
	}
	info, err := core.ParseFnDef(r, lst.Elems())
	if err != nil {
		t.Fatalf("fn %s: %v", spec, err)
	}
	return core.NewFunction(info)
}
