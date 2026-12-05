package core

// StoreKey spells a key that is not a scalar by its canon (NUR535). It
// spelled one by its Go data's %v, which prints a map as the pointer to its
// entries — two equal maps were two keys — and a list by its elements'
// print, so two lists that differ two levels past MaxValueDepth were one
// key, the marker's; and a type literal by its parent's name: Integer was
// keyed as "Number". A value nested past the bound has no canon, and its key
// is the refusal.

import "testing"

// mustStoreKey is v's key, which the test holds must be spelled.
func mustStoreKey(t *testing.T, v Value) string {
	t.Helper()
	k, err := StoreKey(v)
	if err != nil {
		t.Fatalf("StoreKey(%s): %v", TypeNodeOf(v), err)
	}
	return k
}

// A value that is not concrete is keyed by the type it stands for.
func TestStoreKeyTypes(t *testing.T) {
	for _, c := range []struct {
		name string
		v    Value
		want string
	}{
		{"the Integer literal", NewTypeLiteral(TInteger), "Integer"},
		{"the String literal", NewTypeLiteral(TString), "String"},
		{"a String carrier", NewCarrier(TString), "String"},
		{"an Atom carrier", NewCarrier(TAtom), "Atom"},
	} {
		if got := mustStoreKey(t, c.v); got != c.want {
			t.Errorf("StoreKey(%s) = %q, want %q", c.name, got, c.want)
		}
	}
	// A literal and its parent are two keys.
	if mustStoreKey(t, NewTypeLiteral(TInteger)) == mustStoreKey(t, NewTypeLiteral(TNumber)) {
		t.Error("the Integer and Number literals share a key")
	}
}

// Any other value is keyed by its canon: two equal values are one key, two
// that differ are two, wherever their payloads live.
func TestStoreKeyCanon(t *testing.T) {
	mk := func(n int64) Value {
		m := NewOrderedMap()
		m.Set("a", NewInteger(n))
		return NewMap(m)
	}
	if a, b := mustStoreKey(t, mk(1)), mustStoreKey(t, mk(1)); a != b {
		t.Errorf("two equal maps are two keys: %q and %q", a, b)
	}
	if mustStoreKey(t, mk(1)) == mustStoreKey(t, mk(2)) {
		t.Error("two maps that differ share a key")
	}
	list := NewList([]Value{NewString("a"), NewInteger(2)})
	want, err := CanonValueStrict(list)
	if err != nil {
		t.Fatal(err)
	}
	if got := mustStoreKey(t, list); got != want {
		t.Errorf("list key = %q, want its canon %q", got, want)
	}
	if mustStoreKey(t, list) == mustStoreKey(t, NewList([]Value{NewString("a"), NewInteger(3)})) {
		t.Error("two lists that differ share a key")
	}
}

func TestStoreKeyDepth(t *testing.T) {
	// At the bound a key is spelled, and two lists that differ at the bottom
	// are two keys.
	one, two := mustStoreKey(t, unionLeafList(MaxValueDepth, 1)), mustStoreKey(t, unionLeafList(MaxValueDepth, 2))
	if one == two {
		t.Error("two lists that differ at the bottom of the bound share a key")
	}
	if again := mustStoreKey(t, unionLeafList(MaxValueDepth, 1)); again != one {
		t.Error("two equal lists at the bound are two keys")
	}
	// Past it the key is refused, counted once.
	self, _ := unionFlexPair()
	for name, v := range map[string]Value{
		"a list nested past the bound":            unionLeafList(MaxValueDepth+1, 1),
		"a list nested two levels past the bound": unionLeafList(MaxValueDepth+2, 2),
		"a flex map that holds itself":            self,
	} {
		before := ValueDepthRefusals()
		if k, err := StoreKey(v); !IsValueTooDeep(err) || k != "" {
			t.Errorf("StoreKey(%s) = %q, %v; want the refusal", name, k, err)
		}
		if n := ValueDepthRefusals() - before; n != 1 {
			t.Errorf("StoreKey(%s): %d refusals counted, want 1", name, n)
		}
	}
}
