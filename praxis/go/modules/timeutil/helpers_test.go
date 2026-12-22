package timeutil

import (
	"testing"
	"time"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// newTestRegistry is what this package's tests run on: the kernel's words,
// basic's and pure's, with the parser wired and a resolver over mods,
// ready to run. It has no module of its own unless a test names one.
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

// defaultRegistry is newTestRegistry offering boru:time-util (Module).
func defaultRegistry() (*core.Registry, error) {
	return newTestRegistry(Module())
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

// registerTimeWords registers the words AsyncNatives returns — now, sleep,
// timeout, interval, await and cancel — on r under their bare names, with
// their handles minted on r and now reading the wall clock: the behaviour
// tests drive them directly, as the language's harnesses do. A no-op on a
// registry that has them.
func registerTimeWords(r *core.Registry) {
	if r.Lookup("await") != nil {
		return
	}
	for _, n := range AsyncNatives(content.MintTemporalModuleTypes(r), wallClock) {
		r.RegisterNativeFunc(n)
	}
}

// wordsRegistry is a test registry with the bare time words
// (registerTimeWords).
func wordsRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r := testRegistry(t)
	registerTimeWords(r)
	return r
}

// timeRegistry is a test registry that has imported boru:time-util, as a
// program's `import "boru:time-util"` does: TimeUtil is bound to the
// module's exports and the bare add and sub carry its overloads.
func timeRegistry(t *testing.T) *core.Registry {
	t.Helper()
	return importedRegistry(t, Module())
}

// importedRegistry is a test registry offering m that has imported it.
func importedRegistry(t *testing.T, m pure.NativeModule) *core.Registry {
	t.Helper()
	r, err := newTestRegistry(m)
	if err != nil {
		t.Fatal(err)
	}
	mustRun(t, r, `import "boru:`+m.Name+`"`)
	return r
}

// fixedAt is a clock for ModuleWith that always answers at.
func fixedAt(at time.Time) func(*core.Registry) time.Time {
	return func(*core.Registry) time.Time { return at }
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

// runBoru runs input on r through an engine of its own (core.New), a
// failure failing the test.
func runBoru(t *testing.T, r *core.Registry, input []core.Value) []core.Value {
	t.Helper()
	result, err := core.New(r).Run(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return result
}

// selfMap is a flex map that holds itself.
func selfMap() core.Value {
	om := core.NewOrderedMap()
	om.Set("a", core.NewInteger(1))
	m := core.NewFlexMap(om)
	om.Set("self", m)
	return m
}

// refusedWith runs f and reports whether it raised the refusal of a value
// nested past the bound (core.IsValueTooDeep), counted once.
func refusedWith(f func() error) bool {
	before := core.ValueDepthRefusals()
	err := f()
	return core.ValueDepthRefusals()-before == 1 && core.IsValueTooDeep(err)
}
