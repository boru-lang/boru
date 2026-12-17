package modules

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/pure/format/go/grammar"
	pure "github.com/boru-lang/boru/pure/go"
)

// The modules pass their own spec rows: each row of a module's corpus file
// runs on a registry with pure's sets, its macro words, these modules and
// package grammar's boru:parse (specRegistry), and is read as test/specfix
// reads it — the result stack in canonical form, or an `ERROR:<text>` the
// error contains.
//
// A row that uses a word the whole language binds and this registry does
// not — def, fn — is refused when it reaches that word, as an undefined
// word; one that imports another of the language's modules is refused by
// the resolver; one that writes a surface form whose sugar role this
// registry leaves unbound — the lambda's `=>` — is refused with
// sugar_unbound. A row that names a parse kind the language adds to
// boru:parselang as a host (hostKinds) is the language's too: this
// registry's boru:parselang holds the tabnas kinds alone. Each such row is
// the language's as well as the module's, and the whole language runs it
// (test/go/langspec); here it is counted and passed over. A row refused
// for any other reason fails: the module, or pure, has lost something it
// held.
func TestSpecRows(t *testing.T) {
	language := languageWords(t)
	for _, file := range []string{
		"lang/spec/module-emitlang.tsv",
		"lang/spec/module-parse.tsv",
		"lang/spec/module-parselang.tsv",
	} {
		path := fromRepo(t, filepath.Join(repoRoot, filepath.FromSlash(file)))
		t.Run(strings.TrimSuffix(filepath.Base(file), ".tsv"), func(t *testing.T) {
			ran, elsewhere, hosted := 0, 0, 0
			eachRow(t, path, func(line int, input, expected string) {
				out, err := runRow(t, input)
				switch {
				case rowPasses(out, err, expected):
					ran++
				case boundElsewhere(err, language), resolvedElsewhere(err), sugarElsewhere(err):
					elsewhere++
				case hostKindRow(input, expected):
					hosted++
				default:
					t.Errorf("%s:%d: %s\n  want %s\n  got  %s", file, line, input, expected, outcome(out, err))
				}
			})
			if ran == 0 {
				t.Errorf("%s: no row runs on pure and these modules alone", file)
			}
			t.Logf("%d rows run on pure and these modules alone; %d reach a word, a module or a sugar from elsewhere; "+
				"%d name a kind the language adds", ran, elsewhere, hosted)
		})
	}
}

// eachRow calls row with each data row of the .tsv file at path: its line
// number, its input and its expected column.
func eachRow(t *testing.T, path string, row func(line int, input, expected string)) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for line := 1; scanner.Scan(); line++ {
		text := strings.TrimRight(scanner.Text(), " \t")
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		input, rest, ok := strings.Cut(text, "\t")
		if !ok {
			t.Errorf("%s:%d: a row is input<TAB>expected, got %q", path, line, text)
			continue
		}
		expected, _, _ := strings.Cut(rest, "\t")
		row(line, strings.TrimSpace(input), strings.TrimSpace(expected))
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
}

// runRow runs input on a registry of its own (specRegistry).
func runRow(t *testing.T, input string) ([]core.Value, error) {
	t.Helper()
	r, err := specRegistry()
	if err != nil {
		t.Fatal(err)
	}
	program, err := parser.Parse(input)
	if err != nil {
		return nil, err
	}
	return core.NewTop(r).Run(program)
}

// specRegistry is newTestRegistry whose resolver holds boru:parse too, and
// whose module bodies run on another such registry
// (core.ModuleRegistry.NewBody): the host's half of the module words, as a
// host gives it.
func specRegistry() (*core.Registry, error) {
	r, err := newTestRegistry()
	if err != nil {
		return nil, err
	}
	r.Modules.Resolver = pure.NativeResolver(append(All(), grammar.Parse())...)
	r.Modules.NewBody = func(*core.Registry) (*core.Registry, error) { return specRegistry() }
	return r, nil
}

// rowPasses reports whether a row's outcome is the one its expected
// column states.
func rowPasses(out []core.Value, err error, expected string) bool {
	if want, ok := strings.CutPrefix(expected, "ERROR:"); ok {
		return err != nil && strings.Contains(err.Error(), want)
	}
	return err == nil && core.Canon(out) == expected
}

// boundElsewhere reports whether err refuses, as an undefined word, a word
// the whole language binds: the row reached another set.
func boundElsewhere(err error, language map[string]bool) bool {
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "undefined_word" {
		return false
	}
	word, ok := strings.CutPrefix(be.Detail, core.UndefinedWordDetail(""))
	return ok && language[word]
}

// resolvedElsewhere reports whether err is import's refusal of a native
// module the resolver does not hold: the language's other modules are the
// host's, so the row reached the host. import passes the resolver's
// refusal on with its own prefix and no code.
func resolvedElsewhere(err error) bool {
	return err != nil && strings.Contains(err.Error(), pure.UnknownNativeModule("").Error())
}

// sugarElsewhere reports whether err refuses a surface form for want of
// the word its sugar role stands for: the roles are the host's to bind.
func sugarElsewhere(err error) bool {
	var be *core.BoruError
	return errors.As(err, &be) && be.Code == "sugar_unbound"
}

// hostKinds are the parse kinds the whole language adds to boru:parselang
// as a host (ParseLangWith; lang/go/modules/parselang_aontu.go).
var hostKinds = []string{"aontu"}

// hostKindRow reports whether a row names a kind the language adds — in
// its program, or in its answer, as ParseLang.kinds lists it.
func hostKindRow(input, expected string) bool {
	for _, kind := range hostKinds {
		if strings.Contains(input, kind) || strings.Contains(expected, kind) {
			return true
		}
	}
	return false
}

// A row that reaches def or fn is the whole language's; a word no set
// binds, a refusal that is no undefined word, and a row that runs are the
// row's own answer.
func TestBoundElsewhere(t *testing.T) {
	language := languageWords(t)
	for input, want := range map[string]bool{
		`def x 1  x`: true, // def is lang's
		`import "boru:emitlang"  emit (fn [[v:Any] [String] ['x']]) 1`: true, // fn is lang's
		`nosuchword`: false, // no set binds it
		`import "boru:emitlang"  emit nope {a:1}`: false, // emit_unknown_lang
		`import "boru:emitlang"  emit json {a:1}`: false, // runs here
	} {
		_, err := runRow(t, input)
		if got := boundElsewhere(err, language); got != want {
			t.Errorf("%s: boundElsewhere = %v, want %v (err %v)", input, got, want, err)
		}
	}
}

// import's refusal of a module the resolver does not hold is the host's
// row; a module of this family runs here, and import's other refusals are
// the row's own answer.
func TestResolvedElsewhere(t *testing.T) {
	for input, want := range map[string]bool{
		`import "boru:string-util"`: true,  // pure's: the resolver does not hold it
		`import "boru:parselang"`:   false, // one it holds: runs here
		`import "boru:"`:            false, // no module named
		`raise "boom"`:              false, // refused, but not by import
	} {
		_, err := runRow(t, input)
		if got := resolvedElsewhere(err); got != want {
			t.Errorf("%s: resolvedElsewhere = %v, want %v (err %v)", input, got, want, err)
		}
	}
}

// The lambda's `=>` reaches a sugar role this registry leaves unbound; an
// undefined word is no sugar's.
func TestSugarElsewhere(t *testing.T) {
	for input, want := range map[string]bool{
		`[] => [1]`:  true,  // the lambda's sugar
		`nosuchword`: false, // undefined_word
		`1 add 2`:    false, // runs here
	} {
		_, err := runRow(t, input)
		if got := sugarElsewhere(err); got != want {
			t.Errorf("%s: sugarElsewhere = %v, want %v (err %v)", input, got, want, err)
		}
	}
}

// A row that names aontu, in its program or its answer, is the language's;
// a tabnas kind is this registry's.
func TestHostKindRow(t *testing.T) {
	for _, c := range []struct {
		input, expected string
		want            bool
	}{
		{`import "boru:parselang"  parse aontu 'a: 1'`, `{a:1}`, true},
		{`import "boru:parselang"  ParseLang.kinds`, `[json/q aontu/q]`, true},
		{`import "boru:parselang"  parse json '{"a":1}'`, `{a:1}`, false},
	} {
		if got := hostKindRow(c.input, c.expected); got != c.want {
			t.Errorf("%s → %s: hostKindRow = %v, want %v", c.input, c.expected, got, c.want)
		}
	}
	// Without the language's kind the parse is refused here, as a kind this
	// registry does not hold.
	if _, err := runRow(t, `import "boru:parselang"  parse aontu 'a: 1'`); err == nil ||
		!strings.Contains(err.Error(), "parse_unknown_lang") {
		t.Errorf("parse aontu on this registry: %v, want parse_unknown_lang", err)
	}
}

// languageWords are the words the whole language binds, as the signature
// table lang's native tests pin lists them (one `WORD <name>` line each).
func languageWords(t *testing.T) map[string]bool {
	t.Helper()
	path := fromRepo(t, filepath.Join(repoRoot, "lang", "go", "native", "testdata", "fnmodel_equivalence.golden"))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	words := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if word, ok := strings.CutPrefix(line, "WORD "); ok {
			words[strings.TrimSpace(word)] = true
		}
	}
	if !words["def"] || !words["fn"] {
		t.Fatalf("%s: no WORD line for def or fn, so this is not the signature table it was", path)
	}
	return words
}

// outcome is a row's result as its expected column would state it.
func outcome(out []core.Value, err error) string {
	if err != nil {
		return "ERROR: " + err.Error()
	}
	return core.Canon(out)
}

// The host's resolver is the one these rows reach: a module it does not
// hold is refused, so a row of another module's file would not pass here.
func TestSpecRegistryHoldsTheseModules(t *testing.T) {
	if _, err := runRow(t, `import "boru:math-util"`); err == nil ||
		!strings.Contains(err.Error(), pure.UnknownNativeModule("math-util").Error()) {
		t.Errorf("import boru:math-util: %v, want the resolver's refusal", err)
	}
	if out, err := runRow(t, `import module [export "M" {a: 1}] M.a`); err != nil || core.Canon(out) != "1" {
		t.Errorf("a module body: %v (%v), want 1", out, err)
	}
}
