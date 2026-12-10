package native

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// A write copies the value it stores: into a flex container a plain value is
// copied in (core.AdoptIntoFlex), and into a plain one any flex inside is
// copied out (core.AdoptIntoNode). A value nested past the depth bound is
// refused there as every walk refuses it — evaluation_limit, naming the word
// (pure.CopyRefusal; lang/spec/edge-containers-2.tsv) — and one at the bound
// is stored.
func TestTheWritesRefuseAValuePastTheBound(t *testing.T) {
	r := w9Reg(t)
	key, zero := core.NewString("k"), core.NewInteger(0)
	writes := []struct {
		name, word string
		run        func(v Value) ([]Value, error)
	}{
		{"push into a list", "push", func(v Value) ([]Value, error) {
			return pushHandler([]Value{v, core.NewList(nil)}, nil, nil, r)
		}},
		{"unshift into a list", "unshift", func(v Value) ([]Value, error) {
			return unshiftHandler([]Value{v, core.NewList(nil)}, nil, nil, r)
		}},
		{"push into a flex list", "push", func(v Value) ([]Value, error) {
			return pushFlexHandler([]Value{v, core.NewFlexList(nil)}, nil, nil, r)
		}},
		{"unshift into a flex list", "unshift", func(v Value) ([]Value, error) {
			return unshiftFlexHandler([]Value{v, core.NewFlexList(nil)}, nil, nil, r)
		}},
		{"set into a map", "set", func(v Value) ([]Value, error) {
			return setMapHandler([]Value{key, v, core.NewMap(core.NewOrderedMap())}, nil, nil, r)
		}},
		{"set into a list", "set", func(v Value) ([]Value, error) {
			return setListHandler([]Value{zero, v, core.NewList([]Value{zero})}, nil, nil, r)
		}},
		{"set into a flex map", "set", func(v Value) ([]Value, error) {
			return setFlexMapHandler([]Value{key, v, core.NewFlexMap(core.NewOrderedMap())}, nil, nil, r)
		}},
		{"set into a flex list", "set", func(v Value) ([]Value, error) {
			return setFlexListHandler([]Value{zero, v, core.NewFlexList([]Value{zero})}, nil, nil, r)
		}},
	}
	at, past := depthList(core.MaxValueDepth), depthList(core.MaxValueDepth+1)
	for _, w := range writes {
		if out, err := w.run(at); err != nil || len(out) != 1 {
			t.Errorf("%s at the bound: %v, %v; want the container", w.name, out, err)
		}
		out, err := w.run(past)
		var be *core.BoruError
		if !core.IsValueTooDeep(err) || !errors.As(err, &be) || be.Src != w.word {
			t.Errorf("%s one past the bound: %v, %v; want evaluation_limit naming %s", w.name, out, err, w.word)
		}
	}
}
