package pure

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// behave's slots on pure's own registry: the shape each slot refuses, the
// slots sharing one wrapper on a type, and each body run to its answers.
// lang's corpus reached these through `def` and `fn`; here a type is named
// with defType and a function built with fnOf (types_helpers_test.go).

// slotTypes names the two types the slot tests install on: T, a refined
// Integer, and U, a refined String, so [T U] is a pair of different types.
func slotTypes(t *testing.T, r *core.Registry) (tT, tU *core.Type) {
	t.Helper()
	return defType(t, r, "T", "refine Integer"), defType(t, r, "U", "refine String")
}

// types is a type list, for the shapes the tables spell out.
func types(ts ...*core.Type) []*core.Type { return ts }

// tValue is n as a value of typ, as `make T n` builds one where T has no
// make slot.
func tValue(typ *core.Type, n int64) core.Value {
	v := core.NewInteger(n)
	return core.MintRetagged(&v, typ)
}

// TestBehaveRefusesASlotShape pins each slot's shape check through the
// word. Every row is a function whose first signature the slot cannot
// take: the refusal names the slot and what is wrong, and nothing is
// installed. The last row has a shape that fits, on a builtin type, where
// no slot may be installed.
func TestBehaveRefusesASlotShape(t *testing.T) {
	r := opsReg(t)
	tT, tU := slotTypes(t, r)
	for _, c := range []struct {
		slot            string
		params, returns []*core.Type
		want            string
	}{
		{"compare", types(tT), types(core.TInteger), "compare: fn must take 2 args (got 1)"},
		{"compare", types(tT, tT), types(core.TString), "compare: fn must return Integer"},
		{"compare", types(tT, tU), types(core.TInteger), "compare: both params must be the same type"},
		{"canon", types(tT, tT), types(core.TString), "canon: fn must take 1 arg (got 2)"},
		{"canon", types(tT), types(core.TInteger), "canon: fn must return String"},
		{"nodify", types(tT, tT), types(core.TAny), "nodify: fn must take 1 arg (got 2)"},
		{"unify", types(tT), types(tT), "unify: fn must take 2 args (got 1)"},
		{"unify", types(tT, tU), types(tT), "unify: both params must be the same type"},
		{"unify", types(tT, tT), types(core.TInteger), "unify: return type must match input type or be Any"},
		{"truthy", types(tT, tT), types(core.TBoolean), "truthy: fn must take 1 arg (got 2)"},
		{"truthy", types(tT), types(core.TInteger), "truthy: fn must return Boolean"},
		{"deq", types(tT), types(core.TBoolean), "deq: fn must take 2 args (got 1)"},
		{"eq", types(tT, tT), types(core.TInteger), "eq: fn must return Boolean"},
		{"eq", types(tT, tU), types(core.TBoolean), "eq: both params must be the same type"},
		{"size", types(tT, tT), types(core.TInteger), "size: fn must take 1 arg (got 2)"},
		{"size", types(tT), types(core.TString), "size: fn must return Integer"},
		{"make", types(core.TAny, core.TAny), types(tT), "make: fn must take 1 arg (got 2)"},
		{"make", types(core.TAny), types(tT, tT), "make: fn must return exactly 1 value"},
		{"make", types(core.TAny), types(core.TAny), "make: fn must declare a concrete return type"},
		{"compare", types(core.TInteger, core.TInteger), types(core.TInteger), "cannot install on builtin type Integer"},
	} {
		fn := fnOf(t, c.params, c.returns, "0")
		_, err := behaveHandler([]core.Value{core.NewAtom(c.slot), fn}, nil, nil, r)
		if err == nil || !strings.HasPrefix(err.Error(), "behave "+c.slot+": ") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("behave %s over %v → %v: err = %v; want %q", c.slot, c.params, c.returns, err, c.want)
		}
	}
	for _, typ := range []*core.Type{tT, tU, core.TInteger} {
		if _, ok := typ.Behavior().(*userBehavior); ok {
			t.Errorf("a refused behave left a wrapper on %s", typ.Leaf())
		}
	}
}

// TestBehaveSlotsShareOneWrapper installs every slot on one type. The first
// puts the wrapper on it; each later one adds its body to that wrapper, so
// a capability added after another keeps the other's. The unify slot also
// records the type its body's answer is held to.
func TestBehaveSlotsShareOneWrapper(t *testing.T) {
	r := opsReg(t)
	tT, _ := slotTypes(t, r)
	slots := []struct {
		slot            string
		params, returns []*core.Type
		body            string
		kept            func(*userBehavior) []core.Value
	}{
		{"compare", types(tT, tT), types(core.TInteger), "0", func(u *userBehavior) []core.Value { return u.compareBody }},
		{"canon", types(tT), types(core.TString), "'t'", func(u *userBehavior) []core.Value { return u.canonBody }},
		{"nodify", types(tT), types(core.TAny), "1", func(u *userBehavior) []core.Value { return u.nodifyBody }},
		{"unify", types(tT, tT), types(tT), "a", func(u *userBehavior) []core.Value { return u.unifyBody }},
		{"truthy", types(tT), types(core.TBoolean), "true", func(u *userBehavior) []core.Value { return u.truthyBody }},
		{"deq", types(tT, tT), types(core.TBoolean), "true", func(u *userBehavior) []core.Value { return u.deqBody }},
		{"eq", types(tT, tT), types(core.TBoolean), "true", func(u *userBehavior) []core.Value { return u.eqBody }},
		{"size", types(tT), types(core.TInteger), "3", func(u *userBehavior) []core.Value { return u.sizeBody }},
		{"make", types(core.TAny), types(tT), "a", func(u *userBehavior) []core.Value { return u.makeBody }},
	}
	if len(slots) != len(behaviors) {
		t.Fatalf("the test installs %d slots, the table has %d", len(slots), len(behaviors))
	}
	var first *userBehavior
	for _, s := range slots {
		u := behaveOn(t, r, s.slot, fnOf(t, s.params, s.returns, s.body))
		if first == nil {
			first = u
		} else if u != first {
			t.Errorf("behave %s put a second wrapper on T", s.slot)
		}
	}
	for _, s := range slots {
		if body := s.kept(first); len(body) != 1 {
			t.Errorf("T's %s body is %v; want the one installed", s.slot, body)
		}
	}
	if first.unifyTarget != tT {
		t.Errorf("the unify slot holds its answers to %v, want T", first.unifyTarget)
	}
	if first.DelegatesMatchTo() != first.prev {
		t.Error("the wrapper's membership is not the Behavior it wrapped")
	}
}

// TestBehaveCompareBodyAnswers runs a comparator to each of its answers: a
// body's Integer is read by its sign, and a body that fails is the
// comparison's failure, named for the slot and the type.
func TestBehaveCompareBodyAnswers(t *testing.T) {
	r := opsReg(t)
	tT, _ := slotTypes(t, r)
	x, y := tValue(tT, 1), tValue(tT, 2)
	for _, c := range []struct {
		body string
		want int
	}{{"0 sub 9", -1}, {"0", 0}, {"9", 1}, {"a sub b", -1}, {"b sub a", 1}} {
		u := behaveOn(t, r, "compare", fnOf(t, types(tT, tT), types(core.TInteger), c.body))
		if n, err := u.Compare(x, y); err != nil || n != c.want {
			t.Errorf("compare body %q = %d, %v; want %d", c.body, n, err, c.want)
		}
	}
	u := behaveOn(t, r, "compare", fnOf(t, types(tT, tT), types(core.TInteger), "nosuch"))
	if _, err := u.Compare(x, y); err == nil || !strings.HasPrefix(err.Error(), "behave compare T: ") {
		t.Errorf("a failing compare body: err = %v; want it named for the slot and T", err)
	}
}

// TestBehaveUnifyBodyAnswers runs a unifier to each of its answers. The
// body's value is the unification's, held to T's family: T itself stands,
// a value of T's parent (what arithmetic on two T values gives) is retagged
// as a T, and a value outside the family is refused. None, and a body that
// fails, are refusals too — the failure carried as the refusal's cause.
func TestBehaveUnifyBodyAnswers(t *testing.T) {
	r := opsReg(t)
	tT, _ := slotTypes(t, r)
	x, y := tValue(tT, 2), tValue(tT, 3)
	unify := func(body string) (core.Value, *core.UnifyError) {
		t.Helper()
		u := behaveOn(t, r, "unify", fnOf(t, types(tT, tT), types(tT), body))
		return u.Unify(x, y, r)
	}

	if out, uerr := unify("a"); uerr != nil || !out.Parent().Equal(tT) || out.String() != x.String() {
		t.Errorf("unify body a = %v, %v; want the first operand, a T", out, uerr)
	}
	out, uerr := unify("a add b")
	if n, _ := core.AsInteger(out); uerr != nil || !out.Parent().Equal(tT) || n != 5 {
		t.Errorf("unify body `a add b` = %v (%v), %v; want 5 retagged as a T", out, out.Parent(), uerr)
	}
	for _, c := range []struct{ body, want string }{
		{"None", "body returned None"},
		{"'x'", "expected a value in the T family"},
		{"nosuch", "behave unify T: "},
	} {
		if out, uerr := unify(c.body); uerr == nil || !strings.Contains(uerr.Reason, c.want) {
			t.Errorf("unify body %q = %v, %v; want the refusal %q", c.body, out, uerr, c.want)
		}
	}
	if _, uerr := unify("nosuch"); uerr == nil || uerr.Err == nil {
		t.Errorf("a failing unify body's refusal carries no cause: %v", uerr)
	}
}

// TestNodifyRunsTheSlot pins the `nodify` word over the slot: a value of a
// type with a nodify body is the body's projection, one with none is
// itself, and a body that fails is the word's failure.
func TestNodifyRunsTheSlot(t *testing.T) {
	r := opsReg(t)
	tT, _ := slotTypes(t, r)
	nodify := func(v core.Value) (core.Value, error) {
		out, err := NodifyHandler([]core.Value{v}, nil, nil, r)
		if err != nil {
			return core.Value{}, err
		}
		return out[0], nil
	}

	if out, err := nodify(core.NewInteger(4)); err != nil || out.String() != "4" {
		t.Errorf("nodify 4 = %v, %v; want 4", out, err)
	}
	behaveOn(t, r, "nodify", fnOf(t, types(tT), types(core.TAny), "a add 1"))
	if out, err := nodify(tValue(tT, 4)); err != nil || out.String() != "5" {
		t.Errorf("nodify of a T whose body adds one = %v, %v; want 5", out, err)
	}
	behaveOn(t, r, "nodify", fnOf(t, types(tT), types(core.TAny), "nosuch"))
	if out, err := nodify(tValue(tT, 4)); err == nil || !strings.HasPrefix(err.Error(), "behave nodify T: ") {
		t.Errorf("nodify of a T whose body fails = %v, %v; want the body's failure", out, err)
	}
}

// TestBehaveCanonBodyRenders runs a canon body to its three outcomes: its
// String is the value's text, its own failure is shown as text in the
// value's place, and the nesting count's refusal of the body's run goes up
// as it was raised (NUR551) — where a display, which has no error to
// return, shows it as the failure.
func TestBehaveCanonBodyRenders(t *testing.T) {
	r := opsReg(t)
	tT, _ := slotTypes(t, r)
	v := tValue(tT, 7)

	u := behaveOn(t, r, "canon", fnOf(t, types(tT), types(core.TString), "'T!'"))
	if s, err := u.FormatStrict(v); err != nil || s != "T!" {
		t.Errorf("a canon body's String: %q, %v; want T!", s, err)
	}
	if s := v.String(); s != "T!" {
		t.Errorf("a T renders as %q; want its canon body's T!", s)
	}

	u = behaveOn(t, r, "canon", fnOf(t, types(tT), types(core.TString), "nosuch"))
	if s, err := u.FormatStrict(v); err != nil || !strings.HasPrefix(s, "<T canon-error: ") {
		t.Errorf("a failing canon body: %q, %v; want the failure as text", s, err)
	}

	// The body's run fits the count and the argument group inside it does
	// not: the group is refused under the run, which keeps the refusal.
	r.SetEvalStackLimit(8 << 10)
	u = behaveOn(t, r, "canon", fnOf(t, types(tT), types(core.TString), "'T' add ('!' add '!')"))
	s, err := u.FormatStrict(v)
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "evaluation_limit" || !strings.Contains(be.Detail, "nested too deeply") || s != "" {
		t.Errorf("a canon body the count refuses: %q, %v; want the count's refusal", s, err)
	}
	if shown := u.Format(v); !strings.HasPrefix(shown, "<T canon-error: ") || !strings.Contains(shown, "nested too deeply") {
		t.Errorf("a display of a refused canon body = %q; want the refusal as the failure", shown)
	}
}

// TestBehaveMakeBodyConstructs runs a constructor through `make`: the body
// builds the value, and a `make` of its own type inside it is the kernel's
// construction, not the body again — the slot declines while its body runs.
func TestBehaveMakeBodyConstructs(t *testing.T) {
	r := opsReg(t)
	tT, _ := slotTypes(t, r)
	u := behaveOn(t, r, "make", fnOf(t, types(core.TAny), types(tT), "make T (a add 1)"))
	out := valueOf(t, r, "make T 5")
	if n, _ := core.AsInteger(out); !out.Parent().Equal(tT) || n != 6 {
		t.Errorf("make T 5 with a body that adds one = %v (%v); want 6 as a T", out, out.Parent())
	}
	u.inMake = true
	if _, err := u.MakeValue(tT, core.NewInteger(1)); !errors.Is(err, core.ErrNoMaker) {
		t.Errorf("the slot inside its own body: err = %v, want ErrNoMaker", err)
	}
	u.inMake = false
}

// TestBehaveReturnsSeesThroughAFnMemberRead pins behaveReturns' carrier arm
// (NUR257). A function read out of a container reaches the check pass as a
// carrier; where the pass tagged that read, it sees through it to the
// function the read resolved — the one the run installs — and notes it as
// a reader of the type. An untagged carrier, and a call the run would
// refuse, note nothing; and a constructor seen through a read notes its
// reader but not a maker, which only a concrete function notes.
func TestBehaveReturnsSeesThroughAFnMemberRead(t *testing.T) {
	r := opsReg(t)
	tT, _ := slotTypes(t, r)
	r.Check.Mode = true
	member := core.NewCarrier(core.TFunction)
	core.SetID(&member, core.GenerateID("member"))
	readers := func() int { return len(r.Check.BehaveReaders) }

	if out := behaveReturns([]core.Value{core.NewAtom("truthy"), member}, r); out != nil || readers() != 0 {
		t.Errorf("an untagged carrier: out=%v, %d reader(s); want nothing noted", out, readers())
	}

	r.Check.FnMemberReads = map[string]core.Value{
		core.IDOf(&member): fnOf(t, types(tT), types(core.TBoolean), "true"),
	}
	if out := behaveReturns([]core.Value{core.NewAtom("truthy"), member}, r); out != nil || readers() != 1 ||
		r.Check.BehaveReaders[0].Target != core.NodeOf(tT) {
		t.Errorf("a tagged read: out=%v, readers=%v; want T's reader noted", out, r.Check.BehaveReaders)
	}
	if out := behaveReturns([]core.Value{core.NewAtom("nope"), member}, r); out != nil || readers() != 1 {
		t.Errorf("an unknown slot through the read: out=%v, %d reader(s); want nothing more noted", out, readers())
	}

	r.Check.FnMemberReads[core.IDOf(&member)] = fnOf(t, types(core.TAny), types(tT), "a")
	if out := behaveReturns([]core.Value{core.NewAtom("make"), member}, r); out != nil || readers() != 2 {
		t.Errorf("a constructor through the read: out=%v, %d reader(s); want its reader noted", out, readers())
	}
	if r.Check.BehaveMakers[core.NodeOf(tT)] {
		t.Error("a constructor seen through a read noted T's maker")
	}
}
