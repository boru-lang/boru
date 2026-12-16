package modules

// The module words whose answer is an equality take its strict form
// (NUR535). `Assert.equal` and `Assert.not-equal` compared by the form that
// answers false past the bound, so `Assert.not-equal` passed for two values
// it never told apart, and `Assert.equal` failed quoting the one marker on
// both sides; `TypeUtil.exclude` and `TypeUtil.extract` found no
// alternative equal, so `extract` answered `Never`. Each now raises the
// refusal, `evaluation_limit`, unwrapped and counted once. TypeUtil's
// tests live with the module, in pure/go/modules (type_depth_test.go).

import (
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
	r := mcovReg(t)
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
