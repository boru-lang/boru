package modules

// The module words whose answer is an equality take its strict form
// (NUR535). `Assert.equal` and `Assert.not-equal` compared by the form that
// answers false past the bound, so `Assert.not-equal` passed for two values
// it never told apart, and `Assert.equal` failed quoting the one marker on
// both sides; `TypeUtil.exclude` and `TypeUtil.extract` found no
// alternative equal, so `extract` answered `Never`. Each now raises the
// refusal, `evaluation_limit`, unwrapped and counted once.

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/native"
)

// depthLeafList is leaf inside levels lists.
func depthLeafList(levels int, leaf native.Value) native.Value {
	v := leaf
	for i := 0; i < levels; i++ {
		v = native.NewList([]native.Value{v})
	}
	return v
}

func TestAssertEqualityDepth(t *testing.T) {
	r := typeRegistry(t)
	one := depthNestList(core.MaxValueDepth)
	two := depthLeafList(core.MaxValueDepth, native.NewInteger(2))
	past := depthNestList(core.MaxValueDepth + 1)
	words := []struct {
		name string
		run  func(args []native.Value) ([]native.Value, error)
		// pass is whether the assertion holds for two equal values.
		pass bool
	}{
		{"Assert.equal", func(args []native.Value) ([]native.Value, error) {
			return assertEqualHandler(args, nil, nil, r)
		}, true},
		{"Assert.not-equal", func(args []native.Value) ([]native.Value, error) {
			return assertNotEqualHandler(args, nil, nil, r)
		}, false},
	}
	for _, w := range words {
		// At the bound the pair is read to its end: equal, and unequal at the
		// bottom.
		_, err := w.run([]native.Value{one, depthNestList(core.MaxValueDepth)})
		if (err == nil) != w.pass {
			t.Errorf("%s of two equal values at the bound: %v", w.name, err)
		}
		_, err = w.run([]native.Value{one, two})
		if (err == nil) == w.pass {
			t.Errorf("%s of two values that differ at the bottom: %v", w.name, err)
		}
		if err != nil && core.IsValueTooDeep(err) {
			t.Errorf("%s at the bound: %v, want the assertion's own failure", w.name, err)
		}
		// Past the bound neither answer is the program's: refused.
		before := core.ValueDepthRefusals()
		_, err = w.run([]native.Value{past, depthNestList(core.MaxValueDepth + 1)})
		refusedOnce(t, w.name+" one past the bound", err, before)
		before = core.ValueDepthRefusals()
		_, err = w.run([]native.Value{depthSelfList(), depthSelfList()})
		refusedOnce(t, w.name+" of two flex lists that hold themselves", err, before)
	}
}

func TestTypeSetAlgebraDepth(t *testing.T) {
	// d is a list nested n deep: the alternative both unions hold.
	deep := func(n int) string {
		return `def d 1 for [0 ` + itoa(n) + `] [ def d [d] ] `
	}
	got := runType(t, deep(core.MaxValueDepth)+`(d tor String) TypeUtil.exclude (d tor Boolean)`)
	if len(got) != 1 || got[0].String() != "String" {
		t.Errorf("exclude at the bound = %v, want String", formatResults(got))
	}
	got = runType(t, deep(core.MaxValueDepth)+`size ((d tor String) TypeUtil.extract (d tor Boolean))`)
	if len(got) != 1 || got[0].String() != "1" {
		t.Errorf("extract at the bound = %v, want d, a list of one", formatResults(got))
	}
	for _, word := range []string{"exclude", "extract"} {
		src := deep(core.MaxValueDepth+1) + `(d tor String) TypeUtil.` + word + ` (d tor Boolean)`
		r := typeRegistry(t)
		if err := pcovErr(t, r, src); !core.IsValueTooDeep(err) {
			t.Errorf("TypeUtil.%s one past the bound: %v, want the refusal", word, err)
		}
	}
	// A pair the algebra settles by the lattice is untouched by depth: a
	// bare type is not a list.
	got = runType(t, deep(core.MaxValueDepth+1)+`size ((d tor String) TypeUtil.exclude String)`)
	if len(got) != 1 || got[0].String() != "1" {
		t.Errorf("exclude String past the bound = %v, want d, a list of one", formatResults(got))
	}
}

// TypeUtil.merge unifies the fields two records both have. Two equal field
// types built apart, past the bound, have no meet it can read: refused,
// where it raised "cannot unify" quoting the marker on both sides.
func TestTypeMergeDepth(t *testing.T) {
	// d and e are lists nested n deep, built apart. A record field's type
	// written as a list is run, and is the list's one element, so a record
	// over d holds a type n-1 deep.
	deep := func(n int) string {
		return `def d 1 for [0 ` + itoa(n) + `] [ def d [d] ] def e 1 for [0 ` + itoa(n) + `] [ def e [e] ] `
	}
	merge := `(refine Record [a:d]) TypeUtil.merge (refine Record [a:e])`
	if got := runType(t, deep(core.MaxValueDepth+1)+merge); len(got) != 1 {
		t.Errorf("merge of two fields at the bound = %v, want the record", formatResults(got))
	}
	before := core.ValueDepthRefusals()
	if err := pcovErr(t, typeRegistry(t), deep(core.MaxValueDepth+2)+merge); !core.IsValueTooDeep(err) {
		t.Errorf("merge of two fields past the bound: %v, want the refusal", err)
	}
	if n := core.ValueDepthRefusals() - before; n != 1 {
		t.Errorf("merge of two fields past the bound: %d refusals counted, want 1", n)
	}
	// Two fields that do not unify are the type error they were.
	err := pcovErr(t, typeRegistry(t), `(refine Record [a:Integer]) TypeUtil.merge (refine Record [a:String])`)
	if err == nil || core.IsValueTooDeep(err) || !strings.Contains(err.Error(), `field "a" cannot unify`) {
		t.Errorf("merge of two fields that do not unify: %v, want the type error", err)
	}
}
