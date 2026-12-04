package core

import (
	"errors"
	"strings"
	"testing"
)

// A type parameter's bound that comes back to the parameter is refused where
// it is declared (NUR498). A placeholder asks its bound whether it admits a
// value: a bound that asks the placeholder back about the SAME value never
// answered — the walk overflowed the Go stack, which ends the process — and a
// bound whose node is UNDER the placeholder made the lattice's parent chain a
// cycle, which an ancestor walk followed for ever. These tests pin the two
// refusals, that a refusal leaves the placeholder as it was minted, and — the
// other half — the bounds around them that hold their parameter inside a
// container and are attached, and asked, as they were.

// boundCase builds one bound over the placeholder t.
type boundCase struct {
	name  string
	bound func(t *testing.T, r *Registry, param *Type) Value
}

func typeParam(r *Registry, name string) *Type {
	return MintTypeParam(r, GenParam{Name: name})
}

// boundedParam mints a second placeholder and attaches bound to it.
func boundedParam(t *testing.T, r *Registry, name string, bound Value) Value {
	t.Helper()
	u := typeParam(r, name)
	if err := AttachGenBound(r, u, GenParam{Name: name, HasBound: true, Bound: bound}); err != nil {
		t.Fatalf("attaching %s's bound: %v", name, err)
	}
	return NewTypeLiteral(u)
}

// namedType installs a named type whose content is body and returns its node.
func namedType(t *testing.T, r *Registry, name string, body Value) Value {
	t.Helper()
	node, err := r.DefineType(name, body)
	if err != nil {
		t.Fatalf("def %s: %v", name, err)
	}
	return NewTypeLiteral(node)
}

// assertBoundRefused attaches bound to a fresh placeholder T and checks the
// refusal: the code, the detail, a hint, the entry's position, and that the
// placeholder is the unconstrained one it was minted as — which a sound bound
// can still be attached to.
func assertBoundRefused(t *testing.T, tc boundCase, detail func(bound Value) string) {
	t.Helper()
	r := newTestRegistry(t)
	param := typeParam(r, "T")
	bound := tc.bound(t, r, param)
	pos := SrcPos{Row: 3, Col: 7}

	err := AttachGenBound(r, param, GenParam{Name: "T", HasBound: true, Bound: bound, Pos: pos})

	var be *BoruError
	if !errors.As(err, &be) {
		t.Fatalf("AttachGenBound = %v, want a BoruError", err)
	}
	if want := detail(bound); be.Code != "bound_cycle" || be.Detail != want {
		t.Errorf("refused as [%s] %q, want [bound_cycle] %q", be.Code, be.Detail, want)
	}
	if be.Hint == "" {
		t.Error("the refusal carries no hint")
	}
	if be.Row != pos.Row || be.Col != pos.Col {
		t.Errorf("the refusal is at %d:%d, want the entry's %d:%d", be.Row, be.Col, pos.Row, pos.Col)
	}
	// Nothing was attached: no bound, the minted parent, and so every value
	// is still admitted — asking returns.
	if !IsUnconstrainedTypeParam(param) {
		t.Error("a refused bound landed on the placeholder")
	}
	if param.Parent() == nil || !param.Parent().Equal(TTypeParam) {
		t.Error("a refused bound moved the placeholder in the lattice")
	}
	if !addrOf(NewString("s")).Is(param) || !addrOf(NewInteger(1)).Is(param) {
		t.Error("the placeholder no longer admits every value")
	}
	// And the placeholder is still bounded afterwards.
	if err := AttachGenBound(r, param, GenParam{Name: "T", HasBound: true, Bound: NewTypeLiteral(TInteger)}); err != nil {
		t.Fatalf("a sound bound after the refusal: %v", err)
	}
	if !addrOf(NewInteger(1)).Is(param) || addrOf(NewString("s")).Is(param) {
		t.Error("the bound attached after the refusal is not the one consulted")
	}
}

func TestAttachGenBoundRefusesABoundThatReachesItsParameter(t *testing.T) {
	integer := NewTypeLiteral(TInteger)
	cases := []boundCase{
		{"the parameter itself", func(_ *testing.T, _ *Registry, p *Type) Value {
			return NewTypeLiteral(p)
		}},
		{"a union with it", func(_ *testing.T, _ *Registry, p *Type) Value {
			return NewDisjunct([]Value{integer, NewTypeLiteral(p)})
		}},
		{"an enum with it", func(_ *testing.T, _ *Registry, p *Type) Value {
			return NewEnum([]Value{NewTypeLiteral(p), integer})
		}},
		{"its complement", func(_ *testing.T, _ *Registry, p *Type) Value {
			return NewNegation(NewTypeLiteral(p))
		}},
		{"the complement of a union with it", func(_ *testing.T, _ *Registry, p *Type) Value {
			return NewNegation(NewDisjunct([]Value{NewTypeLiteral(p), integer}))
		}},
		{"a union with its complement", func(_ *testing.T, _ *Registry, p *Type) Value {
			return NewDisjunct([]Value{integer, NewNegation(NewTypeLiteral(p))})
		}},
		{"a union of unions with it", func(_ *testing.T, _ *Registry, p *Type) Value {
			return NewDisjunct([]Value{integer, NewDisjunct([]Value{NewTypeLiteral(TString), NewTypeLiteral(p)})})
		}},
		{"a named union with it", func(t *testing.T, r *Registry, p *Type) Value {
			return namedType(t, r, "Looped", NewDisjunct([]Value{NewTypeLiteral(p), integer}))
		}},
		{"a named complement of it", func(t *testing.T, r *Registry, p *Type) Value {
			return namedType(t, r, "Others", NewNegation(NewTypeLiteral(p)))
		}},
		// Another parameter is asked through ITS bound: one declared inside
		// this parameter's own entry may name this parameter there.
		{"another parameter whose bound is a union with it", func(t *testing.T, r *Registry, p *Type) Value {
			return boundedParam(t, r, "U", NewDisjunct([]Value{NewTypeLiteral(p), integer}))
		}},
		{"a union with another parameter whose bound is its complement", func(t *testing.T, r *Registry, p *Type) Value {
			u := boundedParam(t, r, "U", NewNegation(NewTypeLiteral(p)))
			return NewDisjunct([]Value{integer, u})
		}},
		{"another parameter bounded by it", func(t *testing.T, r *Registry, p *Type) Value {
			return boundedParam(t, r, "U", NewTypeLiteral(p))
		}},
		{"a parameter bounded by a parameter bounded by it", func(t *testing.T, r *Registry, p *Type) Value {
			u := boundedParam(t, r, "U", NewDisjunct([]Value{NewTypeLiteral(p), integer}))
			return boundedParam(t, r, "V", NewDisjunct([]Value{u, NewTypeLiteral(TString)}))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertBoundRefused(t, tc, func(bound Value) string {
				return "gen: parameter T: its bound " + bound.String() + " reaches T itself"
			})
		})
	}
	// The text, once, as a program reads it.
	r := newTestRegistry(t)
	param := typeParam(r, "T")
	err := AttachGenBound(r, param, GenParam{Name: "T", HasBound: true, Bound: NewTypeLiteral(param)})
	if err == nil || !strings.HasPrefix(err.Error(), "[boru/bound_cycle]: gen: parameter T: its bound T reaches T itself\n") {
		t.Errorf("the parameter as its own bound: %v", err)
	}
}

func TestAttachGenBoundRefusesABoundUnderItsParameter(t *testing.T) {
	named := func(bound Value) string {
		return "gen: parameter T: its bound " + bound.String() + " is a type under T"
	}
	unnamed := func(Value) string { return "gen: parameter T: its bound is a type under T" }
	cases := []struct {
		boundCase
		detail func(Value) string
	}{
		// `(refine T)` is a type with no name until `def` gives it one.
		{boundCase{"a newtype of it", func(_ *testing.T, r *Registry, p *Type) Value {
			return NewTypeLiteral(r.Types.MintRefinePrefab(p))
		}}, unnamed},
		{boundCase{"a named newtype of it", func(_ *testing.T, r *Registry, p *Type) Value {
			return NewTypeLiteral(r.Types.MintType("Under", p))
		}}, named},
		{boundCase{"a newtype of a newtype of it", func(_ *testing.T, r *Registry, p *Type) Value {
			return NewTypeLiteral(r.Types.MintType("Deeper", r.Types.MintType("Under", p)))
		}}, named},
		// No word makes a class or a surface under a placeholder; the
		// attachment refuses one all the same, whoever built it.
		{boundCase{"a class under it", func(_ *testing.T, r *Registry, p *Type) Value {
			return NewClassType(r.Types.MintType("Klass", p), ClassTypeInfo{Fields: NewOrderedMap()})
		}}, named},
		{boundCase{"a surface under it", func(_ *testing.T, r *Registry, p *Type) Value {
			return NewSurfaceType(r.Types.MintType("Face", p), &SurfaceInfo{Required: NewOrderedMap()})
		}}, named},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertBoundRefused(t, tc.boundCase, tc.detail)
		})
	}
}

// A refusal needs no registry: the kernel attaches a bound for a host that
// has only the node in hand.
func TestAttachGenBoundRefusesWithoutARegistry(t *testing.T) {
	param := typeParam(newTestRegistry(t), "T")
	err := AttachGenBound(nil, param, GenParam{Name: "T", HasBound: true, Bound: NewNegation(NewTypeLiteral(param))})
	var be *BoruError
	if !errors.As(err, &be) || be.Code != "bound_cycle" {
		t.Fatalf("AttachGenBound without a registry = %v, want bound_cycle", err)
	}
}

// What holds the parameter inside a container is no cycle: each step of the
// question takes a part of the value, and a value has finitely many. Such a
// bound is attached, and asking the placeholder returns.
func TestAttachGenBoundAttachesABoundThatHoldsItsParameter(t *testing.T) {
	integer := NewTypeLiteral(TInteger)
	listOf := func(v Value) Value { return NewTypedList(v) }
	cases := []struct {
		boundCase
		// admits says whether the bound admits each of: 1, 's', [], [[]].
		admits [4]bool
	}{
		{boundCase{"a list of it", func(_ *testing.T, _ *Registry, p *Type) Value {
			return listOf(NewTypeLiteral(p))
		}}, [4]bool{false, false, true, true}},
		{boundCase{"a map of it", func(_ *testing.T, _ *Registry, p *Type) Value {
			return NewTypedMap(NewTypeLiteral(p))
		}}, [4]bool{false, false, false, false}},
		{boundCase{"a union of a list of it and a plain type", func(_ *testing.T, _ *Registry, p *Type) Value {
			return NewDisjunct([]Value{listOf(NewTypeLiteral(p)), integer})
		}}, [4]bool{true, false, true, true}},
		{boundCase{"the complement of a list of it", func(_ *testing.T, _ *Registry, p *Type) Value {
			return NewNegation(listOf(NewTypeLiteral(p)))
		}}, [4]bool{true, true, false, true}},
		{boundCase{"a list of a union with it", func(_ *testing.T, _ *Registry, p *Type) Value {
			return listOf(NewDisjunct([]Value{NewTypeLiteral(p), integer}))
		}}, [4]bool{false, false, true, true}},
		{boundCase{"a plain type", func(*testing.T, *Registry, *Type) Value {
			return integer
		}}, [4]bool{true, false, false, false}},
		{boundCase{"a parameter with no bound", func(_ *testing.T, r *Registry, _ *Type) Value {
			return NewTypeLiteral(typeParam(r, "U"))
		}}, [4]bool{true, true, true, true}},
		{boundCase{"a parameter whose bound holds it in a list", func(t *testing.T, r *Registry, p *Type) Value {
			return boundedParam(t, r, "U", listOf(NewTypeLiteral(p)))
		}}, [4]bool{false, false, true, true}},
		// A newtype is asked by its tag alone, so one among a union's
		// alternatives asks nothing back.
		{boundCase{"a union with a newtype of it", func(_ *testing.T, r *Registry, p *Type) Value {
			return NewDisjunct([]Value{NewTypeLiteral(r.Types.MintRefinePrefab(p)), integer})
		}}, [4]bool{true, false, false, false}},
		// A named type given twice is read once.
		{boundCase{"a named union, twice", func(t *testing.T, r *Registry, _ *Type) Value {
			n := namedType(t, r, "Plain", NewDisjunct([]Value{integer, NewTypeLiteral(TString)}))
			return NewDisjunct([]Value{n, n})
		}}, [4]bool{true, true, false, false}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestRegistry(t)
			param := typeParam(r, "T")
			bound := tc.bound(t, r, param)
			if err := AttachGenBound(r, param, GenParam{Name: "T", HasBound: true, Bound: bound}); err != nil {
				t.Fatalf("AttachGenBound(%s): %v", bound.String(), err)
			}
			if IsUnconstrainedTypeParam(param) {
				t.Fatal("the bound did not land on the placeholder")
			}
			asked := []Value{
				NewInteger(1), NewString("s"),
				NewList(nil), NewList([]Value{NewList(nil)}),
			}
			for i := range asked {
				if got := asked[i].Is(param); got != tc.admits[i] {
					t.Errorf("%s admitted by %s: %v, want %v", asked[i].String(), bound.String(), got, tc.admits[i])
				}
			}
		})
	}
}
