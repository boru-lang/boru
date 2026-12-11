package help

import (
	"strings"
	"testing"
)

// TestEachWordHasOneEntry: the registry is built from the per-file lists
// (entrySets), and a word entered in two of them would leave only the
// later entry standing, silently.
func TestEachWordHasOneEntry(t *testing.T) {
	where := map[string]int{}
	total := 0
	for i, set := range entrySets {
		for _, e := range set {
			total++
			if j, twice := where[e.Word]; twice {
				t.Errorf("%q has two help entries, in lists %d and %d", e.Word, j, i)
			}
			where[e.Word] = i
		}
	}
	if total != len(registry) {
		t.Errorf("the lists hold %d entries, the registry %d", total, len(registry))
	}
	for word, e := range registry {
		if e.Word != word {
			t.Errorf("registry[%q] holds the entry for %q", word, e.Word)
		}
	}
}

// TestIndexEntriesKeepsTheLaterOfTwo pins what TestEachWordHasOneEntry
// guards against: of two entries for one word, the later stands.
func TestIndexEntriesKeepsTheLaterOfTwo(t *testing.T) {
	first := &Entry{Word: "twice", Summary: "first"}
	later := &Entry{Word: "twice", Summary: "later"}
	once := &Entry{Word: "once", Summary: "once"}
	index := indexEntries([][]*Entry{{first, once}, {later}})
	if len(index) != 2 || index["twice"] != later || index["once"] != once {
		t.Errorf("indexEntries = %v, want twice: the later entry, once: its one", index)
	}
}

// TestAnExampleTwoSignaturesShareIsShownOnce: Integer and Any draw their
// example values from separate lists that begin alike, so a word taking
// either yields one expression from both signatures. It is generated, and
// shown, once.
func TestAnExampleTwoSignaturesShareIsShownOnce(t *testing.T) {
	info := FuncInfo{
		Name:        "w13-either",
		ForwardArgs: true,
		Sigs: []SigInfo{
			w4Sig([]string{"Integer"}, []string{"Integer"}),
			w4Sig([]string{"Any"}, []string{"Any"}),
		},
	}
	exprs := ExampleExprs(info)
	if len(exprs) != 1 || exprs[0] != "w13-either 2" {
		t.Errorf("ExampleExprs = %q, want the one expression [w13-either 2]", exprs)
	}
	out := FormatDynamic(info)
	if n := strings.Count(out, "\n  w13-either 2 "); n != 1 {
		t.Errorf("the shared example is shown %d times, want once:\n%s", n, out)
	}

	// Two signatures over different values show both.
	info.Sigs[1] = w4Sig([]string{"String"}, []string{"String"})
	if exprs := ExampleExprs(info); len(exprs) != 2 {
		t.Errorf("ExampleExprs = %q, want two expressions", exprs)
	}
}

// TestAModuleExportsOwnExamplesWin: a module export's hand-authored
// examples (FuncInfo.Examples) describe that export, so they are shown in
// place of a same-named core word's entry examples and of the generated
// ones.
func TestAModuleExportsOwnExamplesWin(t *testing.T) {
	info := FuncInfo{
		Name:        "W13.own",
		ForwardArgs: true,
		Sigs:        []SigInfo{w4Sig([]string{"Integer"}, []string{"Integer"})},
		Entry:       &Entry{Word: "own", Summary: "core's own", Examples: []string{"own 1 ;# core"}},
		Module:      "boru:w13",
		Doc:         "the export's own",
		Examples:    []string{"W13.own 5 ;# 6"},
	}
	out := FormatDynamic(info)
	if !strings.Contains(out, "\n  W13.own 5 ;# 6\n") {
		t.Errorf("the export's example is missing:\n%s", out)
	}
	if strings.Contains(out, "own 1 ;# core") || strings.Contains(out, "W13.own 2") {
		t.Errorf("the core entry's or a generated example is shown with the export's own:\n%s", out)
	}

	// Without its own, the export shows the generated examples.
	info.Examples, info.Entry = nil, nil
	if out := FormatDynamic(info); !strings.Contains(out, "\n  W13.own 2 ") {
		t.Errorf("the generated example is missing:\n%s", out)
	}
}
