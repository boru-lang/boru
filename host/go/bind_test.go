package host_test

import (
	"context"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

func TestBind(t *testing.T) {
	e := engine(t, host.Options{})
	must(t, e.Bind("input", core.NewString("it's \"quoted\"; drop")))
	must(t, e.Bind("count", core.NewInteger(41)))
	// A bound value is data: nothing in it is read as source.
	if got, want := eval(t, e, `input`), `'it\'s "quoted"; drop'`; got != want {
		t.Errorf("input = %s, want %s", got, want)
	}
	if got := eval(t, e, `count add 1`); got != "42" {
		t.Errorf("count add 1 = %s", got)
	}
}

// Binding a name again replaces its value: an engine that binds each
// request's data under one name holds the last only.
func TestBindReplaces(t *testing.T) {
	e := engine(t, host.Options{})
	for i := range 5 {
		must(t, e.Bind("request", core.NewInteger(int64(i))))
	}
	if got := eval(t, e, `request`); got != "4" {
		t.Errorf("request = %s, want 4", got)
	}
	if depth := e.Registry().Defs.Depth("request"); depth != 1 {
		t.Errorf("request is bound %d deep, want 1", depth)
	}
	// And replaces what a program defined under the name.
	eval(t, e, `def request "the program's"`)
	must(t, e.Bind("request", core.NewInteger(9)))
	if got := eval(t, e, `request`); got != "9" {
		t.Errorf("request after a definition and a bind = %s, want 9", got)
	}
	if depth := e.Registry().Defs.Depth("request"); depth != 1 {
		t.Errorf("request is bound %d deep, want 1", depth)
	}
}

func TestBindRefused(t *testing.T) {
	e := engine(t, host.Options{})
	must(t, e.Command("taken", host.Args(), func(*host.Call) error { return nil }))
	for _, tc := range []struct {
		what, name string
		value      core.Value
		code, text string
	}{
		{"no name", "", core.NewInteger(1), "invalid_word_name", "cannot be empty"},
		{"a type's name", "Input", core.NewInteger(1), "invalid_word_name", `word "Input" must begin with`},
		{"a word of the language", "add", core.NewInteger(1), "reserved_word", "bind add: 'add' is a built-in word"},
		{"a word of the host's", "taken", core.NewInteger(1), "reserved_word", "bind taken: 'taken' is a built-in word"},
		{"a literal", "true", core.NewInteger(1), "reserved_word", "bind true: 'true' is a built-in word"},
		{"no value", "empty", core.Value{}, "host_error", "bind empty: the zero core.Value is no value"},
		{"a value built with no type", "empty", core.NewValueRaw(nil, core.NonePayload{}), "host_error", "bind empty: the zero core.Value is no value"},
	} {
		err := e.Bind(tc.name, tc.value)
		if err == nil {
			t.Errorf("%s: bound", tc.what)
			continue
		}
		if be := coded(t, err); be.Code != tc.code || !strings.Contains(be.Detail, tc.text) {
			t.Errorf("%s: [%s] %s, want [%s] …%s…", tc.what, be.Code, be.Detail, tc.code, tc.text)
		}
	}
	if be := fails(t, e, `empty`); be.Code != "undefined_word" {
		t.Errorf("empty after its bind was refused: %v", be)
	}
}

// None is a value, and binds: the one a program gives back, which is the
// None type itself, and the one the kernel makes.
func TestBindNone(t *testing.T) {
	for _, check := range []bool{false, true} {
		e := engine(t, host.Options{Check: check})
		out, err := e.Eval(context.Background(), `{a: 1}.b`)
		if err != nil || len(out) != 1 {
			t.Fatalf("a field that is not there: %s / %v", render(out), err)
		}
		must(t, e.Bind("missing", out[0]))
		must(t, e.Bind("nothing", core.NewNone()))
		if got := eval(t, e, `[missing nothing]  missing is None`); got != "[None none] true" {
			t.Errorf("checking %v: the two nones = %s", check, got)
		}
	}
}
