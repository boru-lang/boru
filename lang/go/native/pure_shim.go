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
// analyses a body each runs as each's own does (pure.AnalyseMultiRunBody);
// and the words that run a body name the entry it failed on as the map
// forms do, with a value past the depth bound's refusal passed up as it is
// (pure.WordErr).
var (
	AnalyseMultiRunBody = pure.AnalyseMultiRunBody
	wordErr             = pure.WordErr
)

// The conversions between a value and Go data are pure's (pure/go/godata.go):
// a value to Go data (pure.ValueToAnyStrict), decoded data to a value
// (pure.AnyToValue, pure.AnyToValueStrict), a Go library's result to a
// value (pure.AnyToValueExact: the SDK's), and a decoder diagnostic's
// headline (pure.FirstCleanLine). The SDK words, the readers and the
// modules call them through these names.
var (
	ValueToAnyStrict = pure.ValueToAnyStrict
	AnyToValue       = pure.AnyToValue
	AnyToValueStrict = pure.AnyToValueStrict
	FirstCleanLine   = pure.FirstCleanLine
	valueToAnyStrict = pure.ValueToAnyStrict
	anyToValue       = pure.AnyToValueExact
)
