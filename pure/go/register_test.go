package pure_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// wordSet is a set the package holds: the name it installs under, its
// installer and the words it brings, sorted.
type wordSet struct {
	name    string
	install func(*core.Registry) error
	words   []string
}

// sets are the sets Register installs.
var sets = []wordSet{
	{"pure/accessor", pure.InstallAccessor,
		[]string{"dotr", "getr", "has"}},
	{"pure/arithmetic", pure.InstallArithmetic,
		[]string{"add", "div", "mod", "mul", "pow", "sub", "with-decimal"}},
	{"pure/array", pure.InstallArray,
		[]string{"each", "fold", "for-each", "inner", "iota", "outer", "range", "reverse", "scan", "shed", "take"}},
	{"pure/boolean", pure.InstallBoolean,
		[]string{"all", "and", "any", "not", "or", "otherwise", "xor"}},
	{"pure/bytes", pure.InstallBytes,
		[]string{"Binary", "BinarySpec", "add", "convert", "slice", "unpack", "unpack-prefix"}},
	{"pure/comparison", pure.InstallComparison,
		[]string{"between", "cmp", "deq", "eq", "gt", "gte", "lt", "lte", "neq", "tcmp"}},
	{"pure/error", pure.InstallError,
		[]string{"dot", "get", "raise"}},
	{"pure/flex", pure.InstallFlex,
		[]string{"append", "flex", "node"}},
	{"pure/inspect", pure.InstallInspect,
		[]string{"canon", "inspect"}},
	{"pure/list", pure.InstallList,
		[]string{"filter", "flatten", "join", "pop", "push", "shift", "size", "slice", "stack", "unshift"}},
	{"pure/make", pure.InstallMake,
		[]string{"make"}},
	{"pure/map", pure.InstallMap,
		[]string{"keys", "vals"}},
	{"pure/module", pure.InstallModule,
		[]string{"export", "import", "module"}},
	{"pure/quote", pure.InstallQuote,
		[]string{"codequote", "quote", "reach", "referent", "word"}},
	{"pure/sort", pure.InstallSort,
		[]string{"sort"}},
	{"pure/storage", pure.InstallStorage,
		[]string{"context", "del", "dot", "get", "set"}},
	{"pure/types", pure.InstallTypes,
		[]string{"as", "base", "behave", "class", "convert", "enum", "exposes", "guard", "is", "istype", "pathof", "refine", "surface", "tall", "tand", "tany", "teq", "tis", "tnot", "tor", "typeof"}},
	{"pure/unify", pure.InstallUnify,
		[]string{"unify"}},
	{"pure/unpack", pure.InstallUnpack,
		[]string{"unpack"}},
	{"pure/valof", pure.InstallValof,
		[]string{"apply", "force-arity", "forward-args", "rebind", "stack-args", "usurp", "valof"}},
	{"pure/walk", pure.InstallWalk,
		[]string{"walk"}},
	{"pure/xml", pure.InstallXml,
		[]string{"xml-attr", "xml-elem", "xml-text"}},
}

// optInSets are the sets Register leaves out, which a host installs on its
// own: the macro words, with which a program writes code.
var optInSets = []wordSet{
	{"pure/macro", pure.InstallMacro,
		[]string{"emit", "gensym", "macro", "macroexpand", "mini", "parse", "splice", "unquote"}},
}

// everySet is every set the package holds: Register's and the opt-in ones.
func everySet() []wordSet { return slices.Concat(sets, optInSets) }

// newRegistry is a kernel registry with its root context and nothing else.
func newRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	r.InitRootContext()
	return r
}

// added is the words r has that a kernel registry does not, sorted.
func added(t *testing.T, r *core.Registry) []string {
	t.Helper()
	kernel := newRegistry(t).RegisteredWordNames()
	var out []string
	for _, name := range r.RegisteredWordNames() {
		if !slices.Contains(kernel, name) {
			out = append(out, name)
		}
	}
	return out
}

// table is r's signature count per word.
func table(r *core.Registry) map[string]int {
	out := map[string]int{}
	for _, name := range r.RegisteredWordNames() {
		if def := r.Lookup(name); def != nil {
			out[name] = len(def.Signatures)
		}
	}
	return out
}

// Each set installs alone: its own words and nothing else, on a registry
// that has no other set.
func TestSetsInstallAlone(t *testing.T) {
	for _, set := range everySet() {
		r := newRegistry(t)
		if err := set.install(r); err != nil {
			t.Fatalf("%s: %v", set.name, err)
		}
		r.MarkReady()
		if err := r.Err(); err != nil {
			t.Fatalf("%s: %v", set.name, err)
		}
		if !r.Installed(set.name) {
			t.Errorf("%s is recorded as installed", set.name)
		}
		if got := added(t, r); !slices.Equal(got, set.words) {
			t.Errorf("%s installs %v, want %v", set.name, got, set.words)
		}
		for _, other := range everySet() {
			if other.name != set.name && r.Installed(other.name) {
				t.Errorf("%s installs %s too", set.name, other.name)
			}
		}
	}
}

// Register installs every set but the opt-in ones, and the words are
// theirs and no others.
func TestRegisterInstallsEverySet(t *testing.T) {
	r := newRegistry(t)
	if err := pure.Register(r); err != nil {
		t.Fatal(err)
	}
	r.MarkReady()
	var want []string
	for _, set := range sets {
		if !r.Installed(set.name) {
			t.Errorf("Register installs %s", set.name)
		}
		want = append(want, set.words...)
	}
	for _, set := range optInSets {
		if r.Installed(set.name) {
			t.Errorf("Register installs %s, which a host opts in to", set.name)
		}
	}
	slices.Sort(want)
	want = slices.Compact(want)
	if got := added(t, r); !slices.Equal(got, want) {
		t.Errorf("Register installs %v, want %v", got, want)
	}
}

// A set is installed once per registry: installing it again, alone or
// through Register, before the registry is ready or after, adds no
// signature. And the order the sets come in makes the same table. The
// tables are of ready registries: the scalar defaults are a finishing step
// (pure/scalar-op-defaults), which runs when a registry is marked ready.
// Every set is Register's and the opt-in ones.
func TestSetsInstallOnce(t *testing.T) {
	single := newRegistry(t)
	if err := pure.Register(single); err != nil {
		t.Fatal(err)
	}
	for _, set := range optInSets {
		if err := set.install(single); err != nil {
			t.Fatal(err)
		}
	}
	single.MarkReady()
	once := table(single)

	r := newRegistry(t)
	if err := pure.Register(r); err != nil {
		t.Fatal(err)
	}
	for _, set := range everySet() {
		if err := set.install(r); err != nil {
			t.Fatal(err)
		}
	}
	r.MarkReady()
	if err := pure.Register(r); err != nil {
		t.Fatal(err)
	}
	if again := table(r); !maps.Equal(once, again) {
		t.Errorf("a second install changes the table:\n once  %v\n again %v", once, again)
	}

	reversed := newRegistry(t)
	all := everySet()
	for i := len(all) - 1; i >= 0; i-- {
		if err := all[i].install(reversed); err != nil {
			t.Fatal(err)
		}
	}
	reversed.MarkReady()
	if other := table(reversed); !maps.Equal(once, other) {
		t.Errorf("the sets in the other order make another table:\n in order %v\n reversed %v", once, other)
	}
}

// A set installed on a ready registry is followed by the registry's
// finishing steps, and Register returns the first failure: a step that
// fails makes the install fail.
func TestRegisterReturnsAFinishingStepsFailure(t *testing.T) {
	r := newRegistry(t)
	r.MarkReady()
	boom := errors.New("boom")
	r.AddFinisher("test/fails", func(*core.Registry, map[string]bool) error { return boom })
	if err := pure.Register(r); !errors.Is(err, boom) {
		t.Fatalf("Register returns the finishing step's failure, got %v", err)
	}
	if err := r.Err(); err == nil || !strings.Contains(err.Error(), "finish test/fails") {
		t.Fatalf("the failure is recorded with the step's name, got %v", err)
	}
}

// Register folds in the registry's own error list: a failure recorded
// before it ran, by a set of the host's, is what it returns, though its
// own sets installed.
func TestRegisterReturnsAnEarlierFailure(t *testing.T) {
	r := newRegistry(t)
	boom := errors.New("boom")
	if err := r.Install("test/fails", func(*core.Registry) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("the host's set fails, got %v", err)
	}
	if err := pure.Register(r); !errors.Is(err, boom) {
		t.Fatalf("Register returns the earlier failure, got %v", err)
	}
	for _, set := range sets {
		if !r.Installed(set.name) {
			t.Errorf("Register installs %s all the same", set.name)
		}
	}
}
