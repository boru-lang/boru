package modules

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// docToAny's Map-branch AsMap-nil fallback (query.go) is a dead
// defensive guard: the only concrete TMap-conforming values that make
// AsMap return nil are typed-map carriers ({:T}), and the shared
// conversion the fallback delegates to (pure.ValueToAnyOn) itself panics
// on those (its Map case calls m.Len() on the nil map). No non-panicking
// input can reach the arm, so it is unexercisable without provoking the
// shared-helper panic. Left uncovered by proof rather than a fabricated
// Frankenstein value.

// TestS7B_QueryDocToAnyListIdeal drives docToAny's List-branch Ideal
// fallback: a concrete TList value AsList cannot read (an empty typed-list
// carrier) is projected through idealListToAny.
func TestS7B_QueryDocToAnyListIdeal(t *testing.T) {
	v := core.NewTypedList(core.NewTypeLiteral(core.TInteger))
	_ = docToAny(&core.ValueWalk{}, v)
}

// w8Store builds a concrete Store Ideal value with the given fields.
func w8Store(fields map[string]core.Value) core.Value {
	return core.NewStoreValue(core.TStore, &core.StoreInstanceInfo{
		TypeName: "Object/Store",
		Data:     fields,
	})
}

// TestW8QueryDocToAnyIdealMap drives docToAny's default-branch Ideal→map
// projection (query.go): a concrete Store projects to a non-empty map.
func TestW8QueryDocToAnyIdealMap(t *testing.T) {
	out := docToAny(&core.ValueWalk{}, w8Store(map[string]core.Value{"x": core.NewInteger(1)}))
	m, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("docToAny(Store) = %#v, want map[string]any", out)
	}
	if _, has := m["x"]; !has {
		t.Errorf("docToAny(Store) = %#v, want an x field", m)
	}
}

// TestW8QueryIdealListToAnyError drives idealListToAny's ConvertIdealToList
// error fallback (query.go): a scalar is not list-convertible.
func TestW8QueryIdealListToAnyError(t *testing.T) {
	_ = idealListToAny(&core.ValueWalk{}, core.NewInteger(5)) // must not panic; falls back to ValueToAny
}

// w9ListConv is a custom Ideal Behavior whose ToList is test-controlled, to
// drive idealListToAny's two error arms.
type w9ListConv struct {
	list core.Value
	err  error
}

func (w9ListConv) Match(v core.Value, t *core.Type) bool {
	return core.DefaultBehavior.Match(v, t)
}
func (w9ListConv) Format(v core.Value) string { return core.DefaultBehavior.Format(v) }
func (w9ListConv) Equal(a, b core.Value) bool { return core.DefaultBehavior.Equal(a, b) }
func (w9ListConv) ToMap(core.Value) (core.Value, error) {
	return core.NewMap(core.NewOrderedMap()), nil
}
func (c w9ListConv) ToList(core.Value) (core.Value, error) { return c.list, c.err }

// TestW9IdealListToAnyErrorArms drives idealListToAny's ConvertIdealToList
// error and its AsList-error fallbacks (query.go).
func TestW9IdealListToAnyErrorArms(t *testing.T) {
	r := testRegistry(t)

	// A converter whose ToList returns a real error.
	tErr := r.Types.MintTypeWithBehavior("W9ListErr", core.TIdeal,
		w9ListConv{err: errors.New("boom")})
	if out := idealListToAny(&core.ValueWalk{}, core.NewExtension(tErr, "x")); out == nil {
		t.Error("idealListToAny(convert-error) should fall back to ValueToAny")
	}

	// A converter whose ToList succeeds but returns a non-list value.
	tNL := r.Types.MintTypeWithBehavior("W9ListNL", core.TIdeal,
		w9ListConv{list: core.NewInteger(7)})
	if out := idealListToAny(&core.ValueWalk{}, core.NewExtension(tNL, "x")); out == nil {
		t.Error("idealListToAny(non-list result) should fall back to ValueToAny")
	}
}
