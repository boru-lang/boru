package pure

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Tests for the list mutators in listops.go: push, pop, unshift and shift,
// over a List (answering a new List) and over a FlexList (changing it in
// place). Most moved here from lang/go/native with the words.

func TestListMutatorAnswers(t *testing.T) {
	wantAnswers(t, opsReg(t), [][2]string{
		{`push 3 [1 2]`, `[1 2 3]`},
		{`unshift 0 [1 2]`, `[0 1 2]`},
		{`pop [1 2]`, `[1] 2`},
		{`shift [1 2]`, `[2] 1`},
		{`pop []`, `ERROR:pop: cannot pop from empty list`},
		{`shift []`, `ERROR:shift: cannot shift from empty list`},
		{`pop (flex [])`, `ERROR:pop: cannot pop from empty list`},
		{`shift (flex [])`, `ERROR:shift: cannot shift from empty list`},
		{`push 1 [:Integer]`, `[1]`},
		{`unshift 1 [:Integer]`, `[1]`},
	})
}

// Over a FlexList each word changes the list itself and answers it (pop
// and shift the element they took as well).
func TestFlexListMutators(t *testing.T) {
	r := opsReg(t)
	flex := core.NewFlexList([]core.Value{core.NewInteger(1), core.NewInteger(2)})
	elems := func() string {
		fd, _ := core.AsFlexList(flex)
		return core.Canon(fd.Elems)
	}
	steps := []struct {
		name string
		run  func() ([]core.Value, error)
		want string
	}{
		{"push", func() ([]core.Value, error) {
			return pushFlexHandler([]core.Value{core.NewInteger(3), flex}, nil, nil, r)
		}, "1 2 3"},
		{"unshift", func() ([]core.Value, error) {
			return unshiftFlexHandler([]core.Value{core.NewInteger(0), flex}, nil, nil, r)
		}, "0 1 2 3"},
		{"pop", func() ([]core.Value, error) { return popFlexHandler([]core.Value{flex}, nil, nil, r) }, "0 1 2"},
		{"shift", func() ([]core.Value, error) { return shiftFlexHandler([]core.Value{flex}, nil, nil, r) }, "1 2"},
	}
	for _, s := range steps {
		out, err := s.run()
		if err != nil || len(out) == 0 || core.IDOf(&out[0]) != core.IDOf(&flex) {
			t.Fatalf("%s: %v, %v; want the flex list itself", s.name, out, err)
		}
		if got := elems(); got != s.want {
			t.Errorf("after %s the flex list holds %s, want %s", s.name, got, s.want)
		}
	}
}

// A grow copies the element it stores. Into a List, a value with flex
// inside is snapshot to its plain shape (core.AdoptIntoNode); an empty
// FlexList has no concrete backing slice, so the snapshot fails, and the
// failure is the word's.
func TestPushUnshiftAdoptError(t *testing.T) {
	r := opsReg(t)
	lst := listOf(core.NewInteger(1))
	emptyFlex := core.NewFlexList(nil)
	if _, err := pushHandler([]core.Value{emptyFlex, lst}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "push") {
		t.Fatalf("push: expected AdoptIntoNode error, got %v", err)
	}
	if _, err := unshiftHandler([]core.Value{emptyFlex, lst}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "unshift") {
		t.Fatalf("unshift: expected AdoptIntoNode error, got %v", err)
	}
	// Positive pair: pushing a plain element works.
	out, err := pushHandler([]core.Value{core.NewInteger(9), lst}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("push positive: unexpected %v / %v", out, err)
	}
	// Into a list tagged [:Integer], an element that does not conform is
	// refused before it is copied.
	tagged := typedOver(listOf(core.NewInteger(1)), core.NewTypeLiteral(core.TInteger))
	if _, err := pushHandler([]core.Value{core.NewString("x"), tagged}, nil, nil, r); err == nil {
		t.Error("push of a String into a [:Integer] list: want the refusal")
	}
	if _, err := unshiftHandler([]core.Value{core.NewString("x"), tagged}, nil, nil, r); err == nil {
		t.Error("unshift of a String into a [:Integer] list: want the refusal")
	}
}

func TestFlexReceiverErrors(t *testing.T) {
	r := opsReg(t)
	notFlex := listOf(core.NewInteger(1))
	elem := core.NewInteger(9)
	for name, run := range map[string]func() ([]core.Value, error){
		"push":    func() ([]core.Value, error) { return pushFlexHandler([]core.Value{elem, notFlex}, nil, nil, r) },
		"pop":     func() ([]core.Value, error) { return popFlexHandler([]core.Value{notFlex}, nil, nil, r) },
		"unshift": func() ([]core.Value, error) { return unshiftFlexHandler([]core.Value{elem, notFlex}, nil, nil, r) },
		"shift":   func() ([]core.Value, error) { return shiftFlexHandler([]core.Value{notFlex}, nil, nil, r) },
	} {
		_, err := run()
		if err == nil || !strings.Contains(err.Error(), "expected a FlexList") {
			t.Errorf("%s: expected FlexList receiver error, got %v", name, err)
		}
		wantCode(t, name+" over a List", err, name+"_error", name)
	}
}

// Into a FlexList a plain element is copied into flex (core.AdoptIntoFlex):
// a list holding an empty list cannot be, and the failure is the word's.
// An element that does not conform to a typed flex list's tag is refused
// before.
func TestFlexAdoptError(t *testing.T) {
	r := opsReg(t)
	badElem := listOf(core.NewList(nil))
	if _, err := pushFlexHandler([]core.Value{badElem, core.NewFlexList([]core.Value{core.NewInteger(1)})}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "push") {
		t.Fatalf("pushFlex: expected AdoptIntoFlex error, got %v", err)
	}
	if _, err := unshiftFlexHandler([]core.Value{badElem, core.NewFlexList([]core.Value{core.NewInteger(1)})}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "unshift") {
		t.Fatalf("unshiftFlex: expected AdoptIntoFlex error, got %v", err)
	}
	ints := core.NewTypeLiteral(core.TInteger)
	for name, run := range map[string]func(core.Value) ([]core.Value, error){
		"push": func(l core.Value) ([]core.Value, error) {
			return pushFlexHandler([]core.Value{core.NewString("x"), l}, nil, nil, r)
		},
		"unshift": func(l core.Value) ([]core.Value, error) {
			return unshiftFlexHandler([]core.Value{core.NewString("x"), l}, nil, nil, r)
		},
	} {
		typed := typedOver(core.NewFlexList([]core.Value{core.NewInteger(1)}), ints)
		if _, err := run(typed); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s of a String into a [:Integer] flex list: %v; want the refusal", name, err)
		}
	}
}

// A write copies the value it stores: into a flex container a plain value is
// copied in (core.AdoptIntoFlex), and into a plain one any flex inside is
// copied out (core.AdoptIntoNode). A value nested past the depth bound is
// refused there as every walk refuses it — evaluation_limit, naming the word
// (CopyRefusal; lang/spec/edge-containers-2.tsv) — and one at the bound is
// stored.
func TestTheListWritesRefuseAValuePastTheBound(t *testing.T) {
	r := opsReg(t)
	writes := []struct {
		name, word string
		run        func(v core.Value) ([]core.Value, error)
	}{
		{"push into a list", "push", func(v core.Value) ([]core.Value, error) {
			return pushHandler([]core.Value{v, core.NewList(nil)}, nil, nil, r)
		}},
		{"unshift into a list", "unshift", func(v core.Value) ([]core.Value, error) {
			return unshiftHandler([]core.Value{v, core.NewList(nil)}, nil, nil, r)
		}},
		{"push into a flex list", "push", func(v core.Value) ([]core.Value, error) {
			return pushFlexHandler([]core.Value{v, core.NewFlexList(nil)}, nil, nil, r)
		}},
		{"unshift into a flex list", "unshift", func(v core.Value) ([]core.Value, error) {
			return unshiftFlexHandler([]core.Value{v, core.NewFlexList(nil)}, nil, nil, r)
		}},
	}
	at, past := depthList(core.MaxValueDepth), depthList(core.MaxValueDepth+1)
	for _, w := range writes {
		if out, err := w.run(at); err != nil || len(out) != 1 {
			t.Errorf("%s at the bound: %v, %v; want the container", w.name, out, err)
		}
		out, err := w.run(past)
		var be *core.BoruError
		if !core.IsValueTooDeep(err) || !errors.As(err, &be) || be.Src != w.word {
			t.Errorf("%s one past the bound: %v, %v; want evaluation_limit naming %s", w.name, out, err, w.word)
		}
	}
}

func TestListEdgeElemReturns(t *testing.T) {
	r := opsReg(t)
	popNarrow := listEdgeElemReturns(true)
	shiftNarrow := listEdgeElemReturns(false)

	// Wrong arity → fallback.
	if got := popNarrow(nil, r); len(got) != 2 || !got[1].Parent().ConformsTo(core.TAny) {
		t.Fatalf("pop narrow arity fallback: %v", got)
	}
	// Non-concrete arg → fallback.
	if got := popNarrow([]core.Value{core.NewTypeLiteral(core.TList)}, r); !got[1].Parent().ConformsTo(core.TAny) {
		t.Fatalf("pop narrow non-concrete fallback: %v", got)
	}
	// Empty list → fallback.
	if got := popNarrow([]core.Value{core.NewList(nil)}, r); !got[1].Parent().ConformsTo(core.TAny) {
		t.Fatalf("pop narrow empty fallback: %v", got)
	}
	// Undefined edge element → fallback.
	u := core.NewInteger(1)
	core.SetUndefined(&u, true)
	if got := popNarrow([]core.Value{listOf(u)}, r); !got[1].Parent().ConformsTo(core.TAny) {
		t.Fatalf("pop narrow undefined fallback: %v", got)
	}
	// Any-typed edge element → fallback.
	if got := shiftNarrow([]core.Value{listOf(core.NewDynamicCarrier(core.TAny))}, r); !got[1].Parent().ConformsTo(core.TAny) {
		t.Fatalf("shift narrow Any fallback: %v", got)
	}
	// Dynamic (but typed) edge element propagates its gradual claim.
	got := popNarrow([]core.Value{listOf(core.NewDynamicCarrier(core.TInteger))}, r)
	if !got[1].Parent().ConformsTo(core.TInteger) || !core.IsDynamic(&got[1]) {
		t.Fatalf("pop narrow dynamic element: %v dyn=%v", got[1].Parent(), core.IsDynamic(&got[1]))
	}
	// Concrete edge element narrows to its type: the last for pop, the
	// first for shift.
	mixed := listOf(core.NewString("a"), core.NewInteger(9))
	if got := popNarrow([]core.Value{mixed}, r); !got[1].Parent().ConformsTo(core.TInteger) {
		t.Fatalf("pop narrow concrete element: %v", got[1].Parent())
	}
	if got := shiftNarrow([]core.Value{mixed}, r); !got[1].Parent().ConformsTo(core.TString) {
		t.Fatalf("shift narrow concrete element: %v", got[1].Parent())
	}
}

// In check mode a grow of a plain [:T] list reports an element that cannot
// conform, and its residual keeps the tag; over any other operand count it
// is the List carrier.
func TestPlainListGrowReturns(t *testing.T) {
	r := mirrorReg(t)
	ints := core.NewTypeLiteral(core.TInteger)
	tagged := typedOver(listOf(core.NewInteger(1)), ints)
	for _, word := range []string{"push", "unshift"} {
		before := typeErrors(r)
		out := plainListGrowReturns(word)([]core.Value{core.NewString("x"), tagged}, r)
		if typeErrors(r) != before+1 {
			t.Errorf("%s of a String into a [:Integer] list: no type_error reported", word)
		}
		if elem, ok := out[0].ElemConstraint(); len(out) != 1 || !ok || !core.ValuesEqual(elem, ints) {
			t.Errorf("%s's residual = %v; want the tag kept", word, out)
		}
		if out := plainListGrowReturns(word)([]core.Value{tagged}, r); len(out) != 1 || !out[0].Parent().Equal(core.TList) || core.IsConcrete(&out[0]) {
			t.Errorf("%s over one operand = %v; want the List carrier", word, out)
		}
	}
}
