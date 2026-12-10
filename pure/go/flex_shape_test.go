package pure

import (
	"testing"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
)

// These tests pin the check-mode models behind the last five
// non-NUR runtime defers (runtime_defers.tsv, 2026-09-26):
//
//   - getIntKeyReturns hands a quoted list's LIVE word node back verbatim, so
//     the check pass re-steps it as the interpreter does (edge-quote-1.tsv
//     L28, edge-quote-3.tsv L56);
//   - a flex write records into the receiver's shape on the COMPILE pass too
//     (setFlexMapReturns), and a FlexList keeps an element-join shape its
//     writers extend and its index reads surface (flex.tsv L228/L230/L236).

func TestGetIntKeyReturnsLiveWordReSteps(t *testing.T) {
	r := opsReg(t)
	w := core.NewWord("add")
	out := getIntKeyReturns([]core.Value{core.NewInteger(0), listOf(w, core.NewInteger(1))}, r)
	if len(out) != 1 || !core.IsWord(&out[0]) || core.IsBareTypeNode(&out[0]) {
		t.Fatalf("a live word element comes back as the token itself: %v", out)
	}
	// A bare type node is a type literal — data, the carrier path.
	lit := core.NewTypeLiteral(core.TInteger)
	out = getIntKeyReturns([]core.Value{core.NewInteger(0), listOf(lit)}, r)
	if len(out) != 1 || !out[0].Carrier() {
		t.Fatalf("a type-literal element reads as a carrier, not a token: %v", out)
	}
}

// A shaped FlexList: `flex [...]` mints it; push / unshift / append / indexed
// set join into its element bound; an index read surfaces the join gradual.
func TestFlexListShapeWritersAndRead(t *testing.T) {
	r := opsReg(t)
	r.Check.Mode = true
	// flex over an empty concrete list mints a shaped FlexList.
	f := flexReturns([]core.Value{core.NewList([]core.Value{})}, r)[0]
	ss, ok := check.FlexListShapeOf(f)
	if !ok {
		t.Fatalf("flex [] mints a FlexList shape: %v", f)
	}
	// An empty join reads dynamic(Any).
	if out := getIntKeyReturns([]core.Value{core.NewInteger(0), f}, r); !core.IsDynamic(&out[0]) || !out[0].Parent().Equal(core.TAny) {
		t.Fatalf("an empty join reads dynamic(Any): %v", out)
	}
	m := core.NewOrderedMap()
	m.Set("x", core.NewInteger(1))
	FlexGrowReturns("push")([]core.Value{core.NewMap(m), f}, r)
	out := getIntKeyReturns([]core.Value{core.NewInteger(0), f}, r)
	if len(out) != 1 || !core.IsDynamic(&out[0]) || !out[0].Parent().ConformsTo(core.TFlexMap) {
		t.Fatalf("a pushed map reads back as a gradual FlexMap: %v", out)
	}
	// Indexed set and a concrete append join too.
	setFlexListReturns([]core.Value{core.NewInteger(0), core.NewInteger(5), f}, r)
	appendListReturns([]core.Value{listOf(core.NewString("s")), f}, r)
	if _, hit := ss.LookupVals(); !hit {
		t.Fatal("the writers keep a join")
	}
	// A computed append source widens the join to dynamic(Any).
	appendListReturns([]core.Value{core.NewCarrier(core.TList), f}, r)
	v, _ := ss.LookupVals()
	if !core.IsDynamic(&v) || !v.Parent().Equal(core.TAny) {
		t.Errorf("a computed append widens the element join to dynamic(Any): %v", v)
	}
	// A bare (unshaped) FlexList receiver: the writers are no-ops, the read
	// stays dynamic(Any).
	bare := core.NewCarrier(core.TFlexList)
	FlexGrowReturns("push")([]core.Value{core.NewInteger(1), bare}, r)
	if out := getIntKeyReturns([]core.Value{core.NewInteger(0), bare}, r); !core.IsDynamic(&out[0]) || !out[0].Parent().Equal(core.TAny) {
		t.Errorf("an unshaped FlexList reads dynamic(Any): %v", out)
	}
	// A typed list source keeps the D2 carrier (no shape).
	typed := core.NewTypedListWithElements(core.NewTypeLiteral(core.TInteger), []core.Value{core.NewInteger(1)})
	if _, ok := check.FlexListShapeOf(flexReturns([]core.Value{typed}, r)[0]); ok {
		t.Error("a typed list source keeps the bare, tagged carrier")
	}
}
