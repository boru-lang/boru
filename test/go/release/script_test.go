// script_test.go is what a test of a script needs: the repository's root,
// the tools a script runs with, what a run said and how it ended, and
// files to make.
package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// repoRoot is the repository's root, from this package's directory.
func repoRoot() string { return filepath.Join("..", "..", "..") }

// The lane these tests run in never takes a result from the go command's
// test cache. The cache knows a test by its binary, its environment and
// the files it opens inside its own module, and the release scripts are
// outside this one: a changed script with unchanged tests would be
// answered "(cached)" — by the result of the script as it was. CI's step
// and the commit gate's lane are that one target.
func TestReleaseTestsAreNeverAnsweredFromTheCache(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		text, err := os.ReadFile(filepath.Join(repoRoot(), filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	_, rule, found := strings.Cut(read("Makefile"), "\ntest-release:\n")
	if !found {
		t.Fatal("the Makefile has no test-release target")
	}
	recipe, _, _ := strings.Cut(rule, "\n\n")
	if strings.Count(recipe, "go test ") != 1 || !strings.Contains(recipe, " go test -count=1 ") {
		t.Errorf("make test-release runs\n%s\nwant one go test, with -count=1", recipe)
	}
	for name, line := range map[string]string{
		"scripts/ci-steps.sh":    `(?m)^ *test-release\) +run make test-release ;;$`,
		"scripts/commit-gate.sh": `(?m)^ *make -s test-release$`,
	} {
		if !regexp.MustCompile(line).MatchString(read(name)) {
			t.Errorf("%s does not run the tests through the target: want a line %s", name, line)
		}
	}
}

// goDirectiveRe is a go.mod's go directive: the Go release it names.
var goDirectiveRe = regexp.MustCompile(`(?m)^go[ \t]+(\S+)[ \t]*$`)

// scriptRun is what a script wrote and how it ended.
type scriptRun struct {
	stdout, stderr string
	exit           int
}

// needTools skips a test whose script needs a tool that is not on PATH,
// and a Windows run, where there is no bash to run it.
func needTools(t *testing.T, script string, tools ...string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skipf("%s is a bash script: not a Windows run", script)
	}
	for _, tool := range append([]string{"bash"}, tools...) {
		if _, err := exec.LookPath(tool); err != nil {
			// CI's image carries them, and the steps that run these scripts
			// need them there: missing is a failure, not a quiet skip.
			if os.Getenv("GITHUB_ACTIONS") != "" {
				t.Fatalf("%s is not on PATH: %s cannot run", tool, script)
			}
			t.Skipf("%s is not on PATH", tool)
		}
	}
}

// writeTree writes files (path → content) under root.
func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// quoted indents a run's output for a failure message, so that a line of it
// can never start with the `::` GitHub reads as a workflow command.
func quoted(s string) string {
	return "    | " + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n    | ")
}
