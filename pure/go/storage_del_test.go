package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// TestDelRefusalsAreSpecific pins that every container del REFUSES says
// why in its own words. A refusal that fell back to a generic dispatch
// error would satisfy the gate above while leaving the user exactly
// where the record found them.
func TestDelRefusalsAreSpecific(t *testing.T) {
	r := opsReg(t)

	// Class: sealed. Named class, then the nameless fallback.
	ct := &core.ClassTypeInfo{Name: "Point", Fields: core.NewOrderedMap()}
	inst := core.NewClassInstance(core.TClass, core.ClassInstanceInfo{TypeRef: ct, Fields: core.NewOrderedMap()})
	_, err := delClassInstanceHandler([]core.Value{core.NewString("x"), inst}, nil, nil, r)
	wantErrText(t, err, "sealed")
	if got := delClassDetail(nil); !strings.Contains(got, "Class fields are sealed") {
		t.Errorf("delClassDetail fallback = %q, want the bare Class name", got)
	}

	// A Micron's del is lang's (its rows are there); so is its refusal's
	// test (lang/go/native/native_del_symmetry_test.go).

	// Lists: the refusal must name the words that DO remove an element,
	// or it is just a wall.
	_, err = delListHandler([]core.Value{core.NewInteger(0), listOf(core.NewInteger(1))}, nil, nil, r)
	wantErrText(t, err, "cannot remove an element")
	for _, want := range []string{"pop", "shift", "ArrayUtil.remove-at"} {
		if !strings.Contains(delListHint, want) {
			t.Errorf("the list refusal hint does not name %q: %q", want, delListHint)
		}
	}
	if got := delListDetail(nil); !strings.Contains(got, "a List by index") {
		t.Errorf("delListDetail fallback = %q, want the bare List name", got)
	}
}

// TestDelRemovalRejects drives the removal handlers' wrong-receiver arms,
// matching the shape of TestW9SetContainerRejects for the set side.
func TestDelRemovalRejects(t *testing.T) {
	r := opsReg(t)

	_, err := delStoreHandler([]core.Value{core.NewString("k"), core.NewInteger(5)}, nil, nil, r)
	wantErrText(t, err, "expected a Store")

	_, err = delWeakFlexMapHandler([]core.Value{core.NewString("k"), core.NewInteger(5)}, nil, nil, r)
	wantErrText(t, err, "expected a WeakFlexMap")

	_, err = delFlexXmlHandler([]core.Value{core.NewString("a"), core.NewInteger(5)}, nil, nil, r)
	wantErrText(t, err, "expected a FlexXml")

	_, err = delWeakFlexXmlHandler([]core.Value{core.NewString("a"), core.NewInteger(5)}, nil, nil, r)
	wantErrText(t, err, "expected a WeakFlexXml")

	// A FlexXml element with no attribute map at all: deleting must be a
	// no-op, not a nil-map write.
	fx := valueOf(t, opsReg(t), "flex <a/>")
	out, xerr := delFlexXmlHandler([]core.Value{core.NewString("gone"), fx}, nil, nil, r)
	if xerr != nil {
		t.Fatalf("del on an attribute-less FlexXml: %v", xerr)
	}
	if len(out) != 1 {
		t.Fatalf("del must return the receiver for chaining, got %v", out)
	}
}

// TestDelCheckModeMirrors covers the ReturnsFn twins: the guaranteed-error
// mirrors must fire for the refusing containers, and the removal twins
// must widen (never narrow) what they forget.
func TestDelCheckModeMirrors(t *testing.T) {
	r := opsReg(t)

	// Arity guards: a short arg list must not panic and must not mirror.
	if got := delClassInstanceReturns(nil, r); len(got) != 0 {
		t.Errorf("delClassInstanceReturns(nil) = %v, want empty", got)
	}
	if got := delListReturns(nil, r); len(got) != 0 {
		t.Errorf("delListReturns(nil) = %v, want empty", got)
	}
	if got := delStoreReturnsFn(nil, r); got != nil {
		t.Errorf("delStoreReturnsFn(nil) = %v, want nil", got)
	}
	if got := delStoreReturnsFn([]core.Value{core.NewString("k")}, nil); got != nil {
		t.Errorf("delStoreReturnsFn(nil registry) = %v, want nil", got)
	}

	// The WeakFlexMap twin returns a fresh carrier on a short list and the
	// receiver otherwise (the in-place contract).
	short := delWeakFlexMapReturns(nil, r)
	if len(short) != 1 || !short[0].Carrier() {
		t.Errorf("delWeakFlexMapReturns(nil) = %v, want one carrier", short)
	}
	wm := valueOf(t, opsReg(t), "make WeakFlexMap {a:1}")
	pass := delWeakFlexMapReturns([]core.Value{core.NewString("a"), wm}, r)
	if len(pass) != 1 {
		t.Fatalf("delWeakFlexMapReturns = %v, want the receiver", pass)
	}

	// The Store twin widens to dynamic Any — the inverse of set's record.
	// Widening, not deleting, because the shape model is join-only
	// monotone: a narrower residual would claim the key still reads.
	sv := valueOf(t, opsReg(t), "context")
	r.Check.Mode = true
	defer func() { r.Check.Mode = false }()
	if got := delStoreReturnsFn([]core.Value{core.NewString("k"), sv}, r); got != nil {
		t.Errorf("delStoreReturnsFn returns no stack value, got %v", got)
	}
	if rec, ok := r.Check.LookupContextType("k"); ok && !rec.Parent().Equal(core.TAny) {
		t.Errorf("after del, key k narrows to %s; it must widen to Any", rec.Parent())
	}
}
