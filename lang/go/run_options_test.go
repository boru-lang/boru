package lang

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// runWithOptions runs src on an instance made with o, and renders what it
// leaves.
func runWithOptions(t *testing.T, o Options, src string) (string, error) {
	t.Helper()
	b, err := New(o)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	out, err := b.RunInterpValues(src)
	parts := make([]string, len(out))
	for i, v := range out {
		parts[i] = v.String()
	}
	return strings.Join(parts, " "), err
}

// wantEvaluationLimit fails unless err is an evaluation_limit error whose
// detail holds want.
func wantEvaluationLimit(t *testing.T, what string, err error, want string) {
	t.Helper()
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "evaluation_limit" || !strings.Contains(be.Detail, want) {
		t.Fatalf("%s: err = %v, want evaluation_limit with %q", what, err, want)
	}
}

// NUR529 at a small scale. Each turn of the outer loop hands add a group,
// and the group's steps are counted in a scope of its own, under the scope
// limit: so the scope limit does not end the program, however many turns
// it takes. The run's count does — and a program that fits it runs as it
// did.
func TestRunStepsBoundTheProgram(t *testing.T) {
	const src = `for [0 10] [ 0 add (for [0 3000] [ 5 drop ] 5) drop ] 7`
	if out, err := runWithOptions(t, Options{}, src); err != nil || out != "7" {
		t.Fatalf("no limits: %s / %v", out, err)
	}
	if out, err := runWithOptions(t, Options{Steps: 20_000}, src); err != nil || out != "7" {
		t.Fatalf("a scope limit the program is ten times over: %s / %v", out, err)
	}
	_, err := runWithOptions(t, Options{Steps: 20_000, Run: RunOptions{Steps: 20_000}}, src)
	wantEvaluationLimit(t, "the run's count", err, "the run's step limit of 20000")
	if out, err := runWithOptions(t, Options{Run: RunOptions{Steps: 1_000_000}}, src); err != nil || out != "7" {
		t.Fatalf("a run count the program fits: %s / %v", out, err)
	}
}

// Depth and Stack are the nesting guard's limits, set on the instance; at
// zero each is the kernel's default.
func TestRunDepthAndStackOptions(t *testing.T) {
	b, err := New(Options{Run: RunOptions{Steps: 5, Depth: 7, Stack: 64 << 10}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if r := b.registry; r.RunStepLimit() != 5 || r.RunDepthLimit() != 7 || r.EvalStackLimit() != 64<<10 {
		t.Fatalf("limits set: steps %d, depth %d, stack %d", r.RunStepLimit(), r.RunDepthLimit(), r.EvalStackLimit())
	}
	b, err = New(Options{Run: RunOptions{Steps: -1, Depth: -1, Stack: -1}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if r := b.registry; r.RunStepLimit() != 0 || r.RunDepthLimit() != core.DefaultRunDepthLimit ||
		r.EvalStackLimit() != core.DefaultEvalStackLimit {
		t.Fatalf("limits below 1 leave the defaults: steps %d, depth %d, stack %d",
			r.RunStepLimit(), r.RunDepthLimit(), r.EvalStackLimit())
	}

	// A function that calls itself from an error handler nests a run a
	// level at each call (lang/go/test/nesting_test.go).
	const handler = `def f fn [[n:Integer][Any][ if (n gt 0) [ do [ raise 'x' ] error [ drop f (n sub 1) ] ] [ 0 ] ]] f %d`
	depth := Options{Run: RunOptions{Depth: 60}}
	if out, err := runWithOptions(t, depth, fmt.Sprintf(handler, 5)); err != nil || out != "0" {
		t.Fatalf("five levels under a depth of sixty: %s / %v", out, err)
	}
	_, err = runWithOptions(t, depth, fmt.Sprintf(handler, 200))
	wantEvaluationLimit(t, "two hundred levels under a depth of sixty", err, "nested too deeply")
	if out, err := runWithOptions(t, Options{}, fmt.Sprintf(handler, 200)); err != nil || out != "0" {
		t.Fatalf("two hundred levels under the default depth: %s / %v", out, err)
	}

	// A literal around each call holds stack, and no run.
	const literal = `def f fn [[n:Integer][Any][ if (n gt 0) [ [ (f (n sub 1)) ] ] [ 0 ] ]] f %d`
	stack := Options{Run: RunOptions{Stack: 64 << 10}}
	if out, err := runWithOptions(t, stack, fmt.Sprintf(literal, 3)); err != nil || out != "[[[0]]]" {
		t.Fatalf("three literals deep under 64 KiB: %s / %v", out, err)
	}
	_, err = runWithOptions(t, stack, fmt.Sprintf(literal, 200))
	wantEvaluationLimit(t, "two hundred literals deep under 64 KiB", err, "nested too deeply")
	if out, err := runWithOptions(t, Options{}, fmt.Sprintf(literal, 200)); err != nil || !strings.HasPrefix(out, "[[[[") {
		t.Fatalf("two hundred literals deep under the default stack: %.40s / %v", out, err)
	}
}
