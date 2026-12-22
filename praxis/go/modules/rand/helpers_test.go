package rand

import (
	"errors"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// newTestRegistry is what this package's tests run on: the kernel's words,
// basic's (def, for the programs that bind a generator) and pure's, with
// the parser wired and a resolver over mods, ready to run. It has no
// module of its own unless a test names one.
func newTestRegistry(mods ...pure.NativeModule) (*core.Registry, error) {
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
	r.Modules.Resolver = pure.NativeResolver(mods...)
	r.InitRootContext()
	r.MarkReady()
	return r, r.Err()
}

// testRegistry is newTestRegistry offering boru:rand (Module); a failure
// fails the test.
func testRegistry(t *testing.T, mods ...pure.NativeModule) *core.Registry {
	t.Helper()
	if len(mods) == 0 {
		mods = []pure.NativeModule{Module()}
	}
	r, err := newTestRegistry(mods...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// randRegistry is a test registry with Rand bound to boru:rand's exports
// (Module, its generator seeded from the wall clock), as an import binds
// them: the programs need no `import` line, so each value a test counts
// is one the program drew.
func randRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r := testRegistry(t)
	desc, err := Module().Resolve(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Defs.Push("Rand", core.NewMap(desc.Exports["Rand"]))
	return r
}

// run parses src and runs it on r through a top-level engine (core.NewTop
// — the CLI / spec-runner shape), answering its values or its error.
func run(r *core.Registry, src string) ([]core.Value, error) {
	values, err := parser.Parse(src)
	if err != nil {
		return nil, err
	}
	return core.NewTop(r).Run(values)
}

// mustRun is run, a failure failing the test.
func mustRun(t *testing.T, r *core.Registry, src string) []core.Value {
	t.Helper()
	res, err := run(r, src)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	return res
}

// canonOf is run answering the canonical render of src's values.
func canonOf(t *testing.T, r *core.Registry, src string) string {
	t.Helper()
	return core.Canon(mustRun(t, r, src))
}

// handler returns the raw Go handler of the rand word named name, bound to
// a generator seeded 1, so a test can drive its error arms with arguments
// (type literals, negative counts, empty inputs) that the wrappers'
// signatures would never let through.
func handler(t *testing.T, name string) core.Handler {
	t.Helper()
	for _, nf := range append(Natives(1), withSeedNative()) {
		if nf.Name == name {
			gi, ok := nf.Signatures[0].Impl.(*core.GoImpl)
			if !ok {
				t.Fatalf("%s: Impl is %T, want *core.GoImpl", name, nf.Signatures[0].Impl)
			}
			return gi.Handler
		}
	}
	t.Fatalf("rand native %q not found", name)
	return nil
}

// errHome is the failure failHome's homes answer.
var errHome = errors.New("rand: home declined")

// failHome swaps the newHome seam for one that makes after homes and then
// fails with errHome, and restores it when the test ends.
func failHome(t *testing.T, after int) {
	t.Helper()
	orig := newHome
	made := 0
	newHome = func(owner string, natives ...core.NativeFunc) (*core.Registry, error) {
		if made >= after {
			return nil, errHome
		}
		made++
		return orig(owner, natives...)
	}
	t.Cleanup(func() { newHome = orig })
}
