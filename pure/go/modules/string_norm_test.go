package modules

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// The build with no normaliser has no normalize word, and documents and
// exemplifies none; the build with one has the word, its doc and its
// examples.
func TestStringNormalizeWord(t *testing.T) {
	has := func(natives []core.NativeFunc) bool {
		for _, n := range natives {
			if n.Name == "normalize" {
				return true
			}
		}
		return false
	}
	if has(StringModuleNatives(nil)) {
		t.Error("the build with no normaliser has normalize")
	}
	if !has(StringModuleNatives(testNorm)) {
		t.Error("the build with a normaliser has no normalize")
	}
	bare, with := StringUtil(), StringUtilWith(testNorm)
	if _, ok := bare.Docs["normalize"]; ok {
		t.Error("StringUtil documents normalize")
	}
	if _, ok := bare.Examples["normalize"]; ok {
		t.Error("StringUtil has examples of normalize")
	}
	if _, ok := with.Docs["normalize"]; !ok {
		t.Error("StringUtilWith documents no normalize")
	}
	if _, ok := with.Examples["normalize"]; !ok {
		t.Error("StringUtilWith has no examples of normalize")
	}
	if len(with.Docs) != len(bare.Docs)+1 || len(with.Examples) != len(bare.Examples)+1 {
		t.Errorf("the two builds' docs differ by more than normalize: %d and %d docs, %d and %d examples",
			len(bare.Docs), len(with.Docs), len(bare.Examples), len(with.Examples))
	}
}

// A build with no normaliser refuses a norm option that asks for
// normalisation — a form's name or true — naming the word and the option,
// and takes norm:false, which asks for none, as it takes no option.
func TestStringNormWithoutNormaliser(t *testing.T) {
	for _, c := range []struct{ word, call, plain string }{
		{"split", `split "," "a,b"`, `['a' 'b']`},
		{"trim", `trim " x "`, `'x'`},
		{"contains", `contains "b" "abc"`, `true`},
		{"indexof", `indexof "b" "abc"`, `1`},
		{"replace", `replace "b" "B" "abc"`, `'aBc'`},
		{"changecase", `changecase "AB"`, `'ab'`},
		{"match", `match "b" "abc"`, `{ok:true ms:[{m:'b' i:1 e:2}] fst:{m:'b' i:1 e:2} lst:{m:'b' i:1 e:2} n:1}`},
	} {
		for _, opt := range []string{`{norm:"nfc"}`, `{norm:true}`, `{norm:nfd/q}`, `{norm:"nfx"}`} {
			src := c.call + " " + opt
			got, err := soptRunWith(t, nil, src)
			be := soptBoruError(t, src, err, "string_option_error")
			if be == nil {
				t.Errorf("%s answered %s", src, got)
				continue
			}
			if !strings.Contains(be.Detail, c.word+`: option "norm" asks for Unicode normalisation`) {
				t.Errorf("%s: detail %q does not name the word and the option", src, be.Detail)
			}
			if !strings.Contains(be.Hint, "no Unicode normaliser") {
				t.Errorf("%s: hint %q does not say why", src, be.Hint)
			}
		}
		src := c.call + " {norm:false}"
		if got, err := soptRunWith(t, nil, src); err != nil || got != c.plain {
			t.Errorf("%s = %s (%v), want %s", src, got, err, c.plain)
		}
		// The same calls on the build with a normaliser answer.
		if got, err := soptRun(t, c.call+` {norm:"nfc"}`); err != nil || got != c.plain {
			t.Errorf("%s {norm:\"nfc\"} with a normaliser = %s (%v), want %s", c.call, got, err, c.plain)
		}
	}
	// The build with no normaliser reads no norm at all.
	bare := &stringWords{keys: strOptKeys(), enums: strOptEnums()}
	if o := bare.parse(covOpts(map[string]core.Value{"norm": core.NewString("nfd")})); o.normForm != "" {
		t.Errorf("a build with no normaliser read norm as %q", o.normForm)
	}
}

// Through import: pure's own boru:string-util exports no normalize, and
// refuses a norm option; a host that offers StringUtilWith's normalises
// with the normaliser it gave.
func TestStringUtilNormaliserThroughImport(t *testing.T) {
	r := moduleRegistry(t, StringUtil())
	desc, err := pure.NativeResolver(StringUtil())("string-util", r)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := desc.Exports["StringUtil"].Get("normalize"); ok {
		t.Error("the build with no normaliser exports normalize")
	}
	if _, ok := desc.Exports["StringUtil"].Get("split"); !ok {
		t.Error("the build with no normaliser exports no split")
	}
	if out, err := runSrc(t, r, `StringUtil.split "," "a,b" {norm:"nfc"}`); err == nil {
		t.Errorf("a norm option answered %v on the build with no normaliser", out)
	}
	with := StringUtilWith(testNorm)
	r = testRegistry(t)
	r.Modules.Resolver = pure.NativeResolver(with)
	if err := installExports(r, with); err != nil {
		t.Fatal(err)
	}
	out, err := runSrc(t, r, "StringUtil.normalize \"e\u0301\"")
	if err != nil || len(out) != 1 {
		t.Fatalf("StringUtil.normalize with a normaliser: %v, %v", out, err)
	}
	if got, _ := out[0].AsConcreteString(); got != "\u00e9" {
		t.Errorf("StringUtil.normalize = %q, want the composed form", got)
	}
}
