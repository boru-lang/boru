package core

import (
	"errors"
	"testing"
)

// A walk can stop at a limit that is not its own. A Behavior's code run for
// the value the walk is at — a canon body — can be refused by the nesting
// count: a body nested inside ten thousand others. The walk carries that
// refusal and is refused with it as it was raised, where it would give the
// refusal of a value nested past MaxValueDepth, which names the wrong
// limit; a display shows the carried refusal's marker (NUR551). These pin
// the carry through every family a render is reached from: the renderers,
// the order and the equality that fall to a render, the bridge's text, and
// the walks above the kernel (ValueWalk) and the Behaviors they serve.

// carriedLimit is a refusal of the nesting count's kind: evaluation_limit,
// in words that are not the depth bound's.
func carriedLimit(detail string) *BoruError {
	return &BoruError{Code: "evaluation_limit", Detail: detail}
}

// carriedLeaf is a host's Behavior whose FormatStrict is refused with err —
// or, with none, renders the value as "<leaf>".
type carriedLeaf struct{ err error }

func (carriedLeaf) Match(Value, *Type) bool { return true }
func (carriedLeaf) Format(Value) string     { return "<format>" }
func (carriedLeaf) Equal(_, _ Value) bool   { return false }
func (l carriedLeaf) FormatStrict(Value) (string, error) {
	if l.err != nil {
		return "", l.err
	}
	return "<leaf>", nil
}

// carriedLeafValue is a value whose Behavior is carriedLeaf{err}.
func carriedLeafValue(t *testing.T, r *Registry, name string, err error) Value {
	t.Helper()
	ty := r.Types.MintType(name, TIdeal)
	ty.SetBehavior(carriedLeaf{err: err})
	return NewValueRaw(ty, ExtensionPayload{Body: 1})
}

// wantCarried asserts err is ref itself: the refusal as it was raised.
func wantCarried(t *testing.T, what string, err error, ref *BoruError) {
	t.Helper()
	if be, ok := err.(*BoruError); !ok || be != ref {
		t.Errorf("%s: err = %v, want the carried refusal as it was raised", what, err)
	}
}

func TestRenderCarriesARefusalNotItsOwn(t *testing.T) {
	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	ref := carriedLimit("evaluations nested too deeply")
	leaf := carriedLeafValue(t, r, "CarriedLeaf", ref)
	list := NewList([]Value{NewInteger(1), leaf})
	marker := "<evaluations nested too deeply>"

	// Every strict renderer is refused with it.
	_, err = StringStrict(list)
	wantCarried(t, "StringStrict", err, ref)
	_, err = CanonValueStrict(list)
	wantCarried(t, "CanonValueStrict", err, ref)
	_, err = CanonStrict([]Value{NewInteger(1), list})
	wantCarried(t, "CanonStrict", err, ref)
	_, err = FormatForPrintStrict(list)
	wantCarried(t, "FormatForPrintStrict", err, ref)
	_, err = FormatValueJSONStrict(list)
	wantCarried(t, "FormatValueJSONStrict", err, ref)
	_, err = ValToStringStrict(list)
	wantCarried(t, "ValToStringStrict", err, ref)

	// A display shows the refusal's marker for the whole value, not the
	// marker of a value nested too deep: the value is shallow.
	if got := list.String(); got != marker {
		t.Errorf("String = %q, want %q", got, marker)
	}
	if got := CanonValue(list); got != marker {
		t.Errorf("CanonValue = %q, want %q", got, marker)
	}

	// The bridge falls to the leaf's text, and is refused with it.
	_, err = ToNativeStrict(leaf)
	wantCarried(t, "ToNativeStrict", err, ref)
	if got := ToNative(leaf); got != marker {
		t.Errorf("ToNative = %v, want the marker %q", got, marker)
	}

	// Two such values have no order but their canon: refused with it.
	other := NewValueRaw(leaf.Parent(), ExtensionPayload{Body: 2})
	_, err = CompareValues(leaf, other)
	wantCarried(t, "CompareValues", err, ref)

	// An equality of last resort compares two payloads by their print, and
	// a payload that holds the leaf has none.
	holder := r.Types.MintType("CarriedHolder", TIdeal)
	a := NewValueRaw(holder, ExtensionPayload{Body: leaf})
	b := NewValueRaw(holder, ExtensionPayload{Body: other})
	_, err = ValuesEqualStrict(a, b)
	wantCarried(t, "ValuesEqualStrict", err, ref)
	if ValuesEqual(a, b) {
		t.Error("ValuesEqual of two payloads with no print: true, want the careful false")
	}

	// A walk above the kernel stops with it, and says which.
	var vw ValueWalk
	if s := vw.Text(list); s != "" || !vw.Over() {
		t.Fatalf("ValueWalk.Text = %q, over %v; want \"\" and over", s, vw.Over())
	}
	wantCarried(t, "ValueWalk.Refused", vw.Refused("w"), ref)
	if got := vw.Marker(); got != marker {
		t.Errorf("ValueWalk.Marker = %q, want %q", got, marker)
	}
}

func TestRenderGivesItsOwnRefusalWhereNoneIsCarried(t *testing.T) {
	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	// A refusal at the bound that the leaf's own walk met is the walk's
	// own, and an error that is no boru error is no refusal to carry:
	// either way the walk is refused as a walk at the bound is.
	for _, c := range []struct {
		name string
		err  error
	}{
		{"the depth refusal", ValueTooDeep("canon")},
		{"a plain error", errors.New("plain")},
	} {
		leaf := carriedLeafValue(t, r, "OwnLeaf", c.err)
		list := NewList([]Value{leaf})
		_, err := StringStrict(list)
		if !IsValueTooDeep(err) || err == c.err {
			t.Errorf("%s: StringStrict err = %v, want the walk's own refusal", c.name, err)
		}
		if got := list.String(); got != valueTooDeepText {
			t.Errorf("%s: String = %q, want the depth marker", c.name, got)
		}
		var vw ValueWalk
		vw.Text(list)
		if err := vw.Refused("w"); !IsValueTooDeep(err) {
			t.Errorf("%s: ValueWalk.Refused = %v, want the depth refusal", c.name, err)
		}
		if got := vw.Marker(); got != valueTooDeepText {
			t.Errorf("%s: ValueWalk.Marker = %q, want the depth marker", c.name, got)
		}
	}
	// A walk that goes on has no refusal.
	var vw ValueWalk
	if vw.Text(NewInteger(3)) != "3" || vw.Refused("w") != nil {
		t.Error("a walk that did not stop has a refusal")
	}
}

func TestWalkKeepsTheFirstRefusalItCarries(t *testing.T) {
	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	first, second := carriedLimit("first"), carriedLimit("second")
	a := carriedLeafValue(t, r, "FirstLeaf", first)
	b := carriedLeafValue(t, r, "SecondLeaf", second)
	// Each value on a stack is rendered, the second after the first stopped
	// the walk: the walk is refused with the first.
	_, err = CanonStrict([]Value{a, b})
	wantCarried(t, "CanonStrict over two refused leaves", err, first)

	// So where a walk it handed a value to stopped on another.
	w := depthWalk{carried: first}
	w.stopAs(&depthWalk{over: true, carried: second})
	if !w.over || w.carried != first {
		t.Errorf("stopAs over a carried refusal: over %v, carried %v; want the first", w.over, w.carried)
	}
	var fresh depthWalk
	fresh.stopAs(&depthWalk{over: true, carried: second})
	if !fresh.over || fresh.carried != second {
		t.Errorf("stopAs: over %v, carried %v; want the other walk's", fresh.over, fresh.carried)
	}
	if err := fresh.refused("w"); err != error(second) {
		t.Errorf("refused = %v, want the carried refusal", err)
	}
}

// carryingFormatter renders a value it holds on the walk it is handed
// (WalkFormatter), as a Micron kind renders its fields.
type carryingFormatter struct{ held Value }

func (carryingFormatter) Match(Value, *Type) bool { return true }
func (carryingFormatter) Format(Value) string     { return "<held>" }
func (carryingFormatter) Equal(_, _ Value) bool   { return false }
func (f carryingFormatter) FormatWalk(vw *ValueWalk, _ Value) string {
	return "held(" + vw.Text(f.held) + ")"
}

// carryingComparer orders two values by the text of a value it holds, read
// on the walk it is handed (WalkComparer).
type carryingComparer struct{ held Value }

func (carryingComparer) Match(Value, *Type) bool         { return true }
func (carryingComparer) Format(Value) string             { return "<cmp>" }
func (carryingComparer) Equal(_, _ Value) bool           { return false }
func (carryingComparer) Compare(_, _ Value) (int, error) { return 0, nil }
func (c carryingComparer) CompareWalk(vw *ValueWalk, _, _ Value) (int, error) {
	vw.Text(c.held)
	return 0, nil
}

func TestBehaviorOnTheWalkCarriesTheRefusal(t *testing.T) {
	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	ref := carriedLimit("evaluations nested too deeply")
	leaf := carriedLeafValue(t, r, "HeldLeaf", ref)

	// A Behavior that renders what the value holds on the walk's count
	// hands back where the walk stopped, and the walk is refused with it.
	fmtTy := r.Types.MintType("CarryingFormatter", TIdeal)
	fmtTy.SetBehavior(carryingFormatter{held: leaf})
	_, err = StringStrict(NewList([]Value{NewValueRaw(fmtTy, ExtensionPayload{Body: 1})}))
	wantCarried(t, "StringStrict through a WalkFormatter", err, ref)

	// So does one that orders by what the pair holds.
	cmpTy := r.Types.MintType("CarryingComparer", TIdeal)
	cmpTy.SetBehavior(carryingComparer{held: leaf})
	_, err = CompareValues(NewValueRaw(cmpTy, ExtensionPayload{Body: 1}), NewValueRaw(cmpTy, ExtensionPayload{Body: 2}))
	wantCarried(t, "CompareValues through a WalkComparer", err, ref)
}
