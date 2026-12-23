package test

import (
	"io"
	"strings"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	"github.com/boru-lang/boru/praxis/go/output"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// language is a registry of the language as far as boru:test's body and
// these tests need it: the kernel's words, basic's with content's kinds,
// pure's (the module words among them) and praxis's print, the sugars
// bound to their words, and the parser. It writes and reads nothing of the
// process's.
func language() (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	r.Output, r.ErrOutput, r.Input = io.Discard, io.Discard, strings.NewReader("")
	for _, install := range []func(*core.Registry) error{
		basic.Register, content.Install, pure.Register, output.InstallPrint,
	} {
		if err := install(r); err != nil {
			return nil, err
		}
	}
	for kind, word := range map[core.SugarKind]string{
		core.SugarUsurp: "usurp", core.SugarStackArgs: "stack-args",
		core.SugarForwardArgs: "forward-args", core.SugarForceArity: "force-arity",
		core.SugarLambda: "afn", core.SugarGenHead: "gen",
		core.SugarGenApply: "of", core.SugarGenDefault: "default",
	} {
		r.BindSugarWord(kind, word)
	}
	r.SetParseFunc(parser.Parse)
	r.MarkReady()
	if err := r.Err(); err != nil {
		return nil, err
	}
	r.InitRootContext()
	return r, nil
}

// host lends language to boru:test's home and to the registry its
// shrinker replays a failing generator on.
func host() bodymod.Host {
	return bodymod.Host{NewRegistry: language}
}

// testModule is boru:test on host, made once, as a host makes it.
var testModule = Module(host())

// seeded builds the shrinker's replay registry as testModule's does: the
// language with boru:rand's words under their dispatch names.
var seeded = seededRegistry(host())

// buildTestModule builds boru:test for parent, the importing registry.
func buildTestModule(parent *core.Registry) (core.ModuleDesc, error) {
	return testModule.Build(parent)
}

// newLanguage is a registry of the language for t, offering boru:test and
// boru:math-util — the module a property body imports — to `import`.
func newLanguage(t *testing.T) *core.Registry {
	t.Helper()
	r, err := language()
	if err != nil {
		t.Fatal(err)
	}
	r.Modules.Resolver = pure.NativeResolver(testModule, puremods.MathUtil())
	return r
}

// testRegistry returns a registry of the language with boru:test's
// exports bound as defs, as `import "boru:test"` binds them.
func testRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r := newLanguage(t)
	desc, err := buildTestModule(r)
	if err != nil {
		t.Fatalf("buildTestModule: %v", err)
	}
	for name, exp := range desc.Exports {
		r.Defs.Push(name, core.NewMap(exp))
	}
	return r
}

// runTestBoru parses src and runs it on r, answering the result stack; an
// error fails the test.
func runTestBoru(t *testing.T, r *core.Registry, src string) []core.Value {
	t.Helper()
	values, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	out, err := core.NewTop(r).Run(values)
	if err != nil {
		t.Fatalf("run: %v\n--- src ---\n%s", err, src)
	}
	return out
}

// addrOf answers a pointer to a copy of v, for the methods a Value answers
// through a pointer.
func addrOf[T any](v T) *T { return &v }
