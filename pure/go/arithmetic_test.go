package pure

import (
	"math"
	"math/big"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"

	"github.com/cockroachdb/apd/v3"
)

// The arithmetic words' check-mode mirrors and their helpers, at the guard
// arms a full check pass cannot reach, so the mirrors stay total under any
// caller (design/TEST-SEAMS.10.md). They moved here from lang/go/native
// with the code they test, under the names they had there.

func TestReturnsDivModNonZeroDelegates(t *testing.T) {
	r := mirrorReg(t)
	out := returnsDivMod("division by zero")([]core.Value{core.NewInteger(2), core.NewInteger(10)}, r)
	if len(out) != 1 || !out[0].Parent().Equal(core.TInteger) {
		t.Errorf("non-zero divisor residual = %v, want Integer carrier", out)
	}
}

func TestCheckBigFloatMixGuards(t *testing.T) {
	r := mirrorReg(t)
	// Bare type nodes are excluded (numLeaf would misclassify a literal).
	checkBigFloatMix(r, []core.Value{core.NewTypeLiteral(core.TFloat), core.NewTypeLiteral(core.TBigInteger)})
	if len(r.Check.Diagnostics) != 0 {
		t.Errorf("type-literal operands wrongly flagged: %+v", r.Check.Diagnostics)
	}
}

func TestIsStaticZeroIntDivisorBigDecimalGuard(t *testing.T) {
	// A BigDecimal-typed value whose payload is not a decimal (defensive
	// seam — the sealed-payload rules make this a hand-built shape only)
	// answers false rather than claiming a zero divisor.
	v := core.ValueOf(&core.Datum{Parent: core.TBigDecimal, Data: core.IntPayload{N: 0}})
	if isStaticZeroIntDivisor(v) {
		t.Error("non-decimal payload wrongly classified as a zero divisor")
	}
}

func TestSeam7DecimalContextNilRegistry(t *testing.T) {
	// A nil registry (or nil Contexts) yields the package default context.
	if decimalContext(nil) == nil {
		t.Fatal("decimalContext(nil) must return the default context")
	}
	r := opsReg(t)
	if decimalContext(r) == nil {
		t.Fatal("decimalContext(r) must return a context")
	}
}

func TestSeam7IsStaticZeroIntDivisor(t *testing.T) {
	// Non-concrete → false.
	if isStaticZeroIntDivisor(core.NewCarrier(core.TInteger)) {
		t.Fatal("carrier must not be a static zero divisor")
	}
	// A broken BigInteger (Parent claims BigInteger, integer payload) hits
	// the AsBigInteger-failure return.
	badBig := core.NewInteger(1)
	badBig.SetParent(core.TBigInteger)
	if isStaticZeroIntDivisor(badBig) {
		t.Fatal("broken bigint must fall through to false")
	}
	// A real zero Integer is a static zero divisor; a non-zero is not.
	if !isStaticZeroIntDivisor(core.NewInteger(0)) {
		t.Fatal("0 must be a static zero divisor")
	}
	if isStaticZeroIntDivisor(core.NewInteger(5)) {
		t.Fatal("5 must not be a static zero divisor")
	}
}

func TestB3WithDecimalBadBody(t *testing.T) {
	r := opsReg(t)
	// Body is not a concrete list -> type error.
	if _, err := withDecimalHandler([]core.Value{core.NewMap(core.NewOrderedMap()), core.NewInteger(1)}, nil, nil, r); err == nil {
		t.Fatalf("with-decimal: expected body-not-a-list error")
	}
}

// The integer-fault mirrors: on the top-level straight line of a check
// pass, two concrete Integers whose op faults at run time are a diagnostic
// with the run's code and detail; the residual is the base model's either
// way, and outside a check pass nothing is flagged.
func TestIntFaultMirrors(t *testing.T) {
	divRF := returnsIntFaultOn(returnsDivMod("division by zero"), "div", divIntFault)
	cases := []struct {
		rf     core.ReturnsFunc
		b, a   int64 // b op a: args are (a, b), as the stack holds them
		detail string
	}{
		{returnsIntArithChecked("add", addIntFault), math.MaxInt64, 1, "integer overflow in add"},
		{returnsIntArithChecked("add", addIntFault), 2, 1, ""},
		{returnsIntArithChecked("sub", subIntFault), math.MinInt64, 1, "integer overflow in sub"},
		{returnsIntArithChecked("sub", subIntFault), 2, 1, ""},
		{returnsIntArithChecked("mul", mulIntFault), math.MaxInt64, 2, "integer overflow in mul"},
		{returnsIntArithChecked("mul", mulIntFault), 3, 2, ""},
		{returnsIntArithChecked("pow", powIntFault), 2, -1, "pow: negative exponent -1"},
		{returnsIntArithChecked("pow", powIntFault), 2, 64, "integer overflow in pow"},
		{returnsIntArithChecked("pow", powIntFault), 2, 3, ""},
		{divRF, math.MinInt64, -1, "integer overflow in div"},
		{divRF, 10, 2, ""},
	}
	for _, c := range cases {
		args := []core.Value{core.NewInteger(c.a), core.NewInteger(c.b)}
		if out := c.rf(args, opsReg(t)); len(out) != 1 {
			t.Errorf("%d op %d outside a check pass: residual %v", c.b, c.a, out)
		}
		r := mirrorReg(t)
		out := c.rf(args, r)
		if len(out) != 1 {
			t.Errorf("%d op %d: residual %v, want the base model's one carrier", c.b, c.a, out)
		}
		switch d := r.Check.Diagnostics; {
		case c.detail == "" && len(d) != 0:
			t.Errorf("%d op %d: flagged %+v, want nothing", c.b, c.a, d)
		case c.detail != "" && (len(d) != 1 || !strings.HasPrefix(d[0].Detail, c.detail)):
			t.Errorf("%d op %d: flagged %+v, want %q", c.b, c.a, d, c.detail)
		}
	}
}

// A static zero divisor of an exact leaf is a certain raise: flagged on
// the top-level straight line, and no residual.
func TestReturnsDivModZeroDivisor(t *testing.T) {
	r := mirrorReg(t)
	out := returnsDivMod("division by zero")([]core.Value{core.NewInteger(0), core.NewInteger(10)}, r)
	if out != nil {
		t.Errorf("residual %v, want none: the raise is certain", out)
	}
	if d := r.Check.Diagnostics; len(d) != 1 || d[0].Detail != "division by zero" {
		t.Errorf("flagged %+v, want the division by zero", d)
	}
}

// A Big leaf mixed with a binary Float always raises, so the check pass
// flags it with the run's detail.
func TestCheckBigFloatMixFlags(t *testing.T) {
	r := mirrorReg(t)
	checkBigFloatMix(r, []core.Value{core.NewFloat(1.5), core.NewBigInteger(big.NewInt(2))})
	if d := r.Check.Diagnostics; len(d) != 1 {
		t.Errorf("flagged %+v, want the one mix", d)
	}
}

// The exact Big leaves are zero divisors at zero; any other value is not
// one.
func TestIsStaticZeroIntDivisorBigLeaves(t *testing.T) {
	for _, c := range []struct {
		v    core.Value
		want bool
	}{
		{core.NewBigInteger(big.NewInt(0)), true},
		{core.NewBigInteger(big.NewInt(3)), false},
		{core.NewBigDecimal(apd.New(0, 0)), true},
		{core.NewBigDecimal(apd.New(25, -1)), false},
		{core.NewString("0"), false},
	} {
		if got := isStaticZeroIntDivisor(c.v); got != c.want {
			t.Errorf("isStaticZeroIntDivisor(%v) = %v, want %v", c.v, got, c.want)
		}
	}
}

// Square-and-multiply overflows on the squaring as well as on the product.
func TestCheckedPowIntSquareOverflow(t *testing.T) {
	if _, ok := checkedPowInt(1<<32, 2); ok {
		t.Error("(2^32)^2 overflows on the squaring")
	}
}

// An error the body of with-decimal raises is its answer, as an Error
// value; the decimal context the block set is gone after it.
func TestWithDecimalBody(t *testing.T) {
	r := opsReg(t)
	for src, want := range map[string]string{
		`with-decimal {precision: 5} [0d1.0 div 0d3.0]`: "0d0.33333",
		`with-decimal {precision: 5} [1 div 0]`:         "division by zero",
	} {
		program, err := parser.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		out, err := core.NewTop(r).Run(program)
		if err != nil || len(out) != 1 || !strings.Contains(out[0].String(), want) {
			t.Errorf("%s = %v, %v; want %s", src, out, err, want)
		}
	}
	if decimalContext(r) != decimal128 {
		t.Error("the block's context outlives it")
	}
}

// The builders of the math words: each takes every Number leaf, and the
// apd-backed ones compute a Big argument exactly in the decimal context.
func TestMathBuilders(t *testing.T) {
	r := opsReg(t)
	call := func(nf core.NativeFunc, sig int, arg core.Value) (core.Value, error) {
		t.Helper()
		out, err := nf.Signatures[sig].Impl.(*core.GoImpl).Handler([]core.Value{arg}, nil, nil, r)
		if err != nil {
			return core.Value{}, err
		}
		return out[0], nil
	}
	want := func(name string, v core.Value, err error, text string) {
		t.Helper()
		if err != nil || v.String() != text {
			t.Errorf("%s = %v, %v; want %s", name, v, err, text)
		}
	}
	four := core.NewBigInteger(big.NewInt(4))

	sqrt := ApdUnaryNative("t-sqrt", math.Sqrt, (*apd.Context).Sqrt)
	v, err := call(sqrt, 0, core.NewInteger(4))
	want("t-sqrt 4", v, err, "2.0")
	v, err = call(sqrt, 2, four)
	want("t-sqrt 0d4", v, err, "0d2."+strings.Repeat("0", 33)) // decimal128: 34 digits
	if _, err := call(sqrt, 2, core.NewBigInteger(big.NewInt(-4))); err == nil || !strings.Contains(err.Error(), "t-sqrt") {
		t.Errorf("t-sqrt -0d4: %v, want the math_error", err)
	}

	ceil := RoundToIntegralNative("t-ceil", math.Ceil, apd.RoundCeiling)
	v, err = call(ceil, 0, core.NewInteger(2))
	want("t-ceil 2", v, err, "2")
	v, err = call(ceil, 1, core.NewFloat(2.5))
	want("t-ceil 2.5", v, err, "3")
	if _, err := call(ceil, 1, core.NewCarrier(core.TFloat)); err == nil {
		t.Error("t-ceil of a Float with no value: want the refusal")
	}
	v, err = call(ceil, 3, core.NewBigDecimal(apd.New(25, -1)))
	want("t-ceil 0d2.5", v, err, "0d3")

	sin := FloatUnaryBigNative("t-sin", math.Sin)
	v, err = call(sin, 2, core.NewBigInteger(big.NewInt(0)))
	want("t-sin 0d0", v, err, "0.0")
}
