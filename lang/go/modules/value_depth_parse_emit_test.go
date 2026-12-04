package modules

// `parse <kind>` and `emit <kind>` convert their options between a value
// and Go data, and parse its document from decoded data to a value. Options
// or a document nested past core.MaxValueDepth are refused with the
// conversion's `evaluation_limit`, and the refusal goes up as it is: it is
// not a syntax error in the document (NUR535). Before the count a document
// nested deep enough ran the Go stack out, which ends the process.

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/native"
)

// depthOptsPast is the options map {k: …} whose member nests to one level
// past the bound.
func depthOptsPast() native.Value {
	v := native.NewInteger(1)
	for i := 0; i < core.MaxValueDepth; i++ {
		v = native.NewList([]native.Value{v})
	}
	m := native.NewOrderedMap()
	m.Set("k", v)
	return native.NewMap(m)
}

func TestParseOptionsAndDocumentDepth(t *testing.T) {
	r := mcovReg(t)
	past := depthOptsPast()
	src := native.NewString("[1]")

	// A host format: its options, and a refusal from its decoder.
	h := formatParseHandler("x", w8OptFmt{w8Fmt{out: []native.Value{native.NewInteger(7)}}})
	if _, err := h([]native.Value{src, past}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("a host format's options past the bound: %v; want the refusal", err)
	}
	hr := formatParseHandler("x", w8Fmt{decErr: core.ValueTooDeep("x")})
	if _, err := hr([]native.Value{src, s7bMap()}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("a host format's refusal: %v; want it as it is, not parse_syntax_error", err)
	}

	// aontu: its options, and the conversion of its output (seamed: aontu
	// refuses a document nested past 1,998 levels itself).
	aontu := aontuParserSpec()
	if _, err := aontu.Handler([]native.Value{native.NewString("a:1"), past}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("aontu's options past the bound: %v; want the refusal", err)
	}
	saved := aontuConvert
	t.Cleanup(func() { aontuConvert = saved })
	aontuConvert = func(any, string) (native.Value, error) { return native.Value{}, core.ValueTooDeep("parse_aontu") }
	if _, err := aontu.Handler([]native.Value{native.NewString("a:1"), s7bMap()}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("aontu's output past the bound: %v; want the refusal", err)
	}
	aontuConvert = saved
	if out, err := aontu.Handler([]native.Value{native.NewString("a:1"), s7bMap()}, nil, nil, r); err != nil || len(out) != 1 {
		t.Errorf("aontu a:1 = %v, %v", out, err)
	}

	// A tabnas kind: its options, and a document at and past the bound.
	doc := func(levels int) native.Value {
		return native.NewString(strings.Repeat("[", levels) + "1" + strings.Repeat("]", levels))
	}
	found := false
	for _, spec := range tabnasParserSpecs() {
		if spec.Name != "json" {
			continue
		}
		found = true
		if _, err := spec.Handler([]native.Value{src, past}, nil, nil, r); !core.IsValueTooDeep(err) {
			t.Errorf("parse json with options past the bound: %v; want the refusal", err)
		}
		if out, err := spec.Handler([]native.Value{doc(core.MaxValueDepth), s7bMap()}, nil, nil, r); err != nil || len(out) != 1 {
			t.Errorf("parse json of a document at the bound: %v", err)
		}
		if _, err := spec.Handler([]native.Value{doc(core.MaxValueDepth + 1), s7bMap()}, nil, nil, r); !core.IsValueTooDeep(err) {
			t.Errorf("parse json of a document one past the bound: %v; want the refusal", err)
		}
	}
	if !found {
		t.Fatal("no json parse kind")
	}
}

func TestEmitOptionsDepth(t *testing.T) {
	r := mcovReg(t)
	past := depthOptsPast()
	h := emitKindHandler("fake", func(native.Value, map[string]any) (string, error) { return "ok", nil })
	if _, err := h([]native.Value{native.NewInteger(1), past}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("an emit kind's options past the bound: %v; want the refusal", err)
	}
	data := native.NewList([]native.Value{native.NewInteger(1)}) // natural kind: json
	if _, err := emitAutoHandler([]native.Value{data, past}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("emit_auto's options past the bound: %v; want the refusal", err)
	}
}

// emit <kind> and the natural emit of a value nested past the bound raise
// the encoder's refusal as it is, not as an emit_error: the value is not
// one the format cannot write. A flex map that holds itself is such a
// value; before the count, its encoder never returned.
func TestEmitDataDepth(t *testing.T) {
	r := mcovReg(t)
	om := native.NewOrderedMap()
	self := native.NewFlexMap(om)
	om.Set("self", self)
	empty := native.NewMap(native.NewOrderedMap())
	enc := map[string]func(native.Value, map[string]any) (string, error){}
	for _, k := range native.EmitKinds() {
		enc[k.Name] = k.Encode
	}
	h := emitKindHandler("json", enc["json"])
	for name, run := range map[string]func() ([]native.Value, error){
		"emit json":    func() ([]native.Value, error) { return h([]native.Value{self, empty}, nil, nil, r) },
		"natural emit": func() ([]native.Value, error) { return emitAutoHandler([]native.Value{self, empty}, nil, nil, r) },
	} {
		_, err := run()
		if be, ok := err.(*native.BoruError); !ok || !core.IsValueTooDeep(be) {
			t.Errorf("%s of a flex map that holds itself: %v; want the refusal, unwrapped", name, err)
		}
	}
	// A value the format cannot write keeps the encoder's own error.
	ini := emitKindHandler("ini", enc["ini"])
	if _, err := ini([]native.Value{native.NewInteger(1), empty}, nil, nil, r); err == nil || core.IsValueTooDeep(err) ||
		!strings.Contains(err.Error(), "emit_unsupported") {
		t.Errorf("emit ini 1: %v; want emit_unsupported", err)
	}
}
