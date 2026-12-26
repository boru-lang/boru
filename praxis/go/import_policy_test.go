package praxis

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The gate a host puts in front of the native modules it offers
// (PolicyResolver): what the policy on the importing registry lets
// through to the resolver behind it, and the code a refusal carries.

// recordingResolver stands for the resolver behind the gate: it answers
// every name with a descriptor naming it, and records the names it was
// asked for and the registry each was asked on.
type recordingResolver struct {
	names   []string
	parents []*core.Registry
}

func (rr *recordingResolver) resolve(name string, parent *core.Registry) (core.ModuleDesc, error) {
	rr.names = append(rr.names, name)
	rr.parents = append(rr.parents, parent)
	return core.ModuleDesc{Ref: "boru:" + name, Kind: "native"}, nil
}

// With no policy the gate asks nothing: next answers every name, on the
// importing registry.
func TestPolicyResolverWithoutAPolicy(t *testing.T) {
	r := newRegistry(t)
	var next recordingResolver
	resolve := PolicyResolver(next.resolve)
	desc, err := resolve("math-util", r)
	if err != nil || desc.Ref != "boru:math-util" {
		t.Fatalf("resolve(math-util) = %+v, %v; want next's descriptor", desc, err)
	}
	if len(next.names) != 1 || next.names[0] != "math-util" || next.parents[0] != r {
		t.Fatalf("next was asked %v on %v, want math-util on the importing registry", next.names, next.parents)
	}
}

// A policy that allows the import passes it on, and next's own refusal (a
// name it has no module for) comes back as next gave it.
func TestPolicyResolverPassesWhatThePolicyAllows(t *testing.T) {
	r := newRegistry(t)
	SetHostPolicy(r, inlinePolicy(t, `{name: "open", scopes: {modules: {words: {default: "allow"}}}}`))
	var next recordingResolver
	if _, err := PolicyResolver(next.resolve)("array-util", r); err != nil {
		t.Fatalf("an allowed import was refused: %v", err)
	}
	unknown := errors.New("unknown native module: boru:nope")
	_, err := PolicyResolver(func(string, *core.Registry) (core.ModuleDesc, error) {
		return core.ModuleDesc{}, unknown
	})("nope", r)
	if err != unknown {
		t.Fatalf("next's refusal came back as %v, want it unchanged", err)
	}
}

// A refusal is coded and names the rule or flag that refused it, and the
// resolver behind the gate is never asked.
func TestPolicyResolverRefusals(t *testing.T) {
	cases := []struct {
		name     string
		policy   string
		module   string
		wantCode string
		wantText string
	}{
		{"the modules scope denies the import",
			`{name: "no-modules", scopes: {modules: {words: {default: "deny"}}}}`,
			"math-util", "permission_denied", "modules"},
		{"an allow rule admits another module only",
			`{name: "only-math", scopes: {modules: {words: {default: "deny", rules: [{allow: ["import"], where: {module: ["boru:math-util"]}}]}}}}`,
			"array-util", "permission_denied", "boru:array-util"},
		// The kind is always given: a rule on it applies to a native
		// import, which an absent argument would let pass vacuously.
		{"an admission of file modules only refuses a native one",
			`{name: "files-only", scopes: {modules: {words: {default: "deny", rules: [{allow: ["import"], where: {kind: ["file"]}}]}}}}`,
			"math-util", "permission_denied", "native"},
		{"the modules scope is uninstalled",
			`{name: "no-modules-at-all", scopes: {modules: {install: false}}}`,
			"math-util", "capability_not_installed", "modules.install=false"},
		{"the module's own subscope is uninstalled",
			`{name: "no-math-module", scopes: {modules: {scopes: {"boru:math-util": {install: false}}}}}`,
			"math-util", "capability_not_installed", "modules.scopes.boru:math-util.install=false"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRegistry(t)
			SetHostPolicy(r, inlinePolicy(t, c.policy))
			var next recordingResolver
			desc, err := PolicyResolver(next.resolve)(c.module, r)
			if err == nil {
				t.Fatalf("import of boru:%s passed: %+v", c.module, desc)
			}
			if got := refusalCode(t, err); got != c.wantCode {
				t.Errorf("refusal code = %q, want %q (%v)", got, c.wantCode, err)
			}
			if !strings.Contains(err.Error(), c.wantText) {
				t.Errorf("refusal %q does not name %q", err, c.wantText)
			}
			if desc.Ref != "" || len(next.names) != 0 {
				t.Errorf("a refused import reached next (%v) or answered a descriptor (%+v)", next.names, desc)
			}
		})
	}
}

// The admitted cases beside the refusals: the allow rule's own module, a
// file-only rule's deny that leaves a native module alone, and a sibling
// of an uninstalled module.
func TestPolicyResolverAdmissions(t *testing.T) {
	cases := []struct {
		name, policy, module string
	}{
		{"the allow rule's module",
			`{name: "only-math", scopes: {modules: {words: {default: "deny", rules: [{allow: ["import"], where: {module: ["boru:math-util"]}}]}}}}`,
			"math-util"},
		{"a native module past a deny of file modules",
			`{name: "nofile", scopes: {modules: {words: {default: "allow", rules: [{deny: ["import"], where: {kind: ["file"]}}]}}}}`,
			"math-util"},
		{"a sibling of an uninstalled module",
			`{name: "no-math-module", scopes: {modules: {scopes: {"boru:math-util": {install: false}}}}}`,
			"array-util"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRegistry(t)
			SetHostPolicy(r, inlinePolicy(t, c.policy))
			var next recordingResolver
			if _, err := PolicyResolver(next.resolve)(c.module, r); err != nil {
				t.Fatalf("import of boru:%s refused: %v", c.module, err)
			}
			if len(next.names) != 1 || next.names[0] != c.module {
				t.Fatalf("next was asked %v, want [%s]", next.names, c.module)
			}
		})
	}
}

// A registry that is loading a module the host itself wrote (LibraryLoad)
// imports what its policy refuses a program: the module's own subscope
// uninstalled, and the import denied outright. The admission lasts for the
// load: once done is called the gate refuses that registry as it did
// before, and it never reaches another registry holding the same policy.
func TestPolicyResolverAdmitsALibraryLoad(t *testing.T) {
	for name, policy := range map[string]string{
		"the import denied":      `{name: "no-modules", scopes: {modules: {words: {default: "deny"}}}}`,
		"the module uninstalled": `{name: "no-math-module", scopes: {modules: {scopes: {"boru:math-util": {install: false}}}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			pol := inlinePolicy(t, policy)
			home, program := newRegistry(t), newRegistry(t)
			SetHostPolicy(home, pol)
			SetHostPolicy(program, pol)
			var next recordingResolver
			resolve := PolicyResolver(next.resolve)
			refused := func(r *core.Registry) bool {
				_, err := resolve("math-util", r)
				return err != nil
			}

			if !refused(home) {
				t.Fatal("the policy does not refuse the import: the case tests nothing")
			}
			done := LibraryLoad(home)
			if refused(home) {
				t.Error("a registry loading the host's own module was refused the module's import")
			}
			if !refused(program) {
				t.Error("the admission reached a registry that is not loading")
			}
			done()
			if !refused(home) {
				t.Error("the admission outlasted the load")
			}
			if len(next.names) != 1 || next.parents[0] != home {
				t.Errorf("next was asked %d times, want once, for the loading registry", len(next.names))
			}
		})
	}
}

// The mark admits imports and nothing else: the registry's policy is
// still its policy while it loads, so a word of an imported module is
// held to it then as afterwards.
func TestLibraryLoadLeavesThePolicyInPlace(t *testing.T) {
	pol := inlinePolicy(t, `{name: "no-net", scopes: {network: {install: false}}}`)
	home := newRegistry(t)
	SetHostPolicy(home, pol)
	done := LibraryLoad(home)
	defer done()
	if HostPolicy(home) != pol {
		t.Fatal("a loading registry lost its policy")
	}
	if HostPolicy(home).Installed("network") {
		t.Error("a loading registry gained a capability its policy leaves out")
	}
}
