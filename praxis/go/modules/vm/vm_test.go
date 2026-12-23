package vm

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// A run answers the last value its program leaves, and None where it
// leaves nothing.
func TestRunAnswersTheLastValue(t *testing.T) {
	r := newLanguage(t)
	answers(t, r, `import "boru:vm" Vm.run "1 2 3"`, "3")
	answers(t, r, `import "boru:vm" Vm.run "def x 1"`, core.Canon([]core.Value{core.NewNone()}))
	answers(t, r, `import "boru:vm" Vm.run ""`, core.Canon([]core.Value{core.NewNone()}))
}

// What a sandbox defines stays in the sandbox.
func TestSandboxIsolatedFromItsImporter(t *testing.T) {
	r := newLanguage(t)
	if _, err := run(t, r, `import "boru:vm" Vm.run-sandbox "def vm-only 42"`); err != nil {
		t.Fatal(err)
	}
	refuses(t, r, `vm-only`, "undefined_word")
}

// A sandbox's policy is composed with its importer's: a word the importer
// is denied is denied in the sandbox, however permissive the policy the
// sandbox is given, and what both allow runs.
func TestRunWithComposesTheImportersPolicy(t *testing.T) {
	parent := loadPolicy(t, `{
		name: "deny-add"
		scopes: {
			engine: { words: { default: "allow" rules: [{ deny: ["add"] }] } }
			modules: { words: { default: "allow" } }
		}
	}`)
	r := languageUnder(t, host(), parent)
	refuses(t, r, `import "boru:vm" {scopes:{engine:{words:{default:"allow"}}}} "1 add 2" Vm.run-with`, "permission denied")
	answers(t, r, `import "boru:vm" {scopes:{engine:{words:{default:"allow"}}}} "10 sub 3" Vm.run-with`, "7")
	refuses(t, r, `import "boru:vm" Vm.run "1 add 2"`, "permission denied")
	answers(t, r, `import "boru:vm" Vm.run "10 sub 3"`, "7")
}

// A sandbox cannot exit its host: an exit its program asks for is an
// ordinary error at the boundary, naming the code it asked for, and not
// an exit request any driver above would honour.
func TestSandboxCannotExitItsHost(t *testing.T) {
	exitNow := func(r *core.Registry) error {
		r.RegisterNativeFunc(core.NativeFunc{
			Name: "exit-now",
			Signatures: []core.Signature{{
				Impl: core.Go(func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
					return nil, core.NewExitError(3, "", core.SrcPos{})
				}),
				BarrierPos: -1,
			}},
		})
		return nil
	}
	r := languageUnder(t, hostWith(exitNow), nil)
	err := refuses(t, r, `import "boru:vm" Vm.run "exit-now"`, "vm: sub-program requested exit with code 3 (a sub-engine cannot exit its host)")
	if _, isExit := core.ExitCode(err); isExit {
		t.Errorf("the sandbox's exit escaped as an exit request: %v", err)
	}
}

// A sandbox has a root context, as a program does: the context holds the
// system store (__sys), which a registry without one lacks.
func TestSandboxHasARootContext(t *testing.T) {
	answers(t, newLanguage(t), `import "boru:vm" Vm.run "context get '__sys' drop 7"`, "7")
}

// A policy that holds a map that holds itself is refused with the
// kernel's refusal itself (evaluation_limit), not one Vm.run-with wraps.
func TestRunWithAnswersTheDepthRefusalUnwrapped(t *testing.T) {
	r := newLanguage(t)
	err := refuses(t, r, `import "boru:vm" def p (flex {}) p set 'self' p drop
{scopes:{engine:{words:{default:'deny' rules:[{allow:['add'] where:{a:[p]}}]}}}} "10 sub 3" Vm.run-with`, "evaluation_limit")
	if strings.Contains(err.Error(), "running Vm.run-with") {
		t.Errorf("the refusal was wrapped: %v", err)
	}
}

// A run's source is parsed with the importer's parser; malformed source
// is refused as the parse's error. (Vm.check answers it as a finding.)
func TestRunRefusesMalformedSource(t *testing.T) {
	refuses(t, newLanguage(t), `import "boru:vm" Vm.run "1 add ((("`, "vm: parse: ")
}

// An error a sandbox's program raises shows the sandbox's source, and so
// does one a function it answers raises when the importer calls it: the
// function was declared in that source.
func TestRunErrorShowsTheSandboxsSource(t *testing.T) {
	r := newLanguage(t)
	refuses(t, r, `import "boru:vm" Vm.run "break"`, "1 | break")
	refuses(t, r, `import "boru:vm" def g (Vm.run "fn [[n:Integer] [Integer Integer] [n]]") g 5`, "1 | fn [[n:Integer] [Integer Integer] [n]]")
}

// A check answers its findings as data: clean source is ok, an undefined
// word an error with its code and severity, an unused def a warning, and
// a syntax error one parse_error finding — never a raised error.
func TestCheckAnswersItsFindingsAsData(t *testing.T) {
	r := newLanguage(t)
	answers(t, r, `import "boru:vm" Vm.check "1 add 2"`, `{ok:true errors:0 warnings:0 diagnostics:[]}`)
	answers(t, r, `import "boru:vm" def c (Vm.check "totally-undefined-word") [c.ok c.errors]`, "[false 1]")
	answers(t, r, `import "boru:vm" ((Vm.check "totally-undefined-word").diagnostics.0).code`, "'undefined_word'")
	answers(t, r, `import "boru:vm" ((Vm.check "totally-undefined-word").diagnostics.0).severity`, "'error'")
	// A finding that is no error is a warning: the report stays ok.
	answers(t, r, `import "boru:vm" def c (Vm.check "1 add 2  def unused 99") [c.ok c.errors c.warnings]`, "[true 0 1]")
	// Malformed source is a finding too, never raised.
	answers(t, r, `import "boru:vm" def c (Vm.check "1 add (((") [c.ok (c.diagnostics.0).code]`, "[false 'parse_error']")
	// A fn body runs when it is called, by when every def exists: its
	// reference to a later def is no finding.
	answers(t, r, `import "boru:vm" (Vm.check "def f fn [[] [Any] [g]] def g fn [[] [Integer] [1]]").ok`, "true")
}

// A hard check error that left no diagnostic still answers ok:false, with
// a check_error finding in its place, so a report is never silently empty:
// `gen` outside a type constructor raises at check time and records none.
func TestCheckSynthesisesAFindingForAnUnrecordedError(t *testing.T) {
	parent := newLanguage(t)
	v, err := checkInSubEngine(host(), parent, parent, "gen [x:Integer]")
	if err != nil {
		t.Fatalf("checkInSubEngine raised: %v", err)
	}
	got := core.Canon([]core.Value{v})
	if !strings.Contains(got, "check_error") || !strings.Contains(got, "ok:false") {
		t.Errorf("want a synthesised check_error finding, got %s", got)
	}
	// The finding's detail shows the error against the checked source.
	if !strings.Contains(got, "1 | gen [x:Integer]") {
		t.Errorf("the finding does not show the source: %s", got)
	}
}

// Depth is of sandboxes in progress: under a limit of one, sandboxes one
// after another each run, a run's and a check's alike.
func TestSandboxesOneAfterAnotherEachRun(t *testing.T) {
	pol := loadPolicy(t, `{
		name: "one-deep"
		scopes: { engine: { words: { default: "allow" } } modules: { words: { default: "allow" } } }
		limits: { maxSubEngineDepth: 1 }
	}`)
	r := languageUnder(t, host(), pol)
	answers(t, r, `import "boru:vm" (Vm.run "1") (Vm.check "2").ok (Vm.run "3") (Vm.check "4").ok`, "1 true 3 true")
}

// Each profile word runs under its own built-in profile.
func TestProfileWordsLoadTheirProfiles(t *testing.T) {
	parent := newLanguage(t)
	var loaded []string
	orig := policyLoad
	policyLoad = func(name string) (policy.Policy, error) {
		loaded = append(loaded, name)
		return orig(name)
	}
	t.Cleanup(func() { policyLoad = orig })
	for name, want := range map[string]string{"vm-run": "sandbox", "vm-run-sandbox": "sandbox", "vm-run-compute": "compute"} {
		loaded = nil
		if _, err := handler(t, parent, name)([]core.Value{core.NewString("1")}, nil, nil, parent); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(loaded) != 1 || loaded[0] != want {
			t.Errorf("%s loaded %v, want %s", name, loaded, want)
		}
	}
}

// severityString renders an unset severity as "info", as the language's
// check summary counts it, and a set one as itself.
func TestSeverityString(t *testing.T) {
	if got := severityString(""); got != "info" {
		t.Errorf(`severityString("") = %q, want "info"`, got)
	}
	if got := severityString(core.SeverityWarning); got != string(core.SeverityWarning) {
		t.Errorf("severityString(warning) = %q", got)
	}
}

// handler is the Go handler of the named native of boru:vm for parent,
// driven directly to reach the arms a dispatch can never feed: a source
// that is not a concrete String, a policy that is a carrier.
func handler(t *testing.T, parent *core.Registry, name string) core.Handler {
	t.Helper()
	for _, nf := range natives(host(), parent) {
		if nf.Name == name {
			return nf.Signatures[0].DispatchHandler()
		}
	}
	t.Fatalf("no native %q", name)
	return nil
}

// Each word refuses a source that is not a concrete String.
func TestHandlersRefuseASourceThatIsNotAString(t *testing.T) {
	parent := newLanguage(t)
	notAString := core.NewTypeLiteral(core.TString)
	policyMap := core.NewMap(core.NewOrderedMap())
	for name, args := range map[string][]core.Value{
		"vm-run":         {notAString},
		"vm-run-sandbox": {notAString},
		"vm-run-compute": {notAString},
		"vm-parse":       {notAString},
		"vm-check":       {notAString},
		"vm-run-with":    {notAString, policyMap},
	} {
		if _, err := handler(t, parent, name)(args, nil, nil, parent); err == nil {
			t.Errorf("%s ran a source that is not a concrete String", name)
		}
	}
}

// The three profile words refuse to run when their profile does not load
// (the built-in profiles always load; the seam stands in for one that
// does not).
func TestProfileWordsRefusedWhenTheProfileDoesNotLoad(t *testing.T) {
	parent := newLanguage(t)
	orig := policyLoad
	policyLoad = func(string) (policy.Policy, error) { return nil, errBoom }
	t.Cleanup(func() { policyLoad = orig })
	for _, name := range []string{"vm-run", "vm-run-sandbox", "vm-run-compute"} {
		_, err := handler(t, parent, name)([]core.Value{core.NewString("1")}, nil, nil, parent)
		if err == nil || !strings.Contains(err.Error(), errBoom.Error()) {
			t.Errorf("%s: %v, want the profile's load error", name, err)
		}
	}
}

// errBoom is a stand-in failure.
var errBoom = errorString("boom")

type errorString string

func (e errorString) Error() string { return string(e) }

// Vm.run-with refuses a policy that is a carrier, not a map, naming
// itself.
func TestRunWithRefusesACarrierPolicy(t *testing.T) {
	parent := newLanguage(t)
	args := []core.Value{core.NewString("1"), core.NewDynamicCarrier(core.TMap)}
	if _, err := handler(t, parent, "vm-run-with")(args, nil, nil, parent); err == nil || !strings.Contains(err.Error(), "running Vm.run-with: ") {
		t.Errorf("a carrier policy: %v", err)
	}
}

// policyFromMapValue refuses what is not a concrete map, and a map that
// holds itself is refused as past the depth bound, unwrapped, so the word
// answers evaluation_limit — never read as an empty policy, which allows
// every word (NUR535).
func TestPolicyFromMapValueRefusals(t *testing.T) {
	if _, err := policyFromMapValue(core.NewDynamicCarrier(core.TMap)); err == nil || !strings.Contains(err.Error(), "type literal or carrier") {
		t.Errorf("a carrier: %v", err)
	}
	if _, err := policyFromMapValue(core.NewInteger(5)); err == nil {
		t.Error("an Integer was read as a policy")
	}
	pm := core.NewOrderedMap()
	pm.Set("scopes", selfMap())
	if _, err := policyFromMapValue(core.NewMap(pm)); !core.IsValueTooDeep(err) {
		t.Errorf("a map that holds itself: %v, want the refusal, unwrapped", err)
	}
}
