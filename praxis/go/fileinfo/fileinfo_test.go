package fileinfo

import (
	"path/filepath"
	"slices"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// The file-info set on the kernel's registry alone (core.NewRegistry):
// the words read the registry's BaseFile and BaseDir and need nothing a
// language layer installs. The tests moved here from lang/go/native
// (tail_wave4_test.go), where they ran on the whole language; the paths
// are built with path/filepath, so they hold on every platform.

// fileInfoRegistry is a kernel registry with the file-info set.
func fileInfoRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := Install(r); err != nil {
		t.Fatal(err)
	}
	r.InitRootContext()
	r.MarkReady()
	return r
}

// runOne runs src on r and returns the one value it leaves.
func runOne(t *testing.T, r *core.Registry, src string) core.Value {
	t.Helper()
	program, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil || len(out) != 1 {
		t.Fatalf("%s = %v, %v; want one value", src, out, err)
	}
	return out[0]
}

// wantPath wants v to be the Path whose segments are parts, absolute or
// not as abs says.
func wantPath(t *testing.T, what string, v core.Value, parts []string, abs bool) {
	t.Helper()
	info, err := core.AsPathon(v)
	if err != nil {
		t.Fatalf("%s = %s, not a Path: %v", what, core.Canon([]core.Value{v}), err)
	}
	if !slices.Equal(info.Parts, parts) || info.Abs != abs {
		t.Errorf("%s = %q (absolute %v), want %q (absolute %v)", what, info.Parts, info.Abs, parts, abs)
	}
}

func TestFileInfoWords(t *testing.T) {
	// The file's own location: its name, and its directory, absolute as
	// the file's path is.
	dir := filepath.Join(t.TempDir(), "mods")
	r := fileInfoRegistry(t)
	r.BaseFile = filepath.Join(dir, "m.boru")
	if got := core.Canon([]core.Value{runOne(t, r, `__file`)}); got != `'m.boru'` {
		t.Errorf("__file = %s, want 'm.boru'", got)
	}
	folder := runOne(t, r, `__folder`)
	wantPath(t, "__folder", folder, splitPathSegments(dir), true)
	if info, _ := core.AsPathon(folder); info.Parts[len(info.Parts)-1] != "mods" {
		t.Errorf("__folder ends in %q, want mods", info.Parts[len(info.Parts)-1])
	}

	// BaseDir fallback (no BaseFile), relative directory.
	r2 := fileInfoRegistry(t)
	r2.BaseDir = filepath.Join("relmods", "sub")
	wantPath(t, "__folder from BaseDir", runOne(t, r2, `__folder`), []string{"relmods", "sub"}, false)
	if got := core.Canon([]core.Value{runOne(t, r2, `__file`)}); got != `''` {
		t.Errorf("__file with only a BaseDir = %s, want ''", got)
	}

	// No source location at all: empty Path / empty String, never an error.
	r3 := fileInfoRegistry(t)
	wantPath(t, "__folder with no source", runOne(t, r3, `__folder`), nil, false)
	if got := core.Canon([]core.Value{runOne(t, r3, `__file`)}); got != `''` {
		t.Errorf("__file with no source = %s, want ''", got)
	}

	// splitPathSegments drops empties and the leading separator.
	if got := splitPathSegments("/a//b/c/"); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("splitPathSegments = %v", got)
	}
}

// Called with no registry, the handlers answer as for a registry with no
// source location.
func TestFileInfoHandlersWithoutARegistry(t *testing.T) {
	out, err := srcFolderHandler(nil, nil, nil, nil)
	if err != nil || len(out) != 1 {
		t.Fatalf("srcFolderHandler(nil) = %v, %v", out, err)
	}
	wantPath(t, "__folder with no registry", out[0], nil, false)
	out, err = srcFileHandler(nil, nil, nil, nil)
	if err != nil || core.Canon(out) != `''` {
		t.Errorf("srcFileHandler(nil) = %s, %v; want ''", core.Canon(out), err)
	}
}

// A second install changes nothing: each word has its one signature.
func TestInstallTwice(t *testing.T) {
	r := fileInfoRegistry(t)
	if err := Install(r); err != nil {
		t.Fatalf("second install: %v", err)
	}
	for _, name := range []string{"__folder", "__file"} {
		if def := r.Lookup(name); def == nil || len(def.Signatures) != 1 {
			t.Errorf("%s after two installs: %+v, want one signature", name, def)
		}
	}
}
