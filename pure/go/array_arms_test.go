package pure

// The array and map words' rarer arms, each beside the form it diverges
// from: the lambda forms of each, for-each, fold and scan over a map
// (map_iter.go), which run the body on the handler's own loop and hand it
// the entry as a KeyVal; the refusals they name an entry with (WordErr);
// a quotation body run from Go (RunQuotationBody); group over a key that
// is no String; replicate to nothing; foldaxis's lanes of one element and
// of more than two; and the check-mode answers of each over a fn value,
// fold over a body that leaves nothing or a map that is statically empty,
// the accumulator a type seeds, a multi-run body, and vals.

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// kvLambda is a lambda of the one parameter kv, an entry's KeyVal.
func kvLambda(t *testing.T, body string) core.Value {
	t.Helper()
	return fnParams(t, []core.FnParam{{Name: "kv", Type: core.TAny}}, nil, body)
}

// accLambda is a lambda of the two parameters acc and kv: the accumulator
// and an entry's KeyVal.
func accLambda(t *testing.T, body string) core.Value {
	t.Helper()
	return fnParams(t, []core.FnParam{{Name: "acc", Type: core.TAny}, {Name: "kv", Type: core.TAny}}, nil, body)
}

// answer is a handler's answer as its canonical spelling, or its error's
// text.
func answer(out []core.Value, err error) string {
	if err != nil {
		return "error: " + err.Error()
	}
	return core.Canon(out)
}

// A lambda body runs once per entry and is handed the entry's KeyVal (each,
// for-each), or the accumulator and the KeyVal (fold, scan): the entry's
// index and the entry count ride with its key and value.
func TestMapLambdaForms(t *testing.T) {
	r := arrayReg(t)
	ab := w9Map("a", core.NewInteger(1), "b", core.NewInteger(2))
	for name, c := range map[string]struct {
		run  func() ([]core.Value, error)
		want string
	}{
		"each": {func() ([]core.Value, error) {
			return eachMapHandler([]core.Value{kvLambda(t, "kv.v mul (kv.n)"), ab}, nil, nil, r)
		}, `{a:2 b:4}`},
		"for-each": {func() ([]core.Value, error) {
			return forEachMapHandler([]core.Value{kvLambda(t, "kv.k"), ab}, nil, nil, r)
		}, ``},
		"fold, seeded": {func() ([]core.Value, error) {
			return foldMapInitHandler([]core.Value{accLambda(t, "acc add (kv.v)"), ab, core.NewInteger(10)}, nil, nil, r)
		}, `13`},
		"fold": {func() ([]core.Value, error) {
			return foldMapNoInitHandler([]core.Value{accLambda(t, "acc add (kv.i)"), ab}, nil, nil, r)
		}, `2`},
		"scan": {func() ([]core.Value, error) {
			return scanMapHandler([]core.Value{accLambda(t, "acc add (kv.v)"), ab}, nil, nil, r)
		}, `{a:1 b:3}`},
	} {
		if got := answer(c.run()); got != c.want {
			t.Errorf("%s = %s, want %s", name, got, c.want)
		}
	}
}

// A lambda body that fails names the entry it failed on, and one that
// leaves nothing is the word's own error at that entry; for-each, which
// keeps no result, takes the body that leaves nothing.
func TestMapLambdaFormsRefuse(t *testing.T) {
	r := arrayReg(t)
	ab := w9Map("a", core.NewInteger(1), "b", core.NewInteger(2))
	fails, empty := kvLambda(t, "zzz_undef_word_xyz"), kvLambda(t, "")
	accFails, accEmpty := accLambda(t, "zzz_undef_word_xyz"), accLambda(t, "")
	seed := core.NewInteger(0)
	for name, c := range map[string]struct {
		run  func() ([]core.Value, error)
		want string
	}{
		"each, failing": {func() ([]core.Value, error) {
			return eachMapHandler([]core.Value{fails, ab}, nil, nil, r)
		}, `each: key "a"`},
		"each, leaving nothing": {func() ([]core.Value, error) {
			return eachMapHandler([]core.Value{empty, ab}, nil, nil, r)
		}, `each: key "a": body produced no result`},
		"for-each, failing": {func() ([]core.Value, error) {
			return forEachMapHandler([]core.Value{fails, ab}, nil, nil, r)
		}, `for-each: key "a"`},
		"fold, failing": {func() ([]core.Value, error) {
			return foldMapInitHandler([]core.Value{accFails, ab, seed}, nil, nil, r)
		}, `fold: key "a"`},
		"fold, leaving nothing": {func() ([]core.Value, error) {
			return foldMapInitHandler([]core.Value{accEmpty, ab, seed}, nil, nil, r)
		}, `fold: key "a": body produced no result`},
		"scan, failing": {func() ([]core.Value, error) {
			return scanMapHandler([]core.Value{accFails, ab}, nil, nil, r)
		}, `scan: key "b"`},
		"scan, leaving nothing": {func() ([]core.Value, error) {
			return scanMapHandler([]core.Value{accEmpty, ab}, nil, nil, r)
		}, `scan: key "b": body produced no result`},
	} {
		if got := answer(c.run()); !strings.HasPrefix(got, "error: ") || !strings.Contains(got, c.want) {
			t.Errorf("%s = %s, want an error containing %s", name, got, c.want)
		}
	}
	if got := answer(forEachMapHandler([]core.Value{empty, ab}, nil, nil, r)); got != `` {
		t.Errorf("for-each over a body that leaves nothing = %s, want nothing", got)
	}
}

// A lambda whose first signature tests the accumulator by a pattern
// refuses one nested past the depth bound at the word, and the refusal
// goes up as it is: it is evaluation_limit, not the word's own failure
// (WordErr). At the bound the pattern reads to its end and takes the
// accumulator; any other error is the word's, named for the entry.
func TestMapLambdaDepthRefusalPassesAsItIs(t *testing.T) {
	r := arrayReg(t)
	body, err := parser.Parse("acc")
	if err != nil {
		t.Fatal(err)
	}
	patterned := func(levels int) core.Value {
		pat := depthList(levels)
		sig := func(p core.FnParam) core.Signature {
			return core.Signature{Params: []core.FnParam{p, {Name: "kv", Type: core.TAny}},
				Impl: &core.BoruImpl{Body: body}, BarrierPos: -1}
		}
		return core.NewFunction(core.FnDefInfo{Signatures: []core.Signature{
			sig(core.FnParam{Name: "acc", Type: core.TList, Pattern: &pat}),
			sig(core.FnParam{Name: "acc", Type: core.TAny}),
		}})
	}
	a := w9Map("a", core.NewInteger(1))
	past := core.MaxValueDepth + 1
	_, err = foldMapInitHandler([]core.Value{patterned(past), a, depthList(past)}, nil, nil, r)
	if be, ok := err.(*core.BoruError); !ok || !core.IsValueTooDeep(err) || be.Src != "fold" {
		t.Errorf("a seed past the bound: %#v, want the refusal at fold, as it is", err)
	}
	at := core.MaxValueDepth
	if out, err := foldMapInitHandler([]core.Value{patterned(at), a, depthList(at)}, nil, nil, r); err != nil || len(out) != 1 {
		t.Errorf("a seed at the bound = %v, %v; want the seed", out, err)
	}

	refusal := core.ValueTooDeep("w")
	if got := WordErr(`w: key "a"`, refusal); got != refusal {
		t.Errorf("WordErr(the refusal) = %v, want it unchanged", got)
	}
	plain := r.BoruError("w_error", "boom", "w")
	if got := WordErr(`w: key "a"`, plain); got == plain || !strings.Contains(got.Error(), `w: key "a"`) {
		t.Errorf("WordErr(another error) = %v, want it named for the entry", got)
	}
}

// RunQuotationBody runs a quotation over the values it is handed and
// answers the top of what is left: an empty quotation is the identity on
// its inputs, and a body that leaves nothing answers no value.
func TestRunQuotationBody(t *testing.T) {
	r := arrayReg(t)
	one := []core.Value{core.NewInteger(1)}
	for name, c := range map[string]struct {
		tokens []core.Value
		want   string
		ok     bool
	}{
		"a body":                 {[]core.Value{core.NewWord("mul"), core.NewInteger(2)}, `2`, true},
		"an empty quotation":     {[]core.Value{}, `1`, true},
		"a body leaving nothing": {[]core.Value{core.NewWord("drop")}, ``, false},
	} {
		v, ok, err := RunQuotationBody(r, c.tokens, one)
		if err != nil || ok != c.ok || (ok && core.Canon([]core.Value{v}) != c.want) {
			t.Errorf("%s = %v, %v, %v; want %s, %v", name, v, ok, err, c.want, c.ok)
		}
	}
	if _, _, err := RunQuotationBody(r, []core.Value{core.NewWord("zzz_undef_word_xyz")}, one); err == nil {
		t.Error("a failing body: want its error")
	}
}

// group keys its groups by String content, and refuses a key that is no
// String in either form: a rendered key could make two distinct keys one.
func TestGroupRefusesAKeyThatIsNoString(t *testing.T) {
	w3ArrayWant(t, `group ['k' 'k'] [1 2]`, `{k:[1 2]}`)
	w3ArrayErr(t, `group [1] [2]`, "grouping keys must be Strings")
	w3ArrayWant(t, `group ['k']`, `{k:[0]}`)
	w3ArrayErr(t, `group [1 2]`, "grouping keys must be Strings")
}

// replicate repeats each element by its count: counts of zero leave the
// empty list, not nothing.
func TestReplicateToNothing(t *testing.T) {
	w3ArrayWant(t, `replicate [2] [5]`, `[5 5]`)
	w3ArrayWant(t, `replicate [0] [5]`, `[]`)
}

// foldaxis seeds each lane with its first element: a lane of one element
// is its seed, and a lane of more folds every element after it in turn.
func TestFoldaxisLaneLengths(t *testing.T) {
	w3ArrayWant(t, `foldaxis 0 [add] [[1 2]]`, `[1 2]`)
	w3ArrayWant(t, `foldaxis 0 [add] [[1 2] [3 4]]`, `[4 6]`)
	w3ArrayWant(t, `foldaxis 0 [add] [[1 2] [3 4] [5 6]]`, `[9 12]`)
}

// each over a fn value types its result by the fn's one declared return,
// when that is a type: a fn returning Any is no type, and its result is the
// plain list — a fn's body is no quotation to analyse.
func TestEachReturnsByTheFnsReturn(t *testing.T) {
	r := arrayReg(t)
	r.Check.Mode = true
	xs := core.NewList([]core.Value{core.NewInteger(1)})
	param := []core.FnParam{{Name: "x", Type: core.TAny}}
	typed := fnParams(t, param, []*core.Type{core.TInteger}, "x")
	if out := eachReturnsFn([]core.Value{typed, xs}, r); len(out) != 1 || !core.ValuesEqual(out[0], core.NewCarrierTypedList(core.TInteger)) {
		t.Errorf("each over a fn returning Integer = %v, want [:Integer]", out)
	}
	untyped := fnParams(t, param, []*core.Type{core.TAny}, "x")
	if out := eachReturnsFn([]core.Value{untyped, xs}, r); len(out) != 1 || !core.ValuesEqual(out[0], core.NewCarrier(core.TList)) {
		t.Errorf("each over a fn returning Any = %v, want the plain list", out)
	}
}

// fold's check-mode answer: a body that leaves nothing has no accumulator
// to type, and answers Any; a statically-empty map with no seed is the
// handler's own error, recorded where the program is checked.
func TestFoldReturnsArms(t *testing.T) {
	if out, _ := w3ArrayCheck(t, `fold [add] [1 2] 0`); len(out) != 1 || !out[0].Parent().ConformsTo(core.TInteger) {
		t.Errorf("check fold [add] = %v, want an Integer", out)
	}
	if out, _ := w3ArrayCheck(t, `fold [drop drop] [1 2] 0`); len(out) != 1 || !out[0].Parent().Equal(core.TAny) {
		t.Errorf("check fold [drop drop] = %v, want Any", out)
	}
	flagged := func(src string) bool {
		_, r := w3ArrayCheck(t, src)
		for _, d := range r.Check.Diagnostics {
			if d.Code == "fold_error" && strings.Contains(d.Detail, "fold: empty map with no initial value") {
				return true
			}
		}
		return false
	}
	if !flagged(`fold [add] {}`) {
		t.Error("check fold over {}: want the empty-map fold_error")
	}
	if flagged(`fold [add] {a:1}`) {
		t.Error("check fold over {a:1}: nothing to flag")
	}
}

// The accumulator a seed types: a type seeds a carrier of that type value
// (NUR323), a scalar a carrier of its type.
func TestFoldAccCarrierOfAType(t *testing.T) {
	ty := core.NewTypeLiteral(core.TInteger)
	if got := foldAccCarrier(ty); !core.ValuesEqual(got, core.ValueCarrier(ty)) {
		t.Errorf("the accumulator of the type Integer = %v, want its value carrier", got)
	}
	if got := foldAccCarrier(core.NewInteger(1)); !core.ValuesEqual(got, core.NewCarrier(core.TInteger)) {
		t.Errorf("the accumulator of 1 = %v, want an Integer carrier", got)
	}
}

// AnalyseMultiRunBody analyses a body a word outside this package runs any
// number of times, as each's ReturnsFn does: it answers what the body
// leaves, and nothing for a body that is not concrete.
func TestAnalyseMultiRunBody(t *testing.T) {
	r := arrayReg(t)
	r.Check.Mode = true
	body := core.NewList([]core.Value{core.NewWord("add")})
	out := AnalyseMultiRunBody(r, body, core.NewCarrier(core.TInteger), core.NewCarrier(core.TInteger))
	if len(out) != 1 || !out[0].Parent().ConformsTo(core.TInteger) {
		t.Errorf("a body of add = %v, want an Integer", out)
	}
	if out := AnalyseMultiRunBody(r, core.NewCarrier(core.TList)); out != nil {
		t.Errorf("a body that is not concrete = %v, want nothing", out)
	}
}

// vals projects a map's values to a list: a typed map's to a typed list,
// and a window with no map to the plain list.
func TestValsReturns(t *testing.T) {
	if out, _ := w3ArrayCheck(t, `vals {a:1}`); len(out) != 1 || !out[0].Parent().ConformsTo(core.TList) {
		t.Errorf("check vals {a:1} = %v, want a list", out)
	}
	if out := valsReturns(nil, arrayReg(t)); len(out) != 1 || !core.ValuesEqual(out[0], core.NewCarrier(core.TList)) {
		t.Errorf("vals over no operand = %v, want the plain list", out)
	}
}
