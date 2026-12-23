package modules

import (
	"errors"
	"strings"
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// boru:vm is praxis's (praxis/go/modules/vm), and its tests are there.
// These are of the host lang lends it (vm_host.go): the registry each
// sandbox runs on.

// A sandbox imports lang's modules, held to the sandbox's policy: Resolve
// reads the registry's policy, and the profile Vm.run runs under offers
// boru:math-util but not boru:vm. Under an importer's policy that refuses
// boru:math-util, a sandbox whose own policy allows every import may not
// import it either: the two are composed.
func TestVMHostSandboxImportsLangsModulesUnderItsPolicy(t *testing.T) {
	if _, ok := modules["vm"]; ok {
		t.Error("boru:vm is still lang's own")
	}
	r := pcovReg(t)
	if err := pcovErr(t, r, `import "boru:vm" Vm.run "import \"boru:math-util\" 1"`); err != nil {
		t.Errorf("a sandbox importing a module its profile offers: %v", err)
	}
	err := pcovErr(t, r, `import "boru:vm" Vm.run "import \"boru:vm\" 1"`)
	if err == nil || !strings.Contains(err.Error(), `modules.import (policy "sandbox"`) {
		t.Errorf("a sandbox importing a module its profile does not offer: %v, want the sandbox profile's refusal", err)
	}

	pol, err := policy.LoadInline(`{
		name: "no-math"
		scopes: {
			engine: { words: { default: "allow" } }
			modules: { words: { default: "allow" rules: [{ deny: ["import"] where: { module: ["boru:math-util"] } }] } }
		}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	under, err := native.DefaultRegistryWithPolicy(pol)
	if err != nil {
		t.Fatal(err)
	}
	under.SetParseFunc(parser.Parse)
	InstallResolver(under)
	err = pcovErr(t, under, `import "boru:vm" Vm.run-with "import \"boru:math-util\" 1" {scopes: {modules: {words: {default: "allow"}}}}`)
	if err == nil || !strings.Contains(err.Error(), "modules.import") {
		t.Errorf("a sandbox importing a module its importer refuses: %v, want the composed refusal", err)
	}
}

// A sandbox's registry notes each word registered once it is ready, so
// `describe` there shows a word the sandbox defined with its examples
// evaluated, as a program's own registry does (lang.New).
func TestVMHostSandboxNotesItsWordsForDescribe(t *testing.T) {
	r, err := vmSandbox(nil)
	if err != nil {
		t.Fatal(err)
	}
	r.SetParseFunc(parser.Parse)
	r.MarkReady()
	if err := pcovErr(t, r, `def sq fn [[n:Integer] [Integer] [n mul n]]`); err != nil {
		t.Fatal(err)
	}
	if !r.IsHelpWord("sq") {
		t.Error("the sandbox did not note sq for describe")
	}
}

// When the registry a sandbox runs on cannot be built, the word that asked
// for it is refused with the cause.
func TestVMHostRefusesWhenTheSandboxCannotBeBuilt(t *testing.T) {
	noSandbox := errors.New("no sandbox")
	orig := newDefaultRegistryWithPolicy
	newDefaultRegistryWithPolicy = func(policy.Policy, ...func(*native.Registry)) (*native.Registry, error) {
		return nil, noSandbox
	}
	t.Cleanup(func() { newDefaultRegistryWithPolicy = orig })
	err := pcovErr(t, pcovReg(t), `import "boru:vm" Vm.run "1"`)
	if !errors.Is(err, noSandbox) || !strings.Contains(err.Error(), "vm: init sub-engine: ") {
		t.Errorf("Vm.run with no sandbox to run on: %v", err)
	}
}
