package native

import (
	"testing"

	"github.com/boru-lang/boru/basic/go/content"
)

// The arithmetic words' Micron default is pure's field-wise engine
// (pure/go/scalar_ops.go), tested there on kinds of its own. What it does
// with the content layer's kinds, whose validators rebuild its answer, is
// pinned by lang/spec/scalar-micron-ops.tsv, and here where a row would
// have to read a field back: an optional field only one side has passes
// through, from either side, and the kind's validator takes it.
func TestMicronDefaultKeepsAnOptionalField(t *testing.T) {
	r := seam5Reg(t)
	for _, src := range []string{
		`(make Urlon "http://a.com/x") add (make Urlon "http://b.com:8080/y")`, // the right one has the port
		`(make Urlon "http://b.com:8080/y") add (make Urlon "http://a.com/x")`, // the left one has it
	} {
		out, err := seam5Run(r, src)
		if err != nil || len(out) != 1 {
			t.Fatalf("%s = %v, %v", src, out, err)
		}
		if p, ok := content.MicronProperty(out[0], "port"); !ok || p.String() != "8080" {
			t.Errorf("%s: port %v (%v), want 8080 from the side that has it", src, p, ok)
		}
	}
}
