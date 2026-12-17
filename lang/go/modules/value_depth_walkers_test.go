package modules

// The modules' own recursive walkers of a value count its depth on the
// kernel's bound (core.ValueWalk): Debug.sizeof and the shape census, the
// TUI's focus order, the formatter's doc and tree, a tensor's nested lists
// and its list view, a grammar's declarative maps, the check pass's fold
// test for a pure parser, and a vault backend's result (the subjects of
// the jp / jq / sp / xp queries are tested where boru:minilang lives,
// pure/query/go/modules). Each meets a value nested past
// core.MaxValueDepth, or one that holds itself, and stops: a word whose
// answer is the walk refuses it (`evaluation_limit`), and a test that
// answers a yes or a no answers the careful way. Before the count a value
// that holds itself ran each walk until the Go stack ran out, which ends
// the process (NUR535).

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/native"
)

// depthNestList is the integer 1 inside levels lists: a value whose
// integer is levels deep.
func depthNestList(levels int) native.Value {
	v := native.NewInteger(1)
	for i := 0; i < levels; i++ {
		v = native.NewList([]native.Value{v})
	}
	return v
}

// depthSelfList is a flex list that holds itself as its one element.
func depthSelfList() native.Value {
	self := native.NewFlexList(nil)
	fd, _ := native.AsFlexList(self)
	fd.Elems = append(fd.Elems, self)
	return self
}

// depthMapOf is the map {k: v}.
func depthMapOf(k string, v native.Value) native.Value {
	m := native.NewOrderedMap()
	m.Set(k, v)
	return native.NewMap(m)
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

// depthRefused runs src and asserts the run is refused.
func depthRefused(t *testing.T, src string) {
	t.Helper()
	if err := pcovErr(t, pcovReg(t), src); !isRefusal(err) {
		t.Fatalf("%s\n: %v, want the refusal", src, err)
	}
}

// Debug.sizeof and the shape census (Debug.shape, Scry.shape): a value
// that ends at the bound has a size and a census; one a level deeper, and
// one that holds itself, are refused.
func TestDebugWalksDepth(t *testing.T) {
	if n, err := sizeOfValue(depthNestList(core.MaxValueDepth)); err != nil || n <= 0 {
		t.Fatalf("sizeof at the bound: %d, %v", n, err)
	}
	var c shapeCensus
	c.walk(depthNestList(core.MaxValueDepth), 0)
	if c.w.Over() || c.maxDepth != core.MaxValueDepth {
		t.Fatalf("shape at the bound: over %v, max depth %d", c.w.Over(), c.maxDepth)
	}
	for name, v := range map[string]native.Value{
		"a list a level past the bound": depthNestList(core.MaxValueDepth + 1),
		"a map that holds itself":       depthSelfMap(),
	} {
		before := core.ValueDepthRefusals()
		_, err := sizeOfValue(v)
		refusedOnce(t, "sizeof: "+name, err, before)
		var c shapeCensus
		c.walk(v, 0)
		if !c.w.Over() {
			t.Fatalf("shape: %s: the census must stop", name)
		}
	}
	for _, src := range []string{
		`import "boru:debug" def m (flex {}) m set 'self' m drop Debug.sizeof m`,
		`import "boru:debug" def m (flex {}) m set 'self' m drop Debug.shape m`,
		`import "boru:scry" def m (flex {}) m set 'self' m drop Scry.shape m`,
	} {
		depthRefused(t, src)
	}
}

// depthWidgetChain is a widget with the id "w" at the end of a chain of
// levels widgets, each the child of the one above it.
func depthWidgetChain(levels int) native.Value {
	v := depthMapOf("id", native.NewString("w"))
	for i := 0; i < levels; i++ {
		v = depthMapOf("child", v)
	}
	return v
}

// Tui.focusable reads a widget tree a child at a time: a widget at the end
// of a chain that ends at the bound is found; one a level deeper, and a
// widget that is its own child or one of its own children, are refused.
func TestTuiFocusableDepth(t *testing.T) {
	r := pcovReg(t)
	out, err := tuiFocusableHandler([]native.Value{depthWidgetChain(core.MaxValueDepth)}, nil, nil, r)
	if err != nil || len(out) != 1 || out[0].String() != "['w']" {
		t.Fatalf("a chain that ends at the bound: %v, %v", out, err)
	}
	child := native.NewOrderedMap()
	selfChild := native.NewFlexMap(child)
	child.Set("child", selfChild)
	children := native.NewOrderedMap()
	selfChildren := native.NewFlexMap(children)
	children.Set("children", native.NewList([]native.Value{selfChildren}))
	for name, tree := range map[string]native.Value{
		"a chain a level past the bound":       depthWidgetChain(core.MaxValueDepth + 1),
		"a widget that is its own child":       selfChild,
		"a widget that is one of its children": selfChildren,
	} {
		before := core.ValueDepthRefusals()
		_, err := tuiFocusableHandler([]native.Value{tree}, nil, nil, r)
		refusedOnce(t, name, err, before)
	}
	depthRefused(t, `import "boru:tui" def w (flex {}) w set 'child' w drop Tui.focusable w`)
}

// Fmt.render refuses a doc that holds itself, and Fmt.tree source nested
// past the bound, through the whole language. The walks themselves are
// tested where the module lives (pure/go/modules, TestFmtRenderDepth and
// TestFmtTreeDepth).
func TestFmtDepth(t *testing.T) {
	depthRefused(t, `import "boru:fmt" def d (flex {fmt:'group'}) d set 'body' d drop Fmt.render 80 d`)
	depthRefused(t, `import "boru:fmt" Fmt.tree "`+strings.Repeat("[", 6000)+strings.Repeat("]", 6000)+`"`)
}

// make Tensor refuses a list that holds itself, and convert raises the
// refusal of a tensor ranked past the bound as it is, through the whole
// language. The walks themselves are tested where the module lives
// (pure/go/modules, TestTensorDepth).
func TestTensorDepth(t *testing.T) {
	r := pcovReg(t)
	depthRefused(t, `import "boru:matrix-util" def l (flex []) push l l drop make MatrixUtil.Tensor l`)
	err := pcovErr(t, r, `import "boru:matrix-util" def ones (each [drop 1] (range 0 10001))
convert List (make MatrixUtil.Tensor {shape: ones data: [5]})`)
	if !isRefusal(err) || strings.Contains(err.Error(), "convert_error") {
		t.Fatalf("convert List of a tensor ranked past the bound: %v, want the refusal as it is", err)
	}
}

// A grammar's declarative maps (Parse.spec's options, a rule alt's c, u
// and k) are converted a member at a time: a map that ends at the bound is
// converted; one a level deeper, and one that holds itself, are refused.
func TestGrammarSpecDepth(t *testing.T) {
	at := native.NewOrderedMap()
	at.Set("k", depthNestList(core.MaxValueDepth-1))
	if _, err := specAnyMap(at, "Parse.spec"); err != nil {
		t.Fatalf("a map that ends at the bound: %v", err)
	}
	for name, v := range map[string]native.Value{
		"a list a level past the bound": depthNestList(core.MaxValueDepth),
		"a map that holds itself":       depthSelfMap(),
	} {
		m := native.NewOrderedMap()
		m.Set("k", v)
		before := core.ValueDepthRefusals()
		_, err := specAnyMap(m, "Parse.spec")
		refusedOnce(t, name, err, before)
		out, ok, err := specDataMap(native.NewMap(m), "Parse.rule")
		if out != nil || !ok || !core.IsValueTooDeep(err) {
			t.Fatalf("specDataMap: %s: %v %v %v", name, out, ok, err)
		}
	}
	depthRefused(t, `import "boru:parse" def p (flex {}) p set 'self' p drop def g Parse.grammar
Parse.spec g {options:{rule:{start:'top'} x:p} rule:{top:{open:[{s:'#TX' a:([nd:Any] => ['got'])}]}}}`)
	for _, field := range []string{"c", "u", "k"} {
		depthRefused(t, `import "boru:parse" def p (flex {}) p set 'self' p drop def g Parse.grammar
Parse.spec g {options:{rule:{start:'top'}} rule:{top:{open:[{s:'#TX' `+field+`:{q:p} a:([nd:Any] => ['got'])}]}}}`)
	}
}

// The fold test for a pure parser reads its operands a member at a time: a
// value that ends at the bound is foldable; one a level deeper, and one
// that holds itself, are not — the test could not read them to their end.
func TestParseFoldableDepth(t *testing.T) {
	if !parseFoldableValue(depthNestList(core.MaxValueDepth)) {
		t.Fatal("a list that ends at the bound is foldable")
	}
	for name, v := range map[string]native.Value{
		"a list a level past the bound": depthNestList(core.MaxValueDepth + 1),
		"a map that holds itself":       depthSelfMap(),
	} {
		before := core.ValueDepthRefusals()
		if parseFoldableValue(v) {
			t.Fatalf("%s is not foldable", name)
		}
		if n := core.ValueDepthRefusals() - before; n != 1 {
			t.Fatalf("%s: the refusal is counted once, counted %d", name, n)
		}
	}
}

// A vault backend's result is converted a member at a time: a result that
// ends at the bound is the word's answer; one a level deeper, and a slice
// or a map that holds itself, are refused, through the word as well.
func TestVaultResultDepth(t *testing.T) {
	if _, err := vaultAnyToValue(depthAnyNest(core.MaxValueDepth), "Vault.status"); err != nil {
		t.Fatalf("a result that ends at the bound: %v", err)
	}
	cs := make([]any, 1)
	cs[0] = cs
	cm := map[string]any{}
	cm["self"] = cm
	for name, v := range map[string]any{
		"a result a level past the bound": depthAnyNest(core.MaxValueDepth + 1),
		"a slice that holds itself":       cs,
		"a map that holds itself":         cm,
	} {
		before := core.ValueDepthRefusals()
		_, err := vaultAnyToValue(v, "Vault.status")
		refusedOnce(t, name, err, before)
	}
	fv := &fakeVault{results: map[string]any{"status": cm}}
	if _, err := runVaultSteps(t, fv, []string{`import "boru:vault"`, `Vault.status`}); !isRefusal(err) {
		t.Fatalf("Vault.status with a result that holds itself: %v, want the refusal", err)
	}
}

// depthBody is the word w inside levels lists: a body whose word is levels
// deep.
func depthBody(levels int) native.Value {
	v := native.NewList([]native.Value{native.NewWord("w")})
	for i := 1; i < levels; i++ {
		v = native.NewList([]native.Value{v})
	}
	return v
}

// Scry.deps and Debug.deps answer the names a body references, so a body
// nested past the bound, which the walk cannot read to its end, is refused:
// the names of the part it read are not the body's. One a level shallower is
// read whole. Debug's copy is built by Scry's constructor (debugSelf), so the
// two answer alike.
func TestSelfKnowledgeDepsDepth(t *testing.T) {
	r, _ := debugRegistry(t)
	for _, sk := range []selfKnowledge{
		{prefix: "scry", ns: "Scry", code: "scry_unknown_word"},
		debugSelf,
	} {
		n := sk.deps()
		// The body's own tokens are at the walk's first level, so a body
		// whose word is MaxValueDepth lists deep is read to its end.
		out, err := w4Handler(t, n, 0, r, native.NewList([]native.Value{depthBody(core.MaxValueDepth)}))
		if err != nil || len(out) != 1 || out[0].String() != "['w']" {
			t.Fatalf("%s.deps at the bound = %v, %v; want ['w']", sk.ns, out, err)
		}
		before := core.ValueDepthRefusals()
		out, err = w4Handler(t, n, 0, r, native.NewList([]native.Value{depthBody(core.MaxValueDepth + 1)}))
		if len(out) != 0 {
			t.Fatalf("%s.deps past the bound answered %v", sk.ns, out)
		}
		refusedOnce(t, sk.ns+".deps past the bound", err, before)
	}
}
