// releasewatch_test.go runs the two steps of the release watch
// (.github/workflows/release-watch.yml) that are this repository's own:
// finding the release on the remote, and handing its checkout to the
// vulnerability gate, with the modules it publishes. And the step of the
// Release workflow
// (.github/workflows/release.yml) that hands the gate the commit it is
// about to release.
//
// The watch passes while there is no release. So a step that could not
// find a release that IS there would pass too, every day, having scanned
// nothing — which is why the finding is tested against a remote that has
// one, and against a remote that cannot be asked at all.
package docexamples

import (
	"os"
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

// releaseCheckout is a checkout of a release as the watch meets it: the
// given Makefile, and a directory for each of four modules — two it
// publishes, and two it does not (its examples and its tests). It returns
// the checkout and the two published modules' directories, with their links
// resolved, as the stand-in scanner notes where it ran.
func releaseCheckout(t *testing.T, makefile string) (tree string, published []string) {
	t.Helper()
	tree = t.TempDir()
	files := map[string]string{
		"one/one.go": "package one\n", "two/go/two.go": "package two\n",
		"examples/go/main.go": "package main\n", "test/go/test.go": "package test\n",
	}
	if makefile != "" {
		files["Makefile"] = makefile
	}
	writeTree(t, tree, files)
	resolved, err := filepath.EvalSymlinks(tree)
	if err != nil {
		t.Fatal(err)
	}
	return tree, []string{filepath.Join(resolved, "one"), filepath.Join(resolved, "two", "go")}
}

// The scan step hands the gate the checkout it is given and the modules
// that checkout publishes: the gate scans those directories there — not
// this repository's, and not the checkout's other modules. A release is
// what it publishes; and on the release branch a module that is not
// published does not load on its own go.mod (it still replaces its
// siblings with the directories beside it, which there require one another
// at the release's versions), and a scan that does not run fails the gate.
// The watch of the first release failed on all six of them.
func TestReleaseWatchScansTheCheckout(t *testing.T) {
	const lists = "MODULES := one two/go examples/go test/go\n\n# What a release tags.\nPUBLISHED_MODULES := one two/go\n"
	tree, published := releaseCheckout(t, lists)
	where := filepath.Join(t.TempDir(), "where")
	env := []string{scannerOnPath(t), "VULNDB=", "VULN_ROOT=",
		"VULN_TEST_STREAM=" + streamFile(t, scanStream(depFixed)), "VULN_TEST_WHERE=" + where}
	const stream, noted = 3, 4
	run := runRepoScript(t, "ci-steps.sh", env, "vuln-release", tree)
	if run.exit != 1 {
		t.Errorf("exit %d, want 1: each published module of the checkout reaches the finding\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	if got := scannedDirs(t, where); strings.Join(got, "\n") != strings.Join(published, "\n") {
		t.Errorf("the scans ran in\n%s\nwant the two published modules and no other\n%s", quoted(strings.Join(got, "\n")), quoted(strings.Join(published, "\n")))
	}
	// The report is of those two: a module that was not scanned is not
	// reported clean.
	var reported []string
	for _, line := range strings.Split(run.stdout, "\n") {
		if strings.HasPrefix(line, "==> vuln ") && strings.HasSuffix(line, "in the standard library") {
			reported = append(reported, line)
		}
	}
	if want := []string{
		"==> vuln one: 1 reached in a dependency, 0 in the standard library",
		"==> vuln two/go: 1 reached in a dependency, 0 in the standard library",
	}; strings.Join(reported, "\n") != strings.Join(want, "\n") {
		t.Errorf("the report is of\n%s\nwant\n%s", quoted(strings.Join(reported, "\n")), quoted(strings.Join(want, "\n")))
	}
	// And a checkout that is clean passes.
	env[stream] = "VULN_TEST_STREAM=" + streamFile(t, scanStream())
	if run := runRepoScript(t, "ci-steps.sh", env, "vuln-release", tree); run.exit != 0 {
		t.Errorf("a clean checkout: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}

	// A checkout that publishes nothing is refused, and nothing in it is
	// scanned: the step does not fall back to every module the checkout
	// lists, which would fail a release for a module nobody installs — or
	// to this repository's list, which would scan nothing that is there.
	for _, tc := range []struct {
		name     string
		makefile string
		refusal  string
	}{
		{"no list of published modules", "MODULES := one two/go examples/go test/go\n", "lists no PUBLISHED_MODULES"},
		{"an empty list", "MODULES := one two/go\nPUBLISHED_MODULES := \n", "lists no PUBLISHED_MODULES"},
		{"a list under another name", "MODULES := one two/go\nUNPUBLISHED_MODULES := one\nPUBLISHED_MODULES_OLD := two/go\n", "lists no PUBLISHED_MODULES"},
		{"no Makefile", "", "has no Makefile"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree, _ := releaseCheckout(t, tc.makefile)
			env := append([]string(nil), env...)
			where := filepath.Join(t.TempDir(), "where")
			env[noted] = "VULN_TEST_WHERE=" + where
			run := runRepoScript(t, "ci-steps.sh", env, "vuln-release", tree)
			if run.exit != 1 || !strings.Contains(run.stderr, tc.refusal) || !strings.Contains(run.stderr, tree) {
				t.Errorf("exit %d, want 1 and a refusal that says %q of %s\n%s\n%s", run.exit, tc.refusal, tree, quoted(run.stdout), quoted(run.stderr))
			}
			if _, err := os.Stat(where); !os.IsNotExist(err) {
				t.Errorf("the scanner ran in a checkout that was refused (%v)", err)
			}
		})
	}

	// With no checkout named, the step refuses: it does not fall back to
	// scanning this repository under the release's name.
	run = runRepoScript(t, "ci-steps.sh", env, "vuln-release")
	if run.exit == 0 || !strings.Contains(run.stderr, "the checkout to scan") {
		t.Errorf("no checkout named: exit %d, want a refusal\n%s", run.exit, quoted(run.stderr))
	}
}

// The Release workflow scans the commit it is about to release: that
// commit's own files, written out and scanned where they are. Not the
// checkout's, which are main's — and main may list other modules by the
// time a commit of it is released. What is written out goes with the run.
func TestVulnGateOverACommit(t *testing.T) {
	needTools(t, "scripts/ci-steps.sh", "jq", "git", "tar")
	root, err := filepath.Abs(docRoot())
	if err != nil {
		t.Fatal(err)
	}
	repo, tmp := t.TempDir(), t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.test", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	// A repository with the step and the gate in it, and two modules.
	files := map[string]string{"Makefile": "MODULES := one two/go\n", "one/one.go": "package one\n", "two/go/two.go": "package two\n"}
	for _, name := range []string{"ci-steps.sh", "vuln.sh"} {
		script, err := os.ReadFile(filepath.Join(root, "scripts", name))
		if err != nil {
			t.Fatal(err)
		}
		files["scripts/"+name] = string(script)
	}
	writeTree(t, repo, files)
	// The step runs the gate as a program.
	for _, name := range []string{"ci-steps.sh", "vuln.sh"} {
		if err := os.Chmod(filepath.Join(repo, "scripts", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	git("add", "--all")
	git("commit", "-q", "-m", "the commit to release")
	commit := git("rev-parse", "HEAD")
	// main since: another list of modules, and one of the commit's gone.
	writeTree(t, repo, map[string]string{"Makefile": "MODULES := three\n", "three/three.go": "package three\n"})
	git("rm", "-q", "-r", "two")
	git("add", "--all")
	git("commit", "-q", "-m", "main since")

	step := filepath.Join(repo, "scripts", "ci-steps.sh")
	where := filepath.Join(t.TempDir(), "where")
	env := []string{"GITHUB_ACTIONS=", "GOFLAGS=", "GOWORK=", "GOPROXY=off", "GOTOOLCHAIN=local",
		scannerOnPath(t), "VULNDB=", "VULN_ROOT=", "TMPDIR=" + tmp,
		"VULN_TEST_STREAM=" + streamFile(t, scanStream(depFixed)), "VULN_TEST_WHERE=" + where}
	stream := len(env) - 2
	nothingLeft := func(when string) {
		t.Helper()
		if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
			t.Errorf("%s: the step left %d entries in its temporary directory (%v)", when, len(left), err)
		}
	}

	run := runScriptAt(t, step, env, "vuln-commit", commit)
	if run.exit != 1 {
		t.Errorf("exit %d, want 1: each module of the commit reaches the finding\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	// The commit's two modules, in the files written out for the scan —
	// under the temporary directory, and not in the repository.
	scratch, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		t.Fatal(err)
	}
	scanned := scannedDirs(t, where)
	if len(scanned) != 2 || filepath.Dir(scanned[0]) != filepath.Dir(filepath.Dir(scanned[1])) ||
		filepath.Dir(filepath.Dir(scanned[0])) != scratch ||
		filepath.Base(scanned[0]) != "one" || !strings.HasSuffix(scanned[1], filepath.Join("two", "go")) {
		t.Errorf("the scans ran in\n%s\nwant the commit's one and two/go, in one directory under %s", quoted(strings.Join(scanned, "\n")), scratch)
	}
	nothingLeft("a commit with a finding")

	// A commit that is clean passes.
	env[stream] = "VULN_TEST_STREAM=" + streamFile(t, scanStream())
	if run := runScriptAt(t, step, env, "vuln-commit", commit); run.exit != 0 {
		t.Errorf("a clean commit: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	nothingLeft("a clean commit")

	// A commit nobody has is not scanned as some other.
	if err := os.Remove(where); err != nil {
		t.Fatal(err)
	}
	run = runScriptAt(t, step, env, "vuln-commit", "0123456789012345678901234567890123456789")
	if _, err := os.Stat(where); run.exit == 0 || err == nil {
		t.Errorf("a commit nobody has: exit %d, want a failure and no scan (%v)\n%s", run.exit, err, quoted(run.stderr))
	}
	nothingLeft("a commit nobody has")
	// And with no commit named, the step refuses: it does not fall back
	// to the checkout.
	run = runScriptAt(t, step, env, "vuln-commit")
	if _, err := os.Stat(where); run.exit == 0 || err == nil || !strings.Contains(run.stderr, "the commit to scan") {
		t.Errorf("no commit named: exit %d, want a refusal and no scan (%v)\n%s", run.exit, err, quoted(run.stderr))
	}
}
