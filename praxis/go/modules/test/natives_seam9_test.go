package test

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	pure "github.com/boru-lang/boru/pure/go"
)

// w9TestHandler extracts a named test-module native handler (sig 0) for a
// white-box call that bypasses the compiler so the interpreter arms run.
func w9TestHandler(t *testing.T, parent *core.Registry, word string) core.Handler {
	t.Helper()
	for _, nf := range testNatives(parent, seeded) {
		if nf.Name == word {
			return nf.Signatures[0].DispatchHandler()
		}
	}
	t.Fatalf("test native %q not found", word)
	return nil
}

// --- test.go interpreter-path body compile failures --------------------------------

// TestW9TestBodyInterpreterRefusals drives the interpreter-path
// RequireConcreteList rejections of Test.describe (251), Test.test (303) and
// Assert.throws (447) by invoking the handlers directly with a type-literal
// List (the compiler never runs, so the closure arm is bypassed).
func TestW9TestBodyInterpreterRefusals(t *testing.T) {
	parent := newLanguage(t)
	litL := core.NewTypeLiteral(core.TList)

	if _, err := w9TestHandler(t, parent, "test-describe")(
		[]core.Value{core.NewString("g"), litL}, nil, nil, parent); err == nil {
		t.Error("Test.describe interpreter path: non-concrete body should error")
	}
	if _, err := w9TestHandler(t, parent, "test-test")(
		[]core.Value{core.NewString("n"), litL}, nil, nil, parent); err == nil {
		t.Error("Test.test interpreter path: non-concrete body should error")
	}
	if _, err := w9TestHandler(t, parent, "assert-throws")(
		[]core.Value{litL}, nil, nil, parent); err == nil {
		t.Error("Assert.throws interpreter path: non-concrete body should error")
	}
}

// TestW9TestRecordPathAndSkip drives test-record's path-collection loop
// (537-540) and its check-mode side-effect suppression (526).
func TestW9TestRecordPathAndSkip(t *testing.T) {
	parent := newLanguage(t)
	h := w9TestHandler(t, parent, "test-record")
	pathList := core.NewList([]core.Value{core.NewString("group"), core.NewString("sub")})
	args := []core.Value{
		core.NewString("case"), pathList, core.NewBoolean(false),
		core.NewNone(), core.NewNone(), core.NewNone(), core.NewInteger(3),
	}

	// 537-540: normal (non-check) record with a two-element path list.
	if _, err := h(args, nil, nil, parent); err != nil {
		t.Fatalf("test-record: %v", err)
	}

	// 526-528: check mode suppresses the side-effecting write.
	restore := parent.Check.Begin()
	defer restore()
	if !parent.Check.SkipsSideEffect() {
		t.Fatal("expected check mode to skip side effects")
	}
	if _, err := h(args, nil, nil, parent); err != nil {
		t.Fatalf("test-record (check mode): %v", err)
	}
}

// TestW9ReportSkipsNonMapResult drives report()'s non-map result skip
// (test.go:1176): a value appended to the run.results that AsMap declines.
func TestW9ReportSkipsNonMapResult(t *testing.T) {
	parent := newLanguage(t)
	run := activeRun(parent)
	run.mu.Lock()
	run.results = append(run.results, core.NewInteger(0)) // not a map
	run.mu.Unlock()
	_ = run.report() // must not panic; the non-map entry is skipped
}

// The shrinker's replay registry is the host's language with boru:rand's
// words seeded: a host whose language cannot be built has none to give,
// and the refusal is its own.
func TestSeededRegistryAnswersTheHostsRefusal(t *testing.T) {
	boom := errors.New("no language")
	h := bodymod.Host{NewRegistry: func(*core.Registry) (*core.Registry, error) { return nil, boom }}
	if r, err := seededRegistry(h, nil)(1); !errors.Is(err, boom) || r != nil {
		t.Fatalf("seededRegistry of a failing host = %v, %v; want nil and its refusal", r, err)
	}
	// A host that builds one: the language, with rand-int seeded, so two
	// registries of one seed draw alike.
	draw := func() core.Value {
		r, err := seeded(7)
		if err != nil {
			t.Fatal(err)
		}
		program, err := parser.Parse("rand-int 0 1000000")
		if err != nil {
			t.Fatal(err)
		}
		out, err := core.NewTop(r).Run(program)
		if err != nil {
			t.Fatal(err)
		}
		return out[len(out)-1]
	}
	if a, b := draw(), draw(); !core.DeepEqual(a, b) {
		t.Fatalf("two replay registries of one seed drew %v and %v", a, b)
	}
}

// The form the shrinker replays is the importing program's code — a
// generator's body, shrunk — so each replay registry is built for the
// registry that imported boru:test: the host is given that registry, which
// is how it holds the replay to the program's policy. A module imported by
// two registries replays for each on a registry built for it.
func TestSeededRegistryIsBuiltForTheImporter(t *testing.T) {
	var builtFor []*core.Registry
	h := bodymod.Host{NewRegistry: func(parent *core.Registry) (*core.Registry, error) {
		builtFor = append(builtFor, parent)
		return language()
	}}
	first, second := newLanguage(t), newLanguage(t)
	for _, importer := range []*core.Registry{first, second} {
		build := seededRegistry(h, importer)
		for range 2 {
			if _, err := build(3); err != nil {
				t.Fatal(err)
			}
		}
	}
	want := []*core.Registry{first, first, second, second}
	if len(builtFor) != len(want) {
		t.Fatalf("the host built %d registries, want %d", len(builtFor), len(want))
	}
	for i := range want {
		if builtFor[i] != want[i] {
			t.Errorf("replay %d was built for %p, want its importer %p", i, builtFor[i], want[i])
		}
	}
}

// The module gives its natives a replay builder for the registry that
// imports it: a failing property's shrink asks the host for registries for
// that importer, and for no other.
func TestModuleReplaysForItsImporter(t *testing.T) {
	var builtFor []*core.Registry
	h := bodymod.Host{NewRegistry: func(parent *core.Registry) (*core.Registry, error) {
		builtFor = append(builtFor, parent)
		return language()
	}}
	importer := newLanguage(t)
	importer.Modules.Resolver = pure.NativeResolver(Module(h))
	program, err := parser.Parse(`import "boru:test"
		(Test.check-prop "under 50" [r.int 0 100] [50 lt] 20 7 200) get "shrunk-input"`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := core.NewTop(importer).Run(program); err != nil {
		t.Fatal(err)
	}
	// The first registry is the module's home; the rest are replays.
	if len(builtFor) < 2 {
		t.Fatalf("the host built %d registries: the shrinker replayed nothing", len(builtFor))
	}
	for i, parent := range builtFor {
		if parent != importer {
			t.Errorf("registry %d was built for %p, want the importer %p", i, parent, importer)
		}
	}
}
