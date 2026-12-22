package output

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The print set on the kernel's registry alone (core.NewRegistry): print
// needs nothing a language layer installs. The tests of the value's print
// form moved here from lang/go/native, where they ran on the whole
// language.

// printRegistry is a kernel registry with the print set, writing to the
// buffer it returns.
func printRegistry(t *testing.T) (*core.Registry, *bytes.Buffer) {
	t.Helper()
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := InstallPrint(r); err != nil {
		t.Fatal(err)
	}
	r.InitRootContext()
	r.MarkReady()
	var buf bytes.Buffer
	r.Output = &buf
	return r, &buf
}

// runTokens runs tokens on r and returns what they leave.
func runTokens(t *testing.T, r *core.Registry, tokens []core.Value) []core.Value {
	t.Helper()
	out, err := core.NewTop(r).Run(tokens)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return out
}

func TestPrintString(t *testing.T) {
	r, buf := printRegistry(t)
	runTokens(t, r, []core.Value{core.NewWord("print"), core.NewString("hello")})

	got := strings.TrimSpace(buf.String())
	if got != "hello" {
		t.Errorf("print string: got %q, want %q", got, "hello")
	}
}

func TestPrintInteger(t *testing.T) {
	r, buf := printRegistry(t)
	runTokens(t, r, []core.Value{core.NewWord("print"), core.NewInteger(42)})

	got := strings.TrimSpace(buf.String())
	if got != "42" {
		t.Errorf("print integer: got %q, want %q", got, "42")
	}
}

func TestPrintBoolean(t *testing.T) {
	r, buf := printRegistry(t)
	runTokens(t, r, []core.Value{core.NewWord("print"), core.NewBoolean(true)})

	got := strings.TrimSpace(buf.String())
	if got != "true" {
		t.Errorf("print boolean: got %q, want %q", got, "true")
	}
}

func TestPrintMap(t *testing.T) {
	r, buf := printRegistry(t)
	om := core.NewOrderedMap()
	om.Set("a", core.NewBoolean(true))
	runTokens(t, r, []core.Value{core.NewWord("print"), core.NewMap(om)})

	got := strings.TrimSpace(buf.String())
	want := `{"a": true}`
	if got != want {
		t.Errorf("print map: got %q, want %q", got, want)
	}
}

func TestPrintMapMultiKey(t *testing.T) {
	r, buf := printRegistry(t)
	om := core.NewOrderedMap()
	om.Set("x", core.NewInteger(1))
	om.Set("y", core.NewString("hello"))
	runTokens(t, r, []core.Value{core.NewWord("print"), core.NewMap(om)})

	got := strings.TrimSpace(buf.String())
	want := `{"x": 1, "y": "hello"}`
	if got != want {
		t.Errorf("print map: got %q, want %q", got, want)
	}
}

func TestPrintList(t *testing.T) {
	r, buf := printRegistry(t)
	list := core.NewList([]core.Value{core.NewInteger(1), core.NewString("two"), core.NewBoolean(false)})
	runTokens(t, r, []core.Value{core.NewWord("print"), list})

	got := strings.TrimSpace(buf.String())
	want := `[1, "two", false]`
	if got != want {
		t.Errorf("print list: got %q, want %q", got, want)
	}
}

func TestPrintTable(t *testing.T) {
	r, buf := printRegistry(t)
	fields := core.NewOrderedMap()
	fields.Set("x", core.NewTypeLiteral(core.TInteger))
	fields.Set("y", core.NewTypeLiteral(core.TString))
	recType := core.RecordTypeInfo{Fields: fields}

	row1 := core.NewOrderedMap()
	row1.Set("x", core.NewInteger(1))
	row1.Set("y", core.NewString("a"))
	row2 := core.NewOrderedMap()
	row2.Set("x", core.NewInteger(2))
	row2.Set("y", core.NewString("b"))

	table := core.ValueOf(&core.Datum{Parent: core.TList, Data: core.TableData{
		Record: recType,
		Rows:   []core.Value{core.NewMap(row1), core.NewMap(row2)},
	}})

	runTokens(t, r, []core.Value{core.NewWord("print"), table})

	got := strings.TrimSpace(buf.String())
	// Expected aligned table output:
	// x | y
	// --+--
	// 1 | a
	// 2 | b
	lines := strings.Split(got, "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 lines, got %d: %q", len(lines), got)
	}
	if !strings.Contains(lines[0], "x") || !strings.Contains(lines[0], "y") {
		t.Errorf("header missing columns: %q", lines[0])
	}
	if !strings.Contains(lines[1], "-") {
		t.Errorf("expected separator line: %q", lines[1])
	}
	if !strings.Contains(lines[2], "1") || !strings.Contains(lines[2], "a") {
		t.Errorf("row 1 missing data: %q", lines[2])
	}
	if !strings.Contains(lines[3], "2") || !strings.Contains(lines[3], "b") {
		t.Errorf("row 2 missing data: %q", lines[3])
	}
}

func TestPrintConsumesValue(t *testing.T) {
	r, _ := printRegistry(t)
	// print should consume the value, leaving empty stack
	result := runTokens(t, r, []core.Value{core.NewWord("print"), core.NewString("gone")})
	if len(result) != 0 {
		t.Errorf("print should consume value, stack has %d items", len(result))
	}
}

func TestPrintEmptyTable(t *testing.T) {
	r, buf := printRegistry(t)
	fields := core.NewOrderedMap()
	recType := core.RecordTypeInfo{Fields: fields}
	table := core.ValueOf(&core.Datum{Parent: core.TList, Data: core.TableData{
		Record: recType,
		Rows:   nil,
	}})

	runTokens(t, r, []core.Value{core.NewWord("print"), table})

	got := strings.TrimSpace(buf.String())
	if got != "(empty table)" {
		t.Errorf("empty table: got %q, want %q", got, "(empty table)")
	}
}

// A second install changes nothing: print has its one signature.
func TestInstallPrintTwice(t *testing.T) {
	r, _ := printRegistry(t)
	if err := InstallPrint(r); err != nil {
		t.Fatalf("second install: %v", err)
	}
	if def := r.Lookup("print"); def == nil || len(def.Signatures) != 1 {
		t.Fatalf("print after two installs: %+v, want one signature", def)
	}
}

// A value nested past the kernel's depth bound has no print form: print
// refuses it with evaluation_limit, and writes nothing.
func TestPrintRefusesATooDeepValue(t *testing.T) {
	r, buf := printRegistry(t)
	deep := core.NewInteger(0)
	for range core.MaxValueDepth + 1 {
		deep = core.NewList([]core.Value{deep})
	}
	_, err := core.NewTop(r).Run([]core.Value{core.NewWord("print"), deep})
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "evaluation_limit" {
		t.Fatalf("print of a value %d deep: %v, want evaluation_limit", core.MaxValueDepth+1, err)
	}
	if buf.Len() != 0 {
		t.Errorf("print wrote %q before refusing", buf.String())
	}
}

// Without the set, print is a word the registry does not know.
func TestPrintNeedsItsSet(t *testing.T) {
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r.InitRootContext()
	r.MarkReady()
	_, err = core.NewTop(r).Run([]core.Value{core.NewWord("print"), core.NewString("hello")})
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "undefined_word" {
		t.Fatalf("print without the set: %v, want undefined_word", err)
	}
}
