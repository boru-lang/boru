package process

import (
	"os"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/output"
	"github.com/boru-lang/boru/praxis/go/policy"
	pure "github.com/boru-lang/boru/pure/go"
)

// defaultRegistry is what this package's tests run on: a registry built
// the way the language builds its default one, as far as these words read
// it. It reads and writes the process's streams; it has the kernel's
// words, basic's with content's kinds, pure's, praxis's print, and this
// package's three sets. It has no parser: a test that parses sets one, as
// seam5Reg does.
func defaultRegistry() (*core.Registry, error) {
	return defaultRegistryWithPolicy(nil)
}

// defaultRegistryWithPolicy is defaultRegistry under the policy p,
// installed first, as the language installs it. A nil p installs none.
func defaultRegistryWithPolicy(p policy.Policy) (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	r.Output, r.ErrOutput, r.Input = os.Stdout, os.Stderr, os.Stdin
	if p != nil {
		praxis.SetHostPolicy(r, p)
	}
	for _, install := range []func(*core.Registry) error{
		basic.Register, content.Install, pure.Register, output.InstallPrint,
		InstallPatrun, InstallProcess, InstallService,
	} {
		if err := install(r); err != nil {
			return nil, err
		}
	}
	// The surface sugars lower to the words the language binds them to
	// (lang/go/native/register.go's bindSugarWords); mini's word is
	// boru:minilang's, which this registry has not got.
	for kind, word := range map[core.SugarKind]string{
		core.SugarUsurp: "usurp", core.SugarStackArgs: "stack-args",
		core.SugarForwardArgs: "forward-args", core.SugarForceArity: "force-arity",
		core.SugarLambda: "afn", core.SugarGenHead: "gen",
		core.SugarGenApply: "of", core.SugarGenDefault: "default",
	} {
		r.BindSugarWord(kind, word)
	}
	r.MarkReady()
	if err := r.Err(); err != nil {
		return nil, err
	}
	r.InitRootContext()
	return r, nil
}

// testRegistry is defaultRegistry, a failure failing the test.
func testRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// seam5Reg is a default registry with the parser wired.
func seam5Reg(t *testing.T) *core.Registry {
	t.Helper()
	r := testRegistry(t)
	r.SetParseFunc(parser.Parse)
	return r
}

// seam5Run parses and runs src on r, returning the residual stack.
func seam5Run(r *core.Registry, src string) ([]core.Value, error) {
	toks, err := parser.Parse(src)
	if err != nil {
		return nil, err
	}
	r.Source = src
	e := core.NewTop(r)
	e.SetSource(src)
	return e.Run(toks)
}

// loadPolicy loads the built-in policy profile name, a failure failing the
// test.
func loadPolicy(t *testing.T, name string) policy.Policy {
	t.Helper()
	p, err := policy.Load(name)
	if err != nil {
		t.Fatalf("policy.Load(%q): %s", name, err)
	}
	return p
}

// depthList is the integer 1 inside n lists.
func depthList(n int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < n; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// selfMap is a flex map that holds itself under "self".
func selfMap() core.Value {
	om := core.NewOrderedMap()
	om.Set("a", core.NewInteger(1))
	m := core.NewFlexMap(om)
	om.Set("self", m)
	return m
}

// refusedOnce runs f and reports whether it counted exactly one refusal of
// a value nested past the bound.
func refusedOnce(f func()) bool {
	before := core.ValueDepthRefusals()
	f()
	return core.ValueDepthRefusals()-before == 1
}

// refusedWith runs f and reports whether it raised the refusal, counted
// once.
func refusedWith(f func() error) bool {
	var err error
	return refusedOnce(func() { err = f() }) && core.IsValueTooDeep(err)
}
