package core

import (
	"errors"
	"strings"
	"testing"
)

// Tests for the generic constructors' finishing helpers that moved down
// from the base language (GenWrapSchema, GenUnsupported). Each unbinds
// the placeholders its spec bound; one wraps the body, the other refuses.

// genSpecT is a spec of one parameter, T, with its placeholder bound.
func genSpecT(t *testing.T, r *Registry) *GenSpecInfo {
	t.Helper()
	spec := &GenSpecInfo{Params: []GenParam{{Name: "T"}}}
	PushGenBindings(r, spec)
	if !r.Defs.IsType("T") {
		t.Fatal("the placeholder T is not bound")
	}
	return spec
}

// GenWrapSchema wraps the constructor's body as a generic schema of the
// kind given, over the spec's parameters, with the placeholders unbound.
func TestGenWrapSchema(t *testing.T) {
	r := newTestRegistry(t)
	spec := genSpecT(t, r)
	body := NewTypeLiteral(TInteger)
	out, err := GenWrapSchema(r, spec, body, SchemaRecord)
	if err != nil || len(out) != 1 {
		t.Fatalf("GenWrapSchema = (%v, %v), want one schema", out, err)
	}
	info, err := AsTypeSchema(out[0])
	if err != nil {
		t.Fatalf("GenWrapSchema answered %s, not a schema: %v", out[0].String(), err)
	}
	if info.Kind != SchemaRecord || len(info.Params) != 1 || info.Params[0].Name != "T" || IDOf(&info.Body) != IDOf(&body) {
		t.Errorf("schema = kind %v, params %v, body %s", info.Kind, info.Params, info.Body.String())
	}
	if r.Defs.IsType("T") || spec.Bound != nil {
		t.Errorf("the placeholder is still bound (bound %v)", spec.Bound)
	}
}

// GenUnsupported refuses a constructor that cannot hold a generic schema,
// naming the word and what it was given, and unbinds the placeholders all
// the same.
func TestGenUnsupported(t *testing.T) {
	r := newTestRegistry(t)
	spec := genSpecT(t, r)
	err := GenUnsupported(r, spec, "refine", "Integer")
	var be *BoruError
	if !errors.As(err, &be) || be.Code != "gen_unsupported_constructor" {
		t.Fatalf("GenUnsupported = %v, want a gen_unsupported_constructor error", err)
	}
	if !strings.Contains(be.Detail, "gen: refine cannot build a generic schema from Integer in v1") {
		t.Errorf("detail = %q", be.Detail)
	}
	if r.Defs.IsType("T") || spec.Bound != nil {
		t.Errorf("the placeholder is still bound (bound %v)", spec.Bound)
	}
}
