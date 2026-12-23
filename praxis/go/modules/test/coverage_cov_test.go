package test

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// coverDenominator declines (nil) on a registry with no parser and on a source
// that fails to parse.
func TestCoverDenominatorDeclines(t *testing.T) {
	noParse, err := language()
	if err != nil {
		t.Fatal(err)
	}
	noParse.SetParseFunc(nil) // a registry with no parser
	if d := coverDenominator(noParse, "def x 1"); d != nil {
		t.Fatalf("nil ParseFunc must decline, got %v", d)
	}

	withParse, err := language()
	if err != nil {
		t.Fatal(err)
	}
	if d := coverDenominator(withParse, "((( not valid boru"); d != nil {
		t.Fatalf("unparseable source must decline, got %v", d)
	}
	// A parseable source yields a non-empty denominator.
	if d := coverDenominator(withParse, "def x 1\ndef y (x add 1)"); len(d) == 0 {
		t.Fatalf("parseable source must yield rows")
	}
}

// Test.coverage on a source id whose registered source fails to parse raises
// test_cover_bad_source (exercises the coverDenominator-nil arm in the native).
func TestCoverageBadSource(t *testing.T) {
	r := newLanguage(t)
	r.RegisterCoverSource("bad", "((( unparseable")
	vals, perr := parser.Parse(`import "boru:test"  Test.coverage "bad"`)
	if perr != nil {
		t.Fatal(perr)
	}
	_, rerr := core.NewTop(r).Run(vals)
	if rerr == nil || !contains(rerr.Error(), "test_cover_bad_source") {
		t.Fatalf("want test_cover_bad_source, got %v", rerr)
	}
}

// The arg-guard error arms: invoking the handlers directly with a non-concrete
// (type-literal) arg reaches the RequireConcreteList / AsConcreteString guards
// that normal sig dispatch cannot land (a type literal matches no forward sig).
func TestCoverHandlerArgGuards(t *testing.T) {
	parent, err := language()
	if err != nil {
		t.Fatal(err)
	}
	handler := func(name string) core.Handler {
		for _, nf := range coverNatives(parent) {
			if nf.Name == name {
				return nf.Signatures[0].Impl.(*core.GoImpl).Handler
			}
		}
		t.Fatalf("native %q not found", name)
		return nil
	}
	// test-cover with a List type literal → RequireConcreteList guard.
	if _, e := handler("test-cover")([]core.Value{core.NewTypeLiteral(core.TList)}, nil, nil, parent); e == nil {
		t.Fatalf("test-cover of a non-concrete body must error")
	}
	// test-coverage with a String type literal → AsConcreteString guard.
	if _, e := handler("test-coverage")([]core.Value{core.NewTypeLiteral(core.TString)}, nil, nil, parent); e == nil {
		t.Fatalf("test-coverage of a non-concrete id must error")
	}
}
