package debug

// Debug's own recursive walks of a value count its depth on the kernel's
// bound (core.ValueWalk): Debug.sizeof's, and the deps walk of the
// self-knowledge words, whose constructor is Scry's (puremods.SelfKnowledge;
// Scry's copy is tested where boru:scry lives, pure/go/modules,
// TestScryDepsDepth, with the shape census, TestScryShapeDepth). Each meets
// a value nested past core.MaxValueDepth, or one that holds itself, and
// stops: the word refuses it (`evaluation_limit`). Before the count a value
// that holds itself ran each walk until the Go stack ran out, which ends
// the process (NUR535).

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// depthNestList is the integer 1 inside levels lists: a value whose
// integer is levels deep.
func depthNestList(levels int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < levels; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// selfMap is a flex map that holds itself under "self".
func selfMap() core.Value {
	om := core.NewOrderedMap()
	self := core.NewFlexMap(om)
	om.Set("self", self)
	return self
}

// depthBody is the word w inside levels lists: a body whose word is levels
// deep.
func depthBody(levels int) core.Value {
	v := core.NewList([]core.Value{core.NewWord("w")})
	for i := 1; i < levels; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// refusedOnce asserts err is the refusal of a value past the bound,
// unwrapped, and that the walk that met it counted it once since before.
func refusedOnce(t *testing.T, what string, err error, before uint64) {
	t.Helper()
	if !core.IsValueTooDeep(err) {
		t.Fatalf("%s: %v, want the refusal, unwrapped", what, err)
	}
	if n := core.ValueDepthRefusals() - before; n != 1 {
		t.Fatalf("%s: the refusal is counted once, counted %d", what, n)
	}
}

// Debug.sizeof: a value that ends at the bound has a size; one a level
// deeper, and one that holds itself, are refused — by the walk, and by the
// words a program calls (Debug.shape's census among them).
func TestSizeofDepth(t *testing.T) {
	if n, err := sizeOfValue(depthNestList(core.MaxValueDepth)); err != nil || n <= 0 {
		t.Fatalf("sizeof at the bound: %d, %v", n, err)
	}
	for name, v := range map[string]core.Value{
		"a list a level past the bound": depthNestList(core.MaxValueDepth + 1),
		"a map that holds itself":       selfMap(),
	} {
		before := core.ValueDepthRefusals()
		_, err := sizeOfValue(v)
		refusedOnce(t, "sizeof: "+name, err, before)
	}
	for _, src := range []string{
		`import "boru:debug" def m (flex {}) m set 'self' m drop Debug.sizeof m`,
		`import "boru:debug" def m (flex {}) m set 'self' m drop Debug.shape m`,
	} {
		_, err := run(t, newLanguage(t), src)
		if err == nil || !(core.IsValueTooDeep(err) || strings.Contains(err.Error(), "evaluation_limit")) {
			t.Errorf("%s\n: %v, want the refusal", src, err)
		}
	}
}

// Debug.deps answers the names a body references, so a body nested past
// the bound, which the walk cannot read to its end, is refused: the names
// of the part it read are not the body's. One a level shallower is read
// whole.
func TestDepsDepth(t *testing.T) {
	r, _ := debugRegistry(t)
	self := selfKnowledge(host())
	n := self.Deps()
	// The body's own tokens are at the walk's first level, so a body whose
	// word is MaxValueDepth lists deep is read to its end.
	out, err := callHandler(t, n, 0, r, core.NewList([]core.Value{depthBody(core.MaxValueDepth)}))
	if err != nil || len(out) != 1 || out[0].String() != "['w']" {
		t.Fatalf("%s.deps at the bound = %v, %v; want ['w']", self.Namespace, out, err)
	}
	before := core.ValueDepthRefusals()
	out, err = callHandler(t, n, 0, r, core.NewList([]core.Value{depthBody(core.MaxValueDepth + 1)}))
	if len(out) != 0 {
		t.Fatalf("%s.deps past the bound answered %v", self.Namespace, out)
	}
	refusedOnce(t, self.Namespace+".deps past the bound", err, before)
}
