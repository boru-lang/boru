package native

import format "github.com/boru-lang/boru/pure/format/go"

// The formats' names this package and lang's modules use (pure/format/go).
// The readers, the writers and the format registry's defaults are the
// format module's; the host's side of them — the formats capability that
// holds a registry's table, the jsonic reader's resolver through the file
// capability, and RegisterFormat — is boru:io's (praxis/go/modules/io),
// reached through io_shim.go.

// Format encodes and decodes file content for a named representation; a
// registry's formats capability holds a table of them by name
// (HostFormats).
type Format = format.Format

// The format registry's defaults: the table a registry starts with
// (DefaultRegistryWithPolicy) and the extensions that name its formats.
var (
	DefaultFormats    = format.DefaultFormats
	DefaultExtensions = format.DefaultExtensions
)

// OptsToMap is a `parse` or `emit` options map as the Go data a decoder or
// an encoder reads, refused past the depth bound for the word named.
var OptsToMap = format.OptsToMap
