package modules

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// fnWordsRegistry is a registry with boru:fn-util imported and, bound from
// Go as `def` binds them on the whole language, the functions the module's
// corpus rows (lang/spec/module-fn.tsv) define: sub2, addone, double, sq
// and gt2, one of a single parameter and two of two signatures.
func fnWordsRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r := moduleRegistry(t, FnUtil())
	for name, spec := range map[string]string{
		"sub2":   `[[a:Integer b:Integer] [Integer] [a sub b]]`,
		"addone": `[[x:Integer] [Integer] [x add 1]]`,
		"double": `[[x:Integer] [Integer] [x mul 2]]`,
		"sq":     `[[x:Integer] [Integer] [x mul x]]`,
		"gt2":    `[[a:Integer b:Integer] [Boolean] [a gt b]]`,
		"one":    `[[x:Integer] [Integer] [x]]`,
		"two":    `[[a:Integer] [Integer] [a] [s:String] [String] [s]]`,
	} {
		core.InstallDef(r, name, fnOf(t, r, spec))
	}
	return r
}

// Each combinator builds a function value that a call applies, and
// answers as its corpus row does on the whole language.
func TestFnUtilWords(t *testing.T) {
	for _, c := range []struct{ build, call, want string }{
		{"FnUtil.flip sub2/v", "(f 3 10)", "7"},
		{"FnUtil.partial sub2/v 10", "(f 3)", "7"},
		{"FnUtil.pipe addone/v double/v", "(f 5)", "12"},
		{"FnUtil.compose addone/v double/v", "(f 5)", "11"},
		{"FnUtil.on gt2/v sq/v", "(f 3 5)", "false"},
		{"FnUtil.on gt2/v sq/v", "(f 5 3)", "true"},
	} {
		r := fnWordsRegistry(t)
		bindSrc(t, r, "f", c.build)
		out, err := runSrc(t, r, c.call)
		if err != nil || core.Canon(out) != c.want {
			t.Errorf("%s, then %s = %s (%v), want %s", c.build, c.call, core.Canon(out), err, c.want)
		}
	}
}

// curry takes a function of one signature and two parameters or more.
func TestFnUtilCurryRefuses(t *testing.T) {
	for src, want := range map[string]string{
		"FnUtil.curry one/v": "FnUtil.curry: the function must take at least 2 parameters, got 1",
		"FnUtil.curry two/v": "FnUtil.curry: the function must have exactly one signature, got 2 overloads",
	} {
		if _, err := runSrc(t, fnWordsRegistry(t), src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", src, err, want)
		}
	}
}

// FnUtil applies its operands as a call would (invokeFnUtil), here
// compose's outer function, k: a test of a signature tried before the
// first that admits the argument, refused past core.MaxValueDepth, is the
// word's error (NUR535), where the refusal read as no and k's catch-all
// took the value. Deep is a predicate type whose test compares x, a list
// nested levels deep, with itself: within the bound every value is a
// member, and past it the test is refused.
func TestFnUtilOperandRefusesPastBound(t *testing.T) {
	for _, levels := range []int{core.MaxValueDepth - 1, core.MaxValueDepth + 1} {
		r := moduleRegistry(t, FnUtil())
		r.Defs.Push("x", depthNestList(levels))
		if err := core.InstallType(r, "Deep", core.MarkPredicateFn(fnOf(t, r, `[[v:Any] [Any] [x deq x]]`))); err != nil {
			t.Fatal(err)
		}
		core.InstallDef(r, "k", fnOf(t, r, `[[p:Deep] [Any] [false] [p:Any] [Any] [true]]`))
		core.InstallDef(r, "i", fnOf(t, r, `[[v:Any] [Any] [v]]`))
		bindSrc(t, r, "h", "FnUtil.compose k/v i/v")
		before := core.ValueDepthRefusals()
		out, err := runSrc(t, r, "(h 1)")
		if levels < core.MaxValueDepth {
			if err != nil || core.Canon(out) != "false" {
				t.Errorf("compose at the bound: %s (%v), want false: k's signature over Deep", core.Canon(out), err)
			}
			continue
		}
		refusedOnce(t, "compose past the bound", err, before)
	}
}
