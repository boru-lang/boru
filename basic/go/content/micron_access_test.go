package content

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The Micron rows of the storage and accessor words (micron_access.go),
// driven directly: the handlers over concrete and type-literal receivers,
// and the check-mode halves over concrete receivers and carriers.

// emailon is a concrete Emailon for alice@example.com.
func emailon(t *testing.T) Value {
	t.Helper()
	out, err := makeEmailon(NewString("alice@example.com"))
	if err != nil || len(out) != 1 {
		t.Fatalf("makeEmailon: %v / %v", out, err)
	}
	return out[0]
}

// userKind installs a Micron kind named name whose schema is fields and
// answers its type node.
func userKind(t *testing.T, r *Registry, name string, fields ...any) *Type {
	t.Helper()
	body, err := micronConstruct(NewTypeLiteral(TMicron), mapOf(fields...), r)
	if err != nil {
		t.Fatalf("micronConstruct %s: %v", name, err)
	}
	if err := InstallType(r, name, body[0]); err != nil {
		t.Fatalf("InstallType %s: %v", name, err)
	}
	node := r.LookupTypeName(name)
	if node == nil {
		t.Fatalf("%s is not bound", name)
	}
	return node
}

// isNone reports whether out is the one None carrier a miss narrows to.
func isNone(out []Value) bool {
	return len(out) == 1 && !core.IsDynamic(&out[0]) && out[0].Parent() != nil && out[0].Parent().Equal(core.TNone)
}

// isDyn reports whether out is the one dynamic carrier.
func isDyn(out []Value) bool { return len(out) == 1 && core.IsDynamic(&out[0]) }

func TestMicronAccessHandlers(t *testing.T) {
	r := newTestRegistry(t)
	email := emailon(t)
	lit := NewTypeLiteral(TMicron)

	// get: a property reads its value, a miss reads none, and a type
	// literal has no properties to read.
	out, err := getMicronHandler([]Value{NewString("user"), email}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("get user: %v / %v", out, err)
	}
	if s, _ := core.AsString(out[0]); s != "alice" {
		t.Errorf("get user = %v, want alice", out[0])
	}
	out, err = getMicronHandler([]Value{NewString("nope"), email}, nil, nil, r)
	if err != nil || len(out) != 1 || core.IsConcrete(&out[0]) || !out[0].Equal(core.TNone) {
		t.Errorf("get miss = %v / %v, want none", out, err)
	}
	if _, err := getMicronHandler([]Value{NewString("x"), lit}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "type literal") {
		t.Errorf("get on a type literal: %v", err)
	}

	// getr: the strict twin refuses a miss.
	out, err = getrMicronHandler([]Value{NewString("host"), email}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("getr host: %v / %v", out, err)
	}
	if s, _ := core.AsString(out[0]); s != "example.com" {
		t.Errorf("getr host = %v, want example.com", out[0])
	}
	if _, err := getrMicronHandler([]Value{NewString("nope"), email}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), `Emailon has no property "nope"`) {
		t.Errorf("getr miss: %v", err)
	}
	if _, err := getrMicronHandler([]Value{NewString("x"), lit}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "type literal") {
		t.Errorf("getr on a type literal: %v", err)
	}

	// has: presence, and false for a type literal.
	for _, c := range []struct {
		key  string
		recv Value
		want bool
	}{{"address", email, true}, {"nope", email, false}, {"x", lit, false}} {
		out, err := hasMicronHandler([]Value{NewString(c.key), c.recv}, nil, nil, r)
		if err != nil || len(out) != 1 {
			t.Fatalf("has %s: %v / %v", c.key, out, err)
		}
		if b, _ := core.AsBoolean(out[0]); b != c.want {
			t.Errorf("has %s = %v, want %v", c.key, b, c.want)
		}
	}
}

// set and del refuse a Micron, which is immutable, naming its kind; the
// check-mode halves flag a call whose receiver is statically a Micron, and
// answer nothing else.
func TestMicronAccessImmutable(t *testing.T) {
	r := newTestRegistry(t)
	email := emailon(t)

	_, err := setMicronHandler([]Value{NewString("user"), NewString("bob"), email}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "set: Emailon values are immutable") {
		t.Errorf("set: %v", err)
	}
	if got := setMicronDetail(nil); !strings.Contains(got, "set: Micron values are immutable") {
		t.Errorf("setMicronDetail fallback = %q", got)
	}
	_, err = delMicronHandler([]Value{NewString("kind"), NewTypeLiteral(TMicron)}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "immutable") {
		t.Errorf("del: %v", err)
	}
	if got := delMicronDetail([]Value{NewString("user"), email}); !strings.Contains(got, "del: Emailon values are immutable") {
		t.Errorf("delMicronDetail = %q", got)
	}
	if got := delMicronDetail(nil); !strings.Contains(got, "del: Micron values are immutable") {
		t.Errorf("delMicronDetail fallback = %q", got)
	}

	// Outside check mode, and with a short argument list, the halves
	// answer no value and flag nothing.
	if got := setMicronReturns([]Value{NewString("user"), NewString("bob"), email}, r); len(got) != 0 {
		t.Errorf("setMicronReturns = %v", got)
	}
	if got := delMicronReturns(nil, r); len(got) != 0 {
		t.Errorf("delMicronReturns(nil) = %v", got)
	}
	if n := len(r.Check.Diagnostics); n != 0 {
		t.Fatalf("no diagnostic outside check mode, got %d", n)
	}

	done := r.Check.Begin()
	defer done()
	setMicronReturns([]Value{NewString("user"), NewString("bob"), core.NewCarrier(TEmailon)}, r)
	delMicronReturns([]Value{NewString("user"), core.NewCarrier(TEmailon)}, r)
	setMicronReturns([]Value{NewString("user")}, r)
	delMicronReturns([]Value{NewString("user")}, r)
	if n := len(r.Check.Diagnostics); n != 2 {
		t.Fatalf("set and del each flag once, got %d: %+v", n, r.Check.Diagnostics)
	}
	for i, word := range []string{"set", "del"} {
		d := r.Check.Diagnostics[i]
		if d.Code != "type_error" || d.Word != word || !strings.Contains(d.Detail, word+": Emailon values are immutable") {
			t.Errorf("diagnostic %d = %+v", i, d)
		}
	}
}

// getr's check-mode half flags a key no property of the receiver's kind
// answers, and nothing a carrier read leaves dynamic.
func TestGetrMicronReturns(t *testing.T) {
	r := newTestRegistry(t)
	if out := getrMicronReturns([]Value{NewString("zzz"), core.NewCarrier(TEmailon)}, r); !isNone(out) {
		t.Fatalf("outside check mode the read still narrows: %v", out)
	}
	if n := len(r.Check.Diagnostics); n != 0 {
		t.Fatalf("no diagnostic outside check mode, got %d", n)
	}
	done := r.Check.Begin()
	defer done()
	getrMicronReturns([]Value{NewString("zzz"), core.NewCarrier(TEmailon)}, r)
	getrMicronReturns([]Value{NewString("user"), core.NewCarrier(TEmailon)}, r)
	getrMicronReturns([]Value{NewString("port"), core.NewCarrier(TUrlon)}, r)
	getrMicronReturns([]Value{core.NewCarrier(TString), core.NewCarrier(TEmailon)}, r)
	if n := len(r.Check.Diagnostics); n != 1 {
		t.Fatalf("one miss flagged, got %d: %+v", n, r.Check.Diagnostics)
	}
	if d := r.Check.Diagnostics[0]; d.Code != "not_found" || d.Word != "getr" ||
		!strings.Contains(d.Detail, `getr: Emailon has no property "zzz"`) {
		t.Errorf("diagnostic = %+v", d)
	}
}

func TestGetMicronReturnsBadArgs(t *testing.T) {
	r := newTestRegistry(t)
	for _, args := range [][]Value{
		{NewString("only-one")},
		{core.NewCarrier(TString), core.NewCarrier(TEmailon)},
		{NewString("user"), ValueOf(&Datum{})},
	} {
		if out := getMicronReturns(args, r); !isDyn(out) {
			t.Errorf("getMicronReturns(%v) = %v, want a dynamic carrier", args, out)
		}
	}
}

// A concrete receiver answers from the instance itself.
func TestGetMicronReturnsConcreteReceiver(t *testing.T) {
	r := newTestRegistry(t)
	email := emailon(t)
	out := getMicronReturns([]Value{NewString("user"), email}, r)
	if len(out) != 1 || core.IsDynamic(&out[0]) || !out[0].Parent().ConformsTo(TString) {
		t.Errorf("user: %v, want a String carrier", out)
	}
	if out := getMicronReturns([]Value{NewString("nope"), email}, r); !isNone(out) {
		t.Errorf("absent: %v, want a None carrier", out)
	}
}

// A carrier receiver narrows from its kind's field table: each typed key to
// its type, each per-instance key to dynamic, and any other key to None.
func TestGetMicronReturnsCarriers(t *testing.T) {
	r := newTestRegistry(t)
	typed := func(kind *Type, key string, want *Type) {
		t.Helper()
		out := getMicronReturns([]Value{NewString(key), core.NewCarrier(kind)}, r)
		if len(out) != 1 || core.IsDynamic(&out[0]) || !out[0].Parent().ConformsTo(want) {
			t.Errorf("%s.%s = %v, want a %s carrier", kind.Name(), key, out, want.Name())
		}
	}
	dynamic := func(kind *Type, key string) {
		t.Helper()
		if out := getMicronReturns([]Value{NewString(key), core.NewCarrier(kind)}, r); !isDyn(out) {
			t.Errorf("%s.%s = %v, want a dynamic carrier", kind.Name(), key, out)
		}
	}
	none := func(kind *Type) {
		t.Helper()
		if out := getMicronReturns([]Value{NewString("zzz"), core.NewCarrier(kind)}, r); !isNone(out) {
			t.Errorf("%s.zzz = %v, want a None carrier", kind.Name(), out)
		}
	}

	typed(TPathon, "parts", TList)
	typed(TPathon, "abs", core.TBoolean)
	typed(TPathon, "volume", TString)
	none(TPathon)

	typed(TEmailon, "address", TString)
	none(TEmailon)

	typed(TUrlon, "href", TString)
	dynamic(TUrlon, "port")
	none(TUrlon)

	typed(TIpon, "addr", TString)
	typed(TIpon, "version", TInteger)
	none(TIpon)

	typed(THoston, "authority", TString)
	dynamic(THoston, "port")
	none(THoston)

	for _, k := range []string{"major", "minor", "patch"} {
		typed(TSemveron, k, TInteger)
	}
	typed(TSemveron, "release", TString)
	typed(TSemveron, "stable", core.TBoolean)
	typed(TSemveron, "prereleaseParts", TList)
	dynamic(TSemveron, "prerelease")
	none(TSemveron)

	typed(TCidron, "cidr", TString)
	typed(TCidron, "prefix", TInteger)
	dynamic(TCidron, "count")
	none(TCidron)

	typed(TMacon, "oui", TString)
	typed(TMacon, "bits", TInteger)
	typed(TMacon, "eui64", core.TBoolean)
	none(TMacon)

	typed(TColoron, "r", TInteger)
	typed(TColoron, "hex", TString)
	typed(TColoron, "opaque", core.TBoolean)
	typed(TColoron, "alpha", core.TFloat)
	none(TColoron)

	typed(TMimon, "essence", TString)
	dynamic(TMimon, "params")
	none(TMimon)

	typed(TQion, "code", TString)
	typed(TQion, "amount", TBigDecimal)
	typed(TQion, "minor", TInteger)
	typed(TQion, "negative", core.TBoolean)
	dynamic(TQion, "units")
	none(TQion)

	typed(TPhonon, "e164", TString)
	typed(TPhonon, "length", TInteger)
	none(TPhonon)

	// A user kind narrows from its schema; a Function field stays dynamic,
	// as a callable cannot be carried; and a Micron with no schema leaves
	// every key dynamic.
	baron := userKind(t, r, "Baron", "foo", NewTypeLiteral(TString), "doit", NewTypeLiteral(core.TFunction))
	typed(baron, "foo", TString)
	dynamic(baron, "doit")
	none(baron)
	dynamic(TMicron, "anything")
}
