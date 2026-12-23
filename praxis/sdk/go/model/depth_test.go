package model

// A model hands a program's value to Go code in two places, and each
// counts the value's depth on the kernel's bound (NUR535):
//
//   - a model's args are handed to the build as Go data, converted with
//     the form that refuses a value nested past core.MaxValueDepth, or one
//     that holds itself (`evaluation_limit`), where the lenient form would
//     hand the build a marker in the value's place;
//   - a model action is applied as a call would apply it: a test of a
//     signature tried before the first that admits the model, refused past
//     the bound, is an error of the build's, where a catch-all after the
//     refused signature took the model before.
//
// The action's test declares a predicate type, Deep, whose body
// canonicalizes x, a list nested to the depth the test gives it: at the
// bound a member test of Deep admits every value, and past it the test is
// refused. So an action whose first signature is over Deep answers by
// that signature at the bound and is refused past it.

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// isRefusal reports err is the refusal of a value past the bound, as the
// engine raises it.
func isRefusal(err error) bool {
	return err != nil && (core.IsValueTooDeep(err) || strings.Contains(err.Error(), "evaluation_limit"))
}

// nestList is the integer 1 inside levels lists: a value whose integer is
// levels deep.
func nestList(levels int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < levels; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// A model's args are handed to the build as Go data: args that hold
// themselves are refused, not dropped. (The registry's file system is
// memory, where an inline source's scratch file goes.)
func TestNewRefusesArgsPastTheBound(t *testing.T) {
	r, _ := memRegistry(t)
	if err := errOf(t, r, imp+`Model.new {src:'x: 1' args:{k:1}}`); err != nil {
		t.Fatalf("Model.new with args: %v", err)
	}
	err := errOf(t, r, imp+`def a (flex {}) a set 'self' a drop Model.new {src:'x: 1' args:a}`)
	if !isRefusal(err) {
		t.Fatalf("Model.new with args that hold themselves: %v, want the refusal", err)
	}
}

// A model action is applied as a call would apply it: its refused test is
// an error of the build's, where the catch-all answered.
func TestActionRefusesPastBound(t *testing.T) {
	src := imp + `def m (Model.new {src:'a: 1', ` +
		`actions:{k:(fn [[p:Deep] [Any] [false] [p:Any] [Any] [true]])}}) (Model.run m)`
	for _, levels := range []int{core.MaxValueDepth - 1, core.MaxValueDepth + 1} {
		r, _ := memRegistry(t)
		r.Defs.Push("x", nestList(levels))
		run(t, r, `def Deep fnpred v:Any [canon x drop v]`)
		ok, errs := runResult(t, r, src)
		refused := strings.Contains(strings.Join(errs, "\n"), "action: [boru/evaluation_limit]")
		if ok || refused != (levels > core.MaxValueDepth) {
			t.Errorf("at %d levels: ok %v, errs %q", levels, ok, errs)
		}
	}
}
