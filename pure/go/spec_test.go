package pure_test

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// specFiles are the language corpus's files for the words these sets hold.
var specFiles = []string{
	"lang/spec/arithmetic.tsv",
	"lang/spec/bignum.tsv",
	"lang/spec/boolean.tsv",
	"lang/spec/bytes.tsv",
	"lang/spec/compare.tsv",
	"lang/spec/compare-restrict.tsv",
	"lang/spec/edge-scalars-1.tsv",
	"lang/spec/edge-scalars-2.tsv",
	"lang/spec/edge-scalars-3.tsv",
	"lang/spec/float-special.tsv",
	"lang/spec/numeric-cross-product.tsv",
	"lang/spec/scalar-micron-ops.tsv",
}

// sharedWords are the words these sets give some of their signatures, and
// the language's other sets the rest: convert and slice over the types
// other than Bytes.
var sharedWords = []string{"convert", "slice"}

// ownFile is the corpus file of the shared words' signatures these sets
// hold: the bytes words'.
const ownFile = "lang/spec/bytes.tsv"

// The sets pass their own spec rows: each row of the corpus files above
// runs on a registry with these sets and nothing else, and is read as
// test/specfix reads it — the result stack in canonical form, or an
// `ERROR:<text>` the error contains.
//
// A row that uses a word from outside the sets — def, make, import — is
// refused when it reaches that word, as an undefined word. That row is
// another set's as well as these, and the whole language runs it
// (test/go/langspec); here it is counted and passed over. So is a row
// refused because a shared word has no signature here for its arguments:
// the signature is another set's. But not in ownFile, where every row runs
// here or reaches a word from elsewhere. A row refused for a word of these
// sets fails: the set has lost the word.
func TestSpecRows(t *testing.T) {
	own := map[string]bool{}
	for _, set := range sets {
		for _, w := range set.words {
			own[w] = true
		}
	}
	for _, file := range specFiles {
		path := fromRepo(t, filepath.Join(repoRoot, filepath.FromSlash(file)))
		t.Run(strings.TrimSuffix(filepath.Base(file), ".tsv"), func(t *testing.T) {
			ran, elsewhere := 0, 0
			eachRow(t, path, func(line int, input, expected string) {
				out, err := runRow(t, input)
				switch {
				case rowPasses(out, err, expected):
					ran++
				case outside(err, own), file != ownFile && sharedElsewhere(err):
					elsewhere++
				default:
					t.Errorf("%s:%d: %s\n  want %s\n  got  %s", file, line, input, expected, outcome(out, err))
				}
			})
			if ran == 0 {
				t.Errorf("%s: no row runs on these sets alone", file)
			}
			t.Logf("%d rows run on these sets alone; %d use a word from elsewhere", ran, elsewhere)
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

// runRow runs input on a registry of its own, with these sets alone.
func runRow(t *testing.T, input string) ([]core.Value, error) {
	t.Helper()
	r := newRegistry(t)
	if err := pure.Register(r); err != nil {
		t.Fatal(err)
	}
	r.SetParseFunc(parser.Parse)
	r.MarkReady()
	program, err := parser.Parse(input)
	if err != nil {
		return nil, err
	}
	return core.NewTop(r).Run(program)
}

// rowPasses reports whether a row's outcome is the one its expected
// column states.
func rowPasses(out []core.Value, err error, expected string) bool {
	if want, ok := strings.CutPrefix(expected, "ERROR:"); ok {
		return err != nil && strings.Contains(err.Error(), want)
	}
	return err == nil && core.Canon(out) == expected
}

// outside reports whether err refuses a word that is not one of own.
func outside(err error, own map[string]bool) bool {
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "undefined_word" {
		return false
	}
	word, ok := strings.CutPrefix(be.Detail, core.UndefinedWordDetail(""))
	return ok && !own[word]
}

// sharedElsewhere reports whether err refuses a call of a shared word for
// want of a signature for its arguments.
func sharedElsewhere(err error) bool {
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "signature_error" {
		return false
	}
	for _, w := range sharedWords {
		if be.Detail == core.NoMatchDetail(w) {
			return true
		}
	}
	return false
}

// outcome is a row's result as its expected column would state it.
func outcome(out []core.Value, err error) string {
	if err != nil {
		return "ERROR: " + err.Error()
	}
	return core.Canon(out)
}
