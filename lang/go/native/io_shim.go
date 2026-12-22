package native

import (
	iomod "github.com/boru-lang/boru/praxis/go/modules/io"
	format "github.com/boru-lang/boru/pure/format/go"
)

// The slots and reads of boru:io (praxis/go/modules/io) that this package
// still reaches: the format registry, the extension map and the shared
// standard-input reader, which DefaultRegistryWithPolicy fills and the
// module loader hands a module body, and the read the loader decodes a
// data file or a module's resource with. The words themselves are the
// module's; the hosts that build on this package reach its slots through
// these names.

// The keys of boru:io's capability slots.
const (
	CapFormats    = iomod.CapFormats
	CapExtensions = iomod.CapExtensions
	CapStdinLines = iomod.CapStdinLines
)

// HostFormats is iomod.HostFormats: the format registry installed on r,
// or nil.
func HostFormats(r *Registry) map[string]Format { return iomod.HostFormats(r) }

// SetHostFormats is iomod.SetHostFormats: it installs the format
// registry, unless the policy uninstalls formats.
func SetHostFormats(r *Registry, formats map[string]Format) { iomod.SetHostFormats(r, formats) }

// HostExtensions is iomod.HostExtensions: the extension map installed on
// r, or nil.
func HostExtensions(r *Registry) map[string]string { return iomod.HostExtensions(r) }

// SetHostExtensions is iomod.SetHostExtensions: it installs the extension
// map, unless the policy uninstalls formats.
func SetHostExtensions(r *Registry, exts map[string]string) { iomod.SetHostExtensions(r, exts) }

// RegisterFormat is iomod.RegisterFormat: it installs f under name and
// maps each of exts to it.
func RegisterFormat(r *Registry, name string, f format.Format, exts ...string) error {
	return iomod.RegisterFormat(r, name, f, exts...)
}

var (
	// formatFromExt is the format a path's extension maps to ("" when
	// none).
	formatFromExt = iomod.FormatFromExt
	// readFile reads a path with a named format, as IO.read does.
	readFile = iomod.Read
	// installStdinLines fills the shared standard-input reader's slot.
	installStdinLines = iomod.InstallStdinLines
)
