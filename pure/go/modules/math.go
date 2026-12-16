package modules

import (
	"math"
	"math/big"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"

	"github.com/cockroachdb/apd/v3"
)

// buildMath builds the "boru:math-util" native module. It registers the
// Go-implemented math words into an isolated sub-registry and returns a
// ModuleDesc with a "math" export containing FnDef wrappers for each word.
//
// After import, words are accessed via dot notation: MathUtil.sin, MathUtil.abs, etc.
//
// The basic arithmetic operations (add, sub, mul, div, mod, pow) remain
// built-in and do not require this module.
func buildMath(parent *core.Registry) (core.ModuleDesc, error) {
	// The module's Go words live in an isolated home registry.
	return pure.BuildNative(parent, "boru:math-util", "MathUtil", MathNatives(), mathExportMap)
}

// mathExportMap builds MathUtil's exports over the module's home.
func mathExportMap(subReg *core.Registry) *core.OrderedMap {
	// Build the export map with FnDef wrappers. The wrappers declare the
	// Number facade; the inner natives carry the per-leaf Integer/Float
	// overloads that dispatch actually consults.
	exports := core.NewOrderedMap()

	// Unary operations: [Number] -> [Number]
	for _, name := range []string{
		"abs", "negate", "sign",
		"ceil", "floor", "round", "round-even", "trunc",
		"sqrt", "cbrt", "exp", "log", "log2", "log10", "logb",
		"sin", "cos", "tan", "asin", "acos", "atan",
	} {
		exports.Set(name, pure.WrapTyped(name, subReg, core.TNumber, core.TNumber))
	}

	// Binary operations: [Number, Number] -> [Number]
	for _, name := range []string{"min", "max", "atan2", "hypot", "remainder", "copysign", "nextafter", "scalb"} {
		exports.Set(name, pure.WrapTyped(name, subReg, core.TNumber, core.TNumber, core.TNumber))
	}

	// Ternary operations: [Number, Number, Number] -> [Number]
	exports.Set("fma", pure.WrapTyped("fma", subReg, core.TNumber, core.TNumber, core.TNumber, core.TNumber))

	// IEEE-754 classifier predicates: [Number] -> [Boolean].
	for _, name := range []string{"is-nan", "is-inf", "is-finite", "signbit"} {
		exports.Set(name, pure.WrapTyped(name, subReg, core.TBoolean, core.TNumber))
	}

	// Constants: [] -> [Float]
	exports.Set("pi", pure.WrapTyped("math-pi", subReg, core.TFloat))
	exports.Set("e", pure.WrapTyped("math-e", subReg, core.TFloat))

	return exports
}

// MathNatives returns the NativeFunc slice of the math module's
// Go-implemented words.
func MathNatives() []core.NativeFunc {
	out := []core.NativeFunc{
		// abs: integer or decimal -> matching numeric.
		{
			Name: "abs",

			Signatures: []core.Signature{
				{
					Args: []*core.Type{core.TInteger},
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						v, err := args[0].AsConcreteInteger()
						if err != nil {
							return nil, err
						}
						if v < 0 {
							v = -v
						}
						return []core.Value{core.NewInteger(v)}, nil
					}),
					Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
				},
				{
					Args: []*core.Type{core.TFloat},
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						d, err := args[0].AsConcreteFloat()
						if err != nil {
							return nil, err
						}
						return []core.Value{core.NewFloat(math.Abs(d))}, nil
					}),
					Returns: []*core.Type{core.TFloat}, BarrierPos: -1,
				},
			},
		},
		// negate: integer or decimal.
		{
			Name: "negate",

			Signatures: []core.Signature{
				{
					Args: []*core.Type{core.TInteger},
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						v, err := args[0].AsConcreteInteger()
						if err != nil {
							return nil, err
						}
						return []core.Value{core.NewInteger(-v)}, nil
					}),
					Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
				},
				{
					Args: []*core.Type{core.TFloat},
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						d, err := args[0].AsConcreteFloat()
						if err != nil {
							return nil, err
						}
						return []core.Value{core.NewFloat(-d)}, nil
					}),
					Returns: []*core.Type{core.TFloat}, BarrierPos: -1,
				},
			},
		},
		// sign: integer or decimal -> integer (-1/0/1).
		{
			Name: "sign",

			Signatures: []core.Signature{
				{
					Args: []*core.Type{core.TInteger},
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						v, err := args[0].AsConcreteInteger()
						if err != nil {
							return nil, err
						}
						switch {
						case v < 0:
							return []core.Value{core.NewInteger(-1)}, nil
						case v > 0:
							return []core.Value{core.NewInteger(1)}, nil
						default:
							return []core.Value{core.NewInteger(0)}, nil
						}
					}),
					Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
				},
				{
					Args: []*core.Type{core.TFloat},
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						v, err := args[0].AsConcreteFloat()
						if err != nil {
							return nil, err
						}
						switch {
						case v < 0:
							return []core.Value{core.NewInteger(-1)}, nil
						case v > 0:
							return []core.Value{core.NewInteger(1)}, nil
						default:
							return []core.Value{core.NewInteger(0)}, nil
						}
					}),
					Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
				},
			},
		},
		// min / max — built from the BinaryIntOpNative + BinaryNumOpNative
		// pair so each word carries an integer overload and a decimal
		// overload, matching the historical RegisterBinaryIntOp +
		// RegisterBinaryNumOp split.
		// min / max ignore NaN (IEEE-2008 minNum/maxNum): if one operand
		// is NaN the other is returned, so the result is order-independent
		// (`min nan 5` and `min 5 nan` both give 5). Only when BOTH are
		// NaN is the result NaN. This treats NaN as "missing", which suits
		// a data/query language; see design/IEEE-754-COMPLIANCE.8.md.
		mergeBinaryNumNatives("min",
			core.BinaryIntOpNative("min", func(a, b int64) (int64, error) {
				if a < b {
					return a, nil
				}
				return b, nil
			}),
			core.BinaryNumOpNative("min", func(a, b float64) (float64, error) {
				if math.IsNaN(a) {
					return b, nil
				}
				if math.IsNaN(b) {
					return a, nil
				}
				if a < b {
					return a, nil
				}
				return b, nil
			}),
		),
		mergeBinaryNumNatives("max",
			core.BinaryIntOpNative("max", func(a, b int64) (int64, error) {
				if a > b {
					return a, nil
				}
				return b, nil
			}),
			core.BinaryNumOpNative("max", func(a, b float64) (float64, error) {
				if math.IsNaN(a) {
					return b, nil
				}
				if math.IsNaN(b) {
					return a, nil
				}
				if a > b {
					return a, nil
				}
				return b, nil
			}),
		),
		// ceil/floor/round/round-even/trunc over the whole Number family:
		// Float -> Integer (the historical form), Integer/BigInteger are
		// identity, BigDecimal rounds to an integral BigDecimal under the
		// word's apd mode. `round` rounds halves away from zero;
		// `round-even` rounds halves to even (IEEE-754 roundTiesToEven,
		// the default rounding mode).
		pure.RoundToIntegralNative("ceil", math.Ceil, apd.RoundCeiling),
		pure.RoundToIntegralNative("floor", math.Floor, apd.RoundFloor),
		pure.RoundToIntegralNative("round", math.Round, apd.RoundHalfUp),
		pure.RoundToIntegralNative("round-even", math.RoundToEven, apd.RoundHalfEven),
		pure.RoundToIntegralNative("trunc", math.Trunc, apd.RoundDown),
	}

	// Unary numeric words. Integer/Float arguments stay on the Float
	// path (unchanged); a Big argument is routed per the word's exactness.
	//
	// apd-backed group — sqrt/cbrt/exp/log(ln)/log10: a Big argument is
	// computed EXACTLY to the active decimal context and returns a
	// BigDecimal (apd implements all five). math.Log is natural log, so
	// `log` pairs with apd's Ln.
	for _, p := range []struct {
		name    string
		floatFn func(float64) float64
		apdFn   func(c *apd.Context, d, x *apd.Decimal) (apd.Condition, error)
	}{
		{"sqrt", math.Sqrt, (*apd.Context).Sqrt},
		{"cbrt", math.Cbrt, (*apd.Context).Cbrt},
		{"exp", math.Exp, (*apd.Context).Exp},
		{"log", math.Log, (*apd.Context).Ln},
		{"log10", math.Log10, (*apd.Context).Log10},
	} {
		out = append(out, pure.ApdUnaryNative(p.name, p.floatFn, p.apdFn))
	}

	// Float-only group — trig + log2/logb: apd has no exact form, so a
	// Big argument is accepted via the lossy AsFloatApprox projection and
	// the result is a Float.
	for _, p := range []struct {
		name string
		fn   func(float64) float64
	}{
		{"log2", math.Log2},
		{"sin", math.Sin},
		{"cos", math.Cos},
		{"tan", math.Tan},
		{"asin", math.Asin},
		{"acos", math.Acos},
		{"atan", math.Atan},
		{"logb", math.Logb}, // IEEE: the unbiased radix-2 exponent of |x|
	} {
		out = append(out, pure.FloatUnaryBigNative(p.name, p.fn))
	}

	// atan2: standard binary-num overloads + an integer-integer overload.
	out = append(out, atan2Native())
	// hypot: same shape as atan2.
	out = append(out, hypotNative())

	// IEEE-754 classifier predicates: [Number] -> Boolean. Integers are
	// always finite (never NaN/Inf), so the Integer arg yields the
	// constant answer (is-finite → true, the rest → false / sign).
	out = append(out,
		classifierNative("is-nan", func(f float64) bool { return math.IsNaN(f) }),
		classifierNative("is-inf", func(f float64) bool { return math.IsInf(f, 0) }),
		classifierNative("is-finite", func(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }),
		classifierNative("signbit", math.Signbit),
	)

	// IEEE-754 binary float ops. Each computes fn(args[1], args[0]), as
	// `sub` computes args[1] - args[0], so the infix form reads naturally
	// (`a remainder b` = remainder of a by b, `a copysign b` = |a| with the
	// sign of b). `remainder` is the IEEE round-to-nearest remainder —
	// distinct from `mod` (truncated fmod).
	out = append(out,
		binaryFloatNative("remainder", math.Remainder),
		binaryFloatNative("copysign", math.Copysign),
		binaryFloatNative("nextafter", math.Nextafter),
	)

	// scalb: `x scalb n` = x * 2^n (math.Ldexp). n is the forward operand
	// (args[0]) and x the one below it (args[1]); n is truncated toward
	// zero and held to ±scalbLimit (scalbExponent).
	out = append(out, core.NativeFunc{
		Name: "scalb",

		Signatures: []core.Signature{{
			Args: []*core.Type{core.TNumber, core.TNumber},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				n, _ := core.AsNumber(args[0])
				x, _ := core.AsNumber(args[1])
				exp, ok := scalbExponent(n)
				if !ok {
					return []core.Value{core.NewFloat(math.NaN())}, nil
				}
				return []core.Value{core.NewFloat(math.Ldexp(x, exp))}, nil
			}),
			Returns: []*core.Type{core.TFloat}, BarrierPos: -1,
		}},
	})

	// fma: fused multiply-add, `fma a b c` = a*b + c computed with a
	// single rounding (math.FMA). Forward form is canonical: args are
	// taken in written order, so a*b is the product and c the addend.
	out = append(out, core.NativeFunc{
		Name: "fma",

		Signatures: []core.Signature{{
			Args: []*core.Type{core.TNumber, core.TNumber, core.TNumber},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				a, _ := core.AsNumber(args[0])
				b, _ := core.AsNumber(args[1])
				c, _ := core.AsNumber(args[2])
				return []core.Value{core.NewFloat(math.FMA(a, b, c))}, nil
			}),
			Returns: []*core.Type{core.TFloat}, BarrierPos: -1,
		}},
	})

	// Math constants — zero-arg stack-only.
	out = append(out, core.NativeFunc{
		Name: "math-pi",

		Signatures: []core.Signature{{
			Args: []*core.Type{},
			Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				return []core.Value{core.NewFloat(math.Pi)}, nil
			}),
			Returns: []*core.Type{core.TFloat}, BarrierPos: 0,
		}},
	})
	out = append(out, core.NativeFunc{
		Name: "math-e",

		Signatures: []core.Signature{{
			Args: []*core.Type{},
			Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				return []core.Value{core.NewFloat(math.E)}, nil
			}),
			Returns: []*core.Type{core.TFloat}, BarrierPos: 0,
		}},
	})

	// BigInteger / BigDecimal coverage for the unary sign words and the
	// binary min / max, so those math-util words are TOTAL over the whole
	// Number family (they previously covered only Integer / Float, so a
	// Big argument was an uncalled_function). These APPEND signatures to
	// the words built above (RegisterNativeFunc merges by name).
	out = append(out, bigUnarySignNatives()...)
	out = append(out, bigMinMaxNative("min", false), bigMinMaxNative("max", true))

	return out
}

// bigUnarySignNatives adds the exact BigInteger / BigDecimal overloads to
// abs / negate / sign. abs and negate return the same Big type; sign
// returns an Integer (-1 / 0 / 1), matching the Integer / Float forms.
func bigUnarySignNatives() []core.NativeFunc {
	bigIntSig := func(fn func(*big.Int) core.Value) core.Signature {
		return core.Signature{
			Args: []*core.Type{core.TBigInteger},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				n, err := core.AsBigInteger(args[0])
				if err != nil {
					return nil, err
				}
				return []core.Value{fn(n)}, nil
			}),
			BarrierPos: -1,
		}
	}
	bigDecSig := func(fn func(*apd.Decimal) core.Value) core.Signature {
		return core.Signature{
			Args: []*core.Type{core.TBigDecimal},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				d, err := core.AsBigDecimal(args[0])
				if err != nil {
					return nil, err
				}
				return []core.Value{fn(d)}, nil
			}),
			BarrierPos: -1,
		}
	}
	withRet := func(s core.Signature, ret *core.Type) core.Signature {
		s.Returns = []*core.Type{ret}
		return s
	}
	return []core.NativeFunc{
		{Name: "abs", Signatures: []core.Signature{
			withRet(bigIntSig(func(n *big.Int) core.Value { return core.NewBigInteger(new(big.Int).Abs(n)) }), core.TBigInteger),
			withRet(bigDecSig(func(d *apd.Decimal) core.Value { return core.NewBigDecimal(new(apd.Decimal).Abs(d)) }), core.TBigDecimal),
		}},
		{Name: "negate", Signatures: []core.Signature{
			withRet(bigIntSig(func(n *big.Int) core.Value { return core.NewBigInteger(new(big.Int).Neg(n)) }), core.TBigInteger),
			withRet(bigDecSig(func(d *apd.Decimal) core.Value { return core.NewBigDecimal(new(apd.Decimal).Neg(d)) }), core.TBigDecimal),
		}},
		{Name: "sign", Signatures: []core.Signature{
			withRet(bigIntSig(func(n *big.Int) core.Value { return core.NewInteger(int64(n.Sign())) }), core.TInteger),
			withRet(bigDecSig(func(d *apd.Decimal) core.Value { return core.NewInteger(int64(d.Sign())) }), core.TInteger),
		}},
	}
}

// bigMinMaxNative builds the [Number Number] fall-through overload for
// min / max that covers the Big-bearing pairs the Integer/Float overloads
// miss. It sorts AFTER those (less specific), so it fires ONLY for a pair
// where neither operand is a Float and at least one is a Big (Big×Big,
// Big×Integer) — a Float pairing is already claimed by the more specific
// [Float …]/[Number Float] overloads. Those residual pairs are all exact
// and same-family, so CompareValues cannot fault; the word returns the
// selected OPERAND unchanged, preserving its exact type.
func bigMinMaxNative(name string, wantMax bool) core.NativeFunc {
	return core.NativeFunc{
		Name: name,
		Signatures: []core.Signature{{
			Args: []*core.Type{core.TNumber, core.TNumber},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				a, b := args[0], args[1]
				c, _ := core.CompareValues(a, b)
				// wantMax keeps the larger, min the smaller; ties keep b.
				if (wantMax && c > 0) || (!wantMax && c < 0) {
					return []core.Value{a}, nil
				}
				return []core.Value{b}, nil
			}),
			Returns: []*core.Type{core.TNumber}, BarrierPos: -1,
		}},
	}
}

// mergeBinaryNumNatives combines an integer-overload NativeFunc and a
// number-overload NativeFunc (typically produced by BinaryIntOpNative
// and BinaryNumOpNative) into one NativeFunc, preserving signature
// order: integer overloads first, then number overloads.
func mergeBinaryNumNatives(name string, intNative, numNative core.NativeFunc) core.NativeFunc {
	sigs := make([]core.Signature, 0, len(intNative.Signatures)+len(numNative.Signatures))
	sigs = append(sigs, intNative.Signatures...)
	sigs = append(sigs, numNative.Signatures...)
	return core.NativeFunc{
		Name: name,

		Signatures: sigs,
	}
}

// classifierNative builds a [Number] -> Boolean predicate word. It
// accepts any Number (Integer or Float) and projects to float64 before
// applying the test, so `5 is-finite` and `5.0 is-finite` both work.
func classifierNative(name string, pred func(float64) bool) core.NativeFunc {
	return core.NativeFunc{
		Name: name,

		Signatures: []core.Signature{{
			Args: []*core.Type{core.TNumber},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				f, _ := core.AsNumber(args[0])
				return []core.Value{core.NewBoolean(pred(f))}, nil
			}),
			Returns: []*core.Type{core.TBoolean}, BarrierPos: -1,
		}},
	}
}

// binaryFloatNative builds a [Number, Number] -> Float word whose
// handler computes fn(args[1], args[0]), as `sub` computes
// args[1] - args[0]: infix `a word b` and Forth order `a b word` both
// evaluate fn(a, b). Accepts any Number on either side (the result is
// always a Float).
func binaryFloatNative(name string, fn func(a, b float64) float64) core.NativeFunc {
	handler := func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		a, _ := core.AsNumber(args[0])
		b, _ := core.AsNumber(args[1])
		return []core.Value{core.NewFloat(fn(b, a))}, nil
	}
	return core.NativeFunc{
		Name: name,

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TNumber, core.TNumber}, Impl: core.Go(handler), Returns: []*core.Type{core.TFloat}, BarrierPos: -1},
		},
	}
}

// atan2Native builds the atan2 NativeFunc. Each overload computes
// math.Atan2(args[1], args[0]), as `sub` computes args[1] - args[0], so
// `y atan2 x` is atan2(y, x). core.BinaryNumOpNative computes
// op(args[0], args[1]), which would read it backwards, so atan2 builds
// its own.
func atan2Native() core.NativeFunc {
	numHandler := func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		a, _ := core.AsNumber(args[0])
		b, _ := core.AsNumber(args[1])
		return []core.Value{core.NewFloat(math.Atan2(b, a))}, nil
	}
	return core.NativeFunc{
		Name: "atan2",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TFloat, core.TFloat}, Impl: core.Go(numHandler), Returns: []*core.Type{core.TFloat}, BarrierPos: -1},
			{Args: []*core.Type{core.TNumber, core.TFloat}, Impl: core.Go(numHandler), Returns: []*core.Type{core.TFloat}, BarrierPos: -1},
			{Args: []*core.Type{core.TFloat, core.TNumber}, Impl: core.Go(numHandler), Returns: []*core.Type{core.TFloat}, BarrierPos: -1},
			{
				Args: []*core.Type{core.TInteger, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					a0, err := args[0].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					a1, err := args[1].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewFloat(math.Atan2(float64(a1), float64(a0)))}, nil
				}),
				Returns: []*core.Type{core.TFloat}, BarrierPos: -1,
			},
		},
	}
}

// scalbLimit holds scalb's exponent: past ±4096 every finite x has
// already overflowed to ±Inf or underflowed to ±0 — the least subnormal,
// 2^-1074, overflows by 2^2098, and the greatest finite number, under
// 2^1024, underflows by 2^-2099 — so the bound changes no answer, and the
// exponent it leaves fits an int on every platform.
const scalbLimit = 4096

// scalbExponent is scalb's exponent as the int math.Ldexp takes: truncated
// toward zero, and held to ±scalbLimit. Converted to an int as it came, an
// exponent past an int's range answered as the platform pleased — Go
// leaves that conversion to it — and `1.0 scalb 1e300` was 0.0 on amd64;
// where an int has 32 bits, so was `1.0 scalb 4294967297`. ok is false for
// a NaN, which has no exponent to scale by: scalb answers NaN.
func scalbExponent(n float64) (exp int, ok bool) {
	switch {
	case math.IsNaN(n):
		return 0, false
	case n > scalbLimit:
		return scalbLimit, true
	case n < -scalbLimit:
		return -scalbLimit, true
	}
	return int(n), true
}

// hypotNative builds the hypot NativeFunc with the standard binary-num
// overloads plus the integer-integer overload.
func hypotNative() core.NativeFunc {
	base := core.BinaryNumOpNative("hypot", func(a, b float64) (float64, error) {
		return math.Hypot(a, b), nil
	})
	intSig := core.Signature{
		Args: []*core.Type{core.TInteger, core.TInteger},
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			a0, err := args[0].AsConcreteInteger()
			if err != nil {
				return nil, err
			}
			a1, err := args[1].AsConcreteInteger()
			if err != nil {
				return nil, err
			}
			return []core.Value{core.NewFloat(math.Hypot(float64(a0), float64(a1)))}, nil
		}),
		Returns: []*core.Type{core.TFloat}, BarrierPos: -1,
	}
	return core.NativeFunc{
		Name: base.Name,

		Signatures: append(append([]core.Signature{}, base.Signatures...), intSig),
	}
}
