package native

import "testing"

// mirrorReg is the default registry in check mode, for direct tests of the
// check-mode mirrors (design/legacy/CHECKER-COMPLETION.0.ignore): the guard
// arms a full check pass cannot reach — malformed arg shapes, unresolvable
// schemas — so the mirrors stay total under any caller. The mode ends with
// the test. The storage and accessor words' mirrors are pure's, and so are
// their tests (pure/go/storage_mirror_test.go).
func mirrorReg(t *testing.T) *Registry {
	t.Helper()
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Check.Begin())
	return r
}
