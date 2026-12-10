package native

import (
	"testing"

	parser "github.com/boru-lang/boru/parser/go"
)

// Wave-3 shared driver for the *_wave3_test.go and *_wave4_test.go
// coverage suites (design/TEST-SEAMS.10.md). The array words' wave-3 suite,
// which held it, is pure's (pure/go/array_wave3_test.go).

// w3Run parses src and runs it on r, returning the canonical stack render
// and any run error. Parse errors fail the test immediately: every source
// string a caller passes is expected to parse.
func w3Run(t *testing.T, r *Registry, src string) (string, error) {
	t.Helper()
	toks, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	out, runErr := NewTop(r).Run(toks)
	return Canon(out), runErr
}
