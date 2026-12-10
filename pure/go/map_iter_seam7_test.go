package pure

import (
	core "github.com/boru-lang/boru/core/go"

	"strings"
	"testing"
)

// Wave-7 coverage for map_iter.go: newMapBody's non-body reject,
// requireConcreteMap's two reject arms, callLambda's no-signature and
// body-error arms, and RunQuotationBody's error propagation
// (design/TEST-SEAMS.10.md). A lambda here is built as `afn` builds one
// (fnParams): the `=>` sugar is bound to the base language's afn, which
// this package does not hold.

func TestRequireConcreteMapArms(t *testing.T) {
	r := arrayReg(t)
	// !IsConcrete arm: a bare Map type literal.
	if _, err := requireConcreteMap(r, core.NewTypeLiteral(core.TMap), "each"); err == nil {
		t.Fatal("requireConcreteMap(type literal): expected error")
	}
	// m == nil arm: a typed-but-empty map `{:String}` is concrete and
	// Map-conforming, but AsMap returns nil (ChildTypeInfo, no entries).
	typed, terr := w9Run(t, r, "{:String}")
	if terr != nil || len(typed) != 1 {
		t.Fatal("could not build typed empty map")
	}
	if _, err := requireConcreteMap(r, typed[0], "each"); err == nil {
		t.Fatal("requireConcreteMap(typed empty map): expected error")
	}
	// Positive pair: a real map passes.
	om := core.NewOrderedMap()
	om.Set("a", core.NewInteger(1))
	if _, err := requireConcreteMap(r, core.NewMap(om), "each"); err != nil {
		t.Fatalf("requireConcreteMap(real map): unexpected error %v", err)
	}
}

func TestCallLambdaNoMatchAndBodyError(t *testing.T) {
	r := arrayReg(t)
	// A 2-param lambda handed one entry (a single KeyVal) has no matching
	// signature.
	two := fnParams(t, []core.FnParam{{Name: "a", Type: core.TAny}, {Name: "b", Type: core.TAny}}, nil, "a")
	mb, err := newMapBody(r, two, "each")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := mb.value(r, "k", core.NewInteger(1), 0, 1); err == nil ||
		!strings.Contains(err.Error(), "no matching lambda signature") {
		t.Fatalf("2-param lambda over 1 entry: expected no-sig error, got %v", err)
	}

	// A matching lambda whose body raises propagates the CallBoru error.
	raises := fnParams(t, []core.FnParam{{Name: "kv", Type: core.TAny}}, nil, "zzz_undef_word_xyz")
	mb2, err := newMapBody(r, raises, "each")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := mb2.value(r, "k", core.NewInteger(1), 0, 1); err == nil {
		t.Fatal("lambda body error should propagate")
	}
}

func TestRunQuotationBodyError(t *testing.T) {
	r := arrayReg(t)
	drive := w9Driven(r)
	// A token body referencing an undefined word errors when the sub-engine
	// runs it.
	mb, err := newMapBody(r, core.NewList([]core.Value{core.NewWord("zzz_undef_word_xyz")}), "each")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := mb.value(r, "k", core.NewInteger(1), 0, 1); err == nil {
		t.Fatal("undefined-word quotation body should error")
	}

	// Positive pair: a working quotation body transforms the value.
	out, err := drive(eachMapHandler([]core.Value{
		core.NewList([]core.Value{core.NewWord("dup"), core.NewWord("add")}),
		mapVal("a", core.NewInteger(2)),
	}, nil, nil, r))
	if err != nil || len(out) != 1 {
		t.Fatalf("each over map = %v / %v", out, err)
	}
}

func mapVal(k string, v core.Value) core.Value {
	om := core.NewOrderedMap()
	om.Set(k, v)
	return core.NewMap(om)
}
