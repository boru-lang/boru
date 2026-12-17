package grammar

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/pure/format/go/modules"
	pure "github.com/boru-lang/boru/pure/go"
	tabnasabnf "github.com/tabnas/abnf/go"
	tabnas "github.com/tabnas/parser/go"
)

// newTestRegistry is what this package's tests run on: a kernel registry
// with pure's sets and its macro words (parse among them), boru:parse
// behind import, ready to run. boru:parselang is behind import too, for
// the test that binds a parser to a built-in kind's name.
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
	r.Modules.Resolver = pure.NativeResolver(Parse(), modules.ParseLang())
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

// The grammar tests run boru programs on a test registry (newTestRegistry),
// which has no def, fn, if or lambda: those are the whole language's. A
// program here binds its names from Go instead — `def g Parse.grammar` is
// bindValue(t, r, "g", "Parse.grammar"), a lambda `([nd:Any] => [7])` is a
// function bound with bindFn and passed as `name/v` — and a matcher that
// claims a prefix looks its token up in a map (`get` answers None for a
// rest it does not hold) where the language would write if.

// grammarImports imports the modules a grammar program uses.
const grammarImports = `import "boru:parse"  import "boru:parselang"`

// importedReg is a test registry with boru:parse and boru:parselang
// imported; an import holds for every later run on the registry.
func importedReg(t *testing.T) *core.Registry {
	t.Helper()
	r := testRegistry(t)
	if err := grammarErr(t, r, grammarImports); err != nil {
		t.Fatal(err)
	}
	return r
}

// grammarReg is importedReg with g bound to a fresh Parse.grammar.
func grammarReg(t *testing.T) *core.Registry {
	t.Helper()
	r := importedReg(t)
	bindValue(t, r, "g", "Parse.grammar")
	return r
}

// grammarRun runs src on r through a top-level engine and answers its
// result; an error fails the test.
func grammarRun(t *testing.T, r *core.Registry, src string) []core.Value {
	t.Helper()
	program, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		t.Fatalf("run: %v\n--- src ---\n%s", err, src)
	}
	return out
}

// grammarErr runs src on r through a top-level engine and answers the
// run's error, nil if it ran.
func grammarErr(t *testing.T, r *core.Registry, src string) error {
	t.Helper()
	program, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	_, err = core.NewTop(r).Run(program)
	return err
}

// bindValue binds name to the one value src answers on r, as
// `def name (src)` does on the whole language.
func bindValue(t *testing.T, r *core.Registry, name, src string) {
	t.Helper()
	out := grammarRun(t, r, src)
	if len(out) != 1 {
		t.Fatalf("%s = %v, want one value", src, out)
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

// bindFns binds each name to the function its spec builds (bindFn).
func bindFns(t *testing.T, r *core.Registry, fns map[string]string) {
	t.Helper()
	for name, spec := range fns {
		bindFn(t, r, name, spec)
	}
}

// oneInteger asserts out is the one Integer want.
func oneInteger(t *testing.T, what string, out []core.Value, want int64) {
	t.Helper()
	if len(out) != 1 {
		t.Fatalf("%s: %v, want one value", what, out)
	}
	if n, err := out[0].AsConcreteInteger(); err != nil || n != want {
		t.Errorf("%s = %v, want %d (err %v)", what, out[0], want, err)
	}
}

// oneString asserts out is the one String want.
func oneString(t *testing.T, what string, out []core.Value, want string) {
	t.Helper()
	if len(out) != 1 {
		t.Fatalf("%s: %v, want one value", what, out)
	}
	if s, err := out[0].AsConcreteString(); err != nil || s != want {
		t.Errorf("%s = %v, want %q (err %v)", what, out[0], want, err)
	}
}

// wantErr asserts err is an error whose text holds want.
func wantErr(t *testing.T, what string, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: no error, want one holding %q", what, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("%s: error %q does not hold %q", what, err.Error(), want)
	}
}

// bareGrammar is a fresh Parse grammar that no Parse.parser has consumed,
// and the builder it carries, for a test that drives a builder word's
// handler directly (the carrier passes asParseGrammar).
func bareGrammar() (core.Value, *parseGrammar) {
	g := &parseGrammar{j: tabnas.Make(), markActions: tabnasabnf.ActionsMap{}}
	return core.NewExtension(core.TIdeal, g), g
}

// emptyOpts is the empty options map a caller passes when it gave none.
func emptyOpts() core.Value { return core.NewMap(core.NewOrderedMap()) }

// stringLit is the String type literal: it passes a String parameter, and
// a handler's AsConcreteString declines it.
func stringLit() core.Value { return core.NewTypeLiteral(core.TString) }

// filterFn is a Function value of three parameters (String, Map, String):
// a callback slot holds it, and a test that runs it expects a refusal.
func filterFn() core.Value {
	return core.NewFunction(core.FnDefInfo{
		Name: "covfn",
		Signatures: []core.FnSig{{
			Params: []core.FnParam{
				{Type: core.TString}, {Type: core.TMap}, {Type: core.TString},
			},
		}},
	})
}

// depthNestList is the integer 1 inside levels lists: a value whose
// integer is levels deep.
func depthNestList(levels int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < levels; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// depthSelfMap is a flex map that holds itself under "self".
func depthSelfMap() core.Value {
	om := core.NewOrderedMap()
	self := core.NewFlexMap(om)
	om.Set("self", self)
	return self
}

// depthAnyNest is the integer 1 inside levels slices: Go data whose
// integer is levels deep.
func depthAnyNest(levels int) any {
	var v any = 1.0
	for i := 0; i < levels; i++ {
		v = []any{v}
	}
	return v
}

// isRefusal reports err is the refusal of a value past the bound, as the
// engine raises it.
func isRefusal(err error) bool {
	return err != nil && (core.IsValueTooDeep(err) || strings.Contains(err.Error(), "evaluation_limit"))
}

// refusedOnce asserts err is the refusal of a value past the bound,
// unwrapped, and that the walk that met it counted it once since before.
func refusedOnce(t *testing.T, what string, err error, before uint64) {
	t.Helper()
	if !core.IsValueTooDeep(err) {
		t.Fatalf("%s: %v, want the refusal, unwrapped", what, err)
	}
	if n := core.ValueDepthRefusals() - before; n != 1 {
		t.Fatalf("%s: the refusal is counted once, counted %d", what, n)
	}
}
