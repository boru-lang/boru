package debug

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// errBoom is the error the tests' failing hosts and finishing steps answer.
var errBoom = errors.New("boom")

// wantExports is what Debug exports on a host that lends both inputs, in
// the order the module builds them: the printing and inspecting words,
// Debug.modules, the measuring words, Debug.disasm, the runtime's words,
// stepping and the dashboard.
var wantExports = []string{
	"tap", "label", "dump", "assert", "todo",
	"parse", "deps", "explain", "words", "defs", "modules",
	"sizeof", "shape", "steps", "time", "bench", "trace", "profile", "sig", "body", "watch",
	"disasm",
	"stack", "heap", "gc",
	"step", "break", "break-when", "run-stepped",
	"dashboard", "widget",
}

// boru:debug builds on a language praxis assembles, without lang: its one
// namespace is Debug, each export carrying its provenance, summary and
// examples; its docs name exactly the words it exports, its examples only
// those, and each example parses once its commentary is off.
func TestModuleExportsTheDocumentedWords(t *testing.T) {
	m := Module(host())
	if m.Name != "debug" {
		t.Errorf("name %q, want debug", m.Name)
	}
	desc, err := m.Resolve(newLanguage(t))
	if err != nil {
		t.Fatal(err)
	}
	if desc.Ref != "boru:debug" || desc.Kind != "native" {
		t.Errorf("ref %q kind %q, want boru:debug native", desc.Ref, desc.Kind)
	}
	if got := slices.Sorted(maps.Keys(desc.Exports)); !slices.Equal(got, []string{"Debug"}) {
		t.Fatalf("namespaces %v, want Debug", got)
	}
	exports := desc.Exports["Debug"]
	if got := exports.Keys(); !slices.Equal(got, wantExports) {
		t.Errorf("exports %v,\nwant %v", got, wantExports)
	}
	for _, key := range exports.Keys() {
		v, _ := exports.Get(key)
		fn, ok := core.FnDefCopy(v.Data())
		if !ok {
			t.Errorf("Debug.%s is not a function", key)
			continue
		}
		if fn.Module != "boru:debug" || fn.Export != "Debug" || fn.Doc == "" || fn.Doc != m.Docs[key] {
			t.Errorf("Debug.%s: provenance %s %s, summary %q", key, fn.Module, fn.Export, fn.Doc)
		}
		if !slices.Equal(fn.Examples, m.Examples[key]) {
			t.Errorf("Debug.%s: describe shows %q", key, fn.Examples)
		}
	}
	if got, docs := slices.Sorted(slices.Values(exports.Keys())), slices.Sorted(maps.Keys(m.Docs)); !slices.Equal(got, docs) {
		t.Errorf("exports %v, docs %v", got, docs)
	}
	if len(m.Examples) == 0 {
		t.Error("no examples")
	}
	for key, lines := range m.Examples {
		if _, ok := exports.Get(key); !ok {
			t.Errorf("Examples[%q]: no export of that name", key)
		}
		for i, line := range lines {
			if strings.TrimSpace(line) == "" {
				t.Errorf("Examples[%q][%d]: blank", key, i)
			}
		}
		if _, err := parser.Parse(exampleSource(lines)); err != nil {
			t.Errorf("Examples[%q] does not parse: %v", key, err)
		}
	}
}

// exampleSource is an example's lines without their `;#` commentary.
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

// Each example runs as its commentary says, on the test host after the
// import: `expensive-thing`, the body the timing examples stand for, is a
// definition of the prelude's. Debug.todo's example raises the refusal it
// promises.
func TestExamplesRun(t *testing.T) {
	m := Module(host())
	for _, key := range slices.Sorted(maps.Keys(m.Examples)) {
		src := `import "boru:debug" def expensive-thing 3` + "\n" + exampleSource(m.Examples[key])
		_, err := run(t, newLanguage(t), src)
		if key == "todo" {
			if err == nil || !strings.Contains(err.Error(), "not_implemented") {
				t.Errorf("Examples[%q]: %v, want the not_implemented refusal", key, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("Examples[%q]: %v", key, err)
		}
	}
}

// What a host does not lend, the module does not offer: without the
// module names there is no Debug.modules, without a registry no
// Debug.disasm — neither as an export, nor in the docs or the examples.
// Each input alone offers its word and no other.
func TestModuleOffersOnlyWhatTheHostLends(t *testing.T) {
	names := func() []string { return nil }
	for _, c := range []struct {
		name string
		h    Host
		want map[string]bool
	}{
		{"nothing lent", Host{}, map[string]bool{"modules": false, "disasm": false}},
		{"module names", Host{ModuleNames: names}, map[string]bool{"modules": true, "disasm": false}},
		{"a registry", Host{NewRegistry: forAnyParent(bare)}, map[string]bool{"modules": false, "disasm": true}},
		{"both", host(), map[string]bool{"modules": true, "disasm": true}},
	} {
		m := Module(c.h)
		desc, err := m.Resolve(newLanguage(t))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		exports := desc.Exports["Debug"]
		if got, want := len(exports.Keys()), len(wantExports)-countFalse(c.want); got != want {
			t.Errorf("%s: %d exports, want %d", c.name, got, want)
		}
		for word, offered := range c.want {
			if _, ok := exports.Get(word); ok != offered {
				t.Errorf("%s: Debug.%s exported %v, want %v", c.name, word, ok, offered)
			}
			if _, ok := m.Docs[word]; ok != offered {
				t.Errorf("%s: Docs[%q] present %v, want %v", c.name, word, ok, offered)
			}
		}
		if _, ok := m.Examples["disasm"]; ok != c.want["disasm"] {
			t.Errorf("%s: Examples[disasm] present %v, want %v", c.name, ok, c.want["disasm"])
		}
	}
}

// countFalse is how many of want's words are not offered.
func countFalse(want map[string]bool) int {
	n := 0
	for _, offered := range want {
		if !offered {
			n++
		}
	}
	return n
}

// Debug.modules answers the import id of each name the host's ModuleNames
// gives, asking it each time it is called.
func TestModulesListsTheHostsNames(t *testing.T) {
	calls := 0
	h := Host{ModuleNames: func() []string { calls++; return []string{"debug", "fmt"} }}
	r := languageOn(t, h)
	out, err := run(t, r, `import "boru:debug" Debug.modules Debug.modules`)
	if err != nil {
		t.Fatal(err)
	}
	if got := core.Canon(out); got != `['boru:debug' 'boru:fmt'] ['boru:debug' 'boru:fmt']` {
		t.Errorf("Debug.modules answered %s", got)
	}
	if calls != 2 {
		t.Errorf("ModuleNames called %d times for two calls of Debug.modules", calls)
	}
}

// The module's natives register on a home of their own: building it
// leaves the importer's words as they were.
func TestModuleBuildsOnAHomeOfItsOwn(t *testing.T) {
	r := newLanguage(t)
	if _, err := Module(host()).Build(r); err != nil {
		t.Fatal(err)
	}
	if r.Lookup("debug-tap") != nil {
		t.Error("building the module registered debug-tap on the importer")
	}
}
