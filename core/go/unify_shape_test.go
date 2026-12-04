package core

import "testing"

// A check-mode carrier that carries a payload — a flex container's store
// shape, a code body's analysed effect — has no entries to read. Against a
// concrete pattern it unifies gradually to the carrier: the dispatch, or the
// word, reads the container when the program runs. Read as a map it was a
// nil map, and the check pass ended in an internal_error on `f (flex {a:1})`
// for f's parameter `x:{a:Integer}`; read as a list it had no members, and
// `f (flex [1])` for `x:[Integer]` was a no_signature where the program
// runs.
func TestUnifyShapedCarrierIsGradual(t *testing.T) {
	fields := NewOrderedMap()
	fields.Set("a", NewTypeLiteral(TInteger))
	mapPattern := NewMap(fields)
	listPattern := NewList([]Value{NewTypeLiteral(TInteger)})
	codeEffect := codeEffectCarrier()

	for _, tc := range []struct {
		name             string
		carrier, pattern Value
	}{
		{"flex map", NewStoreShapeCarrier(TFlexMap, 0), mapPattern},
		{"weak flex map", NewStoreShapeCarrier(TWeakFlexMap, 0), mapPattern},
		{"flex list", NewStoreShapeCarrier(TFlexList, 0), listPattern},
		{"code effect", codeEffect, listPattern},
	} {
		for _, pair := range [][2]Value{{tc.carrier, tc.pattern}, {tc.pattern, tc.carrier}} {
			got, err := UnifyExplainR(pair[0], pair[1], nil)
			if err != nil {
				t.Errorf("%s against the pattern: %v", tc.name, err)
				continue
			}
			if got.d != tc.carrier.d {
				t.Errorf("%s against the pattern unified to %v, want the carrier", tc.name, got)
			}
		}
	}

	// Two carriers: the left one, as the arm finds it.
	a, b := NewStoreShapeCarrier(TFlexMap, 0), NewStoreShapeCarrier(TFlexMap, 0)
	if got, err := UnifyExplainR(a, b, nil); err != nil || got.d != a.d {
		t.Errorf("two flex map carriers unified to %v, %v; want the left one", got, err)
	}
}

// codeEffectCarrier is the check pass's carrier for a quoted code element
// read out of a container: a list carrier whose payload is the body's
// analysed effect, not its members.
func codeEffectCarrier() Value {
	c := NewCarrier(TList)
	c.SetData(CodeEffectInfo{Out: []*Type{TInteger}, Analysed: true})
	return c
}

// The unifier's prepass rebuilds a list or a map with its members
// resolved, and leaves one whose payload is not members as it stands:
// rebuilt, the code-effect carrier was an empty concrete list.
func TestResolveWordsDeepLeavesAPayloadThatIsNotMembers(t *testing.T) {
	for _, v := range []Value{codeEffectCarrier(), NewValueRaw(TMap, CodeEffectInfo{Analysed: true})} {
		if got := ResolveWordsDeep(v); got.d != v.d {
			t.Errorf("%v was rebuilt as %v", v, got)
		}
	}
	list := ResolveWordsDeep(NewList([]Value{NewWord("Integer")}))
	if l, err := AsList(list); err != nil || l.Len() != 1 {
		t.Errorf("a list was not rebuilt: %v", list)
	} else if e := l.Get(0); !e.Equal(TInteger) {
		t.Errorf("a list's word member was not resolved: %v", list)
	}
	fields := NewOrderedMap()
	fields.Set("a", NewWord("Integer"))
	m := ResolveWordsDeep(NewMap(fields))
	if mm, err := AsMap(m); err != nil {
		t.Errorf("a map was not rebuilt: %v", m)
	} else if a, _ := mm.Get("a"); !a.Equal(TInteger) {
		t.Errorf("a map's word member was not resolved: %v", m)
	}
}

// The gradual arm is a carrier's, and only within its family: a carrier
// of one family against the other's pattern fails, and a concrete flex
// container is still read member by member.
func TestUnifyShapedCarrierKeepsTheFamily(t *testing.T) {
	fields := NewOrderedMap()
	fields.Set("a", NewTypeLiteral(TInteger))
	mapPattern := NewMap(fields)
	listPattern := NewList([]Value{NewTypeLiteral(TInteger)})

	if _, err := UnifyExplainR(NewStoreShapeCarrier(TFlexMap, 0), listPattern, nil); err == nil {
		t.Error("a flex map carrier met a list pattern")
	}
	if _, err := UnifyExplainR(NewStoreShapeCarrier(TFlexList, 0), mapPattern, nil); err == nil {
		t.Error("a flex list carrier met a map pattern")
	}

	other := NewOrderedMap()
	other.Set("b", NewInteger(1))
	if _, err := UnifyExplainR(NewValueRaw(TFlexMap, MapPayload{M: other}), mapPattern, nil); err == nil {
		t.Error("a flex map without the key met {a:Integer}")
	}
	has := NewOrderedMap()
	has.Set("a", NewInteger(1))
	if got, err := UnifyExplainR(NewValueRaw(TFlexMap, MapPayload{M: has}), mapPattern, nil); err != nil || got.String() != "{a:1}" {
		t.Errorf("a flex map with the key unified to %v, %v; want {a:1}", got, err)
	}
	if _, err := UnifyExplainR(NewFlexList([]Value{NewString("s")}), listPattern, nil); err == nil {
		t.Error("a flex list of a string met [Integer]")
	}
	if got, err := UnifyExplainR(NewFlexList([]Value{NewInteger(1)}), listPattern, nil); err != nil || got.String() != "[1]" {
		t.Errorf("a flex list of an integer unified to %v, %v; want [1]", got, err)
	}
}
