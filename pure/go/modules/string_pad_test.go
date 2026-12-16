package modules

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// pad pads a value that is not a string by its text — the text concat
// joins it by (padText) — as the string form pads a string: the width
// counts characters, and a negative width or one past the string words'
// cap is refused. Given no width it pads to padDefaultWidth.
func TestPadText(t *testing.T) {
	r := moduleRegistry(t, StringUtil())
	for _, c := range []struct{ src, want string }{
		{`StringUtil.pad 6 42`, "42    "},
		{`StringUtil.pad 2 42`, "42"},
		{`StringUtil.pad 4 9007199254740993`, "9007199254740993"},
		{`StringUtil.pad 6 1.5`, "1.5   "},
		{`StringUtil.pad 6 true`, "true  "},
		{`StringUtil.pad 8 foo/q`, "foo     "},
		// A list and a map are spelled as boru spells them, in their order.
		{`StringUtil.pad 10 [1 2]`, "[1 2]     "},
		{`StringUtil.pad 12 {b:1 a:'x'}`, "{b:1 a:'x'} "},
		{`StringUtil.pad 6 [1 none]`, "[1 none]"},
		// none is the empty text, as concat joins it.
		{`StringUtil.pad 4 none`, "    "},
		{`StringUtil.pad 3`, "3" + strings.Repeat(" ", padDefaultWidth-1)},
	} {
		out, err := runSrc(t, r, c.src)
		if err != nil || len(out) != 1 {
			t.Errorf("%s: %v, %v", c.src, out, err)
			continue
		}
		if got, _ := out[0].AsConcreteString(); got != c.want {
			t.Errorf("%s = %q, want %q", c.src, got, c.want)
		}
	}
	for _, src := range []string{`StringUtil.pad -6 42`, `StringUtil.pad 1000000000 42`} {
		if out, err := runSrc(t, r, src); err == nil {
			t.Errorf("%s = %v, want the width refused", src, out)
		}
	}
}

// A width that is no concrete Integer is an error, not a zero width;
// dispatch never hands the handler one, a direct call can.
func TestPadTextWidthNotConcrete(t *testing.T) {
	if _, err := padTextHandler([]core.Value{core.NewTypeLiteral(core.TInteger), core.NewInteger(1)}, nil, nil, nil); err == nil {
		t.Error("a width that is no concrete Integer: answered, want an error")
	}
}

// pad reads a value a level at a time: a value that ends at the bound is
// padded; one a level past it, and a list that holds itself, are refused,
// the refusal counted once.
func TestPadTextDepth(t *testing.T) {
	for name, run := range map[string]func(core.Value) ([]core.Value, error){
		"pad with a width": func(v core.Value) ([]core.Value, error) {
			return padTextHandler([]core.Value{core.NewInteger(2), v}, nil, nil, nil)
		},
		"pad": func(v core.Value) ([]core.Value, error) {
			return padDefaultHandler([]core.Value{v}, nil, nil, nil)
		},
	} {
		if _, err := run(depthNestList(core.MaxValueDepth)); err != nil {
			t.Errorf("%s of a value that ends at the bound: %v", name, err)
		}
		for what, v := range map[string]core.Value{
			"a value a level past the bound": depthNestList(core.MaxValueDepth + 1),
			"a list that holds itself":       depthSelfList(),
		} {
			before := core.ValueDepthRefusals()
			_, err := run(v)
			refusedOnce(t, name+" of "+what, err, before)
		}
	}
}
