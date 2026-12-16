package modules

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The subjects of the jp and jq queries, and the trees sp and xp mirror
// theirs into, are walked on the kernel's bound (core.ValueWalk): a
// subject nested past core.MaxValueDepth, or one that holds itself, stops
// the walk, and the kind refuses it (`evaluation_limit`). Before the count
// a subject that held itself ran the walk until the Go stack ran out,
// which ends the process (NUR535).

// depthNestList is the integer 1 inside levels lists: a value whose
// integer is levels deep.
func depthNestList(levels int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < levels; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// depthSelfList is a flex list that holds itself as its one element.
func depthSelfList() core.Value {
	self := core.NewFlexList(nil)
	fd, _ := core.AsFlexList(self)
	fd.Elems = append(fd.Elems, self)
	return self
}

// depthSelfMap is a flex map that holds itself under "self".
func depthSelfMap() core.Value {
	om := core.NewOrderedMap()
	self := core.NewFlexMap(om)
	om.Set("self", self)
	return self
}

// depthSelfXml is a flex element <a/> that holds itself as its one child;
// with attr, it carries the attribute k="v" as well.
func depthSelfXml(attr bool) core.Value {
	var am *core.OrderedMap
	if attr {
		am = core.NewOrderedMap()
		am.Set("k", core.NewString("v"))
	}
	self := core.NewFlexXml("a", am, nil)
	fd, _ := core.AsFlexXml(self)
	fd.Cren = append(fd.Cren, self)
	return self
}

// depthMapOf is the map {k: v}.
func depthMapOf(k string, v core.Value) core.Value {
	m := core.NewOrderedMap()
	m.Set(k, v)
	return core.NewMap(m)
}

// depthXmlChain is the element <a/> inside levels elements <a>…</a>.
func depthXmlChain(levels int) core.Value {
	v := core.NewXmlElement("a", nil, nil)
	for i := 0; i < levels; i++ {
		v = core.NewXmlElement("a", nil, []core.Value{v})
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

// depthRefused runs src, after the module's import, on a registry of its
// own where name holds the value flex answers (when name is not empty),
// and asserts the run is refused: the refusal of a value past the bound,
// as the engine raises it. (This registry has no drop: what a write into
// the flex value answers stays below the query's subject.)
func depthRefused(t *testing.T, name, flex, src string) {
	t.Helper()
	r := testRegistry(t)
	if name != "" {
		bindValue(t, r, name, flex)
	}
	_, err := runOn(t, r, mcovImp+src)
	if err == nil || (!core.IsValueTooDeep(err) && !strings.Contains(err.Error(), "evaluation_limit")) {
		t.Fatalf("%s\n: %v, want the refusal", src, err)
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
	for name, v := range map[string]core.Value{
		"a list a level past the bound": depthNestList(core.MaxValueDepth + 1),
		"a map that holds itself":       depthSelfMap(),
		"a list that holds itself":      depthSelfList(),
	} {
		before := core.ValueDepthRefusals()
		_, err := queryDoc(v, "lang_jq")
		refusedOnce(t, name, err, before)
	}
	for _, q := range []string{`m mini jq '.' {}`, `m mini jp '$.self' {}`} {
		depthRefused(t, "m", `flex {}`, `m set 'self' m  `+q)
	}
	out := mcovRun(t, testRegistry(t), mcovImp+`[] mini jq 'reduce range(0; 10000) as $i (1; [.])'`)
	res, err := core.AsList(out[len(out)-1])
	if err != nil || res.Len() != 1 {
		t.Fatalf("jq data that ends at the bound: %v", err)
	}
	// The data itself, not the marker a lenient conversion gives for data
	// past the bound.
	if got := res.Get(0); !got.Is(core.TList) {
		t.Fatalf("jq data that ends at the bound came back as %s", got.Parent().String())
	}
	depthRefused(t, "", "", `[] mini jq 'reduce range(0; 10001) as $i (1; [.])'`)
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
	for name, v := range map[string]core.Value{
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
	for name, v := range map[string]core.Value{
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
	depthRefused(t, "m", `flex {}`, `m set 'self' m  m mini sp 'count(//self)' {}`)
	depthRefused(t, "x", `flex <a/>`, `x append x  x mini xp 'count(//a)'`)
}
