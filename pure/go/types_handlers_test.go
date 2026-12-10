package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The type words' handlers and ReturnsFns called directly, for the arms
// dispatch gates away from a program (a type literal where a concrete
// value is wanted, a carrier in the check pass). Moved here with the words
// from lang/go/native/type_wave3_test.go, which keeps the programs.

func TestW3TableHandlerRefusesANonRecord(t *testing.T) {
	if _, terr := tableHandler([]core.Value{core.NewInteger(5)}, nil, nil, nil); terr == nil ||
		!strings.Contains(terr.Error(), "must be a record type") {
		t.Errorf("table over non-record: got %v", terr)
	}
}

func TestW3EnumDirect(t *testing.T) {
	// Non-concrete arg (dispatch gates the literal away).
	if _, err := enumHandler([]core.Value{core.NewTypeLiteral(core.TList)}, nil, nil, nil); err == nil ||
		!strings.Contains(err.Error(), "concrete list") {
		t.Errorf("enum over List literal: got %v", err)
	}
	// enumReturns: concrete args fold to the real enum; a carrier falls
	// back to the bare TEnum carrier.
	out := enumReturns([]core.Value{core.NewList([]core.Value{core.NewAtom("a")})}, nil)
	if len(out) != 1 || !core.IsDisjunct(&out[0]) {
		t.Errorf("enumReturns concrete = %v, want an enum value", out)
	}
	out = enumReturns([]core.Value{core.NewCarrier(core.TList)}, nil)
	if len(out) != 1 || !out[0].Parent().Equal(core.TEnum) {
		t.Errorf("enumReturns carrier = %v, want TEnum carrier", out)
	}
}

func TestW3TypeofReturnsCarrier(t *testing.T) {
	r := opsReg(t)
	r.Check.Mode = true
	// A carrier arg keeps the bare Type carrier.
	out := typeofReturns([]core.Value{core.NewCarrier(core.TInteger)}, r)
	if len(out) != 1 || !out[0].Parent().Equal(core.TType) {
		t.Errorf("typeofReturns carrier = %v, want Type carrier", out)
	}
}

func TestW3GuardDirect(t *testing.T) {
	// Non-concrete condition.
	if _, err := guardHandler([]core.Value{core.NewInteger(1), core.NewTypeLiteral(core.TBoolean)}, nil, nil, nil); err == nil ||
		!strings.Contains(err.Error(), "condition must be Boolean") {
		t.Errorf("guard with Boolean literal: got %v", err)
	}
	// guardReturns: the join of value|None, and the empty-args arm.
	out := guardReturns([]core.Value{core.NewCarrier(core.TInteger), core.NewCarrier(core.TBoolean)}, nil)
	if len(out) != 1 {
		t.Fatalf("guardReturns = %v", out)
	}
	out = guardReturns(nil, nil)
	if len(out) != 1 || !out[0].Parent().Equal(core.TAny) {
		t.Errorf("guardReturns() = %v, want Any carrier", out)
	}
}

func TestW3TanyTallRefuseATypeLiteral(t *testing.T) {
	r := opsReg(t)
	if _, err := tanyHandler([]core.Value{core.NewTypeLiteral(core.TList)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "concrete list") {
		t.Errorf("tany over List literal: got %v", err)
	}
	if _, err := tallHandler([]core.Value{core.NewTypeLiteral(core.TList)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "concrete list") {
		t.Errorf("tall over List literal: got %v", err)
	}
}

func TestW3TypeAlgebraListFoldCarrier(t *testing.T) {
	r := opsReg(t)
	r.Check.Mode = true
	// A non-concrete arg keeps the declared dynamic(Any).
	fold := typeAlgebraListFold(tanyHandler)
	out := fold([]core.Value{core.NewCarrier(core.TList)}, r)
	if len(out) != 1 || !core.IsDynamic(&out[0]) {
		t.Errorf("typeAlgebraListFold carrier = %v, want dynamic Any", out)
	}
}

func TestW3MakeOptionalTypeNone(t *testing.T) {
	// A None field is left unchanged (the IsNoneShape arm).
	got, _ := makeOptionalType(core.NewTypeLiteral(core.TNone))
	if !core.IsNoneShape(got) {
		t.Errorf("makeOptionalType(None) = %v, want None", got)
	}
}

func TestW3ConvertToBigDecimalRefusesABase(t *testing.T) {
	// A base option is not supported for BigDecimal.
	if _, err := convertToBigDecimal(core.NewString("1"), "hex"); err == nil ||
		!strings.Contains(err.Error(), "not supported for BigDecimal") {
		t.Errorf("convertToBigDecimal base: got %v", err)
	}
}

func TestW3ConvertIdealRefusesAPopulatedTarget(t *testing.T) {
	// A populated first arg is rejected (dispatch requires a type literal
	// in the TypeArgs slot).
	r := opsReg(t)
	if _, err := convertIdealHandler([]core.Value{core.NewList(nil), core.NewInteger(1)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "must be a type literal") {
		t.Errorf("convertIdealHandler populated target: got %v", err)
	}
}

// A predicate RHS runs the function. Forward collection treats a Function
// token as a boundary, so the arm is pinned by a direct call.
func TestW3IsPredicateFunction(t *testing.T) {
	r := opsReg(t)
	// fn [[n:Integer] [Boolean] [n gt 0]]
	fnVal := fnParams(t, []core.FnParam{{Name: "n", Type: core.TInteger}}, []*core.Type{core.TBoolean}, "n gt 0")
	got, err := isHandler([]core.Value{fnVal, core.NewInteger(4)}, nil, nil, r)
	if err != nil || core.Canon(got) != `true` {
		t.Errorf("4 is positive = %v (%v), want true", core.Canon(got), err)
	}
	got, err = isHandler([]core.Value{fnVal, core.NewInteger(-4)}, nil, nil, r)
	if err != nil || core.Canon(got) != `false` {
		t.Errorf("-4 is positive = %v (%v), want false", core.Canon(got), err)
	}
}
