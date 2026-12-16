package modules

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
	"github.com/itchyny/gojq"
)

// newTestRegistry is what this package's tests run on: a kernel registry
// with pure's sets and its macro words (mini among them), the modules
// behind import, ready to run. It binds the mini sugar role to the mini
// word, as a host that offers the module does, so a literal `+re/[a-z]+/`
// reads as `mini re '[a-z]+'`. It has no def or fn — words a host gets
// from lang — so a test program binds a name from Go (bindValue, bindFn)
// or passes a value inline. Its boru:minilang is the one host's modules
// answer: All()'s, which its host gives nothing, unless the test names
// another.
func newTestRegistry(mods ...pure.NativeModule) (*core.Registry, error) {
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
	r.BindSugarWord(core.SugarMini, "mini")
	r.SetParseFunc(parser.Parse)
	if len(mods) == 0 {
		mods = All()
	}
	r.Modules.Resolver = pure.NativeResolver(mods...)
	r.MarkReady()
	return r, r.Err()
}

// testRegistry is newTestRegistry; a failure fails the test.
func testRegistry(t *testing.T, mods ...pure.NativeModule) *core.Registry {
	t.Helper()
	r, err := newTestRegistry(mods...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// runOn parses src and runs it on r through a top-level engine
// (core.NewTop — the CLI / spec-runner shape), answering the canonical
// render of the result, or the error.
func runOn(t *testing.T, r *core.Registry, src string) (string, error) {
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

// runMini runs src on a fresh test registry whose boru:minilang is mods'
// (All()'s when none is named), after importing it; see runOn.
func runMini(t *testing.T, src string, mods ...pure.NativeModule) (string, error) {
	t.Helper()
	return runOn(t, testRegistry(t, mods...), `import "boru:minilang" `+src)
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
	core.InstallDef(r, name, core.NewFunction(info))
}

// testMiniLang is what one build of boru:minilang shares, with what host
// gives it: for a test that calls a kind's handler directly.
func testMiniLang(t *testing.T, host MiniLangHost) *miniLang {
	t.Helper()
	initModule, err := gojq.Parse(jqInitSource)
	if err != nil {
		t.Fatal(err)
	}
	return newMiniLang(host, initModule)
}

// addrOf returns a pointer to a copy of v, so a test can call a
// pointer-receiver method (core.Value's accessors take *Value) on a value
// that is not addressable: a call's result, a map read, a tape cell.
func addrOf[T any](v T) *T { return &v }
