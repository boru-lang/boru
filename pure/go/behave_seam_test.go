package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// --- fake Behaviors used as the `prev` slot on a userBehavior ---

// w8Plain implements only TypeBehavior — it is NOT a Comparer,
// Nodifier, or Unifier. Used to drive the "prev doesn't satisfy the
// capability interface" fall-through branches (ErrNoComparer /
// ErrNoNodifier / ErrNoUnifier).
type w8Plain struct{}

func (w8Plain) Match(v core.Value, t *core.Type) bool { return false }
func (w8Plain) Format(v core.Value) string            { return "w8plain-format" }
func (w8Plain) Equal(a, b core.Value) bool            { return false }

// w8Cap implements TypeBehavior plus every optional capability, so it
// drives the "delegate to prev" branches.
type w8Cap struct{}

func (w8Cap) Match(v core.Value, t *core.Type) bool   { return true }
func (w8Cap) Format(v core.Value) string              { return "w8cap-format" }
func (w8Cap) Equal(a, b core.Value) bool              { return true }
func (w8Cap) Compare(a, b core.Value) (int, error)    { return 7, nil }
func (w8Cap) Nodify(v core.Value) (core.Value, error) { return core.NewString("w8cap-nodify"), nil }
func (w8Cap) Unify(a, b core.Value, _ *core.Registry) (core.Value, *core.UnifyError) {
	return core.NewString("w8cap-unify"), nil
}

// dropBody is a token body that pushes one value then drops it, so the
// engine leaves an empty stack — reaching the "body produced no result"
// guards in each run*Body helper.
func w8DropBody() []core.Value { return []core.Value{core.NewInteger(1), core.NewWord("drop")} }

// --- validate* sig helpers (direct calls) ---

func TestW8ValidateCompareSigNilParamTypes(t *testing.T) {
	sig := core.FnSig{
		Params:  []core.FnParam{{Type: nil}, {Type: nil}},
		Returns: []*core.Type{core.TInteger},
	}
	if _, err := validateCompareSig(sig); err == nil {
		t.Fatal("compare: nil param types must error")
	}
}

func TestW8ValidateCanonSigNilParamType(t *testing.T) {
	sig := core.FnSig{
		Params:  []core.FnParam{{Type: nil}},
		Returns: []*core.Type{core.TString},
	}
	if _, err := validateCanonSig(sig); err == nil {
		t.Fatal("canon: nil param type must error")
	}
}

func TestW8ValidateNodifySigWrongReturns(t *testing.T) {
	sig := core.FnSig{
		Params:  []core.FnParam{{Type: core.TInteger}},
		Returns: []*core.Type{}, // must be exactly one
	}
	if _, err := validateNodifySig(sig); err == nil {
		t.Fatal("nodify: zero returns must error")
	}
}

func TestW8ValidateNodifySigNilParamType(t *testing.T) {
	sig := core.FnSig{
		Params:  []core.FnParam{{Type: nil}},
		Returns: []*core.Type{core.TAny},
	}
	if _, err := validateNodifySig(sig); err == nil {
		t.Fatal("nodify: nil param type must error")
	}
}

func TestW8ValidateUnifySigWrongReturns(t *testing.T) {
	sig := core.FnSig{
		Params:  []core.FnParam{{Type: core.TInteger}, {Type: core.TInteger}},
		Returns: []*core.Type{}, // must be exactly one
	}
	if _, err := validateUnifySig(sig); err == nil {
		t.Fatal("unify: zero returns must error")
	}
}

func TestW8ValidateUnifySigNilParamTypes(t *testing.T) {
	sig := core.FnSig{
		Params:  []core.FnParam{{Type: nil}, {Type: nil}},
		Returns: []*core.Type{core.TAny},
	}
	if _, err := validateUnifySig(sig); err == nil {
		t.Fatal("unify: nil param types must error")
	}
}

// --- extractFnDefInfo error paths ---

func TestW8ExtractFnDefInfoNilParent(t *testing.T) {
	if _, err := extractFnDefInfo(core.Value{}); err == nil {
		t.Fatal("extractFnDefInfo: nil-Parent value must error")
	}
}

func TestW8ExtractFnDefInfoBadPayload(t *testing.T) {
	// A Function-typed value whose payload is a StrPayload, not FnDefInfo.
	v := core.ValueOf(&core.Datum{Parent: core.TFunction, Data: core.NewString("not-a-fndefinfo").Data()})
	if _, err := extractFnDefInfo(v); err == nil {
		t.Fatal("extractFnDefInfo: Function value with wrong payload must error")
	}
}

// --- behaveHandler error paths ---

func TestW8BehaveHandlerFnNoSignatures(t *testing.T) {
	r := opsReg(t)
	fnVal := core.ValueOf(&core.Datum{Parent: core.TFunction, Data: &core.FnDefInfo{}}) // no signatures
	_, herr := behaveHandler([]core.Value{core.NewAtom("compare"), fnVal}, nil, nil, r)
	if herr == nil {
		t.Fatal("behave: fn with no signatures must error")
	}
}

func TestW8BehaveHandlerTargetNil(t *testing.T) {
	r := opsReg(t)
	// Install a temporary behavior whose validate returns (nil, nil) so
	// the handler reaches the "could not infer target type" guard.
	behaviors["w8fake"] = behaviorEntry{
		validate: func(sig core.FnSig) (*core.Type, error) { return nil, nil },
		install:  func(u *userBehavior, body []core.Value) {},
	}
	t.Cleanup(func() { delete(behaviors, "w8fake") })

	fnVal := core.ValueOf(&core.Datum{Parent: core.TFunction, Data: &core.FnDefInfo{
		Signatures: []core.Signature{{
			Params:  []core.FnParam{{Type: core.TInteger}},
			Returns: []*core.Type{core.TInteger},
		}},
	}})
	_, herr := behaveHandler([]core.Value{core.NewAtom("w8fake"), fnVal}, nil, nil, r)
	if herr == nil {
		t.Fatal("behave: nil target type must error")
	}
}

// --- userBehavior.Match / Equal delegation + default ---

func TestW8UserBehaviorMatchEqual(t *testing.T) {
	withPrev := &userBehavior{prev: w8Cap{}}
	if !withPrev.Match(core.NewInteger(1), core.TInteger) {
		t.Error("Match should delegate to prev (true)")
	}
	if !withPrev.Equal(core.NewInteger(1), core.NewInteger(1)) {
		t.Error("Equal should delegate to prev (true)")
	}

	noPrev := &userBehavior{}
	// prev == nil -> DefaultBehavior. Just assert no panic and a stable
	// result for equal integers.
	_ = noPrev.Match(core.NewInteger(1), core.TInteger)
	if !noPrev.Equal(core.NewInteger(1), core.NewInteger(1)) {
		t.Error("default Equal of identical integers should be true")
	}
}

// --- userBehavior.Format ---

func TestW8UserBehaviorFormatDefault(t *testing.T) {
	// canonBody empty, prev nil -> DefaultBehavior.Format.
	u := &userBehavior{}
	if got := u.Format(core.NewInteger(42)); got == "" {
		t.Error("default Format should render something for 42")
	}
}

// --- userBehavior.Compare ---

func TestW8UserBehaviorCompareDelegates(t *testing.T) {
	u := &userBehavior{prev: w8Cap{}} // no compareBody, prev is a Comparer
	n, err := u.Compare(core.NewInteger(1), core.NewInteger(2))
	if err != nil {
		t.Fatalf("Compare delegate: %v", err)
	}
	if n != 7 {
		t.Errorf("Compare should delegate to prev (got %d, want 7)", n)
	}
}

func TestW8UserBehaviorCompareNoComparer(t *testing.T) {
	u := &userBehavior{prev: w8Plain{}} // prev not a Comparer, no body
	_, err := u.Compare(core.NewInteger(1), core.NewInteger(2))
	if err != core.ErrNoComparer {
		t.Errorf("Compare should return ErrNoComparer, got %v", err)
	}
}

// --- userBehavior.runCompareBody error paths ---

func TestW8RunCompareBodyNoRegistry(t *testing.T) {
	u := &userBehavior{typeName: "Foo", compareBody: []core.Value{core.NewInteger(0)}}
	if _, err := u.runCompareBody(core.NewInteger(1), core.NewInteger(2)); err == nil {
		t.Fatal("runCompareBody with nil registry must error")
	}
}

func TestW8RunCompareBodyEmptyResult(t *testing.T) {
	r := dropReg(t)
	u := &userBehavior{registry: r, typeName: "Foo", compareBody: w8DropBody()}
	if _, err := u.runCompareBody(core.NewInteger(1), core.NewInteger(2)); err == nil ||
		!strings.Contains(err.Error(), "produced no result") {
		t.Fatalf("runCompareBody with empty result: err = %v", err)
	}
}

func TestW8RunCompareBodyNonInteger(t *testing.T) {
	r := opsReg(t)
	u := &userBehavior{registry: r, typeName: "Foo", compareBody: []core.Value{core.NewString("x")}}
	if _, err := u.runCompareBody(core.NewInteger(1), core.NewInteger(2)); err == nil {
		t.Fatal("runCompareBody returning a String must error")
	}
}

func TestW8RunCompareBodyIntegerNilData(t *testing.T) {
	r := opsReg(t)
	// An Integer-typed value with nil Data: ConformsTo(Integer) is true
	// but AsInteger fails, reaching the AsInteger-error guard.
	u := &userBehavior{registry: r, typeName: "Foo", compareBody: []core.Value{core.ValueOf(&core.Datum{Parent: core.TInteger})}}
	if _, err := u.runCompareBody(core.NewInteger(1), core.NewInteger(2)); err == nil {
		t.Fatal("runCompareBody with Integer-typed nil-Data result must error")
	}
}

// --- userBehavior.Nodify ---

func TestW8UserBehaviorNodifyDelegates(t *testing.T) {
	u := &userBehavior{prev: w8Cap{}} // no nodifyBody, prev is a Nodifier
	out, err := u.Nodify(core.NewInteger(1))
	if err != nil {
		t.Fatalf("Nodify delegate: %v", err)
	}
	if s, _ := core.AsString(out); s != "w8cap-nodify" {
		t.Errorf("Nodify should delegate to prev, got %v", out)
	}
}

func TestW8UserBehaviorNodifyNoNodifier(t *testing.T) {
	u := &userBehavior{prev: w8Plain{}} // prev not a Nodifier, no body
	if _, err := u.Nodify(core.NewInteger(1)); err != core.ErrNoNodifier {
		t.Errorf("Nodify should return ErrNoNodifier, got %v", err)
	}
}

func TestW8UserBehaviorNodifyReentry(t *testing.T) {
	u := &userBehavior{nodifyBody: []core.Value{core.NewInteger(0)}, inNodify: true}
	out, err := u.Nodify(core.NewInteger(9))
	if err != nil {
		t.Fatalf("Nodify re-entry: %v", err)
	}
	if n, _ := core.AsInteger(out); n != 9 {
		t.Errorf("Nodify re-entry should pass value through, got %v", out)
	}
}

// --- userBehavior.Unify ---

func TestW8UserBehaviorUnifyDelegates(t *testing.T) {
	u := &userBehavior{prev: w8Cap{}} // no unifyBody, prev is a Unifier
	out, uerr := u.Unify(core.NewInteger(1), core.NewInteger(2), nil)
	if uerr != nil {
		t.Fatalf("Unify delegate: %v", uerr)
	}
	if s, _ := core.AsString(out); s != "w8cap-unify" {
		t.Errorf("Unify should delegate to prev, got %v", out)
	}
}

func TestW8UserBehaviorUnifyNoUnifier(t *testing.T) {
	u := &userBehavior{prev: w8Plain{}} // prev not a Unifier, no body
	if _, uerr := u.Unify(core.NewInteger(1), core.NewInteger(2), nil); uerr != core.ErrNoUnifier {
		t.Errorf("Unify should return ErrNoUnifier, got %v", uerr)
	}
}

func TestW8UserBehaviorUnifyReentryDelegates(t *testing.T) {
	u := &userBehavior{unifyBody: []core.Value{core.NewInteger(0)}, prev: w8Cap{}, inUnify: true}
	out, uerr := u.Unify(core.NewInteger(1), core.NewInteger(2), nil)
	if uerr != nil {
		t.Fatalf("Unify re-entry delegate: %v", uerr)
	}
	if s, _ := core.AsString(out); s != "w8cap-unify" {
		t.Errorf("Unify re-entry should delegate to prev Unifier, got %v", out)
	}
}

func TestW8UserBehaviorUnifyReentryNoUnifier(t *testing.T) {
	u := &userBehavior{unifyBody: []core.Value{core.NewInteger(0)}, prev: w8Plain{}, inUnify: true}
	if _, uerr := u.Unify(core.NewInteger(1), core.NewInteger(2), nil); uerr != core.ErrNoUnifier {
		t.Errorf("Unify re-entry without prev Unifier should return ErrNoUnifier, got %v", uerr)
	}
}

// --- userBehavior.runUnifyBody error paths ---

func TestW8RunUnifyBodyNoRegistry(t *testing.T) {
	u := &userBehavior{typeName: "Foo", unifyBody: []core.Value{core.NewInteger(0)}}
	if _, uerr := u.Unify(core.NewInteger(1), core.NewInteger(2), nil); uerr == nil {
		t.Fatal("runUnifyBody with nil registry must error")
	}
}

func TestW8RunUnifyBodyEmptyResult(t *testing.T) {
	r := dropReg(t)
	u := &userBehavior{registry: r, typeName: "Foo", unifyBody: w8DropBody()}
	if _, uerr := u.Unify(core.NewInteger(1), core.NewInteger(2), nil); uerr == nil ||
		!strings.Contains(uerr.Reason, "produced no result") {
		t.Fatalf("runUnifyBody with empty result: err = %v", uerr)
	}
}

// --- userBehavior.runNodifyBody error paths ---

func TestW8RunNodifyBodyNoRegistry(t *testing.T) {
	u := &userBehavior{typeName: "Foo", nodifyBody: []core.Value{core.NewInteger(0)}}
	if _, err := u.Nodify(core.NewInteger(1)); err == nil {
		t.Fatal("runNodifyBody with nil registry must error")
	}
}

func TestW8RunNodifyBodyEmptyResult(t *testing.T) {
	r := dropReg(t)
	u := &userBehavior{registry: r, typeName: "Foo", nodifyBody: w8DropBody()}
	if _, err := u.Nodify(core.NewInteger(1)); err == nil ||
		!strings.Contains(err.Error(), "produced no result") {
		t.Fatalf("runNodifyBody with empty result: err = %v", err)
	}
}

// --- userBehavior.runCanonBody error paths ---

func TestW8RunCanonBodyNoRegistry(t *testing.T) {
	u := &userBehavior{typeName: "Foo", canonBody: []core.Value{core.NewString("x")}}
	if _, err := u.runCanonBody(core.NewInteger(1)); err == nil {
		t.Fatal("runCanonBody with nil registry must error")
	}
}

func TestW8RunCanonBodyEmptyResult(t *testing.T) {
	r := dropReg(t)
	u := &userBehavior{registry: r, typeName: "Foo", canonBody: w8DropBody()}
	if _, err := u.runCanonBody(core.NewInteger(1)); err == nil ||
		!strings.Contains(err.Error(), "produced no result") {
		t.Fatalf("runCanonBody with empty result: err = %v", err)
	}
}

func TestW8RunCanonBodyNonString(t *testing.T) {
	r := opsReg(t)
	u := &userBehavior{registry: r, typeName: "Foo", canonBody: []core.Value{core.NewInteger(5)}}
	if _, err := u.runCanonBody(core.NewInteger(1)); err == nil {
		t.Fatal("runCanonBody returning an Integer must error")
	}
}

func TestW8RunCanonBodyStringNilData(t *testing.T) {
	r := opsReg(t)
	// A String-typed value with nil Data: ConformsTo(String) is true but
	// AsString fails, reaching the AsString-error guard.
	u := &userBehavior{registry: r, typeName: "Foo", canonBody: []core.Value{core.ValueOf(&core.Datum{Parent: core.TString})}}
	if _, err := u.runCanonBody(core.NewInteger(1)); err == nil {
		t.Fatal("runCanonBody with String-typed nil-Data result must error")
	}
}
