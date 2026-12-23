package describe

import (
	"bytes"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Index is the body of the 0-arg `describe`: a categorised guide to words
// plus the module catalog and the drill-in forms.
func TestIndex(t *testing.T) {
	var b bytes.Buffer
	Index(&b)
	out := b.String()
	for _, want := range []string{
		"Words:", "math", "compare", // category headers
		"Modules", "type-util", // module catalog
		"describe <category>", "describe \"boru:<module>:<word>\"", // drill-in
	} {
		if !strings.Contains(out, want) {
			t.Errorf("Index missing %q in:\n%s", want, out)
		}
	}
}

// Name resolves a bare category name to its group listing.
func TestNameCategory(t *testing.T) {
	out := described(reg(t), "math")
	if !strings.Contains(out, "math —") || !strings.Contains(out, "add") {
		t.Errorf("expected math category with 'add', got:\n%s", out)
	}
	// A word from another category must not leak into the listing (anchor on
	// the line format so we don't match "concat" inside add's "concatenate").
	if strings.Contains(out, "\n  concat ") {
		t.Errorf("string word 'concat' should not be listed under math")
	}
}

// Name resolves a registered word to its live docs.
func TestNameWord(t *testing.T) {
	out := described(reg(t), "add")
	for _, want := range []string{"add —", "Signatures:", "Examples:"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in word docs, got:\n%s", want, out)
		}
	}
}

// An unrecognised name that is neither word, category, nor loadable module
// reports that nothing is known by it.
func TestNameUnknown(t *testing.T) {
	if out := described(reg(t), "definitely_not_a_word_or_module"); !strings.Contains(out, "no description available") {
		t.Errorf("expected 'no description available', got:\n%s", out)
	}
}

// With no registry, Name answers what needs none — a category and a
// word's static entry — and a module, which needs a registry to load it,
// is reported as not loaded rather than dereferencing the registry.
func TestNameWithoutRegistry(t *testing.T) {
	if out := described(nil, "math"); !strings.Contains(out, "math —") {
		t.Errorf("a category needs no registry, got:\n%s", out)
	}
	if out := described(nil, "add"); !strings.Contains(out, "add") || strings.Contains(out, "no description") {
		t.Errorf("a word's static entry needs no registry, got:\n%s", out)
	}
	if out := described(nil, "type-util"); !strings.Contains(out, `no description available for "type-util"`) {
		t.Errorf("a bare module name with no registry, got:\n%s", out)
	}
	out := described(nil, "boru:type-util")
	if !strings.Contains(out, `cannot load module "boru:type-util"`) || !strings.Contains(out, errNoRegistry.Error()) {
		t.Errorf("a module reference with no registry, got:\n%s", out)
	}
}

// splitModulePath separates the colon forms describe accepts.
func TestSplitModulePath(t *testing.T) {
	cases := []struct {
		in, modRef, word string
	}{
		{"boru:type-util", "boru:type-util", ""},
		{"boru:type-util:tpartial", "boru:type-util", "tpartial"},
		{"type-util:tpartial", "type-util", "tpartial"},
		{"./lib.boru:double", "./lib.boru", "double"},
		{"boru:type-util:", "boru:type-util", ""},
	}
	for _, c := range cases {
		modRef, word := splitModulePath(c.in)
		if modRef != c.modRef || word != c.word {
			t.Errorf("splitModulePath(%q) = (%q,%q); want (%q,%q)", c.in, modRef, word, c.modRef, c.word)
		}
	}
}

// Name describes a module and one word of it: a file module, a bare module
// found under .boru/, a built-in through the registry's native resolver
// (spelt with or without boru:), and an export of a module the program has
// imported; and it reports a module it cannot load and a word a module does
// not export.
func TestNameModules(t *testing.T) {
	r := memRegistry(t, map[string]string{
		// A plain file module with a fn export, a type export, and a value.
		"/mods/util/index.boru": `
def twice fn [[x:Integer] [Integer] [x mul 2]]
def Color refine Integer
export "Util" {twice: twice/v Color: Color msg: "hello"}
`,
		// A bare module resolvable by the .boru search walk.
		"/proj/.boru/mymod/index.boru": `export "My" {v: 5}`,
	})
	cases := []struct {
		name string
		want []string
	}{
		// A file module: bare path (fallthrough) and colon-form word lookup.
		{"/mods/util/index.boru", []string{"Util.twice", "Words (call as <export>.<word>):"}},
		{"/mods/util/index.boru:twice", []string{"Util.twice — ", "Util.twice x"}},
		{"/mods/util/index.boru:nope", []string{`no exported word "nope"`, "Exported words: Util.Color Util.msg Util.twice"}},
		// A bare name that is a module under .boru/.
		{"mymod", []string{"mymod\n", "My.v", `Load with import "mymod"`}},
		// A built-in through the resolver, with and without the boru: prefix,
		// and the catalogue's summary line.
		{"boru:type-util", []string{"boru:type-util — ", "TypeUtil.tpartial"}},
		{"type-util:tpartial", []string{"TypeUtil.tpartial"}},
		{"type-util", []string{"boru:type-util — "}},
		// What cannot be loaded or is not there.
		{"boru:zzz", []string{`cannot load module "boru:zzz"`}},
		{"w4-no-such-name", []string{"no description available"}},
	}
	for _, c := range cases {
		out := described(r, c.name)
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Errorf("describe %s: missing %q in:\n%s", c.name, w, out)
			}
		}
	}

	// An imported namespace's dotted export renders its word's help.
	if _, err := runSrc(r, `import "boru:type-util"`); err != nil {
		t.Fatal(err)
	}
	if out := described(r, "TypeUtil.tpartial"); !strings.Contains(out, "TypeUtil.tpartial — ") || !strings.Contains(out, "Module: boru:type-util") {
		t.Errorf("describe imported dotted word:\n%s", out)
	}
}

// writeModuleDesc renders the summary line when the ref names a catalogued
// built-in; exportInfoFromDesc skips an export that is not a function and a
// nil export map, and exportWordNames lists what there is.
func TestWriteModuleDescBuiltinSummary(t *testing.T) {
	desc := core.ModuleDesc{Exports: map[string]*core.OrderedMap{}}
	em := core.NewOrderedMap()
	em.Set("info", core.NewInteger(1))
	desc.Exports["Log"] = em
	var buf bytes.Buffer
	writeModuleDesc(&buf, "boru:log", desc)
	if out := buf.String(); !strings.Contains(out, "boru:log — ") || !strings.Contains(out, "Log.info") {
		t.Errorf("writeModuleDesc builtin:\n%s", out)
	}
	desc.Exports["Nil"] = nil
	if info := exportInfoFromDesc(desc, "info"); info != nil {
		t.Error("a non-fn export should not produce FuncInfo")
	}
	if names := exportWordNames(desc); len(names) != 1 || names[0] != "Log.info" {
		t.Errorf("exportWordNames = %v", names)
	}
}
