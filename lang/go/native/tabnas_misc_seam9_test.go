package native

import (
	"testing"
)

// Seam-9 coverage (W9_nativeC) for native_misc.go (write handler error
// propagation) and the file loader's error on a missing file. The format
// module's tests hold the rest of this wave (OptsToMap).

func TestW9WriteHandlersFileOpsError(t *testing.T) {
	newR := func() *Registry {
		r := seam5Reg(t)
		w9SetFileOps(t, r, w9FailMkdirOps{}) // WriteFile errors
		return r
	}
	emptyOpts := NewMap(NewOrderedMap())

	// writeAnyHandler (340.16,342.3).
	if _, err := writeAnyHandler([]Value{NewString("f"), NewInteger(1)}, nil, nil, newR()); err == nil {
		t.Fatalf("writeAnyHandler with failing FS must error")
	}
	// writeOptsHandler (307.16,309.3).
	if _, err := writeOptsHandler([]Value{NewString("f"), NewString("data"), emptyOpts}, nil, nil, newR()); err == nil {
		t.Fatalf("writeOptsHandler with failing FS must error")
	}
	// writeAnyOptsHandler (358.16,360.3).
	if _, err := writeAnyOptsHandler([]Value{NewString("f"), NewInteger(1), emptyOpts}, nil, nil, newR()); err == nil {
		t.Fatalf("writeAnyOptsHandler with failing FS must error")
	}
}

func TestW9ImportMissingFile(t *testing.T) {
	r := seam5Reg(t)
	// A nonexistent file path fails the file loader's Load (loadFileModule).
	if _, err := seam5Run(r, `import "/nonexistent/w9-xyz-999.boru"`); err == nil {
		t.Fatalf("import of a missing file must error")
	}
}
