package pure

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The Boolean words' edge arms, moved here with the words from lang's
// listops_boolean_seam7_test.go (design/TEST-SEAMS.10.md).

func TestB3BooleanNonConcrete(t *testing.T) {
	// anyHandler: non-concrete -> false (OR identity).
	out, err := anyHandler([]core.Value{core.NewTypeLiteral(core.TList)}, nil, nil, nil)
	if err != nil || len(out) != 1 {
		t.Fatalf("any: unexpected %v / %v", out, err)
	}
	if b, _ := core.AsBoolean(out[0]); b {
		t.Fatalf("any(non-concrete) must be false, got %v", out[0])
	}
	// allHandler: non-concrete -> true (AND identity).
	out2, err := allHandler([]core.Value{core.NewTypeLiteral(core.TList)}, nil, nil, nil)
	if err != nil || len(out2) != 1 {
		t.Fatalf("all: unexpected %v / %v", out2, err)
	}
	if b, _ := core.AsBoolean(out2[0]); !b {
		t.Fatalf("all(non-concrete) must be true, got %v", out2[0])
	}
	// Positive pair: concrete lists reduce as expected.
	pos, _ := anyHandler([]core.Value{core.NewList([]core.Value{core.NewBoolean(false), core.NewBoolean(true)})}, nil, nil, nil)
	if b, _ := core.AsBoolean(pos[0]); !b {
		t.Fatalf("any([false true]) must be true")
	}
}

func TestB3OperandJoinArity(t *testing.T) {
	// operandJoinReturns with != 2 args -> Any carrier fallback.
	got := operandJoinReturns([]core.Value{core.NewInteger(1)}, nil)
	if len(got) != 1 || !got[0].Parent().ConformsTo(core.TAny) {
		t.Fatalf("operandJoin arity!=2 must yield an Any carrier, got %v", got)
	}
	// Positive pair: two operands join their carriers.
	got2 := operandJoinReturns([]core.Value{core.NewInteger(1), core.NewString("x")}, nil)
	if len(got2) != 1 {
		t.Fatalf("operandJoin(2) must yield one carrier, got %v", got2)
	}
}

// foldOrJoin answers the connective's own choice when both operands are
// concrete, and the join of the operands' carriers when it cannot choose:
// an operand that is not concrete, a handler that fails or answers other
// than one value, or other than two operands.
func TestFoldOrJoin(t *testing.T) {
	two, three, no := core.NewInteger(2), core.NewInteger(3), core.NewBoolean(false)
	fold := foldOrJoin(andHandler)

	// Both concrete: exactly the operand the handler selects.
	want, err := andHandler([]core.Value{two, no}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := fold([]core.Value{two, no}, nil)
	if len(got) != 1 || !core.IsConcrete(&got[0]) {
		t.Fatalf("fold of two concrete operands = %v, want one concrete value", got)
	}
	if same, err := core.ValuesEqualStrict(got[0], want[0]); err != nil || !same {
		t.Errorf("fold of two concrete operands = %v, want the handler's choice %v", got[0], want[0])
	}

	joined := func(name string, got []core.Value) {
		t.Helper()
		if len(got) != 1 || core.IsConcrete(&got[0]) || !got[0].Parent().Equal(core.TInteger) {
			t.Errorf("%s: %v, want the operands' join, an Integer carrier", name, got)
		}
	}
	joined("an operand that is not concrete", fold([]core.Value{core.NewCarrier(core.TInteger), three}, nil))
	fails := func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
		return nil, errors.New("no choice")
	}
	joined("a handler that fails", foldOrJoin(fails)([]core.Value{two, three}, nil))
	answersBoth := func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		return args, nil
	}
	joined("a handler that answers two values", foldOrJoin(answersBoth)([]core.Value{two, three}, nil))

	// Other than two operands: the Any carrier.
	if got := fold([]core.Value{two}, nil); len(got) != 1 || !got[0].Parent().ConformsTo(core.TAny) {
		t.Errorf("fold of one operand = %v, want an Any carrier", got)
	}
}
