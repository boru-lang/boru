package timeutil

// await refuses a stateful container its branches would share, in every
// mode, and finds the container however a branch reaches it: named in the
// body, through a function's body, or through what a function captured.
// lang's await_branch_isolation_test.go runs the same rules through whole
// programs; these drive the walk with values built here, so the module's
// own tests hold it.

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// newFlexMap is an empty FlexMap: a container written in place.
func newFlexMap() core.Value { return core.NewFlexMap(core.NewOrderedMap()) }

// branch is a branch body of the words given.
func branch(words ...string) core.Value {
	toks := make([]core.Value, len(words))
	for i, w := range words {
		toks[i] = core.NewWord(w)
	}
	return core.NewList(toks)
}

// notSendable reports whether err is await's refusal naming name.
func notSendable(err error, name string) bool {
	var be *core.BoruError
	return errors.As(err, &be) && be.Code == "not_sendable" && strings.Contains(be.Detail, "`"+name+"`")
}

// Every mode forks its branches through the one check, so every mode
// refuses a branch that names a shared FlexMap, and none runs a branch.
func TestAwaitRefusesASharedContainerInEveryMode(t *testing.T) {
	r := wordsRegistry(t)
	r.Defs.Push("m", newFlexMap())
	elems := []core.Value{branch("m"), branch("m")}
	for _, mode := range []string{"all", "full", "first", "any"} {
		out, err := awaitRunner(mode)(r, elems)
		if !notSendable(err, "m") || out != nil {
			t.Errorf("%s: %v, %v; want the refusal naming m", mode, out, err)
		}
	}
	// A branch that reaches nothing stateful runs.
	if out, err := awaitRunner("all")(r, []core.Value{core.NewList([]core.Value{core.NewInteger(1)})}); err != nil || len(out) != 1 {
		t.Errorf("a branch over a scalar: %v, %v; want it to run", out, err)
	}
}

// fnValue is a function whose one definition has the body given and
// captured the bindings given.
func fnValue(name string, body []core.Value, captured ...core.CapturedBinding) core.Value {
	return core.NewFunction(core.FnDefInfo{
		Name:       name,
		Signatures: []core.Signature{{Impl: &core.BoruImpl{Body: body}}},
		Captured:   captured,
	})
}

// A function the branch calls is followed: into what it captured — a
// binding of an enclosing fn travels inside the Function value — and
// into its body, where a module-level container is reached only by name.
// The refusal names the container, not the function that reached it.
func TestAwaitFollowsAFunction(t *testing.T) {
	r := wordsRegistry(t)
	r.Defs.Push("w1", fnValue("w1", nil, core.CapturedBinding{Name: "box", Value: newFlexMap()}))
	if name, kind, err := branchSharingViolation(r, []core.Value{branch("w1")}); err != nil || name != "box" || kind != "FlexMap" {
		t.Errorf("through a capture = %q, %q, %v; want box, FlexMap", name, kind, err)
	}

	r = wordsRegistry(t)
	r.Defs.Push("m", newFlexMap())
	r.Defs.Push("w2", fnValue("w2", []core.Value{core.NewWord("m"), core.NewWord("drop")}))
	if name, kind, err := branchSharingViolation(r, []core.Value{branch("w2")}); err != nil || name != "m" || kind != "FlexMap" {
		t.Errorf("through a body = %q, %q, %v; want m, FlexMap", name, kind, err)
	}

	// A function that reaches nothing stateful, capturing a scalar, and a
	// recursive one: the walk ends, and finds nothing.
	r = wordsRegistry(t)
	r.Defs.Push("w3", fnValue("w3", []core.Value{core.NewWord("w3")}, core.CapturedBinding{Name: "n", Value: core.NewInteger(1)}))
	if name, _, err := branchSharingViolation(r, []core.Value{branch("w3")}); err != nil || name != "" {
		t.Errorf("a function reaching nothing stateful = %q, %v; want nothing", name, err)
	}
}

// true, false and none are no references: a branch that writes them does
// not go opaque, so it is not checked against the whole scope, where an
// unresolved name is.
func TestAwaitLiteralWordsAreNotOpaque(t *testing.T) {
	for name, want := range map[string]bool{"true": false, "false": false, "none": false, "nowhere": true} {
		if got := branchRefIsOpaque(name); got != want {
			t.Errorf("branchRefIsOpaque(%q) = %v, want %v", name, got, want)
		}
	}
	r := wordsRegistry(t)
	r.Defs.Push("m", newFlexMap()) // in scope, and no branch names it
	if name, _, err := branchSharingViolation(r, []core.Value{branch("true", "false", "none")}); err != nil || name != "" {
		t.Errorf("a branch of literal words = %q, %v; want nothing", name, err)
	}
	if name, _, err := branchSharingViolation(r, []core.Value{branch("nowhere")}); err != nil || name != "m" {
		t.Errorf("a branch with an unresolved name = %q, %v; want m, from the scope", name, err)
	}
}
