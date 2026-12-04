package core

import (
	"errors"
	"strings"
	"testing"
)

// A Behavior from outside the kernel whose text or order reads values the
// value holds says so (WalkFormatter, WalkComparer), and a walk that reaches
// such a value hands the Behavior a ValueWalk at the depth it has reached:
// what the Behavior reads is read as steps of that walk, held to its bound.
// A Micron kind's fields and a Patrun's rule values are read this way.
// Called as Format or Compare, the Behavior read them on a count of its own,
// and a value that held itself through it — a field holding a flex map that
// holds the Micron — was walked until the Go stack ended.

// depthHeld is the payload of a value of depthHolder's type: the one value
// it holds.
type depthHeld struct{ v Value }

// depthHolder renders a value as H(…), the text of the value it holds a
// level below it, and orders two values by that text.
type depthHolder struct{}

func (depthHolder) Match(Value, *Type) bool { return true }
func (depthHolder) Equal(_, _ Value) bool   { return false }

func (h depthHolder) Format(v Value) string {
	var w ValueWalk
	return h.FormatWalk(&w, v)
}

func (depthHolder) FormatWalk(w *ValueWalk, v Value) string {
	ep, _ := v.Data().(ExtensionPayload)
	held, _ := ep.Body.(*depthHeld)
	if held == nil {
		return "H()"
	}
	if !w.Enter() {
		return ""
	}
	s := w.Text(held.v)
	w.Leave()
	return "H(" + s + ")"
}

func (h depthHolder) Compare(a, b Value) (int, error) {
	var w ValueWalk
	return h.CompareWalk(&w, a, b)
}

// CompareWalk answers whether or not its reading stopped the walk: where it
// did, the kernel gives the walk's refusal in its place.
func (h depthHolder) CompareWalk(w *ValueWalk, a, b Value) (int, error) {
	return strings.Compare(h.FormatWalk(w, a), h.FormatWalk(w, b)), nil
}

func depthHolderType(name string) *Type { return x5UserType(name, TScalar, depthHolder{}) }

// depthHolding is a value of ty that holds v.
func depthHolding(ty *Type, v Value) Value {
	return NewValueRaw(ty, ExtensionPayload{Body: &depthHeld{v: v}})
}

// depthSelfHolding is a value of ty that holds a flex list that holds it.
func depthSelfHolding(ty *Type) Value {
	l := NewFlexList(nil)
	h := depthHolding(ty, l)
	fd, _ := AsFlexList(l)
	fd.Elems = append(fd.Elems, h)
	return h
}

// The held value is a level below its holder. A list whose integer ends at
// the bound renders through the Behavior as it renders alone; one level more
// is refused by the walk that reached the holder, and counted once. The
// ValueWalk is handed over at the depth that walk has reached: a holder
// inside a list is a level down, and so is everything it holds. A holder
// that holds itself is refused where the bound is met, by every renderer.
func TestWalkFormatterRendersOnTheWalksCount(t *testing.T) {
	ty := depthHolderType("DepthHolder")

	held := depthList(MaxValueDepth - 1)
	if s, err := StringStrict(depthHolding(ty, held)); err != nil || s != "H("+held.String()+")" {
		t.Fatalf("a holder whose value ends at the bound: %d bytes, %v", len(s), err)
	}
	past := depthHolding(ty, depthList(MaxValueDepth))
	before := ValueDepthRefusals()
	if _, err := StringStrict(past); !IsValueTooDeep(err) {
		t.Fatalf("a holder whose value goes a level past the bound: %v, want the refusal", err)
	}
	if n := ValueDepthRefusals() - before; n != 1 {
		t.Fatalf("the refusal is counted once, counted %d", n)
	}
	if got := past.String(); got != valueTooDeepText {
		t.Fatalf("String of it = %.40q, want the marker", got)
	}

	inList := func(levels int) error {
		_, err := StringStrict(NewList([]Value{depthHolding(ty, depthList(levels))}))
		return err
	}
	if err := inList(MaxValueDepth - 2); err != nil {
		t.Fatalf("a holder a level down whose value ends at the bound: %v", err)
	}
	if err := inList(MaxValueDepth - 1); !IsValueTooDeep(err) {
		t.Fatalf("a holder a level down whose value goes past the bound: %v, want the refusal", err)
	}

	self := depthSelfHolding(ty)
	for _, r := range []struct {
		name   string
		render func(Value) (string, error)
	}{
		{"StringStrict", StringStrict},
		{"CanonValueStrict", CanonValueStrict},
		{"ValToStringStrict", ValToStringStrict},
	} {
		if _, err := r.render(self); !IsValueTooDeep(err) {
			t.Errorf("%s of a holder that holds itself: %v, want the refusal", r.name, err)
		}
	}
	if got := self.String(); got != valueTooDeepText {
		t.Errorf("String of a holder that holds itself = %.40q, want the marker", got)
	}
}

// The order reads the held values as steps of the walk that compares the
// pair: two holders order by their text, and from inside a list they are a
// level down. A pair whose reading goes past the bound has no order — the
// refusal, counted once, whatever CompareWalk answered — and so has a pair
// that holds itself.
func TestWalkComparerOrdersOnTheWalksCount(t *testing.T) {
	ty := depthHolderType("DepthOrdered")
	a, b := depthHolding(ty, NewString("a")), depthHolding(ty, NewString("b"))
	if n, err := CompareValues(a, b); err != nil || n != -1 {
		t.Fatalf("H(a) against H(b) = %d, %v; want -1", n, err)
	}
	if n, err := CompareValues(b, a); err != nil || n != 1 {
		t.Fatalf("H(b) against H(a) = %d, %v; want 1", n, err)
	}

	inLists := func(levels int) (int, error) {
		return CompareValues(
			NewList([]Value{depthHolding(ty, depthList(levels))}),
			NewList([]Value{depthHolding(ty, depthList(levels))}))
	}
	if n, err := inLists(MaxValueDepth - 2); err != nil || n != 0 {
		t.Fatalf("two holders a level down whose values end at the bound = %d, %v; want 0", n, err)
	}
	before := ValueDepthRefusals()
	if _, err := inLists(MaxValueDepth - 1); !IsValueTooDeep(err) {
		t.Fatalf("two holders a level down whose values go past the bound: %v, want the refusal", err)
	}
	if n := ValueDepthRefusals() - before; n != 1 {
		t.Fatalf("the refusal is counted once, counted %d", n)
	}

	if _, err := CompareValues(depthSelfHolding(ty), depthSelfHolding(ty)); !IsValueTooDeep(err) {
		t.Fatalf("two holders that hold themselves: %v, want the refusal", err)
	}
}

// A value of a type and one of a type below it are equal where the type's
// order puts them level — and that order is read on the equality's count: a
// pair that holds itself is refused, neither equal nor unequal.
func TestWalkComparerInSemanticEquality(t *testing.T) {
	base := depthHolderType("DepthBase")
	sub := x5UserType("DepthSub", base, nil)
	x := depthHolding(base, NewString("x"))
	if eq, err := DeepEqualStrict(x, depthHolding(sub, NewString("x"))); err != nil || !eq {
		t.Fatalf("H(x) of the base against H(x) of the type below it = %v, %v; want equal", eq, err)
	}
	if eq, err := DeepEqualStrict(x, depthHolding(sub, NewString("y"))); err != nil || eq {
		t.Fatalf("H(x) against H(y) = %v, %v; want unequal", eq, err)
	}
	sa, sb := depthSelfHolding(base), depthSelfHolding(sub)
	if _, err := DeepEqualStrict(sa, sb); !IsValueTooDeep(err) {
		t.Fatalf("a pair that holds itself: %v, want the refusal", err)
	}
	if DeepEqual(sa, sb) {
		t.Fatal("DeepEqual of a pair that holds itself is the careful false")
	}
}

// A kernel wrapper's order is the Behavior's it wraps, on the walk it is
// handed: a wrapped WalkComparer reads on that walk — one already at the
// bound is stopped by the reading — a wrapped Comparer orders as it is, and
// a wrapper over the default has no order.
func TestBehaviorWrapperCompareWalk(t *testing.T) {
	ty := depthHolderType("DepthWrapped")
	a, b := depthHolding(ty, NewString("a")), depthHolding(ty, NewString("b"))

	over := behaviorWrapper{prev: depthHolder{}}
	var w ValueWalk
	if n, err := over.CompareWalk(&w, a, b); err != nil || n != -1 || w.Over() {
		t.Fatalf("over a WalkComparer = %d, %v (over %v); want -1", n, err, w.Over())
	}
	var deep ValueWalk
	for i := 0; i < MaxValueDepth; i++ {
		deep.Enter()
	}
	if over.CompareWalk(&deep, a, b); !deep.Over() {
		t.Fatal("the wrapped order must read on the walk it is handed: one at the bound is stopped")
	}

	if n, err := (behaviorWrapper{prev: x5ZeroComparer{}}).CompareWalk(&w, a, b); err != nil || n != 0 {
		t.Fatalf("over a Comparer = %d, %v; want its 0", n, err)
	}
	if _, err := (behaviorWrapper{}).CompareWalk(&w, a, b); !errors.Is(err, ErrNoComparer) {
		t.Fatalf("over the default: %v, want ErrNoComparer", err)
	}
}
