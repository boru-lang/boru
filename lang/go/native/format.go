package native

import (
	"fmt"
	"strings"

	jsonic "github.com/tabnas/jsonic/go"
	multisource "github.com/tabnas/multisource/go"

	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// The formats themselves — the readers, the writers and the format
// registry's defaults — are the pure/format module's (format_shim.go). What
// stays here is the host's side of them: the jsonic reader's resolver,
// which reads through the file capability, and RegisterFormat, which
// installs a format in the registry's capability store.

// MakeFileOpsResolver creates a multisource.Resolver backed by a FileOps
// implementation. This bridges the boru file abstraction to multisource's
// path resolution so that @"path" references in .jsonic files work.
func MakeFileOpsResolver(ops capabilities.FileOps) multisource.Resolver {
	return func(spec multisource.PathSpec, opts *multisource.MultiSourceOptions, _ *jsonic.Context) multisource.Resolution {
		res := multisource.Resolution{
			PathSpec: spec,
		}

		// Build candidate paths with implicit extensions.
		candidates := []string{spec.Full}
		if spec.Kind == "" && opts != nil {
			for _, ext := range opts.ImplicitExt {
				candidates = append(candidates, spec.Full+"."+ext)
			}
		}

		for _, path := range candidates {
			data, err := ops.ReadFile(path)
			if err == nil {
				res.Src = string(data)
				res.Found = true
				res.Full = path

				// Determine kind from extension if not set.
				if res.Kind == "" {
					ext := ""
					for i := len(path) - 1; i >= 0; i-- {
						if path[i] == '.' {
							ext = path[i+1:]
							break
						}
					}
					res.Kind = ext
				}
				return res
			}
			res.Search = append(res.Search, path)
		}
		return res
	}
}

// RegisterFormat installs f under name on r's format registry and maps each
// ext (leading dot optional, case-insensitive) to that format name. Once
// registered the format is reachable from `read` by name (via the fmt
// option) and by file extension. It pairs with the value constructor
// NewFormatParserFn, which wraps the same format's Decode as a parser
// Function value for `parse` (the parse kinds themselves are fixed).
// Returns an error when the formats capability is not installed.
func RegisterFormat(r *Registry, name string, f Format, exts ...string) error {
	if name == "" {
		return fmt.Errorf("register format: name must not be empty")
	}
	formats := HostFormats(r)
	if formats == nil {
		return fmt.Errorf("register format %q: formats capability not installed", name)
	}
	formats[name] = f // the map is host-owned and mutated in place (see capabilities.go)
	em := HostExtensions(r)
	if em == nil {
		em = DefaultExtensions()
		SetHostExtensions(r, em)
	}
	for _, e := range exts {
		em[strings.ToLower(strings.TrimPrefix(e, "."))] = name
	}
	return nil
}
