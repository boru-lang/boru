package describe

import (
	"slices"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// names is the set of the members' names.
func names(ms []Member) map[string]bool {
	m := map[string]bool{}
	for _, x := range ms {
		m[x.Name] = true
	}
	return m
}

func TestMembersOfTypeMicronLeaf(t *testing.T) {
	r := reg(t)
	got := names(MembersOfType("Semveron", r))
	for _, want := range []string{"major", "minor", "patch", "prerelease", "prereleaseParts", "release", "stable", "version"} {
		if !got[want] {
			t.Errorf("Semveron members missing %q; got %v", want, got)
		}
	}
	if MembersOfType("Emailon", r)[0].Kind != "property" {
		t.Error("Micron members should be kind=property")
	}
	if MembersOfType("NoSuchType", r) != nil {
		t.Error("unknown type should yield nil members")
	}
	if MembersOfType("", r) != nil {
		t.Error("empty type name should yield nil members")
	}
}

func TestMembersOfTypeUserKinds(t *testing.T) {
	r := reg(t)
	cases := []struct {
		src, typ string
		want     []string
		kind     string
	}{
		{"def P class {x:1 y:2}\nP", "P", []string{"x", "y"}, "field"},
		{"def R refine Record [a:Integer b:String]\nR", "R", []string{"a", "b"}, "field"},
		{"def Baron refine Micron {foo:String bar:Integer}\nBaron", "Baron", []string{"foo", "bar"}, "property"},
	}
	for _, c := range cases {
		if _, err := runSrc(r, c.src); err != nil {
			t.Fatalf("define %s: %v", c.typ, err)
		}
		ms := MembersOfType(c.typ, r)
		got := names(ms)
		for _, w := range c.want {
			if !got[w] {
				t.Errorf("%s members = %v, missing %q", c.typ, got, w)
			}
		}
		if len(ms) > 0 && ms[0].Kind != c.kind {
			t.Errorf("%s member kind = %q, want %q", c.typ, ms[0].Kind, c.kind)
		}
		// Field detail should carry the declared type where known.
		if c.typ == "R" {
			for _, m := range ms {
				if m.Name == "a" && m.Detail != "Integer" {
					t.Errorf("R.a detail = %q, want Integer", m.Detail)
				}
			}
		}
	}
}

func TestMembersOfTypeTableAndNewtype(t *testing.T) {
	r := reg(t)
	// Table type — members are its row-record fields.
	if _, err := runSrc(r, "def R refine Record [a:Integer b:String]\ndef T refine Table R\nT"); err != nil {
		t.Fatalf("define table: %v", err)
	}
	if got := names(MembersOfType("T", r)); !got["a"] || !got["b"] {
		t.Errorf("Table T members = %v, want a,b", got)
	}
	// A newtype of a user Micron kind still carries the inherited schema on its
	// bound body, so its properties resolve.
	if _, err := runSrc(r, "def Baron refine Micron {foo:String}\ndef Subon refine Baron\nSubon"); err != nil {
		t.Fatalf("define micron newtype: %v", err)
	}
	if got := names(MembersOfType("Subon", r)); !got["foo"] {
		t.Errorf("Micron newtype Subon members = %v, want foo", got)
	}
	// A plain alias binds a non-schema body → no members (membersOfTypeBody
	// falls through).
	if _, err := runSrc(r, "def MyAlias Integer\nMyAlias"); err != nil {
		t.Fatalf("define alias: %v", err)
	}
	if ms := MembersOfType("MyAlias", r); ms != nil {
		t.Errorf("alias type members = %v, want nil", ms)
	}
}

func TestMembersOfTypeDefensive(t *testing.T) {
	// A nil registry: only the builtin Micron table answers; a user name yields
	// nil rather than dereferencing r.
	if MembersOfType("NotAType", nil) != nil {
		t.Error("unknown type with nil registry should be nil")
	}
	if len(MembersOfType("Emailon", nil)) == 0 {
		t.Error("a builtin leaf resolves without a registry")
	}
	// fieldsToMembers tolerates a nil schema map.
	if fieldsToMembers(nil, "field") != nil {
		t.Error("nil field map should yield nil members")
	}
}

// MicronLeafNames lists the builtin Micron leaves that have a property
// table: each is a builtin type, and MembersOfType answers each without a
// registry. (Whether a table's properties are the ones the language
// resolves is TestMicronLeafTableSync.)
func TestMicronLeafNames(t *testing.T) {
	leaves := MicronLeafNames()
	for _, want := range []string{"Emailon", "Semveron"} {
		if !slices.Contains(leaves, want) {
			t.Errorf("MicronLeafNames() = %v, missing %s", leaves, want)
		}
	}
	for _, leaf := range leaves {
		if core.Builtin.Lookup("Scalar/Micron/"+leaf) == nil {
			t.Errorf("%s is listed but is no builtin Micron leaf", leaf)
		}
		if len(MembersOfType(leaf, nil)) == 0 {
			t.Errorf("%s is listed but has no members", leaf)
		}
	}
}

// TestMicronLeafTableSync keeps the property table (members.go, which the
// LSP's member completion reads) from drifting from the property resolver
// the language reads, get's check-mode half for a Micron receiver (the
// content set's row, basic/go/content/micron_access.go): every property the
// table lists for a leaf narrows a carrier of the leaf to a type or to
// dynamic, never to the None of a miss, and an invented key misses. A leaf
// that gains or loses a property fails this until the table follows.
func TestMicronLeafTableSync(t *testing.T) {
	r := reg(t)
	var narrow core.ReturnsFunc
	if fn := r.Lookup("get"); fn != nil {
		for _, sig := range fn.Signatures {
			if len(sig.Args) == 2 && sig.Args[1].Equal(core.TMicron) && sig.ReturnsFn != nil {
				narrow = sig.ReturnsFn
				break
			}
		}
	}
	if narrow == nil {
		t.Fatal("get has no row for a Micron receiver")
	}
	miss := func(out []core.Value) bool {
		return len(out) == 1 && !core.IsDynamic(&out[0]) && out[0].Parent() != nil && out[0].Parent().Equal(core.TNone)
	}
	for _, leaf := range MicronLeafNames() {
		lt := core.Builtin.Lookup("Scalar/Micron/" + leaf)
		if lt == nil {
			t.Fatalf("leaf type Scalar/Micron/%s not registered", leaf)
		}
		carrier := core.NewCarrier(lt)
		for _, m := range MembersOfType(leaf, nil) {
			out := narrow([]core.Value{core.NewString(m.Name), carrier}, r)
			if len(out) != 1 {
				t.Fatalf("%s.%s: get narrows to %d values", leaf, m.Name, len(out))
			}
			if miss(out) {
				t.Errorf("%s.%s is in the table but get reads it as a miss (None)", leaf, m.Name)
			}
		}
		if out := narrow([]core.Value{core.NewString("zzNotAProp"), carrier}, r); !miss(out) {
			t.Errorf("%s: an invented key does not miss (got %v)", leaf, out)
		}
	}
}
