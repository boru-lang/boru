package native

import (
	"bytes"
	"strings"
	"testing"
)

func TestPrintstrString(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	registerIOWords(r)
	var buf bytes.Buffer
	r.Output = &buf

	runBoru(t, r, []Value{NewWord("printstr"), NewString("hello")})

	got := buf.String()
	if got != "hello" {
		t.Errorf("printstr string: got %q, want %q", got, "hello")
	}
}

func TestPrintstrNoNewline(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	registerIOWords(r)
	var buf bytes.Buffer
	r.Output = &buf

	runBoru(t, r, []Value{NewWord("printstr"), NewString("abc")})

	got := buf.String()
	if strings.Contains(got, "\n") {
		t.Errorf("printstr should not emit newline, got %q", got)
	}
}

func TestPrintstrInteger(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	registerIOWords(r)
	var buf bytes.Buffer
	r.Output = &buf

	runBoru(t, r, []Value{NewWord("printstr"), NewInteger(42)})

	got := buf.String()
	if got != "42" {
		t.Errorf("printstr integer: got %q, want %q", got, "42")
	}
}

func TestPrintstrConsumesValue(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	registerIOWords(r)
	var buf bytes.Buffer
	r.Output = &buf

	result := runBoru(t, r, []Value{NewWord("printstr"), NewString("gone")})
	if len(result) != 0 {
		t.Errorf("printstr should consume value, stack has %d items", len(result))
	}
}

func TestFormatValueJSON(t *testing.T) {
	tests := []struct {
		name string
		val  Value
		want string
	}{
		{"string", NewString("hi"), `"hi"`},
		{"integer", NewInteger(7), "7"},
		{"bool_true", NewBoolean(true), "true"},
		{"bool_false", NewBoolean(false), "false"},
		{"none", ValueOf(&Datum{Parent: TNone}), "null"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatValueJSON(tt.val)
			if got != tt.want {
				t.Errorf("FormatValueJSON = %q, want %q", got, tt.want)
			}
		})
	}
}
