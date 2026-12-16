package modules

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"math/bits"

	"github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// sign63Mask clears the sign bit of a 64-bit hash so the result is a
// non-negative boru Integer (0 … 2^63-1). Probabilistic structures index
// with `hash mod m`, and a negative dividend would produce a negative
// index — so the hash words deliberately return non-negative values.
const sign63Mask = 0x7FFFFFFFFFFFFFFF

// buildBinary builds the "boru:bin-util" native module — rotates,
// bit-counting, single-bit operators, and slice/construct routines.
// The core bitwise operators (band, bor, bxor, bnot, bsl, bsr, busr)
// are boru built-ins; this module covers the second tier.
//
// After import, words are accessed via dot notation: BinUtil.popcount,
// BinUtil.rotl, BinUtil.test, etc. The `b` prefix is dropped on module words
// because the `bin.` qualifier disambiguates.
//
// See design/BINARY-OPERATIONS.10.md.
func buildBinary(parent *core.Registry) (core.ModuleDesc, error) {
	// The core bitwise operators (band/bor/bxor/bnot/bsl/bsr/busr) moved into
	// this module; they live in the home beside its own words and are
	// exported too.
	natives := append(binaryModuleNatives(), BitwiseModuleNatives()...)
	return pure.BuildNative(parent, "boru:bin-util", "BinUtil", natives, binaryExportMap)
}

// binaryExportMap builds BinUtil's exports over the module's home.
func binaryExportMap(subReg *core.Registry) *core.OrderedMap {
	exports := pure.WrapNatives(BitwiseModuleNatives(), subReg)

	// Unary Integer -> Integer.
	for _, name := range []string{"popcount", "clz", "ctz", "bitlen", "mask", "reverse", "swap"} {
		exports.Set(name, pure.WrapTyped(name, subReg, core.TInteger, core.TInteger))
	}

	// Unary Integer -> Boolean.
	exports.Set("parity", pure.WrapTyped("parity", subReg, core.TBoolean, core.TInteger))

	// Binary Integer Integer -> Integer.
	for _, name := range []string{"rotl", "rotr", "set", "clear", "toggle"} {
		exports.Set(name, pure.WrapTyped(name, subReg, core.TInteger, core.TInteger, core.TInteger))
	}

	// Binary Integer Integer -> Boolean.
	exports.Set("test", pure.WrapTyped("test", subReg, core.TBoolean, core.TInteger, core.TInteger))

	// Ternary Integer Integer Integer -> Integer.
	exports.Set("extract", pure.WrapTyped("extract", subReg, core.TInteger, core.TInteger, core.TInteger, core.TInteger))

	// Quaternary Integer Integer Integer Integer -> Integer.
	exports.Set("insert", pure.WrapTyped("insert", subReg, core.TInteger, core.TInteger, core.TInteger, core.TInteger, core.TInteger))

	// Character codes: String -> Integer (`ord`) and Integer -> String
	// (`chr`). These replace the O(95) printable-ASCII alphabet trick that
	// every char-code-needing boru library otherwise has to roll by hand.
	// See §9.8 in the DX report.
	exports.Set("ord", pure.WrapTyped("ord", subReg, core.TInteger, core.TString))
	exports.Set("chr", pure.WrapTyped("chr", subReg, core.TString, core.TInteger))

	// Non-cryptographic string hashes: String -> Integer. FNV-1a, the
	// standard library's hash/fnv. `fnv32` returns the full 32-bit hash
	// (always a non-negative Integer); `fnv64` returns the 64-bit hash
	// with its sign bit cleared (non-negative, see sign63Mask) so it is
	// directly usable as `hash mod m` in bloom/sketch/dedup libraries.
	// See §9.9 in the DX report.
	exports.Set("fnv32", pure.WrapTyped("fnv32", subReg, core.TInteger, core.TString))
	exports.Set("fnv64", pure.WrapTyped("fnv64", subReg, core.TInteger, core.TString))

	// Binary-safe text encodings: String -> String. base64 (RFC 4648
	// standard alphabet, padded) and hex (lowercase). `*-encode` maps the
	// raw bytes of the input string to their textual form; `*-decode`
	// inverts it and errors on malformed input. These are the
	// most-universal stdlib batteries (16/20 TIOBE languages ship base64)
	// and the canonical way to carry binary data through text channels —
	// API tokens, content addressing, embedding bytes in JSON.
	// See design/legacy/BATTERIES-INCLUDED-REPORT.5.ignore (Phase 1, encoding).
	exports.Set("base64-encode", pure.WrapTyped("base64-encode", subReg, core.TString, core.TString))
	exports.Set("base64-decode", pure.WrapTyped("base64-decode", subReg, core.TString, core.TString))
	exports.Set("hex-encode", pure.WrapTyped("hex-encode", subReg, core.TString, core.TString))
	exports.Set("hex-decode", pure.WrapTyped("hex-decode", subReg, core.TString, core.TString))

	return exports
}

// ---- handlers ----

func intArg(v core.Value) (int64, error) {
	return v.AsConcreteInteger()
}

// binaryModuleNatives returns the NativeFunc registrations for the
// module's words. Note the handler convention for binary ops:
// `value rotl count` → args[1]=value, args[0]=count.
func binaryModuleNatives() []core.NativeFunc {
	return []core.NativeFunc{
		// --- bit counting (unary) ---
		{
			Name: "popcount",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					x, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewInteger(int64(bits.OnesCount64(uint64(x))))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "clz",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					x, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewInteger(int64(bits.LeadingZeros64(uint64(x))))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "ctz",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					x, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewInteger(int64(bits.TrailingZeros64(uint64(x))))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "parity",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					x, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewBoolean(bits.OnesCount64(uint64(x))%2 == 1)}, nil
				}),
				Returns: []*core.Type{core.TBoolean}, BarrierPos: -1,
			}},
		},
		{
			Name: "bitlen",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					x, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewInteger(int64(bits.Len64(uint64(x))))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},

		// --- slice / construct (unary) ---
		{
			Name: "mask",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					n, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					if n <= 0 {
						return []core.Value{core.NewInteger(0)}, nil
					}
					if n >= 64 {
						return []core.Value{core.NewInteger(-1)}, nil
					}
					return []core.Value{core.NewInteger(int64((uint64(1) << uint(n)) - 1))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "reverse",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					x, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewInteger(int64(bits.Reverse64(uint64(x))))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "swap",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					x, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewInteger(int64(bits.ReverseBytes64(uint64(x))))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},

		// --- rotates (binary) ---
		{
			Name: "rotl",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					n, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					x, err := intArg(args[1])
					if err != nil {
						return nil, err
					}
					// bits.RotateLeft64 reduces n mod 64 internally and
					// accepts negative shifts (rotates the other way).
					return []core.Value{core.NewInteger(int64(bits.RotateLeft64(uint64(x), int(n%64))))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "rotr",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					n, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					x, err := intArg(args[1])
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewInteger(int64(bits.RotateLeft64(uint64(x), -int(n%64))))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},

		// --- single-bit ops (binary) ---
		{
			Name: "test",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					n, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					x, err := intArg(args[1])
					if err != nil {
						return nil, err
					}
					if n < 0 || n >= 64 {
						return nil, r.BoruError("range_error",
							fmt.Sprintf("BinUtil.test: bit index out of range [0, 64): %d", n), "test")
					}
					return []core.Value{core.NewBoolean((uint64(x)>>uint(n))&1 != 0)}, nil
				}),
				Returns: []*core.Type{core.TBoolean}, BarrierPos: -1,
			}},
		},
		{
			Name: "set",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					n, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					x, err := intArg(args[1])
					if err != nil {
						return nil, err
					}
					if n < 0 || n >= 64 {
						return nil, r.BoruError("range_error",
							fmt.Sprintf("BinUtil.set: bit index out of range [0, 64): %d", n), "set")
					}
					return []core.Value{core.NewInteger(int64(uint64(x) | (uint64(1) << uint(n))))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "clear",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					n, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					x, err := intArg(args[1])
					if err != nil {
						return nil, err
					}
					if n < 0 || n >= 64 {
						return nil, r.BoruError("range_error",
							fmt.Sprintf("BinUtil.clear: bit index out of range [0, 64): %d", n), "clear")
					}
					return []core.Value{core.NewInteger(int64(uint64(x) &^ (uint64(1) << uint(n))))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		{
			Name: "toggle",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					n, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					x, err := intArg(args[1])
					if err != nil {
						return nil, err
					}
					if n < 0 || n >= 64 {
						return nil, r.BoruError("range_error",
							fmt.Sprintf("BinUtil.toggle: bit index out of range [0, 64): %d", n), "toggle")
					}
					return []core.Value{core.NewInteger(int64(uint64(x) ^ (uint64(1) << uint(n))))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},

		// --- slice / construct (ternary, quaternary) ---
		//
		// `BinUtil.extract value lo hi` → bits [lo, hi) of value.
		// Per §1.4 dispatch, `x op a b` lands as args[0]=a, args[1]=b,
		// args[2]=x — so args[0]=lo, args[1]=hi, args[2]=value.
		{
			Name: "extract",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger, core.TInteger, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					lo, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					hi, err := intArg(args[1])
					if err != nil {
						return nil, err
					}
					x, err := intArg(args[2])
					if err != nil {
						return nil, err
					}
					if lo < 0 || hi > 64 || lo > hi {
						return nil, r.BoruError("range_error",
							fmt.Sprintf("BinUtil.extract: invalid bit range [%d, %d)", lo, hi), "extract")
					}
					width := uint(hi - lo)
					if width == 0 {
						return []core.Value{core.NewInteger(0)}, nil
					}
					var mask uint64
					if width >= 64 {
						mask = ^uint64(0)
					} else {
						mask = (uint64(1) << width) - 1
					}
					return []core.Value{core.NewInteger(int64((uint64(x) >> uint(lo)) & mask))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		// `BinUtil.insert value lo hi bits` → value with bits at [lo, hi)
		// replaced by the low (hi - lo) bits of `bits`.
		// Per §1.4 dispatch: args[0]=lo, args[1]=hi, args[2]=bits, args[3]=value.
		{
			Name: "insert",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger, core.TInteger, core.TInteger, core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					lo, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					hi, err := intArg(args[1])
					if err != nil {
						return nil, err
					}
					bits_, err := intArg(args[2])
					if err != nil {
						return nil, err
					}
					x, err := intArg(args[3])
					if err != nil {
						return nil, err
					}
					if lo < 0 || hi > 64 || lo > hi {
						return nil, r.BoruError("range_error",
							fmt.Sprintf("BinUtil.insert: invalid bit range [%d, %d)", lo, hi), "insert")
					}
					width := uint(hi - lo)
					if width == 0 {
						return []core.Value{core.NewInteger(x)}, nil
					}
					var fieldMask uint64
					if width >= 64 {
						fieldMask = ^uint64(0)
					} else {
						fieldMask = (uint64(1) << width) - 1
					}
					shifted := (uint64(bits_) & fieldMask) << uint(lo)
					clear := uint64(x) &^ (fieldMask << uint(lo))
					return []core.Value{core.NewInteger(int64(clear | shifted))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		// --- character codes ---
		// `BinUtil.ord s` → the Unicode codepoint of the first rune of s.
		{
			Name: "ord",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					s, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					rs := []rune(s)
					if len(rs) == 0 {
						return nil, r.BoruError("range_error", "BinUtil.ord: empty string has no codepoint", "ord")
					}
					return []core.Value{core.NewInteger(int64(rs[0]))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		// `BinUtil.chr n` → the single-rune string for codepoint n.
		{
			Name: "chr",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TInteger},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					n, err := intArg(args[0])
					if err != nil {
						return nil, err
					}
					if n < 0 || n > 0x10FFFF {
						return nil, r.BoruError("range_error",
							fmt.Sprintf("BinUtil.chr: codepoint %d out of range [0, 0x10FFFF]", n), "chr")
					}
					return []core.Value{core.NewString(string(rune(n)))}, nil
				}),
				Returns: []*core.Type{core.TString}, BarrierPos: -1,
			}},
		},
		// --- non-cryptographic string hashes (FNV-1a) ---
		// `BinUtil.fnv32 s` → the 32-bit FNV-1a hash of s (non-negative).
		{
			Name: "fnv32",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					s, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					h := fnv.New32a()
					_, _ = h.Write([]byte(s))
					return []core.Value{core.NewInteger(int64(h.Sum32()))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		// `BinUtil.fnv64 s` → the 64-bit FNV-1a hash of s, sign bit cleared so the
		// result is a non-negative Integer usable directly as `hash mod m`.
		{
			Name: "fnv64",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					s, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					h := fnv.New64a()
					_, _ = h.Write([]byte(s))
					return []core.Value{core.NewInteger(int64(h.Sum64() & sign63Mask))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},
		// --- binary-safe text encodings (RFC 4648) ---
		// `BinUtil.base64-encode s` → the standard-alphabet, padded base64 of
		// the raw bytes of s.
		{
			Name: "base64-encode",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					s, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewString(base64.StdEncoding.EncodeToString([]byte(s)))}, nil
				}),
				Returns: []*core.Type{core.TString}, BarrierPos: -1,
			}},
		},
		// `BinUtil.base64-decode s` → the bytes encoded by the standard-alphabet,
		// padded base64 string s, as a String. Malformed input errors.
		{
			Name: "base64-decode",

			// Pure codec: the DryPassReturns mirror flags a top-level decode
			// of a provably-malformed literal with the runtime's decode_error.
			Signatures: []core.Signature{{
				Args:      []*core.Type{core.TString},
				Impl:      core.Go(base64DecodeHandler),
				ReturnsFn: check.DryPassReturns(base64DecodeHandler, core.TString),
				Returns:   []*core.Type{core.TString}, BarrierPos: -1,
			}},
		},
		// `BinUtil.hex-encode s` → the lowercase hexadecimal of the raw bytes of s.
		{
			Name: "hex-encode",

			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					s, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewString(hex.EncodeToString([]byte(s)))}, nil
				}),
				Returns: []*core.Type{core.TString}, BarrierPos: -1,
			}},
		},
		// `BinUtil.hex-decode s` → the bytes encoded by the hexadecimal string s,
		// as a String. Odd-length or non-hex input errors.
		{
			Name: "hex-decode",

			// Pure codec: see base64-decode.
			Signatures: []core.Signature{{
				Args:      []*core.Type{core.TString},
				Impl:      core.Go(hexDecodeHandler),
				ReturnsFn: check.DryPassReturns(hexDecodeHandler, core.TString),
				Returns:   []*core.Type{core.TString}, BarrierPos: -1,
			}},
		},
	}
}

// The decode handlers are NAMED so the sigs wire the same function as both
// the runtime Impl and the check-mode DryPassReturns mirror.
func base64DecodeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	s, err := args[0].AsConcreteString()
	if err != nil {
		return nil, err
	}
	b, derr := base64.StdEncoding.DecodeString(s)
	if derr != nil {
		return nil, r.BoruError("decode_error",
			fmt.Sprintf("BinUtil.base64-decode: invalid base64: %v", derr), "base64-decode")
	}
	return []core.Value{core.NewString(string(b))}, nil
}

func hexDecodeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	s, err := args[0].AsConcreteString()
	if err != nil {
		return nil, err
	}
	b, derr := hex.DecodeString(s)
	if derr != nil {
		return nil, r.BoruError("decode_error",
			fmt.Sprintf("BinUtil.hex-decode: invalid hex: %v", derr), "hex-decode")
	}
	return []core.Value{core.NewString(string(b))}, nil
}
