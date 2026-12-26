package test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
)

// boru:test builds on a language praxis assembles, without lang: its
// namespaces are Test and Assert, each function export carrying its
// provenance, summary and examples (the record types it exports beside
// them are not functions and carry none); its docs name exactly the
// functions it exports, its examples only those, and each example parses
// once its commentary is off.
func TestModuleExportsTheDocumentedWords(t *testing.T) {
	m := Module(host())
	if m.Name != "test" {
		t.Errorf("name %q, want test", m.Name)
	}
	desc, err := m.Resolve(newLanguage(t))
	if err != nil {
		t.Fatal(err)
	}
	if desc.Ref != "boru:test" || desc.Kind != "native" {
		t.Errorf("ref %q kind %q, want boru:test native", desc.Ref, desc.Kind)
	}
	if got := slices.Sorted(maps.Keys(desc.Exports)); !slices.Equal(got, []string{"Assert", "Test"}) {
		t.Fatalf("namespaces %v, want Assert and Test", got)
	}
	functions := map[string]string{} // export name → its namespace
	for ns, exports := range desc.Exports {
		for _, key := range exports.Keys() {
			v, _ := exports.Get(key)
			fn, ok := core.FnDefCopy(v.Data())
			if !ok {
				continue
			}
			if other, dup := functions[key]; dup {
				t.Errorf("%s.%s and %s.%s: one docs table cannot tell them apart", ns, key, other, key)
			}
			functions[key] = ns
			if fn.Module != "boru:test" || fn.Export != ns || fn.Doc != m.Docs[key] {
				t.Errorf("%s.%s: provenance %s %s, summary %q", ns, key, fn.Module, fn.Export, fn.Doc)
			}
			if !slices.Equal(fn.Examples, m.Examples[key]) {
				t.Errorf("%s.%s: describe shows %q", ns, key, fn.Examples)
			}
		}
	}
	if got, docs := slices.Sorted(maps.Keys(functions)), slices.Sorted(maps.Keys(m.Docs)); !slices.Equal(got, docs) {
		t.Errorf("functions %v, docs %v", got, docs)
	}
	if len(m.Examples) == 0 {
		t.Error("no examples")
	}
	for key, lines := range m.Examples {
		if _, ok := functions[key]; !ok {
			t.Errorf("Examples[%q]: no function export of that name", key)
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

// With no home to run in, the module is refused, naming itself.
func TestModuleRefusedWithoutAHome(t *testing.T) {
	noHome := errors.New("no home")
	h := bodymod.Host{NewRegistry: func(*core.Registry) (*core.Registry, error) { return nil, noHome }}
	if _, err := Module(h).Build(newLanguage(t)); !errors.Is(err, noHome) || !strings.HasPrefix(err.Error(), "test: init: ") {
		t.Errorf("build without a home: %v", err)
	}
}
