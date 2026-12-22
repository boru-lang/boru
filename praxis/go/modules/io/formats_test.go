package io

import (
	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"

	"testing"

	multisource "github.com/tabnas/multisource/go"

	"github.com/boru-lang/boru/praxis/go/capabilities"
	format "github.com/boru-lang/boru/pure/format/go"
)

// --- CSV format tests ---

// --- TSV format tests ---

// --- Multisource integration tests ---

func TestJsonicFormatMultisourceResolves(t *testing.T) {
	// Set up in-memory files for the resolver.
	mem := capabilities.NewMem()
	mem.Files["part.jsonic"] = []byte(`{x:1}`)

	f := &format.JsonicFormat{
		Resolver: MakeFileOpsResolver(mem),
	}

	// The @"part.jsonic" reference should be resolved and merged.
	result, err := f.Decode(`{@"part.jsonic", y:2}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 value, got %d", len(result))
	}
	m, _ := core.AsMap(result[0])
	xVal, ok := m.Get("x")
	if !ok {
		t.Fatal("expected key 'x' from resolved file")
	}
	_as14, _ := core.AsInteger(xVal)
	if _as14 != 1 {
		t.Errorf("x = %v, want 1", xVal)
	}
	yVal, ok := m.Get("y")
	if !ok {
		t.Fatal("expected key 'y'")
	}
	_as15, _ := core.AsInteger(yVal)
	if _as15 != 2 {
		t.Errorf("y = %v, want 2", yVal)
	}
}

func TestJsonicFormatMultisourceNested(t *testing.T) {
	// Test nested multisource: a.jsonic references b.jsonic.
	mem := capabilities.NewMem()
	mem.Files["b.jsonic"] = []byte(`{nested: true}`)
	mem.Files["a.jsonic"] = []byte(`{@"b.jsonic", top: 1}`)

	f := &format.JsonicFormat{
		Resolver: MakeFileOpsResolver(mem),
	}

	result, err := f.Decode(`{@"a.jsonic", outer: 99}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m, _ := core.AsMap(result[0])

	outerVal, ok := m.Get("outer")
	if !ok {
		t.Fatal("expected key 'outer'")
	}
	_as16, _ := core.AsInteger(outerVal)
	if _as16 != 99 {
		t.Errorf("outer = %v, want 99", outerVal)
	}

	topVal, ok := m.Get("top")
	if !ok {
		t.Fatal("expected key 'top' from a.jsonic")
	}
	_as17, _ := core.AsInteger(topVal)
	if _as17 != 1 {
		t.Errorf("top = %v, want 1", topVal)
	}

	nestedVal, ok := m.Get("nested")
	if !ok {
		t.Fatal("expected key 'nested' from b.jsonic")
	}
	_as18, _ := core.AsBoolean(nestedVal)
	if !_as18 {
		t.Errorf("nested = %v, want true", nestedVal)
	}
}

func TestMakeFileOpsResolverFindsFile(t *testing.T) {
	mem := capabilities.NewMem()
	mem.Files["data.jsonic"] = []byte(`{found:true}`)

	resolver := MakeFileOpsResolver(mem)
	spec := multisource.PathSpec{
		Full: "data.jsonic",
		Kind: "jsonic",
	}
	res := resolver(spec, nil, nil)
	if !res.Found {
		t.Fatal("expected resolver to find data.jsonic")
	}
	if res.Src != `{found:true}` {
		t.Errorf("got src %q, want {found:true}", res.Src)
	}
}

func TestMakeFileOpsResolverNotFound(t *testing.T) {
	mem := capabilities.NewMem()
	resolver := MakeFileOpsResolver(mem)
	spec := multisource.PathSpec{
		Full: "missing.jsonic",
		Kind: "jsonic",
	}
	res := resolver(spec, nil, nil)
	if res.Found {
		t.Fatal("expected resolver to NOT find missing.jsonic")
	}
}

func TestMakeFileOpsResolverImplicitExt(t *testing.T) {
	mem := capabilities.NewMem()
	mem.Files["config.jsonic"] = []byte(`{ok:true}`)

	resolver := MakeFileOpsResolver(mem)
	spec := multisource.PathSpec{
		Full: "config",
		Kind: "", // no extension → try implicit
	}
	opts := &multisource.MultiSourceOptions{
		ImplicitExt: []string{"jsonic", "json"},
	}
	res := resolver(spec, opts, nil)
	if !res.Found {
		t.Fatal("expected resolver to find config via implicit .jsonic ext")
	}
	if res.Kind != "jsonic" {
		t.Errorf("got kind %q, want %q", res.Kind, "jsonic")
	}
}

// TestRegistryJsonicFormatHoldsNoResolver pins that a registry's jsonic
// format holds no resolver, with a policy or without: a read gives it one
// over the reading registry's file access, for that read (readingFormat,
// NUR561), so nothing on the shared format table holds file access.
func TestRegistryJsonicFormatHoldsNoResolver(t *testing.T) {
	open, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	guarded, err := defaultRegistryWithPolicy(loadPolicy(t, "sandbox"))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []*core.Registry{open, guarded} {
		jf, ok := HostFormats(r)["jsonic"].(*format.JsonicFormat)
		if !ok {
			t.Fatal("jsonic format should be *JsonicFormat")
		}
		if jf.Resolver != nil {
			t.Error("the registry's jsonic format holds a resolver")
		}
	}
}

func TestRegistryJSONFormatHasNoResolver(t *testing.T) {
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	registerIOWords(r)
	// JSON format should remain unchanged — no multisource.
	_, ok := HostFormats(r)["json"].(*format.JSONFormat)
	if !ok {
		t.Fatal("json format should be *JSONFormat, not modified")
	}
}

// TestJsonicIncludeReadsThroughSetHostFileOps pins that a read's include
// is read through the file operations SetHostFileOps installed after the
// registry was built: nothing is rewired, the read binds them.
func TestJsonicIncludeReadsThroughSetHostFileOps(t *testing.T) {
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	mem := capabilities.NewMem()
	mem.Files["test.jsonic"] = []byte(`{val:42}`)
	mem.Files["doc.jsonic"] = []byte(`{@"test.jsonic"}`)
	praxis.SetHostFileOps(r, mem)

	result := runBoru(t, r, []core.Value{core.NewWord("read"), pathV("doc.jsonic")})
	m, _ := core.AsMap(result[0])
	v, ok := m.Get("val")
	if !ok {
		t.Fatal("expected key 'val' from resolved test.jsonic")
	}
	_as23, _ := core.AsInteger(v)
	if _as23 != 42 {
		t.Errorf("val = %v, want 42", v)
	}
}
