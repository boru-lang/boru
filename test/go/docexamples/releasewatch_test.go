// releasewatch_test.go runs the two steps of the release watch
// (.github/workflows/release-watch.yml) that are this repository's own:
// finding the release on the remote, and handing its checkout to the
// vulnerability gate.
//
// The watch passes while there is no release. So a step that could not
// find a release that IS there would pass too, every day, having scanned
// nothing — which is why the finding is tested against a remote that has
// one, and against a remote that cannot be asked at all.
package docexamples

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// remoteWith makes a bare repository holding the given refs
// (refs/heads/…, refs/tags/…), each on one commit, and returns its path.
func remoteWith(t *testing.T, refs ...string) string {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.test", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	git("init", "-q", "--bare", "remote.git")
	git("init", "-q", "work")
	git("-C", "work", "commit", "-q", "--allow-empty", "-m", "one")
	for _, ref := range refs {
		git("-C", "work", "push", "-q", filepath.Join("..", "remote.git"), "HEAD:"+ref)
	}
	return filepath.Join(dir, "remote.git")
}

func TestReleaseWatchFindsTheRelease(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}
	released := []string{"refs/heads/main", "refs/heads/release", "refs/tags/core/go/v0.0.1"}
	unreleased := []string{"refs/heads/main", "refs/heads/next/release", "refs/tags/pre-release"}
	for _, tc := range []struct {
		name   string
		refs   []string
		asked  []string
		exit   int
		stdout string
		stderr string // a part of it
	}{
		{"the last release", released, nil, 0, "ref=release\n", "scanning 'release'"},
		// No release yet is not a failure: the output is empty, and the
		// workflow's later steps do not run.
		{"no release yet", unreleased, nil, 0, "ref=\n", "the remote has no 'release' branch"},
		// …and a branch or tag that only ends in the name is not it.
		{"asked for a branch", released, []string{"main"}, 0, "ref=main\n", "scanning 'main'"},
		{"asked for a tag", released, []string{"core/go/v0.0.1"}, 0, "ref=core/go/v0.0.1\n", "scanning 'core/go/v0.0.1'"},
		// A name that was asked for and is not there is a mistake: a quiet
		// pass would read as "scanned, and clean".
		{"asked for one that is not there", released, []string{"v9"}, 1, "", "the remote has no branch or tag 'v9'"},
		{"asked for the end of a name", unreleased, []string{"release"}, 1, "", "the remote has no branch or tag 'release'"},
		{"not a name", released, []string{"release;id"}, 2, "", "is not a branch or tag name"},
		{"an option", released, []string{"--upload-pack=id"}, 2, "", "is not a branch or tag name"},
		{"a pattern", released, []string{"rel*"}, 2, "", "is not a branch or tag name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := []string{"RELEASE_REMOTE=" + remoteWith(t, tc.refs...)}
			run := runRepoScript(t, "ci-steps.sh", env, append([]string{"release-ref"}, tc.asked...)...)
			if run.exit != tc.exit || run.stdout != tc.stdout || !strings.Contains(run.stderr, tc.stderr) {
				t.Errorf("exit %d, stdout %q, want exit %d, stdout %q and stderr with %q\nstderr:\n%s",
					run.exit, run.stdout, tc.exit, tc.stdout, tc.stderr, quoted(run.stderr))
			}
		})
	}
	// A remote that cannot be asked — the network, a withdrawn permission —
	// has not said "no release": the step fails, with what git said, and
	// writes no `ref=` line for the workflow to read as "nothing to scan".
	for _, asked := range [][]string{nil, {"main"}} {
		t.Run("a remote that cannot be asked", func(t *testing.T) {
			env := []string{"RELEASE_REMOTE=" + filepath.Join(t.TempDir(), "no-such-remote.git")}
			run := runRepoScript(t, "ci-steps.sh", env, append([]string{"release-ref"}, asked...)...)
			if run.exit != 1 || run.stdout != "" ||
				!strings.Contains(run.stderr, "the remote could not be asked for") ||
				!strings.Contains(run.stderr, "nothing was scanned") ||
				!strings.Contains(run.stderr, "    fatal: ") ||
				strings.Contains(run.stderr, "nothing is released yet") || strings.Contains(run.stderr, "has no branch or tag") {
				t.Errorf("asked %v: exit %d, stdout %q, want exit 1, no output, and git's own words\nstderr:\n%s",
					asked, run.exit, run.stdout, quoted(run.stderr))
			}
		})
	}
	// Under GitHub Actions, "no release yet" is also a notice on the run.
	t.Run("the notice", func(t *testing.T) {
		env := []string{"RELEASE_REMOTE=" + remoteWith(t, unreleased...), "GITHUB_ACTIONS=true"}
		run := runRepoScript(t, "ci-steps.sh", env, "release-ref")
		if run.exit != 0 || run.stdout != "ref=\n" || !strings.Contains(run.stderr, "::notice title=Release watch::no 'release' branch") {
			t.Errorf("exit %d, stdout %q\nstderr:\n%s", run.exit, run.stdout, quoted(run.stderr))
		}
	})
}

// The scan step hands the gate the checkout it is given: the gate reads
// that tree's module list and scans its directories, not this repository's.
func TestReleaseWatchScansTheCheckout(t *testing.T) {
	tree, moduleDirs := anotherTree(t)
	where := filepath.Join(t.TempDir(), "where")
	env := []string{scannerOnPath(t), "VULNDB=", "VULN_ROOT=",
		"VULN_TEST_STREAM=" + streamFile(t, scanStream(depFixed)), "VULN_TEST_WHERE=" + where}
	run := runRepoScript(t, "ci-steps.sh", env, "vuln-release", tree)
	if run.exit != 1 {
		t.Errorf("exit %d, want 1: each module of the checkout reaches the finding\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	if got := scannedDirs(t, where); strings.Join(got, "\n") != strings.Join(moduleDirs, "\n") {
		t.Errorf("the scans ran in\n%s\nwant\n%s", quoted(strings.Join(got, "\n")), quoted(strings.Join(moduleDirs, "\n")))
	}
	// And a checkout that is clean passes.
	env[3] = "VULN_TEST_STREAM=" + streamFile(t, scanStream())
	if run := runRepoScript(t, "ci-steps.sh", env, "vuln-release", tree); run.exit != 0 {
		t.Errorf("a clean checkout: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	// With no checkout named, the step refuses: it does not fall back to
	// scanning this repository under the release's name.
	run = runRepoScript(t, "ci-steps.sh", env, "vuln-release")
	if run.exit == 0 || !strings.Contains(run.stderr, "the checkout to scan") {
		t.Errorf("no checkout named: exit %d, want a refusal\n%s", run.exit, quoted(run.stderr))
	}
}
