package native

import (
	"testing"
)

// Seam-9 coverage (W9_nativeC) for the file loader's error on a missing
// file. The format module's tests hold the rest of this wave (OptsToMap),
// and boru:io's (praxis/go/modules/io) the write handler's error.

func TestW9ImportMissingFile(t *testing.T) {
	r := seam5Reg(t)
	// A nonexistent file path fails the file loader's Load (praxis/go/loader).
	if _, err := seam5Run(r, `import "/nonexistent/w9-xyz-999.boru"`); err == nil {
		t.Fatalf("import of a missing file must error")
	}
}
