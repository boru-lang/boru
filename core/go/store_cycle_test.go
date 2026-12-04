package core

import (
	"errors"
	"strings"
	"testing"
)

// A store is not written into itself, nor into a store it holds: CowSet
// refuses the write that would make the parent chain it climbs a cycle,
// where it used to climb that cycle until the process was out of memory
// (NUR527). These tests pin the refusal, that it writes nothing, and — the
// other half — the writes around it that are no cycle and are made.

// storeAt reads the store under each key in turn, starting from the context.
func storeAt(t *testing.T, r *Registry, keys ...string) *StoreInstanceInfo {
	t.Helper()
	st := r.Contexts.Top()
	for _, k := range keys {
		v, ok := st.Get(k)
		if !ok {
			t.Fatalf("no key %q on the way to %v", k, keys)
		}
		next, ok := v.Data().(*StoreInstanceInfo)
		if !ok {
			t.Fatalf("%q on the way to %v is no store: %v", k, keys, v)
		}
		st = next
	}
	return st
}

func storeHandle(st *StoreInstanceInfo) Value { return NewStoreValue(TStore, st) }

func TestCowSetRefusesAStoreWrittenIntoItself(t *testing.T) {
	cases := []struct {
		name   string
		into   []string // the store written to, as keys from the context
		val    []string // the store written
		detail string
	}{
		{"the context into itself", nil, nil, "a store cannot be written into itself"},
		{"a nested store into itself", []string{"__sys", "fs"}, []string{"__sys", "fs"}, "a store cannot be written into itself"},
		{"the store it is held in", []string{"__sys", "fs"}, []string{"__sys"},
			"a store cannot be written into a store it holds: it holds the one written to at fs"},
		{"a store it is held in, two up", []string{"__sys", "fs"}, nil,
			"a store cannot be written into a store it holds: it holds the one written to at __sys.fs"},
		{"the other nested store, two up", []string{"__sys", "__val"}, nil,
			"a store cannot be written into a store it holds: it holds the one written to at __sys.__val"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestRegistry(t)
			root := r.Contexts.Top()
			into, val := storeAt(t, r, tc.into...), storeAt(t, r, tc.val...)
			intoParent, valParent, valKey := into.Parent, val.Parent, val.ParentKey

			err := CowSet(into, "k", storeHandle(val), r)

			var be *BoruError
			if !errors.As(err, &be) {
				t.Fatalf("CowSet = %v, want a BoruError", err)
			}
			if be.Code != "store_cycle" || be.Detail != tc.detail {
				t.Errorf("refused as [%s] %q, want [store_cycle] %q", be.Code, be.Detail, tc.detail)
			}
			if be.Hint == "" {
				t.Error("the refusal carries no hint")
			}
			// Nothing was written: the context is the layer it was, the
			// key is on no store, and no store was given another holder.
			if r.Contexts.Top() != root {
				t.Error("a refused write rebound the context")
			}
			if _, ok := storeAt(t, r, tc.into...).Get("k"); ok {
				t.Error("a refused write left its key")
			}
			if into.Parent != intoParent || val.Parent != valParent || val.ParentKey != valKey {
				t.Error("a refused write moved a store")
			}
			// And the store is still written to: the next write returns.
			if err := CowSet(storeAt(t, r, tc.into...), "after", NewInteger(1), r); err != nil {
				t.Fatalf("a write after the refusal: %v", err)
			}
			if _, ok := storeAt(t, r, tc.into...).Get("after"); !ok {
				t.Error("a write after the refusal is not seen through the context")
			}
		})
	}
}

// What is no cycle is written: a store the target holds, a store beside it,
// and any value that is no store.
func TestCowSetWritesAStoreThatDoesNotHoldTheTarget(t *testing.T) {
	t.Run("a store it holds", func(t *testing.T) {
		r := newTestRegistry(t)
		val := storeAt(t, r, "__sys", "__val")
		if err := CowSet(storeAt(t, r, "__sys"), "v", storeHandle(val), r); err != nil {
			t.Fatalf("CowSet: %v", err)
		}
		if got := storeAt(t, r, "__sys", "v"); got != val {
			t.Error("the store written is not the one read back")
		}
		// It is held where it was written now: a write through it climbs
		// from there, and returns.
		if err := CowSet(storeAt(t, r, "__sys", "v"), "x", NewInteger(1), r); err != nil {
			t.Fatalf("a write through the store written: %v", err)
		}
		if _, ok := storeAt(t, r, "__sys", "v").Get("x"); !ok {
			t.Error("a write through the store written is not seen where it is held")
		}
	})
	t.Run("a store beside it", func(t *testing.T) {
		r := newTestRegistry(t)
		fs := storeAt(t, r, "__sys", "fs")
		if err := CowSet(storeAt(t, r, "__sys", "__val"), "f", storeHandle(fs), r); err != nil {
			t.Fatalf("CowSet: %v", err)
		}
		if got := storeAt(t, r, "__sys", "__val", "f"); got != fs {
			t.Error("the store written is not the one read back")
		}
	})
	t.Run("a value that is no store", func(t *testing.T) {
		r := newTestRegistry(t)
		if err := CowSet(r.Contexts.Top(), "n", NewInteger(5), r); err != nil {
			t.Fatalf("CowSet: %v", err)
		}
		v, _ := r.Contexts.Top().Get("n")
		if n, err := AsInteger(v); err != nil || n != 5 {
			t.Errorf("read back %v, want 5", v)
		}
	})
}

// The refusal is the write's own check, made before anything is built: it
// names the keys from the store written down to the one written to, in the
// order a program reads them.
func TestStoreHeldAt(t *testing.T) {
	r := newTestRegistry(t)
	root, sys, fs := r.Contexts.Top(), storeAt(t, r, "__sys"), storeAt(t, r, "__sys", "fs")
	val := storeAt(t, r, "__sys", "__val")

	for _, tc := range []struct {
		name          string
		store, holder *StoreInstanceInfo
		path          string
		held          bool
	}{
		{"itself", fs, fs, "", true},
		{"its holder", fs, sys, "fs", true},
		{"its holder's holder", fs, root, "__sys.fs", true},
		{"a store it holds", sys, fs, "", false},
		{"a store beside it", fs, val, "", false},
		{"the root in a nested store", root, sys, "", false},
	} {
		path, held := storeHeldAt(tc.store, tc.holder)
		if held != tc.held || strings.Join(path, ".") != tc.path {
			t.Errorf("%s: held at %q (%v), want %q (%v)", tc.name, strings.Join(path, "."), held, tc.path, tc.held)
		}
	}
}
