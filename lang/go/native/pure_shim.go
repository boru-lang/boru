package native

import pure "github.com/boru-lang/boru/pure/go"

// The pure words' names this package uses (pure/go). The arithmetic words
// are pure's set (pure.InstallArithmetic, among langSets); what stays here
// reaches the Bytes type, the numeric builders boru:math-util's words are
// made with, and the cap on a built string through these names.

// Scalar/Bytes is pure's (type, Behavior and bridge); the bytes words and
// the binary-frame machinery stay here.
var (
	TBytes   = pure.TBytes
	newBytes = pure.NewBytes
	asBytes  = pure.AsBytes
)

// NewBytesValue wraps an OWNED []byte as a Bytes value without copying
// (pure.NewBytes: the caller must never retain or mutate the slice).
// Exported for the boru:net socket words, whose recv path hands over
// freshly-read buffers, the copy-on-ingest boundary.
func NewBytesValue(b []byte) Value { return pure.NewBytes(b) }

// AsBytesValue unwraps a Bytes value's backing slice (shared, not copied):
// ok=false when v is not a concrete Bytes. Exported for boru:net.
func AsBytesValue(v Value) ([]byte, bool) { return pure.AsBytes(v) }

type bytesBehavior = pure.BytesBehavior

// The builders of boru:math-util's unary numeric words (lang/go/modules).
var (
	ApdUnaryNative        = pure.ApdUnaryNative
	FloatUnaryBigNative   = pure.FloatUnaryBigNative
	RoundToIntegralNative = pure.RoundToIntegralNative
)

// maxStringResultBytes caps the size of a string repeat or pad builds, as
// it caps the arithmetic words' (pure.MaxStringResultBytes).
const maxStringResultBytes = pure.MaxStringResultBytes
