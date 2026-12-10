package pure

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The unify word, and the check pass's fold of it (unify.go).

func TestUnify(t *testing.T) {
	r := opsReg(t)
	unify := func(a, b core.Value) ([]core.Value, error) { return unifyHandler([]core.Value{a, b}, nil, nil, r) }
	out, err := unify(core.NewInteger(1), core.NewInteger(1))
	if err != nil || len(out) != 2 || opsInt(t, out[0]) != 1 || core.Canon(out[1:]) != "true" {
		t.Errorf("unify 1 1 = %v, %v; want 1 true", out, err)
	}
	out, err = unify(core.NewTypeLiteral(core.TInteger), core.NewInteger(7))
	if err != nil || len(out) != 2 || opsInt(t, out[0]) != 7 || core.Canon(out[1:]) != "true" {
		t.Errorf("unify Integer 7 = %v, %v; want 7 true", out, err)
	}
	// A pair that does not unify answers the failure marker.
	out, err = unify(core.NewInteger(2), core.NewInteger(3))
	if err != nil || core.Canon(out) != "'~unify-fail' false" {
		t.Errorf("unify 2 3 = %v, %v; want '~unify-fail' false", out, err)
	}
	// A pair the unifier must read past the bound is refused, not failed.
	past := depthList(core.MaxValueDepth + 1)
	if !refusedWith(func() error { _, err := unify(past, past); return err }) {
		t.Error("unify of two lists past the bound: want the refusal, counted once")
	}
	// Through the engine.
	for src, want := range map[string]string{
		`unify 1 1`:                             "1 true",
		`unify 2 3`:                             "'~unify-fail' false",
		`Integer unify 5`:                       "5 true",
		`[1 2] unify [1 2]`:                     "[1 2] true",
		`None unify Any`:                        "None true",
		`unify {a:1} {a:1}`:                     "{a:1} true",
		`unify "a" Integer`:                     "'~unify-fail' false",
		`(Integer gt 10) unify (Integer lt 20)`: "(Integer gt 10 lt 20) true",
	} {
		if got := evalOn(t, r, src); got != want {
			t.Errorf("%s = %s, want %s", src, got, want)
		}
	}
}

// unifyFoldable: a bare type node, or concrete inert data all the way
// down.
func TestUnifyFoldable(t *testing.T) {
	broken := func(typ *core.Type) core.Value {
		v := core.NewInteger(1)
		v.SetParent(typ)
		return v
	}
	for name, tc := range map[string]struct {
		v    core.Value
		want bool
	}{
		"a type literal":               {core.NewTypeLiteral(core.TInteger), true},
		"a scalar":                     {core.NewInteger(1), true},
		"none":                         {core.NewTypeLiteral(core.TNone), true},
		"a list of scalars":            {core.NewList([]core.Value{core.NewInteger(1)}), true},
		"a map of scalars":             {mapOf("a", core.NewInteger(1)), true},
		"a list holding a type":        {core.NewList([]core.Value{core.NewTypeLiteral(core.TString)}), true},
		"a carrier":                    {core.NewCarrier(core.TInteger), false},
		"a dynamic carrier":            {core.NewDynamicCarrier(core.TAny), false},
		"a list holding a carrier":     {core.NewList([]core.Value{core.NewCarrier(core.TInteger)}), false},
		"a map holding a carrier":      {mapOf("a", core.NewCarrier(core.TInteger)), false},
		"a List with no list in it":    {broken(core.TList), false},
		"a Map with no map in it":      {broken(core.TMap), false},
		"a function":                   {anonymous(0), false},
		"a flex map that holds itself": {selfMap(), false},
	} {
		if got := unifyFoldable(tc.v); got != tc.want {
			t.Errorf("%s: foldable %v, want %v", name, got, tc.want)
		}
	}
}

// The fold reads its operands on a count: at the bound it folds; past it,
// or round a flex map that holds itself, it does not, the refusal counted
// once.
func TestUnifyFoldableDepth(t *testing.T) {
	if !unifyFoldable(depthList(core.MaxValueDepth)) {
		t.Error("a list at the bound: want foldable")
	}
	var ok bool
	if !refusedOnce(func() { ok = unifyFoldable(depthList(core.MaxValueDepth + 1)) }) || ok {
		t.Error("a list past the bound: want not foldable, counted once")
	}
	if !refusedOnce(func() { ok = unifyFoldable(depthMaps(core.MaxValueDepth + 1)) }) || ok {
		t.Error("a map past the bound: want not foldable, counted once")
	}
	if !refusedOnce(func() { ok = unifyFoldable(selfMap()) }) || ok {
		t.Error("a flex map that holds itself: want not foldable, counted once")
	}
	r := mirrorReg(t)
	at := depthList(core.MaxValueDepth)
	if out := unifyFoldReturns([]core.Value{at, at}, r); len(out) != 2 || out[0].Carrier() {
		t.Errorf("the fold of a pair at the bound = %v; want the unified value", out)
	}
}

// The check pass folds unify over two foldable operands to the word's own
// answer, and models any other pair by the declared shape.
func TestUnifyFoldReturns(t *testing.T) {
	r := mirrorReg(t)
	declared := func(out []core.Value) bool {
		return len(out) == 2 && core.IsDynamic(&out[0]) && out[0].Parent().Equal(core.TAny) &&
			out[1].Carrier() && out[1].Parent().Equal(core.TBoolean)
	}
	if out := unifyFoldReturns([]core.Value{core.NewCarrier(core.TInteger), core.NewInteger(1)}, r); !declared(out) {
		t.Errorf("a carrier and 1: %v, want the declared shape", out)
	}
	if out := unifyFoldReturns([]core.Value{core.NewInteger(1), core.NewCarrier(core.TInteger)}, r); !declared(out) {
		t.Errorf("1 and a carrier: %v, want the declared shape", out)
	}
	if out := unifyFoldReturns([]core.Value{core.NewInteger(1)}, r); !declared(out) {
		t.Errorf("one operand: %v, want the declared shape", out)
	}
	if out := unifyFoldReturns([]core.Value{core.NewInteger(2), core.NewInteger(3)}, r); core.Canon(out) != "'~unify-fail' false" {
		t.Errorf("2 and 3: %v, want the failure the word answers", out)
	}
	if out := unifyFoldReturns([]core.Value{core.NewTypeLiteral(core.TInteger), core.NewInteger(5)}, r); core.Canon(out) != "5 true" {
		t.Errorf("Integer and 5: %v, want 5 true", out)
	}
}
