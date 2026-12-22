package io

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

func TestValueToJsonicNone(t *testing.T) {
	v := core.NewTypeLiteral(core.TNone)
	s, _ := valueToJsonic(v)
	if s != "null" {
		t.Errorf("expected null, got %s", s)
	}
}

func TestValueToJsonicAtom(t *testing.T) {
	v := core.NewAtom("test")
	s, _ := valueToJsonic(v)
	if s != `"test"` {
		t.Errorf("expected quoted test, got %s", s)
	}
}

func TestValueToJsonicListCov(t *testing.T) {
	v := core.NewList([]core.Value{core.NewInteger(1), core.NewString("two")})
	s, _ := valueToJsonic(v)
	if !strings.Contains(s, "1") || !strings.Contains(s, `"two"`) {
		t.Errorf("expected list encoding, got %s", s)
	}
}

func TestValueToJsonicMapCov(t *testing.T) {
	om := core.NewOrderedMap()
	om.Set("key", core.NewInteger(42))
	v := core.NewMap(om)
	s, _ := valueToJsonic(v)
	if !strings.Contains(s, "key") || !strings.Contains(s, "42") {
		t.Errorf("expected map encoding, got %s", s)
	}
}

func TestValueToJsonicFloat(t *testing.T) {
	v := core.NewFloat(3.14)
	s, _ := valueToJsonic(v)
	if s != "3.14" {
		t.Errorf("expected 3.14, got %s", s)
	}
}

func TestValueToJsonicBoolean(t *testing.T) {
	if s, err := valueToJsonic(core.NewBoolean(true)); err != nil || s != "true" {
		t.Error("expected true")
	}
	if s, err := valueToJsonic(core.NewBoolean(false)); err != nil || s != "false" {
		t.Error("expected false")
	}
}
