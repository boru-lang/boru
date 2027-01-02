// release_test.go runs scripts/release.sh, and the two scripts beside it,
// on a repository made for it.
//
// A release cannot be tried where it counts: a tag pushed is a tag for
// good, and the Go proxy keeps its copy of one for ever. So the remote
// here is a bare repository in the test's own directory, the modules are
// three made-up ones shaped as the real ones are — a kernel, a library
// that requires it and a module from elsewhere, a command that requires
// both, a workspace over the three — and the scripts are the real ones,
// copied in. What the tests then hold the release to is what it is for:
// every module tagged, on a go.mod a user can build from; main's own files
// as they were; and either all of it pushed or none.
//
// The made-up modules live under github.com/made_up/boru, a path no
// repository can have (GitHub takes no underscore in an account's name),
// which git here rewrites to the bare repository: a release that reached
// for the real host would find nothing there.
package release

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

const releasePath = "github.com/made_up/boru"

// releaseRepo is the made-up repository, as main has it: each module
// requires its siblings at v0.0.0 and replaces them with the directory
// beside it. Three are published — a kernel, a library on it, and the
// command — and one is not: the examples, the programs a host is written
// after. %GO% is the go directive.
var releaseRepo = map[string]string{
	"Makefile": "PUBLISHED_MODULES := core/go lang/go cmd/go\n\n" +
		"test:\n\t@echo \"the suite ran in $$(pwd -P)\" >> \"$(SUITE_RAN)\"\n" +
		// What a suite leaves where it ran: a file a test rewrote, and
		// files nobody tracks, in a module and beside the modules.
		"\t@echo 'rewritten by a test' > core/go/golden.txt\n" +
		"\t@mkdir -p lang/go/out && echo 'left by a test' > lang/go/out/left && echo 'a log' > suite.log\n" +
		"\t@test -z \"$(SUITE_FAILS)\"\n",
	"LICENSE": "A licence, at the repository's root.\n",
	"go.work": "go %GO%\n\nuse (\n\t./cmd/go\n\t./core/go\n\t./examples/go\n\t./lang/go\n)\n",

	"core/go/go.mod":     "module " + releasePath + "/core/go\n\ngo %GO%\n",
	"core/go/core.go":    "package core\n\n// MadeUp is what the made-up kernel says.\nfunc MadeUp() string { return \"made up\" }\n",
	"core/go/golden.txt": "as committed\n",

	"lang/go/go.mod": "module " + releasePath + "/lang/go\n\ngo %GO%\n\n" +
		"require (\n\texample.test/dep v1.0.0\n\t" + releasePath + "/core/go v0.0.0\n)\n\n" +
		"replace " + releasePath + "/core/go => ../../core/go\n",
	"lang/go/lang.go": "package lang\n\nimport (\n\t\"example.test/dep\"\n\n\tcore \"" + releasePath + "/core/go\"\n)\n\n" +
		"// Says is what the kernel says, and the module from elsewhere after it.\nfunc Says() string { return core.MadeUp() + dep.Suffix }\n",

	"cmd/go/go.mod": "module " + releasePath + "/cmd/go\n\ngo %GO%\n\n" +
		"require " + releasePath + "/lang/go v0.0.0\n\n" +
		"require (\n\texample.test/dep v1.0.0 // indirect\n\t" + releasePath + "/core/go v0.0.0 // indirect\n)\n\n" +
		"replace (\n\t" + releasePath + "/core/go => ../../core/go\n\t" + releasePath + "/lang/go => ../../lang/go\n)\n",
	"cmd/go/main.go": `package cmd

import (
	"fmt"
	"os"

	lang "` + releasePath + `/lang/go"
)

// Version is the command's version: the release sets it.
var Version = "0.1.0-dev"

// Main is the command.
func Main() {
	switch {
	case len(os.Args) == 2 && os.Args[1] == "-version":
		fmt.Println("boru " + Version)
	case len(os.Args) == 2 && os.Args[1] == "help":
		fmt.Println("help: " + lang.Says())
	default:
		os.Exit(2)
	}
}
`,
	"cmd/go/boru/main.go": "package main\n\nimport cmd \"" + releasePath + "/cmd/go\"\n\nfunc main() { cmd.Main() }\n",

	"examples/go/go.mod": "module " + releasePath + "/examples/go\n\ngo %GO%\n\n" +
		"require " + releasePath + "/lang/go v0.0.0\n\n" +
		"require (\n\texample.test/dep v1.0.0 // indirect\n\t" + releasePath + "/core/go v0.0.0 // indirect\n)\n\n" +
		"replace (\n\t" + releasePath + "/core/go => ../../core/go\n\t" + releasePath + "/lang/go => ../../lang/go\n)\n",
	"examples/go/tier0/main.go": "package main\n\nimport (\n\t\"fmt\"\n\n\tlang \"" + releasePath + "/lang/go\"\n)\n\n" +
		"func says() string { return \"an example: \" + lang.Says() }\n\nfunc main() { fmt.Println(says()) }\n",
	"examples/go/tier0/main_test.go": "package main\n\nimport (\n\t\"strings\"\n\t\"testing\"\n)\n\n" +
		"func TestSays(t *testing.T) {\n\tif got := says(); !strings.HasPrefix(got, \"an example: made up\") {\n" +
		"\t\tt.Errorf(\"says() = %q\", got)\n\t}\n}\n",
}

// releaseRig is a remote, a checkout of it, and the environment the
// release runs in.
type releaseRig struct {
	dir      string    // the rig's own directory: everything is in it
	remote   string    // the bare repository standing for the one on GitHub
	checkout string    // a clone of it, where the release is run
	tmp      string    // TMPDIR: where a run makes its scratch directories
	machine  string    // GOMODCACHE: the machine's module cache
	env      []string  // the environment of every command
	floor    string    // the Go release the repository's modules name
	says     string    // if named: the file a run's error stream is, as it comes
	wire     *tripwire // what a command reaches that reaches for a network
}

// buildCache is the go command's build cache, as this test run has it.
func buildCache(t *testing.T) string {
	t.Helper()
	buildCacheOnce.Do(func() {
		out, err := exec.Command("go", "env", "GOCACHE").Output()
		if err != nil {
			buildCacheErr = err
			return
		}
		buildCacheDir = strings.TrimSpace(string(out))
	})
	if buildCacheErr != nil || buildCacheDir == "" {
		t.Fatalf("go env GOCACHE: %q, %v", buildCacheDir, buildCacheErr)
	}
	return buildCacheDir
}

var (
	buildCacheOnce sync.Once
	buildCacheDir  string
	buildCacheErr  error
)

// newReleaseRig makes the remote and the checkout, with the made-up
// repository and the real scripts committed and pushed as main.
func newReleaseRig(t *testing.T) *releaseRig {
	t.Helper()
	needTools(t, "scripts/release.sh", "git", "go", "make", "awk", "sed", "tar")
	root, err := filepath.Abs(repoRoot())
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
	// The directory itself, not a link to it: macOS keeps its temporary
	// directories behind one, and git and the go command each resolve it.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The go command leaves a module cache read-only; the test's directory
	// has to go all the same.
	t.Cleanup(func() {
		_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err == nil && info.IsDir() {
				_ = os.Chmod(path, 0o755)
			}
			return nil
		})
	})
	r := &releaseRig{
		dir: dir, remote: filepath.Join(dir, "hub", "boru"), checkout: filepath.Join(dir, "checkout"),
		// The machine's module cache is in a directory named as few are:
		// the release names it to the go command in a list that is split
		// at commas and bars, as a URL.
		tmp: filepath.Join(dir, "tmp"), machine: filepath.Join(dir, "module cache, 100% the machine|s #1?"), floor: floor[1],
	}
	home := filepath.Join(dir, "home")
	for _, d := range []string{home, r.tmp, filepath.Dir(r.remote)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// git as this test configures it and nobody else: no identity but the
	// one a repository names, and the made-up host rewritten to the hub.
	// The rule is for every repository of the account, so the release's
	// own rule for this one repository, which is longer, wins where both
	// are in force — and where only this one is, the remote is the hub.
	config := "[user]\n\tuseConfigOnly = true\n[init]\n\tdefaultBranch = main\n" +
		"[url \"file://" + filepath.ToSlash(dir) + "/hub/\"]\n\tinsteadOf = https://github.com/made_up/\n"
	if err := os.WriteFile(filepath.Join(home, "gitconfig"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(name, "GIT_") && !strings.HasPrefix(name, "RELEASE_") && name != "DRY_RUN" {
			r.env = append(r.env, kv)
		}
	}
	r.env = append(r.env,
		"HOME="+home, "GIT_CONFIG_GLOBAL="+filepath.Join(home, "gitconfig"), "GIT_CONFIG_SYSTEM="+os.DevNull,
		// The settings a program keeps for its user are the rig's too, on a
		// machine that names a directory for them (quietGo, below).
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"TMPDIR="+r.tmp, "GITHUB_ACTIONS=", "GITHUB_STEP_SUMMARY=",
		// No heartbeat (scripts/with-heartbeat.sh: 0 is none). These tests
		// read the error stream to its last byte, and a "still running"
		// line is there or not by how fast the machine is: at the default,
		// a step that takes twenty seconds on a busy one. The heartbeat
		// has a test of its own, which asks for it.
		"HEARTBEAT=0",
		// The go command neither reaches a network nor switches toolchain,
		// and the machine's module cache is the rig's.
		"GOPROXY=off", "GOSUMDB=off", "GOFLAGS=", "GOWORK=", "GOTOOLCHAIN=local",
		"GOPRIVATE=", "GONOPROXY=", "GONOSUMDB=", "GOMODCACHE="+r.machine,
		// Its build cache is the machine's own, named: by default it is
		// under HOME, which is the rig's, and every rig would compile the
		// standard library again — three quarters of this suite's time.
		"GOCACHE="+buildCache(t),
		// The suite has passed, unless a test says otherwise.
		"RELEASE_GATED=1", "SUITE_RAN="+filepath.Join(dir, "suite-ran"), "SUITE_FAILS=")
	// And nothing reaches a network. The settings above keep the go
	// command off it; a command that reaches for one all the same — under
	// a setting a script got wrong — reaches the rig's tripwire, and
	// fails the test (public_test.go).
	r.wire = newTripwire(t)
	r.env = append(r.env, r.wire.env()...)
	t.Cleanup(func() {
		for _, what := range r.wire.taken() {
			t.Errorf("a command reached for the network: %s", what)
		}
	})
	r.quietGo(t)

	// The module from elsewhere is where such a module is on a machine
	// that has built the repository: in the module cache's downloads. The
	// release has no network to fetch it with. It requires a module of its
	// own that no package uses and this machine never fetched, as the
	// modules far down a requirement graph are on a machine that built
	// only what it needed: whatever reads more of the graph than a module
	// of today does stops there.
	outside := "module example.test/dep\n\ngo " + floor[1] + "\n\nrequire example.test/absent v1.0.0\n"
	var zipped bytes.Buffer
	archive := zip.NewWriter(&zipped)
	for _, file := range [][2]string{
		{"go.mod", outside},
		{"dep.go", "package dep\n\n// Suffix is what the module from elsewhere adds.\nconst Suffix = \", and a module from elsewhere\"\n"},
	} {
		w, err := archive.Create("example.test/dep@v1.0.0/" + file[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(file[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	writeTree(t, filepath.Join(r.machine, "cache", "download", "example.test", "dep", "@v"), map[string]string{
		"list": "v1.0.0\n", "v1.0.0.info": `{"Version":"v1.0.0","Time":"2026-01-01T00:00:00Z"}`,
		"v1.0.0.mod": outside, "v1.0.0.zip": zipped.String(),
	})

	r.git(t, dir, "init", "--quiet", "--bare", r.remote)
	r.git(t, dir, "clone", "--quiet", "https://"+releasePath, r.checkout)
	r.git(t, r.checkout, "config", "user.name", "A Releaser")
	r.git(t, r.checkout, "config", "user.email", "releaser@example.test")
	for _, name := range []string{"release.sh", "release-verify.sh", "release-rehearsal.sh", "with-heartbeat.sh"} {
		script, err := os.ReadFile(filepath.Join(root, "scripts", name))
		if err != nil {
			t.Fatal(err)
		}
		r.write(t, "scripts/"+name, string(script))
	}
	for name, text := range releaseRepo {
		r.write(t, name, strings.ReplaceAll(text, "%GO%", floor[1]))
	}
	r.commit(t, "the repository")
	r.git(t, r.checkout, "push", "--quiet", "origin", "HEAD:refs/heads/main")
	return r
}

// quietGo turns the go command's telemetry off for the rig's user, so
// that a go command of the rig starts nothing that outlives it.
//
// Under a user with no telemetry of the day — every rig's, whose home is
// new — a go command starts a child of its own that goes on after it has
// ended, and that child makes the user's telemetry directory and the
// day's files in it: under the user's settings, which here is the rig's
// home. A test that ends as its one go command does is then removing a
// directory something still writes in: "TempDir RemoveAll cleanup: …
// directory not empty", as the daily build of 2027-01-02 had it on
// macOS.
//
// `go telemetry off` is the one go command that starts no such child. It
// writes the setting where the go command keeps its telemetry, and on a
// machine that names a directory for its user's settings that is the
// machine's own: so the rig names its home's (newReleaseRig), and the
// setting is the rig's alone.
func (r *releaseRig) quietGo(t *testing.T) {
	t.Helper()
	cmd := exec.Command("go", "telemetry", "off")
	cmd.Dir, cmd.Env = r.dir, r.env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go telemetry off, in the rig: %v\n%s", err, out)
	}
}

func (r *releaseRig) git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = dir, r.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// write writes a file of the checkout.
func (r *releaseRig) write(t *testing.T, name, text string) {
	t.Helper()
	writeTree(t, r.checkout, map[string]string{name: text})
}

// edit rewrites a file of the checkout: old, which it must hold, for new.
func (r *releaseRig) edit(t *testing.T, name, old, replacement string) {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(r.checkout, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), old) {
		t.Fatalf("%s does not hold %q", name, old)
	}
	r.write(t, name, strings.Replace(string(text), old, replacement, 1))
}

// commit commits everything in the checkout and returns the commit.
func (r *releaseRig) commit(t *testing.T, message string) string {
	t.Helper()
	r.git(t, r.checkout, "add", "--all")
	r.git(t, r.checkout, "commit", "--quiet", "-m", message)
	return r.git(t, r.checkout, "rev-parse", "HEAD")
}

// onMain commits everything in the checkout and pushes it as main.
func (r *releaseRig) onMain(t *testing.T, message string) string {
	t.Helper()
	commit := r.commit(t, message)
	r.git(t, r.checkout, "push", "--quiet", "origin", "HEAD:refs/heads/main")
	return commit
}

// run runs one of the checkout's scripts, with env added to the rig's.
func (r *releaseRig) run(t *testing.T, script string, env []string, args ...string) scriptRun {
	t.Helper()
	return r.runIn(t, r.checkout, script, env, args...)
}

// scriptCeiling is how long one run of a script may take. The longest
// takes seconds. But the check of the public routes waits, for up to
// thirty-five minutes by a clock the tests hold: a run that waits by the
// real one, or does not end, is cut off here and fails its test, where it
// would say nothing until the whole package's time was up.
const scriptCeiling = 5 * time.Minute

func (r *releaseRig) runIn(t *testing.T, checkout, script string, env []string, args ...string) scriptRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), scriptCeiling)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{filepath.Join(checkout, "scripts", script)}, args...)...)
	// What a script started may outlive it by a moment, holding its output
	// open.
	cmd.WaitDelay = 5 * time.Second
	cmd.Env = append(append([]string{}, r.env...), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if r.says != "" {
		// The file itself, so that a line is there the moment it is said.
		said, err := os.Create(r.says)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = said.Close() }()
		cmd.Stderr = said
	}
	run := scriptRun{}
	err := cmd.Run()
	run.stdout, run.stderr = stdout.String(), stderr.String()
	if r.says != "" {
		said, err := os.ReadFile(r.says)
		if err != nil {
			t.Fatal(err)
		}
		run.stderr = string(said)
	}
	if ctx.Err() != nil {
		t.Fatalf("scripts/%s did not end within %s, and was cut off\n%s\n%s", script, scriptCeiling, quoted(run.stdout), quoted(run.stderr))
	}
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("running scripts/%s: %v", script, err)
		}
		run.exit = exitErr.ExitCode()
	}
	return run
}

// standIn puts a command of the test's own before the real one of that
// name, for every later run: body is shell that runs before the real
// command, "$real", is given the arguments.
func (r *releaseRig) standIn(t *testing.T, tool, name, body string) {
	t.Helper()
	path, err := exec.LookPath(tool)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(r.dir, name)
	writeTree(t, dir, map[string]string{tool: "#!/bin/sh\nreal='" + path + "'\n" + body + "\nexec \"$real\" \"$@\"\n"})
	if err := os.Chmod(filepath.Join(dir, tool), 0o755); err != nil {
		t.Fatal(err)
	}
	r.env = append(r.env, "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// refs is every branch and tag of a repository, and what a run brings in
// — the remote's tags, to build the release beside, and the release, to
// push it — with the commit each names.
func (r *releaseRig) refs(t *testing.T, repo string) string {
	t.Helper()
	return r.git(t, repo, "for-each-ref", "--format=%(refname) %(objectname)", "refs/heads", "refs/tags", "refs/release-in", "refs/release-out")
}

// at is a file of the remote at a revision.
func (r *releaseRig) at(t *testing.T, rev, path string) string {
	t.Helper()
	return r.git(t, r.remote, "show", rev+":"+path) + "\n"
}

// nothingLeft fails if a run left a scratch directory behind, or put a
// version of the repository's own modules in the machine's module cache:
// one that was never pushed would stand in there for the real one for
// good.
func (r *releaseRig) nothingLeft(t *testing.T) {
	t.Helper()
	left, err := os.ReadDir(r.tmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range left {
		t.Errorf("a run left %s in its temporary directory", entry.Name())
	}
	for _, kept := range []string{"cache/download/github.com", "cache/vcs", "github.com"} {
		if _, err := os.Stat(filepath.Join(r.machine, filepath.FromSlash(kept))); err == nil {
			t.Errorf("the machine's module cache has %s: the release's own modules went into it", kept)
		}
	}
}

// releasePlan is what a release says of three modules, each at version.
func releasePlan(commit, subject, version string) string {
	return "==> release: 3 modules from " + commit[:9] + " (" + subject + ")\n" +
		"    core/go              " + version + "\n" +
		"    lang/go              " + version + "\n" +
		"    cmd/go               " + version + "\n"
}

// releaseChecked is what the check says of a release of the three
// modules: the command, every module, the examples.
func releaseChecked(core, lang, cmd string) string {
	return "release-verify: boru v" + cmd + " installs from outside the repository and runs (boru " + cmd + ")\n" +
		"release-verify: 3 modules, each with its LICENSE, are required and built from outside the repository: " +
		"core/go v" + core + ", lang/go v" + lang + ", cmd/go v" + cmd + "\n" +
		releaseExamplesPass
}

// releaseExamplesPass is the last thing a check that passes says.
const releaseExamplesPass = "release-verify: examples/go builds on them, and passes go vet and its tests\n"

// releaseVerified is the check of a first release.
var releaseVerified = releaseChecked("0.0.1", "0.0.1", "0.0.1")

// A dry run is the whole release but its push: it says what would be
// tagged, and leaves the remote and the checkout as they were.
func TestReleaseDryRun(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	commit := r.git(t, r.checkout, "rev-parse", "HEAD")
	remote, mine := r.refs(t, r.remote), r.refs(t, r.checkout)
	summary := filepath.Join(r.dir, "summary.md")
	// The go command says which module cache each step that reads modules
	// is given, and after each which of its directories are not to be
	// written. It reads its input to the end first, as a program may: what
	// a step is given to read is not the list the check is going through.
	caches, locked := filepath.Join(r.dir, "module-caches"), filepath.Join(r.dir, "locked")
	r.standIn(t, "go", "telling", `case "$1 $2" in
'mod tidy'|'mod download'|'install -trimpath'|'build -mod=mod'|'build -trimpath'|'vet -trimpath'|'test -count=1')
  echo "$1 $2 $GOMODCACHE" >> '`+caches+`'
  cat > /dev/null
  "$real" "$@" || exit
  find "$GOMODCACHE" -type d ! -perm -200 >> '`+locked+`'
  exit 0 ;;
esac`)

	run := r.run(t, "release.sh", []string{"DRY_RUN=1", "GITHUB_STEP_SUMMARY=" + summary})
	if run.exit != 0 || !strings.HasPrefix(run.stdout, releasePlan(commit, "the repository", "v0.0.1")+
		"==> release: a dry run does not run the suite\n"+
		"==> release: core/go v0.0.1\n==> release: lang/go v0.0.1\n==> release: cmd/go v0.0.1\n"+
		"==> release: checking the release as built, before it is pushed\n"+releaseVerified+
		"==> release: a dry run pushes nothing. The release would push to origin:\n"+
		"    3 tags    core/go/v0.0.1, lang/go/v0.0.1, cmd/go/v0.0.1\n"+
		"    release    ") {
		t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	if !strings.HasSuffix(run.stdout, ", the release merged in as history\n") {
		t.Errorf("a dry run ends\n%s", quoted(run.stdout))
	}
	if got := r.refs(t, r.remote); got != remote {
		t.Errorf("a dry run changed the remote:\n%s\nwas\n%s", got, remote)
	}
	if got := r.refs(t, r.checkout); got != mine {
		t.Errorf("a dry run changed the checkout's branches or tags:\n%s\nwas\n%s", got, mine)
	}
	if got := r.git(t, r.checkout, "status", "--porcelain"); got != "" {
		t.Errorf("a dry run changed the checkout's files:\n%s", got)
	}
	r.nothingLeft(t)
	// One module cache, the run's own, for the three modules pinned and
	// for the check: what the pins unpacked is not unpacked again. And
	// the check's steps, in their order: the command installed; each
	// module fetched, then built by a module that requires it alone; the
	// examples set on the modules, built, vetted and run.
	told, _ := os.ReadFile(caches)
	steps := strings.Split(strings.TrimSuffix(string(told), "\n"), "\n")
	cache := strings.TrimPrefix(steps[0], "mod tidy ")
	want := ""
	for _, step := range []string{
		"mod tidy", "mod tidy", "mod tidy",
		"install -trimpath",
		"mod download", "build -mod=mod", "mod download", "build -mod=mod", "mod download", "build -mod=mod",
		"mod tidy", "build -trimpath", "vet -trimpath", "test -count=1",
	} {
		want += step + " " + cache + "\n"
	}
	if string(told) != want || !strings.HasPrefix(cache, r.tmp+string(filepath.Separator)) {
		t.Errorf("the steps and their module caches are\n%s\nwant one cache, under %s, for three pins and the check:\n%s", quoted(string(told)), r.tmp, quoted(want))
	}
	// And a cache its owner can remove. The go command leaves what it
	// unpacks read-only unless told otherwise, and then only root clears
	// the run's scratch directory.
	if kept, err := os.ReadFile(locked); err != nil || len(kept) != 0 {
		t.Errorf("the run's module cache has directories that are not to be written (%v):\n%s", err, kept)
	}
	page, _ := os.ReadFile(summary)
	if want := "### Dry run: what a release would tag\n\nFrom `" + commit[:9] + "`. The release branch: `"; !strings.HasPrefix(string(page), want) {
		t.Errorf("the workflow's page begins\n%s\nwant\n%s", quoted(string(page)), quoted(want))
	}
	if want := "`.\n\n| module | version |\n|---|---|\n| `core/go` | `v0.0.1` |\n| `lang/go` | `v0.0.1` |\n| `cmd/go` | `v0.0.1` |\n\n" + apiFirst; !strings.HasSuffix(string(page), want) {
		t.Errorf("the workflow's page ends\n%s\nwant\n%s", quoted(string(page)), quoted(want))
	}
	// The page has the API, so what the run says does not.
	if strings.Contains(run.stdout, "The API") || run.stderr != "" {
		t.Errorf("a dry run with a page to write says of the API\n%s\n%s", quoted(run.stdout), quoted(run.stderr))
	}
}

// The release: every module tagged on a go.mod a user can build from, the
// release branch at the last of them, and main with the release among its
// ancestors and its own files as they were. Then the next release, of a
// change that crosses two modules — which is what main's files being as
// they were is for.
func TestReleasePublishesTheModules(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	commit := r.git(t, r.checkout, "rev-parse", "HEAD")
	summary := filepath.Join(r.dir, "summary.md")

	// The environment asks for the public proxy, as the step after the
	// release does: the release's own check is of what is on this machine,
	// which no proxy is asked for.
	run := r.run(t, "release.sh", []string{"GITHUB_STEP_SUMMARY=" + summary, "RELEASE_PUBLIC=1"})
	if run.exit != 0 || !strings.HasPrefix(run.stdout, releasePlan(commit, "the repository", "v0.0.1")+
		"==> release: CI and the daily build passed "+commit[:9]+" (scripts/release-gate.sh)\n") {
		t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	rev := func(name string) string { return r.git(t, r.remote, "rev-parse", name+"^{commit}") }
	release, main := rev("refs/heads/release"), rev("refs/heads/main")
	if want := releaseVerified + "==> release: pushed to origin — 3 tags, the release branch (" + release[:9] + ") and main (" + main[:9] + ")\n"; !strings.HasSuffix(run.stdout, want) {
		t.Errorf("the release ends\n%s\nwant\n%s", quoted(run.stdout), quoted(want))
	}

	// The tags. The kernel requires no sibling, so its tag is the commit
	// released; the others are a commit each on top of it.
	if got := rev("core/go/v0.0.1"); got != commit {
		t.Errorf("core/go/v0.0.1 is %s: want the commit released, %s", got, commit)
	}
	if got := rev("cmd/go/v0.0.1"); got != release {
		t.Errorf("the release branch is %s: want the last tag, cmd/go/v0.0.1, %s", release, got)
	}
	if got := r.git(t, r.remote, "rev-list", "--parents", "-n", "1", "cmd/go/v0.0.1"); got != release+" "+rev("lang/go/v0.0.1") {
		t.Errorf("cmd/go/v0.0.1 and its parent are %s: want lang/go/v0.0.1 for the parent", got)
	}
	if got := r.git(t, r.remote, "rev-list", "--parents", "-n", "1", "lang/go/v0.0.1"); got != rev("lang/go/v0.0.1")+" "+commit {
		t.Errorf("lang/go/v0.0.1 and its parent are %s: want the commit released for the parent", got)
	}
	for _, want := range []struct{ rev, path, text string }{
		{"lang/go/v0.0.1", "lang/go/go.mod", "\t" + releasePath + "/core/go v0.0.1\n"},
		{"lang/go/v0.0.1", "lang/go/go.sum", releasePath + "/core/go v0.0.1 h1:"},
		{"lang/go/v0.0.1", "lang/go/go.sum", releasePath + "/core/go v0.0.1/go.mod h1:"},
		{"lang/go/v0.0.1", "lang/go/go.sum", "example.test/dep v1.0.0 h1:"},
		{"cmd/go/v0.0.1", "cmd/go/go.mod", "require " + releasePath + "/lang/go v0.0.1\n"},
		{"cmd/go/v0.0.1", "cmd/go/go.mod", "\t" + releasePath + "/core/go v0.0.1 // indirect\n"},
		{"cmd/go/v0.0.1", "cmd/go/go.sum", releasePath + "/lang/go v0.0.1 h1:"},
		{"cmd/go/v0.0.1", "cmd/go/main.go", "\nvar Version = \"0.0.1\"\n"},
	} {
		if got := r.at(t, want.rev, want.path); !strings.Contains(got, want.text) {
			t.Errorf("%s at %s lacks %s:\n%s", want.path, want.rev, quoted(want.text), got)
		}
	}
	for _, module := range []string{"lang/go", "cmd/go"} {
		if got := r.at(t, module+"/v0.0.1", module+"/go.mod"); strings.Contains(got, "replace") || strings.Contains(got, "v0.0.0") {
			t.Errorf("%s/go.mod at its tag still replaces a sibling, or requires one nobody tagged:\n%s", module, got)
		}
	}
	// A module's commit is that module's alone: the command's version is
	// not set where the library is tagged.
	if got := r.at(t, "lang/go/v0.0.1", "cmd/go/main.go"); !strings.Contains(got, "\nvar Version = \"0.1.0-dev\"\n") {
		t.Errorf("cmd/go/main.go under lang/go's tag:\n%s", got)
	}
	if got, want := r.git(t, r.remote, "log", "-1", "--format=%an <%ae>%n%B", "cmd/go/v0.0.1"),
		"A Releaser <releaser@example.test>\ncmd/go: v0.0.1\n\nRequires lang/go v0.0.1, core/go v0.0.1."; got != want {
		t.Errorf("the commit under cmd/go/v0.0.1 is\n%s\nwant\n%s", got, want)
	}

	// main: the release among its ancestors, by a merge, and every file
	// as the commit released had it.
	if got := r.git(t, r.remote, "rev-list", "--parents", "-n", "1", "refs/heads/main"); got != main+" "+commit+" "+release {
		t.Errorf("main and its parents are %s: want a merge of %s and the release branch %s", got, commit, release)
	}
	if got, want := r.git(t, r.remote, "rev-parse", "refs/heads/main^{tree}"), r.git(t, r.remote, "rev-parse", commit+"^{tree}"); got != want {
		t.Errorf("main's files are not the released commit's: the release changed them\n%s", r.git(t, r.remote, "diff", "--stat", commit, "refs/heads/main"))
	}
	if got, want := r.git(t, r.remote, "log", "-1", "--format=%B", "refs/heads/main"),
		"Merge the release of "+commit[:9]+" into main\n\ncore/go v0.0.1\nlang/go v0.0.1\ncmd/go v0.0.1\n\nHistory only: main keeps its own files."; !strings.HasPrefix(got, want) {
		t.Errorf("the merge says\n%s\nwant it to begin\n%s", got, want)
	}

	// The checkout: no tag and no branch of it changed, nothing in its
	// tree, and nothing of the run left in it or beside it.
	if got, want := r.refs(t, r.checkout), "refs/heads/main "+commit; got != want {
		t.Errorf("the checkout's branches and tags are\n%s\nwant\n%s", got, want)
	}
	if got := r.git(t, r.checkout, "status", "--porcelain"); got != "" {
		t.Errorf("the release changed the checkout's files:\n%s", got)
	}
	r.nothingLeft(t)
	if page, _ := os.ReadFile(summary); !strings.HasPrefix(string(page), "### Released\n\nFrom `"+commit[:9]+"`. The release branch: `"+release[:9]+"`.\n") ||
		!strings.HasSuffix(string(page), "| `cmd/go` | `v0.0.1` |\n\n"+apiFirst) {
		t.Errorf("the workflow's page is\n%s", quoted(string(page)))
	}

	// The same commit again: it does not have its own release merged in.
	remote := r.refs(t, r.remote)
	again := r.run(t, "release.sh", nil)
	if want := "release: the last release (the release branch, " + release[:9] + ") is not merged into " + commit[:9] + "; merge release into main first\n"; again.exit != 1 || again.stderr != want {
		t.Errorf("the same commit again: exit %d\n%s\nwant\n%s", again.exit, quoted(again.stderr), quoted(want))
	}

	// The next release, of a change across two modules: the library uses
	// what only this commit's kernel has. On main that builds because the
	// library still replaces the kernel with the directory beside it; in
	// the release it builds — the check before the push builds the command
	// from the tags — only if the library is pinned to the kernel tagged
	// with it.
	r.git(t, r.checkout, "pull", "--quiet", "--ff-only", "origin", "main")
	r.write(t, "core/go/core.go", "package core\n\n// MadeUp is what the made-up kernel says.\nfunc MadeUp() string { return \"made up\" }\n\n// Newer is what only this kernel says.\nfunc Newer() string { return \"newer\" }\n")
	r.edit(t, "lang/go/lang.go", "return core.MadeUp()", "return core.MadeUp() + core.Newer()")
	next := r.onMain(t, "a change across two modules")
	// This release has one before it, and so an API to compare with. The
	// machine has never built the tool that reads one, and has no network
	// to fetch it with: the release says so — where there is no page to
	// write, in what it prints — with the go command's words, and goes on.
	// The API is no check.
	run = r.run(t, "release.sh", []string{"RELEASE_API_REPORT=" + filepath.Join(r.dir, "mine.md")})
	tool, version := apiPin(t)
	unbuilt := "### The API\n\nNot compared with the release before (boru v0.0.1): `apidiff`, of `" + tool + "@" + version + "`, could not be built.\n\n"
	before, rest, checked := strings.Cut(run.stdout, "\n"+releaseChecked("0.0.2", "0.0.2", "0.0.2")+unbuilt)
	why, pushed, found := strings.Cut(rest, "==> release: pushed to origin")
	if run.exit != 0 || !checked || !found || strings.Contains(pushed, "\n==>") ||
		!strings.HasSuffix(before, "\n==> release: checking the release as built, before it is pushed") ||
		!strings.Contains(before, releasePlan(next, "a change across two modules", "v0.0.2")) {
		t.Fatalf("the next release: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	said := strings.ReplaceAll("\n"+strings.TrimSuffix(why, "\n"), "\n    ", "\n")[1:] + "\n"
	if want := said + "release-verify: the API is not compared with the release before: apidiff, of " + tool + "@" + version +
		", could not be built. The check does not depend on it\n"; run.stderr != want || !strings.Contains(said, "GOPROXY=off") || strings.Contains(said, "\n ") {
		t.Errorf("of a tool it cannot build, the release says\n%s\nwant what the go command said, as the report has it, and then\n%s", quoted(run.stderr), quoted(want))
	}
	// The file is the release's own: one the environment names is not
	// written.
	if _, err := os.Stat(filepath.Join(r.dir, "mine.md")); err == nil {
		t.Errorf("the release wrote the API to a file the environment named")
	}
	if got := r.at(t, "lang/go/v0.0.2", "lang/go/go.mod"); !strings.Contains(got, "\t"+releasePath+"/core/go v0.0.2\n") {
		t.Errorf("lang/go/go.mod at v0.0.2:\n%s", got)
	}
	if got := r.at(t, "cmd/go/v0.0.2", "cmd/go/main.go"); !strings.Contains(got, "\nvar Version = \"0.0.2\"\n") {
		t.Errorf("cmd/go/main.go at v0.0.2:\n%s", got)
	}
	r.git(t, r.remote, "merge-base", "--is-ancestor", release, "refs/heads/release")
	r.git(t, r.remote, "merge-base", "--is-ancestor", "refs/heads/release", "refs/heads/main")
	now := "\n" + r.refs(t, r.remote) + "\n"
	for _, ref := range strings.Split(remote, "\n") {
		if strings.HasPrefix(ref, "refs/tags/") && !strings.Contains(now, "\n"+ref+"\n") {
			t.Errorf("the first release's tag is not as it was: %s\nnow\n%s", ref, now)
		}
	}
	r.nothingLeft(t)
}

// main may have moved past the commit released, by a push this checkout
// has not seen: the release is of that commit, and main keeps the files it
// has now. What the release fetches to find that out brings no tag into
// the checkout.
func TestReleaseOfACommitMainHasMovedPast(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	commit := r.git(t, r.checkout, "rev-parse", "HEAD")
	elsewhere := filepath.Join(r.dir, "elsewhere")
	r.git(t, r.dir, "clone", "--quiet", "https://"+releasePath, elsewhere)
	if err := os.WriteFile(filepath.Join(elsewhere, "core", "go", "since.go"), []byte("package core\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.git(t, elsewhere, "add", "--all")
	r.git(t, elsewhere, "-c", "user.name=Someone Else", "-c", "user.email=else@example.test", "commit", "--quiet", "-m", "since")
	r.git(t, elsewhere, "tag", "a-tag-of-no-module")
	r.git(t, elsewhere, "push", "--quiet", "origin", "HEAD:refs/heads/main", "a-tag-of-no-module")
	since := r.git(t, elsewhere, "rev-parse", "HEAD")
	// A checkout set to take every tag of its remote with whatever it
	// fetches: the release's own fetch still brings none.
	r.git(t, r.checkout, "config", "remote.origin.tagOpt", "--tags")

	run := r.run(t, "release.sh", nil)
	if run.exit != 0 || !strings.Contains(run.stdout, releasePlan(commit, "the repository", "v0.0.1")) {
		t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	if got := r.git(t, r.remote, "rev-parse", "core/go/v0.0.1^{commit}"); got != commit {
		t.Errorf("core/go/v0.0.1 is %s: want the commit released, %s", got, commit)
	}
	if got := r.git(t, r.remote, "ls-tree", "-r", "--name-only", "cmd/go/v0.0.1"); strings.Contains(got, "since.go") {
		t.Errorf("the release holds what main gained since the commit released:\n%s", got)
	}
	release := r.git(t, r.remote, "rev-parse", "refs/heads/release")
	if got, want := r.git(t, r.remote, "rev-list", "--parents", "-n", "1", "refs/heads/main"),
		r.git(t, r.remote, "rev-parse", "refs/heads/main")+" "+since+" "+release; got != want {
		t.Errorf("main and its parents are\n%s\nwant a merge of what main had and the release branch\n%s", got, want)
	}
	if got, want := r.git(t, r.remote, "rev-parse", "refs/heads/main^{tree}"), r.git(t, r.remote, "rev-parse", since+"^{tree}"); got != want {
		t.Errorf("main's files are not the ones it had: the release changed them")
	}
	if got, want := r.refs(t, r.checkout), "refs/heads/main "+commit; got != want {
		t.Errorf("the checkout's branches and tags are\n%s\nwant\n%s", got, want)
	}
	r.nothingLeft(t)
}

// Whatever stops a release stops all of it: the remote is as it was.
func TestReleaseIsAllOrNothing(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, r *releaseRig) // changes the rig; what it changes in the checkout is pushed as main
		env   []string
		says  string // the end of what the release says, with %COMMIT% for the commit's short name
		also  string // what it says before that: the words of the program that failed
	}{
		{"a push the remote refuses in part", func(t *testing.T, r *releaseRig) {
			// The remote takes the tags and the release branch, and not main.
			hook := "#!/bin/sh\ncase \"$1\" in refs/heads/main) echo 'main is closed' >&2; exit 1 ;; esac\n"
			if err := os.WriteFile(filepath.Join(r.remote, "hooks", "update"), []byte(hook), 0o755); err != nil {
				t.Fatal(err)
			}
		}, nil, "release: the push was refused: nothing is released\n", "main is closed"},
		{"a command that does not say the version released", func(t *testing.T, r *releaseRig) {
			r.edit(t, "cmd/go/main.go", "fmt.Println(\"boru \" + Version)", "fmt.Println(\"boru of some day\")")
		}, nil, "release-verify: boru installed at v0.0.1 says its version is 'boru of some day'\n", ""},
		{"a command that cannot say its version", func(t *testing.T, r *releaseRig) {
			r.edit(t, "cmd/go/main.go", "fmt.Println(\"boru \" + Version)", "os.Exit(3)")
		}, nil, "release-verify: boru v0.0.1, installed, does not run: 'boru -version' failed\n", ""},
		{"a command that does not run", func(t *testing.T, r *releaseRig) {
			r.edit(t, "cmd/go/main.go", "fmt.Println(\"help: \" + lang.Says())", "fmt.Println(lang.Says())\n\t\tos.Exit(3)")
		}, nil, "release-verify: boru v0.0.1, installed, does not run: 'boru help' failed\n", ""},
		{"a module that does not build from its tag", func(t *testing.T, r *releaseRig) {
			r.edit(t, "lang/go/lang.go", "return core.MadeUp()", "return core.MadeUp() + core.Missing()")
		}, nil, "release-verify: boru v0.0.1 does not install from %TMP%", "undefined: core.Missing"},
		// What the install of the command does not see, and the check of
		// the modules does: each is fetched and built by a module that
		// requires it alone.
		{"a package the command does not use, which does not build", func(t *testing.T, r *releaseRig) {
			r.write(t, "lang/go/extra/extra.go", "package extra\n\nimport core \""+releasePath+"/core/go\"\n\n"+
				"// Says is what no kernel says.\nfunc Says() string { return core.Missing() }\n")
		}, nil, "release-verify: lang/go v0.0.1, required from outside the repository, does not build\n", "undefined: core.Missing"},
		{"a library that requires a sibling at a version nobody tagged", func(t *testing.T, r *releaseRig) {
			// A release script that leaves one module's go.mod as main has
			// it. The command, which requires the kernel at its tag itself,
			// installs.
			r.edit(t, "scripts/release.sh", "  required=$(siblings \"$m\")\n  for s in $required; do\n    edits=",
				"  required=$([ \"$m\" = lang/go ] || siblings \"$m\")\n  for s in $required; do\n    edits=")
			r.edit(t, "scripts/release.sh", "  publishable \"$m\"\n", "  [ \"$m\" = lang/go ] || publishable \"$m\"\n")
		}, nil, "release-verify: lang/go v0.0.1, required from outside the repository, does not build\n", "unknown revision core/go/v0.0.0"},
		{"a module with a file no module can hold", func(t *testing.T, r *releaseRig) {
			// A fourth module, which the command does not require.
			r.write(t, "more/go/go.mod", "module "+releasePath+"/more/go\n\ngo "+r.floor+"\n")
			r.write(t, "more/go/more.go", "package more\n")
			r.write(t, "more/go/what?.txt", "a name the go command puts in no module\n")
			r.edit(t, "Makefile", "core/go lang/go cmd/go", "core/go lang/go cmd/go more/go")
		}, nil, "release-verify: more/go v0.0.1 cannot be fetched from %TMP%", "what?.txt"},
		{"a fetch the go command gives up on", func(t *testing.T, r *releaseRig) {
			// It says why on its error stream; of a module it cannot unpack,
			// above, in what it prints.
			r.standIn(t, "go", "no-download", "case \"$1 $2\" in 'mod download') echo 'go: nothing is fetched today' >&2; exit 1 ;; esac")
		}, nil, "release-verify: core/go v0.0.1 cannot be fetched from %TMP%", "go: nothing is fetched today"},
		// A module's two hashes are what the public proxy is held to, once
		// the release is out: a go command that does not say them is not
		// one to release with.
		{"a go command that says no hash of a module's files", func(t *testing.T, r *releaseRig) {
			r.standIn(t, "go", "no-sum", "case \"$1 $2\" in 'mod download') \"$real\" \"$@\" | grep -v '\"Sum\"'; exit 0 ;; esac")
		}, nil, "release-verify: the go command says no hashes for core/go v0.0.1: 'go mod download -json' gives Sum as '' and GoModSum as 'h1:", ""},
		{"a go command that says no hash of a module's go.mod", func(t *testing.T, r *releaseRig) {
			r.standIn(t, "go", "no-modsum", "case \"$1 $2\" in 'mod download') \"$real\" \"$@\" | grep -v '\"GoModSum\"'; exit 0 ;; esac")
		}, nil, "release-verify: the go command says no hashes for core/go v0.0.1: 'go mod download -json' gives Sum as 'h1:", "' and GoModSum as ''\n"},
		{"a licence under another name", func(t *testing.T, r *releaseRig) {
			// The go command gives a module the LICENSE of the repository's
			// root, by that name alone.
			r.git(t, r.checkout, "mv", "LICENSE", "LICENSE.md")
		}, nil, "release-verify: core/go v0.0.1 is published without a LICENSE file: pkg.go.dev shows no documentation for it, and a licence scanner flags it\n", ""},
		{"a licence with nothing in it", func(t *testing.T, r *releaseRig) {
			r.write(t, "LICENSE", "")
		}, nil, "release-verify: core/go v0.0.1 is published without a LICENSE file: pkg.go.dev shows no documentation for it, and a licence scanner flags it\n", ""},
		// And what the examples show, set on the modules as published.
		{"no examples", func(t *testing.T, r *releaseRig) {
			r.git(t, r.checkout, "rm", "--quiet", "-r", "examples")
			r.edit(t, "go.work", "\t./examples/go\n", "")
		}, nil, "release-verify: the release of cmd/go/v0.0.1 has no examples/go to try its modules with\n", ""},
		{"examples on a module that is not published", func(t *testing.T, r *releaseRig) {
			r.write(t, "extra/go/go.mod", "module "+releasePath+"/extra/go\n\ngo "+r.floor+"\n")
			r.edit(t, "examples/go/go.mod", "replace (", "require "+releasePath+"/extra/go v0.0.0\n\nreplace "+releasePath+"/extra/go => ../../extra/go\n\nreplace (")
		}, nil, "release-verify: examples/go requires extra/go, which is not a published module: nobody outside the repository can build the examples\n", ""},
		{"examples that replace a module from elsewhere", func(t *testing.T, r *releaseRig) {
			r.edit(t, "examples/go/go.mod", "replace (", "replace example.test/dep => example.test/dep v1.0.0\n\nreplace (")
		}, nil, "release-verify: examples/go/go.mod has a replace directive that is not of a sibling: the examples would not run on what a user gets\n", ""},
		{"examples that exclude a version", func(t *testing.T, r *releaseRig) {
			r.edit(t, "examples/go/go.mod", "replace (", "exclude example.test/dep v0.9.0\n\nreplace (")
		}, nil, "release-verify: examples/go/go.mod has an exclude directive: the examples would not run on what a user gets\n", ""},
		{"examples on a module nobody has", func(t *testing.T, r *releaseRig) {
			r.write(t, "examples/go/tier0/more.go", "package main\n\nimport _ \"example.test/nowhere/pkg\"\n")
		}, nil, "release-verify: examples/go cannot be set on the published modules\n", "example.test/nowhere/pkg"},
		{"an example that does not build", func(t *testing.T, r *releaseRig) {
			// It compiles, go vet passes it, and it has no test: nothing but
			// the program being linked says that it names a function nobody
			// has.
			r.write(t, "examples/go/tier1/main.go", "package main\n\nimport _ \"unsafe\"\n\n"+
				"//go:linkname missing runtime.noSuchFunction\nfunc missing() int\n\nfunc main() { println(missing()) }\n")
		}, nil, "release-verify: examples/go does not build on the published modules\n", "runtime.noSuchFunction"},
		{"an example go vet does not pass", func(t *testing.T, r *releaseRig) {
			// It builds, and it has no test for go test to vet it with.
			r.write(t, "examples/go/tier1/main.go", "package main\n\nfunc main() {\n\tn := len(\"an example\")\n\tn = n\n\tprintln(n)\n}\n")
		}, nil, "release-verify: examples/go does not pass go vet on the published modules\n", "self-assignment of n"},
		{"an example that passes only beside the modules", func(t *testing.T, r *releaseRig) {
			r.write(t, "examples/go/tier0/beside_test.go", "package main\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n"+
				"func TestBeside(t *testing.T) {\n\tif _, err := os.Stat(\"../../../core/go/core.go\"); err != nil {\n"+
				"\t\tt.Fatal(\"the kernel is not beside the examples\")\n\t}\n}\n")
		}, nil, "release-verify: examples/go fails its tests on the published modules\n", "the kernel is not beside the examples"},
		{"an example whose test does not build", func(t *testing.T, r *releaseRig) {
			// go vet passes it, and the program builds without it. The go
			// command says why on its error stream; what a test says, above,
			// is on its output.
			r.write(t, "examples/go/tier0/body_test.go", "package main\n\nimport \"testing\"\n\nfunc unwritten() int\n\n"+
				"func TestUnwritten(t *testing.T) {\n\tif unwritten() != 0 {\n\t\tt.Fatal(\"unwritten\")\n\t}\n}\n")
		}, nil, "release-verify: examples/go fails its tests on the published modules\n", "missing function body"},
		// The tags the remote has are fetched to build the release beside.
		{"tags the remote does not give", func(t *testing.T, r *releaseRig) {
			r.standIn(t, "git", "no-tags", "case \"$*\" in *' fetch '*refs/release-in/tags/*) echo 'fatal: no tag is fetched today' >&2; exit 128 ;; esac")
		}, nil, "release: the tags of the remote (origin) could not be fetched\n", "fatal: no tag is fetched today"},
		{"a module the go command cannot tidy", func(t *testing.T, r *releaseRig) {
			r.write(t, "lang/go/more.go", "package lang\n\nimport _ \"example.test/nowhere/pkg\"\n")
		}, nil, "release: lang/go: its go.mod could not be pinned and tidied\n", "example.test/nowhere/pkg"},
		{"a go.mod the go command does not write", func(t *testing.T, r *releaseRig) {
			// It reads a go.mod, and refuses the edit that pins one.
			r.standIn(t, "go", "no-edit", "case \"$1 $2 $3\" in 'mod edit -json') ;; 'mod edit '*) echo 'go: this go.mod is not to be written' >&2; exit 1 ;; esac")
		}, nil, "release: lang/go: its go.mod could not be pinned and tidied\n", "go: this go.mod is not to be written"},
		{"a replace of a module from elsewhere", func(t *testing.T, r *releaseRig) {
			r.edit(t, "lang/go/go.mod", "replace ", "replace example.test/dep => example.test/dep v1.0.0\n\nreplace ")
		}, nil, "release: lang/go/go.mod has a replace directive that is not of a sibling: nobody outside the repository gets it\n", ""},
		{"an exclude", func(t *testing.T, r *releaseRig) {
			r.edit(t, "cmd/go/go.mod", "replace (", "exclude example.test/dep v0.9.0\n\nreplace (")
		}, nil, "release: cmd/go/go.mod has an exclude directive: nobody outside the repository gets it\n", ""},
		{"a sibling that is not published", func(t *testing.T, r *releaseRig) {
			r.write(t, "extra/go/go.mod", "module "+releasePath+"/extra/go\n\ngo 1.27.0\n")
			r.edit(t, "lang/go/go.mod", "replace ", "require "+releasePath+"/extra/go v0.0.0\n\nreplace "+releasePath+"/extra/go => ../../extra/go\n\nreplace ")
		}, nil, "release: lang/go requires extra/go, which is not a published module (PUBLISHED_MODULES in the Makefile)\n", ""},
		{"a list out of order", func(t *testing.T, r *releaseRig) {
			r.edit(t, "Makefile", "core/go lang/go cmd/go", "lang/go core/go cmd/go")
		}, nil, "release: PUBLISHED_MODULES lists lang/go before core/go, which it requires: a module comes after the ones it requires\n", ""},
		{"a module named for another directory", func(t *testing.T, r *releaseRig) {
			r.edit(t, "lang/go/go.mod", "module "+releasePath+"/lang/go", "module "+releasePath+"/language/go")
		}, nil, "release: lang/go/go.mod names the module " + releasePath + "/language/go, not " + releasePath + "/lang/go: the tag lang/go/vX.Y.Z would not be its tag\n", ""},
		{"a first module named for another directory", func(t *testing.T, r *releaseRig) {
			r.edit(t, "core/go/go.mod", "module "+releasePath+"/core/go", "module "+releasePath+"/kernel/go")
		}, nil, "release: core/go/go.mod names the module " + releasePath + "/kernel/go, which does not end in /core/go: the tag core/go/vX.Y.Z would not be its tag\n", ""},
		{"a published module that is not there", func(t *testing.T, r *releaseRig) {
			r.edit(t, "Makefile", "core/go lang/go cmd/go", "core/go lang/go cmd/go more/go")
		}, nil, "release: more/go, a published module (PUBLISHED_MODULES), has no go.mod in %COMMIT%\n", ""},
		{"a first published module that is not there", func(t *testing.T, r *releaseRig) {
			r.edit(t, "Makefile", "core/go lang/go cmd/go", "none/go core/go lang/go cmd/go")
		}, nil, "release: none/go, a published module (PUBLISHED_MODULES), has no go.mod in %COMMIT%\n", ""},
		{"no list of modules", func(t *testing.T, r *releaseRig) {
			r.edit(t, "Makefile", "PUBLISHED_MODULES := ", "MODULES := ")
		}, nil, "release: the Makefile of %COMMIT% has no PUBLISHED_MODULES line\n", ""},
		{"a suite that fails", func(*testing.T, *releaseRig) {}, []string{"RELEASE_GATED=", "SUITE_FAILS=yes"},
			"release: the suite failed on %COMMIT%: nothing is released\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newReleaseRig(t)
			tc.setup(t, r)
			commit := r.git(t, r.checkout, "rev-parse", "HEAD")
			if r.git(t, r.checkout, "status", "--porcelain") != "" {
				commit = r.onMain(t, "what stops the release")
			}
			remote := r.refs(t, r.remote)
			run := r.run(t, "release.sh", tc.env)
			says := strings.NewReplacer("%COMMIT%", commit[:9], "%TMP%", r.tmp).Replace(tc.says)
			// The last line is the release's own; the words of the program
			// that failed come before it.
			last := run.stderr
			if at := strings.LastIndex(strings.TrimSuffix(last, "\n"), "\n"); at >= 0 {
				last = last[at+1:]
			}
			if run.exit != 1 || !strings.HasPrefix(last, says) || (strings.HasSuffix(says, "\n") && last != says) || !strings.Contains(run.stderr, tc.also) {
				t.Errorf("exit %d, want 1, with %s and then %s\n%s\n%s", run.exit, quoted(tc.also), quoted(says), quoted(run.stdout), quoted(run.stderr))
			}
			if got := r.refs(t, r.remote); got != remote {
				t.Errorf("the remote changed:\n%s\nwas\n%s", got, remote)
			}
			if got, want := r.refs(t, r.checkout), "refs/heads/main "+commit; got != want {
				t.Errorf("the checkout's branches and tags are\n%s\nwant\n%s", got, want)
			}
			r.nothingLeft(t)
		})
	}
}

// A commit that is not on the remote's main is not released, and neither
// is one nobody can find, nor anything to a remote that is not one.
func TestReleaseOnlyOfMain(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	remote := r.refs(t, r.remote)
	r.edit(t, "core/go/core.go", "\"made up\"", "\"made up here\"")
	local := r.commit(t, "not pushed")
	empty := filepath.Join(r.dir, "empty.git")
	r.git(t, r.dir, "init", "--quiet", "--bare", empty)
	nowhere := filepath.Join(r.dir, "no-such-remote")
	for _, tc := range []struct {
		env  []string
		says string
	}{
		{nil, "release: " + local[:9] + " is not on main\n"},
		{[]string{"RELEASE_COMMIT=no-such-commit"}, "release: no such commit: no-such-commit\n"},
		{[]string{"RELEASE_REMOTE=" + nowhere}, "release: the remote (" + nowhere + ") cannot be read\n"},
		{[]string{"RELEASE_REMOTE=" + empty}, "release: the remote (" + empty + ") has no main branch\n"},
	} {
		run := r.run(t, "release.sh", tc.env)
		if run.exit != 1 || !strings.HasSuffix(run.stderr, tc.says) {
			t.Errorf("%v: exit %d\n%s\nwant\n%s", tc.env, run.exit, quoted(run.stderr), quoted(tc.says))
		}
	}
	if got := r.refs(t, r.remote); got != remote {
		t.Errorf("the remote changed:\n%s\nwas\n%s", got, remote)
	}
	r.nothingLeft(t)
}

// A switch is 1 or 0. Any other value is refused, before the remote is
// read — one that cannot be read does not get to say so first — and with
// nothing else said: taken for "not 1", DRY_RUN=true — or a DRY_RUN that
// is set and empty — would be the release, pushed. A remote that is named
// and empty is refused the same way: it is not origin, which here is the
// remote these runs would otherwise release to.
func TestReleaseRefusesAValueItDoesNotKnow(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	remote := r.refs(t, r.remote)
	nowhere := filepath.Join(r.dir, "no-such-remote")
	for _, tc := range []struct {
		env  []string
		says string
	}{
		{[]string{"DRY_RUN=true"}, "release: DRY_RUN is 1 or 0, not 'true'\n"},
		{[]string{"DRY_RUN=true", "RELEASE_REMOTE=" + nowhere}, "release: DRY_RUN is 1 or 0, not 'true'\n"},
		{[]string{"RELEASE_GATED=true", "RELEASE_REMOTE=" + nowhere}, "release: RELEASE_GATED is 1 or 0, not 'true'\n"},
		{[]string{"DRY_RUN=01"}, "release: DRY_RUN is 1 or 0, not '01'\n"},
		{[]string{"DRY_RUN="}, "release: DRY_RUN is 1 or 0, not ''\n"},
		{[]string{"RELEASE_GATED=yes"}, "release: RELEASE_GATED is 1 or 0, not 'yes'\n"},
		{[]string{"DRY_RUN=1", "RELEASE_GATED=10"}, "release: RELEASE_GATED is 1 or 0, not '10'\n"},
		{[]string{"RELEASE_REMOTE="}, "release: RELEASE_REMOTE is set and empty: name the remote, or leave it unset for origin\n"},
	} {
		run := r.run(t, "release.sh", tc.env)
		if run.exit != 1 || run.stdout != "" || run.stderr != tc.says {
			t.Errorf("%v: exit %d\n%s\n%s\nwant only\n%s", tc.env, run.exit, quoted(run.stdout), quoted(run.stderr), quoted(tc.says))
		}
		if _, err := os.Stat(filepath.Join(r.dir, "suite-ran")); err == nil {
			t.Errorf("%v: the suite ran", tc.env)
		}
	}
	if got := r.refs(t, r.remote); got != remote {
		t.Errorf("the remote changed:\n%s\nwas\n%s", got, remote)
	}
	r.nothingLeft(t)
}

// Each module's next version is the patch after its last vX.Y.Z tag on the
// remote — read as numbers, and from the remote: a tag that is only in the
// checkout, another module's, and one that is no release say nothing.
func TestReleaseGivesEachModuleItsNextVersion(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	commit := r.git(t, r.checkout, "rev-parse", "HEAD")
	for _, tag := range []string{"core/go/v0.3.9", "core/go/v0.3.10", "corex/go/v5.0.0", "cmd/go/v0.5.0-rc.1", "cmd/go/v00.6.0", "v3.0.0"} {
		r.git(t, r.checkout, "tag", tag)
	}
	r.git(t, r.checkout, "tag", "-a", "-m", "an annotated tag", "lang/go/v1.2.3")
	r.git(t, r.checkout, "push", "--quiet", "origin", "--tags")
	r.git(t, r.checkout, "tag", "core/go/v9.9.9") // here only

	run := r.run(t, "release.sh", []string{"DRY_RUN=1"})
	want := "==> release: 3 modules from " + commit[:9] + " (the repository)\n" +
		"    core/go              v0.3.11\n    lang/go              v1.2.4\n    cmd/go               v0.0.1\n"
	if run.exit != 0 || !strings.HasPrefix(run.stdout, want) ||
		!strings.Contains(run.stdout, "    3 tags    core/go/v0.3.11, lang/go/v1.2.4, cmd/go/v0.0.1\n") {
		t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
}

// A module's version can be named, where it is not to be the next patch:
// the plan says so, the module is tagged at it, and whoever requires the
// module is pinned to it.
func TestReleaseAtTheVersionsAskedFor(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	commit := r.git(t, r.checkout, "rev-parse", "HEAD")
	r.git(t, r.checkout, "tag", "core/go/v0.3.10")
	r.git(t, r.checkout, "push", "--quiet", "origin", "--tags")

	run := r.run(t, "release.sh", []string{"RELEASE_VERSIONS=core/go=0.4.0 cmd/go=v1.0.0"})
	want := "==> release: 3 modules from " + commit[:9] + " (the repository)\n" +
		"    core/go              v0.4.0  as asked (its last is v0.3.10)\n" +
		"    lang/go              v0.0.1\n" +
		"    cmd/go               v1.0.0  as asked\n"
	if run.exit != 0 || !strings.HasPrefix(run.stdout, want) {
		t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	if got := r.at(t, "lang/go/v0.0.1", "lang/go/go.mod"); !strings.Contains(got, "\t"+releasePath+"/core/go v0.4.0\n") {
		t.Errorf("lang/go/go.mod at its tag does not require the kernel at the version asked for:\n%s", got)
	}
	if got := r.at(t, "cmd/go/v1.0.0", "cmd/go/main.go"); !strings.Contains(got, "\nvar Version = \"1.0.0\"\n") {
		t.Errorf("cmd/go/main.go at v1.0.0:\n%s", got)
	}
	if got := r.git(t, r.remote, "log", "-1", "--format=%b", "refs/heads/main"); !strings.HasPrefix(got, "core/go v0.4.0\nlang/go v0.0.1\ncmd/go v1.0.0\n") {
		t.Errorf("the merge into main lists\n%s", got)
	}

	// What is asked for is looked at before anything is made.
	remote := r.refs(t, r.remote)
	r.git(t, r.checkout, "pull", "--quiet", "--ff-only", "origin", "main")
	for _, tc := range []struct{ asked, says string }{
		{"core/go=0.4.0", "release: RELEASE_VERSIONS gives core/go v0.4.0, which is not above its last version, v0.4.0\n"},
		{"core/go=0.3.11", "release: RELEASE_VERSIONS gives core/go v0.3.11, which is not above its last version, v0.4.0\n"},
		{"lang/go=0.0.10 core/go=0.10.0 lang/go=0.1.0", "release: RELEASE_VERSIONS names lang/go twice\n"},
		{"more/go=0.1.0", "release: RELEASE_VERSIONS names more/go, which is not a published module (PUBLISHED_MODULES in the Makefile)\n"},
		{"core/go", "release: RELEASE_VERSIONS: 'core/go' is not <module>=<version>\n"},
		{"core/go=1.0", "release: RELEASE_VERSIONS: '1.0' is not a version (X.Y.Z) for core/go\n"},
		{"core/go=1.0.0-rc.1", "release: RELEASE_VERSIONS: '1.0.0-rc.1' is not a version (X.Y.Z) for core/go\n"},
		{"core/go=01.0.0", "release: RELEASE_VERSIONS: '01.0.0' is not a version (X.Y.Z) for core/go\n"},
		{"core/go=2.0.0", "release: RELEASE_VERSIONS gives core/go v2.0.0: a major version above 1 belongs in the module's path too (…/v2), which this script does not write\n"},
	} {
		run := r.run(t, "release.sh", []string{"RELEASE_VERSIONS=" + tc.asked})
		if run.exit != 1 || run.stderr != tc.says {
			t.Errorf("%s: exit %d\n%s\nwant\n%s", tc.asked, run.exit, quoted(run.stderr), quoted(tc.says))
		}
	}
	// Numbers, not text: 0.10.0 is above 0.4.0.
	run = r.run(t, "release.sh", []string{"DRY_RUN=1", "RELEASE_VERSIONS=core/go=0.10.0"})
	if run.exit != 0 || !strings.Contains(run.stdout, "    core/go              v0.10.0  as asked (its last is v0.4.0)\n    lang/go              v0.0.2\n    cmd/go               v1.0.1\n") {
		t.Errorf("0.10.0 after 0.4.0: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	if got := r.refs(t, r.remote); got != remote {
		t.Errorf("the remote changed:\n%s\nwas\n%s", got, remote)
	}
	r.nothingLeft(t)
}

// The go command reads and builds in silence. While it does, the release
// says that it still runs: a line for a module's tidy and one for the
// check's install, each within the time asked of every task.
func TestReleaseSaysItStillRuns(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	// A go command that takes over each step that reads or builds modules
	// until the release has said once more that it still runs — it reads
	// what the run says — and no longer than ten seconds, for a release
	// that says nothing.
	// Waiting for the line, not for a time, is what a busy machine and a
	// clock read in whole seconds cannot fail.
	r.says = filepath.Join(r.dir, "says")
	r.standIn(t, "go", "slow", `case "$1 $2" in
'mod tidy'|'mod download'|'install -trimpath'|'build -mod=mod'|'build -trimpath'|'vet -trimpath'|'test -count=1')
  said=$(grep -c ': still running, ' '`+r.says+`'); tries=0
  while [ "$(grep -c ': still running, ' '`+r.says+`')" = "$said" ] && [ "$tries" -lt 100 ]; do
    sleep 0.1; tries=$((tries + 1))
  done ;;
esac`)
	run := r.run(t, "release.sh", []string{"DRY_RUN=1", "HEARTBEAT=1"})
	if run.exit != 0 {
		t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	for _, step := range []string{
		"release: core/go, go mod tidy", "release: cmd/go, go mod tidy", "release-verify: installing boru v0.0.1",
		"release-verify: fetching core/go v0.0.1", "release-verify: building core/go v0.0.1",
		"release-verify: fetching cmd/go v0.0.1", "release-verify: building cmd/go v0.0.1",
		"release-verify: examples/go, go mod tidy", "release-verify: examples/go, building",
		"release-verify: examples/go, go vet", "release-verify: examples/go, its tests",
	} {
		if !regexp.MustCompile(`(?m)^==> ` + regexp.QuoteMeta(step) + `: still running, [1-9][0-9]*s elapsed$`).MatchString(run.stderr) {
			t.Errorf("the release does not say that %s still runs\n%s", quoted(step), quoted(run.stderr))
		}
	}
	// And nothing else: what the go command says of the modules it reads
	// is for a failure.
	for _, line := range strings.Split(strings.TrimSuffix(run.stderr, "\n"), "\n") {
		if !strings.HasPrefix(line, "==> ") || !strings.Contains(line, ": still running, ") {
			t.Errorf("a release that went well says on its error stream: %s", quoted(line))
		}
	}
}

// A release that cannot remove its scratch directory has released all the
// same, and ends as one: it says what it leaves.
func TestReleaseThatCannotRemoveItsScratchDirectory(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	r.standIn(t, "rm", "keeping", `case "$*" in *boru-release.*) echo "rm: the test keeps this one" >&2; exit 1 ;; esac`)
	run := r.run(t, "release.sh", nil)
	left, err := filepath.Glob(filepath.Join(r.tmp, "boru-release.*"))
	if err != nil || len(left) != 1 {
		t.Fatalf("the run left %v (%v): want its one scratch directory\n%s\n%s", left, err, quoted(run.stdout), quoted(run.stderr))
	}
	if want := "rm: the test keeps this one\nrelease: the scratch directory " + left[0] + " could not be removed\n"; run.exit != 0 ||
		!strings.Contains(run.stdout, "\n==> release: pushed to origin — 3 tags, ") || run.stderr != want {
		t.Errorf("exit %d\n%s\n%s\nwant exit 0, the release pushed, and on the error stream\n%s",
			run.exit, quoted(run.stdout), quoted(run.stderr), quoted(want))
	}
	r.git(t, r.remote, "rev-parse", "cmd/go/v0.0.1")
}

// The suite runs on the commit released — in the run's scratch
// repository, not in the checkout, which may be on another commit —
// unless the run is told it passed, and never for a dry run.
func TestReleaseRunsTheSuiteUnlessToldItPassed(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	ran := filepath.Join(r.dir, "suite-ran")

	run := r.run(t, "release.sh", []string{"DRY_RUN=1", "RELEASE_GATED="})
	if _, err := os.Stat(ran); run.exit != 0 || err == nil || !strings.Contains(run.stdout, "==> release: a dry run does not run the suite\n") {
		t.Fatalf("a dry run: exit %d, the suite ran: %v\n%s\n%s", run.exit, err == nil, quoted(run.stdout), quoted(run.stderr))
	}
	commit := r.git(t, r.checkout, "rev-parse", "HEAD")
	run = r.run(t, "release.sh", []string{"RELEASE_GATED="})
	where, _ := os.ReadFile(ran)
	if run.exit != 0 || !strings.HasPrefix(string(where), "the suite ran in "+r.tmp+string(filepath.Separator)) ||
		strings.Count(string(where), "\n") != 1 || !strings.Contains(run.stdout, "==> release: the full suite, on "+commit[:9]+"\n") {
		t.Fatalf("not told: exit %d, and the suite says %s\n%s\n%s", run.exit, quoted(string(where)), quoted(run.stdout), quoted(run.stderr))
	}
	// The release is the commit's files and the pins: nothing of what the
	// suite left in the tree it ran in.
	if got := r.git(t, r.remote, "rev-parse", "core/go/v0.0.1^{commit}"); got != commit {
		t.Errorf("core/go/v0.0.1 is %s: want the commit released, %s, which pins nothing", got, commit)
	}
	if got, want := r.git(t, r.remote, "diff", "--name-only", commit, "refs/heads/release"),
		"cmd/go/go.mod\ncmd/go/go.sum\ncmd/go/main.go\nlang/go/go.mod\nlang/go/go.sum"; got != want {
		t.Errorf("the release changes\n%s\nwant the pins and the command's version, and no more:\n%s", got, want)
	}
	r.nothingLeft(t)
}

// The check on its own, as it runs after a release: of the newest release
// where it is or of the one named — the command installed, every module
// at the tag that release gave it, the examples on them.
func TestReleaseVerify(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	// Every check here is run with a workspace named: this checkout's,
	// where each module is the directory beside it. The check's own steps
	// have none — no directory stands in for a published module.
	check := func(env []string, args ...string) scriptRun {
		t.Helper()
		return r.run(t, "release-verify.sh", append([]string{"GOWORK=" + filepath.Join(r.checkout, "go.work")}, env...), args...)
	}
	none := check(nil)
	if want := "release-verify: no cmd/go tag to verify in origin\n"; none.exit != 1 || none.stderr != want {
		t.Errorf("nothing released: exit %d\n%s\nwant\n%s", none.exit, quoted(none.stderr), quoted(want))
	}
	nowhere := check([]string{"RELEASE_REPO=../nowhere"})
	if want := "release-verify: the tags of ../nowhere cannot be read\n"; nowhere.exit != 1 || !strings.HasSuffix(nowhere.stderr, want) {
		t.Errorf("a repository that is not there: exit %d\n%s\nwant it to end\n%s", nowhere.exit, quoted(nowhere.stderr), quoted(want))
	}
	if run := r.run(t, "release.sh", []string{"RELEASE_VERSIONS=cmd/go=0.9.0"}); run.exit != 0 {
		t.Fatalf("the release: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	// A tag that says who made it names its commit all the same: the
	// kernel's, made again that way.
	kernel := r.git(t, r.remote, "rev-parse", "core/go/v0.0.1")
	r.git(t, r.checkout, "tag", "-a", "-m", "the kernel, v0.0.1", "core/go/v0.0.1", kernel)
	r.git(t, r.checkout, "push", "--quiet", "--force", "origin", "core/go/v0.0.1")
	r.git(t, r.checkout, "tag", "-d", "core/go/v0.0.1")
	if got := r.git(t, r.remote, "cat-file", "-t", "core/go/v0.0.1"); got != "tag" {
		t.Fatalf("core/go/v0.0.1 on the remote is a %s: want a tag that says who made it", got)
	}

	// From a repository on this machine, named from the checkout's root:
	// its modules go into a module cache of the run's own.
	run := check([]string{"RELEASE_REPO=../hub/boru"})
	if want := releaseChecked("0.0.1", "0.0.1", "0.9.0"); run.exit != 0 || run.stdout != want {
		t.Errorf("from a repository on this machine: exit %d\n%s\n%s\nwant\n%s", run.exit, quoted(run.stdout), quoted(run.stderr), quoted(want))
	}
	r.nothingLeft(t)

	// From the remote, as after a release: the newest release there, its
	// version read as numbers, and one that is no release left aside. A
	// lower version tagged since, on main — which the newest release is not
	// made of — is not the release before it. And a release named is that
	// release: its modules are at the versions it gave them, not at their
	// newest.
	//
	// The library is tagged by hand as well, twice, on commits of main's —
	// where its go.mod builds for nobody outside the repository. Once
	// between the releases: the next release's own tag for it is one patch
	// on, and of a module's tags among a release's commits the highest is
	// the release's. And once since, above that: a tag that is on no
	// commit of the release is not its module's version.
	//
	// The examples are the release's too. The next release has an example
	// on what only its library has, and this checkout is at it: the
	// examples tried on the first release are that release's.
	r.git(t, r.checkout, "pull", "--quiet", "--ff-only", "origin", "main")
	r.edit(t, "lang/go/lang.go", "// Says is", "// Newer is what only this library says.\nfunc Newer() string { return \"newer\" }\n\n// Says is")
	r.edit(t, "examples/go/tier0/main.go", "lang.Says() }", "lang.Says() + lang.Newer() }")
	r.onMain(t, "an example on what only this library has")
	r.git(t, r.checkout, "tag", "lang/go/v0.0.2")
	r.git(t, r.checkout, "push", "--quiet", "origin", "lang/go/v0.0.2")
	if run := r.run(t, "release.sh", []string{"RELEASE_VERSIONS=cmd/go=0.10.0"}); run.exit != 0 {
		t.Fatalf("the next release: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	r.git(t, r.checkout, "pull", "--quiet", "--ff-only", "origin", "main")
	r.git(t, r.checkout, "tag", "cmd/go/v0.11.0-rc.1")
	r.git(t, r.checkout, "tag", "cmd/go/v0.9.5")
	r.git(t, r.checkout, "tag", "lang/go/v0.0.9")
	r.git(t, r.checkout, "push", "--quiet", "origin", "cmd/go/v0.11.0-rc.1", "cmd/go/v0.9.5", "lang/go/v0.0.9")
	// A checkout set to take every tag of its remote with whatever it
	// fetches: what the check fetches brings none, and moves nothing.
	r.git(t, r.checkout, "config", "remote.origin.tagOpt", "--tags")
	mine := r.refs(t, r.checkout)
	for _, tc := range []struct {
		name string
		args []string
		says string
	}{
		{"the newest", nil, releaseChecked("0.0.2", "0.0.3", "0.10.0")},
		{"the one named", []string{"v0.9.0"}, releaseChecked("0.0.1", "0.0.1", "0.9.0")},
		{"the one named by its number", []string{"0.9.0"}, releaseChecked("0.0.1", "0.0.1", "0.9.0")},
	} {
		run := check(nil, tc.args...)
		if run.exit != 0 || run.stdout != tc.says {
			t.Errorf("from the remote, %s: exit %d\n%s\n%s\nwant\n%s", tc.name, run.exit, quoted(run.stdout), quoted(run.stderr), quoted(tc.says))
		}
	}
	if got := r.refs(t, r.checkout); got != mine {
		t.Errorf("the check changed the checkout's branches or tags:\n%s\nwas\n%s", got, mine)
	}
	// From the remote, too, the modules went into a module cache of the
	// run's own: the machine's may have a version already, from wherever
	// it first came, and would answer for the remote.
	r.nothingLeft(t)

	// What is no release, and what is not a whole one.
	for _, tc := range []struct {
		name  string
		setup func()
		args  []string
		says  string
	}{
		{"a version nobody tagged", func() {}, []string{"v0.0.7"},
			"release-verify: origin has no release tagged cmd/go/v0.0.7\n"},
		{"a tag that is no release", func() {}, []string{"v0.11.0-rc.1"},
			"release-verify: origin has no release tagged cmd/go/v0.11.0-rc.1\n"},
		// The command tagged alone, by hand, on main. The modules' tags
		// of the release before are that release's.
		{"the command tagged alone", func() {
			r.git(t, r.checkout, "tag", "cmd/go/v0.10.1")
			r.git(t, r.checkout, "push", "--quiet", "origin", "cmd/go/v0.10.1")
		}, nil, "release-verify: core/go has no tag in the release of cmd/go/v0.10.1: a release tags every published module, on the commits since the release before\n"},
		// The kernel is tagged there too, by hand, above every release's
		// tag for it: the newest kernel there is has no licence.
		{"a tag on a commit with no list of modules", func() {
			r.edit(t, "Makefile", "PUBLISHED_MODULES := ", "MODULES := ")
			r.git(t, r.checkout, "rm", "--quiet", "LICENSE")
			r.commit(t, "no list of modules, and no licence")
			r.git(t, r.checkout, "tag", "cmd/go/v0.12.0")
			r.git(t, r.checkout, "tag", "core/go/v0.0.8")
			r.git(t, r.checkout, "push", "--quiet", "origin", "cmd/go/v0.12.0", "core/go/v0.0.8")
		}, nil, "release-verify: the Makefile of cmd/go/v0.12.0 has no PUBLISHED_MODULES line\n"},
	} {
		tc.setup()
		run := check(nil, tc.args...)
		if run.exit != 1 || run.stderr != tc.says || run.stdout != "" {
			t.Errorf("%s: exit %d\n%s\n%s\nwant\n%s", tc.name, run.exit, quoted(run.stdout), quoted(run.stderr), quoted(tc.says))
		}
	}
	// A release is checked on what it holds — its own list of modules, each
	// fetched at the version it gave it — not on what the checkout does, or
	// the newest tag: here neither has a list of modules or a licence.
	run = check(nil, "v0.9.0")
	if want := releaseChecked("0.0.1", "0.0.1", "0.9.0"); run.exit != 0 || run.stdout != want {
		t.Errorf("from a checkout with no list of modules and no licence: exit %d\n%s\n%s\nwant\n%s", run.exit, quoted(run.stdout), quoted(run.stderr), quoted(want))
	}
	// A tag the remote lists and then does not give.
	env := r.env
	r.standIn(t, "git", "no-fetch", "case \"$1\" in fetch) echo 'fatal: nothing is fetched today' >&2; exit 128 ;; esac")
	run = check(nil, "v0.10.0")
	r.env = env
	if want := "fatal: nothing is fetched today\nrelease-verify: cmd/go/v0.10.0 could not be fetched from origin\n"; run.exit != 1 || run.stderr != want {
		t.Errorf("a tag that cannot be fetched: exit %d\n%s\nwant\n%s", run.exit, quoted(run.stderr), quoted(want))
	}
	r.nothingLeft(t)
}

// The rehearsal releases a commit for real, to a remote of its own: the
// repository's remote and the checkout are as they were, whatever the
// environment says of a dry run or of the suite. It does so for a commit
// that is not on main, with the versions this checkout's tags give, and
// from a checkout that has one commit of history and no author — a CI
// job's.
//
// One of the checkout's tags is a pre-release, of a commit of main's. It
// is nobody's last release — the command's next version is its first —
// and it is not the tag the rehearsal looks at afterwards, though it sorts
// above the one the release made.
func TestReleaseRehearsal(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	r.git(t, r.checkout, "tag", "core/go/v0.2.0")
	r.git(t, r.checkout, "tag", "cmd/go/v0.5.0-rc.1")
	r.edit(t, "core/go/core.go", "\"made up\"", "\"made up here\"")
	local := r.commit(t, "not pushed")
	remote, mine := r.refs(t, r.remote), r.refs(t, r.checkout)
	rehearsed := func(commit string) string {
		return "==> release-rehearsal: 3 modules released from " + commit[:9] + " to a scratch remote and checked from it; main kept its files\n"
	}

	run := r.run(t, "release-rehearsal.sh", []string{"DRY_RUN=1", "RELEASE_GATED=", "RELEASE_REMOTE=origin", "RELEASE_COMMIT=no-such-commit",
		"RELEASE_REPO=" + r.remote, "RELEASE_PUBLIC=1", "RELEASE_API_REPORT=" + filepath.Join(r.dir, "api.md")})
	plan := "==> release: 3 modules from " + local[:9] + " (not pushed)\n" +
		"    core/go              v0.2.1\n    lang/go              v0.0.1\n    cmd/go               v0.0.1\n"
	if run.exit != 0 || run.stderr != "" || !strings.HasSuffix(run.stdout, rehearsed(local)) || !strings.Contains(run.stdout, plan) ||
		!strings.HasPrefix(run.stdout, "==> release-rehearsal: releasing "+local[:9]+" to a scratch remote\n") ||
		!strings.Contains(run.stdout, "\n==> release-rehearsal: checking the release from the scratch remote, as after a release\n"+
			releaseChecked("0.2.1", "0.0.1", "0.0.1")+rehearsed(local)) {
		t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	if _, err := os.Stat(filepath.Join(r.dir, "suite-ran")); err == nil {
		t.Errorf("the rehearsal ran the suite: CI is what runs it")
	}
	// The API is said once, by the release; the check after it makes no
	// report, whatever file the environment names for one.
	if strings.Count(run.stdout, apiFirst) != 1 || !strings.Contains(run.stdout, releaseChecked("0.2.1", "0.0.1", "0.0.1")+apiFirst) {
		t.Errorf("the rehearsal says of the API\n%s", quoted(run.stdout))
	}
	if _, err := os.Stat(filepath.Join(r.dir, "api.md")); err == nil {
		t.Errorf("the rehearsal's check wrote the API to the file the environment named")
	}
	if got := r.refs(t, r.remote); got != remote {
		t.Errorf("the rehearsal changed the repository's remote:\n%s\nwas\n%s", got, remote)
	}
	if got := r.refs(t, r.checkout); got != mine {
		t.Errorf("the rehearsal changed the checkout's branches or tags:\n%s\nwas\n%s", got, mine)
	}
	r.nothingLeft(t)

	// A commit named, where it is not the one checked out.
	pushed := r.git(t, r.checkout, "rev-parse", "HEAD~1")
	run = r.run(t, "release-rehearsal.sh", nil, pushed)
	if run.exit != 0 || !strings.HasSuffix(run.stdout, rehearsed(pushed)) {
		t.Errorf("a commit named: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	run = r.run(t, "release-rehearsal.sh", nil, "no-such-commit")
	if want := "release-rehearsal: no such commit: no-such-commit\n"; run.exit != 1 || run.stderr != want {
		t.Errorf("a commit nobody has: exit %d\n%s\nwant\n%s", run.exit, quoted(run.stderr), quoted(want))
	}

	// One commit of history — its parent is not there, as in a CI job's
	// checkout — and no author. The rehearsal goes as well, and git has
	// nothing to say of a commit it cannot read.
	shallow := filepath.Join(r.dir, "shallow")
	r.git(t, r.dir, "clone", "--quiet", "--depth", "1", "file://"+filepath.ToSlash(r.checkout), shallow)
	commit := r.git(t, shallow, "rev-parse", "HEAD")
	if commit != local || !strings.Contains(r.git(t, shallow, "cat-file", "-p", "HEAD"), "\nparent ") ||
		r.git(t, shallow, "rev-list", "--count", "HEAD") != "1" {
		t.Fatalf("the shallow checkout is not one commit with its parent missing")
	}
	run = r.runIn(t, shallow, "release-rehearsal.sh", nil)
	if run.exit != 0 || run.stderr != "" || !strings.HasSuffix(run.stdout, rehearsed(commit)) {
		t.Fatalf("from a shallow checkout: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}

	// A release that cannot be made is a rehearsal that fails.
	r.edit(t, "Makefile", "core/go lang/go cmd/go", "lang/go core/go cmd/go")
	r.commit(t, "out of order")
	run = r.run(t, "release-rehearsal.sh", nil)
	if want := "release: PUBLISHED_MODULES lists lang/go before core/go, which it requires: a module comes after the ones it requires\n"; run.exit != 1 || run.stderr != want {
		t.Errorf("a list out of order: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	if got := r.refs(t, r.remote); got != remote {
		t.Errorf("the rehearsals changed the repository's remote:\n%s\nwas\n%s", got, remote)
	}
	r.nothingLeft(t)
}

// After a release the rehearsal holds a commit to what the release will:
// it has the last release among its ancestors, or it is refused.
// The rehearsal's own look at its remote, which a release that went wrong
// does not pass. Each case breaks the release script in one way that the
// script's own check, an install of the command, does not see.
func TestReleaseRehearsalLooksAtWhatWasReleased(t *testing.T) {
	for _, tc := range []struct {
		name   string
		breaks [][2]string // the script's text, and what it becomes
		more   bool        // a fourth module, which the command does not require
		says   string      // with %COMMIT% for the commit's short name
	}{
		{"a module's tag is not pushed", [][2]string{
			{"  tags=\"$tags $m/v$v\"\n", "  [ \"$m\" = more/go ] || tags=\"$tags $m/v$v\"\n"},
		}, true, "more/go has no new tag in the remote"},
		{"a module is tagged twice", [][2]string{
			{"  tags=\"$tags $m/v$v\"\n", "  tags=\"$tags $m/v$v\"\n  [ \"$m\" != core/go ] || { git tag \"$m/v0.0.9\"; tags=\"$tags $m/v0.0.9\"; }\n"},
		}, false, "the release made two tags for core/go: core/go/v0.0.1 and core/go/v0.0.9"},
		{"a tag that is no module's", [][2]string{
			{"  tags=\"$tags $m/v$v\"\n", "  tags=\"$tags $m/v$v\"\n  [ \"$m\" != core/go ] || { git tag stray/v0.0.1; tags=\"$tags stray/v0.0.1\"; }\n"},
		}, false, "the release made 4 tags, for its 3 modules"},
		{"the release branch stops short of a tag", [][2]string{
			{"LINE=$(git rev-parse HEAD)\n", "git reset --quiet --hard HEAD~1\nLINE=$(git rev-parse HEAD)\n"},
		}, false, "cmd/go/v0.0.1 is not on the release branch"},
		{"a module is tagged with a replace", [][2]string{
			{"edits=\"$edits -dropreplace=$REPO_PATH/$s -require", "edits=\"$edits $([ \"$m\" = lang/go ] || echo \"-dropreplace=$REPO_PATH/$s\") -require"},
			{"  publishable \"$m\"\n", "  [ \"$m\" = lang/go ] || publishable \"$m\"\n"},
		}, false, "lang/go/go.mod at lang/go/v0.0.1 has a replace directive"},
		{"main is not given the release", [][2]string{
			{"MERGED=$(git rev-parse HEAD)\n", "git reset --quiet --hard \"$MAIN\"\nMERGED=$(git rev-parse HEAD)\n"},
		}, false, "the release branch is not among main's ancestors"},
		{"main is given the release's files", [][2]string{
			{"git merge --quiet -s ours release-work ", "git merge --quiet --no-ff release-work "},
		}, false, "main's files are not %COMMIT%'s after the release"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newReleaseRig(t)
			for _, broken := range tc.breaks {
				r.edit(t, "scripts/release.sh", broken[0], broken[1])
			}
			if tc.more {
				r.write(t, "more/go/go.mod", "module "+releasePath+"/more/go\n\ngo "+r.floor+"\n")
				r.write(t, "more/go/more.go", "package more\n")
				r.edit(t, "Makefile", "core/go lang/go cmd/go", "core/go lang/go cmd/go more/go")
			}
			commit := r.commit(t, "a release script that goes wrong")
			run := r.run(t, "release-rehearsal.sh", nil)
			want := "release-rehearsal: " + strings.ReplaceAll(tc.says, "%COMMIT%", commit[:9]) + "\n"
			// The release went through — it passed its check as built, once,
			// and was pushed: the look alone finds it, before anything is
			// read from the remote.
			if run.exit != 1 || !strings.HasSuffix(run.stderr, want) ||
				!strings.Contains(run.stdout, "\n==> release: pushed to ") || strings.Count(run.stdout, releaseExamplesPass) != 1 {
				t.Errorf("exit %d, want 1 with %s after a release that passed its check and was pushed\n%s\n%s", run.exit, quoted(want), quoted(run.stdout), quoted(run.stderr))
			}
			r.nothingLeft(t)
		})
	}
}

func TestReleaseRehearsalAfterARelease(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	pushed := r.git(t, r.checkout, "rev-parse", "HEAD")
	r.edit(t, "core/go/core.go", "\"made up\"", "\"made up here\"")
	local := r.commit(t, "begun before the release")
	if run := r.run(t, "release.sh", []string{"RELEASE_COMMIT=" + pushed}); run.exit != 0 {
		t.Fatalf("the release: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	r.git(t, r.checkout, "fetch", "--quiet", "origin")
	release := r.git(t, r.checkout, "rev-parse", "refs/remotes/origin/release")

	run := r.run(t, "release-rehearsal.sh", nil)
	if want := "release: the last release (the release branch, " + release[:9] + ") is not merged into " + local[:9] + "; merge release into main first\n"; run.exit != 1 || run.stderr != want {
		t.Errorf("a commit without the last release: exit %d\n%s\nwant\n%s", run.exit, quoted(run.stderr), quoted(want))
	}
	r.git(t, r.checkout, "merge", "--quiet", "--no-edit", "refs/remotes/origin/main")
	merged := r.git(t, r.checkout, "rev-parse", "HEAD")
	run = r.run(t, "release-rehearsal.sh", nil)
	if run.exit != 0 || !strings.Contains(run.stdout, "    core/go              v0.0.2\n    lang/go              v0.0.2\n    cmd/go               v0.0.2\n") ||
		!strings.HasSuffix(run.stdout, "==> release-rehearsal: 3 modules released from "+merged[:9]+" to a scratch remote and checked from it; main kept its files\n") {
		t.Errorf("with the last release merged in: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	r.nothingLeft(t)
}
