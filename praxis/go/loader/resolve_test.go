package loader

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Resolve loads a module by its reference as `import` does, without binding
// its exports: a native module through the registry's resolver, a file
// module by its path, and a bare module found under .boru/. A data file has
// no exports to describe, and is refused.
func TestResolve(t *testing.T) {
	r, _ := memRegistry(t, map[string]string{
		"/mods/util/index.boru":        `export "Util" {msg: "hello"}`,
		"/proj/.boru/mymod/index.boru": `export "My" {v: 5}`,
		"/data/d.json":                 `{"a": 1}`,
	})

	_, err := Resolve(r, "boru:x")
	if err == nil || !strings.Contains(err.Error(), `native module resolver not configured (cannot resolve "boru:x")`) {
		t.Errorf("no resolver: %v", err)
	}
	r.Modules.Resolver = func(name string, _ *core.Registry) (core.ModuleDesc, error) {
		if name == "fake" {
			return core.ModuleDesc{Ref: "boru:fake", Kind: "native"}, nil
		}
		return core.ModuleDesc{}, fmt.Errorf("no such native module %q", name)
	}
	if desc, err := Resolve(r, "boru:fake"); err != nil || desc.Ref != "boru:fake" {
		t.Errorf("boru:fake: %+v, %v", desc, err)
	}
	for ref, want := range map[string]string{
		"boru:":        `empty native module name in "boru:"`,
		"boru:zzz":     `no such native module "zzz"`,
		"/data/d.json": `"/data/d.json" is a data file, not a module`,
		"nomod":        `module "nomod" not found`,
	} {
		if _, err := Resolve(r, ref); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", ref, err, want)
		}
	}

	desc, err := Resolve(r, "/mods/util")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := desc.Exports["Util"]; !ok || desc.Kind != "file" || desc.Ref != "/mods/util" {
		t.Errorf("/mods/util: kind %q ref %q exports %v", desc.Kind, desc.Ref, desc.Exports)
	}
	desc, err = Resolve(r, "mymod")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.ToSlash(desc.File) != "/proj/.boru/mymod/index.boru" {
		t.Errorf("mymod: file %q", desc.File)
	}
	// Nothing was bound.
	if _, err := run(t, r, `Util.msg`); err == nil {
		t.Error("Resolve bound a module's exports")
	}
}

// Install gives a registry the loader, and the registry a module body runs
// on when the host has one to give: a file module, a bare module and a
// data file all load through it. Without a NewRegistry a module body is
// refused, and a data file still reads.
func TestInstall(t *testing.T) {
	files := map[string]string{
		"/mods/util/index.boru":        `export "Util" {msg: "hello"}`,
		"/proj/.boru/mymod/index.boru": `export "My" {v: 5}`,
		"/data/d.json":                 `{"a": 1}`,
	}
	r, _ := memRegistry(t, files)
	if r.Modules.Loader == nil || r.Modules.NewBody == nil {
		t.Fatal("Install did not set the loader and the body")
	}
	wantRun(t, r, `import "/mods/util" Util.msg`, `'hello'`)
	wantRun(t, r, `import "mymod" My.v`, `5`)
	wantRun(t, r, `import "/data/d.json" get 'a'`, `1`)

	bare, mem := memRegistry(t, nil)
	for path, body := range files {
		if err := mem.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bare.Modules.NewBody = nil
	Install(bare, Host{})
	if bare.Modules.Loader == nil || bare.Modules.NewBody != nil {
		t.Fatal("Install without a NewRegistry must set the loader alone")
	}
	_, err := run(t, bare, `import "/mods/util"`)
	if err == nil || !strings.Contains(err.Error(), "no registry to run a module body on") {
		t.Errorf("a module body with no registry to run on: %v", err)
	}
	wantRun(t, bare, `import "/data/d.json" get 'a'`, `1`)
}
