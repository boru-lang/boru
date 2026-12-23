//go:build !js

package sqlite

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The conversions between a field's type and a column's, and between a
// value and what the driver binds and answers.

func TestColumnType(t *testing.T) {
	for _, c := range []struct {
		typ  *core.Type
		want string
	}{
		{core.TInteger, "INTEGER"},
		{core.TFloat, "REAL"},
		{core.TNumber, "REAL"},
		{core.TBoolean, "INTEGER"},
		{core.TString, "TEXT"},
		{core.TAny, "TEXT"},
	} {
		if got := columnType(c.typ); got != c.want {
			t.Errorf("columnType(%s) = %s, want %s", c.typ, got, c.want)
		}
	}
}

// A field declares the type it holds: a type literal the type itself, not
// its supertype (Integer's Parent is Number), a carrier the type it
// carries, and a value its own type.
func TestFieldType(t *testing.T) {
	for _, c := range []struct {
		name  string
		field core.Value
		want  *core.Type
	}{
		{"Integer literal", core.NewTypeLiteral(core.TInteger), core.TInteger},
		{"Float literal", core.NewTypeLiteral(core.TFloat), core.TFloat},
		{"Boolean literal", core.NewTypeLiteral(core.TBoolean), core.TBoolean},
		{"String literal", core.NewTypeLiteral(core.TString), core.TString},
		{"Number literal", core.NewTypeLiteral(core.TNumber), core.TNumber},
		{"Integer value", core.NewInteger(5), core.TInteger},
		{"Float value", core.NewFloat(1.5), core.TFloat},
		{"Boolean value", core.NewBoolean(true), core.TBoolean},
	} {
		if got := FieldType(c.field); !got.Equal(c.want) {
			t.Errorf("FieldType(%s) = %s, want %s", c.name, got, c.want)
		}
	}
}

// A name is quoted with backticks, a backtick in it doubled, so a name is
// always an identifier, never a string literal.
func TestQuoteIdent(t *testing.T) {
	if got := QuoteIdent("a`b"); got != "`a``b`" {
		t.Errorf("QuoteIdent(a`b) = %s", got)
	}
	if got := joinQuoted([]string{"x", "y z"}); got != "`x`, `y z`" {
		t.Errorf("joinQuoted = %s", got)
	}
	if got := placeholders(3); got != "?, ?, ?" {
		t.Errorf("placeholders(3) = %q", got)
	}
	if got := placeholders(1); got != "?" {
		t.Errorf("placeholders(1) = %q", got)
	}
}

func TestToInt64(t *testing.T) {
	for _, c := range []struct {
		in   any
		want int64
	}{
		{int64(42), 42},
		{float64(3.7), 3},
		{"123", 123},
		{[]byte("456"), 456},
		{true, 0},
		{"abc", 0},
	} {
		if got := toInt64(c.in); got != c.want {
			t.Errorf("toInt64(%v) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestToFloat64(t *testing.T) {
	for _, c := range []struct {
		in   any
		want float64
	}{
		{float64(3.14), 3.14},
		{int64(42), 42},
		{"1.5", 1.5},
		{[]byte("2.5"), 2.5},
		{true, 0},
		{"abc", 0},
	} {
		if got := toFloat64(c.in); got != c.want {
			t.Errorf("toFloat64(%v) = %f, want %f", c.in, got, c.want)
		}
	}
}

func TestToString(t *testing.T) {
	for _, c := range []struct {
		in   any
		want string
	}{
		{"hello", "hello"},
		{[]byte("world"), "world"},
		{int64(42), "42"},
		{float64(3.14), "3.14"},
		{nil, ""},
		{true, "true"},
	} {
		if got := toString(c.in); got != c.want {
			t.Errorf("toString(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

// What a value binds as, for each column type: the column's own kind
// where the value converts to it, and the value's text where it does not.
func TestSQLParam(t *testing.T) {
	for _, c := range []struct {
		name string
		v    core.Value
		col  *core.Type
		want any
	}{
		{"integer to INTEGER", core.NewInteger(42), core.TInteger, int64(42)},
		{"numeric string to INTEGER", core.NewString("123"), core.TInteger, int64(123)},
		{"true to INTEGER", core.NewBoolean(true), core.TInteger, int64(1)},
		{"false to INTEGER", core.NewBoolean(false), core.TInteger, int64(0)},
		{"other string to INTEGER", core.NewString("abc"), core.TInteger, "abc"},
		{"float to INTEGER", core.NewFloat(1.5), core.TInteger, "1.5"},
		{"float to REAL", core.NewFloat(3.14), core.TNumber, float64(3.14)},
		{"integer to REAL", core.NewInteger(5), core.TNumber, float64(5)},
		{"numeric string to REAL", core.NewString("2.5"), core.TNumber, float64(2.5)},
		{"other string to REAL", core.NewString("abc"), core.TNumber, "abc"},
		{"boolean to REAL", core.NewBoolean(true), core.TNumber, "true"},
		{"true to Boolean", core.NewBoolean(true), core.TBoolean, int64(1)},
		{"false to Boolean", core.NewBoolean(false), core.TBoolean, int64(0)},
		{"string true to Boolean", core.NewString("true"), core.TBoolean, int64(1)},
		{"string false to Boolean", core.NewString("false"), core.TBoolean, int64(0)},
		{"integer to Boolean", core.NewInteger(42), core.TBoolean, "42"},
		{"string to TEXT", core.NewString("hello"), core.TString, "hello"},
		{"integer to TEXT", core.NewInteger(42), core.TString, "42"},
		{"None", none(), core.TString, nil},
	} {
		if got := sqlParam(c.v, c.col); got != c.want {
			t.Errorf("%s: sqlParam = %#v, want %#v", c.name, got, c.want)
		}
	}
}

// What a value the driver answers reads back as, for each column type.
func TestBoruValue(t *testing.T) {
	if v := boruValue(nil, core.TString); !core.IsNone(&v) || core.CanonValue(v) != "none" {
		t.Errorf("NULL read back as %v (canon %q), want none", v, core.CanonValue(v))
	}
	if n, _ := core.AsInteger(boruValue(int64(42), core.TInteger)); n != 42 {
		t.Errorf("an INTEGER read back as %d, want 42", n)
	}
	if f, _ := core.AsNumber(boruValue(float64(3.14), core.TNumber)); f != 3.14 {
		t.Errorf("a REAL read back as %f, want 3.14", f)
	}
	if b, _ := core.AsBoolean(boruValue(int64(1), core.TBoolean)); !b {
		t.Error("1 read back as a Boolean false, want true")
	}
	if s, _ := core.AsString(boruValue("hello", core.TString)); s != "hello" {
		t.Errorf("a TEXT read back as %q, want hello", s)
	}
}
