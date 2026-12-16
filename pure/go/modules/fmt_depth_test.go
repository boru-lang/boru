package modules

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/pure/go/formatter"
)

// depthDocChain is the doc leaf inside levels group docs, each the body of
// the one above it.
func depthDocChain(levels int, leaf core.Value) core.Value {
	v := leaf
	for i := 0; i < levels; i++ {
		m := core.NewOrderedMap()
		m.Set("fmt", core.NewString("group"))
		m.Set("body", v)
		v = core.NewMap(m)
	}
	return v
}

// Fmt.render reads a doc a body or a part at a time: a doc that ends at the
// bound renders; one a level deeper, a concat whose parts list is past it,
// a body that is a list that holds itself, and a doc that holds itself are
// refused.
func TestFmtRenderDepth(t *testing.T) {
	render := func(doc core.Value) ([]core.Value, error) {
		return renderDocHandler([]core.Value{core.NewInteger(80), doc}, nil, nil, nil)
	}
	out, err := render(depthDocChain(core.MaxValueDepth, core.NewString("x")))
	if err != nil || len(out) != 1 || out[0].String() != "'x'" {
		t.Fatalf("a doc that ends at the bound: %v, %v", out, err)
	}
	concat := core.NewOrderedMap()
	concat.Set("fmt", core.NewString("concat"))
	concat.Set("parts", core.NewList([]core.Value{core.NewString("x")}))
	selfDoc := core.NewOrderedMap()
	selfDoc.Set("fmt", core.NewString("group"))
	self := core.NewFlexMap(selfDoc)
	selfDoc.Set("body", self)
	for name, doc := range map[string]core.Value{
		"a doc a level past the bound":            depthDocChain(core.MaxValueDepth+1, core.NewString("x")),
		"a concat whose parts are past it":        depthDocChain(core.MaxValueDepth, core.NewMap(concat)),
		"a body that is a list that holds itself": depthDocChain(1, depthSelfList()),
		"a doc that holds itself":                 self,
	} {
		before := core.ValueDepthRefusals()
		_, err := render(doc)
		refusedOnce(t, name, err, before)
	}
	// A body that is no doc is an error that names it.
	if _, err := render(depthDocChain(1, core.NewInteger(5))); err == nil || !strings.Contains(err.Error(), "got 5") {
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
	if v := nodeToValue(&w, depthNodeChain(5000)); w.Over() || !core.IsConcrete(&v) {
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
	src := core.NewString(strings.Repeat("[", 6000) + strings.Repeat("]", 6000))
	before := core.ValueDepthRefusals()
	_, err := fmtTreeHandler([]core.Value{src}, nil, nil, nil)
	refusedOnce(t, "Fmt.tree of source nested 6000 deep", err, before)
	out, err := fmtTreeHandler([]core.Value{core.NewString("[[1]]")}, nil, nil, nil)
	if err != nil || len(out) != 1 {
		t.Fatalf("Fmt.tree of shallow source: %v, %v", out, err)
	}
}
