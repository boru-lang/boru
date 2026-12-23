package native

import (
	"fmt"
	"strings"
	"testing"

	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/loader"
	pure "github.com/boru-lang/boru/pure/go"
)

// ---------------------------------------------------------------------------
// Modules (praxis/go/loader) + describe (describe.go) + unpack
// ---------------------------------------------------------------------------

// w4Want runs src on r and checks its result stack's canonical form.
func w4Want(t *testing.T, r *Registry, src, want string) {
	t.Helper()
	got, err := w3Run(t, r, src)
	if err != nil {
		t.Fatalf("%q: unexpected error: %v", src, err)
	}
	if got != want {
		t.Errorf("%q = %q, want %q", src, got, want)
	}
}

// w4Err runs src on r and checks it fails with an error containing substr.
func w4Err(t *testing.T, r *Registry, src, substr string) {
	t.Helper()
	_, err := w3Run(t, r, src)
	if err == nil {
		t.Fatalf("%q: expected error containing %q, got none", src, substr)
	}
	if !strings.Contains(err.Error(), substr) {
		t.Errorf("%q: error %q does not contain %q", src, err.Error(), substr)
	}
}

// w4ModEnv builds a registry with an in-memory filesystem holding a
// small module tree, plus a fake native-module resolver.
func w4ModEnv(t *testing.T) (*Registry, *capabilities.MemFileOps) {
	t.Helper()
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r.SetParseFunc(parser.Parse)
	mem := capabilities.NewMem()
	mem.Cwd = "/proj"
	SetHostFileOps(r, mem)

	write := func(path, content string) {
		t.Helper()
		if err := mem.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A plain file module with a fn export, a type export, and a value.
	write("/mods/util/index.boru", `
def twice fn [[x:Integer] [Integer] [x mul 2]]
def Color refine Integer
export "Util" {twice: twice/v Color: Color msg: "hello"}
`)
	// A module whose entry point is declared in .boru/boru.json, with a
	// data resource.
	write("/mods/alt/.boru/boru.json", `{"main": "main.boru", "resource": {"cfg": "cfg.json"}}`)
	write("/mods/alt/main.boru", `export "Alt" {v: 41}`)
	write("/mods/alt/cfg.json", `{"a": 1}`)
	// A module with a malformed resource declaration.
	write("/mods/badres/.boru/boru.json", `{"main": "main.boru", "resource": {"cfg": 7}}`)
	write("/mods/badres/main.boru", `export "BadRes" {v: 1}`)
	// A bare module resolvable by the .boru search walk.
	write("/proj/.boru/mymod/index.boru", `export "My" {v: 5}`)
	// A data file.
	write("/data/d.json", `{"a": 1}`)

	w4InstallFakeResolver(t, r)
	return r, mem
}

// w4InstallFakeResolver wires a native-module resolver that serves two
// synthetic modules and rejects everything else.
func w4InstallFakeResolver(t *testing.T, r *Registry) {
	t.Helper()
	r.Modules.Resolver = func(name string, reg *Registry) (ModuleDesc, error) {
		var src string
		switch name {
		case "fake":
			src = `def fnx fn [[x:Integer] [Integer] [x add 1]]
export "Fk" {v: 7 fnx: fnx/v}`
		case "type-util":
			src = `def tp fn [[x:Any] [Any] [x]]
export "TypeUtil" {tpartial: tp/v}`
		default:
			return ModuleDesc{}, fmt.Errorf("no such native module %q", name)
		}
		toks, err := parser.Parse(src)
		if err != nil {
			return ModuleDesc{}, err
		}
		desc, err := pure.RunModuleBody(reg, toks)
		if err != nil {
			return ModuleDesc{}, err
		}
		desc.Ref = "boru:" + name
		desc.Kind = "native"
		return desc, nil
	}
}

func TestW4FileModuleImport(t *testing.T) {
	r, _ := w4ModEnv(t)
	// Explicit path.
	w4Want(t, r, `import "/mods/util/index.boru" ; Util.twice 5`, `10`)
	w4Want(t, r, `Util.msg`, `'hello'`)
	// Extension-less path resolves index.boru (no boru.json).
	w4Want(t, r, `import "/mods/util" ; Util.twice 3`, `6`)
	// boru.json main resolution + data resource export.
	w4Want(t, r, `import "/mods/alt" ; Alt.v`, `41`)
	w4Want(t, r, `resource.cfg`, `{a:1}`)
	// Bare module name via the .boru search walk.
	w4Want(t, r, `import "mymod" ; My.v`, `5`)
	// Data file import lands the value on the stack.
	w4Want(t, r, `import "/data/d.json"`, `{a:1}`)
	// Missing file / missing bare module.
	w4Err(t, r, `import "/mods/nothere.boru"`, "import")
	w4Err(t, r, `import "nomod"`, "not found")
	// Malformed resource declaration.
	w4Err(t, r, `import "/mods/badres"`, "must be a string filename")
}

func TestW4FileModuleRenameImports(t *testing.T) {
	r, _ := w4ModEnv(t)
	// Single rename pair [From To].
	w4Want(t, r, `import [Util MyU] "/mods/util/index.boru" ; MyU.twice 4`, `8`)
	// Multiple rename pairs [[From To] …].
	w4Want(t, r, `import [[Util U2]] "/mods/util/index.boru" ; U2.msg`, `'hello'`)
	// Errors: unknown export name, malformed pair shapes.
	w4Err(t, r, `import [Nope New] "/mods/util/index.boru"`, "not found")
	w4Err(t, r, `import [[Nope New]] "/mods/util/index.boru"`, "not found")
	w4Err(t, r, `import [OnlyOne] "/mods/util/index.boru"`, "2 elements")
	w4Err(t, r, `import [[Util U3 Extra]] "/mods/util/index.boru"`, "2 elements")
}

func TestW4NativeModuleImport(t *testing.T) {
	r, _ := w4ModEnv(t)
	w4Want(t, r, `import "boru:fake" ; Fk.v`, `7`)
	w4Want(t, r, `Fk.fnx 2`, `3`)
	// Re-import of a loaded module is a quiet no-op…
	w4Want(t, r, `import "boru:fake" ; Fk.v`, `7`)
	// …and re-binds a namespace that was undef'd (ensureExportsBound).
	w4Want(t, r, `undef Fk ; import "boru:fake" ; Fk.v`, `7`)
	// Unknown module and empty name.
	w4Err(t, r, `import "boru:zzz"`, "no such native module")
	w4Err(t, r, `import "boru:"`, "empty native module name")
	// A registry with no resolver at all.
	r2, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	w4Err(t, r2, `import "boru:math-util"`, "resolver not configured")
}

// TestW4LoaderResolve: the loader's Resolve (praxis/go/loader), which
// describe reads a module with, on the language's registries: a native
// module through lang's resolver, a file module, a bare module, and the
// refusals — a data file, an unknown bare name, and a registry with no
// resolver. The loader's own tests are praxis's.
func TestW4LoaderResolve(t *testing.T) {
	r, _ := w4ModEnv(t)
	if _, err := loader.Resolve(r, "boru:fake"); err != nil {
		t.Errorf("Resolve(boru:fake): %v", err)
	}
	if _, err := loader.Resolve(r, "boru:"); err == nil {
		t.Error("empty native name should error")
	}
	if _, err := loader.Resolve(r, "/data/d.json"); err == nil ||
		!strings.Contains(err.Error(), "data file") {
		t.Errorf("data file ref: %v", err)
	}
	if _, err := loader.Resolve(r, "/mods/util/index.boru"); err != nil {
		t.Errorf("file ref: %v", err)
	}
	if _, err := loader.Resolve(r, "mymod"); err != nil {
		t.Errorf("bare ref: %v", err)
	}
	if _, err := loader.Resolve(r, "nomod"); err == nil {
		t.Error("unknown bare ref should error")
	}
	r2, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loader.Resolve(r2, "boru:x"); err == nil ||
		!strings.Contains(err.Error(), "not configured") {
		t.Errorf("no-resolver ref: %v", err)
	}
}

func TestW4UnpackModule(t *testing.T) {
	r, _ := w4ModEnv(t)
	// Whole-module unpack binds every lowercase export word bare.
	w4Want(t, r, `unpack "boru:fake" ; fnx 9`, `10`)
	w4Want(t, r, `unpack "boru:fake" ; v`, `7`)
	// Named-export unpack.
	w4Want(t, r, `unpack Fk "boru:fake" ; fnx 1`, `2`)
	// Negatives: unknown export, unknown module, empty name, no resolver.
	w4Err(t, r, `unpack Nope "boru:fake"`, "not found")
	w4Err(t, r, `unpack "boru:zzz"`, "no such native module")
	w4Err(t, r, `unpack "boru:"`, "empty module name")
	r2, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	w4Err(t, r2, `unpack "boru:anything"`, "resolver not configured")
}
