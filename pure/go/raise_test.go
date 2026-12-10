package pure

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// raise, and the Error value's fields (raise.go). The words' programs —
// raise caught by `do … error […]`, a field read off the caught value —
// need the language's `do` and `def`, and are rows of lang/spec/error.tsv
// and edge-errors-1.tsv; the rows that need only these sets run here too
// (spec_test.go).

// raisedBy is a reader of what a raise handler answers: the BoruError, or
// the test fails.
func raisedBy(t *testing.T) func(out []core.Value, err error) *core.BoruError {
	return func(out []core.Value, err error) *core.BoruError {
		t.Helper()
		var be *core.BoruError
		if len(out) != 0 || !errors.As(err, &be) {
			t.Fatalf("raise answered %v, %v; want a BoruError and no value", out, err)
		}
		return be
	}
}

func TestRaiseMessage(t *testing.T) {
	r := opsReg(t)
	raised := raisedBy(t)
	be := raised(raiseMessageHandler([]core.Value{core.NewString("boom")}, nil, nil, r))
	if be.Code != "user_error" || be.Detail != "boom" {
		t.Errorf("raise \"boom\": %s %q, want user_error boom", be.Code, be.Detail)
	}
	// A String carrier with no value is not a message.
	be = raised(raiseMessageHandler([]core.Value{core.NewTypeLiteral(core.TString)}, nil, nil, r))
	if be.Code != "raise_error" || !strings.Contains(be.Detail, "must be a concrete string") {
		t.Errorf("raise of the String type literal: %s %q, want raise_error", be.Code, be.Detail)
	}
}

func TestRaiseCodeMessage(t *testing.T) {
	r := opsReg(t)
	raised := raisedBy(t)
	be := raised(raiseCodeMessageHandler([]core.Value{core.NewAtom("bad_input"), core.NewString("m")}, nil, nil, r))
	if be.Code != "bad_input" || be.Detail != "m" {
		t.Errorf("raise bad_input \"m\": %s %q", be.Code, be.Detail)
	}
	for _, tc := range []struct {
		name string
		args []core.Value
		want string
	}{
		{"an Atom type literal as the code", []core.Value{core.NewTypeLiteral(core.TAtom), core.NewString("m")}, "code must be an atom"},
		{"a String type literal as the message", []core.Value{core.NewAtom("c"), core.NewTypeLiteral(core.TString)}, "message must be a concrete string"},
	} {
		be := raised(raiseCodeMessageHandler(tc.args, nil, nil, r))
		if be.Code != "raise_error" || !strings.Contains(be.Detail, tc.want) {
			t.Errorf("raise with %s: %s %q, want raise_error %q", tc.name, be.Code, be.Detail, tc.want)
		}
	}
}

func TestRaiseSpec(t *testing.T) {
	r := opsReg(t)
	raised := raisedBy(t)
	// The code as an atom or a string; the keys besides code and message
	// ride along on the error.
	be := raised(raiseSpecHandler([]core.Value{mapOf(
		"code", core.NewAtom("nope"), "message", core.NewString("m"), "got", core.NewInteger(42),
	)}, nil, nil, r))
	if be.Code != "nope" || be.Detail != "m" || be.Data == nil {
		t.Fatalf("raise {code: nope/q message: \"m\" got: 42}: %s %q, data %v", be.Code, be.Detail, be.Data)
	}
	if got, ok := be.Data.Get("got"); !ok || opsInt(t, got) != 42 || be.Data.Len() != 1 {
		t.Errorf("the spec's other keys: %v, want {got: 42}", be.Data)
	}
	be = raised(raiseSpecHandler([]core.Value{mapOf(
		"code", core.NewString("strcode"), "message", core.NewString("m"),
	)}, nil, nil, r))
	if be.Code != "strcode" || be.Data != nil {
		t.Errorf("raise {code: \"strcode\" message: \"m\"}: %s, data %v; want strcode and no data", be.Code, be.Data)
	}
	for _, tc := range []struct {
		name string
		spec core.Value
		want string
	}{
		{"the Map type literal", core.NewTypeLiteral(core.TMap), "spec must be a concrete map"},
		{"a map with no message", mapOf("code", core.NewAtom("c")), "needs both 'code' and 'message'"},
		{"a map with no code", mapOf("message", core.NewString("m")), "needs both 'code' and 'message'"},
		{"an Integer code", mapOf("code", core.NewInteger(42), "message", core.NewString("m")), "code must be an atom or string"},
		{"an Integer message", mapOf("code", core.NewAtom("c"), "message", core.NewInteger(1)), "message must be a string"},
	} {
		be := raised(raiseSpecHandler([]core.Value{tc.spec}, nil, nil, r))
		if be.Code != "raise_error" || !strings.Contains(be.Detail, tc.want) {
			t.Errorf("raise of %s: %s %q, want raise_error %q", tc.name, be.Code, be.Detail, tc.want)
		}
	}
}

// The words through the engine: the three forms, and the refusal of an
// operand none of them takes.
func TestRaisePrograms(t *testing.T) {
	r := opsReg(t)
	for src, want := range map[string]string{
		`raise "boom"`:                          "[boru/user_error]",
		`raise bad_input "expected a list"`:     "[boru/bad_input]",
		`raise {code: nope/q, message: "m"}`:    "[boru/nope]",
		`raise {code: "strcode", message: "m"}`: "[boru/strcode]",
		`raise {message: "no code"}`:            "[boru/raise_error]",
		`raise 42`:                              "[boru/signature_error]",
	} {
		if got := evalOn(t, r, src); !strings.HasPrefix(got, "ERROR: ") || !strings.Contains(got, want) {
			t.Errorf("%s = %s, want %s", src, got, want)
		}
	}
}

// The check pass's model: a raise reached on the top-level straight line
// always errors, and is reported; one in a nested body is not.
func TestRaiseReturns(t *testing.T) {
	r := mirrorReg(t)
	dyn := func(typ *core.Type) core.Value { return core.NewDynamicCarrier(typ) }
	for _, tc := range []struct {
		name string
		args []core.Value
		want string
	}{
		{"a message", []core.Value{core.NewString("boom")}, "raise: unconditionally raises [boru/user_error]: boom"},
		{"a code and a message", []core.Value{core.NewAtom("bad"), core.NewString("m")}, "raise: unconditionally raises [boru/bad]: m"},
		{"a code not known and a message", []core.Value{dyn(core.TAtom), core.NewString("m")}, "raise: unconditionally raises [boru/user_error]: m"},
		{"a message not known", []core.Value{dyn(core.TString)}, "raise: this raise is unconditionally reached — the program always errors"},
		{"a spec", []core.Value{mapOf("code", core.NewAtom("c"), "message", core.NewString("m"))}, "raise: this raise is unconditionally reached — the program always errors"},
	} {
		r.Check.Diagnostics = nil
		if out := raiseReturns(tc.args, r); len(out) != 0 {
			t.Errorf("%s: the model answers %v, want no value", tc.name, out)
		}
		if d := r.Check.Diagnostics; len(d) != 1 || d[0].Code != "unconditional_raise" || d[0].Detail != tc.want || !d[0].RuntimeMirror {
			t.Errorf("%s: diagnostics %+v, want one unconditional_raise mirror %q", tc.name, d, tc.want)
		}
	}
	// With no operand the model reports nothing.
	r.Check.Diagnostics = nil
	if out := raiseReturns(nil, r); len(out) != 0 || len(r.Check.Diagnostics) != 0 {
		t.Errorf("raise with no operand: %v, %+v; want no value and no diagnostic", out, r.Check.Diagnostics)
	}
	// In a nested body (an if's branch, a guard) a raise is not reached on
	// every path.
	r.Check.NestedBodyDepth++
	if out := raiseReturns([]core.Value{core.NewString("zero")}, r); len(out) != 0 || len(r.Check.Diagnostics) != 0 {
		t.Errorf("raise in a nested body: %v, %+v; want no diagnostic", out, r.Check.Diagnostics)
	}
	r.Check.NestedBodyDepth--
	// Outside the check pass the model reports nothing.
	plain := opsReg(t)
	if out := raiseReturns([]core.Value{core.NewString("boom")}, plain); len(out) != 0 || len(plain.Check.Diagnostics) != 0 {
		t.Errorf("raise outside the check pass: %v, %+v", out, plain.Check.Diagnostics)
	}
}

// get and dot read an Error value's code, its message and the keys its
// raise spec carried; a key it does not carry reads as none.
func TestErrorFields(t *testing.T) {
	r := opsReg(t)
	isNone := func(v core.Value) bool { return core.ValueType(v).Equal(core.TNone) }
	read := func(t *testing.T, key string, ev core.Value) core.Value {
		t.Helper()
		out, err := getErrorFieldHandler([]core.Value{core.NewString(key), ev}, nil, nil, r)
		if err != nil || len(out) != 1 {
			t.Fatalf("get %s = %v, %v", key, out, err)
		}
		return out[0]
	}
	// An error with no code reads its code as none.
	bare := core.NewError(fmt.Errorf("boom"))
	if v := read(t, "code", bare); !isNone(v) {
		t.Errorf("the code of an error with none: %v, want none", v)
	}
	if v := read(t, "message", bare); core.ValToString(v) != "boom" {
		t.Errorf("the message: %v, want boom", v)
	}
	if v := read(t, "got", bare); !isNone(v) {
		t.Errorf("a key an error with no payload does not carry: %v, want none", v)
	}
	// A raised spec: its code as an atom, its payload by key.
	_, raisedErr := raiseSpecHandler([]core.Value{mapOf(
		"code", core.NewAtom("bad_input"), "message", core.NewString("m"), "got", core.NewInteger(42),
	)}, nil, nil, r)
	coded := core.NewError(raisedErr)
	if v := read(t, "code", coded); core.ValToString(v) != "bad_input" || !core.ValueType(v).Equal(core.TAtom) {
		t.Errorf("the code of a coded error: %v, want the atom bad_input", v)
	}
	if v := read(t, "got", coded); opsInt(t, v) != 42 {
		t.Errorf("the payload key got: %v, want 42", v)
	}
	if v := read(t, "nothere", coded); !isNone(v) {
		t.Errorf("a key the payload does not carry: %v, want none", v)
	}
	// The receiver must be an Error value.
	if _, err := getErrorFieldHandler([]core.Value{core.NewString("code"), core.NewInteger(1)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "not an error value") {
		t.Errorf("get code of 1: %v, want get_error", err)
	}
}

// The check pass's model of a field read: the two keys every Error value
// has narrow to their types; a payload key, or a key not known, stays
// dynamic.
func TestErrorFieldReturns(t *testing.T) {
	r := mirrorReg(t)
	isDynamic := func(out []core.Value, typ *core.Type) bool {
		return len(out) == 1 && core.IsDynamic(&out[0]) && out[0].Parent().Equal(typ)
	}
	if out := errorFieldReturns([]core.Value{core.NewAtom("code")}, nil); !isDynamic(out, core.TAny) {
		t.Errorf("with no registry: %v, want dynamic Any", out)
	}
	if out := errorFieldReturns(nil, r); !isDynamic(out, core.TAny) {
		t.Errorf("with no key: %v, want dynamic Any", out)
	}
	if out := errorFieldReturns([]core.Value{core.NewTypeLiteral(core.TAtom)}, r); !isDynamic(out, core.TAny) {
		t.Errorf("with a key not known: %v, want dynamic Any", out)
	}
	if out := errorFieldReturns([]core.Value{core.NewAtom("payload")}, r); !isDynamic(out, core.TAny) {
		t.Errorf("a payload key: %v, want dynamic Any", out)
	}
	if out := errorFieldReturns([]core.Value{core.NewString("message")}, r); !isDynamic(out, core.TString) {
		t.Errorf("message: %v, want dynamic String", out)
	}
	out := errorFieldReturns([]core.Value{core.NewAtom("code")}, r)
	if len(out) != 1 || !core.IsDynamic(&out[0]) {
		t.Fatalf("code: %v, want a dynamic carrier", out)
	}
	alts, err := core.AsDisjunct(out[0])
	if err != nil {
		t.Fatalf("code: %v, want a union: %v", out[0], err)
	}
	types := map[string]bool{}
	for _, alt := range alts.Alternatives {
		types[core.ValueType(alt).String()] = true
	}
	if len(alts.Alternatives) != 2 || !types["Atom"] || !types["None"] {
		t.Errorf("code: %v, want Atom or None", out[0])
	}
}
