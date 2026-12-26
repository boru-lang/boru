package vm

import (
	"bytes"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// boru:vm builds on a language praxis assembles, without lang: its one
// namespace is Vm, each export carrying its provenance, summary and
// examples; its docs name exactly the words it exports, its examples only
// those, and each example parses once its commentary is off.
func TestModuleExportsTheDocumentedWords(t *testing.T) {
	m := Module(host())
	if m.Name != "vm" {
		t.Errorf("name %q, want vm", m.Name)
	}
	desc, err := m.Resolve(newLanguage(t))
	if err != nil {
		t.Fatal(err)
	}
	if desc.Ref != "boru:vm" || desc.Kind != "native" {
		t.Errorf("ref %q kind %q, want boru:vm native", desc.Ref, desc.Kind)
	}
	if got := slices.Sorted(maps.Keys(desc.Exports)); !slices.Equal(got, []string{"Vm"}) {
		t.Fatalf("namespaces %v, want Vm", got)
	}
	exports := desc.Exports["Vm"]
	for _, key := range exports.Keys() {
		v, _ := exports.Get(key)
		fn, ok := core.FnDefCopy(v.Data())
		if !ok {
			t.Errorf("Vm.%s is not a function", key)
			continue
		}
		if fn.Module != "boru:vm" || fn.Export != "Vm" || fn.Doc != m.Docs[key] {
			t.Errorf("Vm.%s: provenance %s %s, summary %q", key, fn.Module, fn.Export, fn.Doc)
		}
		if !slices.Equal(fn.Examples, m.Examples[key]) {
			t.Errorf("Vm.%s: describe shows %q", key, fn.Examples)
		}
	}
	if got, docs := slices.Sorted(slices.Values(exports.Keys())), slices.Sorted(maps.Keys(m.Docs)); !slices.Equal(got, docs) {
		t.Errorf("exports %v, docs %v", got, docs)
	}
	if len(m.Examples) == 0 {
		t.Error("no examples")
	}
	for key, lines := range m.Examples {
		if _, ok := exports.Get(key); !ok {
			t.Errorf("Examples[%q]: no export of that name", key)
		}
		if _, err := parser.Parse(exampleSource(lines)); err != nil {
			t.Errorf("Examples[%q] does not parse: %v", key, err)
		}
	}
}

// exampleSource is an example's lines without their `;#` commentary.
func exampleSource(lines []string) string {
	var kept []string
	for _, line := range lines {
		if i := strings.Index(line, ";#"); i >= 0 {
			line = line[:i]
		}
		if strings.TrimSpace(line) != "" {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// Vm.run-with's first position is the source and its second the policy,
// as the package documents it: on the stack the source is on top, and
// written after the word the source comes first.
func TestRunWithBindsTheSourceFirst(t *testing.T) {
	r := newLanguage(t)
	answers(t, r, `import "boru:vm" {scopes:{engine:{words:{default:"allow"}}}} "10 sub 3" Vm.run-with`, "7")
	answers(t, r, `import "boru:vm" Vm.run-with "10 sub 3" {scopes:{engine:{words:{default:"allow"}}}}`, "7")
}

// A host that lends no sandbox has no boru:vm to offer: the import is
// refused, naming the module.
func TestModuleRefusedWithoutASandbox(t *testing.T) {
	if _, err := Module(Host{}).Build(newLanguage(t)); err == nil || !strings.HasPrefix(err.Error(), "vm: ") {
		t.Errorf("build without a sandbox: %v", err)
	}
}

// An importer with no parser cannot read a sandbox's source: the import is
// refused, naming the module.
func TestModuleRefusedWithoutAParser(t *testing.T) {
	r := newLanguage(t)
	r.ParseFunc = nil
	if _, err := Module(host()).Build(r); err == nil || !strings.Contains(err.Error(), "vm: parser not configured") {
		t.Errorf("build without a parser: %v", err)
	}
}

// What the host's Sandbox answers as an error is the sandbox's refusal, a
// run's and a check's alike, wrapped so the word says where it came from.
func TestSandboxRefusedByTheHost(t *testing.T) {
	refusal := errors.New("no sandbox today")
	h := Host{Sandbox: func(policy.Policy) (*core.Registry, error) { return nil, refusal }}
	r := languageUnder(t, h, nil)
	for _, src := range []string{`import "boru:vm" Vm.run "1"`, `import "boru:vm" Vm.check "1"`} {
		_, err := run(t, r, src)
		if !errors.Is(err, refusal) || !strings.Contains(err.Error(), "vm: init sub-engine: ") {
			t.Errorf("%s: %v, want the host's refusal, wrapped", src, err)
		}
	}
}

// The module readies the registry its host lends — the importer's parser,
// marked ready, its root context — and hands it the hooks that observe
// the importer's run: the coverage hook and the warning hook among them.
func TestSandboxReadiedAndObservedAsItsImporter(t *testing.T) {
	var lent *core.Registry
	inner := host()
	h := Host{Sandbox: func(pol policy.Policy) (*core.Registry, error) {
		r, err := inner.Sandbox(pol)
		lent = r
		return r, err
	}}
	parent := languageUnder(t, h, nil)
	var warned string
	parent.Warn = func(_ *core.Registry, msg string) { warned = msg }
	defer parent.ArmCoverageHook(func(string, int) {})()
	answers(t, parent, `import "boru:vm" Vm.run "def x 20 x add 1"`, "21")
	if lent.ParseFunc == nil {
		t.Error("the sandbox has no parser")
	}
	if !lent.CoverageArmed() {
		t.Error("the importer's coverage hook did not reach the sandbox")
	}
	lent.Warn(lent, "from the sandbox")
	if warned != "from the sandbox" {
		t.Errorf("the importer's warning hook did not reach the sandbox (heard %q)", warned)
	}
}

// A sandbox reaches what the registry running it reaches, in place of
// what its host built its registry with: the host's registry here writes
// nowhere and has no files, and the sandbox prints where its caller
// prints, reads its caller's files under its own policy, and keeps its
// caller's clock. A check's sandbox is lent the same.
func TestSandboxIsLentWhatItsCallerReaches(t *testing.T) {
	var lent *core.Registry
	inner := host()
	h := Host{Sandbox: func(pol policy.Policy) (*core.Registry, error) {
		r, err := inner.Sandbox(pol)
		lent = r
		return r, err
	}}
	parent := languageUnder(t, h, nil)
	var out bytes.Buffer
	parent.Output = &out
	frozen := capabilities.FixedClock{T: time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)}
	praxis.SetHostClock(parent, frozen)
	mem := capabilities.NewMem()
	if err := mem.WriteFile("/data.txt", []byte("the caller's"), 0o644); err != nil {
		t.Fatal(err)
	}
	praxis.SetHostFileOps(parent, mem)

	answers(t, parent, `import "boru:vm" Vm.run "print \"from the sandbox\" 1"`, "1")
	if out.String() != "from the sandbox\n" {
		t.Errorf("the caller's output holds %q, want the sandbox's line", out.String())
	}
	if got := praxis.EffectiveClock(lent); got != capabilities.Clock(frozen) {
		t.Errorf("the sandbox's clock is %v, want its caller's", got)
	}
	// Under the profile Vm.run runs under, the caller's files are refused…
	if _, err := praxis.HostFileOps(lent).ReadFile("/data.txt"); err == nil || !strings.Contains(err.Error(), `policy "sandbox"`) {
		t.Errorf("a read under the sandbox profile: %v, want that profile's refusal", err)
	}
	// …and under a policy that allows file access they are read.
	answers(t, parent, `import "boru:vm" {scopes:{engine:{words:{default:"allow"}}}} "1" Vm.run-with`, "1")
	if got, err := praxis.HostFileOps(lent).ReadFile("/data.txt"); err != nil || string(got) != "the caller's" {
		t.Errorf("the sandbox read %q, %v, want its caller's file", got, err)
	}

	answers(t, parent, `import "boru:vm" (Vm.check "1") get "ok"`, "true")
	if got, err := praxis.HostFileOps(lent).ReadFile("/data.txt"); err != nil || string(got) != "the caller's" {
		t.Errorf("a check's sandbox read %q, %v, want its caller's file", got, err)
	}
	if lent.Output != parent.Output {
		t.Error("a check's sandbox does not write where its caller does")
	}
}

// The registry lent from is the one running the word, which is not always
// the one that imported boru:vm: an `await` branch runs on a fork of it,
// writing to a stream of its own, and a sandbox the branch runs writes
// there.
func TestSandboxIsLentFromTheRegistryRunningTheWord(t *testing.T) {
	parent := newLanguage(t)
	var importers, branchs bytes.Buffer
	parent.Output = &importers
	answers(t, parent, `import "boru:vm" 1`, "1")
	branch := parent.ForkConcurrent()
	branch.Output = &branchs
	answers(t, branch, `Vm.run "print \"from the sandbox\" 1"`, "1")
	if branchs.String() != "from the sandbox\n" || importers.Len() != 0 {
		t.Errorf("the branch's output holds %q and the importer's %q, want the line in the branch's", branchs.String(), importers.String())
	}
}

// A registry that marking ready leaves with an error is refused, as the
// host's own refusal is: here a finishing step that fails.
func TestSandboxRefusedWhenItCannotBeReadied(t *testing.T) {
	failing := func(r *core.Registry) error {
		r.AddFinisher("fails", func(*core.Registry, map[string]bool) error { return errBoom })
		return nil
	}
	r := languageUnder(t, hostWith(failing), nil)
	for _, src := range []string{`import "boru:vm" Vm.run "1"`, `import "boru:vm" Vm.check "1"`} {
		_, err := run(t, r, src)
		if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "vm: init sub-engine: ") {
			t.Errorf("%s: %v, want the finishing step's error, wrapped", src, err)
		}
	}
}
