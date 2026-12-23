package modules

import (
	"errors"
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
)

// TestW9RunCheckPropRandInstanceError drives runCheckProp's per-iteration
// seeded-instance failure arm (boru:rand's Instance, 4 stmts) via the seam.
func TestW9RunCheckPropRandInstanceError(t *testing.T) {
	r := testRegistry(t)
	orig := w9BuildSeededRandInstance
	t.Cleanup(func() { w9BuildSeededRandInstance = orig })
	w9BuildSeededRandInstance = func(int64) (*native.OrderedMap, error) {
		return nil, errors.New("w9 rand-instance boom")
	}

	args := []native.Value{
		native.NewString("p"),
		native.NewList([]native.Value{native.NewInteger(1)}), // gen (never runs)
		native.NewList([]native.Value{native.NewInteger(1)}), // property
		native.NewInteger(2),                                 // runs
		native.NewInteger(1),                                 // seed
		native.NewInteger(0),                                 // maxShrinks (skip shrink)
	}
	out, err := runCheckProp(r, args)
	if err != nil {
		t.Fatalf("runCheckProp: %v", err)
	}
	m, _ := native.AsMap(out[0])
	okV, _ := m.Get("ok")
	if b, _ := okV.AsConcreteBoolean(); b {
		t.Error("expected the rand-instance failure to mark the property failed")
	}
}
