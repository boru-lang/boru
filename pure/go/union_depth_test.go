package pure

// The words whose answer is a union refuse two alternatives they cannot
// tell apart or put in order, nested past the depth bound (NUR535): `tany`
// over a list, and `tpartial`, whose fields each become `T tor None`. Built
// the lenient way, the union kept both copies of a value repeated, in the
// order they were written.

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

func TestTanyDepth(t *testing.T) {
	r := opsReg(t)
	tany := func(alts ...core.Value) ([]core.Value, error) {
		return tanyHandler([]core.Value{core.NewList(alts)}, nil, nil, r)
	}
	// At the bound a value repeated is one alternative: the value itself.
	one := leafList(core.MaxValueDepth, core.NewInteger(1))
	if out, err := tany(one, leafList(core.MaxValueDepth, core.NewInteger(1))); err != nil || len(out) != 1 || core.IsDisjunct(&out[0]) {
		t.Errorf("tany of a value repeated at the bound = %v, %v; want the value", out, err)
	}
	// Past it the repeat cannot be seen: refused, counted once.
	past := leafList(core.MaxValueDepth+1, core.NewInteger(1))
	if !refusedWith(func() error { _, err := tany(past, leafList(core.MaxValueDepth+1, core.NewInteger(1))); return err }) {
		t.Error("tany of a value repeated past the bound: want the refusal, counted once")
	}
	if !refusedWith(func() error { _, err := tany(leafList(core.MaxValueDepth+1, core.NewInteger(2)), past); return err }) {
		t.Error("tany of two values that differ past the bound: want the refusal, counted once")
	}
	// A pair settled above the bound is a union.
	if out, err := tany(past, core.NewInteger(1)); err != nil || len(out) != 1 || !core.IsDisjunct(&out[0]) {
		t.Errorf("tany of a deep list and an integer = %v, %v; want the union", out, err)
	}
}

func TestTpartialDepth(t *testing.T) {
	r := opsReg(t)
	// fields is one field whose type is the union of alts, made the
	// lenient way, as no word now makes it.
	fields := func(alts ...core.Value) *core.OrderedMap {
		m := core.NewOrderedMap()
		m.Set("k", core.NewDisjunct(alts))
		return m
	}
	record := func(f *core.OrderedMap) core.Value { return core.NewRecordType(f) }
	class := func(f *core.OrderedMap) core.Value {
		id := core.GenerateObjectTypeID()
		return core.NewClassType(r.Types.MintType(id, core.TClass), core.ClassTypeInfo{Fields: f, ID: id})
	}
	past := func(leaf int64) core.Value { return leafList(core.MaxValueDepth+1, core.NewInteger(leaf)) }
	for name, mk := range map[string]func(*core.OrderedMap) core.Value{"record": record, "object": class} {
		// A field that is two values past the bound: refused, once.
		if !refusedWith(func() error {
			_, err := tpartialHandler([]core.Value{mk(fields(past(2), past(1)))}, nil, nil, r)
			return err
		}) {
			t.Errorf("tpartial of a %s type with a union of two deep values: want the refusal, counted once", name)
		}
		// A field settled above the bound gains None.
		out, err := tpartialHandler([]core.Value{mk(fields(past(1), core.NewTypeLiteral(core.TString)))}, nil, nil, r)
		if err != nil || len(out) != 1 {
			t.Errorf("tpartial of a %s type with a deep list or a string = %v, %v", name, out, err)
		}
	}
}
