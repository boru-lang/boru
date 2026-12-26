// commitgate_test.go holds the commit gate (scripts/commit-gate.sh) to
// what it decides to run.
//
// The gate runs what the change touched, so what it must never do is
// decide, quietly, that less was touched than was. It did: its test of the
// changed files missed matches once the list was longer than a pipe
// holds, and under COMMIT_GATE_ALL=1 — "every lane whatever changed" — it
// ran nine of the twenty modules and passed. COMMIT_GATE_PLAN=1 prints
// what the gate would run without running it, and this reads that.
package docexamples

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// gatePlan is the lanes the gate would run, as its `would run:` lines name
// them.
func gatePlan(t *testing.T, env ...string) []string {
	t.Helper()
	run := runRepoScript(t, "commit-gate.sh", append([]string{"COMMIT_GATE_PLAN=1", "COMMIT_GATE_ALL="}, env...))
	if run.exit != 0 || !strings.Contains(run.stdout, "a plan only (COMMIT_GATE_PLAN=1): nothing was run") {
		t.Fatalf("the gate's plan: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	var lanes []string
	for _, line := range strings.Split(run.stdout, "\n") {
		if lane, ok := strings.CutPrefix(line, "==> [commit-gate] would run: "); ok {
			lanes = append(lanes, lane)
		}
	}
	return lanes
}

// makefileModules is the Makefile's MODULES list: the modules the gate
// knows.
func makefileModules(t *testing.T) []string {
	t.Helper()
	makefile, err := os.ReadFile(filepath.Join(docRoot(), "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^MODULES := (.*)$`).FindSubmatch(makefile)
	if m == nil {
		t.Fatal("the Makefile has no MODULES list")
	}
	modules := strings.Fields(string(m[1]))
	if len(modules) < 10 {
		t.Fatalf("the Makefile's MODULES list is %v", modules)
	}
	return modules
}

// TestCommitGateRunsEveryLaneWhenAskedTo: with COMMIT_GATE_ALL=1 the change
// is every file of the repository — a list far longer than a pipe holds —
// and the plan is every lane, over every module.
func TestCommitGateRunsEveryLaneWhenAskedTo(t *testing.T) {
	lanes := gatePlan(t, "COMMIT_GATE_ALL=1")
	modules := strings.Join(makefileModules(t), " ")
	for _, lane := range []string{"vet", "golangci-lint", "unit tests"} {
		want := lane + " ( " + modules + " )"
		found := false
		for _, got := range lanes {
			found = found || got == want
		}
		if !found {
			t.Errorf("no lane %q in the plan:\n%s", want, quoted(strings.Join(lanes, "\n")))
		}
	}
	for _, want := range []string{
		"lint-assertions", "vet-copies (every module)", "purity gate", "langspec smoke", "release tests",
		"updates: the bot's module list, tidy go.mod and go.sum", "kg verify", "kg check and tests",
	} {
		found := false
		for _, got := range lanes {
			found = found || got == want
		}
		if !found {
			t.Errorf("no lane %q in the plan:\n%s", want, quoted(strings.Join(lanes, "\n")))
		}
	}
	// And the Go files of the whole repository, not of a part of it.
	gofmt := regexp.MustCompile(`^gofmt on (\d+) changed Go files$`)
	found := false
	for _, got := range lanes {
		if m := gofmt.FindStringSubmatch(got); m != nil {
			found = len(m[1]) >= 4
		}
	}
	if !found {
		t.Errorf("no gofmt lane over a thousand files and more in the plan:\n%s", quoted(strings.Join(lanes, "\n")))
	}
}
