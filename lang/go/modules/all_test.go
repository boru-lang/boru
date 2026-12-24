package modules

import (
	"slices"
	"testing"

	"github.com/boru-lang/boru/pure/format/go/grammar"
	fmtmods "github.com/boru-lang/boru/pure/format/go/modules"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
	querymods "github.com/boru-lang/boru/pure/query/go/modules"
)

// moduleNamed is the language's module of that name (All).
func moduleNamed(t *testing.T, name string) pure.NativeModule {
	t.Helper()
	for _, m := range All() {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("the language offers no boru:%s", name)
	return pure.NativeModule{}
}

// The language offers each module once, in name order, and Names is
// that order: a copy each call, so a caller that sorts or overwrites
// its slice changes no other caller's.
func TestAllOffersEachModuleOnceInOrder(t *testing.T) {
	var names []string
	for _, m := range All() {
		names = append(names, m.Name)
	}
	for i := 1; i < len(names); i++ {
		if names[i-1] >= names[i] {
			t.Fatalf("All is not in strict name order at %q, %q: %v", names[i-1], names[i], names)
		}
	}
	got := Names()
	if !slices.Equal(got, names) {
		t.Fatalf("Names() = %v, want All's names %v", got, names)
	}
	got[0] = "overwritten"
	if again := Names(); again[0] != names[0] {
		t.Fatalf("a caller's change to Names' slice reached the next call: %v", again)
	}
}

// Every module the effect-free families list is the language's too:
// pure's, the format family's (with boru:parse) and the query family's.
// A module a family adds is offered once lang lists it; this is where a
// list that forgot one fails.
func TestAllOffersEveryFamilysModules(t *testing.T) {
	offered := map[string]bool{}
	for _, m := range All() {
		offered[m.Name] = true
	}
	family := append(append(append(puremods.All(), fmtmods.All()...), querymods.All()...), grammar.Parse())
	for _, m := range family {
		if !offered[m.Name] {
			t.Errorf("the language does not offer boru:%s", m.Name)
		}
	}
}

// The modules that take what the language gives them are offered with
// it: string-util has its normalize word, scry its modules word, and
// parselang reads aontu.
func TestAllOffersTheLanguagesHostedModules(t *testing.T) {
	for _, c := range []struct{ module, export string }{
		{"string-util", "normalize"},
		{"scry", "modules"},
		{"parselang", "parse_aontu"},
	} {
		if _, ok := moduleNamed(t, c.module).Docs[c.export]; !ok {
			t.Errorf("the language's boru:%s documents no %s", c.module, c.export)
		}
	}
}
