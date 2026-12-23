package loader

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// The loader of the modules a file holds (files, the kernel's
// Modules.Loader) and its helpers: what names a file, where a bare module
// is found, what a file module's import is checked against, and what a
// loaded module's descriptor holds.

// failingResolveOps is file access whose ResolvePath always fails, for the
// working-directory arm of resolveBareModule.
type failingResolveOps struct{ capabilities.FileOps }

func (failingResolveOps) ResolvePath(string) (string, error) {
	return "", errors.New("resolvepath declined")
}

func TestIsDataFile(t *testing.T) {
	r, _ := memRegistry(t, nil)
	for path, want := range map[string]bool{
		"d.json": true, "d.jsonic": true, "d.csv": true, "d.tsv": true,
		"d.yaml": false, "d.ini": false, "m.boru": false, "noext": false,
	} {
		if got := isDataFile(r, path); got != want {
			t.Errorf("isDataFile(%q) = %v, want %v", path, got, want)
		}
	}
}

// put writes body to path in mem, or removes path for "", a failure
// failing the test.
func put(t *testing.T, mem *capabilities.MemFileOps, path, body string) {
	t.Helper()
	if body == "" {
		_ = mem.Remove(path, false)
		return
	}
	if err := mem.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveModuleMain(t *testing.T) {
	r, mem := memRegistry(t, nil)
	for body, want := range map[string]string{
		"":                       "index.boru", // no boru.json
		"{not json":              "index.boru",
		`{"main":"start.boru"}`:  "start.boru",
		`{"main":""}`:            "index.boru",
		`{"main":7}`:             "index.boru",
		`{"resource":{"k":"v"}}`: "index.boru",
	} {
		put(t, mem, "/mod/.boru/boru.json", body)
		if got := resolveModuleMain(r, "/mod"); got != want {
			t.Errorf("boru.json %q: main %q, want %q", body, got, want)
		}
	}
}

// A relative path is resolved against the importing file's directory, a
// path with no extension names a directory whose main file is meant, and
// an absolute path is its own.
func TestResolveImportPath(t *testing.T) {
	r, _ := memRegistry(t, map[string]string{"/mods/alt/.boru/boru.json": `{"main":"main.boru"}`})
	for _, c := range []struct{ base, path, want string }{
		{"", "./lib.boru", "./lib.boru"},
		{"/proj/src", "./lib.boru", "/proj/src/lib.boru"},
		{"/proj/src", "../lib.boru", "/proj/lib.boru"},
		{"/proj/src", "/abs/lib.boru", "/abs/lib.boru"},
		{"", "/mods/util", "/mods/util/index.boru"},
		{"/elsewhere", "/mods/alt", "/mods/alt/main.boru"},
	} {
		r.BaseDir = c.base
		if got := resolveImportPath(r, c.path); filepath.ToSlash(got) != c.want {
			t.Errorf("base %q, path %q: %q, want %q", c.base, c.path, got, c.want)
		}
	}
}

// A bare module is looked for under .boru/ from the importing file's
// directory, or the working directory, up to the root.
func TestResolveBareModule(t *testing.T) {
	r, _ := memRegistry(t, map[string]string{
		"/proj/.boru/mymod/index.boru":     `export "My" {v: 5}`,
		"/proj/.boru/alt/.boru/boru.json":  `{"main":"main.boru"}`,
		"/proj/.boru/alt/main.boru":        `export "Alt" {v: 6}`,
		"/proj/sub/.boru/near/index.boru":  `export "Near" {v: 7}`,
		"/proj/sub/deep/.boru/x/notmain.b": ``,
	})
	for _, c := range []struct{ base, name, want string }{
		{"", "mymod", "/proj/.boru/mymod/index.boru"},
		{"/proj/sub/deep", "mymod", "/proj/.boru/mymod/index.boru"},
		{"/proj/sub/deep", "near", "/proj/sub/.boru/near/index.boru"},
		{"/proj", "alt", "/proj/.boru/alt/main.boru"},
	} {
		r.BaseDir = c.base
		got, err := resolveBareModule(r, c.name)
		if err != nil || filepath.ToSlash(got) != c.want {
			t.Errorf("base %q, name %q: %q, %v; want %q", c.base, c.name, got, err, c.want)
		}
	}
	r.BaseDir = "/proj/sub/deep"
	_, err := resolveBareModule(r, "x")
	if err == nil || !strings.Contains(err.Error(), `module "x" not found (searched .boru/x/ from `) {
		t.Errorf("a module with no main file: %v, want not found", err)
	}

	r.BaseDir = ""
	praxis.SetHostFileOps(r, failingResolveOps{capabilities.NewMem()})
	_, err = resolveBareModule(r, "nope")
	if err == nil || !strings.Contains(err.Error(), "cannot resolve working directory: resolvepath declined") {
		t.Fatalf("expected working-directory error, got %v", err)
	}
}

func TestLoadDataFile(t *testing.T) {
	r, _ := memRegistry(t, map[string]string{
		"/data/d.json":     `{"a": 1}`,
		"/proj/rel.jsonic": `{b: 2}`,
	})
	if _, err := loadDataFile(r, "/data/missing.json"); err == nil || !strings.HasPrefix(err.Error(), "import: ") {
		t.Errorf("a missing data file: %v, want an import error", err)
	}
	_, err := loadDataFile(r, "/data/x.zzz")
	if code(t, err) != "import_error" || !strings.Contains(err.Error(), "unknown format for /data/x.zzz") {
		t.Errorf("unknown format: %v", err)
	}
	out, err := loadDataFile(r, "/data/d.json")
	if err != nil || core.Canon(out) != "{a:1}" {
		t.Errorf("loadDataFile: %s, %v", core.Canon(out), err)
	}
	r.BaseDir = "/proj"
	out, err = loadDataFile(r, "./rel.jsonic")
	if err != nil || core.Canon(out) != "{b:2}" {
		t.Errorf("a data file relative to its importer: %s, %v", core.Canon(out), err)
	}
}

func TestLoadFileModuleNoParser(t *testing.T) {
	r, _ := memRegistry(t, map[string]string{"/m.boru": `export "M" {v: 1}`})
	r.ParseFunc = nil
	_, err := loadFileModule(r, "/m.boru")
	if err == nil || !strings.Contains(err.Error(), "parser not configured") {
		t.Errorf("error = %v, want 'parser not configured'", err)
	}
}

// A file module that cannot be read, parsed or run is refused, and the
// refusal names the file; the importer's base directory, file and source
// are its own again after the body has run, whatever the body did.
func TestLoadFileModuleRefusals(t *testing.T) {
	r, _ := memRegistry(t, map[string]string{
		"/bad/parse.boru": `export "P" {v: `,
		"/bad/raise.boru": `raise boom "the body failed"`,
	})
	r.BaseDir, r.BaseFile, r.Source = "/proj", "/proj/main.boru", "main source"
	for path, want := range map[string]string{
		"/bad/missing.boru": "import: ",
		"/bad/parse.boru":   "import: parse /bad/parse.boru: ",
		"/bad/raise.boru":   "import: /bad/raise.boru: ",
	} {
		_, err := loadFileModule(r, path)
		if err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: %v, want an error starting %q", path, err, want)
		}
		if r.BaseDir != "/proj" || r.BaseFile != "/proj/main.boru" || r.Source != "main source" {
			t.Errorf("%s: the importer's base is %q %q %q after the import", path, r.BaseDir, r.BaseFile, r.Source)
		}
		if n := len(r.ImportsInProgress()); n != 0 {
			t.Errorf("%s: %d imports left in progress", path, n)
		}
	}
}

// A loaded file module's descriptor: the ref it was imported by, its kind,
// its file and folder, its exports, and its resources.
func TestLoadFileModuleDescriptor(t *testing.T) {
	r, _ := memRegistry(t, map[string]string{
		"/mods/alt/.boru/boru.json": `{"main": "main.boru", "resource": {"cfg": "cfg.json"}}`,
		"/mods/alt/main.boru":       `export "Alt" {v: 41}`,
		"/mods/alt/cfg.json":        `{"a": 1}`,
	})
	desc, err := loadFileModule(r, "/mods/alt")
	if err != nil {
		t.Fatal(err)
	}
	main := filepath.FromSlash("/mods/alt/main.boru")
	if desc.Ref != "/mods/alt" || desc.Kind != "file" || desc.File != main || desc.Folder != filepath.Dir(main) {
		t.Errorf("descriptor: ref %q kind %q file %q folder %q", desc.Ref, desc.Kind, desc.File, desc.Folder)
	}
	alt, ok := desc.Exports["Alt"]
	if !ok {
		t.Fatalf("exports: %v, want Alt", desc.Exports)
	}
	if v, _ := alt.Get("v"); core.Canon([]core.Value{v}) != "41" {
		t.Errorf("Alt.v = %s, want 41", core.Canon([]core.Value{v}))
	}
	res, ok := desc.Exports["resource"]
	if !ok {
		t.Fatal("no resource export")
	}
	if cfg, _ := res.Get("cfg"); core.Canon([]core.Value{cfg}) != "{a:1}" {
		t.Errorf("resource.cfg = %s, want {a:1}", core.Canon([]core.Value{cfg}))
	}

	// A module whose resource declaration is malformed is refused.
	r2, _ := memRegistry(t, map[string]string{
		"/mods/badres/.boru/boru.json": `{"main": "main.boru", "resource": {"cfg": 7}}`,
		"/mods/badres/main.boru":       `export "BadRes" {v: 1}`,
	})
	_, err = loadFileModule(r2, "/mods/badres")
	if err == nil || !strings.Contains(err.Error(), `resource "cfg": value must be a string filename`) {
		t.Errorf("a malformed resource: %v", err)
	}
}

func TestLoadModuleResourcesArms(t *testing.T) {
	r, mem := memRegistry(t, nil)
	newDesc := func() core.ModuleDesc { return core.ModuleDesc{Exports: map[string]*core.OrderedMap{}} }

	// No boru.json, a malformed one, and one with no resources: nothing
	// to load, and no resource export.
	for _, body := range []string{"", "{broken", `{"main":"m.boru"}`, `{"resource":{}}`} {
		put(t, mem, "/mod/.boru/boru.json", body)
		desc := newDesc()
		if err := loadModuleResources(r, "/mod", &desc); err != nil {
			t.Errorf("boru.json %q: %v, want no error", body, err)
		}
		if _, ok := desc.Exports["resource"]; ok {
			t.Errorf("boru.json %q: a resource export", body)
		}
	}

	for body, want := range map[string]string{
		`{"resource":{"k":"data.zzz"}}`:     `resource "k": unsupported file format "data.zzz"`,
		`{"resource":{"k":"missing.json"}}`: `resource "k": `,
	} {
		put(t, mem, "/mod/.boru/boru.json", body)
		desc := newDesc()
		if err := loadModuleResources(r, "/mod", &desc); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("boru.json %s: %v, want %q", body, err, want)
		}
	}

	// A resolvable resource lands in the export map.
	put(t, mem, "/mod/.boru/boru.json", `{"resource":{"k":"ok.json"}}`)
	put(t, mem, "/mod/ok.json", `{"a": 1}`)
	desc := newDesc()
	if err := loadModuleResources(r, "/mod", &desc); err != nil {
		t.Fatalf("resource load must succeed, got %v", err)
	}
	res, ok := desc.Exports["resource"]
	if !ok {
		t.Fatal("expected resource export")
	}
	if k, ok := res.Get("k"); !ok || core.Canon([]core.Value{k}) != "{a:1}" {
		t.Fatalf("resource key k: %v %v, want {a:1}", k, ok)
	}
}

// enterFileImport refuses a file whose import is in progress, naming the
// cycle file by file, and a chain MaxImportDepth deep, as the kernel's
// count refuses a nesting.
func TestEnterFileImport(t *testing.T) {
	r, _ := memRegistry(t, nil)
	r.EnterImport(filepath.FromSlash("/a.boru"))
	r.EnterImport(filepath.FromSlash("/b.boru"))
	err := enterFileImport(r, "./a.boru", "/x/../a.boru")
	if code(t, err) != "import_cycle" {
		t.Fatalf("a cycle: %v, want import_cycle", err)
	}
	a, b := filepath.FromSlash("/a.boru"), filepath.FromSlash("/b.boru")
	if want := fmt.Sprintf(`"./a.boru" is already being imported — %s → %s → %s`, a, b, a); !strings.Contains(err.Error(), want) {
		t.Errorf("the cycle reads %q, want %q", err.Error(), want)
	}
	if err := enterFileImport(r, "./c.boru", "/c.boru"); err != nil {
		t.Fatalf("a new file: %v", err)
	}
	if got := r.ImportsInProgress(); len(got) != 3 || got[2] != filepath.FromSlash("/c.boru") {
		t.Errorf("in progress: %v, want /c.boru last", got)
	}
	for range 3 {
		r.LeaveImport()
	}

	for i := range MaxImportDepth {
		r.EnterImport(fmt.Sprintf("/f%d.boru", i))
	}
	err = enterFileImport(r, "./next.boru", "/next.boru")
	if code(t, err) != "evaluation_limit" {
		t.Fatalf("a chain %d deep: %v, want evaluation_limit", MaxImportDepth+1, err)
	}
	want := fmt.Sprintf(`"./next.boru" nested %d deep — at most %d imports may be in progress, one inside another: … → /f%d.boru → /f%d.boru → /f%d.boru → %s`,
		MaxImportDepth+1, MaxImportDepth, MaxImportDepth-3, MaxImportDepth-2, MaxImportDepth-1, filepath.FromSlash("/next.boru"))
	if !strings.Contains(err.Error(), want) {
		t.Errorf("the refusal reads %q, want %q", err.Error(), want)
	}
	if n := len(r.ImportsInProgress()); n != MaxImportDepth {
		t.Errorf("a refused import was entered: %d in progress", n)
	}
}

// A file that imports itself through another is refused where it is met
// again, and the refusal leaves nothing in progress.
func TestImportCycleThroughFiles(t *testing.T) {
	r, _ := memRegistry(t, map[string]string{
		"/c/a.boru": `import "./b.boru" export "A" {v: 1}`,
		"/c/b.boru": `import "./a.boru" export "B" {v: 2}`,
	})
	_, err := run(t, r, `import "/c/a.boru"`)
	if code(t, err) != "import_cycle" {
		t.Fatalf("a cycle: %v, want import_cycle", err)
	}
	if n := len(r.ImportsInProgress()); n != 0 {
		t.Errorf("%d imports left in progress", n)
	}
}

// A file module's import is checked against the policy under its key, as
// a native module's is: the import op for the module, of kind file, and
// the module's own subscope.
func TestCheckFileModuleImport(t *testing.T) {
	lib := `def twice fn [[n:Integer] [Integer] [n mul 2]] export "Lib" {twice: twice/v}`
	for _, c := range []struct{ name, pol, src, want string }{
		{"no policy", "", `import "./lib.boru" Lib.twice 21`, "42"},
		{"admitted", `{version:1 name:"ro" extends:"read-only"}`, `import "./lib.boru" Lib.twice 21`, "42"},
		{"a rule refuses every file module", `{version:1 name:"nofile" extends:"read-only" scopes:{modules:{words:{rules:[{deny:["import"] where:{kind:["file"]}}]}}}}`,
			`import "./lib.boru"`, "permission_denied"},
		{"a subscope refuses one module", `{version:1 name:"pin" extends:"read-only" scopes:{modules:{scopes:{"./lib.boru":{install:false}}}}}`,
			`import "./lib.boru"`, "capability_not_installed"},
		{"the subscope's key is the clean ref", `{version:1 name:"pin" extends:"read-only" scopes:{modules:{scopes:{"./lib.boru":{install:false}}}}}`,
			`import "./x/../lib.boru"`, "capability_not_installed"},
	} {
		mem := capabilities.NewMem()
		mem.Cwd = "/proj"
		if err := mem.WriteFile("/proj/lib.boru", []byte(lib), 0o644); err != nil {
			t.Fatal(err)
		}
		r, err := newRegistry(mem, loadPolicyOrNil(t, c.pol))
		if err != nil {
			t.Fatal(err)
		}
		Install(r, testHost())
		r.BaseDir = "/proj"
		out, err := run(t, r, c.src)
		got := out
		if err != nil {
			got = code(t, err)
		}
		if got != c.want {
			t.Errorf("%s: %s (%v), want %s", c.name, got, err, c.want)
		}
	}
}

// TestFileModuleKey pins the name a file module has for the policy: its
// ref cleaned as a path, keeping the `./` a ref relative to its importer
// starts with, so a ref already clean names the module it always did.
func TestFileModuleKey(t *testing.T) {
	cases := map[string]string{
		"./lib.boru":            "./lib.boru",
		"./vetted/lib.boru":     "./vetted/lib.boru",
		"./vetted/./lib.boru":   "./vetted/lib.boru",
		"./vetted/../evil.boru": "./evil.boru",
		"./vetted//lib.boru":    "./vetted/lib.boru",
		"./a/../../x.boru":      "../x.boru",
		"../shared/x.boru":      "../shared/x.boru",
		"../shared/../x.boru":   "../x.boru",
		"./x/..":                ".",
		"./..":                  "..",
		"/abs/./m/../x.boru":    "/abs/x.boru",
	}
	if runtime.GOOS == "windows" {
		cases[`.\lib.boru`] = "./lib.boru"
		cases[`.\vetted\..\evil.boru`] = "./evil.boru"
	}
	for ref, want := range cases {
		if got := fileModuleKey(ref); got != want {
			t.Errorf("fileModuleKey(%q) = %q, want %q", ref, got, want)
		}
	}
}
