package modules

import (
	"fmt"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	format "github.com/boru-lang/boru/pure/format/go"
)

// stubEmitHandler is a trivial value→string emit handler used to exercise
// the installer and constructor arms without depending on real encoders.
func stubEmitHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	return []core.Value{core.NewString("x")}, nil
}

// emptyOpts is the empty options map a caller passes when it gave none.
func emptyOpts() core.Value { return core.NewMap(core.NewOrderedMap()) }

// TestInstallBuiltinEmitterDuplicate drives installBuiltinEmitter's
// duplicate-key failure — defensive: the fixed built-in set is disjoint,
// so only a drifted EmitKinds could collide.
func TestInstallBuiltinEmitterDuplicate(t *testing.T) {
	r := testRegistry(t)
	exports := core.NewOrderedMap()
	spec := EmitLangSpec{Name: "dup", Handler: stubEmitHandler}
	if err := installBuiltinEmitter(exports, r, spec); err != nil {
		t.Fatalf("first install should succeed: %v", err)
	}
	if err := installBuiltinEmitter(exports, r, spec); err == nil ||
		!strings.Contains(err.Error(), "already registered") {
		t.Errorf("second install of the same name should error, got %v", err)
	}
}

// TestEmitRegisterTombstone drives the EmitLang.register tombstone
// directly: an unconditional emit_registry_frozen raise with the migration
// hint.
func TestEmitRegisterTombstone(t *testing.T) {
	r := testRegistry(t)
	_, err := emitRegisterFrozenHandler(nil, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "emit_registry_frozen") {
		t.Errorf("register tombstone must raise emit_registry_frozen, got %v", err)
	}
}

// TestNewEmitLangFnValidation drives the value constructor's validation
// arms: empty name, nil handler, and a name the home declines.
func TestNewEmitLangFnValidation(t *testing.T) {
	if _, err := NewEmitLangFn(EmitLangSpec{Name: "", Handler: stubEmitHandler}); err == nil {
		t.Error("NewEmitLangFn: empty Name should error")
	}
	if _, err := NewEmitLangFn(EmitLangSpec{Name: "okname"}); err == nil {
		t.Error("NewEmitLangFn: nil Handler should error")
	}
	if _, err := NewEmitLangFn(EmitLangSpec{Name: "not a word", Handler: stubEmitHandler}); err == nil ||
		!strings.Contains(err.Error(), "name is not a valid word") {
		t.Errorf("NewEmitLangFn: an invalid word name should error, got %v", err)
	}
	if v, err := NewEmitLangFn(EmitLangSpec{Name: "okv", Handler: stubEmitHandler}); err != nil || !core.IsConcrete(&v) {
		t.Errorf("NewEmitLangFn should build a concrete fn value, got %v (err %v)", v, err)
	}
}

// TestNewEmitLangFnReturns pins that a spec's Returns ride the value's
// signature: a host emitter that answers a String by default, and a list
// of the types it names otherwise.
func TestNewEmitLangFnReturns(t *testing.T) {
	def, err := NewEmitLangFn(EmitLangSpec{Name: "dflt", Handler: stubEmitHandler})
	if err != nil {
		t.Fatal(err)
	}
	named, err := NewEmitLangFn(EmitLangSpec{Name: "named", Handler: stubEmitHandler, Returns: []*core.Type{core.TAny}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		v    core.Value
		want *core.Type
	}{{"default", def, core.TString}, {"named", named, core.TAny}} {
		fd, ok := core.FnDefOf(c.v.Data())
		if !ok {
			t.Errorf("%s: %v is not a function value", c.name, c.v)
			continue
		}
		sigs := fd.OwnSigs()
		if len(sigs) != 1 || len(sigs[0].Returns) != 1 || !sigs[0].Returns[0].Equal(c.want) {
			t.Errorf("%s: the value's returns are not [%s]: %v", c.name, c.want, c.v)
		}
	}
}

// TestEmitKindHandlerCodelessError drives emitKindHandler's fallback arm:
// an encode error whose text has no recognised EmitErrorCode maps to the
// generic emit_error code.
func TestEmitKindHandlerCodelessError(t *testing.T) {
	r := testRegistry(t)
	h := emitKindHandler("fake", func(core.Value, map[string]any) (string, error) {
		return "", fmt.Errorf("plain codeless failure")
	})
	_, err := h([]core.Value{core.NewInteger(1), emptyOpts()}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "emit_error") {
		t.Errorf("a codeless encode error should map to emit_error, got %v", err)
	}
}

// TestEmitAutoNoNatural drives emitAutoHandler's no-natural-format arm: a
// Function value has no natural emit kind.
func TestEmitAutoNoNatural(t *testing.T) {
	r := testRegistry(t)
	fn := core.NewFunction(core.FnDefInfo{Name: "f"})
	_, err := emitAutoHandler([]core.Value{fn, emptyOpts()}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "emit_no_natural") {
		t.Errorf("a Function has no natural emit kind, got %v", err)
	}
}

// TestEmitAutoEncodeError drives emitAutoHandler's coded encode-error arm:
// a value whose natural kind is csv (its Parent conforms to Table) but
// whose payload is not a table the csv encoder can materialise, so the
// encoder raises emit_unsupported and emit_auto re-raises it under its own
// word.
func TestEmitAutoEncodeError(t *testing.T) {
	r := testRegistry(t)
	v := core.NewExtension(core.TTable, "not-a-table")
	if kind, ok := format.NaturalEmitKind(v); !ok || kind != "csv" {
		t.Fatalf("precondition: natural kind = %q, %v; want csv", kind, ok)
	}
	_, err := emitAutoHandler([]core.Value{v, emptyOpts()}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "emit_unsupported") {
		t.Errorf("emit_auto: an unmaterialisable csv value: %v; want emit_unsupported", err)
	}
}

// depthOptsPast is the options map {k: …} whose member nests to one level
// past the bound.
func depthOptsPast() core.Value {
	v := core.NewInteger(1)
	for i := 0; i < core.MaxValueDepth; i++ {
		v = core.NewList([]core.Value{v})
	}
	m := core.NewOrderedMap()
	m.Set("k", v)
	return core.NewMap(m)
}

// `emit <kind>` converts its options between a value and Go data. Options
// nested past core.MaxValueDepth are refused with the conversion's
// `evaluation_limit`, and the refusal goes up as it is (NUR535).
func TestEmitOptionsDepth(t *testing.T) {
	r := testRegistry(t)
	past := depthOptsPast()
	h := emitKindHandler("fake", func(core.Value, map[string]any) (string, error) { return "ok", nil })
	if _, err := h([]core.Value{core.NewInteger(1), past}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("an emit kind's options past the bound: %v; want the refusal", err)
	}
	data := core.NewList([]core.Value{core.NewInteger(1)}) // natural kind: json
	if _, err := emitAutoHandler([]core.Value{data, past}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("emit_auto's options past the bound: %v; want the refusal", err)
	}
}

// emit <kind> and the natural emit of a value nested past the bound raise
// the encoder's refusal as it is, not as an emit_error: the value is not
// one the format cannot write. A flex map that holds itself is such a
// value; before the count, its encoder never returned.
func TestEmitDataDepth(t *testing.T) {
	r := testRegistry(t)
	om := core.NewOrderedMap()
	self := core.NewFlexMap(om)
	om.Set("self", self)
	enc := map[string]func(core.Value, map[string]any) (string, error){}
	for _, k := range format.EmitKinds() {
		enc[k.Name] = k.Encode
	}
	h := emitKindHandler("json", enc["json"])
	for name, run := range map[string]func() ([]core.Value, error){
		"emit json":    func() ([]core.Value, error) { return h([]core.Value{self, emptyOpts()}, nil, nil, r) },
		"natural emit": func() ([]core.Value, error) { return emitAutoHandler([]core.Value{self, emptyOpts()}, nil, nil, r) },
	} {
		_, err := run()
		if be, ok := err.(*core.BoruError); !ok || !core.IsValueTooDeep(be) {
			t.Errorf("%s of a flex map that holds itself: %v; want the refusal, unwrapped", name, err)
		}
	}
	// A value the format cannot write keeps the encoder's own error.
	ini := emitKindHandler("ini", enc["ini"])
	if _, err := ini([]core.Value{core.NewInteger(1), emptyOpts()}, nil, nil, r); err == nil || core.IsValueTooDeep(err) ||
		!strings.Contains(err.Error(), "emit_unsupported") {
		t.Errorf("emit ini 1: %v; want emit_unsupported", err)
	}
}
