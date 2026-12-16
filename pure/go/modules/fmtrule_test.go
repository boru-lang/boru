package modules

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// TestFmtKindHandler drives every classification arm of Fmt.kind: an
// untagged Map, a Map tagged with a String $kind, a Map tagged with an Atom
// $kind, a Map whose $kind is non-scalar (falls back to "map"), a List, and
// a scalar leaf.
func TestFmtKindHandler(t *testing.T) {
	kind := func(v core.Value) string {
		t.Helper()
		out, err := fmtKindHandler([]core.Value{v}, nil, nil, nil)
		if err != nil {
			t.Fatalf("Fmt.kind: %v", err)
		}
		a, aerr := out[0].AsConcreteAtom()
		if aerr != nil {
			t.Fatalf("Fmt.kind: result not an atom: %v", aerr)
		}
		return a
	}

	untagged := core.NewOrderedMap()
	untagged.Set("a", core.NewInteger(1))
	if got := kind(core.NewMap(untagged)); got != "map" {
		t.Errorf("untagged map = %q, want map", got)
	}

	strTag := core.NewOrderedMap()
	strTag.Set("$kind", core.NewString("entry"))
	if got := kind(core.NewMap(strTag)); got != "entry" {
		t.Errorf("string-tagged map = %q, want entry", got)
	}

	atomTag := core.NewOrderedMap()
	atomTag.Set("$kind", core.NewAtom("header"))
	if got := kind(core.NewMap(atomTag)); got != "header" {
		t.Errorf("atom-tagged map = %q, want header", got)
	}

	// A non-scalar $kind value is not a usable tag — fall back to "map".
	badTag := core.NewOrderedMap()
	badTag.Set("$kind", core.NewList([]core.Value{core.NewInteger(1)}))
	if got := kind(core.NewMap(badTag)); got != "map" {
		t.Errorf("non-scalar-tagged map = %q, want map", got)
	}

	if got := kind(core.NewList([]core.Value{core.NewInteger(1)})); got != "list" {
		t.Errorf("list = %q, want list", got)
	}
	if got := kind(core.NewInteger(5)); got != "scalar" {
		t.Errorf("scalar = %q, want scalar", got)
	}
}

// TestFmtChildrenHandler drives every arm of Fmt.children: a Map (one entry
// node per key, skipping the reserved $kind tag), a List (its elements), and
// a scalar (no children).
func TestFmtChildrenHandler(t *testing.T) {
	children := func(v core.Value) core.ReadList {
		t.Helper()
		out, err := fmtChildrenHandler([]core.Value{v}, nil, nil, nil)
		if err != nil {
			t.Fatalf("Fmt.children: %v", err)
		}
		lst, lerr := core.AsList(out[0])
		if lerr != nil {
			t.Fatalf("Fmt.children: result not a list: %v", lerr)
		}
		return lst
	}

	// A tagged Map: the $kind tag is skipped; each other key becomes an
	// entry node {$kind:'entry' key:<k> value:<v>}.
	m := core.NewOrderedMap()
	m.Set("$kind", core.NewAtom("record"))
	m.Set("a", core.NewInteger(1))
	m.Set("b", core.NewInteger(2))
	kids := children(core.NewMap(m))
	if kids.Len() != 2 {
		t.Fatalf("map children = %d, want 2 (the $kind tag skipped)", kids.Len())
	}
	entry, eerr := core.AsMap(kids.Get(0))
	if eerr != nil {
		t.Fatalf("entry not a map: %v", eerr)
	}
	if k, _ := entry.Get("$kind"); func() bool { a, _ := k.AsConcreteAtom(); return a != "entry" }() {
		t.Errorf("entry $kind not 'entry'")
	}
	if kv, _ := entry.Get("key"); func() bool { s, _ := kv.AsConcreteString(); return s != "a" }() {
		t.Errorf("first entry key not 'a'")
	}
	if vv, _ := entry.Get("value"); func() bool { n, _ := vv.AsConcreteInteger(); return n != 1 }() {
		t.Errorf("first entry value not 1")
	}

	// A List yields its elements verbatim.
	if kids := children(core.NewList([]core.Value{core.NewInteger(7), core.NewInteger(8)})); kids.Len() != 2 {
		t.Errorf("list children = %d, want 2", kids.Len())
	}
	// A scalar has no children.
	if kids := children(core.NewInteger(5)); kids.Len() != 0 {
		t.Errorf("scalar children = %d, want 0", kids.Len())
	}
}
