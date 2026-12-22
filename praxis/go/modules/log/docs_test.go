package log

import (
	"maps"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// Every function the module exports carries its provenance and a summary
// for `describe`, and its docs and examples hold nothing stale or broken:
// each names an export, each example list is what describe shows, holds no
// blank line, and parses once its `;#` commentary is off — the ratchet
// pure's modules, boru:rand and boru:time-util keep. Each example also
// runs (TestExamplesRun). The language's own ratchet
// (lang/go/modules, TestModuleExamples) reads the language's table, which
// the module's examples left with it.
func TestDocsAndExamples(t *testing.T) {
	r := testRegistry(t)
	m := Module()
	desc, err := m.Resolve(r)
	if err != nil {
		t.Fatal(err)
	}
	if desc.Ref != "boru:log" || desc.Kind != "native" {
		t.Errorf("ref %q kind %q, want boru:log native", desc.Ref, desc.Kind)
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
			if fn.Module != "boru:log" || fn.Export != "Log" || ns != "Log" {
				t.Errorf("%s.%s: provenance %s %s, want boru:log Log", ns, key, fn.Module, fn.Export)
			}
			if fn.Doc == "" {
				t.Errorf("%s.%s: no summary", ns, key)
			}
		}
	}
	if len(fns) != wantFunctionExports {
		t.Errorf("%d function exports, want %d", len(fns), wantFunctionExports)
	}
	for _, key := range slices.Sorted(maps.Keys(m.Docs)) {
		if _, ok := fns[key]; !ok {
			t.Errorf("Docs[%q]: no function export of that name", key)
		}
	}
	if len(m.Examples) == 0 {
		t.Error("no examples")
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

// wantFunctionExports is how many functions Log exports: a word that goes
// missing fails the ratchet.
const wantFunctionExports = 29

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

// Each example does what its commentary says without a refusal: it runs
// after `import "boru:log"` on a registry whose records go to the memory
// sink, where `e` names a caught error (the error example's operand).
func TestExamplesRun(t *testing.T) {
	m := Module()
	for _, key := range slices.Sorted(maps.Keys(m.Examples)) {
		r := testRegistry(t)
		prelude := `import "boru:log" ; Log.add-sink memory/q ; Log.remove-sink console/q ; def e {message: "disk full"}` + "\n"
		if _, err := run(r, prelude+exampleSource(m.Examples[key])); err != nil {
			t.Errorf("Examples[%q]: %v", key, err)
		}
	}
}
