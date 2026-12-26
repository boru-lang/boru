package repl

import (
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
)

// boru:repl builds on a language praxis assembles, without lang: its
// namespace is Repl, each export a function carrying its provenance, the
// summary describe shows and its examples; its docs name exactly what it
// exports, its examples only those, and each example parses once its
// commentary is off.
func TestModuleExportsTheDocumentedWords(t *testing.T) {
	m := Module(host())
	if m.Name != "repl" {
		t.Errorf("name %q, want repl", m.Name)
	}
	desc, err := m.Resolve(newParent(t, host()))
	if err != nil {
		t.Fatal(err)
	}
	if desc.Ref != "boru:repl" || desc.Kind != "native" {
		t.Errorf("ref %q kind %q, want boru:repl native", desc.Ref, desc.Kind)
	}
	if got := slices.Sorted(maps.Keys(desc.Exports)); !slices.Equal(got, []string{"Repl"}) {
		t.Fatalf("namespaces %v, want Repl", got)
	}
	exports := desc.Exports["Repl"]
	if got, want := slices.Sorted(slices.Values(exports.Keys())), slices.Sorted(maps.Keys(m.Docs)); !slices.Equal(got, want) {
		t.Errorf("exports %v, docs %v", got, want)
	}
	for _, key := range exports.Keys() {
		v, _ := exports.Get(key)
		fn, ok := core.FnDefCopy(v.Data())
		if !ok {
			t.Errorf("Repl.%s is not a function", key)
			continue
		}
		if fn.Module != "boru:repl" || fn.Export != "Repl" || fn.Doc != m.Docs[key] {
			t.Errorf("Repl.%s: provenance %s %s, summary %q", key, fn.Module, fn.Export, fn.Doc)
		}
		if !slices.Equal(fn.Examples, m.Examples[key]) {
			t.Errorf("Repl.%s: describe shows %q", key, fn.Examples)
		}
	}
	if len(m.Examples) == 0 {
		t.Error("no examples")
	}
	for key, lines := range m.Examples {
		if _, ok := exports.Get(key); !ok {
			t.Errorf("Examples[%q]: no export of that name", key)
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
	if _, err := Module(h).Build(newParent(t, h)); !errors.Is(err, noHome) || !strings.HasPrefix(err.Error(), "repl: init: ") {
		t.Errorf("build without a home: %v", err)
	}
}

// A session end to end over a loopback socket: a line evaluates, a
// definition persists into later lines (the history replays), a bad line
// replies with an error line naming what went wrong, and /reset clears
// the history.
func TestSessionEndToEnd(t *testing.T) {
	out, err := runSteps(t,
		`import "boru:repl"`,
		`import "boru:net"`,
		`def ln (Repl.serve {port: 0})`,
		`def ep (Repl.connect (join "" ["127.0.0.1:" (convert String (Net.addr ln).port)]))`,
		`def r1 (Repl.eval ep "1 add 2")`,
		`Repl.eval ep "def x 21" drop`,
		`def r2 (Repl.eval ep "x mul 2")`,
		`def r3 (Repl.eval ep "no-such-word")`,
		`def r4 (Repl.eval ep "/reset")`,
		`def r5 (Repl.eval ep "x")`,
		`Repl.close ep;`,
		`Repl.close ln;`,
		`[r1 r2 r3 r4 r5]`,
	)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	replies, _ := core.AsList(out[len(out)-1])
	if replies.Len() != 5 {
		t.Fatalf("replies %s, want 5", core.Canon(out))
	}
	text := make([]string, replies.Len())
	for i := range text {
		text[i], _ = core.AsString(replies.Get(i))
	}
	if text[0] != "3" || text[1] != "42" {
		t.Errorf("replies %q, %q, want 3 and 42 (def x 21 persists)", text[0], text[1])
	}
	if !strings.HasPrefix(text[2], "error: ") || !strings.Contains(text[2], "no-such-word") {
		t.Errorf("a bad line replied %q, want an error line naming the word", text[2])
	}
	if !strings.Contains(text[3], "reset") || !strings.HasPrefix(text[4], "error: ") {
		t.Errorf("/reset replied %q and then x %q, want the history cleared", text[3], text[4])
	}
}

// The module's own imports stay its own: a program that imports
// boru:repl alone serves and closes.
func TestModuleImportsAreItsOwn(t *testing.T) {
	out, err := runSteps(t, `import "boru:repl" def ln (Repl.serve {port: 0}) Repl.close ln; "ok"`)
	if err != nil || core.Canon(out) != "'ok'" {
		t.Errorf("serve and close with boru:repl alone: %s, %v", core.Canon(out), err)
	}
}

// The module passes its own spec rows on this language. (The whole
// language runs the file too, in test/go/langspec.)
func TestSpecRows(t *testing.T) {
	file := "lang/spec/module-repl.tsv"
	path := fromRepo(t, filepath.Join(repoRoot, filepath.FromSlash(file)))
	ran := 0
	eachRow(t, path, func(line int, input, expected string) {
		ran++
		out, err := runSteps(t, input)
		if !rowPasses(out, err, expected) {
			t.Errorf("%s:%d: %s\n  want %s\n  got  %s", file, line, input, expected, outcome(out, err))
		}
	})
	if ran == 0 {
		t.Errorf("%s: no rows", file)
	}
}
