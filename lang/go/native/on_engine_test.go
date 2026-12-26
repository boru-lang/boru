package native

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	host "github.com/boru-lang/boru/host/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	iomod "github.com/boru-lang/boru/praxis/go/modules/io"
	pure "github.com/boru-lang/boru/pure/go"
)

// The language is built through a host engine (host/go): the default
// registry is one's, a host builds another from the same pieces (Sets,
// Grant), and the registry a module body runs on is built by the engine
// that built its importer.

// ownWord returns a provider of the word name, which answers 7, and the
// number of registries it was run on.
func ownWord(name string) (provide func(*Registry), built *int) {
	built = new(int)
	return func(r *Registry) {
		*built++
		r.RegisterNativeFunc(NativeFunc{Name: name, Signatures: []Signature{{
			Args: []*Type{},
			Impl: Go(func([]Value, map[string]Value, []Value, *Registry) ([]Value, error) {
				return []Value{NewInteger(7)}, nil
			}),
			Returns:    []*Type{TInteger},
			BarrierPos: -1,
		}}})
	}, built
}

// A host's engine built from the language's pieces has the language a
// default registry has, word for word, with the default grant and on the
// host's own streams.
func TestSetsAndGrantBuildTheLanguageOnAHostsEngine(t *testing.T) {
	def, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if !host.Built(def) {
		t.Fatal("a default registry is not an engine's")
	}

	var out bytes.Buffer
	e, err := host.New(host.Options{Install: Sets(), Grant: []host.Set{Grant(nil)}, Out: &out})
	if err != nil {
		t.Fatal(err)
	}
	r := e.Registry()
	if want, got := dumpSignatureTable(def), dumpSignatureTable(r); got != want {
		t.Fatalf("the engine's language is not the default registry's\n%s", firstDiff(want, got))
	}

	// The grant: no policy, the operating system's files, the formats, the
	// reader over the input and the table store.
	if HostPolicy(r) != nil {
		t.Error("a grant with no policy installed one")
	}
	if _, none := HostFileOps(r).(praxis.NotInstalledFileOps); none {
		t.Error("the grant gave no file access")
	}
	if len(iomod.HostFormats(r)) == 0 || len(iomod.HostExtensions(r)) == 0 {
		t.Error("the grant gave no formats")
	}
	for _, slot := range []string{CapStdinLines, praxis.CapSQLite} {
		if _, ok, _ := r.Capabilities.Get(slot); !ok {
			t.Errorf("the grant left the slot %s empty", slot)
		}
	}
	// What a program has only when its host hands it over is not granted.
	for _, slot := range []string{praxis.CapEnv, praxis.CapScriptArgs, praxis.CapStreamProbe} {
		if _, ok, _ := r.Capabilities.Get(slot); ok {
			t.Errorf("the grant filled the slot %s", slot)
		}
	}

	// The streams are the host's, not the process's: what it passed, and
	// the kernel's quiet ones for the rest.
	if r.Output != io.Writer(&out) {
		t.Error("the engine's output is not the host's")
	}
	if r.ErrOutput == io.Writer(os.Stderr) || r.Input == io.Reader(os.Stdin) {
		t.Error("the engine took a stream of the process's that its host did not pass")
	}
	if r.Warn != nil {
		t.Error("the engine has a warning hook its host did not pass")
	}
	if _, err := seam5Run(r, `print "hi"`); err != nil {
		t.Fatal(err)
	}
	if out.String() != "hi\n" {
		t.Errorf("print wrote %q to the host's output", out.String())
	}
}

// A grant under a policy installs it first, so what follows is behind it:
// a capability the policy uninstalls is not there, and the rest is checked.
func TestGrantPutsAProgramUnderItsPolicy(t *testing.T) {
	build := func(profile string) *Registry {
		t.Helper()
		p := loadPolicy(t, profile)
		e, err := host.New(host.Options{Install: Sets(), Grant: []host.Set{Grant(p)}})
		if err != nil {
			t.Fatal(err)
		}
		if HostPolicy(e.Registry()) != p {
			t.Fatalf("%s: the grant did not install the policy", profile)
		}
		return e.Registry()
	}

	readOnly := build("read-only")
	path := filepath.Join(t.TempDir(), "out.txt")
	err := HostFileOps(readOnly).WriteFile(path, []byte("x"), 0o600)
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("read-only: a write through the granted files: %v", err)
	}
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("read-only: the write reached the disk (%v)", statErr)
	}

	compute := build("compute")
	if _, none := HostFileOps(compute).(praxis.NotInstalledFileOps); !none {
		t.Error("compute: the grant installed file access the policy leaves out")
	}
	if _, ok, _ := compute.Capabilities.Get(praxis.CapSQLite); ok {
		t.Error("compute: the grant installed a table store the policy leaves out")
	}
}

// The language's first set refuses a registry when its own types did not
// register, whoever builds the engine.
func TestSetsRefuseWhenTheLanguagesTypesDidNotRegister(t *testing.T) {
	saved := SwapTypeInitErrs(nil)
	t.Cleanup(func() { SwapTypeInitErrs(saved) })
	if _, err := host.New(host.Options{Install: Sets()}); err != nil {
		t.Fatalf("with its types registered: %v", err)
	}
	boom := errors.New("test: a type did not register")
	RecordTypeInitError(boom)
	if _, err := host.New(host.Options{Install: Sets()}); err == nil || !strings.Contains(err.Error(), boom.Error()) {
		t.Fatalf("an engine built from the language's sets: got %v, want the recorded error", err)
	}
}

// A provider's words are a set as the language's own are, so a module body
// has them: the body is built by the engine that built its importer.
func TestAModuleBodyHasItsProgramsProviders(t *testing.T) {
	provide, built := ownWord("zz-own")
	r, err := DefaultRegistry(provide)
	if err != nil {
		t.Fatal(err)
	}
	if *built != 1 {
		t.Fatalf("the provider ran on %d registries building the program's, want 1", *built)
	}
	sub := captureSubRegistry(t)
	dir := t.TempDir()
	r.BaseDir = dir
	lib := "def own-twice fn [[] [Integer] [(zz-own) mul 2]]\nexport \"Lib\" {twice: own-twice/v}\n"
	if err := os.WriteFile(filepath.Join(dir, "lib.boru"), []byte(lib), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := seam5Run(r, `import "./lib.boru" Lib.twice`)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].String() != "14" {
		t.Fatalf("the module's function, which calls the provider's word: got %v", out)
	}
	body := sub()
	if body == nil || body == r {
		t.Fatal("the module ran on no registry of its own")
	}
	if !host.Built(body) || body.Lookup("zz-own") == nil {
		t.Error("the module's registry is not its importer's engine's")
	}
	if *built != 2 {
		t.Errorf("the provider ran on %d registries, want the program's and the body's", *built)
	}

	// A body's own body is built the same way.
	inner, err := ModuleBody(body)
	if err != nil {
		t.Fatal(err)
	}
	if inner == body || inner.Lookup("zz-own") == nil {
		t.Error("a body's body has not the provider's word")
	}
}

// The language installed by Register on a registry its caller made has no
// engine to build a body: its module body runs on a default registry, which
// has the language and none of what the caller added.
func TestAModuleBodyOfARegistryNoEngineBuilt(t *testing.T) {
	r, err := NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	Register(r)
	provide, _ := ownWord("zz-own")
	provide(r)
	r.MarkReady()
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	if host.Built(r) {
		t.Fatal("a registry its caller made reads as an engine's")
	}
	body, err := ModuleBody(r)
	if err != nil {
		t.Fatal(err)
	}
	if body == r || body.Lookup("print") == nil || body.Lookup("import") == nil {
		t.Fatal("the body's registry has not the language")
	}
	if body.Lookup("zz-own") != nil {
		t.Error("the body's registry has a word only its importer was given")
	}
	// It is handed what the importer reaches, as any body is: the importer
	// has no file access, so the body has none.
	if _, none := HostFileOps(body).(praxis.NotInstalledFileOps); !none {
		t.Error("the body has file access its importer has not")
	}
}

// A body whose registry its importer's engine cannot build is refused, and
// says why.
func TestAModuleBodyItsEngineCannotBuild(t *testing.T) {
	calls := 0
	r, err := DefaultRegistry(func(r *Registry) {
		calls++
		if calls > 1 {
			// A word whose name the kernel refuses: the registry records
			// the failure, and the engine does not hand it out.
			r.RegisterNativeFunc(NativeFunc{Name: "BadName"})
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ModuleBody(r); err == nil || !strings.Contains(err.Error(), "module init: ") ||
		!strings.Contains(err.Error(), "BadName") {
		t.Fatalf("ModuleBody: got %v, want the engine's failure", err)
	}
	if _, err := pure.RunModuleBody(r, nil); err == nil || !strings.Contains(err.Error(), "module init: ") {
		t.Fatalf("a module's run: got %v, want the engine's failure", err)
	}
}

// A body has a table store of its own where its importer has one, and none
// where the importer's policy leaves the store out.
func TestAModuleBodysTableStoreIsItsOwn(t *testing.T) {
	r := seam5Reg(t)
	body, err := ModuleBody(r)
	if err != nil {
		t.Fatal(err)
	}
	parents, _, _ := r.Capabilities.Get(praxis.CapSQLite)
	bodys, ok, _ := body.Capabilities.Get(praxis.CapSQLite)
	if !ok || parents == nil || bodys == parents {
		t.Errorf("a body's store: its own %v (set %v), its importer's %v", bodys, ok, parents)
	}

	under, err := DefaultRegistryWithPolicy(loadPolicy(t, "compute"))
	if err != nil {
		t.Fatal(err)
	}
	body, err = ModuleBody(under)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := body.Capabilities.Get(praxis.CapSQLite); ok {
		t.Error("a body has a store its importer's policy leaves out")
	}
}
