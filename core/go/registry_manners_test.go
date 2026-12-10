package core

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// A registry keeps its manners in a host (library manners,
// design/CLI-BASE-LAYER.0.md §4.1 and §6.5): it reports every registration
// that failed, its root context is made once, the IDs a program sees come
// from its own stream when the host seeds one, and the global type table
// takes no registration once a program has run.

// unsealBuiltin lets a test register into Builtin as if no program had run
// yet, and seals it again as it was when the test ends.
func unsealBuiltin(t *testing.T) {
	t.Helper()
	was := builtinSealed.Load()
	builtinSealed.Store(false)
	t.Cleanup(func() { builtinSealed.Store(was) })
}

// wellFormedID reports whether id is prefix followed by 12 lowercase hex
// characters, the first of them non-zero.
func wellFormedID(id, prefix string) bool {
	hex, ok := strings.CutPrefix(id, prefix)
	if !ok || len(hex) != 12 || hex[0] == '0' {
		return false
	}
	for _, c := range hex {
		if !strings.ContainsRune(idHexDigits, c) {
			return false
		}
	}
	return true
}

// TestErrReportsEveryRegistrationError: Err is nil with no failure, the
// failure itself with one, and every failure, in order, with more —
// errors.Is reaches each.
func TestErrReportsEveryRegistrationError(t *testing.T) {
	r := newTestRegistry(t)
	if err := r.Err(); err != nil {
		t.Fatalf("a registry with no failed registration reports none, got %v", err)
	}
	first, second := errors.New("first"), errors.New("second")
	one := r.Install("t/first", func(*Registry) error { return first })
	if got := r.Err(); got != one {
		t.Fatalf("one failure is reported as itself: got %v, want %v", got, one)
	}
	two := r.Install("t/second", func(*Registry) error { return second })
	got := r.Err()
	if got == one || got == two {
		t.Fatalf("two failures are reported together, got only %v", got)
	}
	if !errors.Is(got, first) || !errors.Is(got, second) {
		t.Fatalf("errors.Is reaches every failure: %v", got)
	}
	if want := one.Error() + "\n" + two.Error(); got.Error() != want {
		t.Fatalf("the failures are reported in the order they occurred: got %q, want %q", got.Error(), want)
	}
}

// TestInitRootContextOnce: a second InitRootContext leaves the root context
// the first made — and what a host set in it — where it was.
func TestInitRootContextOnce(t *testing.T) {
	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	if r.Contexts.Depth() != 0 {
		t.Fatalf("a new registry has no context yet, depth %d", r.Contexts.Depth())
	}
	r.InitRootContext()
	if r.Contexts.Depth() != 1 {
		t.Fatalf("InitRootContext makes the root context, depth %d", r.Contexts.Depth())
	}
	root := r.Contexts.Top()
	r.ContextSet("kept", NewInteger(7))
	r.InitRootContext()
	if r.Contexts.Depth() != 1 || r.Contexts.Top() != root {
		t.Fatalf("a second InitRootContext puts no new root over the first: depth %d", r.Contexts.Depth())
	}
	if v, ok := ContextStoreLookup(r, "kept"); !ok || !ValuesEqual(v, NewInteger(7)) {
		t.Fatalf("the context keeps what the host set: %v %v", v, ok)
	}
	if _, ok := ContextStoreLookup(r, "__sys"); !ok {
		t.Fatal("the root context keeps its __sys")
	}
}

// TestSeedIDsIsTheRegistrysOwn: a seeded registry mints the same IDs for the
// same seed, seeding another registry moves none of its stream, its forks
// and the sub-registries given InheritObserveHooks mint from its stream,
// and a registry with no seed — or none at all — mints from the shared one.
func TestSeedIDsIsTheRegistrysOwn(t *testing.T) {
	mint := func(r *Registry, n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = r.GenerateID("X_")
		}
		return out
	}
	seeded := func(seed int64) *Registry {
		r := newTestRegistry(t)
		r.SeedIDs(seed)
		return r
	}
	want := mint(seeded(42), 6)
	for _, id := range want {
		if !wellFormedID(id, "X_") {
			t.Fatalf("a seeded registry mints well-formed IDs, got %q", id)
		}
	}
	// A seed is mixed before it starts the count: the next seed's stream is
	// not this one shifted by an ID.
	for _, id := range mint(seeded(43), len(want)) {
		if slices.Contains(want, id) {
			t.Fatalf("a nearby seed mints an unrelated stream, but %q is in both", id)
		}
	}

	a := seeded(42)
	if got := mint(a, 2); got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("the same seed mints the same IDs: got %q, want %q", got, want[:2])
	}
	// The shared stream only goes forward — other tests may mint from it
	// meanwhile — and a seed never sets it back to the seed's count.
	b := newTestRegistry(t)
	shared := sharedIDs.n.Load()
	b.SeedIDs(42)
	if sharedIDs.n.Load() < shared {
		t.Fatal("seeding a registry sets the shared stream back")
	}
	if got := mint(b, 1)[0]; got != want[0] {
		t.Fatalf("a second registry with the seed starts its own stream: got %q, want %q", got, want[0])
	}
	// Seeding b moved none of a's stream: a goes on where it was.
	if got := mint(a, 1)[0]; got != want[2] {
		t.Fatalf("seeding another registry moved this one's stream: got %q, want %q", got, want[2])
	}
	// A fork and a sub-registry given InheritObserveHooks mint from a's
	// stream, and a goes on after them.
	if got := a.ForkConcurrent().GenerateID("X_"); got != want[3] {
		t.Fatalf("a fork mints from its parent's stream: got %q, want %q", got, want[3])
	}
	sub := newTestRegistry(t)
	sub.InheritObserveHooks(a)
	if got := sub.GenerateID("X_"); got != want[4] {
		t.Fatalf("a sub-registry given InheritObserveHooks mints from its parent's stream: got %q, want %q", got, want[4])
	}
	if got := mint(a, 1)[0]; got != want[5] {
		t.Fatalf("the registry goes on after its fork and sub-registry: got %q, want %q", got, want[5])
	}

	// A class's type ID comes from the registry's stream too.
	if id, ref := seeded(7).GenerateObjectTypeID(), seeded(7).GenerateID("T_"); id != ref || !wellFormedID(id, "T_") {
		t.Fatalf("a class's type ID comes from the registry's stream: got %q, want %q", id, ref)
	}

	// Unseeded and nil registries mint from the shared stream.
	before := sharedIDs.n.Load()
	plain := newTestRegistry(t)
	var none *Registry
	for _, id := range []string{plain.GenerateID("Y_"), none.GenerateID("Y_")} {
		if !wellFormedID(id, "Y_") {
			t.Fatalf("an unseeded registry mints well-formed IDs, got %q", id)
		}
	}
	if sharedIDs.n.Load() < before+2 {
		t.Fatal("an unseeded registry mints from the shared stream")
	}
}

// TestNewProcessWithID: a process made for a program carries the ID its
// registry minted; NewProcess mints one from the shared stream.
func TestNewProcessWithID(t *testing.T) {
	rt := NewProcessRuntime()
	defer rt.Shutdown()
	p := NewProcessWithID(rt, "P_100000000001", 1, "")
	if p.ID != "P_100000000001" || p.Runtime() != rt {
		t.Fatalf("NewProcessWithID keeps the ID it is given: %q", p.ID)
	}
	if q := NewProcess(rt, 1, ""); !wellFormedID(q.ID, "P_") || q.ID == p.ID {
		t.Fatalf("NewProcess mints an ID of its own, got %q", q.ID)
	}
}

// TestBuiltinTypesSealedOnceAProgramRuns: the global type table takes a
// registration only until a program runs (TestWt5BuiltinRegisterRefreshes-
// TypeNames registers before), and after that refuses one without writing
// it. A registration refused for another reason keeps that reason, and a
// registry's own table takes registrations as before.
func TestBuiltinTypesSealedOnceAProgramRuns(t *testing.T) {
	unsealBuiltin(t)
	r := newTestRegistry(t)
	if _, err := NewTop(r).Run([]Value{NewInteger(1)}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !builtinSealed.Load() {
		t.Fatal("a run seals the global type table")
	}
	sealBuiltinTypes()
	if !builtinSealed.Load() {
		t.Fatal("the table stays sealed")
	}
	const path = "Ideal/SealedProbe"
	if def, err := Builtin.RegisterType(path, 977601, "seal:test", nil); def != nil || err == nil ||
		!strings.Contains(err.Error(), "only while the process starts") {
		t.Fatalf("a registration after a run is refused, got %v %v", def, err)
	}
	if _, ok := ResolveBuiltinTypeName("SealedProbe"); ok {
		t.Fatal("a refused registration writes nothing")
	}
	if _, err := Builtin.RegisterType(TInteger.Path(), 977602, "seal:test", nil); err == nil ||
		!strings.Contains(err.Error(), "already registered") {
		t.Fatalf("a duplicate is refused as a duplicate, got %v", err)
	}
	dt := NewDynamicTypeTable()
	if def, err := dt.RegisterType("SealedDyn", 977603, "seal:test", nil); err != nil || def == nil {
		t.Fatalf("a registry's own table still takes a registration: %v", err)
	}
}
