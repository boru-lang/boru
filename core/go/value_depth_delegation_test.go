package core

import (
	"errors"
	"strings"
	"testing"
)

// A Behavior from outside the kernel is a leaf to the walks: they call it,
// and cannot see what it does. A wrapper that layers a capability over a
// type — as `behave` does — leaves the value's text and its equality to the
// Behavior beneath it, and called, it renders or compares that value with a
// count of its own: a value that holds itself through the wrapper was walked
// with nothing counting until the Go stack ended, and a value nested past
// the bound came back as the marker, which a strict word took for its text.
// These hold the walks to the three ways such a Behavior can say what it
// does: its method is another Behavior's (FormatDelegating,
// EqualDelegating), its Format runs code that can be refused
// (StrictFormatter), and an eq or deq body was refused at the bound.

// depthWrapper is a host's wrapper over a type, as `behave` installs one:
// its Format and Equal are prev's — the default's where it wraps nothing —
// unless it has text of its own to render.
type depthWrapper struct {
	prev TypeBehavior
	text string
}

func (d depthWrapper) base() TypeBehavior {
	if d.prev != nil {
		return d.prev
	}
	return DefaultBehavior
}

func (d depthWrapper) Match(v Value, t *Type) bool { return d.base().Match(v, t) }

func (d depthWrapper) Format(v Value) string {
	if to := d.DelegatesFormatTo(); to != nil {
		return to.Format(v)
	}
	return d.text
}

func (d depthWrapper) Equal(a, b Value) bool { return d.DelegatesEqualTo().Equal(a, b) }

func (d depthWrapper) DelegatesFormatTo() TypeBehavior {
	if d.text != "" {
		return nil
	}
	return d.base()
}

func (d depthWrapper) DelegatesEqualTo() TypeBehavior { return d.base() }

// depthWrappedType mints a refinement of base and wraps prev — the
// refinement's own Behavior where prev is nil, which is what `behave` wraps.
func depthWrappedType(t *testing.T, name string, base *Type, prev TypeBehavior) *Type {
	t.Helper()
	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	ty := r.Types.MintType(name, base)
	if ty == nil {
		t.Fatalf("MintType %s", name)
	}
	if prev == nil {
		prev = ty.Behavior()
	}
	ty.SetBehavior(depthWrapper{prev: prev})
	return ty
}

// depthWrappedCycle is a flex list of the wrapped type that holds a class
// instance whose field holds the list: the shape of the program that ended
// the process through `behave` (`def T (refine FlexList)`, `behave size/q
// …`, a T that holds an instance that holds it).
func depthWrappedCycle(ty *Type) Value {
	lv := MintRetagged(addrOf(NewFlexList(nil)), ty)
	fd, _ := AsFlexList(lv)
	fields := NewOrderedMap()
	fields.Set("q", lv)
	ct := &ClassTypeInfo{Name: "Ideal/DepthQ", Fields: NewOrderedMap()}
	fd.Elems = append(fd.Elems, NewClassInstance(TClass, ClassInstanceInfo{TypeRef: ct, Fields: fields}))
	return lv
}

func TestDelegatingWrapperIsWalkedOnTheCount(t *testing.T) {
	ty := depthWrappedType(t, "DepthWrappedFlex", TFlexList, nil)
	a, b := depthWrappedCycle(ty), depthWrappedCycle(ty)

	for _, r := range depthRenderers {
		if got := r.lenient(a); got != valueTooDeepText {
			t.Errorf("%s of a wrapped value that holds itself = %.60q, want the marker", r.name, got)
		}
		if _, err := r.strict(a); !IsValueTooDeep(err) {
			t.Errorf("%sStrict of a wrapped value that holds itself: err = %v, want the refusal", r.name, err)
		}
	}
	if DeepEqual(a, b) || ValuesEqual(a, b) {
		t.Error("two wrapped values that hold themselves are equal")
	}
	if _, err := DeepEqualStrict(a, b); !IsValueTooDeep(err) {
		t.Errorf("DeepEqualStrict: err = %v, want the refusal", err)
	}
	if _, err := ValuesEqualStrict(a, b); !IsValueTooDeep(err) {
		t.Errorf("ValuesEqualStrict: err = %v, want the refusal", err)
	}
}

// The wrapper here wraps the list renderer, so that the value is rendered
// as a list is and the count is the list's own. (Over the default, as
// `behave` wraps a refinement, a list prints as a Go dump of its payload,
// and the dump's struct and slice are two more levels: NUR546.)
func TestDelegatingWrapperOverADeepValue(t *testing.T) {
	ty := depthWrappedType(t, "DepthWrappedList", TList, listFormatBehavior{})
	wrap := func(levels int, leaf int64) Value {
		inner := depthNest(levels-1, NewInteger(leaf), func(v Value) Value { return NewList([]Value{v}) })
		return MintRetagged(addrOf(NewList([]Value{inner})), ty)
	}

	// At the bound the wrapped value is rendered whole, on one count.
	at := wrap(MaxValueDepth, 1)
	s, err := CanonValueStrict(at)
	if err != nil || !strings.Contains(s, "1"+strings.Repeat("]", MaxValueDepth)) {
		t.Errorf("CanonValueStrict at the bound: err = %v, text %.40q…", err, s)
	}

	// One past it, every strict renderer is refused: no marker comes back
	// as the value's text, so two values that differ past the bound do not
	// read as one.
	one, two := wrap(MaxValueDepth+1, 1), wrap(MaxValueDepth+1, 2)
	for _, r := range depthRenderers {
		if _, err := r.strict(one); !IsValueTooDeep(err) {
			t.Errorf("%sStrict one past the bound: err = %v, want the refusal", r.name, err)
		}
		if got := r.lenient(two); got != valueTooDeepText {
			t.Errorf("%s one past the bound = %.60q, want the marker", r.name, got)
		}
	}
	if _, err := DeepEqualStrict(one, two); !IsValueTooDeep(err) {
		t.Errorf("DeepEqualStrict one past the bound: err = %v, want the refusal", err)
	}
}

// depthStrictLeaf is a host's Behavior whose Format runs code that can be
// refused: FormatStrict, not Format, is what a walk calls.
type depthStrictLeaf struct{ refuse bool }

func (depthStrictLeaf) Match(Value, *Type) bool { return true }
func (depthStrictLeaf) Format(Value) string     { return "<format>" }
func (depthStrictLeaf) Equal(_, _ Value) bool   { return false }
func (l depthStrictLeaf) FormatStrict(Value) (string, error) {
	if l.refuse {
		return "", ValueTooDeep("")
	}
	return "<strict>", nil
}

func TestStrictFormatterRefusalIsTheWalks(t *testing.T) {
	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	for _, refuse := range []bool{false, true} {
		ty := r.Types.MintType("DepthStrictLeaf", TIdeal)
		ty.SetBehavior(depthStrictLeaf{refuse: refuse})
		list := NewList([]Value{NewValueRaw(ty, ExtensionPayload{Body: 1})})

		s, err := StringStrict(list)
		switch {
		case refuse && !IsValueTooDeep(err):
			t.Errorf("StringStrict over a refused leaf: %q, %v; want the refusal", s, err)
		case !refuse && (err != nil || s != "[<strict>]"):
			t.Errorf("StringStrict over a leaf = %q, %v; want [<strict>]: FormatStrict's text", s, err)
		}
		if got := list.String(); refuse && got != valueTooDeepText {
			t.Errorf("String over a refused leaf = %q, want the marker", got)
		}
	}
}

// depthEqualer is a host's Behavior with deq and eq bodies that answer
// true, decline (any error but the refusal), or are refused at the bound.
type depthEqualer struct{ err error }

func (depthEqualer) Match(Value, *Type) bool { return true }
func (depthEqualer) Format(Value) string     { return "<eq>" }
func (depthEqualer) Equal(_, _ Value) bool   { return false }
func (e depthEqualer) DeepEqualValues(_, _ Value) (bool, error) {
	return e.err == nil, e.err
}
func (e depthEqualer) ExactEqualValues(_, _ Value) (bool, error) {
	return e.err == nil, e.err
}

func TestEqualityBodyRefusalIsTheWalks(t *testing.T) {
	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	cases := []struct {
		name   string
		err    error
		equal  bool
		refuse bool
	}{
		{"a body that answers", nil, true, false},
		{"a body that declines", errors.New("no answer for this pair"), false, false},
		{"a body refused at the bound", ValueTooDeep("deq"), false, true},
	}
	for _, c := range cases {
		ty := r.Types.MintType("DepthEqualer", TIdeal)
		ty.SetBehavior(depthEqualer{err: c.err})
		a := NewValueRaw(ty, ExtensionPayload{Body: 1})
		b := NewValueRaw(ty, ExtensionPayload{Body: 2})

		for _, eq := range []struct {
			name    string
			lenient func(Value, Value) bool
			strict  func(Value, Value) (bool, error)
		}{
			{"DeepEqual", DeepEqual, DeepEqualStrict},
			{"ExactEqual", ExactEqual, ExactEqualStrict},
		} {
			if got := eq.lenient(a, b); got != c.equal {
				t.Errorf("%s, %s = %v, want %v", c.name, eq.name, got, c.equal)
			}
			got, err := eq.strict(a, b)
			if c.refuse {
				if !IsValueTooDeep(err) {
					t.Errorf("%s, %sStrict: %v, %v; want the refusal", c.name, eq.name, got, err)
				}
				continue
			}
			if err != nil || got != c.equal {
				t.Errorf("%s, %sStrict = %v, %v; want %v", c.name, eq.name, got, err, c.equal)
			}
		}
	}
}

// A render started inside another walk counts on from the depth that walk
// has reached: the two together are held to one bound.
func TestRenderWithinContinuesTheCount(t *testing.T) {
	pair := NewList([]Value{NewList([]Value{NewInteger(1)})})

	near := depthWalk{depth: MaxValueDepth - 1}
	r := renderWithin(&near)
	if r.strBody(pair); !r.over {
		t.Error("a render from one level short of the bound took two levels more")
	}

	fresh := depthWalk{}
	r = renderWithin(&fresh)
	if s := r.strBody(pair); r.over || s != "[[1]]" {
		t.Errorf("a render from the top = %q, over %v; want [[1]]", s, r.over)
	}

	// The conversion's textual fallback and a function's key keep to it.
	w := depthWalk{depth: MaxValueDepth}
	if got := toNativeText(&w, pair); got != nil || !w.over {
		t.Errorf("toNativeText at the bound = %v, over %v; want nil and the walk stopped", got, w.over)
	}
	fd := FnDefInfo{Name: "f", Signatures: []Signature{{Impl: Boru([]Value{pair})}}}
	if _, ok := canonFnDefKey(fd, MaxValueDepth); ok {
		t.Error("a function's key at the bound was given")
	}
	if key, ok := canonFnDefKey(fd, 0); !ok || !strings.Contains(key, "[[1]]") {
		t.Errorf("a function's key from the top = %q, %v", key, ok)
	}
}

// depthScalarWrapper is a host's Behavior under Scalar that leaves its Equal
// to the kernel's default, and says so.
type depthScalarWrapper struct{}

func (depthScalarWrapper) Match(v Value, t *Type) bool    { return DefaultBehavior.Match(v, t) }
func (depthScalarWrapper) Format(v Value) string          { return DefaultBehavior.Format(v) }
func (depthScalarWrapper) Equal(a, b Value) bool          { return DefaultBehavior.Equal(a, b) }
func (depthScalarWrapper) DelegatesEqualTo() TypeBehavior { return DefaultBehavior }

// `eq` and `deq` compare two scalars of one type by the type's Behavior —
// on the walk's count, as ValuesEqual does: a payload that holds itself is
// refused by all three, never answered false by two of them.
func TestScalarEqualityIsWalkedOnTheCount(t *testing.T) {
	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	ty := r.Types.MintType("DepthScalar", TScalar)
	ty.SetBehavior(depthScalarWrapper{})
	self := map[string]any{}
	self["self"] = self
	cycle := NewValueRaw(ty, ExtensionPayload{Body: self})
	ends := NewValueRaw(ty, ExtensionPayload{Body: map[string]any{"k": NewInteger(1)}})

	equalities := []struct {
		name    string
		lenient func(Value, Value) bool
		strict  func(Value, Value) (bool, error)
	}{
		{"ExactEqual", ExactEqual, ExactEqualStrict},
		{"DeepEqual", DeepEqual, DeepEqualStrict},
		{"ValuesEqual", ValuesEqual, ValuesEqualStrict},
	}
	want, err := ValuesEqualStrict(ends, ends)
	if err != nil {
		t.Fatalf("ValuesEqualStrict of a payload that ends: %v", err)
	}
	for _, eq := range equalities {
		if got, err := eq.strict(cycle, cycle); !IsValueTooDeep(err) {
			t.Errorf("%sStrict of a payload that holds itself = %v, %v; want the refusal", eq.name, got, err)
		}
		if eq.lenient(cycle, cycle) {
			t.Errorf("%s of a payload that holds itself is true", eq.name)
		}
		if got, err := eq.strict(ends, ends); err != nil || got != want {
			t.Errorf("%sStrict of a payload that ends = %v, %v; want %v, as ValuesEqual has it", eq.name, got, err, want)
		}
	}
}
