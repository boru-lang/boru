package pure

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// pure's own tests of inspect and canon (inspect.go), on opsReg: a type is
// named with defType and a binding pushed on the registry's def stack, as
// `def` would leave them, since the base language's def is not here. The
// whole-language tests stay in lang (lang/go/test/type_inspect_test.go).

// rendered runs src on r and answers the one value it leaves, rendered.
func rendered(t *testing.T, r *core.Registry, src string) string {
	t.Helper()
	out, err := runSrc(t, r, src)
	if err != nil || len(out) != 1 {
		t.Fatalf("%s = %v, %v; want one value", src, out, err)
	}
	return out[0].String()
}

func TestCanonWritesSourceThatReadsBack(t *testing.T) {
	r := opsReg(t)
	for src, want := range map[string]string{
		"canon 5":             "5",
		"canon 'a b'":         "'a b'",
		"canon [1 'x' {a:2}]": "[1 'x' {a:2}]",
		"canon (1 add 2)":     "3",
	} {
		out, err := runSrc(t, r, src)
		if err != nil || len(out) != 1 {
			t.Fatalf("%s = %v, %v", src, out, err)
		}
		got, _ := out[0].AsConcreteString()
		if got != want {
			t.Errorf("%s = %q, want %q", src, got, want)
		}
		// The answer is source: it parses, and reads back as the value.
		if _, err := parser.Parse(got); err != nil {
			t.Errorf("%s answered %q, which does not parse: %v", src, got, err)
		}
	}

	// A value nested past the bound has no source form: canon refuses it
	// rather than answer a truncated spelling.
	if _, err := canonHandler([]core.Value{depthList(core.MaxValueDepth + 1)}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("canon of a too-deep value = %v, want the too-deep refusal", err)
	}
}

func TestInspectResolvesANameInOrder(t *testing.T) {
	r := opsReg(t)
	defType(t, r, "Pos", "Integer gt 0")
	r.Defs.Push("Alias", core.NewTypeLiteral(core.TString))
	r.Defs.Push("n", core.NewInteger(99))
	r.Defs.Push("f", fnOf(t, []*core.Type{core.TInteger}, []*core.Type{core.TInteger}, "1"))
	r.RegisterNativeFunc(core.NativeFunc{
		Name: "twice",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TInteger},
			Returns:    []*core.Type{core.TInteger},
			Impl:       &core.BoruImpl{Body: mustParse(t, "2 mul")},
			BarrierPos: -1,
		}},
	})

	for src, want := range map[string]string{
		// A named type: the type stack is asked first.
		"inspect Pos": "{name:'Pos' type:'Type' struct:'Integer' kind:dependent_scalar leaf:'Integer' lo:{kind:'gt' value:0}}",
		// A type value bound on the def stack is a type too.
		"inspect Alias": "{name:'Alias' type:'Type' struct:'String' kind:literal}",
		// A builtin type the parser does not know as a literal.
		"inspect Integer": "{name:'Integer' type:'Type' struct:'Integer' kind:literal}",
		// A plain bound value: its type and the value itself.
		"inspect n": "{name:'n' kind:defined type:'Integer' value:99 signatures:[]}",
		// A function is a word, not a type: its signatures. A signature
		// with a body brings the synthetic no-argument fallback its word
		// dispatches through, and makes the word defined.
		"inspect f":     "{name:'f' type:'Function' kind:defined signatures:[{args:['Integer'] returns:['Integer']} {args:[] returns:[]}]}",
		"inspect twice": "{name:'twice' type:'Function' kind:defined signatures:[{args:['Integer'] returns:['Integer']} {args:[] returns:[]}]}",
		// A word whose signatures have no body is native.
		"inspect canon": "{name:'canon' type:'Function' kind:native signatures:[{args:['Any'] returns:['String']}]}",
		// A name nothing binds.
		"inspect nosuch": "{name:'nosuch' kind:unknown signatures:[]}",
	} {
		if got := rendered(t, r, src); got != want {
			t.Errorf("%s =\n  %s\nwant\n  %s", src, got, want)
		}
	}

	// A native's returns come from the inference table where it knows the
	// word: inspect's own Map, not its declared Inspect type.
	if got := rendered(t, r, "inspect inspect"); got != "{name:'inspect' type:'Function' kind:native signatures:[{args:['Atom'] returns:['Node/Map']} {args:['Any'] returns:['Node/Map']}]}" {
		t.Errorf("inspect inspect = %s", got)
	}
}

func TestInspectEachKindOfType(t *testing.T) {
	r := opsReg(t)
	for src, want := range map[string]string{
		// A concrete value reports its own type, and no struct.
		"inspect 5": "{type:'Integer' kind:literal}",
		// A record type built by refine.
		"inspect (refine Record [a:Integer])": "{type:'Type' struct:'Map' kind:record fields:{a:'Integer'}}",
		// Dependent scalars: a lower bound, an upper bound, and both.
		"inspect (Integer gt 10)":        "{type:'Type' struct:'Integer' kind:dependent_scalar leaf:'Integer' lo:{kind:'gt' value:10}}",
		"inspect (Integer lt 3)":         "{type:'Type' struct:'Integer' kind:dependent_scalar leaf:'Integer' hi:{kind:'lt' value:3}}",
		"inspect (Integer between 5 20)": "{type:'Type' struct:'Integer' kind:dependent_scalar leaf:'Integer' lo:{kind:'gte' value:5} hi:{kind:'lte' value:20}}",
	} {
		if got := rendered(t, r, src); got != want {
			t.Errorf("%s =\n  %s\nwant\n  %s", src, got, want)
		}
	}

	// A function shape: each signature's parameter and return types.
	out, err := inspectTypeHandler([]core.Value{floatShape()}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("inspect of a function shape = %v, %v", out, err)
	}
	if got, want := out[0].String(), "{type:'Type' struct:'FunctionSignature' kind:function_shape signatures:[{params:['Self'] returns:['Float']}]}"; got != want {
		t.Errorf("inspect of a function shape =\n  %s\nwant\n  %s", got, want)
	}
}

// mustParse parses src, or fails the test.
func mustParse(t *testing.T, src string) []core.Value {
	t.Helper()
	program, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	return program
}
