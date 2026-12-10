package core

import "testing"

// Tests for the binding helpers that moved down from the base language
// (DefName, InstallAndRecordDef): core's own suite covers them, as it does
// the rest of the kernel. Positive and negative cases are paired.

// DefName reads a name from each shape a binding word's name slot
// delivers — a word, an atom, a string — and any other value names
// nothing.
func TestDefName(t *testing.T) {
	for _, tc := range []struct {
		v    Value
		want string
	}{
		{NewWord("total"), "total"},
		{NewAtom("total"), "total"},
		{NewString("total"), "total"},
		{NewInteger(7), ""},
	} {
		if got := DefName(tc.v); got != tc.want {
			t.Errorf("DefName(%s) = %q, want %q", tc.v.String(), got, tc.want)
		}
	}
}

// Outside check mode InstallAndRecordDef is InstallDef: the name is bound
// and nothing is recorded, and the bind site it stages is put back.
func TestInstallAndRecordDefRun(t *testing.T) {
	r := newTestRegistry(t)
	out, err := InstallAndRecordDef(r, "answer", NewInteger(42), SrcPos{Row: 3, Col: 5})
	if out != nil || err != nil {
		t.Fatalf("InstallAndRecordDef = (%v, %v), want (nil, nil)", out, err)
	}
	v, ok := r.Defs.Top("answer")
	if !ok {
		t.Fatal("answer is not bound")
	}
	if n, _ := AsInteger(v); n != 42 {
		t.Errorf("answer = %s, want 42", v.String())
	}
	if r.Check.DefsInstalled != nil || r.Check.DefsUsed != nil {
		t.Errorf("a def outside check mode was recorded: installed %v, used %v",
			r.Check.DefsInstalled, r.Check.DefsUsed)
	}
	if r.Check.PendingBindPos != (SrcPos{}) {
		t.Errorf("the staged bind site was left at %v", r.Check.PendingBindPos)
	}
}

// In check mode the def is recorded at its site, and its own install is
// not a use: a fresh name is left unused (the use table is made when the
// pass has none yet), and a name read before it is bound again stays used.
func TestInstallAndRecordDefCheck(t *testing.T) {
	r := newTestRegistry(t)
	defer r.Check.Begin()()
	site := SrcPos{Row: 2, Col: 1}
	if _, err := InstallAndRecordDef(r, "fresh", NewInteger(1), site); err != nil {
		t.Fatal(err)
	}
	if r.Check.DefsUsed == nil {
		t.Fatal("the pass's use table was not made")
	}
	if r.Check.DefsUsed["fresh"] {
		t.Error("a fresh def's install counted as a use")
	}
	if got, ok := r.Check.DefsInstalled["fresh"]; !ok || got != site {
		t.Errorf("fresh recorded at %v (%v), want %v", got, ok, site)
	}

	r.Check.DefsUsed["loop"] = true
	if _, err := InstallAndRecordDef(r, "loop", NewInteger(2), site); err != nil {
		t.Fatal(err)
	}
	if !r.Check.DefsUsed["loop"] {
		t.Error("a use before the name was bound again was dropped")
	}
	if r.Check.PendingBindPos != (SrcPos{}) {
		t.Errorf("the staged bind site was left at %v", r.Check.PendingBindPos)
	}
}

// A Function-family carrier — a computed function the pass cannot see —
// binds no word, so in check mode its name is noted in the pass's
// fn-carrier table; a concrete value is not noted.
func TestInstallAndRecordDefFnCarrier(t *testing.T) {
	r := newTestRegistry(t)
	defer r.Check.Begin()()
	if _, err := InstallAndRecordDef(r, "op", NewCarrier(TFunction), SrcPos{}); err != nil {
		t.Fatal(err)
	}
	if _, hit := CheckFnCarrierBind(r, "op"); !hit {
		t.Error("a Function carrier's name was not noted")
	}
	if _, err := InstallAndRecordDef(r, "n", NewInteger(1), SrcPos{}); err != nil {
		t.Fatal(err)
	}
	if _, hit := CheckFnCarrierBind(r, "n"); hit {
		t.Error("a concrete value's name was noted as a Function carrier")
	}
}
