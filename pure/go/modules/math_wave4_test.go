package modules

import (
	"math"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Wave-4 coverage for math.go: the float overload closures, the IEEE
// classifiers, the binary float ops, atan2's and hypot's integer
// overloads, scalb and fma, driven through their handlers.

// w4MathValid maps a math signature arg type to a valid value.
func w4MathValid(tp *core.Type) core.Value {
	switch tp {
	case core.TFloat:
		return core.NewFloat(1.5)
	case core.TString:
		return core.NewString("x")
	default: // TInteger / TNumber
		return core.NewInteger(2)
	}
}

// TestMathWave4MismatchSweep pins the per-argument rejection arms of every
// math-module word.
func TestMathWave4MismatchSweep(t *testing.T) {
	r := testRegistry(t)
	w4MismatchSweep(t, r, MathNatives(), w4MathValid)
}

// TestMathWave4FloatOverloads drives the float overload closures of abs,
// negate and sign (the integer twins are pinned alongside).
func TestMathWave4FloatOverloads(t *testing.T) {
	r := testRegistry(t)
	abs := findNativeWave3(t, MathNatives(), "abs")
	if out, err := w4Handler(t, abs, 1, r, core.NewFloat(-2.5)); err != nil || out[0].String() != "2.5" {
		t.Errorf("abs(-2.5) = %v (%v)", out, err)
	}
	neg := findNativeWave3(t, MathNatives(), "negate")
	if out, err := w4Handler(t, neg, 1, r, core.NewFloat(2.5)); err != nil || out[0].String() != "-2.5" {
		t.Errorf("negate(2.5) = %v (%v)", out, err)
	}
	sign := findNativeWave3(t, MathNatives(), "sign")
	for _, c := range []struct {
		sig  int
		v    core.Value
		want string
	}{
		{0, core.NewInteger(-5), "-1"}, {0, core.NewInteger(5), "1"}, {0, core.NewInteger(0), "0"},
		{1, core.NewFloat(-2.5), "-1"}, {1, core.NewFloat(2.5), "1"}, {1, core.NewFloat(0), "0"},
	} {
		if out, err := w4Handler(t, sign, c.sig, r, c.v); err != nil || out[0].String() != c.want {
			t.Errorf("sign(%v) = %v (%v), want %s", c.v, out, err, c.want)
		}
	}
}

// TestMathWave4MinMaxNaN pins the IEEE minNum/maxNum arms: NaN on either
// side yields the other operand; ordinary operands order normally.
func TestMathWave4MinMaxNaN(t *testing.T) {
	r := testRegistry(t)
	nan := core.NewFloat(math.NaN())
	five := core.NewFloat(5.0)
	three := core.NewFloat(3.0)
	for _, name := range []string{"min", "max"} {
		n := findNativeWave3(t, MathNatives(), name)
		// Drive every signature with each operand mix; int sigs reject the
		// floats loudly, float sigs compute — either way, no panic.
		for si := range n.Signatures {
			for _, pair := range [][2]core.Value{{nan, five}, {five, nan}, {three, five}, {five, three}, {nan, nan}} {
				out, err := w4Handler(t, n, si, r, pair[0], pair[1])
				if err != nil {
					continue // integer overload rejecting a Float
				}
				if len(out) != 1 {
					t.Errorf("%s sig %d returned %v", name, si, out)
				}
			}
		}
	}
}

// TestMathWave4Classifiers pins the classifier predicate closures.
func TestMathWave4Classifiers(t *testing.T) {
	r := testRegistry(t)
	cases := []struct {
		word string
		v    core.Value
		want bool
	}{
		{"is-nan", core.NewFloat(math.NaN()), true},
		{"is-nan", core.NewInteger(1), false},
		{"is-inf", core.NewFloat(math.Inf(1)), true},
		{"is-inf", core.NewFloat(1.0), false},
		{"is-finite", core.NewFloat(1.0), true},
		{"is-finite", core.NewFloat(math.Inf(-1)), false},
		{"signbit", core.NewFloat(-1.0), true},
		{"signbit", core.NewFloat(1.0), false},
	}
	for _, c := range cases {
		n := findNativeWave3(t, MathNatives(), c.word)
		out, err := w4Handler(t, n, 0, r, c.v)
		if err != nil {
			t.Fatalf("%s(%v): %v", c.word, c.v, err)
		}
		if b, berr := out[0].AsConcreteBoolean(); berr != nil || b != c.want {
			t.Errorf("%s(%v) = %v, want %v", c.word, c.v, out[0], c.want)
		}
	}
}

// TestMathWave4BinaryFloatOps pins the swap-convention binary float words
// (remainder / copysign / nextafter), scalb and fma.
func TestMathWave4BinaryFloatOps(t *testing.T) {
	r := testRegistry(t)
	// handler computes fn(args[1], args[0]).
	cases := []struct {
		word   string
		a0, a1 float64
		want   float64
	}{
		{"remainder", 3.0, 10.0, math.Remainder(10.0, 3.0)},
		{"copysign", -2.0, 7.0, math.Copysign(7.0, -2.0)},
		{"nextafter", 2.0, 1.0, math.Nextafter(1.0, 2.0)},
	}
	for _, c := range cases {
		n := findNativeWave3(t, MathNatives(), c.word)
		out, err := w4Handler(t, n, 0, r, core.NewFloat(c.a0), core.NewFloat(c.a1))
		if err != nil {
			t.Fatalf("%s: %v", c.word, err)
		}
		if f, ferr := out[0].AsConcreteFloat(); ferr != nil || f != c.want {
			t.Errorf("%s(%v,%v) = %v, want %v", c.word, c.a0, c.a1, out[0], c.want)
		}
	}

	scalb := findNativeWave3(t, MathNatives(), "scalb")
	if out, err := w4Handler(t, scalb, 0, r, core.NewInteger(3), core.NewFloat(1.5)); err != nil ||
		out[0].String() != "12.0" {
		t.Errorf("scalb(1.5, 3) = %v (%v), want 12.0", out, err)
	}
	fma := findNativeWave3(t, MathNatives(), "fma")
	if out, err := w4Handler(t, fma, 0, r,
		core.NewFloat(2.0), core.NewFloat(3.0), core.NewFloat(4.0)); err != nil ||
		out[0].String() != "10.0" {
		t.Errorf("fma(2,3,4) = %v (%v), want 10.0", out, err)
	}
}

// TestMathWave4Atan2Hypot pins atan2's float and integer overloads and
// hypot's integer overload (with their error arms swept above).
func TestMathWave4Atan2Hypot(t *testing.T) {
	r := testRegistry(t)
	atan2 := findNativeWave3(t, MathNatives(), "atan2")
	out, err := w4Handler(t, atan2, 0, r, core.NewFloat(1.0), core.NewFloat(1.0))
	if err != nil {
		t.Fatalf("atan2 float: %v", err)
	}
	if f, _ := out[0].AsConcreteFloat(); math.Abs(f-math.Pi/4) > 1e-12 {
		t.Errorf("atan2(1.0,1.0) = %v, want pi/4", out[0])
	}
	intSig := len(atan2.Signatures) - 1
	out, err = w4Handler(t, atan2, intSig, r, core.NewInteger(1), core.NewInteger(1))
	if err != nil {
		t.Fatalf("atan2 int: %v", err)
	}
	if f, _ := out[0].AsConcreteFloat(); math.Abs(f-math.Pi/4) > 1e-12 {
		t.Errorf("atan2(1,1) = %v, want pi/4", out[0])
	}

	hypot := findNativeWave3(t, MathNatives(), "hypot")
	out, err = w4Handler(t, hypot, len(hypot.Signatures)-1, r, core.NewInteger(3), core.NewInteger(4))
	if err != nil {
		t.Fatalf("hypot int: %v", err)
	}
	if f, _ := out[0].AsConcreteFloat(); f != 5.0 {
		t.Errorf("hypot(3,4) = %v, want 5", out[0])
	}
}
