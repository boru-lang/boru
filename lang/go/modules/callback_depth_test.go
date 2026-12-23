package modules

// A module word that applies a function value — a mounted file system's
// handler, a model action, a TUI app's update and view — chooses
// the signature it runs as a call would, and a test of a signature tried
// before the first that admits the arguments, refused past
// core.MaxValueDepth, is the word's error (NUR535). Before, the refusal
// read as no, and a catch-all after the refused signature took the value.
// FnUtil's combinators, a grammar's actions and matchers, and boru:net's
// codecs and serve-raw handlers do the same; their tests live with their
// modules, in pure/go/modules (fn_words_test.go), pure/format/go/grammar
// (parse_depth_test.go) and praxis/go/modules/net (depth_test.go).
//
// Each test declares a predicate type, Deep, whose body canonicalizes x, a
// list nested to the depth the registry was built with: at the bound a
// member test of Deep admits every value, and past it the test is refused.
// So a callback whose first signature is over Deep answers by that
// signature at the bound and is refused past it, where main answered by
// the catch-all.

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/tuikit"
)

// cbdLevels are the depths each test runs at: at the bound, where the
// signature over Deep answers, and past it, where its test is refused.
var cbdLevels = []int{core.MaxValueDepth - 1, core.MaxValueDepth + 1}

// cbdSetup gives r x, a list levels deep, and Deep, the predicate type
// over it.
func cbdSetup(t *testing.T, r *native.Registry, levels int) *native.Registry {
	t.Helper()
	r.Defs.Push("x", depthNestList(levels))
	mcovRun(t, r, `def Deep fnpred v:Any [canon x drop v]`)
	return r
}

// cbdReg is a resolver-wired registry set up at levels.
func cbdReg(t *testing.T, levels int) *native.Registry {
	t.Helper()
	return cbdSetup(t, mcovReg(t), levels)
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

// A model action is applied as a call would apply it: its refused test is
// an error of the build's, where the catch-all answered.
func TestModelActionRefusesPastBound(t *testing.T) {
	src := mw4Imp + `def m (Model.new {src:'a: 1', ` +
		`actions:{k:(fn [[p:Deep] [Any] [false] [p:Any] [Any] [true]])}}) (Model.run m)`
	for _, levels := range cbdLevels {
		r, _ := mw4Reg(t)
		out := mcovRun(t, cbdSetup(t, r, levels), src)
		res, err := native.AsMap(out[len(out)-1])
		if err != nil {
			t.Fatalf("run result not a Map: %v", err)
		}
		okV, _ := res.Get("ok")
		errsV, _ := res.Get("errs")
		ok, _ := okV.AsConcreteBoolean()
		refused := strings.Contains(native.ValToString(errsV), "action: [boru/evaluation_limit]")
		if ok || refused != (levels > core.MaxValueDepth) {
			t.Errorf("at %d levels: ok %v, errs %s", levels, ok, native.ValToString(errsV))
		}
	}
}

// A TUI app's update and view are applied as a call would apply them: a
// refused test is run's error.
func TestTuiCallbackRefusesPastBound(t *testing.T) {
	for _, c := range []struct {
		name, src string
		atBound   int64
	}{
		{"update", `Tui.run {init: 0  view: ([s:Any] => [Tui.spacer])  ` +
			`update: (fn [[s:Deep e:Map] [Any] [Tui.quit 1] [s:Any e:Map] [Any] [Tui.quit 2]])}`, 1},
		{"view", `Tui.run {init: 5  update: ([s:Any e:Map] => [ case e.key [ "q" [ drop Tui.quit s ] s ] ])  ` +
			`view: (fn [[s:Deep] [Any] [Tui.spacer] [s:Any] [Any] [raise "the catch-all"]])}`, 5},
	} {
		for _, levels := range cbdLevels {
			vb := tuikit.NewVirtualBackend(4, 2)
			vb.Inject(tuikit.Event{Tag: "key", Key: "q", Char: "q"})
			reg := cbdSetup(t, trcRegWithBackend(t, vb), levels)
			out, err := runTuiStepsOn(t, reg, []string{`import "boru:tui"`, c.src})
			if levels > core.MaxValueDepth {
				if !core.IsValueTooDeep(err) {
					t.Errorf("%s past the bound: %v, %v; want the refusal", c.name, out, err)
				}
				continue
			}
			if err != nil || len(out) == 0 {
				t.Errorf("%s at the bound: %v, %v", c.name, out, err)
				continue
			}
			if n, nErr := out[len(out)-1].AsConcreteInteger(); nErr != nil || n != c.atBound {
				t.Errorf("%s at the bound: %v; want %d", c.name, out, c.atBound)
			}
		}
	}
}
