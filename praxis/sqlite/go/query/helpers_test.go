package query

import (
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	sqlite "github.com/boru-lang/boru/praxis/sqlite/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// newRegistry answers what this package's tests run on: the kernel's
// words, basic's and pure's, with the parser wired, a table store in the
// registry's slot (sqlite.Install) and a resolver offering boru:query. The
// query words need nothing a language adds beyond these.
func newRegistry() (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	if err := basic.Register(r); err != nil {
		return nil, err
	}
	if err := pure.Register(r); err != nil {
		return nil, err
	}
	r.SetParseFunc(parser.Parse)
	sqlite.Install(r)
	r.Modules.Resolver = pure.NativeResolver(Module())
	r.InitRootContext()
	r.MarkReady()
	return r, r.Err()
}

// testRegistry is newRegistry, a failure failing the test.
func testRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// installExports binds Query on r as an import of the module does, the
// export map under its name, so a test's `Query.select` resolves without
// running an import.
func installExports(r *core.Registry) error {
	desc, err := build(r)
	if err != nil {
		return err
	}
	for name, exports := range desc.Exports {
		r.Defs.Push(name, core.NewMap(exports))
	}
	return nil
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
