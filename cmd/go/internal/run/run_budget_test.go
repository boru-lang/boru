package run

import (
	"bytes"
	"strings"
	"testing"
)

// `--options run:steps:N` bounds the whole run (NUR529): each turn of the
// loop hands add a group that runs under a scope count of its own, so
// `steps:N` alone lets the program run to its end, and the run's count
// ends it.
func TestExecuteRunStepsOption(t *testing.T) {
	const src = `for [0 10] [ 0 add (for [0 3000] [ 5 drop ] 5) drop ] 7`
	var stdout, stderr bytes.Buffer
	code := Execute([]string{"--options", "steps:20000", "-e", src}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 || strings.TrimSpace(stdout.String()) != "7" {
		t.Fatalf("steps:20000 = %d, stdout %q, stderr %q; want 0 and 7", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = Execute([]string{"--options", "run:steps:20000", "-e", src}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "evaluation_limit") ||
		!strings.Contains(stderr.String(), "the run's step limit of 20000") {
		t.Fatalf("run:steps:20000 = %d, stderr %q; want 1 and the run's evaluation_limit", code, stderr.String())
	}
}
