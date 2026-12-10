package pure

import (
	"errors"
	"math/big"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"

	"github.com/cockroachdb/apd/v3"
)

// Numeric leaf ranks for the arithmetic "tower". The exact leaves form a
// widest-wins ladder (Integer < BigInteger < BigDecimal); Float is the
// inexact leaf and sits off the ladder (it infects Integer but is an
// ERROR opposite a Big leaf — see numericBinaryHandler).
const (
	leafInteger    = iota // int64
	leafBigInteger        // *big.Int
	leafBigDecimal        // *apd.Decimal
	leafFloat             // float64 — special, not on the exact ladder
)

// numLeaf classifies a numeric value's leaf. Tested most-specific first
// because BigInteger/BigDecimal both ConformsTo TNumber but neither
// conforms to TInteger/TFloat.
func numLeaf(v *core.Value) int {
	// The canonical leaves by identity first — an Integer operand is the
	// common case, and the four leaves are siblings under Number, so a
	// value tagged exactly Integer or Float is that leaf. A refinement
	// (`def Pos (refine Integer)`) or any other tag keeps its own Parent
	// and takes the conformance chain below.
	switch v.Parent() {
	case core.TInteger:
		return leafInteger
	case core.TFloat:
		return leafFloat
	}
	switch {
	case v.Parent().ConformsTo(core.TBigDecimal):
		return leafBigDecimal
	case v.Parent().ConformsTo(core.TBigInteger):
		return leafBigInteger
	case v.Parent().ConformsTo(core.TFloat):
		return leafFloat
	default:
		return leafInteger
	}
}

// decimal128 is the default rounding context for BigDecimal ops: IEEE-754
// decimal128 — 34 significant digits, round-half-even. Threaded to every
// apd op; a `with-decimal` block overrides it (decimalContext). An apd op
// reads its context and never writes it, so the one value serves every
// registry.
var decimal128 = decimalWith(34, apd.RoundHalfEven)

// decimalWith is apd's base context with the precision and rounding given:
// a copy of apd.BaseContext, as its WithPrecision makes, taken without the
// pointer method, which would take the address of apd's package variable.
func decimalWith(prec uint32, rounding apd.Rounder) *apd.Context {
	c := apd.BaseContext
	c.Precision = prec
	c.Rounding = rounding
	return &c
}

// Context-store keys under which a `with-decimal` block records its
// scoped precision / rounding override. They live on the normal CoW
// context stack, so nesting and unwinding come for free.
const (
	decimalPrecKey  = "$decimal-precision"
	decimalRoundKey = "$decimal-rounding"
)

// decimalRounders maps the rounding names accepted by `with-decimal`
// (both boru-hyphenated and apd's own underscore spellings) to apd
// Rounders. Anything unrecognised falls back to round-half-even.
var decimalRounders = map[string]apd.Rounder{
	"half-even": apd.RoundHalfEven, "half_even": apd.RoundHalfEven,
	"half-up": apd.RoundHalfUp, "half_up": apd.RoundHalfUp,
	"half-down": apd.RoundHalfDown, "half_down": apd.RoundHalfDown,
	"down": apd.RoundDown, "up": apd.RoundUp,
	"ceiling": apd.RoundCeiling, "floor": apd.RoundFloor,
}

// decimalContext returns the active BigDecimal rounding context: the
// package default decimal128 unless a surrounding `with-decimal` block
// has pushed a precision/rounding override onto the context store.
func decimalContext(r *core.Registry) *apd.Context {
	if r == nil || r.Contexts == nil {
		return decimal128
	}
	pv, pok := core.ContextStoreLookup(r, decimalPrecKey)
	rv, rok := core.ContextStoreLookup(r, decimalRoundKey)
	if !pok && !rok {
		return decimal128
	}
	prec := uint32(34)
	if pok {
		if n, err := pv.AsConcreteInteger(); err == nil && n > 0 {
			prec = uint32(n)
		}
	}
	rounding := apd.RoundHalfEven
	if rok {
		if s, err := rv.AsConcreteString(); err == nil {
			if mapped, ok := decimalRounders[s]; ok {
				rounding = mapped
			}
		}
	}
	return decimalWith(prec, rounding)
}

// asBigOperand projects an exact integer value (Integer or BigInteger) to
// *big.Int. Only called when the widest leaf is BigInteger, so the value
// is one of those two.
func asBigOperand(v *core.Value) *big.Int {
	if v.Parent().ConformsTo(core.TBigInteger) {
		n, _ := core.AsBigInteger(*v)
		return n
	}
	n, _ := v.AsConcreteInteger()
	return big.NewInt(n)
}

// asApdOperand projects any exact numeric value (Integer/BigInteger/
// BigDecimal) to *apd.Decimal. Only called when the widest leaf is
// BigDecimal.
func asApdOperand(v *core.Value) *apd.Decimal {
	switch {
	case v.Parent().ConformsTo(core.TBigDecimal):
		d, _ := core.AsBigDecimal(*v)
		return d
	case v.Parent().ConformsTo(core.TBigInteger):
		n, _ := core.AsBigInteger(*v)
		d, _, _ := apd.NewFromString(n.String())
		return d
	default:
		n, _ := v.AsConcreteInteger()
		return apd.New(n, 0)
	}
}

// towerOps bundles a binary math word's per-leaf implementations. Each
// closure follows the kernel b-op-a convention: it receives (a, b) =
// (args[0], args[1]) and computes `b OP a`. A nil closure means the leaf
// is unsupported (matchSignature/typing keeps that case out).
type towerOps struct {
	intFn func(a, b int64) (core.Value, error)
	bigFn func(a, b *big.Int) (core.Value, error)
	decFn func(ctx *apd.Context, a, b *apd.Decimal) (core.Value, error)
	fltFn func(a, b float64) (core.Value, error)
}

// numericBinaryHandler builds the [TNumber, TNumber] handler for a binary
// math word as a leaf-rank tower. Args are in sig order (args[0], args[1]).
//
//   - Float opposite a Big leaf → [boru/type_error] (the exact Big types
//     never silently degrade to binary Float; convert explicitly).
//   - Float opposite Integer/Float → the Float path, exactly as before
//     (preserves Integer⊕Float→Float and the IEEE NaN behaviour; AsNumber
//     still works because neither side is Big).
//   - Both exact → the widest leaf wins (Integer<BigInteger<BigDecimal):
//     int64 (unchanged), *big.Int, or *apd.Decimal at the decimal context.
func numericBinaryHandler(ops towerOps) core.Handler {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return towerApply(ops, &args[0], &args[1], r)
	}
}

// towerApply runs a binary math word's leaf tower over the two operands
// in sig order (args[0], args[1]); like numericBinaryHandler each ops
// closure computes `args[1] OP args[0]`. Split out from
// numericBinaryHandler so the Micron field-wise default
// (scalar_ops.go) can drive the exact same numeric semantics
// per field without threading a Handler through.
func towerApply(ops towerOps, a0, a1 *core.Value, r *core.Registry) ([]core.Value, error) {
	la, lb := numLeaf(a0), numLeaf(a1)
	if la == leafFloat || lb == leafFloat {
		other := la
		if la == leafFloat {
			other = lb
		}
		if other == leafBigInteger || other == leafBigDecimal {
			return nil, bigFloatMixError(r, *a0, *a1)
		}
		a, _ := core.AsNumber(*a0)
		b, _ := core.AsNumber(*a1)
		return singleResult(ops.fltFn(a, b))
	}
	w := la
	if lb > w {
		w = lb
	}
	switch w {
	case leafBigDecimal:
		return singleResult(ops.decFn(decimalContext(r), asApdOperand(a0), asApdOperand(a1)))
	case leafBigInteger:
		return singleResult(ops.bigFn(asBigOperand(a0), asBigOperand(a1)))
	default:
		a, _ := a0.AsConcreteInteger()
		b, _ := a1.AsConcreteInteger()
		return singleResult(ops.intFn(a, b))
	}
}

// returnsDivMod is the check-mode ReturnsFn for div / mod. An EXACT-family
// division or modulo by a STATICALLY-ZERO divisor DIVERGES (raises) at
// runtime — exactly like `raise`, it leaves NO residual. Modelling it as an
// empty residual lets an enclosing `do` catch it as an Error value (do's
// empty-body residual → Error carrier), so `do [1 div 0] convert Map e` types
// cleanly, while every other operand pair produces the normal numeric result.
// Float division by zero is IEEE inf/nan (no raise), so a Float operand is
// excluded; the exact leaves (Integer / BigInteger / BigDecimal) all raise.
// A non-concrete or non-zero divisor delegates to the shared numeric-binary
// result. On the top-level straight line the guaranteed raise is ALSO a
// check diagnostic (the unconditional-raise discipline; detail names the
// word — "division by zero" / "modulo by zero" — matching the runtime).
func returnsDivMod(detail string) core.ReturnsFunc {
	base := check.ReturnsNumericBinary()
	return func(args []core.Value, r *core.Registry) []core.Value {
		checkBigFloatMix(r, args)
		if len(args) == 2 && isStaticZeroIntDivisor(args[0]) &&
			!args[0].Parent().ConformsTo(core.TFloat) && !args[1].Parent().ConformsTo(core.TFloat) {
			if atUncaughtTopLevel(r) {
				core.CheckAddUniqueDiagnostic(r, "arith_error", detail, "", args[0].Pos())
			}
			// The raise is certain, as `raise`'s is: an enclosing `do` nets
			// exactly the one Error it catches, never nothing (NUR222).
			r.Check.NoteDefiniteRaise(r.Defs.Snapshot)
			return nil // divergence: no residual (raise-like)
		}
		return base(args, r)
	}
}

// checkBigFloatMix flags the arithmetic tower's one TYPE-decidable
// rejection on the top-level straight line: a Big leaf mixed with a binary
// Float always raises (numericBinaryHandler → bigFloatMixError — exactness
// is never silently lost), and the leaves are fixed by the operands'
// STRICT static types, so no value can save the call. Emits the
// byte-identical runtime detail; dynamic operands prove nothing and stay
// silent.
func checkBigFloatMix(r *core.Registry, args []core.Value) {
	if !atUncaughtTopLevel(r) || len(args) != 2 ||
		core.IsDynamic(&args[0]) || core.IsDynamic(&args[1]) ||
		args[0].Parent() == nil || args[1].Parent() == nil ||
		core.IsBareTypeNode(&args[0]) || core.IsBareTypeNode(&args[1]) {
		return
	}
	la, lb := numLeaf(&args[0]), numLeaf(&args[1])
	if (la == leafFloat && (lb == leafBigInteger || lb == leafBigDecimal)) ||
		(lb == leafFloat && (la == leafBigInteger || la == leafBigDecimal)) {
		var ae *core.BoruError
		if errors.As(bigFloatMixError(r, args[0], args[1]), &ae) {
			core.CheckAddUniqueDiagnostic(r, ae.Code, ae.Detail, "", args[0].Pos())
		}
	}
}

// atUncaughtTopLevel is the local alias of the check module's
// CheckAtUncaughtTopLevel — see there for the reachability contract.
func atUncaughtTopLevel(r *core.Registry) bool {
	return check.CheckAtUncaughtTopLevel(r)
}

// isStaticZeroIntDivisor reports whether v is a concrete exact-family value
// equal to zero — the divisor shape that makes div / mod raise at runtime
// (the Float leaves are IEEE and never raise).
func isStaticZeroIntDivisor(v core.Value) bool {
	if !core.IsConcrete(&v) {
		return false
	}
	if v.Parent().ConformsTo(core.TBigInteger) {
		if b, err := core.AsBigInteger(v); err == nil && b != nil {
			return b.Sign() == 0
		}
		return false
	}
	if v.Parent().ConformsTo(core.TBigDecimal) {
		if d, err := core.AsBigDecimal(v); err == nil && d != nil {
			return d.Sign() == 0
		}
		return false
	}
	if v.Parent().ConformsTo(core.TInteger) {
		if n, err := v.AsConcreteInteger(); err == nil {
			return n == 0
		}
	}
	return false
}

// apdBin runs a binary apd Context op into a fresh Decimal and wraps the
// result as a BigDecimal, mapping any apd error (division by zero,
// exponent overflow, …) to the caller. Informational Conditions
// (Rounded/Inexact) are expected for div/pow and ignored.
func apdBin(fn func(d, x, y *apd.Decimal) (apd.Condition, error), x, y *apd.Decimal) (core.Value, error) {
	out := new(apd.Decimal)
	if _, err := fn(out, x, y); err != nil {
		// Normalise the library error into the arith_error taxonomy the
		// check pass already uses for the same failures (phase 5).
		return core.Value{}, core.MakeBoruError("arith_error", err.Error(), "", "", "")
	}
	return core.NewBigDecimal(out), nil
}

// bigFloatMixError reports an arithmetic mix of an arbitrary-precision Big
// type with a binary Float — disallowed so exactness is never silently
// lost. The user must convert one operand explicitly.
func bigFloatMixError(r *core.Registry, a, b core.Value) error {
	return r.BoruError("type_error",
		"cannot mix "+a.Parent().Leaf()+" and "+b.Parent().Leaf()+
			" in arithmetic — convert one explicitly (a Big type never silently becomes a binary Float)",
		"")
}

// singleResult wraps a (Value, error) pair into ([]Value, error) for handlers.
func singleResult(v core.Value, err error) ([]core.Value, error) {
	if err != nil {
		return nil, err
	}
	return []core.Value{v}, nil
}

// ApdUnaryNative builds a unary transcendental word that stays on the
// Float path for Integer/Float arguments (byte-identical to
// UnaryNumOpNative) but, for a Big argument, computes the result EXACTLY
// to the active decimal rounding context and returns a BigDecimal. Used
// for the apd-backed transcendentals (sqrt, ln/log, exp, log10) where the
// arbitrary-precision result is meaningful.
//
//	floatFn — the float64 implementation (Integer/Float args).
//	apdFn   — the apd.Context method (e.g. (*apd.Context).Sqrt), applied
//	          to a Big arg projected to *apd.Decimal.
func ApdUnaryNative(name string, floatFn func(float64) float64, apdFn func(c *apd.Context, d, x *apd.Decimal) (apd.Condition, error)) core.NativeFunc {
	floatHandler := func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		v, _ := core.AsNumber(args[0])
		return []core.Value{core.NewFloat(floatFn(v))}, nil
	}
	bigHandler := func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		out := new(apd.Decimal)
		if _, err := apdFn(decimalContext(r), out, asApdOperand(&args[0])); err != nil {
			return nil, r.BoruError("math_error", name+": "+err.Error(), name)
		}
		return []core.Value{core.NewBigDecimal(out)}, nil
	}
	return core.NativeFunc{
		Name: name,
		Signatures: []core.Signature{
			{Args: []*core.Type{core.TInteger}, Impl: core.Go(floatHandler), Returns: []*core.Type{core.TFloat}, BarrierPos: -1},
			{Args: []*core.Type{core.TFloat}, Impl: core.Go(floatHandler), Returns: []*core.Type{core.TFloat}, BarrierPos: -1},
			{Args: []*core.Type{core.TBigInteger}, Impl: core.Go(bigHandler), Returns: []*core.Type{core.TBigDecimal}, BarrierPos: -1},
			{Args: []*core.Type{core.TBigDecimal}, Impl: core.Go(bigHandler), Returns: []*core.Type{core.TBigDecimal}, BarrierPos: -1},
		},
	}
}

// RoundToIntegralNative builds one of the rounding-family words (ceil /
// floor / round / round-even / trunc) over the WHOLE Number family —
// the family previously registered only the [Float] overload, so an
// Integer or Big argument was an uncalled_function despite the
// [Number] module facade (NUR008):
//
//   - Integer / BigInteger — already integral, returned unchanged.
//   - Float — floatFn, returning Integer (the historical form).
//   - BigDecimal — rounded to an integral BigDecimal under the word's
//     apd rounding mode, exactly, via the active decimal context.
func RoundToIntegralNative(name string, floatFn func(float64) float64, mode apd.Rounder) core.NativeFunc {
	identityHandler := func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		return []core.Value{args[0]}, nil
	}
	floatHandler := func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		d, err := args[0].AsConcreteFloat()
		if err != nil {
			return nil, err
		}
		return []core.Value{core.NewInteger(int64(floatFn(d)))}, nil
	}
	bigDecHandler := func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		ctx := *decimalContext(r) // clone: Rounding is per-word, the context is shared
		ctx.Rounding = mode
		out := new(apd.Decimal)
		if _, err := ctx.RoundToIntegralValue(out, asApdOperand(&args[0])); err != nil { //covergate:allow boru BigDecimals are always finite (non-finite literals reject at parse; producing ops trap first) and round-to-integral of a finite decimal cannot overflow the context — defensive error-propagation only (§native)
			return nil, r.BoruError("math_error", name+": "+err.Error(), name)
		}
		return []core.Value{core.NewBigDecimal(out)}, nil
	}
	return core.NativeFunc{
		Name: name,
		Signatures: []core.Signature{
			{Args: []*core.Type{core.TInteger}, Impl: core.Go(identityHandler), Returns: []*core.Type{core.TInteger}, BarrierPos: -1},
			{Args: []*core.Type{core.TFloat}, Impl: core.Go(floatHandler), Returns: []*core.Type{core.TInteger}, BarrierPos: -1},
			{Args: []*core.Type{core.TBigInteger}, Impl: core.Go(identityHandler), Returns: []*core.Type{core.TBigInteger}, BarrierPos: -1},
			{Args: []*core.Type{core.TBigDecimal}, Impl: core.Go(bigDecHandler), Returns: []*core.Type{core.TBigDecimal}, BarrierPos: -1},
		},
	}
}

// FloatUnaryBigNative builds a unary numeric word that ALWAYS returns
// Float, accepting Big arguments via the deliberately-lossy AsFloatApprox
// projection. Used for the transcendentals apd cannot compute exactly
// (trig, cbrt, log2, logb): a Big argument is accepted for convenience
// but the result is necessarily an approximate binary Float.
func FloatUnaryBigNative(name string, floatFn func(float64) float64) core.NativeFunc {
	handler := func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		v, _ := core.AsFloatApprox(args[0])
		return []core.Value{core.NewFloat(floatFn(v))}, nil
	}
	return core.NativeFunc{
		Name: name,
		Signatures: []core.Signature{
			{Args: []*core.Type{core.TInteger}, Impl: core.Go(handler), Returns: []*core.Type{core.TFloat}, BarrierPos: -1},
			{Args: []*core.Type{core.TFloat}, Impl: core.Go(handler), Returns: []*core.Type{core.TFloat}, BarrierPos: -1},
			{Args: []*core.Type{core.TBigInteger}, Impl: core.Go(handler), Returns: []*core.Type{core.TFloat}, BarrierPos: -1},
			{Args: []*core.Type{core.TBigDecimal}, Impl: core.Go(handler), Returns: []*core.Type{core.TFloat}, BarrierPos: -1},
		},
	}
}
