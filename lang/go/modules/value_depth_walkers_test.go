package modules

// The modules' own recursive walkers of a value count its depth on the
// kernel's bound (core.ValueWalk): Debug.sizeof and the shape census, the
// TUI's focus order, the formatter's doc and tree, the subjects of the jp /
// jq / sp / xp queries, a tensor's nested lists and its list view, a
// grammar's declarative maps, the check pass's fold test for a pure parser,
// and a vault backend's result. Each meets a value nested past
// core.MaxValueDepth, or one that holds itself, and stops: a word whose
// answer is the walk refuses it (`evaluation_limit`), and a test that
// answers a yes or a no answers the careful way. Before the count a value
// that holds itself ran each walk until the Go stack ran out, which ends
// the process (NUR535).

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/formatter"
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

// depthSelfXml is a flex element <a/> that holds itself as its one child;
// with attr, it carries the attribute k="v" as well.
func depthSelfXml(attr bool) native.Value {
	var am *native.OrderedMap
	if attr {
		am = native.NewOrderedMap()
		am.Set("k", native.NewString("v"))
	}
	self := core.NewFlexXml("a", am, nil)
	fd, _ := native.AsFlexXml(self)
	fd.Cren = append(fd.Cren, self)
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

// depthDocChain is the doc leaf inside levels group docs, each the body of
// the one above it.
func depthDocChain(levels int, leaf native.Value) native.Value {
	v := leaf
	for i := 0; i < levels; i++ {
		m := native.NewOrderedMap()
		m.Set("fmt", native.NewString("group"))
		m.Set("body", v)
		v = native.NewMap(m)
	}
	return v
}

// Fmt.render reads a doc a body or a part at a time: a doc that ends at the
// bound renders; one a level deeper, a concat whose parts list is past it,
// a body that is a list that holds itself, and a doc that holds itself are
// refused.
func TestFmtRenderDepth(t *testing.T) {
	render := func(doc native.Value) ([]native.Value, error) {
		return renderDocHandler([]native.Value{native.NewInteger(80), doc}, nil, nil, nil)
	}
	out, err := render(depthDocChain(core.MaxValueDepth, native.NewString("x")))
	if err != nil || len(out) != 1 || out[0].String() != "'x'" {
		t.Fatalf("a doc that ends at the bound: %v, %v", out, err)
	}
	concat := native.NewOrderedMap()
	concat.Set("fmt", native.NewString("concat"))
	concat.Set("parts", native.NewList([]native.Value{native.NewString("x")}))
	selfDoc := native.NewOrderedMap()
	selfDoc.Set("fmt", native.NewString("group"))
	self := native.NewFlexMap(selfDoc)
	selfDoc.Set("body", self)
	for name, doc := range map[string]native.Value{
		"a doc a level past the bound":            depthDocChain(core.MaxValueDepth+1, native.NewString("x")),
		"a concat whose parts are past it":        depthDocChain(core.MaxValueDepth, native.NewMap(concat)),
		"a body that is a list that holds itself": depthDocChain(1, depthSelfList()),
		"a doc that holds itself":                 self,
	} {
		before := core.ValueDepthRefusals()
		_, err := render(doc)
		refusedOnce(t, name, err, before)
	}
	// A body that is no doc is an error that names it.
	if _, err := render(depthDocChain(1, native.NewInteger(5))); err == nil || !strings.Contains(err.Error(), "got 5") {
		t.Fatalf("a body that is no doc: %v", err)
	}
}

// depthNodeChain is a chain of n format-tree nodes, each the one child of
// the one above it.
func depthNodeChain(n int) *formatter.Node {
	node := &formatter.Node{Text: "leaf"}
	for i := 1; i < n; i++ {
		node = &formatter.Node{Children: []*formatter.Node{node}}
	}
	return node
}

// Fmt.tree builds its value a node at a time, and a node's children list is
// a level below its map: a chain of 5000 nodes ends, with the last node's
// children list, 9999 levels down and is built; 5001 would end past the
// bound and is refused, at the children list of the last node or, from a
// walk a level down already, at its map. Source nested that deep is
// refused by the word.
func TestFmtTreeDepth(t *testing.T) {
	var w core.ValueWalk
	if v := nodeToValue(&w, depthNodeChain(5000)); w.Over() || !native.IsConcrete(&v) {
		t.Fatal("a chain of 5000 nodes is built")
	}
	for _, levels := range []int{0, 1} {
		var w core.ValueWalk
		for i := 0; i < levels; i++ {
			w.Enter()
		}
		before := core.ValueDepthRefusals()
		nodeToValue(&w, depthNodeChain(5001))
		if !w.Over() || core.ValueDepthRefusals()-before != 1 {
			t.Fatalf("a chain of 5001 nodes from %d levels down: over %v", levels, w.Over())
		}
	}
	src := native.NewString(strings.Repeat("[", 6000) + strings.Repeat("]", 6000))
	before := core.ValueDepthRefusals()
	_, err := fmtTreeHandler([]native.Value{src}, nil, nil, nil)
	refusedOnce(t, "Fmt.tree of source nested 6000 deep", err, before)
	out, err := fmtTreeHandler([]native.Value{native.NewString("[[1]]")}, nil, nil, nil)
	if err != nil || len(out) != 1 {
		t.Fatalf("Fmt.tree of shallow source: %v, %v", out, err)
	}
}

// The query subjects of jp and jq are converted a member at a time: a
// subject that ends at the bound is queried; one a level deeper, and one
// that holds itself, are refused. A jq filter that builds data past the
// bound has its result refused.
func TestQuerySubjectDepth(t *testing.T) {
	if _, err := queryDoc(depthNestList(core.MaxValueDepth), "lang_jq"); err != nil {
		t.Fatalf("a subject that ends at the bound: %v", err)
	}
	for name, v := range map[string]native.Value{
		"a list a level past the bound": depthNestList(core.MaxValueDepth + 1),
		"a map that holds itself":       depthSelfMap(),
		"a list that holds itself":      depthSelfList(),
	} {
		before := core.ValueDepthRefusals()
		_, err := queryDoc(v, "lang_jq")
		refusedOnce(t, name, err, before)
	}
	r := pcovReg(t)
	for _, q := range []string{`m mini jq '.' {}`, `m mini jp '$.self' {}`} {
		depthRefused(t, `import "boru:minilang" def m (flex {}) m set 'self' m drop `+q)
	}
	out := pcovRun(t, r, `import "boru:minilang" [] mini jq 'reduce range(0; 10000) as $i (1; [.])'`)
	res, err := native.AsList(out[len(out)-1])
	if err != nil || res.Len() != 1 {
		t.Fatalf("jq data that ends at the bound: %v", err)
	}
	// The data itself, not the marker a lenient conversion gives for data
	// past the bound.
	if got := res.Get(0); !got.Is(native.TList) {
		t.Fatalf("jq data that ends at the bound came back as %s", got.Parent().String())
	}
	depthRefused(t, `import "boru:minilang" [] mini jq 'reduce range(0; 10001) as $i (1; [.])'`)
}

// depthXmlChain is the element <a/> inside levels elements <a>…</a>.
func depthXmlChain(levels int) native.Value {
	v := core.NewXmlElement("a", nil, nil)
	for i := 0; i < levels; i++ {
		v = core.NewXmlElement("a", nil, []native.Value{v})
	}
	return v
}

// sp and xp mirror their subject into a tree a member, an element, an
// attribute or a child at a time: a subject that ends at the bound is
// queried; one a level deeper, and one that holds itself — through a map,
// a list, an element's children or its attributes, or a scalar's text — is
// refused.
func TestStructurePathDepth(t *testing.T) {
	var w core.ValueWalk
	if buildSpTree(&w, depthNestList(core.MaxValueDepth)); w.Over() {
		t.Fatal("sp: a subject that ends at the bound is mirrored")
	}
	w = core.ValueWalk{}
	if buildXpTree(&w, depthXmlChain(core.MaxValueDepth)); w.Over() {
		t.Fatal("xp: a document that ends at the bound is mirrored")
	}
	for name, v := range map[string]native.Value{
		"a list a level past the bound": depthNestList(core.MaxValueDepth + 1),
		"a map that holds itself":       depthSelfMap(),
		"a list that holds itself":      depthSelfList(),
		"an element that holds itself":  depthMapOf("x", depthSelfXml(false)),
	} {
		var w core.ValueWalk
		before := core.ValueDepthRefusals()
		buildSpTree(&w, v)
		if !w.Over() || core.ValueDepthRefusals()-before != 1 {
			t.Fatalf("sp: %s: over %v", name, w.Over())
		}
	}
	for name, v := range map[string]native.Value{
		"a document a level past the bound":            depthXmlChain(core.MaxValueDepth + 1),
		"an element that holds itself":                 depthSelfXml(false),
		"an element with attributes that holds itself": depthSelfXml(true),
	} {
		var w core.ValueWalk
		before := core.ValueDepthRefusals()
		buildXpTree(&w, v)
		if !w.Over() || core.ValueDepthRefusals()-before != 1 {
			t.Fatalf("xp: %s: over %v", name, w.Over())
		}
	}
	depthRefused(t, `import "boru:minilang" def m (flex {}) m set 'self' m drop m mini sp 'count(//self)' {}`)
	depthRefused(t, `import "boru:minilang" def x (flex <a/>) x append x drop x mini xp 'count(//a)'`)
}

// make Tensor reads nested lists a sub-tensor at a time, and a leaf's
// numbers a level below it: lists that end at the bound make a tensor of
// that rank; lists a level or two deeper, and a list that holds itself,
// are refused. The list view of a tensor holds its numbers as deep as its
// rank: a rank at the bound converts; a rank past it is refused, and
// convert raises the refusal as it is.
func TestTensorDepth(t *testing.T) {
	shape, _, err := flattenNested(depthNestList(core.MaxValueDepth))
	if err != nil || len(shape) != core.MaxValueDepth {
		t.Fatalf("lists that end at the bound: rank %d, %v", len(shape), err)
	}
	for name, v := range map[string]native.Value{
		"numbers a level past the bound": depthNestList(core.MaxValueDepth + 1),
		"lists past the bound":           depthNestList(core.MaxValueDepth + 2),
		"a list that holds itself":       depthSelfList(),
	} {
		before := core.ValueDepthRefusals()
		_, _, err := flattenNested(v)
		refusedOnce(t, name, err, before)
	}
	r := pcovReg(t)
	tt := MintTensorTypes(r)
	ones := func(n int) []int {
		s := make([]int, n)
		for i := range s {
			s[i] = 1
		}
		return s
	}
	view, err := (tensorFormatBehavior{}).ToList(tensorValue(tt.Tensor, TensorData{Shape: ones(core.MaxValueDepth), Data: []float64{5}}))
	if err != nil || !native.IsConcrete(&view) {
		t.Fatalf("the view of a tensor ranked at the bound: %v", err)
	}
	for _, rank := range []int{core.MaxValueDepth + 1, core.MaxValueDepth + 2} {
		before := core.ValueDepthRefusals()
		_, err := (tensorFormatBehavior{}).ToList(tensorValue(tt.Tensor, TensorData{Shape: ones(rank), Data: []float64{5}}))
		refusedOnce(t, "the view of a tensor ranked past the bound", err, before)
	}
	depthRefused(t, `import "boru:matrix-util" def l (flex []) push l l drop make MatrixUtil.Tensor l`)
	err = pcovErr(t, r, `import "boru:matrix-util" def ones (each [drop 1] (range 0 10001))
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
