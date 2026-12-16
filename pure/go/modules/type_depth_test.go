package modules

// The type-set algebra and merge compare by the strict form of equality
// and unification (NUR535): TypeUtil.exclude and TypeUtil.extract found
// no alternative equal past the bound, so extract answered Never, and
// TypeUtil.merge raised "cannot unify" quoting the marker on both sides.
// Each now raises the refusal, evaluation_limit, unwrapped.

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// typeDepthRegistry is typeRegistry with d and e bound, each a list nested
// n deep, built apart — what `def d 1 for [0 n] [def d [d]]` binds on the
// whole language.
func typeDepthRegistry(t *testing.T, n int) *core.Registry {
	t.Helper()
	r := typeRegistry(t)
	core.InstallDef(r, "d", depthNestList(n))
	core.InstallDef(r, "e", depthNestList(n))
	return r
}

func TestTypeSetAlgebraDepth(t *testing.T) {
	run := func(n int, src string) ([]core.Value, error) {
		return runSrc(t, typeDepthRegistry(t, n), src)
	}
	got, err := run(core.MaxValueDepth, `(d tor String) TypeUtil.exclude (d tor Boolean)`)
	if err != nil || len(got) != 1 || got[0].String() != "String" {
		t.Errorf("exclude at the bound = %v (%v), want String", formatResults(got), err)
	}
	got, err = run(core.MaxValueDepth, `size ((d tor String) TypeUtil.extract (d tor Boolean))`)
	if err != nil || len(got) != 1 || got[0].String() != "1" {
		t.Errorf("extract at the bound = %v (%v), want d, a list of one", formatResults(got), err)
	}
	for _, word := range []string{"exclude", "extract"} {
		if _, err := run(core.MaxValueDepth+1, `(d tor String) TypeUtil.`+word+` (d tor Boolean)`); !core.IsValueTooDeep(err) {
			t.Errorf("TypeUtil.%s one past the bound: %v, want the refusal", word, err)
		}
	}
	// A pair the algebra settles by the lattice is untouched by depth: a
	// bare type is not a list.
	got, err = run(core.MaxValueDepth+1, `size ((d tor String) TypeUtil.exclude String)`)
	if err != nil || len(got) != 1 || got[0].String() != "1" {
		t.Errorf("exclude String past the bound = %v (%v), want d, a list of one", formatResults(got), err)
	}
}

// TypeUtil.merge unifies the fields two records both have. Two equal field
// types built apart, past the bound, have no meet it can read: refused,
// where it raised "cannot unify" quoting the marker on both sides.
func TestTypeMergeDepth(t *testing.T) {
	// A record field's type written as a list is run, and is the list's
	// one element, so a record over d holds a type n-1 deep.
	const merge = `(refine Record [a:d]) TypeUtil.merge (refine Record [a:e])`
	if got, err := runSrc(t, typeDepthRegistry(t, core.MaxValueDepth+1), merge); err != nil || len(got) != 1 {
		t.Errorf("merge of two fields at the bound = %v (%v), want the record", formatResults(got), err)
	}
	before := core.ValueDepthRefusals()
	_, err := runSrc(t, typeDepthRegistry(t, core.MaxValueDepth+2), merge)
	refusedOnce(t, "merge of two fields past the bound", err, before)
	// Two fields that do not unify are the type error they were.
	_, err = runSrc(t, typeRegistry(t), `(refine Record [a:Integer]) TypeUtil.merge (refine Record [a:String])`)
	if err == nil || core.IsValueTooDeep(err) || !strings.Contains(err.Error(), `field "a" cannot unify`) {
		t.Errorf("merge of two fields that do not unify: %v, want the type error", err)
	}
}
