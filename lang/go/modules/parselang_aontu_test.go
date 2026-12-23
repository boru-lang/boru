package modules

// The aontu parse kind is the language's own (parselang_aontu.go): the
// format family's boru:parselang takes it as a host kind
// (fmtmods.ParseLangWith). Its decodes and its include refusal are tested
// through the language in lang/go/test (parselang_aontu_test.go,
// parselang_aontu_include_test.go), and the include guard in praxis/go
// (aontu_include_test.go); these are its page, the kind reaching the
// language, where its decoder reads an include, and its handler's arms a
// program cannot reach.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
)

func TestAontuKind(t *testing.T) {
	k := aontuKind()
	if k.Spec.Name != "aontu" || !k.Spec.Pure || k.Spec.Handler == nil {
		t.Errorf("the aontu kind: name %q, pure %v, handler set %v", k.Spec.Name, k.Spec.Pure, k.Spec.Handler != nil)
	}
	if len(k.Spec.Returns) != 1 || !k.Spec.Returns[0].Equal(native.TAny) {
		t.Errorf("the aontu kind returns %v, want [Any]", k.Spec.Returns)
	}
	if !strings.HasPrefix(k.Doc, "Built-in aontu parser: `parse aontu <text>`") {
		t.Errorf("the aontu kind's summary: %q", k.Doc)
	}
	if len(k.Examples) != 1 || k.Examples[0] != `parse aontu 'a: 1'` {
		t.Errorf("the aontu kind's examples: %q", k.Examples)
	}
}

// The language's boru:parselang offers aontu after the tabnas kinds, and
// `parse aontu` answers through it.
func TestAontuKindReachesTheLanguage(t *testing.T) {
	r := pcovReg(t)
	run := func(src string) string {
		t.Helper()
		vals, err := parser.Parse(src)
		if err != nil {
			t.Fatalf("parse %q: %v", src, err)
		}
		out, err := native.NewTop(r).Run(vals)
		if err != nil || len(out) != 1 {
			t.Fatalf("run %q = %v, %v; want one value", src, out, err)
		}
		return core.Canon(out)
	}
	if kinds := run(`import "boru:parselang" ParseLang.kinds`); !strings.HasSuffix(kinds, " aontu/q]") {
		t.Errorf("ParseLang.kinds = %s, want aontu last", kinds)
	}
	if got := run(`parse aontu 'a: 1'`); got != "{a:1}" {
		t.Errorf("parse aontu 'a: 1' = %s, want {a:1}", got)
	}
}

// The decoder reads a relative include against the process's working
// directory, as the default file operations read a relative path: found
// from the directory that holds it, and not from another. (boru:model reads
// one against the model's own directory instead; praxis/sdk/go/model.)
func TestAontuParseIncludeAgainstTheWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "inc.aontu"), []byte("b: 2"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	out, err := aontuParse(`x: @"inc.aontu"`, nil)
	if err != nil {
		t.Fatalf("the include from its directory: %v", err)
	}
	m, _ := out.(map[string]any)
	x, _ := m["x"].(map[string]any)
	if fmt.Sprint(x["b"]) != "2" {
		t.Errorf("the include from its directory: x = %#v", m["x"])
	}
	t.Chdir(t.TempDir())
	if _, err := aontuParse(`x: @"inc.aontu"`, nil); err == nil {
		t.Error("the include was found from a directory that does not hold it")
	}
}

// A source the framework could not resolve to a string is refused with
// parse_error (the framework resolves it first, so only a direct call
// reaches the arm).
func TestAontuHandlerSrcError(t *testing.T) {
	r := mcovReg(t)
	_, err := aontuKind().Spec.Handler([]native.Value{native.NewTypeLiteral(native.TString), s7bMap()}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "aontu: src:") {
		t.Errorf("a type literal as the source: %v; want parse_error", err)
	}
}

// aontu's options, and the conversion of its output, refuse a value nested
// past core.MaxValueDepth with `evaluation_limit`, and the refusal goes up
// as it is (NUR535). The output's refusal is seamed: aontu refuses a
// document nested past 1,998 levels itself.
func TestAontuOptionsAndOutputDepth(t *testing.T) {
	r := mcovReg(t)
	h := aontuKind().Spec.Handler
	v := native.NewInteger(1)
	for i := 0; i < core.MaxValueDepth; i++ {
		v = native.NewList([]native.Value{v})
	}
	om := native.NewOrderedMap()
	om.Set("k", v)
	past := native.NewMap(om)
	if _, err := h([]native.Value{native.NewString("a:1"), past}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("aontu's options past the bound: %v; want the refusal", err)
	}

	saved := aontuConvert
	t.Cleanup(func() { aontuConvert = saved })
	aontuConvert = func(any, string) (native.Value, error) { return native.Value{}, core.ValueTooDeep("parse_aontu") }
	if _, err := h([]native.Value{native.NewString("a:1"), s7bMap()}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("aontu's output past the bound: %v; want the refusal", err)
	}
	aontuConvert = saved
	if out, err := h([]native.Value{native.NewString("a:1"), s7bMap()}, nil, nil, r); err != nil || len(out) != 1 {
		t.Errorf("aontu a:1 = %v, %v", out, err)
	}
}
