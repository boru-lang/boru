package pure

import (
	"errors"
	"fmt"
	check "github.com/boru-lang/boru/check/go"
	"math"
	"math/big"

	core "github.com/boru-lang/boru/core/go"

	"github.com/cockroachdb/apd/v3"
)

// mathNatives are the basic arithmetic words: add, sub, mul, div,
// mod, pow. Each shares a [TNumber, TNumber] base signature wired
// through numericBinaryHandler; add/sub additionally carry the
// temporal overloads (date+CalendarDuration, datetime+ClockDuration, etc.)
// and add carries the [TString, TScalar] / [TScalar, TString]
// string-concatenation overloads, used when AT LEAST ONE input is a
// String (the other Scalar coerces to its string form). Two
// non-String scalars miss the concat overloads and fall to whatever else
// is registered for the pair: the [TNumber, TNumber] arm (add 1 2 -> 3),
// the within-type arms in scalar_ops.go (add a/q b/q -> 'ba';
// including the deliberate [Boolean Boolean] compile failure, a
// [boru/type_error]), or — a cross-family pair matching nothing — a
// [boru/signature_error] dispatch miss.
//
// All [TNumber, TNumber] handlers compute b op a (i.e.
// args[1] op args[0]). Under §1.4 the infix form `a op b` is the
// preferred surface syntax, and binds args[0]=b, args[1]=a; the
// b-op-a body therefore yields the natural reading (`10 sub 3` → 7,
// `10 div 3` → 3). The mirror forms (`op a b`, `b op a`, `b a op`)
// produce the reversed result.
// integerOverflowError reports an int64 arithmetic overflow. Until
// Integer becomes arbitrary-precision (Phase 1 of
// design/INTEGER-OVERFLOW-STRATEGY.5.md), integer add/sub/mul/pow that
// cross the int64 range raise this rather than silently wrapping
// two's-complement (the WAT Exhibit K bug). The policy is uniform across
// every integer arithmetic word, mirroring the existing division-by-zero
// error. The float64 handlers are unaffected (they saturate to ±Inf per
// IEEE-754).
func integerOverflowError(op string, a, b int64) error {
	return &core.BoruError{
		Code: "integer_overflow",
		Detail: fmt.Sprintf(
			"integer overflow in %s: %d %s %d does not fit in the Integer range (-9223372036854775808..9223372036854775807)",
			op, b, op, a),
		Hint: "convert an operand to a Float (e.g. add a decimal point) if an approximate result is acceptable",
	}
}

// negativeExponentError reports an Integer `pow` with a negative
// exponent as a coded arith_error, like every other arithmetic fault
// (div/mod-by-zero raise arith_error, range faults integer_overflow).
// It was the one arithmetic raise shipped as a bare fmt.Errorf — no
// `[boru/…]` code, invisible to code-based error handling (NUR010,
// resolved by this constructor). Integer pow is defined only for
// exp >= 0; the Float path computes the real reciprocal instead
// (`2.0 pow -1` → 0.5), which is what the hint points at.
func negativeExponentError(exp int64) error {
	return &core.BoruError{
		Code:   "arith_error",
		Detail: fmt.Sprintf("pow: negative exponent %d", exp),
		Hint:   "use a Float operand (e.g. `2.0 pow -1`) if a real-valued reciprocal is acceptable",
	}
}

// CheckedAddInt, CheckedSubInt and checkedMulInt return (result, true) on
// success and (_, false) on int64 overflow. They test the overflow
// condition before computing so they never rely on wrap behaviour. The
// first two are exported for lang's calendar arithmetic, which adds and
// subtracts ClockDurations (int64 nanosecond counts) with them.
func CheckedAddInt(a, b int64) (int64, bool) {
	if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
		return 0, false
	}
	return a + b, true
}

func CheckedSubInt(a, b int64) (int64, bool) {
	if (b < 0 && a > math.MaxInt64+b) || (b > 0 && a < math.MinInt64+b) {
		return 0, false
	}
	return a - b, true
}

func checkedMulInt(a, b int64) (int64, bool) {
	if a == 0 || b == 0 {
		return 0, true
	}
	// MinInt64 * -1 has no positive counterpart; guard before the
	// division check (Go defines MinInt64 / -1 as wrap, so c/b == a
	// would otherwise mask the overflow).
	if (a == math.MinInt64 && b == -1) || (b == math.MinInt64 && a == -1) {
		return 0, false
	}
	c := a * b
	if c/b != a {
		return 0, false
	}
	return c, true
}

// checkedPowInt computes base**exp (exp >= 0) by square-and-multiply,
// returning false on int64 overflow at any intermediate step.
func checkedPowInt(base, exp int64) (int64, bool) {
	result := int64(1)
	for exp > 0 {
		if exp%2 == 1 {
			var ok bool
			if result, ok = checkedMulInt(result, base); !ok {
				return 0, false
			}
		}
		exp /= 2
		if exp > 0 {
			var ok bool
			if base, ok = checkedMulInt(base, base); !ok {
				return 0, false
			}
		}
	}
	return result, true
}

// returnsIntArithChecked wraps ReturnsNumericBinary for add / sub / mul /
// pow: two concrete int64 operands that PROVABLY fault at runtime — an
// int64 overflow (the checkedXxxInt guards) or pow's negative exponent —
// are a guaranteed error, flagged on the top-level straight line with the
// byte-identical runtime detail (integerOverflowError / the pow message).
// The residual model is unchanged (the numeric-binary carrier): the flag
// gates, and every non-top-level / non-concrete / non-int64 shape — Big
// leaves never overflow, Float saturates per IEEE — takes the base path
// untouched, so compile-pass behaviour is byte-identical.
func returnsIntArithChecked(op string, faultFn func(a, b int64) error) core.ReturnsFunc {
	return returnsIntFaultOn(check.ReturnsNumericBinary(), op, faultFn)
}

// returnsIntFaultOn layers the concrete-int64 fault mirror onto an
// arbitrary base ReturnsFunc. add/sub/mul/pow layer onto the plain
// numeric-binary carrier (via returnsIntArithChecked); div layers
// divIntFault onto returnsDivMod — which already owns the zero-divisor
// divergence — so the single division overflow (MinInt64 div -1) is
// flagged statically exactly like its siblings' overflows.
func returnsIntFaultOn(base core.ReturnsFunc, op string, faultFn func(a, b int64) error) core.ReturnsFunc {
	return func(args []core.Value, r *core.Registry) []core.Value {
		checkBigFloatMix(r, args)
		if atUncaughtTopLevel(r) && len(args) == 2 &&
			core.IsConcrete(&args[0]) && core.IsConcrete(&args[1]) &&
			args[0].Parent().ConformsTo(core.TInteger) && args[1].Parent().ConformsTo(core.TInteger) &&
			!args[0].Parent().ConformsTo(core.TBigInteger) && !args[1].Parent().ConformsTo(core.TBigInteger) {
			a, aerr := args[0].AsConcreteInteger()
			b, berr := args[1].AsConcreteInteger()
			if aerr == nil && berr == nil {
				if err := faultFn(a, b); err != nil {
					code, detail := "arith_error", err.Error()
					var ae *core.BoruError
					if errors.As(err, &ae) {
						code, detail = ae.Code, ae.Detail
					}
					core.CheckAddUniqueDiagnostic(r, code, detail, op, args[0].Pos())
				}
			}
		}
		return base(args, r)
	}
}

// The faultFns mirror the intFn bodies exactly (same operand order, same
// error constructors) so the static detail is byte-identical to runtime.
func addIntFault(a, b int64) error {
	if _, ok := CheckedAddInt(b, a); !ok {
		return integerOverflowError("add", a, b)
	}
	return nil
}

func subIntFault(a, b int64) error {
	if _, ok := CheckedSubInt(b, a); !ok {
		return integerOverflowError("sub", a, b)
	}
	return nil
}

func mulIntFault(a, b int64) error {
	if _, ok := checkedMulInt(b, a); !ok {
		return integerOverflowError("mul", a, b)
	}
	return nil
}

func powIntFault(a, b int64) error {
	if a < 0 {
		return negativeExponentError(a)
	}
	if _, ok := checkedPowInt(b, a); !ok {
		return integerOverflowError("pow", a, b)
	}
	return nil
}

// divIntFault mirrors the one integer-division overflow (MinInt64 div
// -1). The zero-divisor fault keeps its own mirror (returnsDivMod), so
// this covers exactly the guard divTowerOps.intFn adds beyond it.
func divIntFault(a, b int64) error {
	if a == -1 && b == math.MinInt64 {
		return integerOverflowError("div", a, b)
	}
	return nil
}

// The per-word numeric leaf towers, shared by the [Number Number]
// signatures below and by the Micron field-wise default
// (scalar_ops.go), which drives the identical per-leaf semantics
// on each numeric field through towerApply. Each closure follows the
// kernel b-op-a convention (it receives (a, b) = (args[0], args[1]) and
// computes `b OP a`), so the infix form reads naturally.
var (
	addTowerOps = towerOps{
		intFn: func(a, b int64) (core.Value, error) {
			c, ok := CheckedAddInt(b, a)
			if !ok {
				return core.Value{}, integerOverflowError("add", a, b)
			}
			return core.NewInteger(c), nil
		},
		bigFn: func(a, b *big.Int) (core.Value, error) { return core.NewBigInteger(new(big.Int).Add(b, a)), nil },
		decFn: func(ctx *apd.Context, a, b *apd.Decimal) (core.Value, error) { return apdBin(ctx.Add, b, a) },
		fltFn: func(a, b float64) (core.Value, error) { return core.NewFloat(b + a), nil },
	}
	subTowerOps = towerOps{
		intFn: func(a, b int64) (core.Value, error) {
			c, ok := CheckedSubInt(b, a)
			if !ok {
				return core.Value{}, integerOverflowError("sub", a, b)
			}
			return core.NewInteger(c), nil
		},
		bigFn: func(a, b *big.Int) (core.Value, error) { return core.NewBigInteger(new(big.Int).Sub(b, a)), nil },
		decFn: func(ctx *apd.Context, a, b *apd.Decimal) (core.Value, error) { return apdBin(ctx.Sub, b, a) },
		fltFn: func(a, b float64) (core.Value, error) { return core.NewFloat(b - a), nil },
	}
	mulTowerOps = towerOps{
		intFn: func(a, b int64) (core.Value, error) {
			c, ok := checkedMulInt(b, a)
			if !ok {
				return core.Value{}, integerOverflowError("mul", a, b)
			}
			return core.NewInteger(c), nil
		},
		bigFn: func(a, b *big.Int) (core.Value, error) { return core.NewBigInteger(new(big.Int).Mul(b, a)), nil },
		decFn: func(ctx *apd.Context, a, b *apd.Decimal) (core.Value, error) { return apdBin(ctx.Mul, b, a) },
		fltFn: func(a, b float64) (core.Value, error) { return core.NewFloat(b * a), nil },
	}
	divTowerOps = towerOps{
		intFn: func(a, b int64) (core.Value, error) {
			if a == 0 {
				return core.Value{}, core.MakeBoruError("arith_error", "division by zero", "div", "", "")
			}
			// MinInt64 / -1 is the single int64 division overflow — Go
			// wraps it back to MinInt64 (the same pair checkedMulInt
			// declines), so guard before dividing.
			if a == -1 && b == math.MinInt64 {
				return core.Value{}, integerOverflowError("div", a, b)
			}
			return core.NewInteger(b / a), nil
		},
		bigFn: func(a, b *big.Int) (core.Value, error) {
			if a.Sign() == 0 {
				return core.Value{}, core.MakeBoruError("arith_error", "division by zero", "div", "", "")
			}
			return core.NewBigInteger(new(big.Int).Quo(b, a)), nil
		},
		decFn: func(ctx *apd.Context, a, b *apd.Decimal) (core.Value, error) {
			return apdBin(ctx.Quo, b, a)
		},
		fltFn: func(a, b float64) (core.Value, error) {
			return core.NewFloat(b / a), nil
		},
	}
	modTowerOps = towerOps{
		intFn: func(a, b int64) (core.Value, error) {
			if a == 0 {
				return core.Value{}, core.MakeBoruError("arith_error", "modulo by zero", "mod", "", "")
			}
			return core.NewInteger(b % a), nil
		},
		bigFn: func(a, b *big.Int) (core.Value, error) {
			if a.Sign() == 0 {
				return core.Value{}, core.MakeBoruError("arith_error", "modulo by zero", "mod", "", "")
			}
			return core.NewBigInteger(new(big.Int).Rem(b, a)), nil // truncated remainder, sign of dividend
		},
		decFn: func(ctx *apd.Context, a, b *apd.Decimal) (core.Value, error) { return apdBin(ctx.Rem, b, a) }, //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
		fltFn: func(a, b float64) (core.Value, error) {
			return core.NewFloat(math.Mod(b, a)), nil
		},
	}
	powTowerOps = towerOps{
		intFn: func(a, b int64) (core.Value, error) {
			if a < 0 {
				return core.Value{}, negativeExponentError(a)
			}
			result, ok := checkedPowInt(b, a)
			if !ok {
				return core.Value{}, integerOverflowError("pow", a, b)
			}
			return core.NewInteger(result), nil
		},
		bigFn: func(a, b *big.Int) (core.Value, error) {
			if a.Sign() < 0 { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
				return core.Value{}, &core.BoruError{Code: "arith_error", Detail: "pow: negative exponent"}
			}
			return core.NewBigInteger(new(big.Int).Exp(b, a, nil)), nil
		},
		decFn: func(ctx *apd.Context, a, b *apd.Decimal) (core.Value, error) { return apdBin(ctx.Pow, b, a) },
		fltFn: func(a, b float64) (core.Value, error) { return core.NewFloat(math.Pow(b, a)), nil },
	}
)

// towerOpsFor maps a core arithmetic word name to its numeric leaf
// tower, so the Micron field-wise default can drive the same per-field
// numeric semantics the [Number Number] signatures use.
func towerOpsFor(op string) (towerOps, bool) {
	switch op {
	case "add":
		return addTowerOps, true
	case "sub":
		return subTowerOps, true
	case "mul":
		return mulTowerOps, true
	case "div":
		return divTowerOps, true
	case "mod":
		return modTowerOps, true
	case "pow":
		return powTowerOps, true
	}
	return towerOps{}, false //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
}

var mathNatives = []core.NativeFunc{
	{
		Name: "add",

		Signatures: []core.Signature{
			{
				Args:      []*core.Type{core.TNumber, core.TNumber},
				Impl:      core.Go(numericBinaryHandler(addTowerOps)),
				ReturnsFn: returnsIntArithChecked("add", addIntFault), BarrierPos: -1,
			},
			// String concatenation requires AT LEAST ONE String operand;
			// the other may be any Scalar (coerced via ValToString). Two
			// non-String scalars (e.g. `add true 1`, `add true false`)
			// match NEITHER overload and raise a no-signature error — the type
			// system expresses "string-or-bust" directly rather than
			// silently stringifying any Scalar pair. See
			// design/legacy/WAT-AUDIT.5.ignore §G.
			{Args: []*core.Type{core.TString, core.TScalar}, Impl: core.Go(addConcatHandler), ReturnsFn: check.ReturnsAddConcat(), BarrierPos: -1},
			{Args: []*core.Type{core.TScalar, core.TString}, Impl: core.Go(addConcatHandler), ReturnsFn: check.ReturnsAddConcat(), BarrierPos: -1},
			// The temporal overloads (Date+CalendarDuration, Instant+ClockDuration, …)
			// moved to boru:time-util — the module owns the duration types and
			// exports add/sub word extensions built by
			// TemporalArithmeticExtensions (below); import transplants them.
		},
	},
	{
		Name: "sub",

		Signatures: []core.Signature{
			{
				Args:      []*core.Type{core.TNumber, core.TNumber},
				Impl:      core.Go(numericBinaryHandler(subTowerOps)),
				ReturnsFn: returnsIntArithChecked("sub", subIntFault), BarrierPos: -1,
			},
			// Temporal sub overloads: moved to boru:time-util — see the
			// add note above and TemporalArithmeticExtensions.
		},
	},
	{
		Name: "mul",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TNumber, core.TNumber},
			Impl:      core.Go(numericBinaryHandler(mulTowerOps)),
			ReturnsFn: returnsIntArithChecked("mul", mulIntFault), BarrierPos: -1,
		}},
	},
	{
		Name: "div",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TNumber, core.TNumber},
			Impl:      core.Go(numericBinaryHandler(divTowerOps)),
			ReturnsFn: returnsIntFaultOn(returnsDivMod("division by zero"), "div", divIntFault), BarrierPos: -1,
		}},
	},
	{
		Name: "mod",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TNumber, core.TNumber},
			Impl:      core.Go(numericBinaryHandler(modTowerOps)),
			ReturnsFn: returnsDivMod("modulo by zero"), BarrierPos: -1,
		}},
	},
	{
		Name: "pow",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TNumber, core.TNumber},
			Impl:      core.Go(numericBinaryHandler(powTowerOps)),
			ReturnsFn: returnsIntArithChecked("pow", powIntFault), BarrierPos: -1,
		}},
	},
	{
		Name: "with-decimal",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TMap, core.TList},
			Impl:       core.Go(withDecimalHandler),
			NoEvalArgs: map[int]bool{1: true},
			Returns:    []*core.Type{core.TAny}, BarrierPos: -1,
		}},
	},
}

// withDecimalHandler runs a body block with a scoped BigDecimal rounding
// context. `with-decimal {precision: N, rounding: "half-even"} [body]`
// pushes the override onto the CoW context stack, evaluates the body
// tokens (so every BigDecimal op inside — arithmetic and apd-backed
// transcendentals — uses the override), then pops. Unknown / omitted
// keys fall back to the decimal128 default (34 digits, round-half-even).
func withDecimalHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	opts := args[0]
	body := args[1]
	if !core.IsConcrete(&body) || !body.Parent().ConformsTo(core.TList) {
		return nil, r.BoruError("type_error", "with-decimal: body must be a concrete list", "with-decimal")
	}

	r.Contexts.Push(r.Contexts.Top())
	defer r.Contexts.Pop()
	store := r.Contexts.Top()
	if store != nil && core.IsConcrete(&opts) {
		if m, _ := core.AsMap(opts); m != nil {
			if pv, ok := m.Get("precision"); ok {
				store.Set(decimalPrecKey, pv)
			}
			if rv, ok := m.Get("rounding"); ok {
				store.Set(decimalRoundKey, rv)
			}
		}
	}

	lst, _ := core.AsList(body)
	return evalBody(r, lst.Elems())
}

// evalBody runs body on a sub-engine of r, as basic's `do` runs a list: an
// error the body raises is its answer, as an Error value.
func evalBody(r *core.Registry, body []core.Value) ([]core.Value, error) {
	out, err := core.New(r).Run(body)
	if err != nil {
		return []core.Value{core.NewError(err)}, nil
	}
	return out, nil
}

func addConcatHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	return []core.Value{core.NewString(core.ValToString(args[1]) + core.ValToString(args[0]))}, nil
}
