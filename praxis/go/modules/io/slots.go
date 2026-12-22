package io

import (
	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	format "github.com/boru-lang/boru/pure/format/go"
)

// The module's capability slots. A host fills them on the registry its
// programs run on; the words read them from the registry a word runs on,
// and a module body's registry takes them from its importer's
// (lang's module loader copies the formats and extensions over its own
// defaults and shares the stdin reader).
const (
	// CapFormats holds the format registry, a map[string]format.Format
	// keyed by format name.
	CapFormats = "engine.formats"
	// CapExtensions holds the map from a file's extension (lowercase,
	// without its dot) to a format's name.
	CapExtensions = "engine.extensions"
	// CapStdinLines holds the one buffered reader over a registry's
	// input (InstallStdinLines).
	CapStdinLines = "engine.stdinlines"
)

// HostFormats returns the format registry installed on r, or nil if
// none. The map is owned by the host and may be mutated in place to
// register or replace individual formats.
func HostFormats(r *core.Registry) map[string]format.Format {
	formats, _, _ := core.Cap[map[string]format.Format](r, CapFormats)
	return formats
}

// SetHostFormats installs the format registry as a single capability.
// When a policy has formats.install=false, the slot is removed so
// HostFormats returns nil and read/write handlers raise
// capability_not_installed.
func SetHostFormats(r *core.Registry, formats map[string]format.Format) {
	if pol := praxis.HostPolicy(r); pol != nil && !pol.Installed("formats") {
		_, _ = r.Capabilities.Delete(CapFormats)
		return
	}
	_ = r.Capabilities.Set(CapFormats, formats)
}

// HostExtensions returns the file-extension→format-name map installed on
// r, or nil if none. The map is owned by the host and may be mutated in
// place (e.g. by RegisterFormat) to add or override extension mappings.
// Keys are lowercase, without the leading dot.
func HostExtensions(r *core.Registry) map[string]string {
	exts, _, _ := core.Cap[map[string]string](r, CapExtensions)
	return exts
}

// SetHostExtensions installs the extension→format map. It shares the
// `formats` policy scope with SetHostFormats: when formats.install=false
// the slot is removed so read falls back to text for every extension.
func SetHostExtensions(r *core.Registry, exts map[string]string) {
	if pol := praxis.HostPolicy(r); pol != nil && !pol.Installed("formats") {
		_, _ = r.Capabilities.Delete(CapExtensions)
		return
	}
	_ = r.Capabilities.Set(CapExtensions, exts)
}
