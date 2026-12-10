package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// A list an array word rebuilds from a [:Integer] list keeps its element
// tag (RetainElem), and an element insert-at adds must conform to it
// (AdoptTyped) — design/TYPED-CONTAINER-TAG-RETENTION.0.md, rounds 3 (#4)
// and 4 (P1b). The tagged list is built as `def xs:[:Integer] …` builds
// it, with the tag set on it.

// taggedInts is a [:Integer] list of ns.
func taggedInts(ns ...int64) core.Value {
	elems := make([]core.Value, len(ns))
	for i, n := range ns {
		elems[i] = core.NewInteger(n)
	}
	v := core.NewList(elems)
	v.SetElemConstraint(core.NewTypeLiteral(core.TInteger))
	return v
}

func TestArrayCopyRetainsTagDirect(t *testing.T) {
	r := arrayReg(t)
	xs := taggedInts(10, 20, 30)
	idx := w9List(core.NewInteger(0), core.NewInteger(2))
	counts := w9List(core.NewInteger(1), core.NewInteger(1), core.NewInteger(1))
	mask := w9List(core.NewBoolean(true), core.NewBoolean(false), core.NewBoolean(true))

	tagged := func(name string, out []core.Value, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if c, ok := out[0].ElemConstraint(); !ok || !c.Equal(core.TInteger) {
			t.Errorf("%s dropped the [:Integer] tag (ok=%v)", name, ok)
		}
	}

	out, err := uniqueHandler([]core.Value{xs}, nil, nil, r)
	tagged("unique", out, err)
	// sortby — args[0]=keys, args[1]=data (the tagged source).
	out, err = sortbyHandler([]core.Value{xs, xs}, nil, nil, r)
	tagged("sortby", out, err)
	out, err = atHandler([]core.Value{idx, xs}, nil, nil, r)
	tagged("at", out, err)
	out, err = removeAtHandler([]core.Value{core.NewInteger(0), xs}, nil, nil, r)
	tagged("remove-at", out, err)
	out, err = replicateHandler([]core.Value{counts, xs}, nil, nil, r)
	tagged("replicate", out, err)
	out, err = compressHandler([]core.Value{mask, xs}, nil, nil, r)
	tagged("compress", out, err)
	// insert-at with a conforming element retains the tag.
	out, err = insertAtHandler([]core.Value{core.NewInteger(0), core.NewInteger(99), xs}, nil, nil, r)
	tagged("insert-at", out, err)
}

func TestInsertAtEnforcesElement(t *testing.T) {
	r := arrayReg(t)
	xs := taggedInts(1, 2, 3)
	if _, err := insertAtHandler([]core.Value{core.NewInteger(0), core.NewString("bad"), xs}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "does not conform to element type Integer") {
		t.Errorf("insert-at should reject a non-Integer element, got %v", err)
	}
	// An insert into an untyped list is unenforced (no tag).
	ux := w9List(core.NewInteger(1), core.NewInteger(2), core.NewInteger(3))
	if _, err := insertAtHandler([]core.Value{core.NewInteger(0), core.NewString("ok"), ux}, nil, nil, r); err != nil {
		t.Errorf("insert into an untyped list should succeed: %v", err)
	}
}
