// installlint_test.go runs scripts/install-lint.sh — how CI gets its lint
// tool — against a release of its own.
//
// The script has three sources, and on an ordinary day only the first two
// are ever used. The third, and every reason for it, would otherwise
// first run on the day a host is down or an archive is not the one that
// was pinned; here each of those days is made.
package docexamples

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// The version the tests install: one no release has.
const (
	lintVersion = "v9.9.9"
	lintNumber  = "9.9.9"
)

// lintBinary is a stand-in for the tool: it says what version it is, and
// who made it.
func lintBinary(number, madeBy string) string {
	return "#!/bin/sh\necho \"golangci-lint has version " + number + " built with a test (" + madeBy + ")\"\n"
}

// lintArchive is the name of the release's archive for the system the test
// runs on, as the script works it out.
func lintArchive() string {
	return "golangci-lint-" + lintNumber + "-" + runtime.GOOS + "-" + runtime.GOARCH
}

// lintRelease makes a release holding the archive for this system, with
// binary as its tool. It returns where the releases are, and the
// archive's line for the checksum list.
func lintRelease(t *testing.T, binary string) (releases, line string) {
	t.Helper()
	var packed bytes.Buffer
	zip := gzip.NewWriter(&packed)
	archive := tar.NewWriter(zip)
	for _, file := range []struct{ name, content string }{
		{lintArchive() + "/LICENSE", "a licence\n"},
		{lintArchive() + "/golangci-lint", binary},
	} {
		if err := archive.WriteHeader(&tar.Header{Name: file.name, Mode: 0o755, Size: int64(len(file.content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write([]byte(file.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zip.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	name := lintArchive() + ".tar.gz"
	writeTree(t, dir, map[string]string{lintVersion + "/" + name: packed.String()})
	releases = "file://" + filepath.ToSlash(dir)
	return releases, sumOf(packed.String()) + "  " + releases + "/" + lintVersion + "/" + name + "\n"
}

// goThatBuilds puts a stand-in go command first on PATH. Asked to install,
// it notes what it was asked — and the workspace and flags it was asked
// under — takes $GO_TAKES seconds over it, and leaves binary in $GOBIN;
// with no binary it fails, as a proxy that is down does.
func goThatBuilds(t *testing.T, binary string) (pathEnv, asked string) {
	t.Helper()
	bin := t.TempDir()
	asked = filepath.Join(t.TempDir(), "asked")
	script := "#!/bin/sh\necho \"GOWORK=$GOWORK GOFLAGS=$GOFLAGS: $*\" >> \"$GO_ASKED\"\nsleep \"${GO_TAKES:-0}\"\n"
	if binary == "" {
		script += "echo 'go: the proxy is down' >&2\nexit 1\n"
	} else {
		script += "cat > \"$GOBIN/golangci-lint\" <<'TOOL'\n" + binary + "TOOL\nchmod +x \"$GOBIN/golangci-lint\"\n"
	}
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return "PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), asked
}

// installLint runs a copy of the installer, beside list, for lintVersion
// into dir.
func installLint(t *testing.T, list, dir string, env ...string) scriptRun {
	t.Helper()
	needTools(t, "install-lint.sh", "curl", "awk", "tar")
	scripts := pinnedScripts(t, list, "install-lint.sh")
	return runScriptAt(t, filepath.Join(scripts, "install-lint.sh"), append([]string{"PINNED_FETCH_RETRIES=0"}, env...), lintVersion, dir)
}

// toolSays runs the installed tool and returns its word.
func toolSays(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command(filepath.Join(dir, "golangci-lint"), "version").CombinedOutput()
	if err != nil {
		t.Fatalf("the installed tool: %v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}

// The usual day: the release's archive, as pinned. Then the day after: the
// tool is there, and nothing is asked of any host.
func TestInstallLintFromItsRelease(t *testing.T) {
	releases, line := lintRelease(t, lintBinary(lintNumber, "the release"))
	path, asked := goThatBuilds(t, "")
	dir := filepath.Join(t.TempDir(), "tools", "lint")

	run := installLint(t, line, dir, "LINT_RELEASES="+releases, path, "GO_ASKED="+asked)
	if run.exit != 0 || !strings.HasSuffix(run.stdout, "==> install-lint: golangci-lint "+lintVersion+" from its release\n") {
		t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	if says := toolSays(t, dir); !strings.Contains(says, "version "+lintNumber+" built with a test (the release)") {
		t.Errorf("the installed tool says %q", says)
	}

	// Again, with no release to fetch from and no proxy: it is there.
	run = installLint(t, "", dir, "LINT_RELEASES=file:///nowhere/at/all", path, "GO_ASKED="+asked)
	if run.exit != 0 || run.stderr != "" || run.stdout != "==> install-lint: golangci-lint "+lintVersion+" is in "+dir+" already\n" {
		t.Errorf("a second run: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	if _, err := os.Stat(asked); err == nil {
		t.Errorf("the go command was asked for something: the release had the tool")
	}
}

// A tool of another version in the directory — a cache from before the
// version was raised — is replaced, not taken for the one asked for.
func TestInstallLintReplacesAnotherVersion(t *testing.T) {
	releases, line := lintRelease(t, lintBinary(lintNumber, "the release"))
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"golangci-lint": lintBinary("9.9.8", "an older cache")})
	if err := os.Chmod(filepath.Join(dir, "golangci-lint"), 0o755); err != nil {
		t.Fatal(err)
	}
	run := installLint(t, line, dir, "LINT_RELEASES="+releases)
	if run.exit != 0 || !strings.Contains(toolSays(t, dir), "version "+lintNumber+" built with a test (the release)") {
		t.Errorf("exit %d, the tool says %q\n%s\n%s", run.exit, toolSays(t, dir), quoted(run.stdout), quoted(run.stderr))
	}
}

// The days the release is not the source: an archive that is not the one
// pinned, a release with no checksum here, a release that cannot be
// fetched. Each time the tool is built through the Go proxy instead, at
// the same version — and what the release served is not installed.
func TestInstallLintFallsBackToTheProxy(t *testing.T) {
	releases, line := lintRelease(t, lintBinary(lintNumber, "the release"))
	url := strings.Fields(line)[1]
	for _, tc := range []struct {
		name     string
		list     string
		releases string
		says     string // on stderr, why not the release
	}{
		{"an archive that is not the one pinned", sumOf("the archive, as it was") + "  " + url + "\n", releases,
			"fetch-pinned: what " + url + " serves is not the file this repository pinned: not kept\n"},
		{"no checksum for it", "", releases,
			"fetch-pinned: no checksum for " + url + " in scripts/pinned-checksums.txt: not fetched\n"},
		{"a checksum for another system only", strings.Replace(line, lintArchive(), "golangci-lint-"+lintNumber+"-plan9-mips", 1), releases,
			"fetch-pinned: no checksum for " + url + " in scripts/pinned-checksums.txt: not fetched\n"},
		{"a release that cannot be fetched", strings.Replace(line, releases, "file:///nowhere/at/all", 1), "file:///nowhere/at/all",
			"fetch-pinned: could not be fetched: file:///nowhere/at/all/" + lintVersion + "/" + lintArchive() + ".tar.gz\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, asked := goThatBuilds(t, lintBinary(lintNumber, "the proxy"))
			dir := filepath.Join(t.TempDir(), "lint")
			run := installLint(t, tc.list, dir, "LINT_RELEASES="+tc.releases, path, "GO_ASKED="+asked, "GOFLAGS=-mod=mod", "GOWORK=")
			if run.exit != 0 || !strings.Contains(run.stderr, tc.says) ||
				!strings.Contains(run.stderr, "==> install-lint: not from the release; building "+lintVersion+" from source through the Go proxy\n") ||
				run.stdout != "==> install-lint: golangci-lint "+lintVersion+" built from source through the Go proxy\n" {
				t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
			}
			if says := toolSays(t, dir); !strings.Contains(says, "(the proxy)") {
				t.Errorf("the installed tool says %q: not the proxy's build", says)
			}
			// What the proxy was asked: the tool's module, at the version —
			// outside this repository's workspace and whatever flags the
			// job set for its own builds, neither of which an install at
			// a version takes.
			want := "GOWORK=off GOFLAGS=: install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@" + lintVersion + "\n"
			if got, _ := os.ReadFile(asked); string(got) != want {
				t.Errorf("the go command was asked\n%s\nwant\n%s", quoted(string(got)), quoted(want))
			}

			// And with the proxy down too, the run fails — with nothing
			// installed from the archive that was refused.
			down, _ := goThatBuilds(t, "")
			dir = filepath.Join(t.TempDir(), "lint")
			run = installLint(t, tc.list, dir, "LINT_RELEASES="+tc.releases, down, "GO_ASKED="+asked)
			if run.exit != 1 || run.stdout != "" || !strings.HasSuffix(run.stderr, "install-lint: golangci-lint "+lintVersion+" could not be installed\n") {
				t.Errorf("no source left: exit %d, want 1\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
			}
			if _, err := os.Stat(filepath.Join(dir, "golangci-lint")); err == nil {
				t.Errorf("a tool was installed all the same: %s", toolSays(t, dir))
			}
		})
	}
}

// With nothing of the tool built before, the build from source is over a
// minute in which the go command says nothing: it runs under the
// heartbeat, which says that it still runs — and its exit status is still
// the build's (the proxy down is the case above).
func TestInstallLintSaysTheBuildStillRuns(t *testing.T) {
	path, asked := goThatBuilds(t, lintBinary(lintNumber, "the proxy"))
	dir := filepath.Join(t.TempDir(), "lint")
	run := installLint(t, "", dir, "LINT_RELEASES=file:///nowhere/at/all", path, "GO_ASKED="+asked, "GO_TAKES=2.5", "HEARTBEAT=1")
	if run.exit != 0 || !strings.Contains(toolSays(t, dir), "(the proxy)") {
		t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	beat := regexp.MustCompile(`(?m)^==> install-lint: building golangci-lint ` + regexp.QuoteMeta(lintVersion) + `: still running, [0-9]+s elapsed$`)
	if !beat.MatchString(run.stderr) {
		t.Errorf("a build of 2.5 seconds, and no line that says it still runs:\n%s", quoted(run.stderr))
	}
}

// An archive that is the one pinned, and whose tool says it is another
// version, is not taken for the version asked for either: the tool is
// built at that version instead.
func TestInstallLintChecksWhatTheReleaseHeld(t *testing.T) {
	releases, line := lintRelease(t, lintBinary("9.9.8", "the release"))
	path, asked := goThatBuilds(t, lintBinary(lintNumber, "the proxy"))
	dir := filepath.Join(t.TempDir(), "lint")
	run := installLint(t, line, dir, "LINT_RELEASES="+releases, path, "GO_ASKED="+asked)
	if run.exit != 0 || !strings.HasSuffix(run.stdout, "==> install-lint: golangci-lint "+lintVersion+" built from source through the Go proxy\n") {
		t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	if says := toolSays(t, dir); !strings.Contains(says, "version "+lintNumber+" built with a test (the proxy)") {
		t.Errorf("the installed tool says %q", says)
	}
}

// A build that is not the version asked for is not accepted as it.
func TestInstallLintChecksWhatTheProxyBuilt(t *testing.T) {
	path, asked := goThatBuilds(t, lintBinary("9.9.8", "the proxy"))
	run := installLint(t, "", filepath.Join(t.TempDir(), "lint"), "LINT_RELEASES=file:///nowhere/at/all", path, "GO_ASKED="+asked)
	if run.exit != 1 || run.stdout != "" || !strings.HasSuffix(run.stderr, "install-lint: golangci-lint "+lintVersion+" could not be installed\n") {
		t.Errorf("exit %d, want 1\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
}

func TestInstallLintUsage(t *testing.T) {
	scripts := pinnedScripts(t, "", "install-lint.sh")
	for _, tc := range []struct {
		args []string
		says string
	}{
		{nil, "usage: scripts/install-lint.sh VERSION DIR"},
		{[]string{lintVersion}, "usage: scripts/install-lint.sh VERSION DIR"},
		{[]string{lintVersion, "a", "b"}, "usage: scripts/install-lint.sh VERSION DIR"},
		{[]string{lintNumber, "a"}, "'" + lintNumber + "' is not a version (vMAJOR.MINOR.PATCH)"},
		{[]string{"latest", "a"}, "'latest' is not a version"},
	} {
		run := runScriptAt(t, filepath.Join(scripts, "install-lint.sh"), nil, tc.args...)
		if run.exit != 2 || !strings.Contains(run.stderr, tc.says) {
			t.Errorf("%v: exit %d, want 2 and %q\n%s", tc.args, run.exit, tc.says, quoted(run.stderr))
		}
	}
}
