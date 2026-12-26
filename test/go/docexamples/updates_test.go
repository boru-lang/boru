// updates_test.go runs scripts/updates.sh — what keeps a dependency update
// mergeable — over a small workspace of its own, and holds this
// repository to what the script checks.
//
// The script's two answers are easy to get wrong in ways no ordinary day
// shows. The order of the modules is the order the update bot is given, and
// only a workspace whose alphabet and whose requirements disagree tells one
// from the other. And a check that every go.mod is tidy is green for months
// before the first update that leaves a module behind; here a module is
// left behind on purpose.
package docexamples

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// scriptRun is one run of a repository script.
type scriptRun struct {
	stdout, stderr string
	exit           int
}

// runRepoScript runs scripts/<name> with args and env (KEY=value) added to
// the environment. The go command it finds neither reaches the network nor
// switches toolchain: what these tests run needs neither.
func runRepoScript(t *testing.T, name string, env []string, args ...string) scriptRun {
	t.Helper()
	needTools(t, "scripts/"+name, "jq", "git")
	root, err := filepath.Abs(docRoot())
	if err != nil {
		t.Fatal(err)
	}
	return runScriptAt(t, filepath.Join(root, "scripts", name),
		append([]string{"GITHUB_ACTIONS=", "GOFLAGS=", "GOWORK=", "GOPROXY=off", "GOTOOLCHAIN=local"}, env...), args...)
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

// runScriptAt runs the bash script at path with args, and env (KEY=value)
// added to the environment.
func runScriptAt(t *testing.T, path string, env []string, args ...string) scriptRun {
	t.Helper()
	needTools(t, filepath.Base(path))
	cmd := exec.Command("bash", append([]string{path}, args...)...)
	cmd.Env = append(os.Environ(), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	run := scriptRun{}
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("running %s: %v", path, err)
		}
		run.exit = exitErr.ExitCode()
	}
	run.stdout, run.stderr = stdout.String(), stderr.String()
	return run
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

// The bot's configuration around its list of modules.
const (
	botHead = "version: 2\nupdates:\n  - package-ecosystem: gomod\n    directories:\n      # BEGIN modules — written by a script\n"
	botTail = "      # END modules\n    schedule:\n      interval: weekly\n"
)

func botConfig(dirs ...string) string {
	var list strings.Builder
	for _, dir := range dirs {
		list.WriteString("      - " + dir + "\n")
	}
	return botHead + list.String() + botTail
}

// updatesWorkspace is a workspace of three modules: zlib and mid stand
// alone, app requires zlib. By name app comes first; by what requires what
// it comes after zlib; and go.work names them in neither order. Its bot
// configuration lists them as listed.
func updatesWorkspace(t *testing.T, listed ...string) string {
	t.Helper()
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"go.work":      "go 1.21\n\nuse (\n\t./zlib\n\t./app\n\t./mid\n)\n",
		"zlib/go.mod":  "module example.test/zlib\n\ngo 1.21\n",
		"zlib/zlib.go": "package zlib\n\n// Level is here to be imported.\nconst Level = 6\n",
		"mid/go.mod":   "module example.test/mid\n\ngo 1.21\n",
		"mid/mid.go":   "package mid\n",
		"app/go.mod":   "module example.test/app\n\ngo 1.21\n\nrequire example.test/zlib v0.0.0\n\nreplace example.test/zlib => ../zlib\n",
		"app/app.go":   "package app\n\nimport \"example.test/zlib\"\n\n// Level is zlib's.\nconst Level = zlib.Level\n",
	})
	if listed != nil {
		writeTree(t, root, map[string]string{".github/dependabot.yml": botConfig(listed...)})
	}
	return root
}

func updates(t *testing.T, root string, command ...string) scriptRun {
	t.Helper()
	return runRepoScript(t, "updates.sh", []string{"UPDATES_ROOT=" + root}, command...)
}

// A module is listed after every module it requires, and among the ones
// that are ready the first by name: app waits for zlib, and mid — which
// nothing orders — goes first. The order go.work names them in is not
// part of it.
func TestUpdatesListsAModuleAfterWhatItRequires(t *testing.T) {
	run := updates(t, updatesWorkspace(t), "modules")
	if run.exit != 0 || run.stdout != "mid\nzlib\napp\n" {
		t.Errorf("exit %d, modules\n%s\nwant mid, zlib, app\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
}

// A workspace that uses no module has nothing to list, and says so.
func TestUpdatesRefusesAnEmptyWorkspace(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"go.work": "go 1.21\n"})
	run := updates(t, root, "modules")
	if run.exit != 1 || run.stdout != "" || !strings.Contains(run.stderr, "updates: go.work uses no module") {
		t.Errorf("exit %d, want 1 and the reason\nstdout:\n%s\nstderr:\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
}

// Modules that require each other have no such order; the script says so
// rather than list some of them.
func TestUpdatesRefusesACircle(t *testing.T) {
	root := updatesWorkspace(t)
	writeTree(t, root, map[string]string{
		"zlib/go.mod": "module example.test/zlib\n\ngo 1.21\n\nrequire example.test/app v0.0.0\n\nreplace example.test/app => ../app\n",
	})
	run := updates(t, root, "modules")
	if run.exit == 0 || !strings.Contains(run.stderr, "require each other in a circle") {
		t.Errorf("exit %d, want a refusal naming the circle\nstdout:\n%s\nstderr:\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
}

// A directory go.work uses that holds no go.mod is a broken workspace: no
// command goes on without it — not past it, and not with the go.mod of a
// directory above.
func TestUpdatesRefusesAModuleThatIsNotThere(t *testing.T) {
	root := updatesWorkspace(t, "/mid", "/zlib", "/app")
	// A go.mod above the workspace's modules, which the missing one must
	// not be taken for.
	writeTree(t, root, map[string]string{"go.mod": "module example.test/above\n\ngo 1.21\n"})
	if err := os.Remove(filepath.Join(root, "mid", "go.mod")); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"modules", "bot-check", "bot-sync", "tidy-check", "tidy"} {
		run := updates(t, root, command)
		if run.exit == 0 || strings.Contains(run.stdout, "==> updates: .github") || strings.Contains(run.stdout, "every go.mod and go.sum tidy") {
			t.Errorf("%s: exit %d, want a failure and no verdict\n%s\n%s", command, run.exit, quoted(run.stdout), quoted(run.stderr))
		}
	}
}

func TestUpdatesBotCheck(t *testing.T) {
	for _, tc := range []struct {
		name   string
		listed []string
		exit   int
		want   []string // lines of the report
	}{
		{"in order", []string{"/mid", "/zlib", "/app"}, 0,
			[]string{"==> updates: .github/dependabot.yml names the workspace's 3 modules"}},
		// Every module is there, by name: the bot would update app before
		// the zlib it requires.
		{"by name", []string{"/app", "/mid", "/zlib"}, 1,
			[]string{"    listed, and no module of the workspace or out of place: /app", "    missing or out of place: /app", "    run: scripts/updates.sh bot-sync"}},
		{"a module missing", []string{"/mid", "/app"}, 1,
			[]string{"    missing or out of place: /zlib", "    run: scripts/updates.sh bot-sync"}},
		{"a directory that is no module", []string{"/mid", "/zlib", "/gone", "/app"}, 1,
			[]string{"    listed, and no module of the workspace or out of place: /gone"}},
		{"none listed", []string{}, 1,
			[]string{"    missing or out of place: /mid", "    missing or out of place: /zlib", "    missing or out of place: /app"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := updates(t, updatesWorkspace(t, tc.listed...), "bot-check")
			if run.exit != tc.exit {
				t.Errorf("exit %d, want %d\n%s\n%s", run.exit, tc.exit, quoted(run.stdout), quoted(run.stderr))
			}
			wantLines(t, "the report", run.stdout, tc.want...)
		})
	}
}

// Without its two marks the list cannot be found, read or written: both
// commands refuse, and the file is left as it was.
func TestUpdatesBotNeedsItsMarks(t *testing.T) {
	for _, tc := range []struct{ name, config string }{
		{"no marks", "version: 2\nupdates: []\n"},
		{"no end", botHead + "      - /mid\n"},
		{"the end first", botTail + botHead},
		{"two lists", botConfig("/mid") + botConfig("/zlib")},
		{"two beginnings", botHead + "      - /mid\n      # BEGIN modules, again\n" + botTail},
	} {
		for _, command := range []string{"bot-check", "bot-sync"} {
			t.Run(tc.name+", "+command, func(t *testing.T) {
				root := updatesWorkspace(t)
				writeTree(t, root, map[string]string{".github/dependabot.yml": tc.config})
				run := updates(t, root, command)
				if run.exit != 1 || !strings.Contains(run.stderr, "needs one '# BEGIN modules' line and, after it, one '# END modules' line") {
					t.Errorf("exit %d, want 1 and the marks named\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
				}
				after, err := os.ReadFile(filepath.Join(root, ".github", "dependabot.yml"))
				if err != nil || string(after) != tc.config {
					t.Errorf("the file was changed (%v):\n%s", err, quoted(string(after)))
				}
			})
		}
	}
	for _, command := range []string{"bot-check", "bot-sync"} {
		t.Run("no file, "+command, func(t *testing.T) {
			root := updatesWorkspace(t)
			run := updates(t, root, command)
			if run.exit != 1 || !strings.Contains(run.stderr, ".github/dependabot.yml is missing") {
				t.Errorf("exit %d, want 1 and the file named\n%s", run.exit, quoted(run.stderr))
			}
			if _, err := os.Stat(filepath.Join(root, ".github", "dependabot.yml")); err == nil {
				t.Error("the file was made")
			}
		})
	}
}

// bot-sync writes the list and nothing else: what stands before the first
// mark and after the second is the file's own.
func TestUpdatesBotSync(t *testing.T) {
	root := updatesWorkspace(t, "/app", "/gone")
	run := updates(t, root, "bot-sync")
	if run.exit != 0 {
		t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	// It ends on the check's verdict of what it wrote.
	wantLines(t, "the report", run.stdout, "==> updates: .github/dependabot.yml names the workspace's 3 modules")
	got, err := os.ReadFile(filepath.Join(root, ".github", "dependabot.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if want := botConfig("/mid", "/zlib", "/app"); string(got) != want {
		t.Errorf("the file is\n%s\nwant\n%s", quoted(string(got)), quoted(want))
	}
	if run := updates(t, root, "bot-check"); run.exit != 0 {
		t.Errorf("bot-check after bot-sync: exit %d\n%s", run.exit, quoted(run.stdout))
	}
}

// leaveAppBehind gives app a requirement it does not use — what a go.mod
// looks like when an update has passed it by: not what `go mod tidy` writes.
func leaveAppBehind(t *testing.T, root string) {
	t.Helper()
	writeTree(t, root, map[string]string{
		"app/go.mod": "module example.test/app\n\ngo 1.21\n\nrequire (\n\texample.test/mid v0.0.0\n\texample.test/zlib v0.0.0\n)\n\nreplace (\n\texample.test/mid => ../mid\n\texample.test/zlib => ../zlib\n)\n",
	})
}

func TestUpdatesTidyCheck(t *testing.T) {
	root := updatesWorkspace(t)
	run := updates(t, root, "tidy-check")
	if run.exit != 0 {
		t.Fatalf("a tidy workspace: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	wantLines(t, "the report", run.stdout, "==> updates: 3 modules, every go.mod and go.sum tidy")
	// Each module is named as the check reaches it, with how far down the
	// list that is: a tidy module prints nothing else.
	wantLines(t, "the progress", run.stderr, "    [1/3, 33%] tidy? mid", "    [2/3, 66%] tidy? zlib", "    [3/3, 100%] tidy? app")

	leaveAppBehind(t, root)
	run = updates(t, root, "tidy-check")
	if run.exit != 1 {
		t.Errorf("a module left behind: exit %d, want 1\n%s", run.exit, quoted(run.stdout))
	}
	// The module, the line that would go, and what to run — and no other
	// module named.
	wantLines(t, "the report", run.stdout,
		"==> updates: app is not tidy",
		"    -	example.test/mid v0.0.0",
		"==> updates: not tidy: app",
		"    run: make tidy",
	)
	for _, other := range []string{"mid is not tidy", "zlib is not tidy"} {
		if strings.Contains(run.stdout, other) {
			t.Errorf("the report says %q:\n%s", other, quoted(run.stdout))
		}
	}
}

func TestUpdatesTidy(t *testing.T) {
	root := updatesWorkspace(t)
	leaveAppBehind(t, root)
	run := updates(t, root, "tidy")
	if run.exit != 0 {
		t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	mod, err := os.ReadFile(filepath.Join(root, "app", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(mod), "example.test/mid v0.0.0") || !strings.Contains(string(mod), "example.test/zlib v0.0.0") {
		t.Errorf("app/go.mod after tidy:\n%s", quoted(string(mod)))
	}
	// In the order of the list: the progress names each module as it goes,
	// and the check that follows names each again.
	var order []string
	for _, line := range strings.Split(run.stderr, "\n") {
		if _, module, ok := strings.Cut(line, "] go mod tidy: "); ok {
			order = append(order, module)
		}
	}
	if strings.Join(order, " ") != "mid zlib app" {
		t.Errorf("tidied in the order %v, want mid zlib app\n%s", order, quoted(run.stderr))
	}
	wantLines(t, "the progress", run.stderr, "    [1/3, 33%] go mod tidy: mid", "    [3/3, 100%] go mod tidy: app", "    [3/3, 100%] tidy? app")
	// It ends on the check's verdict, not on its own word.
	wantLines(t, "the report", run.stdout, "==> updates: 3 modules, every go.mod and go.sum tidy")
	if run := updates(t, root, "tidy-check"); run.exit != 0 {
		t.Errorf("tidy-check after tidy: exit %d\n%s", run.exit, quoted(run.stdout))
	}
}

// A module that cannot be tidied — here one that imports a package no
// module provides — stops the run there, failed: the modules after it are
// not tidied against a module left as it was.
func TestUpdatesTidyStopsAtAModuleItCannotTidy(t *testing.T) {
	root := updatesWorkspace(t)
	writeTree(t, root, map[string]string{
		"mid/mid.go": "package mid\n\nimport _ \"example.test/nowhere\"\n",
	})
	run := updates(t, root, "tidy")
	if run.exit != 1 || !strings.Contains(run.stderr, "    [1/3, 33%] go mod tidy: mid") ||
		strings.Contains(run.stderr, "go mod tidy: zlib") || strings.Contains(run.stderr, "go mod tidy: app") {
		t.Errorf("exit %d, want 1 and the run stopped at mid\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	if strings.Contains(run.stdout, "every go.mod and go.sum tidy") {
		t.Errorf("the run ends on a verdict:\n%s", quoted(run.stdout))
	}
	// The check says the same of it, by name.
	run = updates(t, root, "tidy-check")
	if run.exit != 1 {
		t.Errorf("tidy-check: exit %d, want 1\n%s", run.exit, quoted(run.stdout))
	}
	wantLines(t, "the report", run.stdout, "==> updates: mid is not tidy", "==> updates: not tidy: mid")
}

// slowGo is the go command, slow at its first tidy: the pause stands for a
// module cache that has to be filled first.
const slowGo = `#!/bin/sh
if [ "$1 $2" = "mod tidy" ] && [ ! -e "$SLOW_ONCE" ]; then
  : > "$SLOW_ONCE"
  sleep 2.5
fi
exec "$REAL_GO" "$@"
`

// While a module takes long, the check says that it still runs: with a
// cold module cache it fetches for as long as that takes, and a check that
// is silent for a minute looks the same as one that hangs.
func TestUpdatesTidySaysItStillRuns(t *testing.T) {
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go is not on PATH")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(slowGo), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"tidy-check", "tidy"} {
		env := []string{
			"UPDATES_ROOT=" + updatesWorkspace(t),
			"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
			"REAL_GO=" + realGo, "SLOW_ONCE=" + filepath.Join(t.TempDir(), "slept"), "HEARTBEAT=1",
		}
		run := runRepoScript(t, "updates.sh", env, command)
		if run.exit != 0 || !strings.Contains(run.stderr, "==> updates "+command+": still running, ") {
			t.Errorf("%s with a module that takes 2.5 s, a heartbeat every second: exit %d and no line that it still runs\n%s",
				command, run.exit, quoted(run.stderr))
		}
		// The script's own output is as without the heartbeat.
		wantLines(t, "the report", run.stdout, "==> updates: 3 modules, every go.mod and go.sum tidy")
	}
}

func TestUpdatesUsage(t *testing.T) {
	root := updatesWorkspace(t)
	for _, command := range [][]string{nil, {"tidy-everything"}, {"tidy", "now"}} {
		run := updates(t, root, command...)
		if run.exit != 2 || !strings.Contains(run.stderr, "scripts/updates.sh — what keeps a dependency update mergeable.") ||
			!strings.Contains(run.stderr, "runs every command over a small workspace of its own.") {
			t.Errorf("%v: exit %d, want 2 and the script's own header, whole\n%s", command, run.exit, quoted(run.stderr))
		}
	}
}

// This repository: the bot's configuration names the workspace's modules.
// CI's `updates` step says the same; here `go test` does.
func TestUpdateBotNamesTheWorkspace(t *testing.T) {
	root, err := filepath.Abs(docRoot())
	if err != nil {
		t.Fatal(err)
	}
	run := runRepoScript(t, "updates.sh", []string{"UPDATES_ROOT=" + root}, "bot-check")
	if run.exit != 0 {
		t.Errorf("scripts/updates.sh bot-check: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
}

// notUpdated is every Go module in the repository that the workspace — and
// with it the update bot and the tidy check — leaves out, and why.
var notUpdated = map[string]string{
	"editors/tree-sitter/bindings/go": "a generated binding, outside the workspace, which no job builds",
}

// TestEveryGoModuleIsUpdatedOrExcused: a go.mod is in go.work, where the
// bot updates it and the tidy check reads it, or it is named above with its
// reason. A module added beside the workspace would otherwise keep the
// requirements it was born with, and nothing would say so.
func TestEveryGoModuleIsUpdatedOrExcused(t *testing.T) {
	root := docRoot()
	out, err := exec.Command("go", "work", "edit", "-json", filepath.Join(root, "go.work")).Output()
	if err != nil {
		t.Fatalf("go work edit -json: %v", err)
	}
	var work struct {
		Use []struct{ DiskPath string }
	}
	if err := json.Unmarshal(out, &work); err != nil {
		t.Fatal(err)
	}
	inWorkspace := map[string]bool{}
	for _, use := range work.Use {
		inWorkspace[filepath.ToSlash(filepath.Clean(use.DiskPath))] = true
	}
	if len(inWorkspace) == 0 {
		t.Fatal("go.work uses no module")
	}
	var found []string
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			// Not the repository's own modules: version control, installed
			// packages, fixtures.
			if path != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if name == "go.mod" {
			rel, err := filepath.Rel(root, filepath.Dir(path))
			if err != nil {
				return err
			}
			found = append(found, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(found)
	seen := map[string]bool{}
	for _, dir := range found {
		seen[dir] = true
		if _, excused := notUpdated[dir]; !inWorkspace[dir] && !excused {
			t.Errorf("%s/go.mod is not in go.work and not in notUpdated: nothing updates it. Add it to go.work (then `scripts/updates.sh bot-sync`), or name it there with the reason", dir)
		}
		if _, excused := notUpdated[dir]; inWorkspace[dir] && excused {
			t.Errorf("%s is in go.work and still in notUpdated: remove the entry", dir)
		}
	}
	for dir := range notUpdated {
		if !seen[dir] {
			t.Errorf("notUpdated names %s, which has no go.mod: remove the entry", dir)
		}
	}
	for dir := range inWorkspace {
		if !seen[dir] {
			t.Errorf("go.work uses %s, which has no go.mod", dir)
		}
	}
}
