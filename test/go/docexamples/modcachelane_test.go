// modcachelane_test.go runs scripts/test-modcache.sh — the lane that tests
// the published modules from a module cache — on a repository made for it.
//
// A green run over the real repository says the modules are fine. It does
// not say the lane would have found one that is not, and what the lane has
// to get right shows only on a repository that is wrong: a test that reads
// a file beside its module must FAIL the run; the commit asked for must be
// the one tested, whatever the working tree holds; and one run must leave
// nothing behind that the next takes for its own. That last one is not
// hypothetical. The go command indexes a module cache directory under its
// path, the lane's run directory is the same path every run, and with every
// commit served as one version a second run compiled the FIRST run's list
// of files — a test file a commit added was never built, and its tests
// passed by not running. The repository below is two modules and two
// commits, and the lane is run across them in both directions.
package docexamples

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// laneRepo is the made-up repository: two published modules, the second
// requiring the first as the real ones require each other (a version and a
// `replace` to the sibling's directory), a licence at the root, and a file
// the repository keeps beside the modules. %GO% is the go directive.
var laneRepo = map[string]string{
	"Makefile":  "PUBLISHED_MODULES := one/go two/go\n",
	"LICENSE":   "A licence, at the repository's root.\n",
	"notes.txt": "A file the repository keeps beside its modules.\n",

	"one/go/go.mod": "module example.test/lane/one/go\n\ngo %GO%\n",
	"one/go/one.go": "package one\n\n// Name is this module's name.\nfunc Name() string { return \"one\" }\n",
	"one/go/one_test.go": `package one

import (
	"os"
	"path/filepath"
	"testing"
)

func TestName(t *testing.T) {
	if Name() != "one" {
		t.Fatalf("Name() = %q", Name())
	}
}

// A module cache is where this runs: the licence is in the module's own
// directory, where the go command puts the repository's, and what the
// repository keeps beside the module is not there. In a checkout it is the
// other way round, and this fails.
func TestRunsFromAModuleCache(t *testing.T) {
	if _, err := os.Stat("LICENSE"); err != nil {
		t.Errorf("no licence in the module's directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join("..", "..", "notes.txt")); err == nil {
		t.Errorf("the repository is around the module: this is a checkout, not a module cache")
	}
}
`,

	"two/go/go.mod": "module example.test/lane/two/go\n\ngo %GO%\n\n" +
		"require example.test/lane/one/go v0.0.0\n\n" +
		"replace example.test/lane/one/go => ../../one/go\n",
	"two/go/two.go": "package two\n\nimport \"example.test/lane/one/go\"\n\n" +
		"// Name is this module's name, after the one it requires.\n" +
		"func Name() string { return one.Name() + \"+two\" }\n",
	"two/go/two_test.go": `package two

import "testing"

func TestName(t *testing.T) {
	if Name() != "one+two" {
		t.Fatalf("Name() = %q", Name())
	}
}
`,
}

// laneReadsBeside is the test the second commit adds to module one, in a
// file of its own: it reads the file the repository keeps beside the
// module. In the repository it passes.
const laneReadsBeside = `package one

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadsBeside(t *testing.T) {
	if _, err := os.ReadFile(filepath.Join("..", "..", "notes.txt")); err != nil {
		t.Fatal(err)
	}
}
`

// lane is the made-up repository and the environment the lane runs in.
type lane struct {
	repo   string   // the repository's root
	tmp    string   // TMPDIR: the lane's run directory is made under it
	env    []string // the environment for git and for the lane
	runDir string   // where the lane works, and what it must not leave
}

// newLane lays the repository out and makes its first commit.
func newLane(t *testing.T) *lane {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("scripts/test-modcache.sh is a bash script: not a Windows run")
	}
	for _, tool := range []string{"bash", "git", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			// CI's image carries all three, and the lane itself needs them
			// there: missing is a failure, not a quiet skip.
			if os.Getenv("GITHUB_ACTIONS") != "" {
				t.Fatalf("%s is not on PATH: the module-cache lane cannot run", tool)
			}
			t.Skipf("%s is not on PATH", tool)
		}
	}
	root, err := filepath.Abs(docRoot())
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join(root, "scripts", "test-modcache.sh"))
	if err != nil {
		t.Fatal(err)
	}
	goMod, err := os.ReadFile(filepath.Join(root, "core", "go", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	floor := goDirectiveRe.FindStringSubmatch(string(goMod))
	if floor == nil {
		t.Fatal("core/go/go.mod has no go directive")
	}

	l := &lane{repo: filepath.Join(t.TempDir(), "repo"), tmp: t.TempDir()}
	l.runDir = filepath.Join(l.tmp, "boru-test-modcache-"+strconv.Itoa(os.Getuid()))
	// git as nobody configured it, and on this repository alone: a test run
	// from a hook inherits GIT_DIR and its like, which name another one.
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			l.env = append(l.env, kv)
		}
	}
	l.env = append(l.env,
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
		"GIT_AUTHOR_NAME=lane", "GIT_AUTHOR_EMAIL=lane@example.test",
		"GIT_COMMITTER_NAME=lane", "GIT_COMMITTER_EMAIL=lane@example.test",
		// Outside GitHub's eyes: under GITHUB_ACTIONS the lane writes
		// annotations, and CI runs this test with it set.
		"GITHUB_ACTIONS=", "TMPDIR="+l.tmp)

	l.write(t, "scripts/test-modcache.sh", string(script))
	for name, text := range laneRepo {
		l.write(t, name, strings.ReplaceAll(text, "%GO%", floor[1]))
	}
	l.git(t, "init", "--quiet")
	l.commit(t, "two modules")
	return l
}

func (l *lane) write(t *testing.T, name, text string) {
	t.Helper()
	path := filepath.Join(l.repo, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (l *lane) git(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = l.repo, l.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit commits everything in the repository and returns the commit.
func (l *lane) commit(t *testing.T, message string) string {
	t.Helper()
	l.git(t, "add", "--all")
	l.git(t, "commit", "--quiet", "-m", message)
	return l.git(t, "rev-parse", "HEAD")
}

// run runs the lane with args. Its report and its progress come back as
// one text, in the order they were written.
func (l *lane) run(t *testing.T, args ...string) gateRun {
	t.Helper()
	cmd := exec.Command("bash", append([]string{filepath.Join(l.repo, "scripts", "test-modcache.sh")}, args...)...)
	cmd.Env = l.env
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	run := gateRun{}
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("running scripts/test-modcache.sh: %v", err)
		}
		run.exit = exitErr.ExitCode()
	}
	run.stdout = out.String()
	return run
}

// expect holds a run to its exit status and to what it must and must not
// have said.
func (l *lane) expect(t *testing.T, what string, run gateRun, exit int, has, hasNot []string) {
	t.Helper()
	var wrong []string
	if run.exit != exit {
		wrong = append(wrong, fmt.Sprintf("exited %d, want %d", run.exit, exit))
	}
	for _, s := range has {
		if !strings.Contains(run.stdout, s) {
			wrong = append(wrong, fmt.Sprintf("did not say %q", s))
		}
	}
	for _, s := range hasNot {
		if strings.Contains(run.stdout, s) {
			wrong = append(wrong, fmt.Sprintf("said %q", s))
		}
	}
	if len(wrong) > 0 {
		t.Errorf("%s: the run %s\n%s", what, strings.Join(wrong, "; "), quoted(run.stdout))
	}
}

// swept holds the lane to leaving nothing where it worked: a module cache
// is read-only, directories too, and one left behind is in the next run's
// way and in the way of whoever clears the temporary directory.
func (l *lane) swept(t *testing.T, what string) {
	t.Helper()
	if _, err := os.Stat(l.runDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s: the lane left its run directory behind (%s): %v", what, l.runDir, err)
	}
}

// TestModcacheLane takes the lane across two commits and back. The runs
// share a run directory and a build cache, as two runs on one machine do.
func TestModcacheLane(t *testing.T) {
	l := newLane(t)
	clean := l.git(t, "rev-parse", "HEAD")

	// The first commit: every test passes from a module cache — and one of
	// them fails anywhere else, so a pass is a pass from a module cache.
	first := l.run(t)
	l.expect(t, "the first commit", first, 0,
		[]string{"one/go: ok", "two/go: ok", "2 of 2 published modules", "passes or skips from a module cache"},
		[]string{"FAILED"})
	l.swept(t, "the first commit")

	// The second adds a test file to module one, and its test reads beside
	// the module. In the checkout that test passes — the commit is one that
	// `go test` in the repository waves through — and the test that says
	// where it runs fails there, which is what makes its pass above mean
	// a module cache.
	l.write(t, "one/go/beside_test.go", laneReadsBeside)
	inRepo := exec.Command("go", "test", "-count=1", "-v", ".")
	inRepo.Dir = filepath.Join(l.repo, "one", "go")
	inRepo.Env = append(append([]string{}, l.env...), "GOWORK=off", "GOFLAGS=")
	out, _ := inRepo.CombinedOutput() // one of the two fails: that is the answer
	for _, verdict := range []string{"--- PASS: TestReadsBeside", "--- FAIL: TestRunsFromAModuleCache"} {
		if !strings.Contains(string(out), verdict+" ") {
			t.Fatalf("module one's tests in the checkout: no %q\n%s", verdict, quoted(string(out)))
		}
	}

	// Not committed, it is not tested: a zip is built from a commit.
	uncommitted := l.run(t, "-m", "one/go")
	l.expect(t, "the second commit's file, not yet committed", uncommitted, 0,
		[]string{"one/go: ok", "1 of 2 published modules"}, []string{"FAILED"})

	// Committed, it fails module one — in the run directory the first
	// commit was tested in, where an index of the module's files as they
	// WERE would leave the new file out of the build. Module two has no
	// such test and still passes: the run goes on after a failure and
	// names the module that failed.
	l.commit(t, "a test that reads beside its module")
	second := l.run(t)
	l.expect(t, "the second commit", second, 1,
		[]string{"--- FAIL: TestReadsBeside", "one/go: FAILED (go test exit 1)", "two/go: ok",
			"FAILED — one/go. A consumer's `go test` of the module fails the same way."},
		[]string{"two/go: FAILED", "passes or skips from a module cache"})
	l.swept(t, "the second commit")

	// Back to the first commit, by name: it passes as it did. An index of
	// the second commit's files would have the go command open one this
	// commit does not have.
	back := l.run(t, "-r", clean, "-m", "one/go", "--", "-v")
	l.expect(t, "the first commit again, after the second", back, 0,
		[]string{clean[:9], "one/go: ok", "--- PASS: TestRunsFromAModuleCache", "--- PASS: TestName"},
		[]string{"TestReadsBeside", "FAILED"})
	l.swept(t, "the first commit again")
}

// TestModcacheLaneRefuses holds the lane to what it will not do: test a
// module nobody publishes or a commit that is not there, or share its run
// directory with a run still at work — and to clearing away a run that is
// not.
func TestModcacheLaneRefuses(t *testing.T) {
	l := newLane(t)

	l.expect(t, "a module that is not published", l.run(t, "-m", "three/go"), 2,
		[]string{"three/go is not a published module (PUBLISHED_MODULES: one/go two/go)"}, nil)
	l.expect(t, "a commit that is not there", l.run(t, "-r", "no-such-commit"), 2,
		[]string{"no such commit: no-such-commit"}, nil)
	l.expect(t, "an option it does not have", l.run(t, "--verbose"), 2,
		[]string{"usage: scripts/test-modcache.sh"}, nil)
	l.swept(t, "a refused run")

	// A run at work: its directory, with the process that made it alive —
	// this one. The lane leaves it alone, the module cache in it included.
	held := filepath.Join(l.runDir, "modcache", "kept")
	if err := os.MkdirAll(held, 0o755); err != nil {
		t.Fatal(err)
	}
	pid := filepath.Join(l.runDir, "pid")
	if err := os.WriteFile(pid, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	l.expect(t, "a run directory another run is at work in", l.run(t), 1,
		[]string{"another run (pid " + strconv.Itoa(os.Getpid()) + ") is at work in " + l.runDir}, []string{"go test"})
	if _, err := os.Stat(held); err != nil {
		t.Errorf("the lane cleared a run directory another run was at work in: %v", err)
	}

	// The same directory with its run gone, read-only as a module cache
	// is: a run that was killed leaves that. The next one clears it and
	// carries on.
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pid, []byte(strconv.Itoa(gone.Process.Pid)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{held, filepath.Dir(held)} {
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { // should the lane not clear it, the test's own cleanup has to
		_ = os.Chmod(filepath.Dir(held), 0o755)
		_ = os.Chmod(held, 0o755)
	})
	l.expect(t, "a run directory whose run is gone", l.run(t, "-m", "two/go"), 0,
		[]string{"two/go: ok"}, []string{"another run", "FAILED"})
	l.swept(t, "a run directory whose run is gone")
}
