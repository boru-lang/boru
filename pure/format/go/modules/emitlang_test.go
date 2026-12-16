package modules

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	format "github.com/boru-lang/boru/pure/format/go"
)

const emitImp = `import "boru:emitlang"  `

// binding is a name a case binds from Go before its program runs, as
// `def name …` does on the whole language: fn binds the function `fn src`
// builds, and otherwise the name holds the one value src answers.
type binding struct {
	name, src string
	fn        bool
}

// runBound runs src on a fresh test registry after binding each of binds.
func runBound(t *testing.T, binds []binding, src string) (string, error) {
	t.Helper()
	r := testRegistry(t)
	for _, b := range binds {
		if b.fn {
			bindFn(t, r, b.name, b.src)
		} else {
			bindValue(t, r, b.name, b.src)
		}
	}
	return runOn(t, r, src)
}

// TestEmitBuiltins pins the canonical walk-based emitters end-to-end through
// the `emit` word: auto json, explicit kinds, opts, and the desugared form.
func TestEmitBuiltins(t *testing.T) {
	cases := []struct {
		binds     []binding
		src, want string
	}{
		// auto (natural format)
		{nil, emitImp + `emit {a:1 b:[2 3]}`, `'{"a":1,"b":[2,3]}'`},
		{nil, emitImp + `emit [1 2 3]`, `'[1,2,3]'`},
		{nil, emitImp + `emit "hi"`, `'"hi"'`},
		// explicit json + opts
		{nil, emitImp + `emit json {a:1}`, `'{"a":1}'`},
		{nil, emitImp + `emit json {pretty:true} {a:1}`, "'{\\n  \"a\": 1\\n}'"},
		// jsonic bare keys
		{nil, emitImp + `emit jsonic {a:1}`, `'{a:1}'`},
		// yaml block
		{nil, emitImp + `emit yaml {a:1}`, `'a: 1'`},
		// csv list of records
		{nil, emitImp + `emit csv [{a:1 b:2}]`, `'a,b\n1,2\n'`},
		// toml / ini map shapes
		{nil, emitImp + `emit toml {server:{host:"x"}}`, `'[server]\nhost = "x"'`},
		{nil, emitImp + `emit ini {db:{user:"a"}}`, `'[db]\nuser=a'`},
		// xml round-trip
		{nil, emitImp + `emit xml <r><c>1</c></r>`, `'<r><c>1</c></r>'`},
		// desugared standard call is equivalent
		{nil, emitImp + `EmitLang.emit_json {a:1} {} end`, `'{"a":1}'`},
		// bare variable evaluates as data, not a kind
		{[]binding{{name: "m", src: `{a:1}`}}, emitImp + `emit m`, `'{"a":1}'`},
		// an opts map held in a variable is opts, not a kind attempt
		{[]binding{{name: "o", src: `{pretty:true}`}}, emitImp + `emit o {a:1}`, "'{\\n  \"a\": 1\\n}'"},
		// a negative indent is clamped to 0 rather than panicking
		{nil, emitImp + `emit json {indent:-1} {a:1}`, "'{\\n\"a\": 1\\n}'"},
		// a non-bare TOML key is quoted so it round-trips
		{nil, emitImp + `emit toml {"a b":1}`, `'"a b" = 1'`},
	}
	for _, c := range cases {
		got, err := runBound(t, c.binds, c.src)
		if err != nil {
			t.Errorf("%s: unexpected error: %v", c.src, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.src, got, c.want)
		}
	}
}

// TestEmitNegatives pins the error contract: unknown kinds, unsupported
// shapes, the register tombstone, and the value-form signature contract —
// the negative half of the test discipline.
func TestEmitNegatives(t *testing.T) {
	cases := []struct {
		binds         []binding
		src, wantCode string
	}{
		{nil, emitImp + `emit nope {a:1}`, "emit_unknown_lang"},
		{nil, `emit json {a:1}`, "emit_unknown_lang"}, // no import → kind unknown
		{nil, emitImp + `emit toml [1 2]`, "emit_unsupported"},
		{nil, emitImp + `emit xml {a:1}`, "emit_unsupported"},
		{nil, emitImp + `emit ini {a:{b:{c:1}}}`, "emit_unsupported"},
		// csv/tsv require a tabular shape — a bare Map or scalar is rejected
		{nil, emitImp + `emit csv {a:1}`, "emit_unsupported"},
		{nil, emitImp + `emit csv 1`, "emit_unsupported"},
		// toml cannot represent None (no null) — it errors, never corrupts
		{nil, emitImp + `emit toml {a:None}`, "emit_unsupported"},
		// the registration surface is a TOMBSTONE — with and without legacy args
		{nil, emitImp + `EmitLang.register`, "emit_registry_frozen"},
		{[]binding{{name: "upfn", src: `[[value:Any opts:Map] [String] ["x"]]`, fn: true}},
			emitImp + `EmitLang.register up upfn`, "emit_registry_frozen"},
		// the value-form contract: the value parameter must be Any (an emitter
		// must accept every value), and the return type must be String
		{[]binding{{name: "shorty", src: `[[a:Integer] [Integer] [a]]`, fn: true}},
			emitImp + `emit shorty {a:1}`, "emit_bad_signature"},
		{[]binding{{name: "narrow", src: `[[value:Integer opts:Map] [String] ["x"]]`, fn: true}},
			emitImp + `emit narrow {a:1}`, "emit_bad_signature"},
		{[]binding{{name: "numret", src: `[[value:Any opts:Map] [Integer] [1]]`, fn: true}},
			emitImp + `emit numret {a:1}`, "emit_bad_signature"},
		{[]binding{{name: "wrongopts", src: `[[value:Any opts:Integer] [String] ["x"]]`, fn: true}},
			emitImp + `emit wrongopts {a:1}`, "emit_bad_signature"},
	}
	for _, c := range cases {
		_, err := runBound(t, c.binds, c.src)
		if err == nil {
			t.Errorf("%s: expected error %q, got none", c.src, c.wantCode)
			continue
		}
		if !strings.Contains(err.Error(), c.wantCode) {
			t.Errorf("%s: error %q does not contain %q", c.src, err.Error(), c.wantCode)
		}
	}
}

// TestEmitOptsSchemaTypoRejected pins the G6 options-typo fix: the built-in
// emit kinds declare an Options schema on their opts slot (EmitOptsSchema),
// so a CONCRETE opts map with an unknown key — or a known key with the wrong
// value type — is a hard dispatch rejection instead of a silently ignored
// option. The negative half pins what must stay ACCEPTED: every real key, a
// map with "options-looking" keys in the DATA slot, and custom emitters
// (host- or boru-built), whose key sets are their own.
func TestEmitOptsSchemaTypoRejected(t *testing.T) {
	rejected := []string{
		// the motivating shape: a typo'd key silently emitted compact JSON
		emitImp + `emit json {prety:true} {a:1}`,
		// the auto (kind-less) form carries the union schema
		emitImp + `emit {prety:true} {a:1}`,
		// a kind that reads NO keys rejects every key
		emitImp + `emit tsv {pretty:true} [{a:1}]`,
		emitImp + `emit toml {pretty:true} {a:1}`,
		// a key another kind owns is still unknown here
		emitImp + `emit csv {pretty:true} [{a:1}]`,
		emitImp + `emit xml {indent:2} <r>1</r>`,
		// a known key with the wrong value type
		emitImp + `emit json {indent:"x"} {a:1}`,
		emitImp + `emit json {pretty:1} {a:1}`,
	}
	for _, src := range rejected {
		if got, err := runEmitTop(t, testRegistry(t), src); err == nil {
			t.Errorf("%s: expected a dispatch rejection, got %q", src, got)
		} else if !strings.Contains(err.Error(), "uncalled_function") &&
			!strings.Contains(err.Error(), "signature") {
			t.Errorf("%s: error %q is not a dispatch rejection", src, err.Error())
		}
	}

	accepted := []struct {
		binds     []binding
		src, want string
	}{
		// every real key still dispatches (pretty/indent pinned in
		// TestEmitBuiltins; separation here) — and indent tolerates a Float,
		// mirroring optIndent's int64/float64 tolerance
		{nil, emitImp + `emit csv {separation:";"} [{a:1 b:2}]`, `'a;b\n1;2\n'`},
		{nil, emitImp + `emit json {indent:1.0} {a:1}`, "'{\\n \"a\": 1\\n}'"},
		// {prety:…} in the DATA slot is plain data, never options
		{nil, emitImp + `emit json {prety:true}`, `'{"prety":true}'`},
		// a bound emitter value owns its key set — arbitrary keys pass
		{[]binding{{name: "up", src: `[[value:Any opts:Map] [String] ["UP"]]`, fn: true}},
			emitImp + `emit up {whatever:1} {a:1}`, `'UP'`},
	}
	for _, c := range accepted {
		got, err := runBound(t, c.binds, c.src)
		if err != nil {
			t.Errorf("%s: unexpected error: %v", c.src, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.src, got, c.want)
		}
	}
}

// TestEmitHostEmitterOptsUnchecked pins that a Go value-form emitter
// (NewEmitLangFn) keeps a plain-Map opts slot: its key set belongs to the
// host handler, so arbitrary keys must dispatch. The binding needs NO
// import — the value form is import-free.
func TestEmitHostEmitterOptsUnchecked(t *testing.T) {
	r := testRegistry(t)
	v, err := NewEmitLangFn(EmitLangSpec{
		Name: "hostfmt",
		Handler: func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			opts, _ := format.OptsToMap(args[1], "emit_hostfmt")
			if _, ok := opts["custom"]; ok {
				return []core.Value{core.NewString("CUSTOM")}, nil
			}
			return []core.Value{core.NewString("PLAIN")}, nil
		},
	})
	if err != nil {
		t.Fatalf("NewEmitLangFn: %v", err)
	}
	core.InstallDef(r, "hostfmt", v)
	got, err := runOn(t, r, `emit hostfmt {custom:1} {a:1}`)
	if err != nil {
		t.Fatalf("host emitter with custom opts key must dispatch: %v", err)
	}
	if got != `'CUSTOM'` {
		t.Fatalf("got %q, want 'CUSTOM'", got)
	}
	if got, err := runOn(t, r, `emit hostfmt {a:1}`); err != nil || got != `'PLAIN'` {
		t.Fatalf("host emitter without the custom key = %q (%v), want 'PLAIN'", got, err)
	}
}

// TestEmitRegisterRoundTrip pins a bound custom emitter used through
// `emit <name>`.
func TestEmitRegisterRoundTrip(t *testing.T) {
	got, err := runBound(t, []binding{{name: "up", src: `[[value:Any opts:Map] [String] ["UP"]]`, fn: true}},
		emitImp+`emit up {a:1}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != `'UP'` {
		t.Fatalf("got %q, want 'UP'", got)
	}
}

// TestEmitKindsOrder pins EmitLang.kinds to the fixed EmitKinds() order.
func TestEmitKindsOrder(t *testing.T) {
	got, err := runEmit(t, emitImp+`EmitLang.kinds`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "[json/q jsonic/q yaml/q csv/q tsv/q toml/q ini/q xml/q]"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
