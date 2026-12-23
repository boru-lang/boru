package model

import (
	"maps"
	"path/filepath"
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
// pure's and praxis's modules keep. Each example also runs
// (TestExamplesRun).
func TestDocsAndExamples(t *testing.T) {
	r := newRegistry(t)
	m := Module()
	desc, err := m.Resolve(r)
	if err != nil {
		t.Fatal(err)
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
			if fn.Module != owner || fn.Export != "Model" || ns != "Model" {
				t.Errorf("%s.%s: provenance %s %s, want %s Model", ns, key, fn.Module, fn.Export, owner)
			}
			if fn.Doc == "" || fn.Doc != m.Docs[key] {
				t.Errorf("%s.%s: summary %q, want the module's", ns, key, fn.Doc)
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
	if len(m.Examples) != wantFunctionExports {
		t.Errorf("examples for %d words, want every word's (%d)", len(m.Examples), wantFunctionExports)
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

// wantFunctionExports is how many functions Model exports: a word that
// goes missing fails the ratchet.
const wantFunctionExports = 5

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

// Each example does what its commentary says without a refusal. It runs
// after `import "boru:model"` on a registry whose file system is memory,
// holding model/model.jsonic, with `m` a model of that file where the
// example takes one — built where the example reads its model, watched
// where it ends a watch — and any watch it leaves is ended after it. Model.run's
// example answers a build that succeeded, and Model.model's the service
// the file declares.
func TestExamplesRun(t *testing.T) {
	m := Module()
	for _, key := range slices.Sorted(maps.Keys(m.Examples)) {
		r, mem := memRegistry(t)
		mem.Files[filepath.FromSlash("model/model.jsonic")] = []byte(`service: name: "orders"`)
		prelude := imp + "\n"
		if key != "new" {
			prelude += "def m (Model.new {path:'model/model.jsonic'})\n"
		}
		switch key {
		case "model":
			prelude += "Model.run m drop\n"
		case "stop":
			prelude += "Model.start m drop\n"
		}
		out, err := runErr(t, r, prelude+exampleSource(m.Examples[key]))
		if err != nil {
			t.Errorf("Examples[%q]: %v", key, err)
			continue
		}
		switch key {
		case "run":
			if got := core.Canon(out); got != "true" {
				t.Errorf("Examples[%q] answers %s, want true", key, got)
			}
		case "model":
			if got := core.Canon(out); got != `{name:'orders'}` {
				t.Errorf("Examples[%q] answers %s, want the service", key, got)
			}
		case "new":
			if len(out) != 0 {
				t.Errorf("Examples[%q] leaves %s, want nothing (each model is bound)", key, core.Canon(out))
			}
		}
		if key != "new" {
			run(t, r, "Model.stop m")
		}
	}
}
