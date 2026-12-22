package rand

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// ModuleWith seeds the generator a registry's import builds with what its
// seed function answers for that registry: a fixed seed makes the import
// draw what `Rand.with-seed` of that seed draws. A registry builds the
// module once, so a later import there binds the same generator and the
// sequence goes on; another registry builds it again, seeded again.
func TestModuleWithSeedsEachRegistrysGenerator(t *testing.T) {
	var asked []*core.Registry
	seeded := ModuleWith(func(parent *core.Registry) int64 {
		asked = append(asked, parent)
		return 42
	})
	const draw = `import "boru:rand" Rand.int 0 1000000 Rand.int 0 1000000`
	r := testRegistry(t, seeded)
	first := canonOf(t, r, draw)
	if later := canonOf(t, r, draw); later == first {
		t.Errorf("a later import on the registry drew %s again: it binds the generator the registry built, whose sequence goes on", later)
	}
	if len(asked) != 1 || asked[0] != r {
		t.Fatalf("seed asked for %d registries, want once, for the importing one", len(asked))
	}
	other := testRegistry(t, seeded)
	if again := canonOf(t, other, draw); again != first {
		t.Errorf("another registry's import drew %s, want %s: a generator of its own, seeded again", again, first)
	}
	if len(asked) != 2 || asked[1] != other {
		t.Errorf("seed asked for %d registries, want the second for the other registry", len(asked))
	}
	if withSeed := canonOf(t, r, `def s (Rand.with-seed 42) s.int 0 1000000 s.int 0 1000000`); withSeed != first {
		t.Errorf("Rand.with-seed 42 drew %s, the import seeded 42 drew %s", withSeed, first)
	}
}

// Module and ModuleWith(nil) are the same module, seeded from the wall
// clock, with its docs and examples.
func TestModuleIsModuleWithTheWallClock(t *testing.T) {
	m, w := Module(), ModuleWith(nil)
	if m.Name != "rand" || w.Name != "rand" {
		t.Errorf("names %q and %q, want rand", m.Name, w.Name)
	}
	if len(m.Docs) == 0 || len(m.Examples) == 0 || !maps.Equal(m.Docs, w.Docs) {
		t.Error("Module and ModuleWith(nil) carry the module's docs")
	}
	if seed := wallClockSeed(nil); seed <= 0 {
		t.Errorf("wallClockSeed = %d, want the wall clock's nanoseconds", seed)
	}
}

// Natives answers the module's words under the names its methods dispatch
// to, bound to a generator seeded as asked: registered on a registry of
// its own, `rand-int 0 1000000` draws what the methods of Instance of the
// same seed draw.
func TestNativesAnswerUnderTheirNames(t *testing.T) {
	r := testRegistry(t)
	for _, n := range Natives(42) {
		r.RegisterNativeFunc(n)
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	got := canonOf(t, r, `rand-int 0 1000000 rand-int 0 1000000`)
	want := canonOf(t, testRegistry(t), `import "boru:rand" def s (Rand.with-seed 42) s.int 0 1000000 s.int 0 1000000`)
	if got != want {
		t.Errorf("Natives(42) drew %s, Rand.with-seed 42 drew %s", got, want)
	}
	inst, err := Instance(42)
	if err != nil {
		t.Fatal(err)
	}
	if keys := inst.Keys(); !slices.Equal(keys, []string{"int", "bool", "float", "string", "one-of", "list-of", "map-from"}) {
		t.Errorf("Instance's methods = %v", keys)
	}
}

// A stepless body is its own value: Rand.list-of repeats it without
// running it, and no count runs no body, even an empty one.
func TestListOfSteplessBody(t *testing.T) {
	r := randRegistry(t)
	for _, c := range []struct{ src, want string }{
		{`Rand.list-of [7] 3`, `[7 7 7]`},
		{`Rand.list-of [] 0`, `[]`},
		{`Rand.list-of [Rand.int 0 10] 0`, `[]`},
	} {
		if got := canonOf(t, r, c.src); got != c.want {
			t.Errorf("%s = %s, want %s", c.src, got, c.want)
		}
	}
}

// A break a Rand.map-from generator body raises with no loop of its own
// ends the build with no result: the enclosing loop resolves it.
func TestBreakEscapesMapFrom(t *testing.T) {
	r := testRegistry(t)
	for _, c := range []struct{ src, want string }{
		{`import "boru:rand" for 3 [Rand.map-from {a:[i break]}]`, ``},
		{`import "boru:rand" def f fn [[] [Any] [break]] end for 3 [Rand.map-from {a:[f]}] 7`, `7`},
	} {
		if got := canonOf(t, r, c.src); got != c.want {
			t.Errorf("%s = %s, want %s", c.src, got, c.want)
		}
	}
}

// The check-mode models of list-of and map-from run their generator
// bodies on the pass's registry, so a name a body binds is bound after the
// call (NUR330), and answer the declared List and Map. map-from runs only
// the values that are bodies, drops the diagnostics its bodies raise, and
// runs nothing for a schema the pass holds as a carrier.
func TestCheckModelsRunTheBodies(t *testing.T) {
	r := testRegistry(t)
	body := func(src string) core.Value {
		t.Helper()
		vals, err := parser.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		return core.NewList(vals)
	}
	bound := func(name string) string {
		t.Helper()
		v, ok := r.Defs.Top(name)
		if !ok {
			return "unbound"
		}
		return core.Canon([]core.Value{v})
	}
	carrierOf := func(out []core.Value, want *core.Type) bool {
		return len(out) == 1 && !core.IsConcrete(&out[0]) && out[0].Parent().Equal(want)
	}

	if out := listOfReturns([]core.Value{body(`def j 3 j`)}, r); !carrierOf(out, core.TList) {
		t.Errorf("listOfReturns = %s, want a List carrier", core.Canon(out))
	}
	if got := bound("j"); got != "3" {
		t.Errorf("after list-of's model, j = %s, want 3", got)
	}

	schema := core.NewOrderedMap()
	schema.Set("a", body(`def k 1 k`))
	schema.Set("b", core.NewInteger(5))
	schema.Set("c", body(`rand-test-undefined-word`))
	base := len(r.Check.Diagnostics)
	if out := mapFromReturns([]core.Value{core.NewMap(schema)}, r); !carrierOf(out, core.TMap) {
		t.Errorf("mapFromReturns = %s, want a Map carrier", core.Canon(out))
	}
	if got := bound("k"); got != "1" {
		t.Errorf("after map-from's model, k = %s, want 1", got)
	}
	if n := len(r.Check.Diagnostics); n != base {
		t.Errorf("map-from's model left %d diagnostics, want %d", n, base)
	}
	if out := mapFromReturns([]core.Value{core.NewCarrier(core.TMap)}, r); !carrierOf(out, core.TMap) {
		t.Errorf("mapFromReturns on a carrier = %s, want a Map carrier", core.Canon(out))
	}
}

// Every function the module exports carries its provenance and a summary
// for `describe`, and its docs and examples hold nothing stale or broken:
// each names an export, each example list is what describe shows, holds no
// blank line, and parses once its `;#` commentary is off — the ratchet
// pure's modules keep (pure/go/modules).
func TestDocsAndExamples(t *testing.T) {
	r := testRegistry(t)
	m := Module()
	desc, err := m.Resolve(r)
	if err != nil {
		t.Fatal(err)
	}
	if desc.Ref != "boru:rand" || desc.Kind != "native" {
		t.Errorf("ref %q kind %q, want boru:rand native", desc.Ref, desc.Kind)
	}
	fns := map[string]core.FnDefInfo{}
	for _, ns := range slices.Sorted(maps.Keys(desc.Exports)) {
		om := desc.Exports[ns]
		for _, key := range om.Keys() {
			v, _ := om.Get(key)
			fn, ok := core.FnDefCopy(v.Data())
			if !ok {
				continue
			}
			fns[key] = fn
			if fn.Module != "boru:rand" || fn.Export != "Rand" || ns != "Rand" {
				t.Errorf("%s.%s: provenance %s %s, want boru:rand Rand", ns, key, fn.Module, fn.Export)
			}
			if fn.Doc == "" {
				t.Errorf("%s.%s: no summary", ns, key)
			}
		}
	}
	if len(fns) != 8 {
		t.Errorf("%d function exports, want 8", len(fns))
	}
	for _, key := range slices.Sorted(maps.Keys(m.Docs)) {
		if _, ok := fns[key]; !ok {
			t.Errorf("Docs[%q]: no function export of that name", key)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(m.Examples)) {
		lines := m.Examples[key]
		fn, ok := fns[key]
		if !ok {
			t.Errorf("Examples[%q]: no function export of that name", key)
			continue
		}
		if len(lines) == 0 {
			t.Errorf("Examples[%q]: empty", key)
		}
		for i, line := range lines {
			if strings.TrimSpace(line) == "" {
				t.Errorf("Examples[%q][%d]: blank", key, i)
			}
		}
		if !slices.Equal(fn.Examples, lines) {
			t.Errorf("Examples[%q]: describe shows %q", key, fn.Examples)
		}
		if _, err := parser.Parse(exampleSource(lines)); err != nil {
			t.Errorf("Examples[%q]: does not parse: %v", key, err)
		}
	}
}

// exampleSource reassembles example lines into boru source: the `;#`
// commentary comes off, and lines that were only a comment drop out.
func exampleSource(lines []string) string {
	var kept []string
	for _, line := range lines {
		if i := strings.Index(line, ";#"); i >= 0 {
			line = line[:i]
		}
		if strings.TrimSpace(line) != "" {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// The module answers through the resolver a host installs, as pure's do:
// `import "boru:rand"` binds Rand, and a registry whose resolver does not
// offer it refuses the import.
func TestImportThroughTheResolver(t *testing.T) {
	r := testRegistry(t)
	if got := canonOf(t, r, `import "boru:rand" def s (Rand.with-seed 7) [10 20 30] s.one-of`); got != "10" && got != "20" && got != "30" {
		t.Errorf("one-of drew %s, want one of the list", got)
	}
	bare := testRegistry(t, pure.NativeModule{Name: "other", Build: Module().Build})
	if _, err := run(bare, `import "boru:rand"`); err == nil {
		t.Error("a resolver that does not offer boru:rand should refuse its import")
	} else if !strings.Contains(fmt.Sprint(err), "boru:rand") {
		t.Errorf("refusal %v does not name the module", err)
	}
}
