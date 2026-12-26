package sift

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

// boru:sift builds on a language praxis assembles, without lang: its
// namespace is Sift, each export a function carrying its provenance,
// summary and examples; its docs name exactly what it exports, its
// examples only what it exports, and each example parses once its
// commentary is off.
func TestModuleExportsTheDocumentedWords(t *testing.T) {
	m := Module(host())
	if m.Name != "sift" {
		t.Errorf("name %q, want sift", m.Name)
	}
	desc, err := m.Resolve(newParent(t, host()))
	if err != nil {
		t.Fatal(err)
	}
	if desc.Ref != "boru:sift" || desc.Kind != "native" {
		t.Errorf("ref %q kind %q, want boru:sift native", desc.Ref, desc.Kind)
	}
	if got := slices.Sorted(maps.Keys(desc.Exports)); !slices.Equal(got, []string{"Sift"}) {
		t.Fatalf("namespaces %v, want Sift", got)
	}
	exports := desc.Exports["Sift"]
	keys := slices.Sorted(slices.Values(exports.Keys()))
	if docs := slices.Sorted(maps.Keys(m.Docs)); !slices.Equal(keys, docs) {
		t.Errorf("exports %v, docs %v", keys, docs)
	}
	if len(m.Examples) == 0 {
		t.Error("no examples")
	}
	for key, lines := range m.Examples {
		if !slices.Contains(keys, key) {
			t.Errorf("Examples[%q]: no export of that name", key)
		}
		if _, err := parser.Parse(exampleSource(lines)); err != nil {
			t.Errorf("Examples[%q] does not parse: %v", key, err)
		}
	}
	for _, key := range keys {
		v, _ := exports.Get(key)
		fn, ok := core.FnDefCopy(v.Data())
		if !ok {
			t.Errorf("Sift.%s is not a function", key)
			continue
		}
		if fn.Module != "boru:sift" || fn.Export != "Sift" || fn.Doc != m.Docs[key] {
			t.Errorf("Sift.%s: provenance %s %s, summary %q", key, fn.Module, fn.Export, fn.Doc)
		}
		if !slices.Equal(fn.Examples, m.Examples[key]) {
			t.Errorf("Sift.%s: describe shows %q", key, fn.Examples)
		}
	}
}

// The words that match no pattern answer on that language as their
// examples say.
func TestFamiliesAndParse(t *testing.T) {
	parent := newParent(t, host())
	if got := canonRun(t, parent, `import "boru:sift"  Sift.families`); got != "[kv/q blocks/q columns/q dsv/q fixed/q pattern/q]" {
		t.Errorf("Sift.families = %s", got)
	}
	if got := canonRun(t, parent, `Sift.parse kv/q {sep:':'} "a: 1\nb: 2"`); got != "{a:'1' b:'2'}" {
		t.Errorf("Sift.parse = %s, want {a:'1' b:'2'}", got)
	}
}

// The module's settings: a coverage run sees its body as boru:sift, and
// its home takes none of the importer's slots, whatever the host names.
func TestModuleSettings(t *testing.T) {
	h := host("slot-env")
	parent := newParent(t, h)
	if err := parent.Capabilities.Set("slot-env", "the program's"); err != nil {
		t.Fatal(err)
	}
	desc, err := Module(h).Resolve(parent)
	if err != nil {
		t.Fatal(err)
	}
	if src, ok := parent.CoverSource("boru:sift"); !ok || src != source {
		t.Error("the importer has not got the body as the coverage source boru:sift")
	}
	if desc.Src.CoverID() != "boru:sift" {
		t.Errorf("the home's coverage id is %q", desc.Src.CoverID())
	}
	if _, ok, _ := desc.Src.Capabilities.Get("slot-env"); ok {
		t.Error("the home took an importer's slot")
	}
}

// With no home to run in, the module is refused, naming itself.
func TestModuleRefusedWithoutAHome(t *testing.T) {
	noHome := errors.New("no home")
	h := bodymod.Host{NewRegistry: func(*core.Registry) (*core.Registry, error) { return nil, noHome }}
	if _, err := Module(h).Build(newParent(t, h)); !errors.Is(err, noHome) || !strings.HasPrefix(err.Error(), "sift: init: ") {
		t.Errorf("build without a home: %v", err)
	}
}
