package core

import "testing"

// SigTupleKey keys a signature's argument tuple as sigTupleEqual reads it:
// one tuple, one key, and two tuples, two keys.
func TestSigTupleKeyIsTheTuple(t *testing.T) {
	pat := func(v Value) *Value { return &v }
	sigs := []*Signature{
		{Args: []*Type{TInteger}},
		{Args: []*Type{TString}},
		{Args: []*Type{TInteger, TString}},
		{Args: []*Type{TString, TInteger}},
		{Params: []FnParam{{Type: TInteger, Pattern: pat(NewInteger(1))}}},
		{Params: []FnParam{{Type: TInteger, Pattern: pat(NewInteger(2))}}},
		{Params: []FnParam{{Type: TList, Pattern: pat(depthListType(3))}}},
		{Args: []*Type{}},
	}
	for i, a := range sigs {
		for j, b := range sigs {
			if same := SigTupleKey(a) == SigTupleKey(b); same != (i == j) || same != sigTupleEqual(a, b) {
				t.Errorf("signatures %d and %d: keys %q and %q, tuples equal %v",
					i, j, SigTupleKey(a), SigTupleKey(b), sigTupleEqual(a, b))
			}
		}
	}

	// Made apart, one tuple is one key: the positional constructor fields
	// and Params, a nil type and Any, a pattern and its copy.
	one := NewInteger(7)
	if SigTupleKey(&Signature{Args: []*Type{TInteger}, Patterns: map[int]Value{0: NewInteger(7)}}) !=
		SigTupleKey(&Signature{Params: []FnParam{{Type: TInteger, Pattern: &one}}}) {
		t.Error("one tuple, written two ways, is two keys")
	}
	if SigTupleKey(&Signature{Args: []*Type{nil}}) != SigTupleKey(&Signature{Args: []*Type{TAny}}) {
		t.Error("a position with no type is not keyed as Any")
	}
}

// A type with no ID is equal to itself alone, and so is its key; a pattern
// with no canon is equal to nothing, and is keyed by what it holds, so a
// signature keeps one key and shares it with no other.
func TestSigTupleKeyWithNoIDOrCanon(t *testing.T) {
	var adHoc, other Type
	if IDOf(&adHoc) != "" {
		t.Fatal("the zero type has an ID")
	}
	mine := &Signature{Args: []*Type{&adHoc}}
	if SigTupleKey(mine) != SigTupleKey(&Signature{Args: []*Type{&adHoc}}) {
		t.Error("a type with no ID is not keyed by its node")
	}
	if SigTupleKey(mine) == SigTupleKey(&Signature{Args: []*Type{&other}}) {
		t.Error("two types with no ID share a key")
	}

	deep := depthListType(MaxValueDepth + 1)
	otherDeep := depthNest(MaxValueDepth+1, NewTypeLiteral(TString), NewTypedList)
	withDeep := &Signature{Params: []FnParam{{Type: TList, Pattern: &deep}}}
	// A registration copies a word's signatures into a list placed anew
	// (upsert); the copy is the signature, and keeps its key.
	placed := *withDeep
	if SigTupleKey(withDeep) != SigTupleKey(&placed) {
		t.Error("a signature with a pattern too deep for a canon changes its key")
	}
	if SigTupleKey(withDeep) == SigTupleKey(&Signature{Params: []FnParam{{Type: TList, Pattern: &otherDeep}}}) {
		t.Error("two patterns with no canon share a key")
	}
}
