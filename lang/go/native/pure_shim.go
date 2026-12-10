package native

import pure "github.com/boru-lang/boru/pure/go"

// The pure words' names this package uses (pure/go). The arithmetic and
// bytes words are pure's sets (pure.InstallArithmetic, pure.InstallBytes,
// among langSets); what stays here reaches the Bytes type, the numeric
// builders boru:math-util's words are made with, and the cap on a built
// string through these names.

// TBytes is Scalar/Bytes, which is pure's (type, Behavior and bridge), as
// are the bytes words and the binary frames.
var TBytes = pure.TBytes

// NewBytesValue wraps an OWNED []byte as a Bytes value without copying
// (pure.NewBytes: the caller must never retain or mutate the slice).
// Exported for the boru:net socket words, whose recv path hands over
// freshly-read buffers, the copy-on-ingest boundary.
func NewBytesValue(b []byte) Value { return pure.NewBytes(b) }

// AsBytesValue unwraps a Bytes value's backing slice (shared, not copied):
// ok=false when v is not a concrete Bytes. Exported for boru:net.
func AsBytesValue(v Value) ([]byte, bool) { return pure.AsBytes(v) }

// The builders of boru:math-util's unary numeric words (lang/go/modules).
var (
	ApdUnaryNative        = pure.ApdUnaryNative
	FloatUnaryBigNative   = pure.FloatUnaryBigNative
	RoundToIntegralNative = pure.RoundToIntegralNative
)

// maxStringResultBytes caps the size of a string repeat or pad builds, as
// it caps the arithmetic words' (pure.MaxStringResultBytes).
const maxStringResultBytes = pure.MaxStringResultBytes
