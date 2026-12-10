package native

import pure "github.com/boru-lang/boru/pure/go"

// The pure words' names this package uses (pure/go). The arithmetic,
// bytes, sort, error, valof, unify and type words are pure's sets
// (pure.InstallArithmetic, pure.InstallBytes, … among langSets); what stays
// here reaches the Bytes type, the numeric builders boru:math-util's words
// are made with, the cap on a built string and the element tag's rule
// through these names.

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

// What stays here of the type words: help on a surface renders each
// required operation's shape as the type set's surface_unsatisfied listing
// does (pure.RenderSpec); boru:struct-util's nodify is the projection behave's
// nodify slot feeds (pure.NodifyHandler); and boru:type-util exports
// tpartial (pure.TPartialNatives).
var (
	renderSpec            = pure.RenderSpec
	nodifyHandler         = pure.NodifyHandler
	TPartialModuleNatives = pure.TPartialNatives
)

// help names a signature's return types as inspect does
// (pure.SigReturnNames, pure.InferReturns), so the two cannot disagree.
var (
	SigReturnNames = pure.SigReturnNames
	inferReturns   = pure.InferReturns
)

// d2RetainElem gives a list or map a word rebuilds from another the
// other's element tag (pure.RetainElem): clone, filter, the list mutators
// and the iteration words, at run time and in their check-mode residuals.
var d2RetainElem = pure.RetainElem

// The write rules of a typed or weak container, which pure's flex and
// storage words (pure.InstallFlex, pure.InstallStorage) share with lang's
// setpath, push, unshift and insert-at: a write adopts the element tag
// (pure.AdoptTyped), check mode reports a write that cannot conform
// (pure.CheckTypedWrite), and a FlexList's grow words record the element
// shape (pure.FlexGrowReturns). A write whose copy of a value fails is
// refused (pure.CopyRefusal): a value nested past the depth bound with
// evaluation_limit, as every word that walks it.
var (
	copyRefusal     = pure.CopyRefusal
	d2AdoptTyped    = pure.AdoptTyped
	d2CheckWrite    = pure.CheckTypedWrite
	flexGrowReturns = pure.FlexGrowReturns
)

// The storage and accessor words are pure's sets (pure.InstallStorage,
// pure.InstallAccessor); lang adds their rows for a Micron (micronNatives).
// What lang's other words share with them: merge and inject re-tag a
// rebuilt container with its operand's element tag (pure.ReTagContainer,
// pure.TypedMergeOperand), a copy's check residual keeps a list's or map's
// tag (pure.TypedListResidual, pure.TypedMapResidual), and help and the
// macro words read a module namespace's fields (pure.ModuleExportGet,
// pure.ModuleNSFields).
var (
	d2ReTagContainer    = pure.ReTagContainer
	d2typedMergeOperand = pure.TypedMergeOperand
	d2TypedListResidual = pure.TypedListResidual
	d2TypedMapResidual  = pure.TypedMapResidual
	moduleExportGet     = pure.ModuleExportGet
	moduleNSFields      = pure.ModuleNSFields
)

// The array and map words are pure's sets (pure.InstallArray,
// pure.InstallMap). What lang keeps of them: boru:array-util registers the
// specialised array words into its own registry (pure.ArrayModuleNatives);
// boru:rand's check pass analyses a body each runs as each's own does
// (pure.AnalyseMultiRunBody); walk runs a hook's quotation body as the map
// forms run theirs (pure.RunQuotationBody); and the words that run a body
// name the entry it failed on as the map forms do, with a value past the
// depth bound's refusal passed up as it is (pure.WordErr).
var (
	ArrayModuleNatives  = pure.ArrayModuleNatives
	AnalyseMultiRunBody = pure.AnalyseMultiRunBody
	runQuotationBody    = pure.RunQuotationBody
	wordErr             = pure.WordErr
)
