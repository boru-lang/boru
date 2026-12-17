package parsesrc

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// testRegistry is a bare kernel registry: Resolve needs one only to raise
// its refusals.
func testRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// sourceMap is a map value holding key, value pairs in order.
func sourceMap(pairs ...any) core.Value {
	om := core.NewOrderedMap()
	for i := 0; i+1 < len(pairs); i += 2 {
		om.Set(pairs[i].(string), pairs[i+1].(core.Value))
	}
	return core.NewMap(om)
}

// Resolve answers a String's text and a {src:…} map's src. It refuses a
// {file:…} map (parse_file_unsupported), and a map with no String src, a
// map it cannot read, a String that is not concrete, and any other value
// (parse_bad_source).
func TestResolve(t *testing.T) {
	r := testRegistry(t)
	for name, c := range map[string]struct {
		v    core.Value
		want string
	}{
		"a String":       {core.NewString("a b"), "a b"},
		"a {src:…} map":  {sourceMap("src", core.NewString("x")), "x"},
		"an empty src":   {sourceMap("src", core.NewString("")), ""},
		"src among more": {sourceMap("at", core.NewInteger(1), "src", core.NewString("y")), "y"},
	} {
		if got, err := Resolve(c.v, r); err != nil || got != c.want {
			t.Errorf("%s: %q (%v), want %q", name, got, err, c.want)
		}
	}
	for name, c := range map[string]struct {
		v    core.Value
		code string
	}{
		"a {file:…} map":               {sourceMap("file", core.NewString("a.json")), "parse_file_unsupported"},
		"a {file:…} map with src":      {sourceMap("src", core.NewString("x"), "file", core.NewString("a.json")), "parse_file_unsupported"},
		"a map with no src":            {sourceMap("at", core.NewInteger(1)), "parse_bad_source"},
		"a map whose src is no String": {sourceMap("src", core.NewInteger(1)), "parse_bad_source"},
		"a map it cannot read":         {core.NewExtension(core.TMap, "unreadable"), "parse_bad_source"},
		"a String type literal":        {core.NewTypeLiteral(core.TString), "parse_bad_source"},
		"an Integer":                   {core.NewInteger(5), "parse_bad_source"},
	} {
		_, err := Resolve(c.v, r)
		var be *core.BoruError
		if !errors.As(err, &be) || be.Code != c.code {
			t.Errorf("%s: %v, want %s", name, err, c.code)
		}
	}
}

// Shell resolves the source before the handler runs: the handler reads the
// source's text in args[0], and the other arguments, the named arguments
// and the stack as they came, and the caller's args are not written. A
// source Resolve refuses never reaches the handler; the handler's answer
// and error are the shell's.
func TestShell(t *testing.T) {
	r := testRegistry(t)
	var got, gotStack []core.Value
	var gotNamed map[string]core.Value
	h := Shell(func(args []core.Value, named map[string]core.Value, stack []core.Value, _ *core.Registry) ([]core.Value, error) {
		got, gotNamed, gotStack = args, named, stack
		return []core.Value{core.NewInteger(7)}, nil
	})
	args := []core.Value{sourceMap("src", core.NewString("x")), core.NewInteger(2)}
	named := map[string]core.Value{"k": core.NewInteger(3)}
	stack := []core.Value{core.NewInteger(4)}
	out, err := h(args, named, stack, r)
	if err != nil || len(out) != 1 || core.Canon(out) != "7" {
		t.Fatalf("the handler's answer: %v (%v), want 7", out, err)
	}
	if len(got) != 2 || core.Canon(got[:1]) != "'x'" || core.Canon(got[1:]) != "2" {
		t.Errorf("the handler read %v, want the source's text and the options as they came", got)
	}
	if !args[0].Parent().Equal(core.TMap) {
		t.Errorf("the caller's source became %v, want its map", args[0])
	}
	if len(gotNamed) != 1 || len(gotStack) != 1 || core.Canon(gotStack) != "4" {
		t.Errorf("the handler read named %v and stack %v, want them as they came", gotNamed, gotStack)
	}

	called := false
	refused := Shell(func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
		called = true
		return nil, nil
	})
	var be *core.BoruError
	if _, err := refused([]core.Value{core.NewInteger(5)}, nil, nil, r); !errors.As(err, &be) || be.Code != "parse_bad_source" || called {
		t.Errorf("a source Resolve refuses: %v (handler called %v), want parse_bad_source and no call", err, called)
	}

	fails := Shell(func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
		return nil, errors.New("no parse")
	})
	if _, err := fails([]core.Value{core.NewString("x")}, nil, nil, r); err == nil || err.Error() != "no parse" {
		t.Errorf("the handler's error: %v, want it as it is", err)
	}
}
