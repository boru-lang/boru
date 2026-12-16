package native

import format "github.com/boru-lang/boru/pure/format/go"

// The formats' names this package and lang's modules use (pure/format/go).
// The readers, the writers and the format registry's defaults are the
// format module's; what stays here is the host's side of them (format.go):
// the formats capability that holds a registry's table, the jsonic reader's
// resolver through the file capability, and RegisterFormat.

// Format encodes and decodes file content for a named representation; a
// registry's formats capability holds a table of them by name
// (HostFormats).
type Format = format.Format

// DecodeOpter is a Format whose decoder takes parser options: `read`
// prefers it when the caller gave options.
type DecodeOpter = format.DecodeOpter

// ReadOnlyFormat marks a Format whose Encode is unsupported: `write`
// refuses an explicit `{fmt:…}` naming one.
type ReadOnlyFormat = format.ReadOnlyFormat

// JsonicFormat is the relaxed-JSON reader, whose multisource resolver the
// host points at its file capability (MakeFileOpsResolver).
type JsonicFormat = format.JsonicFormat

// The format registry's defaults: the table a registry starts with
// (DefaultRegistryWithPolicy) and the extensions that name its formats.
var (
	DefaultFormats    = format.DefaultFormats
	DefaultExtensions = format.DefaultExtensions
)

// TabnasParser is the shape of a tabnas decoder, and TabnasKinds the
// decoders themselves: boru:parselang's built-in kinds are built from them,
// as `read`'s parser-backed formats are (DefaultFormats).
type TabnasParser = format.TabnasParser

var TabnasKinds = format.TabnasKinds

// OptsToMap is a `parse` or `emit` options map as the Go data a decoder or
// an encoder reads, refused past the depth bound for the word named.
var OptsToMap = format.OptsToMap

// The emitter: boru:emitlang's built-in kinds, the options each declares,
// the kind a bare `emit` picks for a value, and the code of an encoder's
// refusal.
var (
	EmitKinds          = format.EmitKinds
	EmitOptsSchema     = format.EmitOptsSchema
	EmitAutoOptsSchema = format.EmitAutoOptsSchema
	NaturalEmitKind    = format.NaturalEmitKind
	EmitErrorCode      = format.EmitErrorCode
	EmitKindNames      = format.EmitKindNames
)
