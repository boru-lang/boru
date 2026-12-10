package content

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// A user Micron kind's field typed Map, List or Any holds any value — the
// Micron itself among them, through a flex map — and a Patrun's rules hold
// any value too. Their Behaviors render and order what the value holds as
// steps of the walk that reached it (core.WalkFormatter,
// core.WalkComparer); called from outside any walk, they start one at the
// value. Before, each call started a count of its own, and a value that held
// itself through the Behavior was walked until the Go stack ended (NUR535).

// depthKind mints a user Micron kind with one Map field, foo, wired as
// InstallType's Micron branch wires one.
func depthKind(r *Registry, name string) (*Type, micronBehavior) {
	fields := NewOrderedMap()
	fields.Set("foo", NewTypeLiteral(TMap))
	kind := r.Types.MintType(name, TMicron)
	info := MicronTypeInfo{Name: name, Type: kind, Fields: fields}
	mb := micronBehavior{kind: kind, info: &info}
	kind.SetBehavior(mb)
	return kind, mb
}

// depthMicron is a value of kind whose field holds v.
func depthMicron(kind *Type, v Value) Value {
	om := NewOrderedMap()
	om.Set("foo", v)
	return core.NewValueRaw(kind, MicronPayload{Fields: om})
}

// depthSelfMicron is `def b (make K {foo:m})  m set 'b' b`: a value of kind
// whose field holds a flex map that holds it.
func depthSelfMicron(kind *Type) Value {
	m := NewOrderedMap()
	b := depthMicron(kind, NewFlexMap(m))
	m.Set("b", b)
	return b
}

// depthNestList is the integer 1 inside levels lists.
func depthNestList(levels int) Value {
	v := NewInteger(1)
	for i := 0; i < levels; i++ {
		v = NewList([]Value{v})
	}
	return v
}

func depthPlainMap(n int64) Value {
	om := NewOrderedMap()
	om.Set("a", NewInteger(n))
	return NewMap(om)
}

// A field is a level below its Micron: a list in it whose integer ends at
// the bound renders, and one a level deeper is refused. Format called alone
// renders as the walk does, and gives the marker for a Micron that holds
// itself, which every renderer refuses.
func TestMicronRendersOnTheWalksCount(t *testing.T) {
	r := newTestRegistry(t)
	kind, mb := depthKind(r, "Depthron")

	plain := depthMicron(kind, depthPlainMap(1))
	if got := mb.Format(plain); got != "{foo:{a:1}}" || got != plain.String() {
		t.Fatalf("Format = %q, String = %q; want {foo:{a:1}} from both", got, plain.String())
	}
	if _, err := core.StringStrict(depthMicron(kind, depthNestList(core.MaxValueDepth-1))); err != nil {
		t.Fatalf("a field whose list ends at the bound: %v", err)
	}
	if _, err := core.StringStrict(depthMicron(kind, depthNestList(core.MaxValueDepth))); !IsValueTooDeep(err) {
		t.Fatalf("a field whose list goes a level past the bound: %v, want the refusal", err)
	}

	self := depthSelfMicron(kind)
	if got := mb.Format(self); got != core.ValueTooDeepText() {
		t.Errorf("Format of a Micron that holds itself = %.40q, want the marker", got)
	}
	if got := self.String(); got != core.ValueTooDeepText() {
		t.Errorf("String of it = %.40q, want the marker", got)
	}
	for _, c := range []struct {
		name   string
		render func(Value) (string, error)
	}{
		{"StringStrict", core.StringStrict},
		{"CanonValueStrict", core.CanonValueStrict},
	} {
		if _, err := c.render(self); !IsValueTooDeep(err) {
			t.Errorf("%s of a Micron that holds itself: %v, want the refusal", c.name, err)
		}
	}

	// An anonymous kind's type body renders its field schema on the walk.
	anon := core.NewValueRaw(TMicron, MicronTypeInfo{Fields: depthPlainMap(2).Data().(core.MapPayload).M})
	var w ValueWalk
	if got := mb.FormatWalk(&w, anon); got != "Micron {a:2}" || w.Over() {
		t.Errorf("an anonymous kind's body = %q (over %v), want Micron {a:2}", got, w.Over())
	}
}

// A user kind orders by its text, read on the walk's count: Compare called
// alone orders two Microns, and refuses a pair whose text has no end, as
// the kernel's order does.
func TestMicronOrdersOnTheWalksCount(t *testing.T) {
	r := newTestRegistry(t)
	kind, mb := depthKind(r, "Ordron")
	a, b := depthMicron(kind, depthPlainMap(1)), depthMicron(kind, depthPlainMap(2))
	if n, err := mb.Compare(a, b); err != nil || n != -1 {
		t.Fatalf("Compare = %d, %v; want -1", n, err)
	}
	if n, err := CompareValues(b, a); err != nil || n != 1 {
		t.Fatalf("CompareValues = %d, %v; want 1", n, err)
	}

	sa, sb := depthSelfMicron(kind), depthSelfMicron(kind)
	before := core.ValueDepthRefusals()
	if _, err := mb.Compare(sa, sb); !IsValueTooDeep(err) {
		t.Fatalf("Compare of a pair that holds itself: %v, want the refusal", err)
	}
	if n := core.ValueDepthRefusals() - before; n != 1 {
		t.Fatalf("the refusal is counted once, counted %d", n)
	}
	if _, err := CompareValues(sa, sb); !IsValueTooDeep(err) {
		t.Fatalf("CompareValues of a pair that holds itself: %v, want the refusal", err)
	}
}

// Each leaf kind orders by its own comparison, as a step of the walk it is
// handed: the lesser value first, and a walk the order leaves with room is
// not over.
func TestMicronCompareWalkOrdersEachLeafKind(t *testing.T) {
	for _, c := range []struct {
		kind *Type
		make func(Value) ([]Value, error)
		a, b string
	}{
		{TSemveron, makeSemveron, "1.2.3", "1.10.0"},
		{TCidron, makeCidron, "10.0.0.0/8", "10.0.0.0/16"},
		{TColoron, makeColoron, "#112233", "#112234"},
		{TQion, makeQion, "USD 1.00", "USD 2.00"},
	} {
		a, b := mkLeaf(t, c.kind, c.make, c.a), mkLeaf(t, c.kind, c.make, c.b)
		var w ValueWalk
		if n, err := (micronBehavior{kind: c.kind}).CompareWalk(&w, a, b); err != nil || n != -1 || w.Over() {
			t.Errorf("%s: %s against %s = %d, %v (over %v); want -1", c.kind.Name(), c.a, c.b, n, err, w.Over())
		}
		if n, err := (micronBehavior{kind: c.kind}).Compare(b, a); err != nil || n != 1 {
			t.Errorf("%s: %s against %s = %d, %v; want 1", c.kind.Name(), c.b, c.a, n, err)
		}
	}
}

// The family's equality is the kernel's, and a walk compares the fields on
// its own count: two Microns with equal fields are deq, and a pair that
// holds itself is refused — Equal called alone gives the careful false.
func TestMicronEqualityOnTheWalksCount(t *testing.T) {
	r := newTestRegistry(t)
	kind, mb := depthKind(r, "Equaron")
	if eq, err := core.DeepEqualStrict(depthMicron(kind, depthPlainMap(1)), depthMicron(kind, depthPlainMap(1))); err != nil || !eq {
		t.Fatalf("two Microns with equal fields = %v, %v; want deq", eq, err)
	}
	if mb.DelegatesEqualTo() != core.DefaultBehavior {
		t.Fatal("the family's equality is the kernel default's")
	}
	sa, sb := depthSelfMicron(kind), depthSelfMicron(kind)
	if _, err := core.DeepEqualStrict(sa, sb); !IsValueTooDeep(err) {
		t.Fatalf("a pair that holds itself: %v, want the refusal", err)
	}
	if mb.Equal(sa, sb) {
		t.Fatal("Equal of a pair that holds itself is the careful false")
	}
}

// depthRules is a Patrun's matcher, as the language layer's renders its
// rules: each value a level below the Patrun, on the walk it is handed.
type depthRules struct{ vals []Value }

func (d depthRules) FormatPatrun(w *ValueWalk) string {
	s := "Patrun("
	for _, v := range d.vals {
		if !w.Enter() {
			return ""
		}
		s += w.ValToString(v) + ";"
		w.Leave()
	}
	return s + ")"
}

func depthPatrun(vals ...Value) Value {
	return core.NewValueRaw(TPatrun, ExtensionPayload{Body: depthRules{vals: vals}})
}

// A Patrun renders through its matcher on the walk that reached it: Format
// called alone renders as the walk does, a Patrun that holds itself through
// a flex map is the marker — refused by every renderer — and a Patrun with
// no matcher is empty.
func TestPatrunRendersOnTheWalksCount(t *testing.T) {
	p := depthPatrun(NewInteger(1), NewString("x"))
	if got := (PatrunBehavior{}).Format(p); got != "Patrun(1;x;)" || got != p.String() {
		t.Fatalf("Format = %q, String = %q; want Patrun(1;x;) from both", got, p.String())
	}

	m := NewOrderedMap()
	self := depthPatrun(NewFlexMap(m))
	m.Set("p", self)
	if got := (PatrunBehavior{}).Format(self); got != core.ValueTooDeepText() {
		t.Errorf("Format of a Patrun that holds itself = %.40q, want the marker", got)
	}
	if _, err := core.StringStrict(self); !IsValueTooDeep(err) {
		t.Errorf("StringStrict of a Patrun that holds itself: %v, want the refusal", err)
	}
	if got := (PatrunBehavior{}).Format(core.NewValueRaw(TPatrun, ExtensionPayload{Body: 1})); got != "Patrun()" {
		t.Errorf("a Patrun with no matcher = %q, want Patrun()", got)
	}
}
