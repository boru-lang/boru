package modules

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// BitwiseModuleNatives returns the bitwise / binary operators on the 64-bit
// signed Integer type — moved OUT of core into the boru:bin-util module (see
// binary.go), reached as `BinUtil.band`, `BinUtil.bsl`, ….
// See design/BINARY-OPERATIONS.10.md.
//
// Word names are `b`-prefixed to disambiguate from the boolean
// connectives (`and`, `or`, `xor`, `not`) which short-circuit on
// truthiness instead of operating on bit patterns.
//
// Argument convention: the canonical surface form reads as
// "value OP count" for shifts:
//
//	8 bsl 2   => 32     # 8 << 2
//	8 bsr 2   => 2      # 8 >> 2  (sign-extending)
//	-1 busr 60 => 15    # logical right-shift, zero-fill
//
// The handler convention `args[1] OP args[0]` (infix form) matches
// every other binary word in Boru.
func BitwiseModuleNatives() []core.NativeFunc {
	return []core.NativeFunc{
		{
			Name: "band",

			Signatures: []core.Signature{{
				Args:    []*core.Type{core.TInteger, core.TInteger},
				Impl:    core.Go(bandHandler),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "bor",

			Signatures: []core.Signature{{
				Args:    []*core.Type{core.TInteger, core.TInteger},
				Impl:    core.Go(borHandler),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "bxor",

			Signatures: []core.Signature{{
				Args:    []*core.Type{core.TInteger, core.TInteger},
				Impl:    core.Go(bxorHandler),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "bnot",

			Signatures: []core.Signature{{
				Args:    []*core.Type{core.TInteger},
				Impl:    core.Go(bnotHandler),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "bsl",

			Signatures: []core.Signature{{
				Args:    []*core.Type{core.TInteger, core.TInteger},
				Impl:    core.Go(bslHandler),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "bsr",

			Signatures: []core.Signature{{
				Args:    []*core.Type{core.TInteger, core.TInteger},
				Impl:    core.Go(bsrHandler),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "busr",

			Signatures: []core.Signature{{
				Args:    []*core.Type{core.TInteger, core.TInteger},
				Impl:    core.Go(busrHandler),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
	}
}

func intPair(args []core.Value) (lhs, rhs int64, err error) {
	rhs, err = args[0].AsConcreteInteger()
	if err != nil {
		return 0, 0, err
	}
	lhs, err = args[1].AsConcreteInteger()
	if err != nil {
		return 0, 0, err
	}
	return lhs, rhs, nil
}

func bandHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	a, b, err := intPair(args)
	if err != nil {
		return nil, err
	}
	return []core.Value{core.NewInteger(a & b)}, nil
}

func borHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	a, b, err := intPair(args)
	if err != nil {
		return nil, err
	}
	return []core.Value{core.NewInteger(a | b)}, nil
}

func bxorHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	a, b, err := intPair(args)
	if err != nil {
		return nil, err
	}
	return []core.Value{core.NewInteger(a ^ b)}, nil
}

func bnotHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	x, err := args[0].AsConcreteInteger()
	if err != nil {
		return nil, err
	}
	return []core.Value{core.NewInteger(^x)}, nil
}

// bslHandler: `value bsl count` → value << count. Shifts >= 64
// saturate to 0; negative counts error.
func bslHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	x, n, err := intPair(args)
	if err != nil {
		return nil, err
	}
	if n < 0 {
		return nil, r.BoruError("binary_error",
			fmt.Sprintf("bsl: shift count must be non-negative, got %d", n), "bsl")
	}
	if n >= 64 {
		return []core.Value{core.NewInteger(0)}, nil
	}
	return []core.Value{core.NewInteger(x << uint(n))}, nil
}

// bsrHandler: arithmetic (sign-extending) right shift.
// `value bsr count` → value >> count with sign-fill. n >= 64 yields
// 0 for non-negative inputs and -1 for negative inputs.
func bsrHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	x, n, err := intPair(args)
	if err != nil {
		return nil, err
	}
	if n < 0 {
		return nil, r.BoruError("binary_error",
			fmt.Sprintf("bsr: shift count must be non-negative, got %d", n), "bsr")
	}
	if n >= 64 {
		if x < 0 {
			return []core.Value{core.NewInteger(-1)}, nil
		}
		return []core.Value{core.NewInteger(0)}, nil
	}
	return []core.Value{core.NewInteger(x >> uint(n))}, nil
}

// busrHandler: logical (unsigned) right shift. `value busr count` →
// (uint64(value) >> count) reinterpreted as int64. Vacated high bits
// zero-fill.
func busrHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	x, n, err := intPair(args)
	if err != nil {
		return nil, err
	}
	if n < 0 {
		return nil, r.BoruError("binary_error",
			fmt.Sprintf("busr: shift count must be non-negative, got %d", n), "busr")
	}
	if n >= 64 {
		return []core.Value{core.NewInteger(0)}, nil
	}
	return []core.Value{core.NewInteger(int64(uint64(x) >> uint(n)))}, nil
}
