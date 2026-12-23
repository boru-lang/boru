package test

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// TestW9RunCheckPropRandInstanceError drives runCheckProp's per-iteration
// seeded-instance failure arm (boru:rand's Instance, 4 stmts) via the seam.
func TestW9RunCheckPropRandInstanceError(t *testing.T) {
	r := testRegistry(t)
	orig := seededRandInstance
	t.Cleanup(func() { seededRandInstance = orig })
	seededRandInstance = func(int64) (*core.OrderedMap, error) {
		return nil, errors.New("w9 rand-instance boom")
	}

	args := []core.Value{
		core.NewString("p"),
		core.NewList([]core.Value{core.NewInteger(1)}), // gen (never runs)
		core.NewList([]core.Value{core.NewInteger(1)}), // property
		core.NewInteger(2),                             // runs
		core.NewInteger(1),                             // seed
		core.NewInteger(0),                             // maxShrinks (skip shrink)
	}
	out, err := runCheckProp(r, args, seeded)
	if err != nil {
		t.Fatalf("runCheckProp: %v", err)
	}
	m, _ := core.AsMap(out[0])
	okV, _ := m.Get("ok")
	if b, _ := okV.AsConcreteBoolean(); b {
		t.Error("expected the rand-instance failure to mark the property failed")
	}
}
