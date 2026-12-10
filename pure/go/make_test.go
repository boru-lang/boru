package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The check-mode make model executes Ideal.Instantiate over concrete
// data ONLY for kinds that declare PureInstantiate (PR #346 review):
// the Ideal contract puts no purity requirement on Instantiate in
// general, so a host-registered constructor — one that may touch
// services, mutate registry state, or be nondeterministic — must never
// run at analysis time. Both directions of the gate are pinned here
// with the same claiming kind, differing only in the marker.

func scalarClaimingIdeal(name string, called *bool, pure bool) *core.Ideal {
	return &core.Ideal{
		Name:    name,
		Enabled: true,
		Accepts: func(base core.Value) bool {
			// A bare type node IS its lattice node (NewTypeLiteral
			// returns *t), so claim the target by node identity.
			n := core.TypeNodeOf(base)
			return core.IsBareTypeNode(&base) && n != nil && n.Equal(core.TScalar)
		},
		Instantiate: func(_, data core.Value, _ *core.Registry) ([]core.Value, error) {
			*called = true
			return []core.Value{data}, nil
		},
		PureInstantiate: pure,
	}
}

func TestMakeScalarModelPurityGate(t *testing.T) {
	rf := makeScalarReturns()
	target := core.NewTypeLiteral(core.TScalar)

	// UNMARKED kind: the model must not execute it — the residual is
	// the fresh instance carrier, exactly as if no Ideal claimed the
	// target.
	r := mirrorReg(t)
	called := false
	r.Ideals.Register(scalarClaimingIdeal("HostScalarKind", &called, false))
	if id := r.Ideals.For(target); id == nil || id.Name != "HostScalarKind" {
		t.Fatalf("fixture kind did not claim the bare Scalar target (got %v)", id)
	}
	out := rf([]core.Value{target, core.NewString("x")}, r)
	if called {
		t.Fatal("unmarked Instantiate executed at analysis time")
	}
	if len(out) != 1 || core.IsConcrete(&out[0]) {
		t.Fatalf("unmarked kind's residual = %v, want one fresh carrier", out)
	}

	// The SAME kind marked PureInstantiate: the model runs it and
	// surfaces the concrete result.
	r2 := mirrorReg(t)
	called2 := false
	r2.Ideals.Register(scalarClaimingIdeal("PureScalarKind", &called2, true))
	out2 := rf([]core.Value{target, core.NewString("x")}, r2)
	if !called2 {
		t.Fatal("marked Instantiate did not run at analysis time")
	}
	if len(out2) != 1 || !core.IsConcrete(&out2[0]) {
		t.Fatalf("marked kind's residual = %v, want the concrete construction", out2)
	}
	if s, err := out2[0].AsConcreteString(); err != nil || s != "x" {
		t.Fatalf("surfaced construction = (%q, %v), want the constructor's value", s, err)
	}
}

// TestMakeNodeReturnsTagCarry pins the check residual's element-tag
// carry through make — mirroring exactly what the runtime carries per
// target: weak targets keep header AND typed-literal tags, flex targets
// keep the header tag only (FlexDeepCopy), other targets keep none.
func TestMakeNodeReturnsTagCarry(t *testing.T) {
	r := mirrorReg(t)
	fn := makeNodeReturns()
	intLit := core.NewTypeLiteral(core.TInteger)

	om := core.NewOrderedMap()
	om.Set("a", core.NewInteger(1))
	headerMap := core.NewMap(om)
	headerMap.SetElemConstraint(intLit)
	literalMap := core.NewValueRaw(core.TMap, core.ChildTypeInfo{
		Child:   intLit,
		Entries: []core.ChildEntry{{Key: "a", Value: core.NewInteger(1)}},
	})

	for _, tc := range []struct {
		name    string
		target  *core.Type
		src     core.Value
		carried bool
	}{
		{"weak map, header source", core.TWeakFlexMap, headerMap, true},
		{"weak map, typed literal", core.TWeakFlexMap, literalMap, true},
		{"weak list, header source", core.TWeakFlexList, headerMap, true},
		{"flex map, header source", core.TFlexMap, headerMap, true},
		{"flex map, typed literal (runtime drops it)", core.TFlexMap, literalMap, false},
		{"plain Map target (no tag home)", core.TMap, headerMap, false},
	} {
		out := fn([]core.Value{core.NewTypeLiteral(tc.target), tc.src}, r)
		if len(out) != 1 {
			t.Fatalf("%s: residual = %v", tc.name, out)
		}
		_, ok := out[0].ElemConstraint()
		if ok != tc.carried {
			t.Errorf("%s: carried=%v, want %v", tc.name, ok, tc.carried)
		}
	}
	// Arity and non-bare-target guards pass through untouched.
	if out := fn([]core.Value{core.NewTypeLiteral(core.TWeakFlexMap)}, r); len(out) != 1 {
		t.Errorf("short-args residual = %v", out)
	}
	if out := fn([]core.Value{core.NewMap(om), headerMap}, r); len(out) != 1 {
		t.Errorf("concrete-target residual = %v", out)
	}
}

// The class and Resource sig's check-mode result validates a construction
// map against the target's schema — an unknown field is flagged — and is
// one fresh instance whatever it finds; a call without its source reads no
// schema.
func TestMakeObjReturnsChecksTheConstruction(t *testing.T) {
	r := mirrorReg(t)
	fields := core.NewOrderedMap()
	fields.Set("x", core.NewTypeLiteral(core.TInteger))
	point := core.NewClassType(r.Types.MintType("Pt", core.TClass), core.ClassTypeInfo{Name: "Pt", Fields: fields})
	rf := makeObjReturns()

	if out := rf([]core.Value{point}, r); len(out) != 1 || len(r.Check.Diagnostics) != 0 {
		t.Fatalf("no source: residual %v, diagnostics %+v", out, r.Check.Diagnostics)
	}
	out := rf([]core.Value{point, mapOf("x", core.NewInteger(1), "z", core.NewInteger(2))}, r)
	if len(out) != 1 || core.IsConcrete(&out[0]) {
		t.Fatalf("residual = %v, want one fresh instance", out)
	}
	if d := r.Check.Diagnostics; len(d) != 1 || !strings.Contains(d[0].Detail, `unknown field "z" for class Pt`) {
		t.Fatalf("diagnostics = %+v, want the unknown field z", d)
	}
}
