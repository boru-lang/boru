package io

import (
	"os"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	capabilities "github.com/boru-lang/boru/praxis/go/capabilities"
)

// endlessDirOps is a file system with no bottom: every path is a directory
// that holds one more, and making one costs nothing.
type endlessDirOps struct{ *capabilities.MemFileOps }

func (endlessDirOps) Stat(string, bool) (capabilities.FileInfo, error) {
	return capabilities.FileInfo{Name: "d", IsDir: true, UID: -1, GID: -1}, nil
}

func (endlessDirOps) ReadDir(string) ([]capabilities.FileInfo, error) {
	return []capabilities.FileInfo{{Name: "d", IsDir: true, UID: -1, GID: -1}}, nil
}

func (endlessDirOps) MkdirAll(string, os.FileMode) error { return nil }

// depthJSONText is the JSON text of 1 inside levels arrays.
func depthJSONText(levels int) string {
	return strings.Repeat("[", levels) + "1" + strings.Repeat("]", levels)
}

// selfMap is a flex map that holds itself under "self".
func selfMap() core.Value {
	om := core.NewOrderedMap()
	om.Set("a", core.NewInteger(1))
	m := core.NewFlexMap(om)
	om.Set("self", m)
	return m
}

// refusedWith runs f and reports whether it raised the refusal, counted
// once.
func refusedWith(f func() error) bool {
	var err error
	return refusedOnce(func() { err = f() }) && core.IsValueTooDeep(err)
}

// depthMapOf is the map {k: v}.
func depthMapOf(v core.Value) core.Value {
	m := core.NewOrderedMap()
	m.Set("k", v)
	return core.NewMap(m)
}

func setupMemFSForIO(t *testing.T, r *core.Registry) *capabilities.MemFileOps {
	t.Helper()
	mem := capabilities.NewMem()
	if err := r.Capabilities.Set(praxis.CapMemFileOps, capabilities.FileOps(mem)); err != nil {
		t.Fatalf("set capability: %v", err)
	}
	e := core.New(r)
	_, err := e.Run([]core.Value{
		core.NewWord("context"), core.NewWord("dot"), core.NewWord("__sys"),
		core.NewWord("dot"), core.NewWord("fs"),
		core.NewWord("set"), core.NewWord("mem"), core.NewBoolean(true),
	})
	if err != nil {
		t.Fatalf("enable mem fs: %v", err)
	}
	return mem
}

// refusedOnce reports whether f raised exactly one value-depth refusal.
func refusedOnce(f func()) bool {
	before := core.ValueDepthRefusals()
	f()
	return core.ValueDepthRefusals()-before == 1
}
