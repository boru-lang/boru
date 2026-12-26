package debug

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Debug.disasm compiles its body on a registry the host lends
// (Host.NewRegistry), asking for a fresh one at each call, and answers the
// compiled form as text. The body is the calling program's code, so the
// host is asked for a registry for the one that runs the word — which is
// how a host holds the compile to that program's policy.
func TestDisasmCompilesOnTheLentRegistry(t *testing.T) {
	var builtFor []*core.Registry
	h := Host{NewRegistry: func(parent *core.Registry) (*core.Registry, error) {
		builtFor = append(builtFor, parent)
		return bare()
	}}
	r := languageOn(t, h)
	out, err := run(t, r, `import "boru:debug" Debug.disasm [ 1 add 2 ] Debug.disasm [ 3 ]`)
	if err != nil {
		t.Fatal(err)
	}
	if got := core.Canon(out); got != `'1 2 add' '3'` {
		t.Errorf("Debug.disasm answered %s", got)
	}
	if len(builtFor) != 2 {
		t.Fatalf("NewRegistry called %d times for two calls of Debug.disasm", len(builtFor))
	}
	for i, parent := range builtFor {
		if parent != r {
			t.Errorf("call %d: the registry was built for %p, want the one running the word (%p)", i, parent, r)
		}
	}
}

// The compile runs the body on the lent registry, recording what it does,
// so the registry is given its root context first: a body that reads the
// context compiles.
func TestDisasmGivesTheRegistryItsRootContext(t *testing.T) {
	out, err := run(t, newLanguage(t), `import "boru:debug" Debug.disasm [ context get "__sys" ]`)
	if err != nil || core.Canon(out) != `'context "__sys" get'` {
		t.Errorf("Debug.disasm of a body that reads the context: %s / %v", core.Canon(out), err)
	}
}

// A registry the host has readied itself — parser, marked ready, root
// context — is taken as it is: readying it again changes nothing.
func TestDisasmTakesAReadiedRegistry(t *testing.T) {
	r := languageOn(t, Host{NewRegistry: forAnyParent(language)})
	answersDisasm(t, r)
}

// What the host answers as an error is the word's refusal, and so is the
// error marking the lent registry ready leaves it with: here a finishing
// step that fails.
func TestDisasmRefusedWithTheHostsError(t *testing.T) {
	for name, newRegistry := range map[string]func() (*core.Registry, error){
		"the host cannot build it": func() (*core.Registry, error) { return nil, errBoom },
		"it cannot be readied": func() (*core.Registry, error) {
			sub, err := bare()
			if err != nil {
				return nil, err
			}
			sub.AddFinisher("fails", func(*core.Registry, map[string]bool) error { return errBoom })
			return sub, nil
		},
	} {
		r := languageOn(t, Host{NewRegistry: forAnyParent(newRegistry)})
		if _, err := run(t, r, `import "boru:debug" Debug.disasm [ 1 add 2 ]`); !errors.Is(err, errBoom) {
			t.Errorf("%s: %v, want the host's error", name, err)
		}
	}
}

// The compile runs inside the word, so what it nests is counted with its
// caller's: it is one run beside the caller's, refused under a limit of
// one run and answered under two, and the count is empty after either.
func TestDisasmCountsItsNestingWithItsCaller(t *testing.T) {
	const src = `import "boru:debug" Debug.disasm [ 1 add 2 ]`
	r := newLanguage(t)
	r.SetRunDepthLimit(2)
	answersDisasm(t, r)
	r = newLanguage(t)
	r.SetRunDepthLimit(1)
	_, err := run(t, r, src)
	if err == nil || !strings.Contains(err.Error(), "Debug.disasm") || !strings.Contains(err.Error(), "nested too deeply") {
		t.Errorf("Debug.disasm under a limit of one run: %v, want it refused", err)
	}
	if stack, runs := r.EvalNesting(); stack != 0 || runs != 0 {
		t.Errorf("the count holds %d bytes in %d runs after the run", stack, runs)
	}
}

// answersDisasm runs Debug.disasm on r and fails the test unless it
// answers the compiled form, leaving r's count empty.
func answersDisasm(t *testing.T, r *core.Registry) {
	t.Helper()
	out, err := run(t, r, `import "boru:debug" Debug.disasm [ 1 add 2 ]`)
	if err != nil || core.Canon(out) != `'1 2 add'` {
		t.Errorf("Debug.disasm: %s / %v, want '1 2 add'", core.Canon(out), err)
	}
	if stack, runs := r.EvalNesting(); stack != 0 || runs != 0 {
		t.Errorf("the count holds %d bytes in %d runs after the run", stack, runs)
	}
}
