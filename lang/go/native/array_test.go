package native

import (
	"testing"

	pure "github.com/boru-lang/boru/pure/go"
)

// arrayTestReg returns a registry with boru:array-util's words registered
// as bare words (pure.ArrayModuleNatives), so these handler unit tests can
// exercise them directly even though shape/reshape/where/etc. are not
// part of the default registry (they live in the boru:array-util module).
// The core array words (iota, range, each, …) are present regardless.
func arrayTestReg() *Registry {
	r, _ := DefaultRegistry()
	registerIOWords(r)
	for _, n := range pure.ArrayModuleNatives() {
		r.RegisterNativeFunc(n)
	}
	return r
}

// --- iota ---

// Deep flatten is `flatten -1` on the core flatten word — not a separate
// array word (ADR-001). A nested list collapses fully.
func TestFlattenFull(t *testing.T) {
	r, _ := DefaultRegistry()
	registerIOWords(r)
	input := NewList([]Value{
		NewList([]Value{NewInteger(1), NewList([]Value{NewInteger(2), NewList([]Value{NewInteger(3)})})}),
		NewInteger(4),
	})
	result := runBoru(t, r, []Value{NewWord("flatten"), NewInteger(-1), input})
	list, _ := AsList(result[0])
	if list.Len() != 4 {
		t.Fatalf("flatten -1 length = %d, want 4", list.Len())
	}
	for i := 0; i < 4; i++ {
		got, _ := AsInteger(list.Get(i))
		if got != int64(i+1) {
			t.Errorf("flatten -1 [%d] = %d, want %d", i, got, i+1)
		}
	}
}

// Default flatten still removes only one level (the negative depth is the
// only "fully flatten" form).
func TestFlattenDefaultOneLevel(t *testing.T) {
	r, _ := DefaultRegistry()
	registerIOWords(r)
	input := NewList([]Value{
		NewList([]Value{NewInteger(1), NewList([]Value{NewInteger(2)})}),
	})
	result := runBoru(t, r, []Value{NewWord("flatten"), input})
	list, _ := AsList(result[0])
	// [[1,[2]]] flatten -> [1,[2]] : one level removed, inner [2] survives.
	if list.Len() != 2 {
		t.Fatalf("flatten (default) length = %d, want 2", list.Len())
	}
	if inner, err := AsList(list.Get(1)); err != nil || inner.Len() != 1 {
		t.Errorf("flatten (default) should keep inner list, got %v", result[0])
	}
}

// --- transpose ---

// indexof is now string-only — the list form no longer dispatches here.
func TestIndexofStringStillWorks(t *testing.T) {
	r, _ := DefaultRegistry()
	registerIOWords(r)
	// Haystack-last: forward form is `indexof needle haystack`.
	result := runBoru(t, r, []Value{
		NewWord("indexof"), NewString("ll"), NewString("hello"),
	})
	got, _ := AsInteger(result[0])
	if got != 2 {
		t.Errorf(`indexof "ll" "hello" = %d, want 2`, got)
	}
}

// indexof no longer accepts two lists — the list form moved to
// ArrayUtil.indices, so the [List, List] call must NOT match a string sig.
func TestIndexofListFormRemoved(t *testing.T) {
	r, _ := DefaultRegistry()
	registerIOWords(r)
	err := runBoruError(t, r, []Value{
		NewWord("indexof"),
		NewList([]Value{NewInteger(20)}),
		NewList([]Value{NewInteger(10), NewInteger(20)}),
	})
	if err == nil {
		t.Fatalf("indexof [20] [10,20] should error (no list overload), got nil")
	}
}

// --- compress ---
