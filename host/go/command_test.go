package host_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

func TestCommand(t *testing.T) {
	e := engine(t, host.Options{})
	must(t, e.Command("greet", host.Args(core.TString).Returns(core.TString), func(c *host.Call) error {
		name, err := core.AsString(c.Arg(0))
		if err != nil {
			return err
		}
		c.Return(core.NewString("hello, " + name))
		return nil
	}))
	for src, want := range map[string]string{
		`greet "world"`:             `'hello, world'`, // the forward form
		`"world" greet`:             `'hello, world'`, // the argument on the stack
		`greet ("wor" add "ld")`:    `'hello, world'`,
		`greet (greet "w")`:         `'hello, hello, w'`,
		`def w "world"  greet w`:    `'hello, world'`,
		`1 greet "a" 2 greet "b" 3`: `1 'hello, a' 2 'hello, b' 3`,
	} {
		if got := eval(t, e, src); got != want {
			t.Errorf("%s = %s, want %s", src, got, want)
		}
	}
	// The argument's type is the Spec's.
	if be := fails(t, e, `greet 5`); be.Code != "signature_error" {
		t.Errorf("greet 5: %v", be)
	}
}

// A word with no argument, and one that gives several values back.
func TestCommandShapes(t *testing.T) {
	e := engine(t, host.Options{})
	must(t, e.Command("version", host.Spec{}, func(*host.Call) error { return nil }))
	must(t, e.Command("pair", host.Args().Returns(core.TInteger, core.TString), func(c *host.Call) error {
		c.Return(core.NewInteger(1))
		c.Return(core.NewString("two"))
		return nil
	}))
	must(t, e.Command("both", host.Args().Returns(core.TInteger, core.TInteger), func(c *host.Call) error {
		c.Return(core.NewInteger(1), core.NewInteger(2))
		return nil
	}))
	if got := eval(t, e, `version  pair  both`); got != `1 'two' 1 2` {
		t.Errorf("got %s", got)
	}
}

// An optional argument written last: an options map.
func TestCommandWithOptionsLast(t *testing.T) {
	e := engine(t, host.Options{})
	must(t, e.Command("greet", host.Args(core.TString, core.TMap).Optional(1).Returns(core.TString), func(c *host.Call) error {
		name, _ := core.AsString(c.Arg(0))
		c.Return(core.NewString(fmt.Sprintf("%s has(0)=%v has(1)=%v opts=%s", name, c.Has(0), c.Has(1), c.Arg(1).String())))
		return nil
	}))
	if got, want := eval(t, e, `greet "ada"`), `'ada has(0)=true has(1)=false opts=none'`; got != want {
		t.Errorf("without the map: %s, want %s", got, want)
	}
	if got, want := eval(t, e, `greet "ada" {loud: true}`), `'ada has(0)=true has(1)=true opts={loud:true}'`; got != want {
		t.Errorf("with the map: %s, want %s", got, want)
	}
}

// An optional argument written first, before a name read as written: the
// shape `load book` and `load {id: 1} book` have.
func TestCommandWithAQueryFirst(t *testing.T) {
	e := engine(t, host.Options{})
	must(t, e.Command("load", host.Args(core.TAny, core.TAtom).Quote(1).Optional(0).Returns(core.TString), func(c *host.Call) error {
		entity, err := core.AsAtom(c.Arg(1))
		if err != nil {
			return err
		}
		c.Return(core.NewString(fmt.Sprintf("%s query=%s has(0)=%v has(1)=%v has(2)=%v has(-1)=%v",
			entity, c.Arg(0).String(), c.Has(0), c.Has(1), c.Has(2), c.Has(-1))))
		return nil
	}))
	for src, want := range map[string]string{
		`load book`:         `'book query=none has(0)=false has(1)=true has(2)=false has(-1)=false'`,
		`load {id: 1} book`: `'book query={id:1} has(0)=true has(1)=true has(2)=false has(-1)=false'`,
		`load 7 book`:       `'book query=7 has(0)=true has(1)=true has(2)=false has(-1)=false'`,
	} {
		if got := eval(t, e, src); got != want {
			t.Errorf("%s = %s, want %s", src, got, want)
		}
	}
}

// An optional argument between two others: the handler reads each by its
// place in the Spec, whichever form was called.
func TestCommandWithAnOptionalMiddle(t *testing.T) {
	e := engine(t, host.Options{})
	must(t, e.Command("put", host.Args(core.TString, core.TInteger, core.TString).Optional(1).Returns(core.TString), func(c *host.Call) error {
		c.Return(core.NewString(c.Arg(0).String() + c.Arg(1).String() + c.Arg(2).String()))
		return nil
	}))
	if got, want := eval(t, e, `put "a" "b"`), `"'a'none'b'"`; got != want {
		t.Errorf("without: %s, want %s", got, want)
	}
	if got, want := eval(t, e, `put "a" 2 "b"`), `"'a'2'b'"`; got != want {
		t.Errorf("with: %s, want %s", got, want)
	}
}

func TestCommandDeclarationsRefused(t *testing.T) {
	e := engine(t, host.Options{})
	ok := func(*host.Call) error { return nil }
	must(t, e.Command("taken", host.Args(), ok))
	must(t, e.Bind("bound", core.NewInteger(1)))
	for _, tc := range []struct {
		what, name string
		spec       host.Spec
		fn         func(*host.Call) error
		code, text string
	}{
		{"no name", "", host.Args(), ok, "invalid_word_name", "cannot be empty"},
		{"a type's name", "Greet", host.Args(), ok, "invalid_word_name", `word "Greet" must begin with`},
		{"a word of the language", "add", host.Args(), ok, "reserved_word", "command add: 'add' is a built-in word"},
		{"a word the host has declared", "taken", host.Args(), ok, "reserved_word", "command taken: 'taken' is a built-in word"},
		{"a bound name", "bound", host.Args(), ok, "host_error", "command bound: the name is already bound to a value"},
		{"no handler", "w1", host.Args(), nil, "host_error", "command w1: no handler"},
		{"a nil argument type", "w2", host.Args(nil), ok, "host_error", "command w2: a nil type"},
		{"a nil result type", "w3", host.Args().Returns(nil), ok, "host_error", "command w3: a nil type"},
		{"a quoted position past the arguments", "w4", host.Args(core.TAtom).Quote(1), ok, "host_error", "command w4: quoted position 1 is not one of its 1 arguments"},
		{"a negative quoted position", "w5", host.Args(core.TAtom).Quote(0, -1), ok, "host_error", "command w5: quoted position -1 is not one of its 1 arguments"},
		{"an optional position past the arguments", "w6", host.Args().Optional(0), ok, "host_error", "command w6: optional position 0 is not one of its 0 arguments"},
		{"a negative optional position", "w7", host.Args(core.TAny).Optional(-1), ok, "host_error", "command w7: optional position -1 is not one of its 1 arguments"},
	} {
		err := e.Command(tc.name, tc.spec, tc.fn)
		if err == nil {
			t.Errorf("%s: declared", tc.what)
			continue
		}
		if be := coded(t, err); be.Code != tc.code || !strings.Contains(be.Detail, tc.text) {
			t.Errorf("%s: [%s] %s, want [%s] …%s…", tc.what, be.Code, be.Detail, tc.code, tc.text)
		}
	}
	// A refused declaration declares nothing.
	if be := fails(t, e, `w1`); be.Code != "undefined_word" {
		t.Errorf("w1 after its declaration was refused: %v", be)
	}
}

// A Spec is a value: building on one leaves it as it was.
func TestSpecMethodsDoNotChangeTheirReceiver(t *testing.T) {
	e := engine(t, host.Options{})
	base := host.Args(core.TAtom, core.TAny).Quote(0)
	_ = base.Quote(1).Optional(1).Returns(core.TAny)
	var got string
	must(t, e.Command("probe", base, func(c *host.Call) error {
		got = c.Arg(0).String() + " " + c.Arg(1).String()
		return nil
	}))
	// Position 0 is quoted, position 1 is not, neither is optional, and
	// the word gives nothing back.
	if out := eval(t, e, `def b 2  probe a b`); out != "" || got != "a 2" {
		t.Errorf("probe a b: results %q, arguments %q", out, got)
	}
	if be := fails(t, e, `probe a`); be.Code != "signature_error" {
		t.Errorf("probe with one argument: %v", be)
	}
}

func TestAHandlersErrorFailsTheCall(t *testing.T) {
	e := engine(t, host.Options{})
	plain := errors.New("no such record")
	must(t, e.Command("load", host.Args(core.TInteger), func(*host.Call) error { return plain }))
	own := &core.BoruError{Code: "not_found", Detail: "nothing under that id"}
	must(t, e.Command("find", host.Args(core.TInteger), func(*host.Call) error { return own }))

	be := fails(t, e, `1 add 2  load 7`)
	if be.Code != "host_error" || be.Detail != "load: no such record" || !errors.Is(be, plain) {
		t.Errorf("a plain error: %v", be)
	}
	if be.Row != 1 || be.Col != 10 {
		t.Errorf("a plain error is reported at %d:%d, want the call at 1:10", be.Row, be.Col)
	}

	be = fails(t, e, "\n  find 7")
	if be != own || be.Code != "not_found" || be.Row != 2 || be.Col != 3 {
		t.Errorf("a boru error of the handler's own: %v at %d:%d", be, be.Row, be.Col)
	}

	// A program can trap either, and read its code.
	if got := eval(t, e, `do [load 7] error [dot code]`); got != "host_error" {
		t.Errorf("the code a program sees: %s", got)
	}
}

func TestAHandlerThatPanicsFailsTheCall(t *testing.T) {
	e := engine(t, host.Options{})
	must(t, e.Command("boom", host.Args(), func(*host.Call) error {
		panic("the handler's own bug")
	}))
	must(t, e.Command("past", host.Args(core.TInteger), func(c *host.Call) error {
		c.Arg(3)
		return nil
	}))
	be := fails(t, e, `boom`)
	if be.Code != "host_error" || !strings.Contains(be.Detail, "boom: the word's handler panicked: the handler's own bug") {
		t.Errorf("%v", be)
	}
	if be := fails(t, e, `past 1`); be.Code != "host_error" || !strings.Contains(be.Detail, "past: the word's handler panicked") {
		t.Errorf("an argument the Spec does not have: %v", be)
	}
	if got := eval(t, e, `1 add 2`); got != "3" {
		t.Errorf("after a panic: %s", got)
	}
}

func TestAHandlerGivesBackWhatItsSpecSays(t *testing.T) {
	e := engine(t, host.Options{})
	must(t, e.Command("nothing", host.Args().Returns(core.TInteger), func(*host.Call) error { return nil }))
	must(t, e.Command("extra", host.Args(), func(c *host.Call) error {
		c.Return(core.NewInteger(1))
		return nil
	}))
	if be := fails(t, e, `nothing`); be.Code != "host_error" || be.Detail != "nothing: the word is declared to give back 1 value(s) and its handler gave 0" {
		t.Errorf("%v", be)
	}
	if be := fails(t, e, `extra`); be.Code != "host_error" || be.Detail != "extra: the word is declared to give back 0 value(s) and its handler gave 1" {
		t.Errorf("%v", be)
	}
}

// A handler that waits watches the run's context, and returns its error:
// the run ends as cancelled, whatever the handler made of it.
func TestAHandlerSeesTheRunsContext(t *testing.T) {
	e := engine(t, host.Options{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	must(t, e.Command("wait", host.Args(), func(c *host.Call) error {
		if c.Context().Err() != nil {
			return errors.New("the context was done before the wait")
		}
		cancel()
		<-c.Context().Done()
		return fmt.Errorf("gave up: %w", c.Context().Err())
	}))
	_, err := e.Eval(ctx, `wait`)
	if err == nil || coded(t, err).Code != "cancelled" || !errors.Is(err, context.Canceled) {
		t.Errorf("Eval: %v", err)
	}
}

func TestCallReachesTheRegistry(t *testing.T) {
	e := engine(t, host.Options{})
	var name string
	var same bool
	must(t, e.Command("where", host.Args(), func(c *host.Call) error {
		name, same = c.Name(), c.Registry() == e.Registry()
		return nil
	}))
	eval(t, e, `where`)
	if name != "where" || !same {
		t.Errorf("Name %q, the program's registry %v", name, same)
	}
	// Inside a module body the call runs on the body's registry.
	eval(t, e, `import module [where  export "M" {x: 1}]`)
	if same {
		t.Error("a call in a module body ran on the program's registry")
	}
}
