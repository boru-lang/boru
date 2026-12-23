package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Tests for the quote words (quote.go): quote and codequote, referent,
// reach and word, which moved here from lang/go/native.

func TestQuoteWordsAnswers(t *testing.T) {
	wantAnswers(t, opsReg(t), [][2]string{
		{`quote x`, `x/q`},
		{`quote [a b]`, `(quote [a b])`},
		{`codequote x`, `x/q`},
		{`codequote (1 add 2)`, `(1 add 2)`},
		{`reach {a:1} [a]`, `{a:1}.a`},
		{`reach {a:{b:2}} [a (1)]`, `{a:{b:2}}.a.(1)`},
		{`reach {a:1} [a !]`, "ERROR:reach: trailing `!` with no following key"},
		{`word [1 2]`, `1 2`},
		{`1 (word [2 3])`, `1 2 3`},
	})
}

// A quoted name records what it was bound to when it was quoted, as its
// referent; an atom that has one keeps it.
func TestQuoteCapturesTheReferent(t *testing.T) {
	r := opsReg(t)
	r.Defs.Push("x", core.NewInteger(5))
	out, err := runSrc(t, r, "quote x")
	if err != nil || len(out) != 1 {
		t.Fatalf("quote x = %v, %v", out, err)
	}
	if ref, has := core.AtomReferent(out[0]); !has || ref.String() != "5" {
		t.Errorf("quote x records %v (%v); want 5", ref, has)
	}

	// An atom that already carries a referent short-circuits: a binding of
	// its name made since does not replace it.
	atom := core.NewAtom("x")
	five := core.NewInteger(5)
	core.SetAtomReferent(&atom, &five)
	r.Defs.Push("x", core.NewInteger(9))
	captureAtomReferent(&atom, r)
	if ref, has := core.AtomReferent(atom); !has || ref.String() != "5" {
		t.Fatalf("captureAtomReferent must preserve existing referent, got %v (%v)", ref, has)
	}
	// A name bound to nothing records nothing, and a value that is no atom
	// is left as it is.
	unbound := core.NewAtom("nosuchname")
	captureAtomReferent(&unbound, r)
	if _, has := core.AtomReferent(unbound); has {
		t.Error("an unbound name recorded a referent")
	}
	n := core.NewInteger(1)
	captureAtomReferent(&n, r)
}

// referent is quote's inverse: what an atom's name refers to. That is what
// quote recorded for the atom, which outlives a binding of the name made
// since, or else what the name is bound to now. An unbound name is refused
// with referent_error, and so is a value the Atom slot admits that holds no
// atom (a type literal of Atom), rather than read as a name it has not got.
func TestReferent(t *testing.T) {
	r := opsReg(t)
	r.Defs.Push("xv", core.NewInteger(5))
	wantAnswers(t, r, [][2]string{
		{`referent xv/q`, `5`},
		{`referent (quote xv)`, `5`},
		{`referent zz-unbound-name-zz/q`, `ERROR:referent: atom "zz-unbound-name-zz" has no referent (name is unbound)`},
	})
	_, err := runSrc(t, r, `referent zz-unbound-name-zz/q`)
	wantCode(t, "referent of an unbound name", err, "referent_error", "referent")

	quoted, err := runSrc(t, r, `quote xv`)
	if err != nil || len(quoted) != 1 {
		t.Fatalf("quote xv = %v, %v", quoted, err)
	}
	r.Defs.Push("xv", core.NewInteger(9))
	if out, err := referentHandler(quoted, nil, nil, r); err != nil || len(out) != 1 || out[0].String() != "5" {
		t.Errorf("referent of what quote recorded = %v, %v; want 5", out, err)
	}
	if out, err := runSrc(t, r, `referent xv/q`); err != nil || len(out) != 1 || out[0].String() != "9" {
		t.Errorf("referent of a name quote did not record = %v, %v; want the binding now, 9", out, err)
	}
	// An atom that carries no referent at all (one a host builds, as here;
	// a program's atoms are given theirs when it loads) is resolved against
	// the bindings when referent runs.
	if out, err := referentHandler([]core.Value{core.NewAtom("xv")}, nil, nil, r); err != nil || len(out) != 1 || out[0].String() != "9" {
		t.Errorf("referent of an atom with no referent = %v, %v; want the binding now, 9", out, err)
	}

	_, err = referentHandler([]core.Value{core.NewTypeLiteral(core.TAtom)}, nil, nil, r)
	wantCode(t, "referent of a type literal", err, "referent_error", "referent")
	if err == nil || !strings.Contains(err.Error(), "referent: expected an atom") {
		t.Errorf("referent of a type literal: %v; want \"expected an atom\"", err)
	}
}

// reach's key list: a word, atom, string or number is a lenient get; a `!`
// before a key — a word, or the atom — makes it strict; a paren is a key
// computed when the reach applies. A key list that is no concrete list is
// refused.
func TestReachSegments(t *testing.T) {
	r := opsReg(t)
	segs, err := decodeReachSegments([]core.Value{
		core.NewAtom("a"), core.NewWord("!"), core.NewAtom("b"), core.NewAtom("!"), core.NewString("c"), core.NewInteger(1),
	}, r)
	if err != nil || len(segs) != 4 {
		t.Fatalf("decodeReachSegments = %v, %v; want four segments", segs, err)
	}
	for i, want := range []bool{false, true, true, false} {
		if segs[i].Getr != want {
			t.Errorf("segment %d strict = %v, want %v", i, segs[i].Getr, want)
		}
	}
	if _, err := reachHandler([]core.Value{core.NewInteger(1), core.NewTypeLiteral(core.TList)}, nil, nil, r); err == nil {
		t.Fatalf("reachHandler: expected key-list error")
	}
	_, err = decodeReachSegments([]core.Value{core.NewAtom("a"), core.NewWord("!")}, r)
	if err == nil || !strings.Contains(err.Error(), "trailing `!`") {
		t.Errorf("a key list ending in `!`: %v", err)
	}
	wantCode(t, "a key list ending in `!`", err, "reach_error", "reach")
}
