package native

import pure "github.com/boru-lang/boru/pure/go"

// The pure words' names this package uses (pure/go). The arithmetic,
// bytes, sort, error, valof, unify and type words are pure's sets
// (pure.InstallArithmetic, pure.InstallBytes, … among langSets); what stays
// here reaches the Bytes type, the cap on a built string and the element
// tag's rule through these names.

// TBytes is Scalar/Bytes, which is pure's (type, Behavior and bridge), as
// are the bytes words and the binary frames.
var TBytes = pure.TBytes

// The array and map words are pure's sets (pure.InstallArray,
// pure.InstallMap). What lang keeps of them: boru:rand's check pass
// analyses a body each runs as each's own does (pure.AnalyseMultiRunBody).
var AnalyseMultiRunBody = pure.AnalyseMultiRunBody

// The conversions between a value and Go data are pure's (pure/go/godata.go).
// The aontu kind calls two of them through these names: decoded data to a
// value (pure.AnyToValueStrict) and a decoder diagnostic's headline
// (pure.FirstCleanLine). boru:model (praxis/sdk/go/model) and the API words
// (praxis/sdk/go) call pure's.
var (
	AnyToValueStrict = pure.AnyToValueStrict
	FirstCleanLine   = pure.FirstCleanLine
)
