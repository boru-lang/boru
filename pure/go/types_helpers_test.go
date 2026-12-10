package pure

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// Helpers for the type words' tests (types.go, object_record.go,
// surface.go, behave.go), which moved here from lang/go/native with the
// code they test. Their registry is opsReg: every set of this package and
// nothing else, so a program is written without the base language's def
// and fn — a type is named with defType, a function value built with fnOf.

// dropWord is the base language's `drop`, which this package does not
// hold: it takes one value off the stack and answers nothing. A behaviour
// body `1 drop` runs and leaves an empty stack, the arm each run*Body
// helper refuses with "body produced no result".
var dropWord = core.NativeFunc{
	Name: "drop",
	Signatures: []core.Signature{{
		Args: []*core.Type{core.TAny},
		Impl: core.Go(func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
			return nil, nil
		}),
		Returns:    []*core.Type{},
		BarrierPos: 0,
	}},
}

// dropReg is opsReg with dropWord.
func dropReg(t *testing.T) *core.Registry {
	t.Helper()
	r := opsReg(t)
	r.RegisterNativeFunc(dropWord)
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	return r
}

// defType names the type src evaluates to as name, as `def name src` does
// with a capitalised name (core.InstallType), and returns the named type.
func defType(t *testing.T, r *core.Registry, name, src string) *core.Type {
	t.Helper()
	if err := core.InstallType(r, name, valueOf(t, r, src)); err != nil {
		t.Fatalf("def %s %s: %v", name, src, err)
	}
	typ := r.LookupTypeName(name)
	if typ == nil {
		t.Fatalf("def %s %s named no type", name, src)
	}
	return typ
}

// fnOf is a function value of one signature — params in, returns out,
// body (boru source) run — as `fn [[params] [returns] [body]]` builds one:
// what behave reads (the first signature's shape and its body).
func fnOf(t *testing.T, params, returns []*core.Type, body string) core.Value {
	t.Helper()
	ps := make([]core.FnParam, len(params))
	for i, p := range params {
		ps[i] = core.FnParam{Type: p}
	}
	return fnParams(t, ps, returns, body)
}

// fnParams is fnOf with the parameters spelled out, so a body can name
// them: `fn [[n:Integer] [Boolean] [n gt 0]]` is
// fnParams(t, []core.FnParam{{Name: "n", Type: core.TInteger}}, …).
func fnParams(t *testing.T, params []core.FnParam, returns []*core.Type, body string) core.Value {
	t.Helper()
	program, err := parser.Parse(body)
	if err != nil {
		t.Fatalf("parse %q: %v", body, err)
	}
	return core.NewFunction(core.FnDefInfo{Signatures: []core.Signature{{
		Params:     params,
		Returns:    returns,
		Impl:       &core.BoruImpl{Body: program},
		BarrierPos: -1,
	}}})
}

// behaveOn installs fn as the slot's body on the type its signature
// names, as `behave slot/q fn` does, and returns the type's wrapper.
func behaveOn(t *testing.T, r *core.Registry, slot string, fn core.Value) *userBehavior {
	t.Helper()
	if _, err := behaveHandler([]core.Value{core.NewAtom(slot), fn}, nil, nil, r); err != nil {
		t.Fatalf("behave %s: %v", slot, err)
	}
	info, _ := extractFnDefInfo(fn)
	sig, _ := info.FirstOwnSig()
	target, err := behaviors[slot].validate(*sig)
	if err != nil {
		t.Fatal(err)
	}
	ub, ok := target.Behavior().(*userBehavior)
	if !ok {
		t.Fatalf("behave %s installed no wrapper on %s", slot, target.Leaf())
	}
	return ub
}
