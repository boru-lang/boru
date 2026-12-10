package pure

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"

	"github.com/cockroachdb/apd/v3"
)

// The type words on pure's own registry: `is` over each kind of type it
// answers, the type constructors (`refine` and the Ideals' constructors it
// dispatches to, `enum`, the generic schemas), the type algebra over a
// list (`tany`, `tall`), `convert`'s scalar conversions, and the check
// pass's models of `as`, `typeof`, `convert` and the list fold. lang's
// corpus reached these through `def`; here a type is named with defType
// (types_helpers_test.go).

// runSrc runs src on r and returns what it leaves, or its error.
func runSrc(t *testing.T, r *core.Registry, src string) ([]core.Value, error) {
	t.Helper()
	program, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	return core.NewTop(r).Run(program)
}

// wantRefused runs src and wants an error that says want.
func wantRefused(t *testing.T, r *core.Registry, src, want string) {
	t.Helper()
	if out, err := runSrc(t, r, src); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%s = %v, %v; want the refusal %q", src, out, err, want)
	}
}

// TestIsOverEachKindOfType pins `is` against each kind of type pure's own
// words build. A class is answered by the tag the value carries, and two
// type literals by the lattice; a Type-rooted kind such as Function by its
// membership. A union keeps its strict answer for a value the
// alternatives' families admit but no alternative is: 42 is not (T tor
// String) for T a refined Integer. Against a value, the answer is the
// unification's when it gives back the value as it is: a T is 5, but 5
// is not a T, where the unification narrows it. A typed child that cannot
// be resolved is the word's failure.
func TestIsOverEachKindOfType(t *testing.T) {
	r := opsReg(t)
	defType(t, r, "P", "class {a:Integer}")
	defType(t, r, "T", "refine Integer")
	for _, c := range []struct{ src, want string }{
		{"(make P {a:1}) is P", "true"},
		{"5 is P", "false"},
		{"Integer is Number", "true"},
		{"Number is Integer", "false"},
		{"5 is Function", "false"},
		{"(T tor String) is Disjunct", "true"},
		{"42 is (T tor String)", "false"},
		{"'s' is (T tor String)", "true"},
		{"(make T 42) is (T tor String)", "true"},
		{"(make T 5) is 5", "true"},
		{"5 is (make T 5)", "false"},
	} {
		if got := valueOf(t, r, c.src); got.String() != c.want {
			t.Errorf("%s = %v; want %s", c.src, got, c.want)
		}
	}
	wantRefused(t, r, "[5] is [:(nosuch)]", "nosuch")
}

// TestIsAgainstASurface pins `is` over a surface's own value, as `is`
// meets one written in place rather than by name: its members are the
// types recorded as exposing it, and a value of any other type is not.
func TestIsAgainstASurface(t *testing.T) {
	r := opsReg(t)
	tT, _ := slotTypes(t, r)
	r.RegisterNativeFunc(areaWord(tT))
	if err := core.InstallType(r, "Shape", shapeSurface(t, r, "area")); err != nil {
		t.Fatal(err)
	}
	shape := valueOf(t, r, "Shape")
	if _, err := exposesHandler([]core.Value{shape, valueOf(t, r, "T")}, nil, nil, r); err != nil {
		t.Fatal(err)
	}
	surface, ok := core.TypeContentOf(shape)
	if !ok || !core.IsSurfaceType(surface) {
		t.Fatalf("Shape's content is %v; want its surface", surface)
	}
	for _, c := range []struct {
		v    core.Value
		want string
	}{{tValue(tT, 5), "true"}, {core.NewInteger(5), "false"}} {
		out, err := isHandler([]core.Value{surface, c.v}, nil, nil, r)
		if err != nil || len(out) != 1 || out[0].String() != c.want {
			t.Errorf("%v is Shape's surface = %v, %v; want %s", c.v, out, err, c.want)
		}
	}
}

// TestIsReadsANameAgainstAShape pins `is` with a function shape on the
// right and a name on the left: a name bound to a function is asked about
// the function, so `f is (fnsig …)` answers for what f is bound to. A name
// bound to anything else is asked about as the name.
func TestIsReadsANameAgainstAShape(t *testing.T) {
	r := opsReg(t)
	shape := core.NewFnUndef(core.FnUndefInfo{Sigs: []core.FnSigSpec{{
		Params:  []core.FnParam{{Type: core.TInteger}},
		Returns: []*core.Type{core.TInteger},
	}}})
	r.Defs.Push("inc", fnOf(t, types(core.TInteger), types(core.TInteger), "1"))
	r.Defs.Push("shout", fnOf(t, types(core.TString), types(core.TString), "'!'"))
	r.Defs.Push("five", core.NewInteger(5))
	for _, c := range []struct{ name, want string }{{"inc", "true"}, {"shout", "false"}, {"five", "false"}, {"unbound", "false"}} {
		out, err := isHandler([]core.Value{shape, core.NewAtom(c.name)}, nil, nil, r)
		if err != nil || len(out) != 1 || out[0].String() != c.want {
			t.Errorf("%s is the shape = %v, %v; want %s", c.name, out, err, c.want)
		}
	}
}

// TestIsWithAPredicateThatCannotAnswer pins the two ways a predicate
// function on the right fails to answer. A body that fails says no
// member; a body that meets a value nested past the bound did not reach
// an answer, and `is` is refused (NUR535).
func TestIsWithAPredicateThatCannotAnswer(t *testing.T) {
	r := opsReg(t)
	failing := fnParams(t, []core.FnParam{{Name: "n", Type: core.TAny}}, types(core.TBoolean), "nosuch")
	if out, err := isHandler([]core.Value{failing, core.NewInteger(4)}, nil, nil, r); err != nil || core.Canon(out) != "false" {
		t.Errorf("4 is a failing predicate = %v, %v; want false", core.Canon(out), err)
	}
	walking := fnParams(t, []core.FnParam{{Name: "n", Type: core.TAny}}, types(core.TBoolean), "n deq n")
	if out, err := isHandler([]core.Value{walking, core.NewInteger(4)}, nil, nil, r); err != nil || core.Canon(out) != "true" {
		t.Errorf("4 is a predicate comparing it with itself = %v, %v; want true", core.Canon(out), err)
	}
	if out, err := isHandler([]core.Value{walking, depthList(core.MaxValueDepth + 1)}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("a value too deep for the predicate = %v, %v; want the depth refusal", out, err)
	}
}

// TestIsRefusedWhereTheMemberTestIsTooDeep pins `is` against a Type-rooted
// kind whose member test unifies: a value against a negation is a member
// where it does not unify with what the negation excludes, and where that
// unification meets values nested past the bound, `is` did not reach an
// answer and is refused (NUR535). Within the bound it answers.
func TestIsRefusedWhereTheMemberTestIsTooDeep(t *testing.T) {
	r := opsReg(t)
	for name, depth := range map[string]int{"Shallow": 3, "Deep": core.MaxValueDepth + 1} {
		if err := core.InstallType(r, name, core.NewNegation(depthList(depth))); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := isHandler([]core.Value{valueOf(t, r, "Shallow"), depthList(3)}, nil, nil, r); err != nil || core.Canon(out) != "false" {
		t.Errorf("a value is the negation of itself = %v, %v; want false", core.Canon(out), err)
	}
	if out, err := isHandler([]core.Value{valueOf(t, r, "Shallow"), core.NewInteger(1)}, nil, nil, r); err != nil || core.Canon(out) != "true" {
		t.Errorf("1 is the negation of a list = %v, %v; want true", core.Canon(out), err)
	}
	if out, err := isHandler([]core.Value{valueOf(t, r, "Deep"), depthList(core.MaxValueDepth + 1)}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("a value too deep for the negation's test = %v, %v; want the depth refusal", out, err)
	}
}

// TestRefineConstructsEachKind pins `refine` over each kind of base. A
// class builds a subclass, and the bare Table literal a table of a named
// record; a record or a table type, and a base no kind claims, are
// refused, as is the Object kind's constructor over anything but a class,
// with the class form to use instead. A kind the registry has switched off
// is named as unavailable, not unknown.
func TestRefineConstructsEachKind(t *testing.T) {
	r := opsReg(t)
	defType(t, r, "P", "class {a:Integer}")
	defType(t, r, "R", "refine Record [a:Integer]")
	tb := valueOf(t, r, "refine Table R")
	if !core.IsTableType(tb) {
		t.Errorf("refine Table R = %v; want a table type", tb)
	}
	defType(t, r, "Tb", "refine Table R")

	sub := valueOf(t, r, "refine P {b:String}")
	if info, err := core.AsClassType(sub); err != nil || len(info.AllFields().Keys()) != 2 {
		t.Errorf("refine P {b:String} = %v (%v); want a class with a and b", sub, err)
	}
	for _, c := range []struct{ src, want string }{
		{"refine R [b:String]", "a record type has no subtyping"},
		{"refine Tb R", "a table type has no subtyping"},
	} {
		wantRefused(t, r, c.src, c.want)
	}
	// Integer has a one-argument refine, which `refine Integer 5` reaches
	// with 5 left over; the two-argument form is asked directly.
	if _, err := refinePlain(core.NewTypeLiteral(core.TInteger), core.NewInteger(5), r); err == nil ||
		!strings.Contains(err.Error(), "refine: base must be Record, Table, or a class type, got Integer") {
		t.Errorf("refine Integer 5 in the two-argument form: %v; want the refusal", err)
	}
	// The bare Object literal is the language layer's name; its kind's
	// constructor is asked directly.
	if _, err := r.Ideals.Get("Object").Construct(core.NewInteger(1), valueOf(t, r, "{a:Integer}"), r); err == nil ||
		!strings.Contains(err.Error(), "refine Object is no longer the class form") {
		t.Errorf("the Object constructor over a non-class: %v; want the refusal", err)
	}

	r.Ideals.Get("Table").Enabled = false
	wantRefused(t, r, "refine Table R", "refine: the Table type-kind is not available in this registry")
}

// TestConstructorsBuildAGenericSchema pins a pending `gen` spec through
// the constructors that take one: `refine Record` and `class` build a
// schema over the spec's parameters. A refine that fails, or that builds
// something other than a record, is refused with the spec's bindings
// gone, so its parameter names no longer resolve.
func TestConstructorsBuildAGenericSchema(t *testing.T) {
	r := opsReg(t)
	pending := func() {
		t.Helper()
		spec := &core.GenSpecInfo{Params: []core.GenParam{{Name: "V"}}}
		core.PushGenBindings(r, spec)
		if err := r.SetPendingGen(spec); err != nil {
			t.Fatal(err)
		}
	}
	isSchema := func(v core.Value) bool {
		info, ok := v.Data().(*core.TypeSchemaInfo)
		return ok && len(info.Params) == 1 && info.Params[0].Name == "V"
	}
	unbound := func(when string) {
		t.Helper()
		if r.PendingGen() != nil {
			t.Errorf("%s: the spec is still pending", when)
		}
		if out, err := runSrc(t, r, "V"); err == nil {
			t.Errorf("%s: V still resolves, to %v", when, out)
		}
	}

	for _, src := range []string{"refine Record [value:V]", "class {value:V}"} {
		pending()
		if out := valueOf(t, r, src); !isSchema(out) {
			t.Errorf("%s under gen [V] = %v; want a schema over V", src, out)
		}
		unbound(src)
	}

	pending()
	if _, err := refineHandler([]core.Value{core.NewTypeLiteral(core.TInteger), core.NewInteger(5)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "refine: base must be Record, Table, or a class type") {
		t.Errorf("refine Integer 5 under gen [V]: %v; want the refusal", err)
	}
	unbound("a refused refine")

	table, record := valueOf(t, r, "Table"), valueOf(t, r, "refine Record [a:Integer]")
	pending()
	_, err := refineHandler([]core.Value{table, record}, nil, nil, r)
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "gen_unsupported_constructor" {
		t.Errorf("refine Table under gen [V]: %v; want gen_unsupported_constructor", err)
	}
	unbound("a refine that builds a table")
}

// TestRefineBareForms pins the one-argument `refine`. A named type that
// records content gives that content, for the paired `def` to rebuild; a
// structural type that is not a named node is itself; a value that is no
// type is refused.
func TestRefineBareForms(t *testing.T) {
	r := opsReg(t)
	defType(t, r, "R", "refine Record [a:Integer]")
	if out := valueOf(t, r, "refine R"); !core.IsRecordType(out) || core.IsBareTypeNode(&out) || out.String() != "record{a:Integer}" {
		t.Errorf("refine R = %v; want R's record content", out)
	}
	record := valueOf(t, r, "refine Record [a:Integer]")
	if out, err := refineBareHandler([]core.Value{record}, nil, nil, r); err != nil || len(out) != 1 || !core.IsRecordType(out[0]) {
		t.Errorf("refine over a record type = %v, %v; want the record type", out, err)
	}
	if _, err := refineBareHandler([]core.Value{core.NewInteger(5)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "refine: argument must be a type, got 5") {
		t.Errorf("refine 5: %v; want the refusal", err)
	}
}

// TestEnumElements pins `enum` over its list. A word in the list is an
// alternative by its name, as an atom, so the atom is a member and another
// is not; under a typed list each element must be of the child type, and
// one that is not is refused by name.
func TestEnumElements(t *testing.T) {
	r := opsReg(t)
	if colours := valueOf(t, r, "enum [ red green ]"); colours.String() != "red tor green" {
		t.Errorf("enum [ red green ] = %v; want red tor green", colours)
	}
	for _, c := range []struct{ src, want string }{
		{"red/q is (enum [ red green ])", "true"},
		{"blue/q is (enum [ red green ])", "false"},
	} {
		if out := valueOf(t, r, c.src); out.String() != c.want {
			t.Errorf("%s = %v; want %s", c.src, out, c.want)
		}
	}
	typed := core.NewTypedListWithElements(core.NewTypeLiteral(core.TInteger),
		[]core.Value{core.NewInteger(1), core.NewString("x")})
	if _, err := enumHandler([]core.Value{typed}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "enum: element 'x' does not satisfy child type Integer") {
		t.Errorf("enum over [:Integer 1 \"x\"]: %v; want the element refused", err)
	}
}

// TestTypeWordsCheckModels pins the check pass's models of the type words
// over concrete operands, where the pass knows the answer: `typeof` is the
// value's type, `as` the value ascribed (or a carrier at the target where
// the value is dynamic), and an `as` the run would refuse is reported as
// its diagnostic, on the straight line only.
func TestTypeWordsCheckModels(t *testing.T) {
	r := opsReg(t)
	if out := typeofReturns([]core.Value{core.NewInteger(1)}, r); len(out) != 1 || out[0].String() != "Integer" {
		t.Errorf("typeof 1 in check mode = %v; want Integer", out)
	}

	number := core.NewTypeLiteral(core.TNumber)
	out := asReturns([]core.Value{number, core.NewInteger(1)}, r)
	if len(out) != 1 || out[0].String() != "1" || out[0].AscribedType() != core.TNumber {
		t.Errorf("as Number 1 = %v; want 1 ascribed Number", out)
	}
	out = asReturns([]core.Value{number, core.NewDynamicCarrier(core.TAny)}, r)
	if len(out) != 1 || !out[0].Carrier() || !out[0].Parent().Equal(core.TNumber) || out[0].AscribedType() != core.TNumber {
		t.Errorf("as Number over a dynamic Any = %v; want a Number carrier", out)
	}

	refusals := [][]core.Value{
		{core.NewInteger(5), core.NewInteger(1)},
		{core.NewTypeLiteral(core.TString), core.NewInteger(1)},
	}
	for _, args := range refusals {
		if out := asReturns(args, r); len(out) != 1 || !core.IsDynamic(&out[0]) || len(r.Check.Diagnostics) != 0 {
			t.Errorf("as %v outside check mode = %v, %v; want the dynamic Any, nothing reported", args, out, r.Check.Diagnostics)
		}
	}
	r.Check.Mode = true
	for i, args := range refusals {
		if out := asReturns(args, r); len(out) != 1 || !core.IsDynamic(&out[0]) || len(r.Check.Diagnostics) != i+1 {
			t.Errorf("as %v in check mode = %v, %v; want the dynamic Any and one more diagnostic", args, out, r.Check.Diagnostics)
		}
	}
	if d := r.Check.Diagnostics; len(d) == 2 && d[1].Word != "as" {
		t.Errorf("the diagnostic names %q; want as", d[1].Word)
	}
}

// TestConvertScalarReturnsFlagsAFloatIntoABig pins the check pass's one
// type-decidable convert failure: a Float proven by the pass, converted
// to BigInteger or BigDecimal, is reported with the run's message. Into
// any other type, and outside check mode, nothing is reported.
func TestConvertScalarReturnsFlagsAFloatIntoABig(t *testing.T) {
	r := opsReg(t)
	f := core.NewFloat(1.5)
	call := func(target *core.Type) {
		t.Helper()
		if out := convertScalarReturns([]core.Value{core.NewTypeLiteral(target), f}, r); len(out) != 1 {
			t.Errorf("convert %s 1.5 in check mode = %v; want one result", target.Leaf(), out)
		}
	}
	call(core.TBigInteger)
	if len(r.Check.Diagnostics) != 0 {
		t.Errorf("outside check mode: %v; want nothing reported", r.Check.Diagnostics)
	}
	r.Check.Mode = true
	for _, target := range []*core.Type{core.TBigInteger, core.TBigDecimal, core.TString} {
		call(target)
	}
	d := r.Check.Diagnostics
	if len(d) != 2 || !strings.Contains(d[0].Detail, "Float to BigInteger") || !strings.Contains(d[1].Detail, "Float to BigDecimal") {
		t.Errorf("check mode reported %v; want the BigInteger and BigDecimal refusals", d)
	}
}

// TestTypeAlgebraOverLists pins `tany` and `tall` and the check pass's
// fold of them. The union of nothing is Never, of one type that type, and
// of types the union absorbs to nothing, Never; the meet of nothing is
// Any, of a type and its subtype the subtype. A meet past the depth bound
// is refused. The fold answers the run's result where every element is
// known, a union as a carrier bound to it, and the dynamic Any where the
// run fails.
func TestTypeAlgebraOverLists(t *testing.T) {
	r := opsReg(t)
	for _, c := range []struct{ src, want string }{
		{"tany []", "Never"},
		{"tany [Integer]", "Integer"},
		{"tany [Never Never]", "Never"},
		{"tall []", "Any"},
		{"tall [Number Integer]", "Integer"},
		{"tall [Integer]", "Integer"},
	} {
		if got := valueOf(t, r, c.src); got.String() != c.want {
			t.Errorf("%s = %v; want %s", c.src, got, c.want)
		}
	}
	deep := core.NewList([]core.Value{depthList(core.MaxValueDepth + 1), depthList(core.MaxValueDepth + 1)})
	if out, err := tallHandler([]core.Value{deep}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("tall over two values too deep = %v, %v; want the depth refusal", out, err)
	}

	tanyFold, tallFold := typeAlgebraListFold(tanyHandler), typeAlgebraListFold(tallHandler)
	if out := tanyFold([]core.Value{valueOf(t, r, "[Integer]")}, r); len(out) != 1 || out[0].String() != "Integer" || core.IsDynamic(&out[0]) {
		t.Errorf("the fold of tany [Integer] = %v; want Integer", out)
	}
	if out := tanyFold([]core.Value{valueOf(t, r, "[Integer String]")}, r); len(out) != 1 || !core.IsDynamic(&out[0]) || !strings.Contains(out[0].String(), "String") {
		t.Errorf("the fold of tany [Integer String] = %v; want a carrier bound to the union", out)
	}
	if out := tallFold([]core.Value{deep}, r); len(out) != 1 || !core.IsDynamic(&out[0]) || !out[0].Parent().Equal(core.TAny) {
		t.Errorf("the fold of a tall the run refuses = %v; want the dynamic Any", out)
	}
	unknown := core.NewList([]core.Value{core.NewTypeLiteral(core.TInteger), core.NewCarrier(core.TType)})
	if out := tanyFold([]core.Value{unknown}, r); len(out) != 1 || !core.IsDynamic(&out[0]) || !out[0].Parent().Equal(core.TAny) {
		t.Errorf("the fold of tany over an element the pass cannot know = %v; want the dynamic Any", out)
	}
}

// TestTypeWordsOverValues pins the type words that take a value or a
// named type: `base` of a value is its type's base, `pathof` a type's
// path, and `tpartial` of a named record its fields made optional; a type
// tpartial cannot read is refused.
func TestTypeWordsOverValues(t *testing.T) {
	r := opsReg(t)
	if out := valueOf(t, r, "base 5"); out.String() != valueOf(t, r, "base Integer").String() {
		t.Errorf("base 5 = %v; want what base Integer is", out)
	}
	if out := valueOf(t, r, "pathof Integer"); !out.Parent().Equal(core.TList) {
		t.Errorf("pathof Integer = %v; want its path as a list", out)
	}
	defType(t, r, "R", "refine Record [a:Integer]")
	out, err := tpartialHandler([]core.Value{valueOf(t, r, "R")}, nil, nil, r)
	if err != nil || len(out) != 1 || !core.IsRecordType(out[0]) || !strings.Contains(out[0].String(), "None") {
		t.Errorf("tpartial R = %v, %v; want R's record with a optional", out, err)
	}
	if _, err := tpartialHandler([]core.Value{core.NewTypeLiteral(core.TInteger)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "tpartial: argument must be a Record or Object type, got Integer") {
		t.Errorf("tpartial Integer: %v; want the refusal", err)
	}
}

// TestConvertToEachBase pins convertTo's arms the language reaches with a
// base option or a Big value: an Integer written in each base, a String
// read in each, the bases it does not know, and the values each target
// cannot hold.
func TestConvertToEachBase(t *testing.T) {
	huge, _ := new(big.Int).SetString("100000000000000000000", 10)
	bigDec, _, _ := apd.NewFromString("1e30")
	frac, _, _ := apd.NewFromString("3.7")
	for _, c := range []struct {
		src    core.Value
		target *core.Type
		base   string
		want   string // the result's text, or the error's
	}{
		{core.NewInteger(255), core.TString, "HEX", "FF"},
		{core.NewInteger(5), core.TString, "bin", "101"},
		{core.NewInteger(8), core.TString, "oct", "10"},
		{core.NewInteger(5), core.TString, "dec2", `convert: unknown base "dec2"`},
		{core.NewFloat(1.5), core.TString, "hex", `convert: base "hex" only supported for integer to string`},
		{core.NewString("x"), core.TFloat, "", `convert: cannot convert "x" to float`},
		{core.NewBigInteger(huge), core.TInteger, "", "overflows Integer (int64) range"},
		{core.NewBigDecimal(bigDec), core.TInteger, "", "overflows Integer (int64) range"},
		{core.NewString("x"), core.TInteger, "", `convert: cannot convert "x" to number`},
		{core.NewString("ff"), core.TInteger, "hex", "255"},
		{core.NewString("101"), core.TInteger, "bin", "5"},
		{core.NewString("17"), core.TInteger, "oct", "15"},
		{core.NewString("1"), core.TInteger, "dec2", `convert: unknown base "dec2"`},
		{core.NewString("zz"), core.TInteger, "hex", `convert: cannot convert "zz" to number (base 16)`},
		{core.NewBigInteger(huge), core.TBigInteger, "", "100000000000000000000"},
		{core.NewBigDecimal(frac), core.TBigInteger, "", "3"},
		{core.NewString("x"), core.TBigInteger, "", `convert: cannot convert "x" to BigInteger`},
		{core.NewString("x"), core.TBigDecimal, "", `convert: cannot convert "x" to BigDecimal`},
	} {
		out, err := convertTo(c.src, c.target, c.base)
		got := ""
		if err != nil {
			got = err.Error()
		} else {
			got = core.ValToString(out)
		}
		if !strings.Contains(got, c.want) {
			t.Errorf("convert %s %v (base %q) = %q; want %q", c.target.Leaf(), c.src, c.base, got, c.want)
		}
	}
}

// deepConverter is a kind whose List conversion is refused at the depth
// bound, as a tensor's view at a rank past it is (NUR535).
type deepConverter struct{ core.TypeBehavior }

func (deepConverter) ToMap(core.Value) (core.Value, error) {
	return core.NewMap(core.NewOrderedMap()), nil
}
func (deepConverter) ToList(core.Value) (core.Value, error) {
	return core.Value{}, core.ValueTooDeep("")
}

// TestConvertAClassInstance pins `convert Map` and `convert List` over a
// class instance: Map gives its fields, and List what the class's kind
// converts it to. A kind whose conversion is refused at the depth bound
// refuses `convert`, the refusal as it was raised.
func TestConvertAClassInstance(t *testing.T) {
	r := opsReg(t)
	defType(t, r, "P", "class {a:Integer}")
	if out := valueOf(t, r, "convert Map (make P {a:1})"); out.String() != "{a:1}" {
		t.Errorf("convert Map (make P {a:1}) = %v; want {a:1}", out)
	}
	if out := valueOf(t, r, "convert List (make P {a:1})"); !out.Parent().ConformsTo(core.TList) {
		t.Errorf("convert List (make P {a:1}) = %v; want a list", out)
	}
	tT, _ := slotTypes(t, r)
	tT.SetBehavior(deepConverter{core.DefaultBehavior})
	if out, err := convertIdealHandler([]core.Value{core.NewTypeLiteral(core.TList), tValue(tT, 1)}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("convert List over a conversion refused at the bound = %v, %v; want the depth refusal", out, err)
	}
}

// istype reports whether a value is a type, or holds one.
func TestIstypeAnswers(t *testing.T) {
	wantAnswers(t, opsReg(t), [][2]string{
		{`istype Integer`, `true`},
		{`istype 5`, `false`},
		{`istype [Integer]`, `true`},
		{`istype [1 [String]]`, `true`},
		{`istype [1 [2]]`, `false`},
	})
}
