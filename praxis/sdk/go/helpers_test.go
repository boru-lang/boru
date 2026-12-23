package sdk

import (
	"os"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	netmod "github.com/boru-lang/boru/praxis/go/modules/net"
	"github.com/boru-lang/boru/praxis/go/policy"
	pure "github.com/boru-lang/boru/pure/go"
)

// defaultRegistry is what this package's tests run on: a registry built
// the way the language builds its default one, as far as these words read
// it. It reads and writes the process's streams; it has the kernel's
// words, basic's with content's kinds, pure's, and this package's set;
// and its resolver offers boru:net with this package's API words added
// (NetWords), as the language's does. It has no parser: a test that
// parses sets one, as seam5Reg does.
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
		basic.Register, content.Install, pure.Register, Install,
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
	r.Modules.Resolver = pure.NativeResolver(netmod.ModuleWith(NetWords()))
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

// mirrorReg is the default registry in check mode, for direct tests of
// the check-mode mirrors: the guard arms a full check pass cannot reach —
// malformed arg shapes, unresolvable schemas — so the mirrors stay total
// under any caller. The mode ends with the test.
func mirrorReg(t *testing.T) *core.Registry {
	t.Helper()
	r := testRegistry(t)
	t.Cleanup(r.Check.Begin())
	return r
}

// newMap is the map of the key/value pairs kvs.
func newMap(kvs ...any) core.Value {
	m := core.NewOrderedMap()
	for i := 0; i < len(kvs); i += 2 {
		m.Set(kvs[i].(string), kvs[i+1].(core.Value))
	}
	return core.NewMap(m)
}

// depthList is 1 inside n lists: n levels for a walk to enter.
func depthList(n int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < n; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}
