package debugserve

import (
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// testRegistry builds the registry these tests serve: the kernel's words,
// basic's and pure's — every program the tests run (def, add, div) needs
// no more, and the server serves whatever registry its host hands it. The
// parser is left unwired; a test that evaluates source wires it with
// SetParseFunc, and one that leaves it unwired reaches the "parser not
// configured" arm.
func testRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := basic.Register(r); err != nil {
		t.Fatal(err)
	}
	if err := pure.Register(r); err != nil {
		t.Fatal(err)
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	r.InitRootContext()
	r.MarkReady()
	return r
}
