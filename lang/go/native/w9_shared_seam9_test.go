package native

import (
	"strings"
	"testing"

	parser "github.com/boru-lang/boru/parser/go"
)

// Wave-9 (cluster nativeA) shared drivers for the *_seam9_test.go
// coverage suites (design/TEST-SEAMS.10.md). Uniquely W9-prefixed so
// they never collide with any other wave's shared helpers when patches
// are merged. Most nativeA error/edge arms are reached by calling the
// handler directly with crafted args; the boru entry points cover arms
// that only fire through real dispatch.

// w9Reg returns a fresh default registry with the parser installed.
func w9Reg(t *testing.T) *Registry {
	t.Helper()
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r.SetParseFunc(parser.Parse)
	return r
}

// w9Run parses and runs src on r, returning the residual stack.
func w9Run(t *testing.T, r *Registry, src string) ([]Value, error) {
	t.Helper()
	toks, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	r.Source = src
	e := NewTop(r)
	e.SetSource(src)
	return e.Run(toks)
}

// w9List wraps elements into a concrete list value.
func w9List(elems ...Value) Value { return NewList(elems) }

// w9Top runs src and returns the top-of-stack value.
func w9Top(t *testing.T, src string) Value {
	t.Helper()
	out, err := w9Run(t, w9Reg(t), src)
	if err != nil {
		t.Fatalf("run %q: %v", src, err)
	}
	if len(out) == 0 {
		t.Fatalf("run %q: empty stack", src)
	}
	return out[len(out)-1]
}

// w9wantErr fails the test unless err is an error whose text contains sub
// (any error, when sub is empty).
func w9wantErr(t *testing.T, err error, sub string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", sub)
	}
	if sub != "" && !strings.Contains(err.Error(), sub) {
		t.Fatalf("error %q does not contain %q", err.Error(), sub)
	}
}
