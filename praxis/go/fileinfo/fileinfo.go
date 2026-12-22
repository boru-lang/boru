// Package fileinfo holds the source-location words, __folder and __file.
// They report where the boru source file they are written in is:
//
//   - __folder → the directory of the current file, as a Path, absolute
//     when the file's path is;
//   - __file   → the base name of the current file, as a String.
//
// The answer is per file. Inside a module loaded from disk, both report
// that module's own file: the module loader sets the registry's BaseFile
// to the loaded file's path, and the module body's registry inherits it
// (pure's RunModuleBody). With no BaseFile, __folder reports the
// registry's BaseDir. At the REPL, or for a program evaluated from a
// string, where there is no source file, __folder answers an empty Path
// and __file an empty String. Neither is ever an error.
//
// The set is praxis's, not pure's (design/CLI-BASE-LAYER.0.md §3.3,
// §3.6). It tells a script where on the host's file system it is kept,
// and it reads the path by the host system's rules (path/filepath),
// which the purity gate does not allow. The package imports only the
// kernel and the standard library's path handling, so a host that
// installs it links no file, network or process code.
package fileinfo

import (
	"path/filepath"
	"strings"

	core "github.com/boru-lang/boru/core/go"
)

// Install installs __folder and __file. The set is installed once per
// registry (core's Install), under "praxis/file-info".
func Install(r *core.Registry) error {
	return r.Install("praxis/file-info", func(r *core.Registry) error {
		for _, n := range fileInfoNatives {
			r.RegisterNativeFunc(n)
		}
		return nil
	})
}

// fileInfoNatives are the words __folder and __file.
var fileInfoNatives = []core.NativeFunc{
	{
		Name: "__folder",
		Signatures: []core.Signature{{
			Args:    []*core.Type{},
			Impl:    core.Go(srcFolderHandler),
			Returns: []*core.Type{core.TPathon}, BarrierPos: 0,
		}},
	},
	{
		Name: "__file",
		Signatures: []core.Signature{{
			Args:    []*core.Type{},
			Impl:    core.Go(srcFileHandler),
			Returns: []*core.Type{core.TString}, BarrierPos: 0,
		}},
	},
}

// srcFolderHandler returns the current file's directory as a Path, or the
// registry's BaseDir when it has no BaseFile. With neither it returns an
// empty Path.
func srcFolderHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	dir := ""
	if r != nil && r.BaseFile != "" {
		dir = filepath.Dir(r.BaseFile)
	} else if r != nil {
		dir = r.BaseDir
	}
	if dir == "" {
		return []core.Value{core.NewPathon(nil, false)}, nil
	}
	abs := filepath.IsAbs(dir)
	parts := splitPathSegments(dir)
	return []core.Value{core.NewPathon(parts, abs)}, nil
}

// srcFileHandler returns the current file's base name as a String. With no
// source file it returns the empty string.
func srcFileHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if r == nil || r.BaseFile == "" {
		return []core.Value{core.NewString("")}, nil
	}
	return []core.Value{core.NewString(filepath.Base(r.BaseFile))}, nil
}

// splitPathSegments breaks an OS path into its non-empty segments,
// dropping the leading separator (the abs flag carries "/"-rootedness).
func splitPathSegments(p string) []string {
	cleaned := filepath.ToSlash(filepath.Clean(p))
	raw := strings.Split(cleaned, "/")
	parts := make([]string, 0, len(raw))
	for _, s := range raw {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return parts
}
