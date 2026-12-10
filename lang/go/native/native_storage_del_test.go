package native

import "testing"

// `del` as a program of the whole language: the Map copy-returning
// form, the FlexMap in-place form, a missing key, the atom-key form and
// elem-constraint retention. `del` is pure's (pure/go/storage.go), and
// the reject arms of its handlers are tested there
// (pure/go/storage_arms_test.go).

func TestDelMapCopyReturning(t *testing.T) {
	// Present key: the copy lacks it, the receiver is untouched.
	v := w9Top(t, `def m {a:1 b:2} (m del "a") size m size`)
	if got, _ := v.AsConcreteInteger(); got != 2 {
		t.Fatalf("receiver mutated: size %d, want 2", got)
	}
	v = w9Top(t, `({a:1 b:2} del "a") size`)
	if got, _ := v.AsConcreteInteger(); got != 1 {
		t.Fatalf("copy size %d, want 1", got)
	}

	// Missing key: a no-op copy.
	v = w9Top(t, `({a:1} del "zz") size`)
	if got, _ := v.AsConcreteInteger(); got != 1 {
		t.Fatalf("no-op copy size %d, want 1", got)
	}

	// Atom-key form quotes the bare word.
	v = w9Top(t, `({a:1 b:2} del a) has ("a")`)
	if b, _ := v.AsConcreteBoolean(); b {
		t.Fatalf("atom-key del left the key present")
	}
}

func TestDelMapKeepsElemConstraint(t *testing.T) {
	// A typed map's element tag survives the deletion copy: a
	// conforming write onto the del result stays accepted…
	if _, err := w9Run(t, w9Reg(t), `def t:{:Integer} {a:1 b:2} ((t del "a") set c/q 3)`); err != nil {
		t.Fatalf("conforming write on del result rejected: %v", err)
	}
	// …and a non-conforming write is still rejected.
	if _, err := w9Run(t, w9Reg(t), `def t:{:Integer} {a:1 b:2} ((t del "a") set c/q "wrong")`); err == nil {
		t.Fatalf("non-conforming write on del result unexpectedly accepted")
	}
}

func TestDelFlexMapInPlace(t *testing.T) {
	// In place: the alias observes the removal; del returns the node.
	v := w9Top(t, `def f (flex {a:1 b:2}) def g f (f del "a") drop g size`)
	if got, _ := v.AsConcreteInteger(); got != 1 {
		t.Fatalf("alias size %d, want 1", got)
	}
	v = w9Top(t, `def f (flex {a:1}) ((f del "a") eq f)`)
	if b, _ := v.AsConcreteBoolean(); !b {
		t.Fatalf("del did not return the receiver node")
	}

	// Missing key: no-op, node identity kept.
	v = w9Top(t, `def f (flex {a:1}) ((f del "zz") eq f)`)
	if b, _ := v.AsConcreteBoolean(); !b {
		t.Fatalf("missing-key del did not return the receiver node")
	}

	// Chaining, atom keys.
	v = w9Top(t, `(flex {a:1 b:2 c:3}) del a del b size`)
	if got, _ := v.AsConcreteInteger(); got != 1 {
		t.Fatalf("chained del size %d, want 1", got)
	}
}
