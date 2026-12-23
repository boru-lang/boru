package modules

// A module word that applies a function value — a mounted file system's
// handler — chooses the signature it runs as a call would, and a test of
// a signature tried before the first that admits the arguments, refused
// past core.MaxValueDepth, is the word's error (NUR535). Before, the
// refusal read as no, and a catch-all after the refused signature took the
// value. FnUtil's combinators, a grammar's actions and matchers, boru:net's
// codecs and serve-raw handlers, a TUI app's update and view, and a
// model's actions do the same; their tests live with their modules, in
// pure/go/modules (fn_words_test.go), pure/format/go/grammar
// (parse_depth_test.go), praxis/go/modules/net (depth_test.go),
// praxis/go/modules/tui (depth_test.go) and praxis/sdk/go/model
// (depth_test.go).
//
// Each test declares a predicate type, Deep, whose body canonicalizes x, a
// list nested to the depth the registry was built with: at the bound a
// member test of Deep admits every value, and past it the test is refused.
// So a callback whose first signature is over Deep answers by that
// signature at the bound and is refused past it, where main answered by
// the catch-all.

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
)

// cbdReg is a resolver-wired registry that holds x, a list levels deep,
// and Deep, the predicate type over it.
func cbdReg(t *testing.T, levels int) *native.Registry {
	t.Helper()
	r := mcovReg(t)
	r.Defs.Push("x", depthNestList(levels))
	mcovRun(t, r, `def Deep fnpred v:Any [canon x drop v]`)
	return r
}

// cbdExec runs src on r.
func cbdExec(t *testing.T, r *native.Registry, src string) ([]native.Value, error) {
	t.Helper()
	vals, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return native.NewTop(r).Run(vals)
}

// cbdRun runs src at the bound, where it answers atBound, and past it,
// where it raises the refusal.
func cbdRun(t *testing.T, name, src, atBound string) {
	t.Helper()
	out, err := cbdExec(t, cbdReg(t, core.MaxValueDepth-1), src)
	if err != nil || len(out) == 0 || native.ValToString(out[len(out)-1]) != atBound {
		t.Errorf("%s at the bound: %v, %v; want %s", name, out, err, atBound)
	}
	if out, err := cbdExec(t, cbdReg(t, core.MaxValueDepth+1), src); !core.IsValueTooDeep(err) {
		t.Errorf("%s past the bound: %v, %v; want the refusal", name, out, err)
	}
}

// A mounted file system's handler is chosen as a call would choose it, and
// its refused test is the read's error as it is, not a read_error: it is
// no failure of the file's (fileOpError).
func TestMountedReadRefusesPastBound(t *testing.T) {
	cbdRun(t, "IO.read", `import "boru:io" `+
		`def k fn [[p:Deep] [String] ['deny'] [p:Any] [String] ['allow']] `+
		`IO.mount {read: k/v} size (IO.read (make Pathon "x"))`, "4")
}
