package pure

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Within-type scalar & Micron operations (scalar_ops.go). The end-to-end
// behaviour is pinned by lang/spec/scalar-micron-ops.tsv; these Go tests
// reach the internal helpers and defensive branches the .tsv rows cannot
// (size guards, direct cross-type projections, the check-mode mirror, the
// nested Map/List recursion). The rebuild of a field-wise result through
// its kind's `make`, and its failures, need the content layer's kinds and
// are tested on the whole language (lang/go/native/scalar_micron_ops_test.go).

// ---- String / Atom occurrence package ----

func TestSeqOpString(t *testing.T) {
	r := opsReg(t)
	cases := []struct {
		op, a, b, want string
	}{
		{"add", "foo", "bar", "foobar"},
		{"sub", "a-b-c", "-", "abc"},
		{"sub", "abc", "", "abc"},       // empty right operand is a no-op
		{"sub", "abc", "z", "abc"},      // no occurrence
		{"mod", "a/b/c", "/", "c"},      // tail after last
		{"mod", "abc", "/", "abc"},      // no occurrence -> whole
		{"mul", "ab", "xy", "axaybxby"}, // Cartesian
		{"pow", "ab", "xy", "abab"},     // repeat per char
		{"pow", "ab", "", ""},           // empty exponent
	}
	for _, c := range cases {
		v, err := seqOp(r, c.op, c.a, c.b, core.NewString)
		if err != nil {
			t.Fatalf("seqOp %s %q %q: %v", c.op, c.a, c.b, err)
		}
		got, _ := v.AsConcreteString()
		if got != c.want {
			t.Errorf("seqOp %s %q %q = %q, want %q", c.op, c.a, c.b, got, c.want)
		}
	}
}

func TestSeqOpDivCount(t *testing.T) {
	r := opsReg(t)
	v, err := seqOp(r, "div", "a,b,c", ",", core.NewString)
	if err != nil {
		t.Fatal(err)
	}
	n, ierr := v.AsConcreteInteger()
	if ierr != nil || n != 2 {
		t.Fatalf("div count = %v (err %v), want 2", n, ierr)
	}
}

func TestSeqOpEmptyDivisorErrors(t *testing.T) {
	r := opsReg(t)
	for _, op := range []string{"div", "mod"} {
		if _, err := seqOp(r, op, "abc", "", core.NewString); err == nil {
			t.Errorf("seqOp %s by empty string: want error", op)
		}
	}
}

func TestSeqOpAtomWrapper(t *testing.T) {
	r := opsReg(t)
	v, err := seqOp(r, "add", "foo", "bar", core.NewAtom)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Parent().ConformsTo(core.TAtom) {
		t.Fatalf("atom seqOp result parent = %s, want Atom", v.Parent().Leaf())
	}
	name, _ := core.AsAtom(v)
	if name != "foobar" {
		t.Errorf("atom add = %q, want foobar", name)
	}
}

func TestSeqSizeGuard(t *testing.T) {
	r := opsReg(t)
	if err := seqSizeGuard(r, "mul", 10); err != nil {
		t.Errorf("small size guard errored: %v", err)
	}
	if err := seqSizeGuard(r, "mul", int64(MaxStringResultBytes)+1); err == nil {
		t.Errorf("oversize guard did not error")
	}
}

func TestSeqMulPowGuardTrips(t *testing.T) {
	r := opsReg(t)
	// Large operands whose product exceeds the cap trip the guard BEFORE
	// materialising the result (the guard is checked first).
	big := strings.Repeat("a", 20000)
	if _, err := seqMul(r, "mul", big, big, core.NewString); err == nil {
		t.Errorf("seqMul over cap: want error")
	}
	if _, err := seqPow(r, "pow", big, big, core.NewString); err == nil {
		t.Errorf("seqPow over cap: want error")
	}
	// The guard estimates BYTES, not runes: two inputs of 4-byte runes
	// whose rune-count product passes the old rune-based estimate must
	// still trip on their byte size (PR #292 review).
	wide := strings.Repeat("\U0001F600", 6000) // 6000 runes, 24000 bytes
	if _, err := seqMul(r, "mul", wide, wide, core.NewString); err == nil {
		t.Errorf("seqMul multibyte over cap: want error")
	}
	// A small multibyte product still succeeds, byte-exactly.
	v, err := seqMul(r, "mul", "é", "xy", core.NewString)
	if err != nil {
		t.Fatalf("seqMul small multibyte: %v", err)
	}
	if s, _ := v.AsConcreteString(); s != "éxéy" {
		t.Errorf("seqMul multibyte = %q, want éxéy", s)
	}
}

// ---- Bytes occurrence package ----

func TestBytesSeqOp(t *testing.T) {
	r := opsReg(t)
	b := func(s string) []byte { return []byte(s) }
	cases := []struct {
		op, a, bb, want string
	}{
		{"add", "ab", "cd", "abcd"},
		{"sub", "a.b.c", ".", "abc"},
		{"sub", "abc", "", "abc"},
		{"mod", "p/q/r", "/", "r"},
		{"mod", "abc", "/", "abc"},
		{"mul", "ab", "xy", "axaybxby"},
		{"pow", "ab", "xy", "abab"},
	}
	for _, c := range cases {
		v, err := bytesSeqOp(r, c.op, b(c.a), b(c.bb))
		if err != nil {
			t.Fatalf("bytesSeqOp %s: %v", c.op, err)
		}
		got, _ := AsBytes(v)
		if string(got) != c.want {
			t.Errorf("bytesSeqOp %s %q %q = %q, want %q", c.op, c.a, c.bb, string(got), c.want)
		}
	}
}

func TestBytesSeqOpDivAndEmpty(t *testing.T) {
	r := opsReg(t)
	v, err := bytesSeqOp(r, "div", []byte("aXaXa"), []byte("X"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := v.AsConcreteInteger(); n != 2 {
		t.Errorf("bytes div = %d, want 2", n)
	}
	for _, op := range []string{"div", "mod"} {
		if _, err := bytesSeqOp(r, op, []byte("abc"), nil); err == nil {
			t.Errorf("bytes %s by empty: want error", op)
		}
	}
}

func TestBytesMulGuardTrips(t *testing.T) {
	r := opsReg(t)
	big := make([]byte, 20000)
	if _, err := bytesMul(r, "mul", big, big); err == nil {
		t.Errorf("bytesMul over cap: want error")
	}
	if _, err := bytesSeqOp(r, "pow", big, big); err == nil {
		t.Errorf("bytes pow over cap: want error")
	}
}

// ---- Boolean: defined error ----

func TestBooleanArith(t *testing.T) {
	r := opsReg(t)
	h := booleanArithHandler("add")
	if _, err := h([]core.Value{core.NewBoolean(true), core.NewBoolean(false)}, nil, nil, r); err == nil {
		t.Errorf("boolean add handler: want error")
	}
	// no-op outside check mode.
	if out := booleanArithReturns("add")([]core.Value{core.NewBoolean(true), core.NewBoolean(false)}, r); len(out) != 0 {
		t.Errorf("returns outside check mode: want empty")
	}
	// check-mode mirror emits a diagnostic and no residual.
	done := r.Check.Begin()
	out := booleanArithReturns("add")([]core.Value{core.NewBoolean(true), core.NewBoolean(false)}, r)
	if len(out) != 0 {
		t.Errorf("boolean check-mode residual = %d, want 0", len(out))
	}
	if len(r.Check.Diagnostics) == 0 {
		t.Errorf("boolean check-mode: no diagnostic emitted")
	}
	// wrong arity is a no-op even in check mode.
	if out := booleanArithReturns("add")([]core.Value{}, r); len(out) != 0 {
		t.Errorf("returns with wrong arity: want empty")
	}
	done()
}

// ---- applyScalarBinaryOp dispatch + cross-type ----

func TestApplyScalarBinaryOpFamilies(t *testing.T) {
	r := opsReg(t)
	// Number
	v, err := applyScalarBinaryOp(r, "add", core.NewInteger(2), core.NewInteger(3))
	if err != nil || opsInt(t, v) != 5 {
		t.Fatalf("number add = %v (err %v)", v, err)
	}
	// String
	v, _ = applyScalarBinaryOp(r, "add", core.NewString("a"), core.NewString("b"))
	if s, _ := v.AsConcreteString(); s != "ab" {
		t.Fatalf("string add = %q", s)
	}
	// Atom
	v, _ = applyScalarBinaryOp(r, "add", core.NewAtom("a"), core.NewAtom("b"))
	if s, _ := core.AsAtom(v); s != "ab" {
		t.Fatalf("atom add = %q", s)
	}
	// Bytes
	v, _ = applyScalarBinaryOp(r, "add", NewBytes([]byte("a")), NewBytes([]byte("b")))
	if got, _ := AsBytes(v); string(got) != "ab" {
		t.Fatalf("bytes add = %q", string(got))
	}
	// Boolean -> error
	if _, err := applyScalarBinaryOp(r, "add", core.NewBoolean(true), core.NewBoolean(false)); err == nil {
		t.Fatalf("boolean add: want error")
	}
	// Map (nested) -> field-wise
	m1 := core.NewOrderedMap()
	m1.Set("x", core.NewInteger(1))
	m2 := core.NewOrderedMap()
	m2.Set("x", core.NewInteger(4))
	m2.Set("y", core.NewInteger(9))
	v, err = applyScalarBinaryOp(r, "add", core.NewMap(m1), core.NewMap(m2))
	if err != nil {
		t.Fatalf("map add: %v", err)
	}
	rm, _ := core.AsMap(v)
	if xv, _ := rm.Get("x"); opsInt(t, xv) != 5 {
		t.Fatalf("map add x = %v", xv)
	}
	if yv, _ := rm.Get("y"); opsInt(t, yv) != 9 { // right-only key passes through
		t.Fatalf("map add y = %v", yv)
	}
	// List (nested) -> element-wise with tail pass-through
	l1 := core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)})
	l2 := core.NewList([]core.Value{core.NewInteger(10), core.NewInteger(20)})
	v, _ = applyScalarBinaryOp(r, "add", l1, l2)
	rl, _ := core.AsList(v)
	if rl.Len() != 3 || opsInt(t, rl.Get(0)) != 11 || opsInt(t, rl.Get(2)) != 3 {
		t.Fatalf("list add = %v", v)
	}
	// left list longer already covered; now right longer
	v, _ = applyScalarBinaryOp(r, "add", l2, l1)
	rl, _ = core.AsList(v)
	if rl.Len() != 3 || opsInt(t, rl.Get(2)) != 3 {
		t.Fatalf("list add (right longer) = %v", v)
	}
}

func TestApplyScalarBinaryOpAllNumericOps(t *testing.T) {
	r := opsReg(t)
	cases := []struct {
		op   string
		a, b int64
		want int64
	}{
		{"sub", 10, 3, 7}, {"mul", 4, 5, 20}, {"div", 10, 3, 3},
		{"mod", 10, 3, 1}, {"pow", 2, 10, 1024},
	}
	for _, c := range cases {
		v, err := applyScalarBinaryOp(r, c.op, core.NewInteger(c.a), core.NewInteger(c.b))
		if err != nil || opsInt(t, v) != c.want {
			t.Errorf("applyScalarBinaryOp %s %d %d = %v (err %v), want %d", c.op, c.a, c.b, v, err, c.want)
		}
	}
	// a numeric field op that faults (div by zero) propagates the error.
	if _, err := applyScalarBinaryOp(r, "div", core.NewInteger(1), core.NewInteger(0)); err == nil {
		t.Errorf("div by zero: want error")
	}
}

func TestApplyScalarBinaryOpCrossTypeAndNonConcrete(t *testing.T) {
	r := opsReg(t)
	// cross-type
	if _, err := applyScalarBinaryOp(r, "add", core.NewInteger(1), core.NewString("x")); err == nil {
		t.Errorf("cross-type: want error")
	}
	// non-concrete operand
	if _, err := applyScalarBinaryOp(r, "add", core.NewTypeLiteral(core.TInteger), core.NewInteger(1)); err == nil {
		t.Errorf("non-concrete: want error")
	}
}

func TestMapListFieldwiseErrors(t *testing.T) {
	r := opsReg(t)
	// non-concrete map
	if _, err := new(valueWalk).mapFieldwiseOp(r, "add", core.NewTypeLiteral(core.TMap), core.NewMap(core.NewOrderedMap())); err == nil {
		t.Errorf("non-concrete map: want error")
	}
	// inner error (shared Boolean key)
	m1 := core.NewOrderedMap()
	m1.Set("f", core.NewBoolean(true))
	m2 := core.NewOrderedMap()
	m2.Set("f", core.NewBoolean(false))
	if _, err := new(valueWalk).mapFieldwiseOp(r, "add", core.NewMap(m1), core.NewMap(m2)); err == nil {
		t.Errorf("map inner error: want error")
	}
	// left-only key branch
	m3 := core.NewOrderedMap()
	m3.Set("only", core.NewInteger(7))
	res, err := new(valueWalk).mapFieldwiseOp(r, "add", core.NewMap(m3), core.NewMap(core.NewOrderedMap()))
	if err != nil {
		t.Fatal(err)
	}
	rm, _ := core.AsMap(res)
	if v, _ := rm.Get("only"); opsInt(t, v) != 7 {
		t.Errorf("map left-only key dropped")
	}
	// non-concrete list
	if _, err := new(valueWalk).listElementwiseOp(r, "add", core.NewTypeLiteral(core.TList), core.NewList(nil)); err == nil {
		t.Errorf("non-concrete list: want error")
	}
	// list inner error
	if _, err := new(valueWalk).listElementwiseOp(r, "add",
		core.NewList([]core.Value{core.NewBoolean(true)}), core.NewList([]core.Value{core.NewBoolean(false)})); err == nil {
		t.Errorf("list inner error: want error")
	}
}

// ---- Micron ops ----

// makeKinds gives r a constructor for kinds: `make` of one of them with a
// map is a Micron of that kind holding the map's fields, and a map with a
// field named "refused" is refused. It stands in for the content layer's
// constructor and its validators (content.InstallMicronIdeals): the
// field-wise default rebuilds its answer through the kind's make, and a
// combination the kind refuses is the op's error.
func makeKinds(r *core.Registry, kinds ...*core.Type) {
	kindOf := func(typ core.Value) *core.Type {
		for _, k := range kinds {
			if core.IsBareTypeNode(&typ) && typ.Equal(k) {
				return k
			}
		}
		return nil
	}
	r.Ideals.Register(&core.Ideal{
		Name:    "pure-test-kinds",
		Enabled: true,
		Accepts: func(base core.Value) bool { return kindOf(base) != nil },
		Instantiate: func(typ, data core.Value, r *core.Registry) ([]core.Value, error) {
			m, err := core.AsMap(data)
			if err != nil {
				return nil, err
			}
			fields := core.NewOrderedMap()
			for _, k := range m.Keys() {
				v, _ := m.Get(k)
				fields.Set(k, v)
			}
			if _, refused := fields.Get("refused"); refused {
				return nil, r.BoruError("type_error", "make: the kind refuses a field named refused", "make")
			}
			return []core.Value{core.NewValueRaw(kindOf(typ), core.MicronPayload{Fields: fields})}, nil
		},
	})
}

// fieldsOf is the Micron v's fields, as a map's text.
func fieldsOf(t *testing.T, v core.Value) string {
	t.Helper()
	fields, err := core.AsMicronFields(v)
	if err != nil {
		t.Fatalf("%s: %v", v, err)
	}
	return core.NewMap(fields).String()
}

func TestMicronFieldwiseAndErrors(t *testing.T) {
	r := opsReg(t)
	pton, flagon := mintMicron(r, "Pton"), mintMicron(r, "Flagon")
	makeKinds(r, pton, flagon)
	// field by field, the answer rebuilt through the kind's make
	p1 := micronOf(pton, "x", core.NewInteger(1), "y", core.NewInteger(2))
	p2 := micronOf(pton, "x", core.NewInteger(10), "y", core.NewInteger(20))
	sum, err := micronBinaryOp(r, "add", p1, p2)
	if err != nil {
		t.Fatalf("micron field-wise add: %v", err)
	}
	if !sum.Parent().Equal(pton) || fieldsOf(t, sum) != "{x:11 y:22}" {
		t.Fatalf("field-wise add = %s %s, want a Pton {x:11 y:22}", typeLeaf(sum), fieldsOf(t, sum))
	}
	// a field only one side has passes through, from either side
	left := micronOf(pton, "x", core.NewInteger(1), "l", core.NewInteger(7))
	right := micronOf(pton, "x", core.NewInteger(2), "r", core.NewInteger(8))
	if j, err := micronBinaryOp(r, "add", left, right); err != nil || fieldsOf(t, j) != "{x:3 l:7 r:8}" {
		t.Fatalf("one side's fields = %v (err %v), want {x:3 l:7 r:8}", j, err)
	}
	// a rebuild the kind refuses is the op's error
	refused := micronOf(pton, "refused", core.NewInteger(1))
	if _, err := micronBinaryOp(r, "add", refused, refused); err == nil || !strings.Contains(err.Error(), "refuses") {
		t.Errorf("a rebuild the kind refuses: %v, want its refusal", err)
	}
	// cross-kind, with a kind of its own or the kernel's
	for _, other := range []core.Value{micronOf(flagon, "x", core.NewInteger(1)), qion("USD", 1), core.NewPathonFromString("a")} {
		if _, err := micronBinaryOp(r, "add", p1, other); err == nil || !strings.Contains(err.Error(), "different Micron kinds") {
			t.Errorf("add a %s to a Pton: %v, want the cross-kind refusal", typeLeaf(other), err)
		}
	}
	// field op error, annotated with the field name
	f1 := micronOf(flagon, "f", core.NewBoolean(true))
	f2 := micronOf(flagon, "f", core.NewBoolean(false))
	_, ferr := micronBinaryOp(r, "add", f1, f2)
	if ferr == nil || !strings.Contains(ferr.Error(), `Flagon field "f"`) {
		t.Fatalf("field error not annotated: %v", ferr)
	}
	// applyScalarBinaryOp routes a Micron pair through micronBinaryOp.
	if v, err := applyScalarBinaryOp(r, "add", p1, p2); err != nil || fieldsOf(t, v) != "{x:11 y:22}" {
		t.Fatalf("applyScalarBinaryOp micron pair = %v (err %v)", v, err)
	}
}

func TestQionOp(t *testing.T) {
	r := opsReg(t)
	makeKinds(r, core.TQion)
	a, b := qion("USD", 12), qion("USD", 2)
	sum, err := micronBinaryOp(r, "add", a, b)
	if err != nil || fieldsOf(t, sum) != "{code:'USD' amount:14}" {
		t.Fatalf("qion add = %v (err %v)", sum, err)
	}
	diff, _ := micronBinaryOp(r, "sub", a, b)
	if fieldsOf(t, diff) != "{code:'USD' amount:10}" {
		t.Fatalf("qion sub = %s", fieldsOf(t, diff))
	}
	// different currency
	if _, err := micronBinaryOp(r, "add", a, qion("EUR", 1)); err == nil || !strings.Contains(err.Error(), "different currencies") {
		t.Errorf("qion cross-currency: %v, want the currency refusal", err)
	}
	// mul / div / mod / pow are defined errors
	for _, op := range []string{"mul", "div", "mod", "pow"} {
		if _, err := micronBinaryOp(r, op, a, b); err == nil {
			t.Errorf("qion %s: want error", op)
		}
	}
}

func TestPathonOp(t *testing.T) {
	r := opsReg(t)
	path := core.NewPathonFromString
	p := path("usr/local")
	q := path("bin/boru")
	j, err := micronBinaryOp(r, "add", p, q)
	if err != nil || j.String() != "usr/local/bin/boru" {
		t.Fatalf("pathon join = %q (err %v)", j.String(), err)
	}
	abs := path("/bin")
	if _, err := micronBinaryOp(r, "add", p, abs); err == nil {
		t.Errorf("pathon join absolute rhs: want error")
	}
	// sub: strip suffix, no-match, absolute rhs error
	full := path("usr/local/bin")
	s, _ := micronBinaryOp(r, "sub", full, path("local/bin"))
	if s.String() != "usr" {
		t.Fatalf("pathon sub = %q", s.String())
	}
	s2, _ := micronBinaryOp(r, "sub", full, path("zzz"))
	if s2.String() != "usr/local/bin" {
		t.Fatalf("pathon sub no-match = %q", s2.String())
	}
	if _, err := micronBinaryOp(r, "sub", full, abs); err == nil {
		t.Errorf("pathon sub absolute rhs: want error")
	}
	for _, op := range []string{"mul", "div", "mod", "pow"} {
		if _, err := micronBinaryOp(r, op, p, q); err == nil {
			t.Errorf("pathon %s: want error", op)
		}
	}
}

// A Micron field typed Map or List holds any value — one nested deep, or a
// flex map that holds itself — and the field-wise op walks the pair: a pair
// past the bound is refused as it is, not as a field's type error.
func TestMicronFieldOpDepth(t *testing.T) {
	r := opsReg(t)
	baron, listron := mintMicron(r, "Baron"), mintMicron(r, "Listron")
	makeKinds(r, baron, listron)
	// The field is a level, and each entry below it another.
	at := micronOf(baron, "foo", depthMaps(core.MaxValueDepth-1))
	if out, err := micronBinaryOp(r, "add", at, at); err != nil || !out.Parent().Equal(baron) {
		t.Errorf("add of a pair at the bound = %v, %v", out, err)
	}
	self := core.NewOrderedMap()
	self.Set("a", core.NewInteger(1))
	selfMap := core.NewFlexMap(self)
	self.Set("self", selfMap)
	for name, v := range map[string]core.Value{
		"a map field past the bound":         micronOf(baron, "foo", depthMaps(core.MaxValueDepth)),
		"a list field past the bound":        micronOf(listron, "xs", depthList(core.MaxValueDepth)),
		"a flex map field that holds itself": micronOf(baron, "foo", selfMap),
	} {
		before := core.ValueDepthRefusals()
		_, err := micronBinaryOp(r, "add", v, v)
		if n := core.ValueDepthRefusals() - before; n != 1 || !core.IsValueTooDeep(err) {
			t.Errorf("add over %s: %v, %d refusals; want the refusal, counted once", name, err, n)
		}
		if be, ok := err.(*core.BoruError); !ok || be.Code != "evaluation_limit" {
			t.Errorf("add over %s: %v; want evaluation_limit as it is", name, err)
		}
	}
}

func TestStripSegSuffix(t *testing.T) {
	eq := func(a, b []string) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}
	if got := stripSegSuffix([]string{"a", "b", "c"}, []string{"b", "c"}); !eq(got, []string{"a"}) {
		t.Errorf("suffix strip = %v", got)
	}
	if got := stripSegSuffix([]string{"a", "b"}, []string{"x"}); !eq(got, []string{"a", "b"}) {
		t.Errorf("non-match = %v", got)
	}
	if got := stripSegSuffix([]string{"a"}, nil); !eq(got, []string{"a"}) {
		t.Errorf("empty suffix = %v", got)
	}
	if got := stripSegSuffix([]string{"a"}, []string{"a", "b"}); !eq(got, []string{"a"}) {
		t.Errorf("longer suffix = %v", got)
	}
}

// ---- handlers, returns, helpers ----

func TestOpHandlersDirectErrors(t *testing.T) {
	r := opsReg(t)
	// pass non-matching types straight to the handlers to hit their guards.
	if _, err := stringOpHandler("sub")([]core.Value{core.NewInteger(1), core.NewInteger(2)}, nil, nil, r); err == nil {
		t.Errorf("stringOpHandler with non-strings: want error")
	}
	if _, err := atomOpHandler("sub")([]core.Value{core.NewInteger(1), core.NewInteger(2)}, nil, nil, r); err == nil {
		t.Errorf("atomOpHandler with non-atoms: want error")
	}
	if _, err := bytesOpHandler("sub")([]core.Value{core.NewInteger(1), core.NewInteger(2)}, nil, nil, r); err == nil {
		t.Errorf("bytesOpHandler with non-bytes: want error")
	}
	// happy paths through the handlers (infix form: args[1] OP args[0]).
	out, err := stringOpHandler("sub")([]core.Value{core.NewString("."), core.NewString("a.b")}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("stringOpHandler happy: %v", err)
	}
	if s, _ := out[0].AsConcreteString(); s != "ab" {
		t.Errorf("stringOpHandler sub = %q", s)
	}
	aout, aerr := atomOpHandler("add")([]core.Value{core.NewAtom("b"), core.NewAtom("a")}, nil, nil, r)
	if aerr != nil {
		t.Fatalf("atomOpHandler happy: %v", aerr)
	}
	if name, _ := core.AsAtom(aout[0]); name != "ab" {
		t.Errorf("atomOpHandler add = %q", name)
	}
	bout, berr := bytesOpHandler("sub")([]core.Value{NewBytes([]byte(".")), NewBytes([]byte("a.b"))}, nil, nil, r)
	if berr != nil {
		t.Fatalf("bytesOpHandler happy: %v", berr)
	}
	if got, _ := AsBytes(bout[0]); string(got) != "ab" {
		t.Errorf("bytesOpHandler sub = %q", string(got))
	}
	// micron handler happy path (a Pathon join; infix: args[1] OP args[0]).
	mout, merr := micronOpHandler("add")([]core.Value{core.NewPathonFromString("b"), core.NewPathonFromString("a")}, nil, nil, r)
	if merr != nil || len(mout) != 1 || mout[0].String() != "a/b" {
		t.Fatalf("micronOpHandler happy: %v, %v", mout, merr)
	}
}

func TestSeqReturnsAndMicronReturns(t *testing.T) {
	if got := seqReturnType("div", core.TString); got != core.TInteger {
		t.Errorf("seqReturnType div = %v", got)
	}
	if got := seqReturnType("sub", core.TString); got != core.TString {
		t.Errorf("seqReturnType sub = %v", got)
	}
	// seqOpReturns: concrete operands mirror a guaranteed error in check
	// mode; the residual is the declared type either way.
	r := opsReg(t)
	h := stringOpHandler("div")
	rf := seqOpReturns("div", core.TString, h)
	done := r.Check.Begin()
	out := rf([]core.Value{core.NewString(""), core.NewString("abc")}, r) // "abc" div "" — guaranteed error
	if len(out) != 1 || !out[0].Parent().Equal(core.TInteger) {
		t.Errorf("seqOpReturns residual = %v", out)
	}
	if len(r.Check.Diagnostics) == 0 {
		t.Errorf("seqOpReturns: guaranteed empty-divisor error not mirrored")
	}
	nBefore := len(r.Check.Diagnostics)
	if out := rf([]core.Value{core.NewString(","), core.NewString("a,b")}, r); len(out) != 1 { // fine — no diagnostic
		t.Errorf("seqOpReturns ok-path residual = %v", out)
	}
	if len(r.Check.Diagnostics) != nBefore {
		t.Errorf("seqOpReturns: ok path emitted a diagnostic")
	}
	done()
	// micronOpReturns: same-kind carrier narrows to the kind.
	ekind, ukind := mintMicron(r, "Ekind"), mintMicron(r, "Ukind")
	e := micronOf(ekind, "user", core.NewString("a"))
	mrf := micronOpReturns("add")
	c := mrf([]core.Value{e, e}, r)
	if len(c) != 1 || !c[0].Parent().Equal(ekind) {
		t.Errorf("micronOpReturns same-kind = %v", c)
	}
	// different kinds -> family root; CARRIER operands are NOT mirrored
	// (a carrier's runtime tag can be a strict subtype a more-specific
	// user overload claims — the refinement escape).
	u := micronOf(ukind, "host", core.NewString("x.com"))
	done = r.Check.Begin()
	nBefore = len(r.Check.Diagnostics)
	c = mrf([]core.Value{core.NewCarrier(ekind), core.NewCarrier(ukind)}, r)
	if len(c) != 1 || !c[0].Parent().Equal(core.TMicron) {
		t.Errorf("micronOpReturns cross-kind = %v", c)
	}
	if len(r.Check.Diagnostics) != nBefore {
		t.Errorf("micronOpReturns: carrier operands must not be mirrored")
	}
	if micronOpReturns("mul")([]core.Value{core.NewCarrier(core.TQion), core.NewCarrier(core.TQion)}, r); len(r.Check.Diagnostics) != nBefore {
		t.Errorf("micronOpReturns: Qion carrier operands must not be mirrored")
	}
	// two CONCRETE operands run the full handler (cross-kind pair errors).
	micronOpReturns("sub")([]core.Value{e, u}, r)
	if len(r.Check.Diagnostics) <= nBefore {
		t.Errorf("micronOpReturns concrete cross-kind: no mirror")
	}
	done()
	// wrong arity -> family root, no mirror.
	c = mrf([]core.Value{e}, r)
	if len(c) != 1 || !c[0].Parent().Equal(core.TMicron) {
		t.Errorf("micronOpReturns arity = %v", c)
	}
}

func TestHelperEdges(t *testing.T) {
	if typeLeaf(core.Value{}) != "?" {
		t.Errorf("typeLeaf nil parent")
	}
	if boruErrorDetail(errors.New("plain")) != "plain" {
		t.Errorf("boruErrorDetail non-boru")
	}
	if boruErrorDetail(&core.BoruError{Detail: "d"}) != "d" {
		t.Errorf("boruErrorDetail boru")
	}
	if _, ok := towerOpsFor("add"); !ok {
		t.Errorf("towerOpsFor add missing")
	}
}

// ---- helpers ----

func opsInt(t *testing.T, v core.Value) int64 {
	t.Helper()
	n, err := v.AsConcreteInteger()
	if err != nil {
		t.Fatalf("not an integer: %v", v)
	}
	return n
}

// ---- the finishing step ----

// The scalar defaults are a finishing step: it attaches a word's defaults
// the first time it finds the word, and leaves a word it has done, or one
// no set has registered, as it is.
func TestScalarOpDefaultsStep(t *testing.T) {
	bare, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := finishScalarOpDefaults(bare, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	if err := bare.Err(); err != nil {
		t.Fatalf("a word no set registered is skipped, not refused: %v", err)
	}
	if bare.Lookup("add") != nil {
		t.Fatal("no defaults are attached to a word no set registered")
	}

	r := opsReg(t)
	n, defaults := signatureCounts(r, "add")
	if defaults == 0 {
		t.Fatalf("add carries its scalar defaults: %d signatures, none a default", n)
	}
	// A set installed on the ready registry runs the step again: every word
	// is done, so it attaches nothing twice.
	if err := r.Install("test/after-ready", func(*core.Registry) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if again, _ := signatureCounts(r, "add"); again != n {
		t.Fatalf("a second run attached the defaults again: %d signatures, want %d", again, n)
	}
	// A run handed an empty record attaches them again: the record the
	// registry keeps is what keeps a run from repeating one.
	if err := finishScalarOpDefaults(r, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	if again, _ := signatureCounts(r, "add"); again != n+defaults {
		t.Fatalf("a step with no record attaches each default once more: %d, want %d", again, n+defaults)
	}
}

// signatureCounts is how many signatures r holds for word, and how many of
// them are its defaults.
func signatureCounts(r *core.Registry, word string) (all, defaults int) {
	fn := r.Lookup(word)
	for i := range fn.Signatures {
		if fn.Signatures[i].CoreDefault {
			defaults++
		}
	}
	return len(fn.Signatures), defaults
}
