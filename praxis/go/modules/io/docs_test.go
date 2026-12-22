package io

import (
	"bytes"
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
// pure's modules, boru:rand, boru:time-util and boru:log keep. Each example
// also runs (TestExamplesRun). The language's own ratchet (lang/go/modules,
// TestModuleExamples) reads the language's table, which the module's
// examples left with it.
func TestDocsAndExamples(t *testing.T) {
	r := testRegistry(t)
	m := Module()
	desc, err := m.Resolve(r)
	if err != nil {
		t.Fatal(err)
	}
	if desc.Ref != "boru:io" || desc.Kind != "native" {
		t.Errorf("ref %q kind %q, want boru:io native", desc.Ref, desc.Kind)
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
			if fn.Module != "boru:io" || fn.Export != "IO" || ns != "IO" {
				t.Errorf("%s.%s: provenance %s %s, want boru:io IO", ns, key, fn.Module, fn.Export)
			}
			if fn.Doc == "" {
				t.Errorf("%s.%s: no summary", ns, key)
			}
		}
	}
	if len(fns) != wantFunctionExports {
		t.Errorf("%d function exports, want %d", len(fns), wantFunctionExports)
	}
	// The list and remove exports are word extensions: an import adds
	// their overloads to the importer's own list and remove.
	for _, key := range []string{"list", "remove"} {
		v, _ := desc.Exports["IO"].Get(key)
		if fn, ok := core.IsWordExtension(v); !ok || fn.Extends != key {
			t.Errorf("IO.%s: not an extension of the bare %s", key, key)
		}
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

// wantFunctionExports is how many functions IO exports, the list and
// remove extensions among them: a word that goes missing fails the
// ratchet.
const wantFunctionExports = 34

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
// after `import "boru:io"` on the in-memory file system, so it touches no
// disk, over the files the examples name — /tmp/a.txt holding "hello" and
// /tmp/big.log — with the streams captured.
func TestExamplesRun(t *testing.T) {
	m := Module()
	for _, key := range slices.Sorted(maps.Keys(m.Examples)) {
		r := seam5Reg(t)
		var out, errOut bytes.Buffer
		r.Output, r.ErrOutput = &out, &errOut
		mem := setupMemFS(t, r)
		for path, body := range map[string]string{"/tmp/a.txt": "hello", "/tmp/big.log": "one\ntwo\n"} {
			if err := mem.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		toks, err := parser.Parse(`import "boru:io"` + "\n" + exampleSource(m.Examples[key]))
		if err != nil {
			t.Fatalf("Examples[%q]: %v", key, err)
		}
		if _, err := core.NewTop(r).Run(toks); err != nil {
			t.Errorf("Examples[%q]: %v", key, err)
		}
	}
}
