package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// A child class's field against its parent's is one test among others: it
// took its no for a pair nested past the depth bound and went on, a field
// that cannot expand its parent's (NUR535). Moved here with `class` and
// `refine` from lang/go/native/lenient_depth_test.go, which keeps the
// other sites.

func TestRefineFieldRefusedPastBound(t *testing.T) {
	r := opsReg(t)
	fields := func(field core.Value) *core.OrderedMap {
		f := core.NewOrderedMap()
		f.Set("a", field)
		return f
	}
	// The parent's fields are read as `class` reads them, and the child's as
	// `refine` will.
	parent := func(field core.Value) core.Value {
		id := core.GenerateObjectTypeID()
		return core.NewClassType(r.Types.MintType(id, core.TClass), core.ClassTypeInfo{Fields: parseObjectFields(fields(field), r), ID: id})
	}
	child := func(field core.Value) core.Value { return core.NewMap(fields(field)) }
	// A field's type written as a list is run, so its type is the list's
	// one element: a list nested two levels past the bound is a type one
	// level past it.
	past := func() core.Value { return leafList(core.MaxValueDepth+2, core.NewInteger(1)) }
	// Two equal field types built apart, past the bound: refused, once.
	if !refusedWith(func() error {
		_, err := objectWithParentHandler([]core.Value{child(past()), parent(past())}, nil, nil, r)
		return err
	}) {
		t.Error("a child's field against its parent's, past the bound: want the refusal, counted once")
	}
	// A field that cannot expand its parent's is the error it was; one
	// that can is a class.
	if _, err := objectWithParentHandler([]core.Value{child(core.NewTypeLiteral(core.TString)), parent(core.NewTypeLiteral(core.TInteger))}, nil, nil, r); err == nil ||
		core.IsValueTooDeep(err) || !strings.Contains(err.Error(), "cannot expand parent type") {
		t.Errorf("a field that cannot expand its parent's: %v", err)
	}
	if out, err := objectWithParentHandler([]core.Value{child(core.NewTypeLiteral(core.TInteger)), parent(core.NewTypeLiteral(core.TInteger))}, nil, nil, r); err != nil ||
		len(out) != 1 || !core.IsClassType(&out[0]) {
		t.Errorf("a field that expands its parent's: %v, %v; want a class", out, err)
	}
}
