package pure

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The behave word's internals: tests that read the wrapper (userBehavior)
// and the slot table (behaviors) directly, moved here from lang/go/native
// with the code. A type is named with defType and a body built with fnOf,
// as `def` and `fn` would (types_helpers_test.go).

// TestUnknownBehaviorNamesEverySlot pins that the unknown-name error is
// derived from the table, not written out. The literal it replaced still
// said "compare, canon, nodify, unify" after three slots were added — a
// user asking `behave truthy/q` on a typo would have been told truthy
// does not exist.
func TestUnknownBehaviorNamesEverySlot(t *testing.T) {
	// `def T (refine Integer)` then `behave nope/q (fn [[T] [Boolean] [true]])`.
	r := opsReg(t)
	typ := defType(t, r, "T", "refine Integer")
	body := fnOf(t, []*core.Type{typ}, []*core.Type{core.TBoolean}, "true")
	_, err := behaveHandler([]core.Value{core.NewAtom("nope"), body}, nil, nil, r)
	if err == nil {
		t.Fatal("an unknown behavior name was accepted")
	}
	msg := err.Error()
	for name := range behaviors {
		if !strings.Contains(msg, name) {
			t.Errorf("the unknown-name error omits the installable slot %q: %s", name, msg)
		}
	}
	// And it must not advertise a name the table does not carry.
	if strings.Contains(msg, "nope;") {
		t.Errorf("the error echoes the bad name into the known list: %s", msg)
	}
}

// prevMaker is a Behavior that also constructs — the shape a Go-side host
// type would install directly.
type prevMaker struct {
	core.TypeBehavior
	built core.Value
}

func (p prevMaker) MakeValue(*core.Type, core.Value) (core.Value, error) { return p.built, nil }

// A wrapper carrying no make body hands construction to the Behavior it
// REPLACED, rather than declining outright.
//
// Not reachable from boru source: `behave` reuses an existing wrapper on
// the same type rather than nesting, and refuses builtin types outright,
// so no boru program can put a Maker underneath a wrapper. It is reachable
// the day a Go host installs a constructing Behavior on a user type and a
// boru `behave canon` wraps it — at which point declining here would
// silently drop that constructor, since makerCapability's walk moves on to
// the PARENT node and never revisits this one.
func TestBehaveMakeDelegatesToTheWrappedBehavior(t *testing.T) {
	built := core.NewFloat(7)
	u := &userBehavior{prev: prevMaker{TypeBehavior: core.DefaultBehavior, built: built}}
	out, err := u.MakeValue(core.TFloat, core.NewString("x"))
	if err != nil {
		t.Fatalf("delegation must reach the wrapped Maker: %v", err)
	}
	if f, _ := core.AsFloat(out); f != 7 {
		t.Errorf("got %s, want the wrapped Behavior's answer", out.String())
	}
	// …and with no Maker underneath, it declines so the parent-chain walk
	// continues rather than claiming the construction.
	plain := &userBehavior{prev: core.DefaultBehavior}
	if _, err := plain.MakeValue(core.TFloat, core.NewString("x")); !errors.Is(err, core.ErrNoMaker) {
		t.Errorf("a slotless wrapper must decline with ErrNoMaker, got %v", err)
	}
}

// The wrapper says what it does, so a walk can read through it with its
// own count (NUR535): its Format and Equal are the Behavior beneath it's
// wherever no canon body runs (core.FormatDelegating,
// core.EqualDelegating). The programs that ended the process are rows of
// lang/spec/edge-containers-2.tsv.
func TestBehaveWrapperNamesWhatItDelegatesTo(t *testing.T) {
	r := opsReg(t)
	// def S (refine List)  behave size/q (fn [[xs:S] [Integer] [42]])
	s := defType(t, r, "S", "refine List")
	sized := behaveOn(t, r, "size", fnOf(t, []*core.Type{s}, []*core.Type{core.TInteger}, "42"))
	// def C (refine List)  behave canon/q (fn [[a:C] [String] ['c']])
	c := defType(t, r, "C", "refine List")
	canoned := behaveOn(t, r, "canon", fnOf(t, []*core.Type{c}, []*core.Type{core.TString}, "'c'"))

	// With no canon body, Format and Equal are the wrapped Behavior's.
	if sized.prev == nil {
		t.Fatal("the size slot wrapped nothing: S has no Behavior beneath it")
	}
	if got := sized.DelegatesFormatTo(); got != sized.prev {
		t.Errorf("S formats by %T, want the Behavior it wraps (%T)", got, sized.prev)
	}
	if got := sized.DelegatesEqualTo(); got != sized.prev {
		t.Errorf("S compares by %T, want the Behavior it wraps (%T)", got, sized.prev)
	}

	// A canon body renders the value itself — until it renders a value of
	// its own type, which is then the wrapped Behavior's to render.
	if got := canoned.DelegatesFormatTo(); got != nil {
		t.Errorf("C, with a canon body, formats by %T; want its own body", got)
	}
	canoned.inRender = true
	if got := canoned.DelegatesFormatTo(); got != canoned.prev {
		t.Errorf("C inside its own canon body formats by %T, want the wrapped Behavior", got)
	}
	canoned.inRender = false

	// Wrapping nothing, each is the default's.
	bare := &userBehavior{typeName: "B"}
	if bare.DelegatesFormatTo() != core.DefaultBehavior || bare.DelegatesEqualTo() != core.DefaultBehavior {
		t.Error("a wrapper over nothing does not name the default")
	}
	if !bare.Equal(core.NewInteger(1), core.NewInteger(1)) || bare.Equal(core.NewInteger(1), core.NewInteger(2)) {
		t.Error("a wrapper over nothing does not compare as the default does")
	}
}

// A canon body that fails for another reason than the nesting count is
// shown as the failure, by both forms: that is no refusal. A wrapper over
// nothing renders as the default. (A body refused at the bound is the
// walk's refusal: TestBehaveCanonBodyRefusalIsTheWalks, in
// lang/go/native/behave_depth_test.go.)
func TestBehaveCanonBodyFailureIsText(t *testing.T) {
	r := opsReg(t)

	// Delegating, FormatStrict is the wrapped Behavior's text.
	bare := &userBehavior{typeName: "B"}
	if s, err := bare.FormatStrict(core.NewInteger(5)); err != nil || s != "5" {
		t.Errorf("FormatStrict of a wrapper over nothing = %q, %v; want 5", s, err)
	}

	failing := &userBehavior{registry: r, typeName: "E", canonBody: []core.Value{core.NewInteger(5)}}
	s, err := failing.FormatStrict(core.NewInteger(1))
	if err != nil || !strings.HasPrefix(s, "<E canon-error: ") {
		t.Errorf("FormatStrict of a failing body = %q, %v; want the canon-error text", s, err)
	}
	if got := failing.Format(core.NewInteger(1)); got != s {
		t.Errorf("Format of a failing body = %q, want FormatStrict's %q", got, s)
	}
}

// The fn argument must be a Function value. Dispatch gates non-functions
// away, so the handler is called directly (moved from
// lang/go/native/behave_reify_wave3_test.go).
func TestBehaveHandlerRefusesANonFunction(t *testing.T) {
	r := opsReg(t)
	if _, err := behaveHandler([]core.Value{core.NewAtom("compare"), core.NewInteger(5)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "must be a Function") {
		t.Errorf("behave with non-fn: got %v", err)
	}
}

// depthOrder is an order that reads nothing a value holds.
type depthOrder struct{}

func (depthOrder) Match(core.Value, *core.Type) bool    { return true }
func (depthOrder) Format(core.Value) string             { return "o" }
func (depthOrder) Equal(_, _ core.Value) bool           { return false }
func (depthOrder) Compare(_, _ core.Value) (int, error) { return 7, nil }

// depthWalkOrder is an order that reads what the pair holds, on the walk it
// is handed.
type depthWalkOrder struct{ depthOrder }

func (depthWalkOrder) CompareWalk(*core.ValueWalk, core.Value, core.Value) (int, error) {
	return 9, nil
}

// With no compare body, a wrapped order that reads what the pair holds reads
// it on the walk; one that reads nothing is Compare's; a wrapper over no
// order has none. An installed compare body is the program's order, and runs
// as Compare runs it.
func TestBehaveWrapperCompareWalk(t *testing.T) {
	a, b := core.NewInteger(1), core.NewInteger(2)
	var w core.ValueWalk

	if n, err := (&userBehavior{typeName: "W", prev: depthWalkOrder{}}).CompareWalk(&w, a, b); err != nil || n != 9 {
		t.Errorf("over an order that reads what the pair holds = %d, %v; want its CompareWalk's 9", n, err)
	}
	if n, err := (&userBehavior{typeName: "P", prev: depthOrder{}}).CompareWalk(&w, a, b); err != nil || n != 7 {
		t.Errorf("over an order that reads nothing held = %d, %v; want its Compare's 7", n, err)
	}
	if _, err := (&userBehavior{typeName: "N"}).CompareWalk(&w, a, b); !errors.Is(err, core.ErrNoComparer) {
		t.Errorf("over no order: %v, want ErrNoComparer", err)
	}

	// def C (refine Integer)  behave compare/q (fn [[a:C b:C] [Integer] [0 sub 3]])
	r := opsReg(t)
	ct := defType(t, r, "C", "refine Integer")
	c := behaveOn(t, r, "compare", fnOf(t, []*core.Type{ct, ct}, []*core.Type{core.TInteger}, "0 sub 3"))
	if n, err := c.CompareWalk(&w, a, b); err != nil || n != -1 {
		t.Errorf("with a compare body = %d, %v; want the body's order, -1", n, err)
	}
	if w.Over() {
		t.Error("no order read past the bound, and the walk is not over")
	}
}

// TestMerge519BehaveReturnsSeesOnlyConcreteCheckCalls pins behaveReturns'
// entry screen: it notes a behaviour only inside an ACTIVE check pass and only
// for a concrete behaviour name — no registry, an inactive pass, or a computed
// (carrier) name notes nothing. The positive half is the same `make` call with
// a concrete name in check mode, which notes the maker.
func TestMerge519BehaveReturnsSeesOnlyConcreteCheckCalls(t *testing.T) {
	// def P class {a:Integer}  def mk fn [[x:Any] [P] [make P {a: 42}]]
	r := opsReg(t)
	pType := defType(t, r, "P", "class {a:Integer}")
	fnVal := fnOf(t, []*core.Type{core.TAny}, []*core.Type{pType}, "make P {a: 42}")
	noted := func() bool { return r.Check.BehaveMakers[core.NodeOf(pType)] }

	name := core.NewString("make")

	// No registry, and a registry outside check mode: nothing is noted.
	if out := behaveReturns([]core.Value{name, fnVal}, nil); out != nil {
		t.Errorf("a nil registry returns nothing, got %v", out)
	}
	if out := behaveReturns([]core.Value{name, fnVal}, r); out != nil || noted() {
		t.Errorf("an inactive pass notes nothing (out=%v, noted=%v)", out, noted())
	}

	r.Check.Mode = true
	// A computed behaviour name: the pass cannot see which slot it fills.
	if out := behaveReturns([]core.Value{core.NewCarrier(core.TString), fnVal}, r); out != nil || noted() {
		t.Errorf("a carrier name notes nothing (out=%v, noted=%v)", out, noted())
	}

	// Positive: a concrete `make` in check mode notes P's maker.
	if out := behaveReturns([]core.Value{name, fnVal}, r); out != nil {
		t.Errorf("behave leaves nothing, got %v", out)
	}
	if !noted() {
		t.Error("a concrete make behave in check mode must note P's maker")
	}
}

// TestTypeReturnsFnsGuardShortWindow pins NUR332's guard on the type
// words' ReturnsFns, as lang/go/native's TestNativeReturnsFnsGuardShortWindow
// does for the language layer's: `as` and `behave` stranded with too few
// operands panicked the check pass. The check pass no longer hands a short
// window to a ReturnsFn; each also refuses to index one: as answers the
// dynamic Any, behave nothing.
func TestTypeReturnsFnsGuardShortWindow(t *testing.T) {
	r := opsReg(t)
	for _, c := range []struct {
		name string
		fn   func([]core.Value, *core.Registry) []core.Value
		full int
		want int
	}{
		{"as", asReturns, 2, 1},
		{"behave", behaveReturns, 2, 0},
	} {
		for n := 0; n < c.full; n++ {
			args := make([]core.Value, n)
			for i := range args {
				args[i] = core.NewInteger(1)
			}
			func() {
				defer func() {
					if rec := recover(); rec != nil {
						t.Errorf("%s over %d operand(s) panicked: %v", c.name, n, rec)
					}
				}()
				out := c.fn(args, r)
				if len(out) != c.want || (c.want == 1 && (!core.IsDynamic(&out[0]) || !out[0].Parent().Equal(core.TAny))) {
					t.Errorf("%s over %d operand(s) = %#v, want %d dynamic Any", c.name, n, out, c.want)
				}
			}()
		}
	}
}
