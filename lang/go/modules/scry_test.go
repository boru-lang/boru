package modules

import (
	"slices"
	"strings"
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
)

// scrySeven is the self-knowledge boru:debug shipped first and boru:scry owns.
var scrySeven = []string{"body", "defs", "deps", "modules", "shape", "sig", "words"}

// scryOfLanguage is the language's boru:scry: pure's (pure/go/modules),
// given the language's list of modules (scryModule).
func scryOfLanguage(t *testing.T) native.ModuleDesc {
	t.Helper()
	desc, err := moduleNamed(t, "scry").Resolve(pcovReg(t))
	if err != nil {
		t.Fatal(err)
	}
	return desc
}

// TestScryExportsTheSelfKnowledgeWords pins NUR063's surface: the
// language's boru:scry exports exactly the seven, modules among them, and
// boru:debug still exports its copies (frozen, not removed — the
// deprecation has a timeline, not a break).
func TestScryExportsTheSelfKnowledgeWords(t *testing.T) {
	got := slices.Sorted(slices.Values(scryOfLanguage(t).Exports["Scry"].Keys()))
	if !slices.Equal(got, scrySeven) {
		t.Errorf("Scry exports %v, want %v", got, scrySeven)
	}
	desc, err := moduleNamed(t, "debug").Resolve(pcovReg(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range scrySeven {
		if _, ok := desc.Exports["Debug"].Get(w); !ok {
			t.Errorf("Debug.%s must stay exported through its deprecation", w)
		}
	}
}

// Scry.modules and Debug.modules list the language's native modules —
// those of the layers below lang it offers (Names) — each as boru:<name>,
// sorted.
func TestScryListsTheLanguagesModules(t *testing.T) {
	var want []string
	for _, n := range slices.Sorted(slices.Values(Names())) {
		want = append(want, "boru:"+n)
	}
	for _, src := range []string{`import "boru:scry" Scry.modules`, `import "boru:debug" Debug.modules`} {
		vals, err := parser.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		out, err := native.NewTop(pcovReg(t)).Run(vals)
		if err != nil || len(out) != 1 {
			t.Fatalf("%s = %v (%v)", src, out, err)
		}
		lst, err := native.AsList(out[0])
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range lst.Elems() {
			s, _ := v.AsConcreteString()
			got = append(got, s)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", src, got, want)
		}
	}
	if !slices.Contains(want, "boru:scry") || !slices.Contains(want, "boru:debug") || !slices.Contains(want, "boru:report") {
		t.Errorf("the language's modules %v lack boru:scry, boru:debug or boru:report", want)
	}
}

// TestDebugSelfKnowledgeIsDeprecatedToScry pins the describe half of the
// verdict: each Debug copy names its canonical Scry twin and the removal
// timeline, and no other Debug word is marked deprecated.
func TestDebugSelfKnowledgeIsDeprecatedToScry(t *testing.T) {
	seven := map[string]bool{}
	for _, w := range scrySeven {
		seven[w] = true
	}
	debug := moduleNamed(t, "debug")
	if len(debug.Docs) == 0 {
		t.Fatal("the language's boru:debug has no docs")
	}
	for w, doc := range debug.Docs {
		deprecated := strings.Contains(doc, "Deprecated")
		if seven[w] {
			if !deprecated || !strings.Contains(doc, "`Scry."+w+"`") || !strings.Contains(doc, "removed in") {
				t.Errorf("Debug.%s doc must mark it deprecated to Scry.%s with a timeline: %q", w, w, doc)
			}
		} else if deprecated {
			t.Errorf("Debug.%s is not one of the seven and must not be marked deprecated: %q", w, doc)
		}
	}
	m := moduleNamed(t, "scry")
	for _, w := range scrySeven {
		if doc := m.Docs[w]; doc == "" || strings.Contains(doc, "Deprecated") {
			t.Errorf("Scry.%s must be documented as the canonical word, got %q", w, doc)
		}
	}
}
