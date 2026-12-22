package io

import (
	"fmt"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	format "github.com/boru-lang/boru/pure/format/go"
	jsonic "github.com/tabnas/jsonic/go"
	multisource "github.com/tabnas/multisource/go"
)

// The formats themselves — the readers, the writers and the format
// registry's defaults — are the pure/format module's. What this file holds
// is the host's side of them: the jsonic reader's resolver,
// which reads through the file capability, the format a read decodes with
// (readingFormat), and RegisterFormat, which installs a format in the
// registry's capability store.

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

// readingFormat is the format a read decodes with: f itself, or, when f is
// a jsonic format with no resolver of its own, a jsonic format whose
// resolver reads through r's effective file access for this read alone.
//
// A jsonic document's @"path" include is a read the program makes, so it
// is made as the read of the document that names it was: through the
// policy wrapped round the host's file capability, the in-memory or
// overlay file system a program puts over it (`__sys.fs`), a mount
// (`IO.mount`) and, under `boru check`, the overlay that models a module
// body's writes — whatever EffectiveFileOps answers for the reading
// registry at the time of the read. A refused include reads as one that is
// not there (multisource_not_found): multisource has no word for a refusal,
// and a program learns nothing of the paths outside what it may read.
//
// The binding is made per read because the format table is shared: a
// module body takes its importer's formats, and a fork reads on a
// goroutine of its own. A resolver installed on the table holds the file
// access it was given when it was installed, and the table's jsonic held
// the operating system's (NUR561): a policy that refused a path let a
// document read it through an include, a sandbox that refused every read
// let a document on stdin do the same, and an include under `__sys.fs`
// `mem` read the disk rather than memory. A format a host installed with
// a resolver of its own keeps it: what that resolver reads is the host's
// decision, as the format's documentation says.
func readingFormat(r *core.Registry, f format.Format) format.Format {
	jf, ok := f.(*format.JsonicFormat)
	if !ok || jf.Resolver != nil {
		return f
	}
	return &format.JsonicFormat{Resolver: MakeFileOpsResolver(praxis.EffectiveFileOps(r))}
}

// RegisterFormat installs f under name on r's format registry and maps each
// ext (leading dot optional, case-insensitive) to that format name. Once
// registered the format is reachable from `read` by name (via the fmt
// option) and by file extension. It pairs with the value constructor
// NewFormatParserFn, which wraps the same format's Decode as a parser
// Function value for `parse` (the parse kinds themselves are fixed).
// Returns an error when the formats capability is not installed.
func RegisterFormat(r *core.Registry, name string, f format.Format, exts ...string) error {
	if name == "" {
		return fmt.Errorf("register format: name must not be empty")
	}
	formats := HostFormats(r)
	if formats == nil {
		return fmt.Errorf("register format %q: formats capability not installed", name)
	}
	formats[name] = f // the map is host-owned and mutated in place (see HostFormats)
	em := HostExtensions(r)
	if em == nil {
		em = format.DefaultExtensions()
		SetHostExtensions(r, em)
	}
	for _, e := range exts {
		em[strings.ToLower(strings.TrimPrefix(e, "."))] = name
	}
	return nil
}
