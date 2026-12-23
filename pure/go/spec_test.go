package pure_test

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
	"github.com/boru-lang/boru/pure/go/modules"
)

// specFiles are the language corpus's files for the words these sets hold
// and for the native modules package modules holds.
var specFiles = []string{
	"lang/spec/accessor.tsv",
	"lang/spec/apply.tsv",
	"lang/spec/arithmetic.tsv",
	"lang/spec/as.tsv",
	"lang/spec/bignum.tsv",
	"lang/spec/bitwise.tsv",
	"lang/spec/boolean.tsv",
	"lang/spec/bytecode-combinations.tsv",
	"lang/spec/bytes.tsv",
	"lang/spec/canon.tsv",
	"lang/spec/class.tsv",
	"lang/spec/code-bodies.tsv",
	"lang/spec/codequote.tsv",
	"lang/spec/collection.tsv",
	"lang/spec/compare-restrict.tsv",
	"lang/spec/compare.tsv",
	"lang/spec/corpus-core.tsv",
	"lang/spec/corpus-modules.tsv",
	"lang/spec/corpus-structures.tsv",
	"lang/spec/each-variants.tsv",
	"lang/spec/edge-containers-1.tsv",
	edgeWrites,
	edgeReads,
	"lang/spec/edge-containers-4.tsv",
	"lang/spec/edge-dispatch-2.tsv",
	"lang/spec/edge-dispatch-3.tsv",
	"lang/spec/edge-errors-1.tsv",
	"lang/spec/edge-errors-2.tsv",
	"lang/spec/edge-forward-1.tsv",
	"lang/spec/edge-forward-2.tsv",
	"lang/spec/edge-modules-1.tsv",
	"lang/spec/edge-modules-2.tsv",
	"lang/spec/edge-quote-1.tsv",
	"lang/spec/edge-quote-2.tsv",
	"lang/spec/edge-quote-4.tsv",
	"lang/spec/edge-scalars-1.tsv",
	"lang/spec/edge-scalars-2.tsv",
	"lang/spec/edge-scalars-3.tsv",
	"lang/spec/edge-types-1.tsv",
	"lang/spec/edge-types-2.tsv",
	"lang/spec/error.tsv",
	"lang/spec/flex.tsv",
	"lang/spec/float-special.tsv",
	"lang/spec/fold-map-filter.tsv",
	"lang/spec/higher-order.tsv",
	"lang/spec/list-words.tsv",
	"lang/spec/list.tsv",
	"lang/spec/macro.tsv",
	"lang/spec/map.tsv",
	"lang/spec/module-array.tsv",
	"lang/spec/module-bin.tsv",
	"lang/spec/module-composition.tsv",
	"lang/spec/module-fmt.tsv",
	"lang/spec/module-fn.tsv",
	"lang/spec/module-instance.tsv",
	"lang/spec/module-logic-util.tsv",
	"lang/spec/module-math.tsv",
	"lang/spec/module-matrix.tsv",
	"lang/spec/module-report.tsv",
	"lang/spec/module-scry.tsv",
	"lang/spec/module-string.tsv",
	"lang/spec/module-type.tsv",
	"lang/spec/numeric-cross-product.tsv",
	"lang/spec/path-modifier.tsv",
	"lang/spec/reach.tsv",
	"lang/spec/record.tsv",
	"lang/spec/scalar-micron-ops.tsv",
	"lang/spec/storage.tsv",
	"lang/spec/string.tsv",
	"lang/spec/surface.tsv",
	"lang/spec/unpack.tsv",
	"lang/spec/user-types.tsv",
	"lang/spec/usurp.tsv",
	"lang/spec/valof.tsv",
	"lang/spec/weak-flex.tsv",
	"lang/spec/word-splice.tsv",
	"lang/spec/xml.tsv",
}

// sharedWords are the words these sets give some of their signatures, and
// the language's other sets the rest, each with the corpus files of the
// signatures these sets hold: the storage and accessor words over every
// receiver but a Micron, whose rows are lang's (get and dot over an Error
// value are the error words'), in their own files and in the containers'
// edge cases that use them. convert and slice are no longer among them:
// the bytes set holds their Bytes signatures, the type set convert's
// others and the list set slice's.
var sharedWords = map[string][]string{
	"get":  {"lang/spec/error.tsv", "lang/spec/storage.tsv", edgeWrites, edgeReads},
	"dot":  {"lang/spec/error.tsv", "lang/spec/storage.tsv", edgeWrites, edgeReads},
	"set":  {"lang/spec/storage.tsv", edgeWrites, edgeReads},
	"del":  {"lang/spec/storage.tsv", edgeWrites},
	"getr": {"lang/spec/accessor.tsv", edgeReads},
	"dotr": {"lang/spec/accessor.tsv", edgeReads},
	"has":  {"lang/spec/accessor.tsv", edgeWrites},
}

// edgeWrites and edgeReads are the corpus's edge cases of writing to
// containers and of reading from them.
const (
	edgeWrites = "lang/spec/edge-containers-2.tsv"
	edgeReads  = "lang/spec/edge-containers-3.tsv"
)

// The sets pass their own spec rows: each row of the corpus files above
// runs on a registry with these sets — Register's and the opt-in ones —
// and the native modules of package modules, which import and unpack
// resolve, and nothing else, and is read as
// test/specfix reads it — the result stack in canonical form, or an
// `ERROR:<text>` the error contains.
//
// A row that uses a word from outside the sets — def, print — is refused
// when it reaches that word, as an undefined word. That row is another
// set's as well as these, and the whole language runs it
// (test/go/langspec); here it is counted and passed over. It is passed
// over even when its expected column is an error the refusal happens to
// match: `def answer 42  nope/v` expects nope's undefined_word, and here
// def's is the one raised. A row that makes a Micron is passed over the
// same way: make is these sets' word, but a Micron kind's constructor is
// the content layer's (content.InstallMicronIdeals), and here make refuses
// the kind as a target it cannot build. So is a row that unpacks or
// imports a native module package modules does not hold, or imports a
// file: the language's other modules and the loader are the host's
// (lang's). And so is a
// row refused because a shared word has no signature here for its
// arguments: the signature is another set's.
// But not in that word's own file, where every row runs here or reaches a
// word from elsewhere. And so is a row that asks boru:string-util for
// Unicode normalisation — StringUtil.normalize, or a norm option: the
// normaliser is the host's. A row refused for a word of these sets fails:
// the set has lost the word.
func TestSpecRows(t *testing.T) {
	own := map[string]bool{}
	for _, set := range everySet() {
		for _, w := range set.words {
			own[w] = true
		}
	}
	language := languageWords(t)
	for _, file := range specFiles {
		path := fromRepo(t, filepath.Join(repoRoot, filepath.FromSlash(file)))
		t.Run(strings.TrimSuffix(filepath.Base(file), ".tsv"), func(t *testing.T) {
			ran, elsewhere := 0, 0
			eachRow(t, path, func(line int, input, expected string) {
				out, err := runRow(t, input)
				switch {
				case boundElsewhere(err, own, language), madeElsewhere(err), resolvedElsewhere(err), normalisedElsewhere(err):
					elsewhere++
				case rowPasses(out, err, expected):
					ran++
				case outside(err, own), sharedElsewhere(err, file), namesHostMember(input):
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
	r, err := setsAlone()
	if err != nil {
		t.Fatal(err)
	}
	program, err := parser.Parse(input)
	if err != nil {
		return nil, err
	}
	return core.NewTop(r).Run(program)
}

// setsAlone is a registry with these sets alone, ready to run, whose
// module bodies run on another such registry (core.ModuleRegistry.NewBody):
// the host's half of the module words, as a host gives it. Its resolver
// holds the native modules of package modules (modules.All); it installs
// no loader, so a row that imports a file, or a native module the
// resolver does not hold, reaches the host (resolvedElsewhere).
func setsAlone() (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	r.InitRootContext()
	if err := pure.Register(r); err != nil {
		return nil, err
	}
	for _, set := range optInSets {
		if err := set.install(r); err != nil {
			return nil, err
		}
	}
	r.SetParseFunc(parser.Parse)
	r.Modules.Resolver = pure.NativeResolver(modules.All()...)
	r.Modules.NewBody = func(*core.Registry) (*core.Registry, error) { return setsAlone() }
	r.MarkReady()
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

// refused names the word err refuses as unbound — a word written bare, or
// a name a by-name form (`valof if`, `usurp context`) finds unbound — or
// reports sugar when err refuses a surface form for want of the word it
// stands for (the lambda's `[] => […]`: these sets bind no sugar).
func refused(err error) (word string, sugar bool) {
	var be *core.BoruError
	if !errors.As(err, &be) {
		return "", false
	}
	switch be.Code {
	case "sugar_unbound":
		return "", true
	case "undefined_word":
		if word, ok := strings.CutPrefix(be.Detail, core.UndefinedWordDetail("")); ok {
			return word, false
		}
		if _, rest, named := strings.Cut(be.Detail, ": name "); named {
			if name, unbound := strings.CutSuffix(rest, " is not bound"); unbound {
				return name, false
			}
		}
	}
	return "", false
}

// outside reports whether err refuses a word that is not one of own, or a
// sugar.
func outside(err error, own map[string]bool) bool {
	word, sugar := refused(err)
	return sugar || word != "" && !own[word]
}

// boundElsewhere reports whether err refuses a word the whole language
// binds and own does not, or a sugar: the row reached another set.
func boundElsewhere(err error, own, language map[string]bool) bool {
	word, sugar := refused(err)
	return sugar || word != "" && !own[word] && language[word]
}

// madeElsewhere reports whether err is make's refusal of a Micron kind, a
// builtin type below Micron: the kind's constructor is the content
// layer's, so the row reached that layer.
func madeElsewhere(err error) bool {
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "unsupported" {
		return false
	}
	name, ok := strings.CutPrefix(be.Detail, "make: unsupported target type ")
	if !ok {
		return false
	}
	kind, ok := core.ResolveBuiltinTypeName(name)
	return ok && kind != core.TMicron && kind.ConformsTo(core.TMicron)
}

// make's refusal of a Micron kind is the content layer's row; make's other
// refusals are the row's own answer.
func TestMadeElsewhere(t *testing.T) {
	for input, want := range map[string]bool{
		`make Pathon ['a' 'b']`: true, // a Micron kind
		`make Coloron '#fff'`:   true,
		`make Micron 'x'`:       false, // Micron itself is no kind
		`make Bytes 'x'`:        false, // unsupported, but no Micron
		`make Integer 'x'`:      false, // refused, but not as unsupported
		`make Integer '12'`:     false, // not refused
		`raise "boom"`:          false, // refused, but not by make
	} {
		_, err := runRow(t, input)
		if got := madeElsewhere(err); got != want {
			t.Errorf("%s: madeElsewhere = %v, want %v (err %v)", input, got, want, err)
		}
	}
}

// resolvedElsewhere reports whether err is unpack's or import's refusal of
// a native module the resolver does not hold, or import's of a file for
// want of a loader: the language's other modules and the loader are the
// host's, so the row reached the host. import passes the resolver's
// refusal on with its own prefix and no code; unpack's carries its code.
func resolvedElsewhere(err error) bool {
	if err == nil {
		return false
	}
	if strings.Contains(err.Error(), pure.UnknownNativeModule("").Error()) {
		return true
	}
	var be *core.BoruError
	return errors.As(err, &be) && be.Code == "import_error" &&
		strings.HasPrefix(be.Detail, "import: no module loader configured")
}

// unpack's and import's refusals of a module the resolver does not hold,
// and import's of a file for want of a loader, are the host's rows; a
// module of package modules runs here, and their other refusals are the
// row's own answer.
func TestResolvedElsewhere(t *testing.T) {
	for input, want := range map[string]bool{
		`unpack 'boru:io'`:                      true,  // a module the resolver does not hold
		`unpack IO 'boru:io'`:                   true,  // one export of it
		`unpack 'boru:math-util'`:               false, // one it holds: runs here
		`unpack MathUtil 'boru:math-util'`:      false,
		`unpack 'boru:'`:                        false, // no module named
		`unpack [z] {a:1}`:                      false, // unpack_error, not a module's
		`import "boru:io"`:                      true,  // a native module the resolver does not hold
		`import [IO Files] "boru:io"`:           true,  // renamed
		`import "boru:math-util"`:               false, // one it holds: runs here
		`import [MathUtil M] "boru:math-util"`:  true,  // renamed: the rename form loads through the loader
		`import "lib.boru"`:                     true,  // a file
		`import [f] "lib.boru"`:                 true,  // renamed
		`import "boru:"`:                        false, // no module named
		`import module [export "M" {a: 1}] M.a`: false, // runs here: 1
		`raise "boom"`:                          false, // refused, but not by unpack
	} {
		_, err := runRow(t, input)
		if got := resolvedElsewhere(err); got != want {
			t.Errorf("%s: resolvedElsewhere = %v, want %v (err %v)", input, got, want, err)
		}
	}
}

// normalisedElsewhere reports whether err is boru:string-util's refusal of
// a norm option for want of a Unicode normaliser. Package modules' string
// module has none (modules.StringUtil): the host offers one
// (modules.StringUtilWith), so the row reached the host.
func normalisedElsewhere(err error) bool {
	var be *core.BoruError
	return errors.As(err, &be) && be.Code == "string_option_error" &&
		strings.Contains(be.Detail, "asks for Unicode normalisation, which this boru:string-util does not offer")
}

// namesHostMember reports whether input names a word a host adds to one of
// package modules' modules when it gives that module what the word needs:
// StringUtil.normalize, a host that offers a Unicode normaliser
// (modules.StringUtilWith), and Scry.modules, a host that gives its list
// of modules (modules.ScryWith). Here the namespaces have no such member,
// so a row that uses one and does not pass is the host's.
func namesHostMember(input string) bool {
	return strings.Contains(input, "StringUtil.normalize") || strings.Contains(input, "Scry.modules")
}

// A norm option that asks for normalisation, normalize itself and
// Scry.modules are the host's rows; a norm option that asks for none, and
// string-util's other refusals, are the row's own answer.
func TestNormalisedElsewhere(t *testing.T) {
	for input, want := range map[string]bool{
		`import "boru:string-util" StringUtil.split ',' 'a,b' {norm:true}`:  true,  // NFC
		`import "boru:string-util" StringUtil.trim ' a ' {norm:'nfd'}`:      true,  // a named form
		`import "boru:string-util" StringUtil.split ',' 'a,b' {norm:'nfx'}`: true,  // no form at all: still the host's
		`import "boru:string-util" StringUtil.split ',' 'a,b' {norm:false}`: false, // asks for none: runs here
		`import "boru:string-util" StringUtil.split ',' 'a,b' {nrm:true}`:   false, // refused, as an option split does not take
		`import "boru:string-util" StringUtil.changecase 'a' {style:'x'}`:   false, // refused, for another option
		`raise "boom"`: false, // refused, but not by string-util
	} {
		_, err := runRow(t, input)
		if got := normalisedElsewhere(err); got != want {
			t.Errorf("%s: normalisedElsewhere = %v, want %v (err %v)", input, got, want, err)
		}
	}
	for input, want := range map[string]bool{
		`import "boru:string-util" StringUtil.normalize 'a'`: true,
		`StringUtil.normalize 'a'`:                           true, // named, though the row answers for itself
		`import "boru:string-util" StringUtil.upper 'a'`:     false,
		`import "boru:scry" Scry.modules typeof`:             true,
		`import "boru:scry" Scry.words typeof`:               false,
	} {
		if got := namesHostMember(input); got != want {
			t.Errorf("%s: namesHostMember = %v, want %v", input, got, want)
		}
	}
	out, err := runRow(t, `import "boru:string-util" StringUtil.normalize 'a'`)
	if err != nil || core.Canon(out) != "None 'a'" {
		t.Errorf("StringUtil.normalize here: got %s, want None 'a' (no such member)", outcome(out, err))
	}
	out, err = runRow(t, `import "boru:scry" Scry.modules`)
	if err != nil || core.Canon(out) != "None" {
		t.Errorf("Scry.modules here: got %s, want None (no such member)", outcome(out, err))
	}
}

// A refusal of a word the whole language binds is another set's row; a
// refusal of a name nothing binds is the row's own answer.
func TestBoundElsewhere(t *testing.T) {
	own := map[string]bool{}
	for _, set := range everySet() {
		for _, w := range set.words {
			own[w] = true
		}
	}
	language := languageWords(t)
	for input, want := range map[string]bool{
		`def answer 42  nope/v`: true,  // def is the language's
		`valof def`:             true,  // by name, too
		`[] => [1]`:             true,  // the lambda's sugar
		`nope/v`:                false, // nothing binds nope
		`valof nope`:            false,
		`raise "boom"`:          false, // refused, but not for a word
		`1 add 2`:               false, // not refused
	} {
		_, err := runRow(t, input)
		if got := boundElsewhere(err, own, language); got != want {
			t.Errorf("%s: boundElsewhere = %v, want %v (err %v)", input, got, want, err)
		}
	}
}

// languageWords are the words the whole language binds: the WORD lines of
// lang's signature table, which lang's TestFnModelEquivalence holds to the
// default registry.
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
	if !words["def"] || !words["sort"] {
		t.Fatalf("%s: no WORD line for def or sort, so this is not the signature table it was", path)
	}
	return words
}

// sharedElsewhere reports whether err refuses a call of a shared word for
// want of a signature for its arguments, in a file that is not the word's
// own.
func sharedElsewhere(err error, file string) bool {
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "signature_error" {
		return false
	}
	for w, ownFiles := range sharedWords {
		if be.Detail == core.NoMatchDetail(w) {
			return !slices.Contains(ownFiles, file)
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
