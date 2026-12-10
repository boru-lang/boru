package pure

import (
	"errors"
	"fmt"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// A word that deep-copies a value — flex, node, append, set, push and
// unshift (listops_test.go) — refuses a value nested past the depth bound as
// every word that walks one does: evaluation_limit, naming the word
// (lang/spec/edge-containers-2.tsv). Any other failure of the copy keeps the
// word's own code.

func TestCopyRefusalKeepsTheDepthRefusal(t *testing.T) {
	r := opsReg(t)
	for name, err := range map[string]error{
		"the refusal":         core.ValueTooDeep(""),
		"the refusal wrapped": fmt.Errorf("copy: %w", core.ValueTooDeep("")),
	} {
		got := CopyRefusal(r, err, "flex_error", "flex")
		var be *core.BoruError
		if !core.IsValueTooDeep(got) || !errors.As(got, &be) || be.Src != "flex" {
			t.Errorf("%s: CopyRefusal = %v, want evaluation_limit naming flex", name, got)
		}
	}
	got := CopyRefusal(r, errors.New("flex: cannot make a flex copy of 5"), "flex_error", "flex")
	var be *core.BoruError
	if core.IsValueTooDeep(got) || !errors.As(got, &be) || be.Code != "flex_error" || be.Src != "flex" ||
		be.Detail != "flex: cannot make a flex copy of 5" {
		t.Errorf("another failure: CopyRefusal = %v, want flex_error naming flex", got)
	}
}

func TestTheCopyWordsRefuseAValuePastTheBound(t *testing.T) {
	r := opsReg(t)
	bound := core.MaxValueDepth
	text := core.NewString("t")
	node := func(v core.Value) error {
		_, err := nodeHandler([]core.Value{v}, nil, nil, r)
		return err
	}
	cases := []struct {
		name     string
		past, at core.Value
		run      func(core.Value) error
	}{
		{"flex", depthList(bound + 1), depthList(bound), func(v core.Value) error {
			_, err := flexHandler([]core.Value{v}, nil, nil, r)
			return err
		}},
		// The scan for a flex node inside meets the bound first...
		{"node", depthList(bound + 1), depthList(bound), node},
		// ...and over a flex list, which the scan stops at, the copy does:
		// a flex list holding a value at the bound is one level past it.
		{"node over a flex list", core.NewFlexList([]core.Value{depthList(bound)}),
			core.NewFlexList([]core.Value{depthList(bound - 1)}), node},
		{"append one element", depthList(bound + 1), depthList(bound), func(v core.Value) error {
			_, err := appendElemHandler([]core.Value{v, core.NewFlexList(nil)}, nil, nil, r)
			return err
		}},
		{"append a list's elements", core.NewList([]core.Value{depthList(bound + 1)}),
			core.NewList([]core.Value{depthList(bound)}), func(v core.Value) error {
				_, err := appendListHandler([]core.Value{v, core.NewFlexList(nil)}, nil, nil, r)
				return err
			}},
		{"append one child", xmlAround(bound+1, text), xmlAround(bound, text), func(v core.Value) error {
			_, err := appendXmlChildHandler([]core.Value{v, core.NewFlexXml("a", nil, nil)}, nil, nil, r)
			return err
		}},
		{"append a list's children", core.NewList([]core.Value{xmlAround(bound+1, text)}),
			core.NewList([]core.Value{xmlAround(bound, text)}), func(v core.Value) error {
				_, err := appendXmlListHandler([]core.Value{v, core.NewFlexXml("a", nil, nil)}, nil, nil, r)
				return err
			}},
	}
	for _, c := range cases {
		if !refusedWith(func() error { return c.run(c.past) }) {
			t.Errorf("%s: a value past the bound is not refused with evaluation_limit", c.name)
		}
		if err := c.run(c.at); err != nil {
			t.Errorf("%s: a value at the bound: %v", c.name, err)
		}
	}
}
