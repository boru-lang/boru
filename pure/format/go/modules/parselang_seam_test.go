package modules

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/pure/format/go/internal/parsesrc"
)

// formatParseHandler declines a source that is not concrete, takes decode
// options when the format does (DecodeOpter), passes a decode error on,
// and answers None for a decode that answers nothing.
func TestFormatParseHandler(t *testing.T) {
	r := testRegistry(t)
	opts := emptyOpts()

	h := formatParseHandler("x", testFmt{})
	if _, err := h([]core.Value{stringLit(), opts}, nil, nil, r); err == nil {
		t.Error("formatParseHandler: non-concrete src should error")
	}

	ho := formatParseHandler("x", testOptFmt{testFmt{out: []core.Value{core.NewInteger(7)}}})
	out, err := ho([]core.Value{core.NewString("s"), opts}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("the DecodeOpts path: got %v, %v", out, err)
	}

	he := formatParseHandler("x", testFmt{decErr: errors.New("boom")})
	if _, err := he([]core.Value{core.NewString("s"), opts}, nil, nil, r); err == nil {
		t.Error("formatParseHandler: a decode error should propagate")
	}

	hn := formatParseHandler("x", testFmt{out: nil})
	out, err = hn([]core.Value{core.NewString("s"), opts}, nil, nil, r)
	if err != nil || len(out) != 1 || !core.IsNoneShape(out[0]) {
		t.Errorf("formatParseHandler: an empty decode should answer None, got %v (%v)", out, err)
	}
}

// installBuiltinParser refuses a kind already installed.
func TestInstallBuiltinParserDuplicate(t *testing.T) {
	r := testRegistry(t)
	exports := core.NewOrderedMap()
	spec := ParseLangSpec{Name: "dup", Handler: nopParser}
	if err := installBuiltinParser(exports, r, spec); err != nil {
		t.Fatalf("first install should succeed: %v", err)
	}
	if err := installBuiltinParser(exports, r, spec); err == nil ||
		!strings.Contains(err.Error(), "already registered") {
		t.Errorf("second install of the same name should error, got %v", err)
	}
}

// pureParseFoldReturns answers the declared returns as carriers for a call
// that is not the two-argument form.
func TestPureParseFoldFallback(t *testing.T) {
	r := testRegistry(t)
	fn := pureParseFoldReturns([]*core.Type{core.TAny}, func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
		return nil, nil
	})
	if out := fn([]core.Value{core.NewInteger(1)}, r); len(out) != 1 {
		t.Fatalf("the fallback should carry one declared return, got %v", out)
	}
}

// pureParseFoldReturns folds a call whose source and options are concrete
// data: the parser's answer is the check pass's, unless the parse raises or
// answers other than one value, when the declared returns stand.
func TestPureParseFoldReturns(t *testing.T) {
	r := testRegistry(t)
	answer := func(out []core.Value, err error) core.ReturnsFunc {
		return pureParseFoldReturns([]*core.Type{core.TAny}, parsesrc.Shell(
			func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
				return out, err
			}))
	}
	args := []core.Value{core.NewString("src"), emptyOpts()}
	folded := answer([]core.Value{core.NewInteger(7)}, nil)(args, r)
	if len(folded) != 1 || core.Canon(folded) != "7" {
		t.Errorf("a parse that answers 7 folds to %v, want 7", folded)
	}
	for name, fold := range map[string]core.ReturnsFunc{
		"a parse that raises":         answer(nil, errors.New("boom")),
		"a parse that answers twice":  answer([]core.Value{core.NewInteger(1), core.NewInteger(2)}, nil),
		"a parse that answers nought": answer(nil, nil),
	} {
		out := fold(args, r)
		if len(out) != 1 || core.IsConcrete(&out[0]) || !core.IsDynamic(&out[0]) {
			t.Errorf("%s: %v, want the declared return, an Any carrier", name, out)
		}
	}
}

// parseFoldableValue: a carrier is never foldable; a concrete list or map
// of scalars is; one holding a carrier is not; nor is a list or map value
// whose payload AsList or AsMap cannot read.
func TestParseFoldableValue(t *testing.T) {
	if parseFoldableValue(core.NewCarrier(core.TAny)) {
		t.Error("a carrier is not foldable")
	}
	if !parseFoldableValue(core.NewList([]core.Value{core.NewInteger(1), core.NewString("x")})) {
		t.Error("a concrete scalar list is foldable")
	}
	if parseFoldableValue(core.NewList([]core.Value{core.NewCarrier(core.TAny)})) {
		t.Error("a list with a carrier element is not foldable")
	}
	mOK := core.NewOrderedMap()
	mOK.Set("a", core.NewInteger(1))
	if !parseFoldableValue(core.NewMap(mOK)) {
		t.Error("a concrete scalar map is foldable")
	}
	mBad := core.NewOrderedMap()
	mBad.Set("a", core.NewCarrier(core.TAny))
	if parseFoldableValue(core.NewMap(mBad)) {
		t.Error("a map with a carrier value is not foldable")
	}
	if parseFoldableValue(core.NewExtension(core.TList, "unreadable")) {
		t.Error("a list value AsList cannot read is not foldable")
	}
	if parseFoldableValue(core.NewExtension(core.TMap, "unreadable")) {
		t.Error("a map value AsMap cannot read is not foldable")
	}
}

// The fold test for a pure parser reads its operands a member at a time: a
// value that ends at the bound is foldable; one a level deeper, and one
// that holds itself, are not — the test could not read them to their end.
func TestParseFoldableDepth(t *testing.T) {
	if !parseFoldableValue(depthNestList(core.MaxValueDepth)) {
		t.Fatal("a list that ends at the bound is foldable")
	}
	for name, v := range map[string]core.Value{
		"a list a level past the bound": depthNestList(core.MaxValueDepth + 1),
		"a map that holds itself":       depthSelfMap(),
	} {
		before := core.ValueDepthRefusals()
		if parseFoldableValue(v) {
			t.Fatalf("%s is not foldable", name)
		}
		if n := core.ValueDepthRefusals() - before; n != 1 {
			t.Fatalf("%s: the refusal is counted once, counted %d", name, n)
		}
	}
}

// ParseLang.source answers a source's String, and refuses a value that is
// none.
func TestParseSourceHandler(t *testing.T) {
	r := parseLangReg(t)
	oneString(t, "ParseLang.source {src:'abc'}", topRun(t, r, `ParseLang.source {src:'abc'}`), "abc")
	wantErr(t, "ParseLang.source 5", topErr(t, r, `ParseLang.source 5`), "parse_bad_source")
	if _, err := parseSourceHandler([]core.Value{core.NewInteger(5)}, nil, nil, r); err == nil {
		t.Error("parseSourceHandler: an Integer source should error")
	}
}

// NewParseLangFn checks its spec: a name, a handler, at most one result
// type, and a name that is a word's. NewFormatParserFn and a Pure spec
// build concrete function values.
func TestNewParseLangFnValidation(t *testing.T) {
	if _, err := NewParseLangFn(ParseLangSpec{Name: "", Handler: nopParser}); err == nil ||
		!strings.Contains(err.Error(), "Name must not be empty") {
		t.Errorf("NewParseLangFn: an empty Name should error, got %v", err)
	}
	if _, err := NewParseLangFn(ParseLangSpec{Name: "x"}); err == nil ||
		!strings.Contains(err.Error(), "Handler must not be nil") {
		t.Errorf("NewParseLangFn: a nil Handler should error, got %v", err)
	}
	if _, err := NewParseLangFn(ParseLangSpec{Name: "not a word", Handler: nopParser}); err == nil ||
		!strings.Contains(err.Error(), "name is not a valid word") {
		t.Errorf("NewParseLangFn: a name that is no word's should error, got %v", err)
	}
	if _, err := NewParseLangFn(ParseLangSpec{Name: "multi", Handler: nopParser,
		Returns: []*core.Type{core.TAny, core.TAny}}); err == nil ||
		!strings.Contains(err.Error(), "a parser yields exactly one result") {
		t.Errorf("NewParseLangFn: a spec of two results should error, got %v", err)
	}
	if v, err := NewFormatParserFn("fmtfn", testFmt{}); err != nil || !core.IsConcrete(&v) {
		t.Errorf("NewFormatParserFn should build a concrete fn value, got %v (err %v)", v, err)
	}
	if v, err := NewParseLangFn(ParseLangSpec{Name: "purefn", Handler: nopParser, Pure: true}); err != nil || !core.IsConcrete(&v) {
		t.Errorf("NewParseLangFn with Pure should build a concrete fn value, got %v (err %v)", v, err)
	}
}

// The ParseLang.register tombstone raises parse_registry_frozen, with the
// way forward in its hint.
func TestParseRegisterTombstone(t *testing.T) {
	r := testRegistry(t)
	_, err := parseRegisterFrozenHandler(nil, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "parse_registry_frozen") {
		t.Errorf("register tombstone must raise parse_registry_frozen, got %v", err)
	}
}

// A tabnas kind's handler declines a source that is not concrete.
func TestTabnasParserSrcError(t *testing.T) {
	r := testRegistry(t)
	specs := tabnasParserSpecs()
	if len(specs) == 0 {
		t.Fatal("want the tabnas parser specs")
	}
	if _, err := specs[0].Handler([]core.Value{stringLit(), emptyOpts()}, nil, nil, r); err == nil {
		t.Error("tabnas handler: non-concrete src should error")
	}
}

// `parse <kind>` converts its options between a value and Go data, and its
// document from decoded data to a value. Options or a document nested past
// core.MaxValueDepth are refused with the conversion's `evaluation_limit`,
// and the refusal goes up as it is: it is not a syntax error in the
// document (NUR535). Before the count a document nested deep enough ran
// the Go stack out, which ends the process. (aontu's twin is the
// language's, in lang/go/modules, which adds that kind.)
func TestParseOptionsAndDocumentDepth(t *testing.T) {
	r := testRegistry(t)
	past := depthOptsPast()
	src := core.NewString("[1]")

	// A host format: its options, and a refusal from its decoder.
	h := formatParseHandler("x", testOptFmt{testFmt{out: []core.Value{core.NewInteger(7)}}})
	if _, err := h([]core.Value{src, past}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("a host format's options past the bound: %v; want the refusal", err)
	}
	hr := formatParseHandler("x", testFmt{decErr: core.ValueTooDeep("x")})
	if _, err := hr([]core.Value{src, emptyOpts()}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("a host format's refusal: %v; want it as it is, not parse_syntax_error", err)
	}

	// A tabnas kind: its options, and a document at and past the bound.
	doc := func(levels int) core.Value {
		return core.NewString(strings.Repeat("[", levels) + "1" + strings.Repeat("]", levels))
	}
	found := false
	for _, spec := range tabnasParserSpecs() {
		if spec.Name != "json" {
			continue
		}
		found = true
		if _, err := spec.Handler([]core.Value{src, past}, nil, nil, r); !core.IsValueTooDeep(err) {
			t.Errorf("parse json with options past the bound: %v; want the refusal", err)
		}
		if out, err := spec.Handler([]core.Value{doc(core.MaxValueDepth), emptyOpts()}, nil, nil, r); err != nil || len(out) != 1 {
			t.Errorf("parse json of a document at the bound: %v", err)
		}
		if _, err := spec.Handler([]core.Value{doc(core.MaxValueDepth + 1), emptyOpts()}, nil, nil, r); !core.IsValueTooDeep(err) {
			t.Errorf("parse json of a document one past the bound: %v; want the refusal", err)
		}
	}
	if !found {
		t.Fatal("no json parse kind")
	}
}
