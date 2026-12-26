package modules

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
	sqlite "github.com/boru-lang/boru/praxis/sqlite/go"
)

// Code of a program's does not always run on the program's own registry:
// a module written in boru runs on a home, Debug.disasm compiles its body
// on a registry of its own, and boru:test replays a generator on one. The
// language builds each of them for the registry that asked (moduleBody),
// so each holds that program's policy and reaches what the program
// reaches — a program does nothing through one of them that its policy
// refuses it.

// policyReg is a registry of the language under the policy src, as
// lang.New builds one: its parser, and the language's modules behind the
// policy's import gate.
func policyReg(t *testing.T, src string) *native.Registry {
	t.Helper()
	pol, err := policy.LoadInline(src)
	if err != nil {
		t.Fatal(err)
	}
	r, err := native.DefaultRegistryWithPolicy(pol)
	if err != nil {
		t.Fatal(err)
	}
	r.SetParseFunc(parser.Parse)
	InstallResolver(r)
	r.Output, r.ErrOutput = io.Discard, io.Discard
	return r
}

// refused reports whether err is a refusal that names every one of want.
func refused(err error, want ...string) bool {
	if err == nil {
		return false
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			return false
		}
	}
	return true
}

// boru:repl is written in boru, and its body imports boru:net: Repl.serve
// listens through Net.listen, on the module's home. Under a policy that
// leaves the network out the program is refused Net.listen, and it is
// refused Repl.serve too, with the same refusal: the home holds the
// program's policy.
func TestBoruWrittenModuleIsHeldToItsImportersPolicy(t *testing.T) {
	const noNetwork = `{name: "no-net", scopes: {network: {install: false}}}`
	want := []string{"capability_not_installed", `"network"`, `policy "no-net"`}

	direct := pcovErr(t, policyReg(t, noNetwork), `import "boru:net" Net.listen {tcp: 0 codec: Net.lines} (service {})`)
	if !refused(direct, want...) {
		t.Fatalf("Net.listen under a policy with no network: %v, want the network refused", direct)
	}
	through := pcovErr(t, policyReg(t, noNetwork), `import "boru:repl" Repl.serve {port: 0}`)
	if !refused(through, want...) {
		t.Errorf("Repl.serve under a policy with no network: %v, want the refusal Net.listen has", through)
	}

	// The policy is what refuses it: under one that leaves the network in,
	// the same program serves and closes.
	open := policyReg(t, `{name: "net", scopes: {fileops: {install: false}}}`)
	if err := pcovErr(t, open, `import "boru:repl" def ln (Repl.serve {port: 0}) Repl.close ln`); err != nil {
		t.Errorf("Repl.serve under a policy that allows the network: %v", err)
	}
}

// A module written in boru loads as the language's own code: the modules
// its body imports are its implementation, and a policy that lets a
// program import the module admits them, though it refuses the program
// those imports. The words of what the body imported are still the
// policy's to refuse: a per-export rule on boru:net refuses Repl.serve its
// listen.
func TestBoruWrittenModulesOwnImportsAreAdmitted(t *testing.T) {
	const onlyRepl = `{name: "only-repl", scopes: {modules: {words: {default: "deny",
		rules: [{allow: ["import"], where: {module: ["boru:repl"]}}]}}}}`
	r := policyReg(t, onlyRepl)
	if err := pcovErr(t, r, `import "boru:net"`); !refused(err, "permission denied", "modules.import") {
		t.Fatalf("the program's own import of boru:net: %v, want it refused", err)
	}
	if err := pcovErr(t, r, `import "boru:repl" def ln (Repl.serve {port: 0}) Repl.close ln`); err != nil {
		t.Errorf("boru:repl under a policy that admits it alone: %v, want its own imports admitted", err)
	}

	const noListen = `{name: "no-listen", scopes: {modules: {scopes: {"boru:net": {words: {default: "allow",
		rules: [{deny: ["listen"]}]}}}}}}`
	err := pcovErr(t, policyReg(t, noListen), `import "boru:repl" Repl.serve {port: 0}`)
	if !refused(err, "permission denied", "boru:net", "listen") {
		t.Errorf("Repl.serve under a policy that denies Net.listen: %v, want the per-export refusal", err)
	}
}

// The registry the language builds for a program's code (moduleBody) is
// the one a module body of the program's runs on: it holds the program's
// policy, reads files through the program's file access, and has a table
// store only where the program has one; it writes where the program
// writes. A program with no policy gets one with none.
func TestModuleBodyHoldsWhatItsImporterHolds(t *testing.T) {
	parent := policyReg(t, `{name: "p", scopes: {sqlite: {install: false}, fileops: {words: {default: "deny", rules: [{allow: ["read"]}]}}}}`)
	body, err := moduleBody(parent)
	if err != nil {
		t.Fatal(err)
	}
	if praxis.HostPolicy(body) == nil || praxis.HostPolicy(body) != praxis.HostPolicy(parent) {
		t.Error("the registry does not hold its importer's policy")
	}
	if praxis.HostFileOps(body) != praxis.HostFileOps(parent) {
		t.Error("the registry does not read files through its importer's file access")
	}
	if sqlite.HostStore(body) != nil {
		t.Error("the registry has a table store its importer's policy leaves out")
	}
	if body.Output != parent.Output {
		t.Error("the registry does not write where its importer does")
	}

	free := pcovReg(t)
	body, err = moduleBody(free)
	if err != nil {
		t.Fatal(err)
	}
	if praxis.HostPolicy(body) != nil {
		t.Error("a registry built for a program with no policy has one")
	}
	if own := sqlite.HostStore(body); own == nil || own == sqlite.HostStore(free) {
		t.Error("a registry built for a program with a table store wants a store of its own")
	}
}

// The language lends that builder to each module that runs a program's
// code on a registry of its own: the homes of the modules written in boru
// (bodyHost) — and so boru:test's replay registry, which its host builds —
// load as the language's own code (praxis.LibraryLoad).
func TestBodyHostBuildsHomesForTheImporter(t *testing.T) {
	parent := policyReg(t, `{name: "p", scopes: {network: {install: false}}}`)
	h := bodyHost()
	home, err := h.NewRegistry(parent)
	if err != nil {
		t.Fatal(err)
	}
	if praxis.HostPolicy(home) != praxis.HostPolicy(parent) {
		t.Error("a home does not hold its importer's policy")
	}
	if h.Loading == nil {
		t.Fatal("a home's body is not loaded as the language's own code")
	}
	// Inside the bracket the home imports what the policy refuses it.
	strict := policyReg(t, `{name: "none", scopes: {modules: {words: {default: "deny"}}}}`)
	home, err = h.NewRegistry(strict)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve("math-util", home); !refused(err, "modules.import") {
		t.Fatalf("a home outside its load imported boru:math-util: %v", err)
	}
	done := h.Loading(home)
	if _, err := Resolve("math-util", home); err != nil {
		t.Errorf("a loading home was refused its own import: %v", err)
	}
	done()
	if _, err := Resolve("math-util", home); !refused(err, "modules.import") {
		t.Errorf("after its load a home imported boru:math-util: %v", err)
	}
}

// Debug.disasm runs its body to record what it does, on a registry of its
// own; the body is the calling program's code, so the kernel's word gate
// refuses there what it refuses the program.
func TestDebugDisasmIsHeldToItsCallersPolicy(t *testing.T) {
	const noMul = `{name: "no-mul", scopes: {engine: {words: {default: "allow", rules: [{deny: ["mul"]}]}}}}`
	r := policyReg(t, noMul)
	if err := pcovErr(t, r, `2 mul 3`); !refused(err, "permission denied", "mul") {
		t.Fatalf("mul under a policy that denies it: %v, want it refused", err)
	}
	if err := pcovErr(t, r, `import "boru:debug" Debug.disasm [ 2 mul 3 ]`); !refused(err, "permission denied", "mul") {
		t.Errorf("Debug.disasm of a body that calls mul: %v, want the word refused there too", err)
	}
	if err := pcovErr(t, r, `import "boru:debug" Debug.disasm [ 2 add 3 ]`); err != nil {
		t.Errorf("Debug.disasm of a body the policy allows: %v", err)
	}
}

// NUR572 end to end, for what a module body's registry is built with: a
// query the policy refuses the program — its table store left out — is
// refused in the program's module body too, and answered in both where the
// policy has a store.
func TestModuleBodyQueryFollowsThePolicy(t *testing.T) {
	const query = `import "boru:io" import "boru:query"
		print (Query.select [name] Query.from (IO.read (make Pathon "/people.csv")) Query.where [age gt 28])`
	programs := map[string]string{
		"at top level":     query,
		"in a module body": "import module [\n" + query + "\nexport \"M\" {ok: true}\n] end",
	}
	for _, c := range []struct {
		name, pol string
		store     bool
	}{
		{"a policy with a store", `{name: "p", scopes: {network: {install: false}}}`, true},
		{"the store left out", `{name: "p", scopes: {sqlite: {install: false}}}`, false},
	} {
		for where, src := range programs {
			pol, err := policy.LoadInline(c.pol)
			if err != nil {
				t.Fatal(err)
			}
			// The policy first, as lang.New installs it, then the files: the
			// file access is wrapped by the policy once.
			r, err := native.DefaultRegistryWithPolicy(pol)
			if err != nil {
				t.Fatal(err)
			}
			mem := capabilities.NewMem()
			if err := mem.WriteFile("/people.csv", []byte("name,age\nann,31\nbob,25\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			native.SetHostFileOps(r, mem)
			r.SetParseFunc(parser.Parse)
			InstallResolver(r)
			var printed bytes.Buffer
			r.Output = &printed
			program, err := parser.Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := native.NewTop(r).Run(program); err != nil {
				t.Fatalf("%s, %s: %v", c.name, where, err)
			}
			text := printed.String()
			if answered := strings.Contains(text, "ann") && !strings.Contains(text, "bob"); answered != c.store {
				t.Errorf("%s, %s: the query answered %s, want an answer: %v", c.name, where, text, c.store)
			}
			if refusal := strings.Contains(text, "store not initialized"); refusal == c.store {
				t.Errorf("%s, %s: the query answered %s, want the missing store named: %v", c.name, where, text, !c.store)
			}
		}
	}
}

// A home reads its importer's input, so every home reads it through the
// importer's one reader; the other slots a module body inherits — the
// environment, the script's arguments, a terminal, a vault — are a home's
// only when its module asks for them.
func TestHomeSharesTheReaderAndAsksForTheRest(t *testing.T) {
	parent := pcovReg(t)
	native.SetHostEnvOps(parent, capabilities.MapEnvOps{Vars: map[string]string{"K": "v"}})
	reader, ok, _ := parent.Capabilities.Get(native.CapStdinLines)
	if !ok || praxis.HostEnvOps(parent) == nil {
		t.Fatalf("test precondition: the importer has a reader (%v) and an environment", ok)
	}
	for _, asks := range []bool{false, true} {
		m := &bodymod.Module{Name: "probe", Body: `export "Probe" {}`, Inherit: asks}
		desc, err := m.Build(bodyHost(), parent)
		if err != nil {
			t.Fatal(err)
		}
		home := desc.Src
		if got, ok, _ := home.Capabilities.Get(native.CapStdinLines); !ok || got != reader {
			t.Errorf("asks=%v: the home does not read through its importer's reader", asks)
		}
		env := praxis.HostEnvOps(home)
		if asks {
			if env == nil {
				t.Fatal("a home that asks has no environment")
			}
			if v, _ := env.Get("K"); v != "v" {
				t.Errorf("a home that asks reads K as %q, want its importer's environment", v)
			}
		}
		if !asks && env != nil {
			t.Error("a home that does not ask has an environment")
		}
	}
}
