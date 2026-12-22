package io

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	capabilities "github.com/boru-lang/boru/praxis/go/capabilities"
)

func TestW9FolderHandlersWrongPathType(t *testing.T) {
	r := seam5Reg(t)
	// folderHandler: non-Pathon path (554.24,556.3).
	if _, err := folderHandler([]core.Value{core.NewInteger(1)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "expected Path") {
		t.Fatalf("folderHandler wrong type: %v", err)
	}
	// folderOptsHandler: non-Pathon path (538.24,540.3).
	optsMap := core.NewOrderedMap()
	if _, err := folderOptsHandler([]core.Value{core.NewMap(optsMap), core.NewInteger(1)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "expected Path") {
		t.Fatalf("folderOptsHandler wrong type: %v", err)
	}
}

func TestW9DoFolderMkdirAllError(t *testing.T) {
	// A hermetic FileOps whose MkdirAll errors drives the parents=true
	// error arm (568.53,570.4) without touching the real FS.
	r := seam5Reg(t)
	w9SetFileOps(t, r, w9FailMkdirOps{})
	out, err := folderHandler([]core.Value{core.NewPathon([]string{"a", "b"}, false)}, nil, nil, r)
	if err != nil || len(out) != 1 || !core.IsError(out[0]) {
		t.Fatalf("folderHandler mkdir-fail: expected Error value, got %v / %v", out, err)
	}
}

func TestW9FolderOptsPlainMapParentsFalse(t *testing.T) {
	// A plain concrete Map {parents:false} exercises the opts-map
	// extraction (542.50,543.75 / 543.75,545.4) — existing tests pass an
	// Options value, whose AsMap returns nil. parents=false then takes the
	// else branch of doFolder; the hermetic MkdirAll errors (571 / 576).
	r := seam5Reg(t)
	w9SetFileOps(t, r, w9FailMkdirOps{})
	om := core.NewOrderedMap()
	om.Set("parents", core.NewBoolean(false))
	out, err := folderOptsHandler([]core.Value{core.NewMap(om), core.NewPathon([]string{"z"}, false)}, nil, nil, r)
	if err != nil || len(out) != 1 || !core.IsError(out[0]) {
		t.Fatalf("folderOpts parents=false no-FS: expected Error value, got %v / %v", out, err)
	}
}

func TestW9DoFolderResolvePathError(t *testing.T) {
	// parents=false with a FileOps whose ResolvePath fails (573.17,575.4).
	r := seam5Reg(t)
	if err := r.Capabilities.Set(praxis.CapFileOps, capabilities.FileOps(w9FailResolveOps{})); err != nil {
		t.Fatalf("set CapFileOps: %v", err)
	}
	om := core.NewOrderedMap()
	om.Set("parents", core.NewBoolean(false))
	out, err := folderOptsHandler([]core.Value{core.NewMap(om), core.NewPathon([]string{"z"}, false)}, nil, nil, r)
	if err != nil || len(out) != 1 || !core.IsError(out[0]) {
		t.Fatalf("folderOpts ResolvePath-fail: expected Error value, got %v / %v", out, err)
	}
}
