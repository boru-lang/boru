package io

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

func TestNormalizeLineEndings(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"no_change", "hello\nworld", "hello\nworld"},
		{"crlf_to_lf", "hello\r\nworld", "hello\nworld"},
		{"cr_to_lf", "hello\rworld", "hello\nworld"},
		{"mixed", "a\r\nb\rc\n", "a\nb\nc\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizeLineEndings(tt.input)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDenormalizeLineEndings(t *testing.T) {
	tests := []struct {
		name  string
		input string
		nl    string
		want  string
	}{
		{"crlf", "a\nb\n", "crlf", "a\r\nb\r\n"},
		{"lf_default", "a\nb", "lf", "a\nb"},
		{"unknown", "a\nb", "xyz", "a\nb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := denormalizeLineEndings(tt.input, tt.nl)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestApplyNL(t *testing.T) {
	tests := []struct {
		name    string
		content string
		nl      string
		want    string
	}{
		{"lf_normalizes", "a\r\nb", "lf", "a\nb"},
		{"crlf_normalizes", "a\r\nb\nc", "crlf", "a\r\nb\r\nc"},
		{"raw_preserves", "a\r\nb", "raw", "a\r\nb"},
		{"default_normalizes", "a\r\nb", "", "a\nb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := applyNL(tt.content, tt.nl)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseFileOpts(t *testing.T) {
	// Default opts from non-map value
	enc, format, mode, nl, _ := parseFileOpts(core.NewInteger(0))
	if enc != "utf8" || format != "text" || mode != "write" || nl != "lf" {
		t.Errorf("defaults wrong: enc=%s fmt=%s mode=%s nl=%s", enc, format, mode, nl)
	}

	// Custom opts
	m := core.NewOrderedMap()
	m.Set("enc", core.NewString("binary"))
	m.Set("fmt", core.NewString("json"))
	m.Set("mode", core.NewString("append"))
	m.Set("nl", core.NewString("crlf"))
	enc, format, mode, nl, _ = parseFileOpts(core.NewMap(m))
	if enc != "binary" {
		t.Errorf("enc = %s, want binary", enc)
	}
	if format != "json" {
		t.Errorf("fmt = %s, want json", format)
	}
	if mode != "append" {
		t.Errorf("mode = %s, want append", mode)
	}
	if nl != "crlf" {
		t.Errorf("nl = %s, want crlf", nl)
	}
}

func TestParseFileOptsPartial(t *testing.T) {
	m := core.NewOrderedMap()
	m.Set("fmt", core.NewString("lines"))
	enc, format, mode, nl, _ := parseFileOpts(core.NewMap(m))
	if enc != "utf8" || format != "lines" || mode != "write" || nl != "lf" {
		t.Errorf("partial opts wrong: enc=%s fmt=%s mode=%s nl=%s", enc, format, mode, nl)
	}
}

func TestValueToJsonic(t *testing.T) {
	tests := []struct {
		name string
		val  core.Value
		want string
	}{
		{"string", core.NewString("hi"), `"hi"`},
		{"int", core.NewInteger(42), "42"},
		{"bool_true", core.NewBoolean(true), "true"},
		{"bool_false", core.NewBoolean(false), "false"},
		{"none", core.NewTypeLiteral(core.TNone), "null"},
		{"atom", core.NewAtom("foo"), `"foo"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := valueToJsonic(tt.val)
			if got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestValueToJsonicList(t *testing.T) {
	v := core.NewList([]core.Value{core.NewInteger(1), core.NewString("a")})
	got, _ := valueToJsonic(v)
	if got != `[1,"a"]` {
		t.Errorf("got %s, want [1,\"a\"]", got)
	}
}

func TestValueToJsonicMap(t *testing.T) {
	m := core.NewOrderedMap()
	m.Set("x", core.NewInteger(1))
	v := core.NewMap(m)
	got, _ := valueToJsonic(v)
	if got != `{"x":1}` {
		t.Errorf("got %s, want {\"x\":1}", got)
	}
}

func TestValueToJsonicEmptyList(t *testing.T) {
	// A typed list (ChildTypeInfo data) should produce "[]"
	v := core.NewTypedList(core.NewTypeLiteral(core.TString))
	got, _ := valueToJsonic(v)
	if got != "[]" {
		t.Errorf("got %s, want []", got)
	}
}

func TestValueToJsonicEmptyMap(t *testing.T) {
	// A typed map (ChildTypeInfo data) should produce "{}"
	v := core.NewTypedMap(core.NewTypeLiteral(core.TString))
	got, _ := valueToJsonic(v)
	if got != "{}" {
		t.Errorf("got %s, want {}", got)
	}
}
