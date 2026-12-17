package modules

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// The parselang tests run boru programs on a test registry
// (newTestRegistry), which has no def or fn: those are the whole
// language's. A program here binds its names from Go instead (bindValue).

// parseLangReg is a test registry with boru:parselang imported; an import
// holds for every later run on the registry.
func parseLangReg(t *testing.T) *core.Registry {
	t.Helper()
	r := testRegistry(t)
	if _, err := runEmitTop(t, r, `import "boru:parselang"`); err != nil {
		t.Fatal(err)
	}
	return r
}

// topRun runs src on r through a top-level engine and answers its result;
// an error fails the test.
func topRun(t *testing.T, r *core.Registry, src string) []core.Value {
	t.Helper()
	program, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		t.Fatalf("run: %v\n--- src ---\n%s", err, src)
	}
	return out
}

// topErr runs src on r through a top-level engine and answers the run's
// error, nil if it ran.
func topErr(t *testing.T, r *core.Registry, src string) error {
	t.Helper()
	program, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	_, err = core.NewTop(r).Run(program)
	return err
}

// oneString asserts out is the one String want.
func oneString(t *testing.T, what string, out []core.Value, want string) {
	t.Helper()
	if len(out) != 1 {
		t.Fatalf("%s: %v, want one value", what, out)
	}
	if s, err := out[0].AsConcreteString(); err != nil || s != want {
		t.Errorf("%s = %v, want %q (err %v)", what, out[0], want, err)
	}
}

// wantErr asserts err is an error whose text holds want.
func wantErr(t *testing.T, what string, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: no error, want one holding %q", what, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("%s: error %q does not hold %q", what, err.Error(), want)
	}
}

// stringLit is the String type literal: it passes a String parameter, and
// a handler's AsConcreteString declines it.
func stringLit() core.Value { return core.NewTypeLiteral(core.TString) }

// nopParser is a host parser handler that answers nothing: a spec carries
// it, and nothing calls it.
func nopParser([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
	return nil, nil
}

// testFmt is a Format whose Decode answers what it was given.
type testFmt struct {
	out    []core.Value
	decErr error
}

func (f testFmt) Decode(string) ([]core.Value, error) { return f.out, f.decErr }
func (f testFmt) Encode(core.Value) (string, error)   { return "", nil }

// testOptFmt is a testFmt that takes decode options (format.DecodeOpter).
type testOptFmt struct{ testFmt }

func (f testOptFmt) DecodeOpts(string, map[string]any) ([]core.Value, error) {
	return f.out, f.decErr
}

// upFormat is a Format that answers its content in upper case.
type upFormat struct{}

func (upFormat) Decode(content string) ([]core.Value, error) {
	return []core.Value{core.NewString(strings.ToUpper(content))}, nil
}
func (upFormat) Encode(core.Value) (string, error) { return "", nil }

// depthNestList is the integer 1 inside levels lists: a value whose
// integer is levels deep.
func depthNestList(levels int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < levels; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// depthSelfMap is a flex map that holds itself under "self".
func depthSelfMap() core.Value {
	om := core.NewOrderedMap()
	self := core.NewFlexMap(om)
	om.Set("self", self)
	return self
}
