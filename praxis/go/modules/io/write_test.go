package io

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	capabilities "github.com/boru-lang/boru/praxis/go/capabilities"
	format "github.com/boru-lang/boru/pure/format/go"
)

func TestMiscCovCheckWritableFormat(t *testing.T) {
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	// Implicit or unknown formats pass the gate.
	if err := checkWritableFormat(r, "ini", false); err != nil {
		t.Errorf("implicit format must pass: %v", err)
	}
	if err := checkWritableFormat(r, "zz-not-a-format", true); err != nil {
		t.Errorf("unknown format must pass (doWrite's concern): %v", err)
	}
	// An explicit parser-backed (read-only) format is rejected.
	rejected := false
	for name, f := range HostFormats(r) {
		if ro, ok := f.(format.ReadOnlyFormat); ok && ro.ReadOnly() {
			if err := checkWritableFormat(r, name, true); err == nil ||
				!strings.Contains(err.Error(), "read-only") {
				t.Errorf("read-only format %q: err = %v, want 'read-only'", name, err)
			}
			rejected = true
			break
		}
	}
	if !rejected {
		t.Skip("no read-only format registered in the default host formats")
	}
}

// write with an explicitly read-only format is declined; an unknown format
// surfaces doWrite's error.
func TestMiscCovWriteFormatGates(t *testing.T) {
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	mem := capabilities.NewMem()
	praxis.SetHostFileOps(r, mem)
	registerIOWords(r)

	var roName string
	for name, f := range HostFormats(r) {
		if ro, ok := f.(format.ReadOnlyFormat); ok && ro.ReadOnly() {
			roName = name
			break
		}
	}
	if roName != "" {
		opts := core.NewOrderedMap()
		opts.Set("fmt", core.NewString(roName))
		_, herr := writeOptsHandler([]core.Value{core.NewString("o.dat"), core.NewString("data"), core.NewMap(opts)}, nil, nil, r)
		if herr == nil || !strings.Contains(herr.Error(), "read-only") {
			t.Errorf("writeOptsHandler(read-only fmt %q) err = %v", roName, herr)
		}
		_, herr = writeAnyOptsHandler([]core.Value{core.NewString("o.dat"), core.NewInteger(5), core.NewMap(opts)}, nil, nil, r)
		if herr == nil || !strings.Contains(herr.Error(), "read-only") {
			t.Errorf("writeAnyOptsHandler(read-only fmt %q) err = %v", roName, herr)
		}
	}

	// The happy path through writeAnyOptsHandler upgrades text to jsonic.
	opts2 := core.NewOrderedMap()
	out, herr := writeAnyOptsHandler([]core.Value{pathV("o.j"), core.NewInteger(5), core.NewMap(opts2)}, nil, nil, r)
	if herr != nil || len(out) != 1 {
		t.Fatalf("writeAnyOptsHandler happy path = %v, %v", out, herr)
	}
	if _, ok := mem.Files["o.j"]; !ok {
		t.Error("writeAnyOptsHandler must write the file")
	}
}

func TestW9WriteHandlersFileOpsError(t *testing.T) {
	newR := func() *core.Registry {
		r := seam5Reg(t)
		w9SetFileOps(t, r, w9FailMkdirOps{}) // WriteFile errors
		return r
	}
	emptyOpts := core.NewMap(core.NewOrderedMap())

	// writeAnyHandler (340.16,342.3).
	if _, err := writeAnyHandler([]core.Value{core.NewString("f"), core.NewInteger(1)}, nil, nil, newR()); err == nil {
		t.Fatalf("writeAnyHandler with failing FS must error")
	}
	// writeOptsHandler (307.16,309.3).
	if _, err := writeOptsHandler([]core.Value{core.NewString("f"), core.NewString("data"), emptyOpts}, nil, nil, newR()); err == nil {
		t.Fatalf("writeOptsHandler with failing FS must error")
	}
	// writeAnyOptsHandler (358.16,360.3).
	if _, err := writeAnyOptsHandler([]core.Value{core.NewString("f"), core.NewInteger(1), emptyOpts}, nil, nil, newR()); err == nil {
		t.Fatalf("writeAnyOptsHandler with failing FS must error")
	}
}
