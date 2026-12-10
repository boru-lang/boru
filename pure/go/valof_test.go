package pure

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// valof and apply, rebind, and the words that wrap a function: usurp,
// stack-args, forward-args and force-arity (valof.go). A function these
// sets can name is one of their words (`not`, `sub`); a function a program
// defines needs the language's `def` and `fn`, and its rows are in
// lang/spec/valof.tsv, apply.tsv and usurp.tsv, where the ones that need
// only these sets run here too (spec_test.go).

// valofReg is opsReg with two more names bound: f, the function `not`,
// and v5, the integer 5.
func valofReg(t *testing.T) (*core.Registry, core.Value) {
	t.Helper()
	r := opsReg(t)
	fn, ok := core.ResolveRef(r, "not")
	if !ok || !core.IsFunctionRef(fn) {
		t.Fatalf("not: %v, %v; want a function", fn, ok)
	}
	r.Defs.Push("f", fn)
	r.Defs.Push("v5", core.NewInteger(5))
	return r, fn
}

// anonymous is an anonymous function with one signature, which takes
// arity arguments: what the language's lambda makes.
func anonymous(arity int) core.Value {
	args := make([]*core.Type, arity)
	for i := range args {
		args[i] = core.TAny
	}
	answer := func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
		return []core.Value{core.NewInteger(42)}, nil
	}
	return core.NewFunction(core.FnDefInfo{
		Anonymous: true,
		Signatures: []core.Signature{{
			Args: args, Impl: core.Go(answer), Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
		}},
	})
}

// refusal is err as a BoruError with code, or the test fails.
func refusal(t *testing.T, err error, code string) *core.BoruError {
	t.Helper()
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != code {
		t.Fatalf("got %v, want a %s", err, code)
	}
	return be
}

func TestValof(t *testing.T) {
	r, fn := valofReg(t)
	out, err := valofHandler([]core.Value{core.NewAtom("f")}, nil, nil, r)
	if err != nil || len(out) != 1 || !core.IsFunctionRef(out[0]) {
		t.Fatalf("valof f = %v, %v; want the function", out, err)
	}
	if out[0].String() != fn.String() {
		t.Errorf("valof f = %v, want %v", out[0], fn)
	}
	// valof is total over the kinds of binding: a value is itself.
	out, err = valofHandler([]core.Value{core.NewAtom("v5")}, nil, nil, r)
	if err != nil || len(out) != 1 || opsInt(t, out[0]) != 5 {
		t.Errorf("valof v5 = %v, %v; want 5", out, err)
	}
	if _, err := valofHandler(nil, nil, nil, r); err == nil || !strings.Contains(err.Error(), "missing name") {
		t.Errorf("valof with no name: %v", err)
	}
	if _, err := valofHandler([]core.Value{core.NewInteger(1)}, nil, nil, r); err == nil || !strings.Contains(err.Error(), "expected an atom") {
		t.Errorf("valof 1: %v", err)
	}
	if _, err := valofHandler([]core.Value{core.NewAtom("nope")}, nil, nil, nil); err == nil || !strings.Contains(err.Error(), "not bound") {
		t.Errorf("valof nope with no registry: %v", err)
	}
	// An unbound name is refused as a bare word is, with its near miss.
	_, err = valofHandler([]core.Value{core.NewAtom("nox")}, nil, nil, r)
	if be := refusal(t, err, "undefined_word"); len(be.Suggestions) != 1 || !strings.Contains(be.Suggestions[0].Message, "not") {
		t.Errorf("valof nox: suggestions %+v, want not", be.Suggestions)
	}
	_, err = valofHandler([]core.Value{core.NewAtom("qqqqqqqq")}, nil, nil, r)
	if be := refusal(t, err, "undefined_word"); len(be.Suggestions) != 0 {
		t.Errorf("valof qqqqqqqq: suggestions %+v, want none", be.Suggestions)
	}
}

func TestApply(t *testing.T) {
	r, fn := valofReg(t)
	// A function that takes arguments comes back unmarked, for the re-step
	// to bind them from the stack.
	quoted := fn
	core.SetQuoted(&quoted, true)
	out, err := applyHandler([]core.Value{quoted}, nil, nil, r)
	if err != nil || len(out) != 1 || !core.IsFunctionRef(out[0]) {
		t.Fatalf("apply of not = %v, %v; want the function", out, err)
	}
	if core.IsQuoted(&out[0]) || core.IsApplied(&out[0]) {
		t.Errorf("apply of not: quoted %v, applied %v; want neither", core.IsQuoted(&out[0]), core.IsApplied(&out[0]))
	}
	// An anonymous function whose only signature takes nothing is marked:
	// apply states the call, and the re-step makes it (ADR-016).
	out, err = applyHandler([]core.Value{anonymous(0)}, nil, nil, r)
	if err != nil || len(out) != 1 || !core.IsApplied(&out[0]) {
		t.Errorf("apply of a 0-arg lambda = %v, %v; want it marked", out, err)
	}
	if out, _ := applyHandler([]core.Value{anonymous(1)}, nil, nil, r); len(out) != 1 || core.IsApplied(&out[0]) {
		t.Errorf("apply of a 1-arg lambda = %v; want it unmarked", out)
	}
	if _, err := applyHandler([]core.Value{core.NewInteger(5)}, nil, nil, nil); err == nil || !strings.Contains(err.Error(), "expected Function") {
		t.Errorf("apply 5: %v", err)
	}
	// A Function-typed value whose payload is not a function.
	bogus := core.NewInteger(5)
	bogus.SetParent(core.TFunction)
	if _, err := applyHandler([]core.Value{bogus}, nil, nil, nil); err == nil || !strings.Contains(err.Error(), "no FnDefInfo") {
		t.Errorf("apply of a Function with an Integer's payload: %v", err)
	}
	// Through the engine: the function applies to the stack below it.
	if got := evalOn(t, r, `true not/v apply`); got != "false" {
		t.Errorf("true not/v apply = %s, want false", got)
	}
	if got := evalOn(t, r, `true (valof not) apply`); got != "false" {
		t.Errorf("true (valof not) apply = %s, want false", got)
	}
}

// The check pass's model of apply hands back the function as the handler
// does, unquoted and marked the same way, for the re-step to dispatch.
func TestApplyReturns(t *testing.T) {
	r := mirrorReg(t)
	lambda := anonymous(0)
	core.SetQuoted(&lambda, true)
	out := applyReturns([]core.Value{lambda}, r)
	if len(out) != 1 || core.IsQuoted(&out[0]) || !core.IsApplied(&out[0]) {
		t.Errorf("the model of apply over a 0-arg lambda = %v; want it unquoted and marked", out)
	}
	if out := applyReturns([]core.Value{anonymous(2)}, r); len(out) != 1 || core.IsApplied(&out[0]) {
		t.Errorf("the model of apply over a 2-arg lambda = %v; want it unmarked", out)
	}
}

// A lens: apply reads through a Reach with a receiver from the stack;
// rebind binds the receiver and reads nothing. An Error value is the
// receiver these sets can read a field of.
func TestApplyReachAndRebind(t *testing.T) {
	r := opsReg(t)
	lens := valueOf(t, r, `$.message`)
	boom := core.NewError(fmt.Errorf("boom"))
	out, err := applyReachHandler([]core.Value{lens, boom}, nil, nil, r)
	if err != nil || len(out) != 1 || core.ValToString(out[0]) != "boom" {
		t.Errorf("apply $.message to an error = %v, %v; want boom", out, err)
	}
	// The read is the receiver's: an Integer has no field.
	if _, err := applyReachHandler([]core.Value{lens, core.NewInteger(1)}, nil, nil, r); err == nil {
		t.Error("apply $.message to 1: want a refusal")
	}
	if _, err := applyReachHandler([]core.Value{core.NewInteger(1), boom}, nil, nil, r); err == nil || !strings.Contains(err.Error(), "apply:") {
		t.Errorf("apply of a lens that is not a Reach: %v", err)
	}
	out, err = rebindHandler([]core.Value{lens, boom}, nil, nil, r)
	if err != nil || len(out) != 1 || !core.ValueType(out[0]).Equal(core.TReach) {
		t.Fatalf("rebind $.message e = %v, %v; want a Reach", out, err)
	}
	info, err := core.AsReach(&out[0])
	if err != nil || len(info.Receiver) != 1 || info.Eval {
		t.Errorf("rebind $.message e: %+v, %v; want the receiver bound and nothing read", info, err)
	}
	if _, err := rebindHandler([]core.Value{core.NewInteger(1), boom}, nil, nil, r); err == nil || !strings.Contains(err.Error(), "rebind:") {
		t.Errorf("rebind of a lens that is not a Reach: %v", err)
	}
	// Through the engine.
	r.Defs.Push("e", boom)
	if got := evalOn(t, r, `e $.message apply`); got != "'boom'" {
		t.Errorf("e $.message apply = %s, want 'boom'", got)
	}
}

// The wrappers' value forms: each wraps a function and refuses anything
// else.
func TestWrappers(t *testing.T) {
	r, fn := valofReg(t)
	for _, w := range []struct {
		name string
		run  func(v core.Value, reg *core.Registry) ([]core.Value, error)
	}{
		{"usurp", func(v core.Value, reg *core.Registry) ([]core.Value, error) {
			return usurpHandler([]core.Value{v}, nil, nil, reg)
		}},
		{"stack-args", func(v core.Value, reg *core.Registry) ([]core.Value, error) {
			return stackArgsHandler([]core.Value{v}, nil, nil, reg)
		}},
		{"forward-args", func(v core.Value, reg *core.Registry) ([]core.Value, error) {
			return forwardArgsHandler([]core.Value{v}, nil, nil, reg)
		}},
		{"force-arity", func(v core.Value, reg *core.Registry) ([]core.Value, error) {
			return forceArityHandler([]core.Value{core.NewInteger(1), v}, nil, nil, reg)
		}},
	} {
		if out, err := w.run(fn, r); err != nil || len(out) != 1 || !core.IsFunctionRef(out[0]) {
			t.Errorf("%s of not = %v, %v; want a function", w.name, out, err)
		}
		_, err := w.run(core.NewInteger(5), r)
		if be := refusal(t, err, "illegal_ref"); !strings.Contains(be.Detail, w.name) {
			t.Errorf("%s 5: %q, want the word named", w.name, be.Detail)
		}
		// With no registry the refusal is a plain error.
		var be *core.BoruError
		if _, err := w.run(core.NewInteger(5), nil); err == nil || errors.As(err, &be) || !strings.Contains(err.Error(), w.name) {
			t.Errorf("%s 5 with no registry: %v, want a plain error", w.name, err)
		}
	}
	// force-arity refuses a negative arity.
	if _, err := forceArityHandler([]core.Value{core.NewInteger(-1), fn}, nil, nil, r); err == nil || !strings.Contains(err.Error(), "non-negative arity") {
		t.Errorf("force-arity -1 not: %v", err)
	}
}

// The wrappers' by-name forms resolve the name to its function and wrap
// it; a name not bound, or bound to a value that is not a function, is
// refused.
func TestWrappersByName(t *testing.T) {
	r, _ := valofReg(t)
	for _, w := range []struct {
		name string
		run  func(args []core.Value, reg *core.Registry) ([]core.Value, error)
		// pre is the arguments before the name.
		pre []core.Value
	}{
		{"usurp", func(args []core.Value, reg *core.Registry) ([]core.Value, error) {
			return usurpAtomHandler(args, nil, nil, reg)
		}, nil},
		{"stack-args", func(args []core.Value, reg *core.Registry) ([]core.Value, error) {
			return stackArgsAtomHandler(args, nil, nil, reg)
		}, nil},
		{"forward-args", func(args []core.Value, reg *core.Registry) ([]core.Value, error) {
			return forwardArgsAtomHandler(args, nil, nil, reg)
		}, nil},
		{"force-arity", func(args []core.Value, reg *core.Registry) ([]core.Value, error) {
			return forceArityAtomHandler(args, nil, nil, reg)
		}, []core.Value{core.NewInteger(1)}},
	} {
		with := func(name core.Value) []core.Value { return append(append([]core.Value{}, w.pre...), name) }
		if out, err := w.run(with(core.NewAtom("f")), r); err != nil || len(out) != 1 || !core.IsFunctionRef(out[0]) {
			t.Errorf("%s f = %v, %v; want a function", w.name, out, err)
		}
		if _, err := w.run(with(core.NewInteger(1)), r); err == nil || !strings.Contains(err.Error(), "expected an atom name") {
			t.Errorf("%s 1: %v", w.name, err)
		}
		if _, err := w.run(with(core.NewAtom("nope")), nil); err == nil || !strings.Contains(err.Error(), "is not bound") {
			t.Errorf("%s nope with no registry: %v", w.name, err)
		}
		_, err := w.run(with(core.NewAtom("nox")), r)
		if be := refusal(t, err, "undefined_word"); len(be.Suggestions) != 1 {
			t.Errorf("%s nox: suggestions %+v, want not", w.name, be.Suggestions)
		}
		_, err = w.run(with(core.NewAtom("v5")), r)
		if be := refusal(t, err, "illegal_ref"); !strings.Contains(be.Detail, "requires a function word") {
			t.Errorf("%s v5: %q", w.name, be.Detail)
		}
	}
	// The forms that take only the name refuse a call with none.
	for name, run := range map[string]func() ([]core.Value, error){
		"usurp":        func() ([]core.Value, error) { return usurpAtomHandler(nil, nil, nil, r) },
		"stack-args":   func() ([]core.Value, error) { return stackArgsAtomHandler(nil, nil, nil, r) },
		"forward-args": func() ([]core.Value, error) { return forwardArgsAtomHandler(nil, nil, nil, r) },
	} {
		if _, err := run(); err == nil || !strings.Contains(err.Error(), "missing name") {
			t.Errorf("%s with no name: %v", name, err)
		}
	}
	// Through the engine.
	for src, want := range map[string]string{
		`usurp sub 10 3`:            "7",
		`forward-args sub 10 3`:     "-7",
		`10 3 stack-args sub`:       "7",
		`force-arity 2 add 1 2`:     "3",
		`force-arity 2 (add/v) 1 2`: "3",
	} {
		if got := evalOn(t, r, src); got != want {
			t.Errorf("%s = %s, want %s", src, got, want)
		}
	}
}

// Under analysis a wrapper over a value that may be a function at run time
// — one read from a field whose type is not known, or a Function carrier —
// answers a Function carrier; over one that cannot be, the strict handler
// refuses.
func TestCheckModeGradualFn(t *testing.T) {
	plain := opsReg(t)
	if _, ok := checkModeGradualFn(plain, core.NewDynamicCarrier(core.TAny)); ok {
		t.Error("outside the check pass: want no carrier")
	}
	if _, ok := checkModeGradualFn(nil, core.NewDynamicCarrier(core.TAny)); ok {
		t.Error("with no registry: want no carrier")
	}
	r := mirrorReg(t)
	for name, v := range map[string]core.Value{
		"a dynamic Any":      core.NewDynamicCarrier(core.TAny),
		"a Function carrier": core.NewCarrier(core.TFunction),
	} {
		if out, ok := checkModeGradualFn(r, v); !ok || len(out) != 1 || !out[0].Parent().ConformsTo(core.TFunction) {
			t.Errorf("%s: %v, %v; want a Function carrier", name, out, ok)
		}
	}
	noParent := core.NewDynamicCarrier(core.TAny)
	noParent.SetParent(nil)
	for name, v := range map[string]core.Value{
		"an Integer carrier": core.NewCarrier(core.TInteger),
		"a concrete value":   core.NewInteger(5),
		"a value of no type": noParent,
	} {
		if _, ok := checkModeGradualFn(r, v); ok {
			t.Errorf("%s: want no carrier", name)
		}
	}
	// Each wrapper answers the carrier where its strict form refuses.
	dyn := core.NewDynamicCarrier(core.TAny)
	for name, run := range map[string]func() ([]core.Value, error){
		"usurp":        func() ([]core.Value, error) { return usurpHandler([]core.Value{dyn}, nil, nil, r) },
		"stack-args":   func() ([]core.Value, error) { return stackArgsHandler([]core.Value{dyn}, nil, nil, r) },
		"forward-args": func() ([]core.Value, error) { return forwardArgsHandler([]core.Value{dyn}, nil, nil, r) },
		"force-arity": func() ([]core.Value, error) {
			return forceArityHandler([]core.Value{core.NewInteger(1), dyn}, nil, nil, r)
		},
	} {
		if out, err := run(); err != nil || len(out) != 1 || !out[0].Parent().ConformsTo(core.TFunction) {
			t.Errorf("%s over a dynamic Any: %v, %v; want a Function carrier", name, out, err)
		}
	}
}
