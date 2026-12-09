package core

import (
	"math/rand/v2"
	"reflect"
	"sort"
	"testing"
)

// A word's signatures are put in order a registration at a time: each is
// placed after every signature already placed that it does not sort before
// (placeOrder). These tests hold that to what a stable sort of the whole
// list gives.

// randomSigs returns n signatures of up to three arguments over a few
// types and patterns, each told apart by the array of its Returns.
func randomSigs(rng *rand.Rand, n int) []Signature {
	types := []*Type{TAny, TScalar, TNumber, TInteger, TFloat, TString, TBoolean, TAtom, TList, TMap}
	pats := []Value{NewInteger(1), NewInteger(2), NewString("a"), NewAtom("x"), NewBoolean(true)}
	sigs := make([]Signature, n)
	for i := range sigs {
		k := rng.IntN(4)
		s := Signature{Args: make([]*Type, k), Returns: make([]*Type, 1), BarrierPos: rng.IntN(k + 1)}
		for j := range s.Args {
			s.Args[j] = types[rng.IntN(len(types))]
			if rng.IntN(4) == 0 {
				if s.Patterns == nil {
					s.Patterns = map[int]Value{}
				}
				s.Patterns[j] = pats[rng.IntN(len(pats))]
			}
		}
		s.CoreDefault = rng.IntN(8) == 0
		NormalizeSig(&s)
		sigs[i] = s
	}
	return sigs
}

// identities returns what tells each signature apart.
func identities(sigs []Signature) []**Type {
	out := make([]**Type, len(sigs))
	for i := range sigs {
		out[i] = &sigs[i].Returns[0]
	}
	return out
}

func stableSorted(sigs []Signature) []Signature {
	out := append([]Signature(nil), sigs...)
	sort.SliceStable(out, func(i, j int) bool { return CompareSignatures(&out[i], &out[j]) < 0 })
	return out
}

func TestPlacementIsAStableSort(t *testing.T) {
	rng := rand.New(rand.NewPCG(8, 13))
	for trial := range 300 {
		all := randomSigs(rng, rng.IntN(40))
		want := identities(stableSorted(all))

		inPlace := append([]Signature(nil), all...)
		orderInPlace(inPlace)
		if got := identities(inPlace); !reflect.DeepEqual(got, want) {
			t.Fatalf("trial %d: orderInPlace is not the stable sort", trial)
		}

		rank := RankSignatures(all)
		byRank := make([]Signature, len(rank))
		for k, i := range rank {
			byRank[k] = all[i]
		}
		if got := identities(byRank); !reflect.DeepEqual(got, want) {
			t.Fatalf("trial %d: RankSignatures is not the stable sort", trial)
		}

		// A list built in parts: a list in order, then the rest placed
		// into it, is the list the whole set sorts to. Neither part is
		// written.
		m := 0
		if len(all) > 0 {
			m = rng.IntN(len(all) + 1)
		}
		sorted, rest := stableSorted(all[:m]), all[m:]
		sortedIDs, restIDs := identities(sorted), identities(rest)
		if got := identities(placeSignatures(sorted, rest)); !reflect.DeepEqual(got, want) {
			t.Fatalf("trial %d: placing %d into %d is not the stable sort", trial, len(rest), m)
		}
		if !reflect.DeepEqual(identities(sorted), sortedIDs) || !reflect.DeepEqual(identities(rest), restIDs) {
			t.Fatalf("trial %d: placeSignatures wrote its arguments", trial)
		}
	}
}

func TestOrderInPlaceFollowsCycles(t *testing.T) {
	arity := func(n int) Signature {
		return Signature{Args: make([]*Type, n), Returns: []*Type{TAny}}
	}
	for _, c := range []struct {
		name string
		in   []int
	}{
		{"empty", nil},
		{"one", []int{1}},
		{"a swap", []int{1, 2}},
		{"a swap and a fixed point", []int{1, 2, 3}},
		{"a three-cycle", []int{2, 1, 3}},
		{"two cycles", []int{1, 3, 2, 4}},
	} {
		sigs := make([]Signature, len(c.in))
		for i, n := range c.in {
			sigs[i] = arity(n)
			for j := range sigs[i].Args {
				sigs[i].Args[j] = TAny
			}
		}
		SortSignatures(sigs)
		for i := 1; i < len(sigs); i++ {
			if sigs[i-1].TotalArgs() < sigs[i].TotalArgs() {
				t.Fatalf("%s: more arguments sort first: %d before %d", c.name, sigs[i-1].TotalArgs(), sigs[i].TotalArgs())
			}
		}
		if len(sigs) != len(c.in) {
			t.Fatalf("%s: the list keeps its length", c.name)
		}
	}
}

func TestSameSlot(t *testing.T) {
	plain := Signature{Args: []*Type{TInteger}}
	other := Signature{Args: []*Type{TString}}
	pat := Signature{Args: []*Type{TInteger}, Patterns: map[int]Value{0: NewInteger(1)}}
	for _, s := range []*Signature{&plain, &other, &pat} {
		NormalizeSig(s)
	}
	if !sameSlot(&plain, &plain, 0) {
		t.Fatal("one type and no pattern is the same slot")
	}
	if sameSlot(&plain, &other, 0) {
		t.Fatal("two types are not the same slot")
	}
	if sameSlot(&pat, &plain, 0) || sameSlot(&plain, &pat, 0) || sameSlot(&pat, &pat, 0) {
		t.Fatal("a slot with a pattern is compared, not skipped")
	}
	if CompareSignatures(&pat, &plain) >= 0 || CompareSignatures(&plain, &pat) <= 0 {
		t.Fatal("a pattern sorts before its type")
	}
}

// sameSlot's premise: a bare type node compares level with itself, so a
// slot both signatures declare with the same type and no pattern decides
// nothing.
func TestSameTypeSlotsTie(t *testing.T) {
	r := newTestRegistry(t)
	if _, err := r.DefineEnum("TieColor", NewAtom("red"), NewAtom("green")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DefineMemberType("TieEven", TInteger, func(v Value) bool {
		n, err := AsInteger(v)
		return err == nil && n%2 == 0
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DefineType("TieRecord", NewMap(NewOrderedMap())); err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, table := range []*TypeTable{Builtin, r.Types} {
		for _, ty := range table.byID {
			c, err := CompareValues(NewTypeLiteral(ty), NewTypeLiteral(ty))
			if err == nil && c != 0 {
				t.Fatalf("%s orders %d against itself", ty.String(), c)
			}
			checked++
		}
	}
	if checked < 50 {
		t.Fatalf("the builtin nodes and the minted ones are checked: %d", checked)
	}
}

func TestNormalizeLegacySigPatterns(t *testing.T) {
	empty := Signature{Args: []*Type{TInteger}, Patterns: map[int]Value{}}
	NormalizeSig(&empty)
	if empty.Patterns != nil || empty.Params[0].Pattern != nil {
		t.Fatal("a signature with no pattern holds none")
	}

	pats := map[int]Value{1: NewInteger(7)}
	kept := Signature{Args: []*Type{TString, TInteger}, Patterns: pats}
	NormalizeSig(&kept)
	if reflect.ValueOf(kept.Patterns).UnsafePointer() != reflect.ValueOf(pats).UnsafePointer() {
		t.Fatal("patterns that are all in range stay the author's map")
	}
	if kept.Params[0].Pattern != nil || kept.Params[1].Pattern == nil {
		t.Fatal("each position's pattern is its parameter's")
	}
	if n, err := AsInteger(*kept.Params[1].Pattern); err != nil || n != 7 {
		t.Fatalf("the parameter holds the pattern's value, got %d (%v)", n, err)
	}

	stray := map[int]Value{0: NewInteger(1), 4: NewInteger(9)}
	trimmed := Signature{Args: []*Type{TInteger}, Patterns: stray}
	NormalizeSig(&trimmed)
	if len(trimmed.Patterns) != 1 || len(stray) != 2 {
		t.Fatalf("a pattern past the last argument is dropped from a new mirror, and the author's map is kept: %v, %v",
			trimmed.Patterns, stray)
	}
	if _, ok := trimmed.Patterns[4]; ok {
		t.Fatal("the mirror holds no pattern past the last argument")
	}
	NormalizeSig(&trimmed)
	if len(trimmed.Patterns) != 1 || trimmed.Params[0].Pattern == nil {
		t.Fatal("normalizing again changes nothing")
	}
}
