// api_test.go is the report of what changed in each module's API since the
// release before. scripts/release-verify.sh makes it where a file is named
// for it, with the Go team's apidiff; scripts/release.sh asks for it, and
// puts it on the workflow's page.
package release

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// apiFirst is the report of a first release.
const apiFirst = "### The API\n\nboru v0.0.1 is the first release: there is nothing before it to compare with.\n"

// apiAgainst is how the report of a release begins that has one before
// it, down to the table's heading.
func apiAgainst(before string) string {
	return "### The API\n\nWhat another module can import of each one, against what it could at the release before (boru " + before +
		"): as `apidiff` reads them, on " + runtime.GOOS + "/" + runtime.GOARCH +
		". An incompatible change is one that a program built on the version before may not build with.\n\n" +
		"| module | before | now | what changed |\n|---|---|---|---|\n"
}

var apiPinRe = regexp.MustCompile(`(?m)^APIDIFF=(\S+)@(\S+)$`)

// apiPin is the API tool as scripts/release-verify.sh names it: the module
// apidiff is a command of, and its version.
func apiPin(t *testing.T) (module, version string) {
	t.Helper()
	script, err := os.ReadFile(filepath.Join(repoRoot(), "scripts", "release-verify.sh"))
	if err != nil {
		t.Fatal(err)
	}
	pin := apiPinRe.FindAllStringSubmatch(string(script), -1)
	if len(pin) != 1 {
		t.Fatalf("scripts/release-verify.sh names the API tool %d times: want one line APIDIFF=<module>@<version>", len(pin))
	}
	return pin[0][1], pin[0][2]
}

// asProxy names a directory of downloads to the go command as a proxy: a
// file:// URL, in a list that is split at commas and bars.
func asProxy(dir string) string {
	return "file://" + strings.NewReplacer("%", "%25", ",", "%2C", "|", "%7C", "?", "%3F", "#", "%23").Replace(filepath.ToSlash(dir))
}

var (
	apiToolOnce sync.Once
	apiToolHas  map[string][]byte // what a build of the tool downloads: a file under cache/download, and what it holds
	apiToolErr  error
)

// apiToolDownloads builds the API tool as the check does — by a module
// that requires the tool's and has nothing else — and returns what the go
// command downloaded for that. It builds it twice. First with this
// machine's own module cache and network: a machine that never built the
// tool fetches its modules here, once. Then with a module cache that holds
// nothing and the machine's as its one proxy: what that one has downloaded
// afterwards is what the build needs, and no more.
func apiToolDownloads(module, version string) (map[string][]byte, error) {
	tmp, err := os.MkdirTemp("", "boru-api-tool")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	goMod := "module release-test.invalid/tool\n\ngo " + strings.TrimPrefix(strings.Fields(runtime.Version())[0], "go") +
		"\n\nrequire " + module + " " + version + "\n"
	build := func(name string, env ...string) error {
		dir := filepath.Join(tmp, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
			return err
		}
		cmd := exec.Command("go", "build", "-mod=mod", "-trimpath", "-o", filepath.Join(dir, "apidiff"), module+"/cmd/apidiff")
		cmd.Dir = dir
		cmd.Env = append(append(os.Environ(), "GOWORK=off", "GOFLAGS="), env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("go build %s/cmd/apidiff, %s: %v\n%s", module, name, err, out)
		}
		return nil
	}
	// The first build is the one that may reach a network, and a proxy
	// that does not answer once says nothing of the release scripts: it
	// is tried three times.
	for pause := 2 * time.Second; ; pause *= 3 {
		if err = build("with this machine's module cache"); err == nil {
			break
		}
		if pause > 6*time.Second {
			return nil, err
		}
		time.Sleep(pause)
	}
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		return nil, fmt.Errorf("go env GOMODCACHE: %v", err)
	}
	scratch := filepath.Join(tmp, "cache")
	if err := build("with a module cache that holds nothing", "GOFLAGS=-modcacherw", "GOMODCACHE="+scratch, "GOSUMDB=off",
		"GOPROXY="+asProxy(filepath.Join(strings.TrimSpace(string(out)), "cache", "download"))); err != nil {
		return nil, err
	}
	has := map[string][]byte{}
	downloads := filepath.Join(scratch, "cache", "download")
	err = filepath.Walk(downloads, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		switch filepath.Ext(path) {
		case ".info", ".mod", ".zip": // what a proxy serves of a version
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			name, err := filepath.Rel(downloads, path)
			if err != nil {
				return err
			}
			has[filepath.ToSlash(name)] = content
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(has) == 0 {
		return nil, fmt.Errorf("a build of %s/cmd/apidiff downloaded nothing into %s", module, downloads)
	}
	return has, nil
}

// apiTool makes the rig's machine one that has built the API tool before:
// what the go command downloaded for that is among its module cache's
// downloads, as the module from elsewhere is. A release in the rig has no
// network to fetch the tool with. This test process has the machine's, and
// a machine that never built the tool fetches its modules with it.
func (r *releaseRig) apiTool(t *testing.T) {
	t.Helper()
	module, version := apiPin(t)
	apiToolOnce.Do(func() { apiToolHas, apiToolErr = apiToolDownloads(module, version) })
	if apiToolErr != nil {
		t.Fatalf("the API tool, %s@%s (scripts/release-verify.sh), does not build on this machine: %v", module, version, apiToolErr)
	}
	for name, content := range apiToolHas {
		path := filepath.Join(r.machine, "cache", "download", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// A release says what changed in each module's API since the release
// before: on the workflow's page, below the versions, and where there is
// no page in what it prints. The real tool reads the made-up repository
// here, over three releases. The second removes a function of the
// kernel's, changes a constant and takes a field from a type — each a
// change a program built on the first release may not build with — and
// adds a function and a package; what it changes in a package nobody else
// can import is nobody's API. The library's API is as it was, though its
// code is not, and a module is published that the first release did not
// have. The third changes no API at all, and publishes that module no
// more.
func TestReleaseSaysWhatChangedInTheAPI(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	r.apiTool(t)
	release := func(what string, env ...string) scriptRun {
		t.Helper()
		run := r.run(t, "release.sh", env)
		if run.exit != 0 || run.stderr != "" {
			t.Fatalf("%s: exit %d\n%s\n%s", what, run.exit, quoted(run.stdout), quoted(run.stderr))
		}
		r.git(t, r.checkout, "pull", "--quiet", "--ff-only", "origin", "main")
		return run
	}

	r.write(t, "core/go/core.go", "package core\n\n// MadeUp is what the made-up kernel says.\nfunc MadeUp() string { return \"made up\" }\n\n"+
		"// Gone is the first release's alone.\nfunc Gone() {}\n\n// Limit is one value, and then another.\nconst Limit = 1\n\n"+
		"// Box has two fields, and then one.\ntype Box struct{ A, B int }\n")
	r.write(t, "core/go/internal/hid/hid.go", "package hid\n\n// Hidden is nobody else's to import.\nfunc Hidden() {}\n")
	r.onMain(t, "an API to change")
	release("the first release")

	r.write(t, "core/go/core.go", "package core\n\n// MadeUp is what the made-up kernel says.\nfunc MadeUp() string { return \"made up\" }\n\n"+
		"// Newer is what only this kernel says.\nfunc Newer() string { return \"newer\" }\n\n// Limit is one value, and then another.\nconst Limit = 2\n\n"+
		"// Box has two fields, and then one.\ntype Box struct{ A int }\n")
	r.write(t, "core/go/internal/hid/hid.go", "package hid\n\n// Other is nobody else's to import either.\nfunc Other() {}\n")
	r.write(t, "core/go/sub/sub.go", "package sub\n\n// In is in a package the first release did not have.\nfunc In() {}\n")
	r.edit(t, "lang/go/lang.go", "return core.MadeUp()", "return core.MadeUp() + core.Newer()")
	r.write(t, "extra/go/go.mod", "module "+releasePath+"/extra/go\n\ngo "+r.floor+"\n")
	r.write(t, "extra/go/extra.go", "package extra\n\n// More is a module's that the first release did not have.\nfunc More() {}\n")
	r.edit(t, "Makefile", "core/go lang/go cmd/go", "core/go lang/go extra/go cmd/go")
	r.edit(t, "go.work", "\t./examples/go\n", "\t./examples/go\n\t./extra/go\n")
	changed := r.onMain(t, "the API changes")
	page := filepath.Join(r.dir, "page.md")
	run := release("the second release", "GITHUB_STEP_SUMMARY="+page)
	line := r.git(t, r.remote, "rev-parse", "refs/heads/release")
	report := apiAgainst("v0.0.1") +
		"| `core/go` | `v0.0.1` | `v0.0.2` | 3 incompatible, 2 compatible |\n" +
		"| `lang/go` | `v0.0.1` | `v0.0.2` | nothing |\n" +
		"| `extra/go` | | `v0.0.1` | a new module |\n" +
		"| `cmd/go` | `v0.0.1` | `v0.0.2` | nothing |\n" +
		"\n`core/go`, v0.0.1 to v0.0.2:\n\n" +
		"    Incompatible changes:\n" +
		"    - Box.B: removed\n" +
		"    - Gone: removed\n" +
		"    - Limit: value changed from 1 to 2\n" +
		"    Compatible changes:\n" +
		"    - Newer: added\n" +
		"    - package " + releasePath + "/core/go/sub: added\n"
	want := "### Released\n\nFrom `" + changed[:9] + "`. The release branch: `" + line[:9] + "`.\n\n" +
		"| module | version |\n|---|---|\n| `core/go` | `v0.0.2` |\n| `lang/go` | `v0.0.2` |\n| `extra/go` | `v0.0.1` |\n| `cmd/go` | `v0.0.2` |\n\n" + report
	if got, _ := os.ReadFile(page); string(got) != want {
		t.Errorf("the workflow's page is\n%s\nwant\n%s", quoted(string(got)), quoted(want))
	}
	// The page has the API, so what the release prints does not.
	if strings.Contains(run.stdout, "The API") {
		t.Errorf("with a page to write, the release prints\n%s", quoted(run.stdout))
	}

	// The release as it is on the remote reads the same, and the report
	// goes after what the file named for it holds.
	mine := filepath.Join(r.dir, "mine.md")
	if err := os.WriteFile(mine, []byte("What the file held.\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	check := r.run(t, "release-verify.sh", []string{"RELEASE_API_REPORT=" + mine})
	if check.exit != 0 || check.stderr != "" || !strings.HasSuffix(check.stdout, releaseExamplesPass) || strings.Contains(check.stdout, "API") {
		t.Errorf("the check of the release on the remote: exit %d\n%s\n%s", check.exit, quoted(check.stdout), quoted(check.stderr))
	}
	if got, _ := os.ReadFile(mine); string(got) != "What the file held.\n\n"+report {
		t.Errorf("the file named for the report holds\n%s\nwant what it held, and then\n%s", quoted(string(got)), quoted(report))
	}

	r.edit(t, "lang/go/lang.go", "// Says is", "// Says, as it was, is")
	r.edit(t, "Makefile", "core/go lang/go extra/go cmd/go", "core/go lang/go cmd/go")
	r.onMain(t, "no API changes, and a module fewer")
	run = release("the third release")
	want = releaseExamplesPass + apiAgainst("v0.0.2") +
		"| `core/go` | `v0.0.2` | `v0.0.3` | nothing |\n" +
		"| `lang/go` | `v0.0.2` | `v0.0.3` | nothing |\n" +
		"| `cmd/go` | `v0.0.2` | `v0.0.3` | nothing |\n" +
		"| `extra/go` | `v0.0.1` | | no longer published |\n" +
		"==> release: pushed to origin"
	if !strings.Contains(run.stdout, want) {
		t.Errorf("with no page to write, the release prints\n%s\nwant in it\n%s", quoted(run.stdout), quoted(want))
	}
	if got, want := r.refs(t, r.checkout), "refs/heads/main "+r.git(t, r.checkout, "rev-parse", "HEAD"); got != want {
		t.Errorf("the checkout's branches and tags are\n%s\nwant\n%s", got, want)
	}
	r.nothingLeft(t)
}

// The report is made of what the tool says. A tool of the test's own
// stands for apidiff here — the go command is made to build that one — and
// it says which module it was given to read, at which version and how: the
// version the release before gave the module, and then this release's,
// each required by a module that has nothing else, with no workspace.
//
// And the report is no check. A version that cannot be fetched or read,
// and two that cannot be compared, are in it with what was said of them,
// which is on the error stream too; the check passes as it would have.
func TestReleaseVerifyReportsTheAPI(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	report := filepath.Join(r.dir, "api.md")
	check := func(env []string, args ...string) scriptRun {
		t.Helper()
		_ = os.Remove(report)
		return r.run(t, "release-verify.sh", append([]string{"GOWORK=" + filepath.Join(r.checkout, "go.work")}, env...), args...)
	}
	reported := func() string {
		t.Helper()
		got, err := os.ReadFile(report)
		if err != nil {
			t.Fatal(err)
		}
		return string(got)
	}

	// The file is named by its full path, and it is one that can be
	// written to: said before there is anything to check.
	if err := os.Mkdir(filepath.Join(r.dir, "a directory"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, file, says string }{
		{"a file named from where the caller is", "api.md", "RELEASE_API_REPORT names a file by its full path, not 'api.md'"},
		{"a file named from the caller's parent", "../api.md", "RELEASE_API_REPORT names a file by its full path, not '../api.md'"},
		{"a directory", filepath.Join(r.dir, "a directory"), "RELEASE_API_REPORT names a file that cannot be written to: " + filepath.Join(r.dir, "a directory")},
		{"a file in a directory that is not there", filepath.Join(r.dir, "nowhere", "api.md"), "RELEASE_API_REPORT names a file that cannot be written to: " + filepath.Join(r.dir, "nowhere", "api.md")},
	} {
		run := r.run(t, "release-verify.sh", []string{"RELEASE_API_REPORT=" + tc.file})
		if want := "release-verify: " + tc.says + "\n"; run.exit != 1 || run.stderr != want || run.stdout != "" {
			t.Errorf("%s: exit %d\n%s\n%s\nwant\n%s", tc.name, run.exit, quoted(run.stdout), quoted(run.stderr), quoted(want))
		}
	}
	if _, err := os.Stat(filepath.Join(r.checkout, "api.md")); err == nil {
		t.Errorf("a file named from where the caller is was written in the repository's root")
	}

	// Two releases: the kernel goes to a version of its own in the second.
	if run := r.run(t, "release.sh", nil); run.exit != 0 {
		t.Fatalf("the first release: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	r.git(t, r.checkout, "pull", "--quiet", "--ff-only", "origin", "main")
	r.edit(t, "core/go/core.go", "\"made up\"", "\"made up again\"")
	r.onMain(t, "a second release")
	if run := r.run(t, "release.sh", []string{"RELEASE_VERSIONS=core/go=0.3.0"}); run.exit != 0 {
		t.Fatalf("the second release: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	checked := releaseChecked("0.3.0", "0.0.2", "0.0.2")

	// The go command builds the test's tool for apidiff, and says that it
	// was asked to: where, and of which module. And it fetches no kernel of
	// the first release while a file says so.
	tool, version := apiPin(t)
	fake, built, unfetched := filepath.Join(r.dir, "apidiff"), filepath.Join(r.dir, "built"), filepath.Join(r.dir, "unfetched")
	says := filepath.Join(r.dir, "says")
	// until <words> waits for the run to have said them, and no longer
	// than ten seconds: where no run's words are kept, not at all.
	until := func(words string) string {
		return `tries=0
while [ -f '` + says + `' ] && ! grep -q '` + words + `' '` + says + `' && [ "$tries" -lt 100 ]; do
  sleep 0.1; tries=$((tries + 1))
done
`
	}
	r.standIn(t, "go", "with-a-tool", `case "$1 $2" in
'build -mod=mod')
  case "$6" in `+tool+`/cmd/apidiff)
    `+until("building the API tool: still running, ")+`
    echo "$3 $4 ${5#"$TMPDIR"/boru-verify.*/} in ${PWD#"$TMPDIR"/boru-verify.*/}, which requires $(sed -n 's/^require //p' go.mod)" >> '`+built+`'
    cp '`+fake+`' "$5" && chmod +x "$5"
    exit ;;
  esac ;;
'mod download')
  if [ -f '`+unfetched+`' ] && [ "$4" = '`+releasePath+`/core/go@v0.0.1' ]; then
    printf '{\n\t"Error": "no kernel of the first release is fetched today"\n}\n'
    exit 1
  fi ;;
esac`)
	tooled := func(script string) {
		t.Helper()
		_ = os.Remove(built)
		if err := os.WriteFile(fake, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// The tool's two uses. `apidiff -m -w <file> <module>` writes what it
	// read of a module, which here is the module, the version the go.mod
	// beside it requires, and the settings it was run with. `apidiff -m
	// <old> <new>` compares two such files.
	const reads = `if [ "$2" = -w ]; then
  echo "Ignoring internal package $4/internal/hid" >&2
  echo "$4 $(sed -n 's/^require .* //p' go.mod) with GOFLAGS=$GOFLAGS GOWORK=$GOWORK" > "$3"
  exit 0
fi
read -r module old how < "$2"
read -r same new now < "$3"
if [ "$module" != "$same" ] || [ "$how" != "$now" ]; then
  echo "apidiff: $module, $how; and $same, $now" >&2
  exit 2
fi
`

	// No file named: no report, and no tool built to make one.
	tooled(reads)
	run := check(nil)
	if run.exit != 0 || run.stdout != checked || run.stderr != "" {
		t.Errorf("with no file named: exit %d\n%s\n%s\nwant\n%s", run.exit, quoted(run.stdout), quoted(run.stderr), quoted(checked))
	}
	if _, err := os.Stat(built); err == nil {
		t.Errorf("with no file named for a report, the API tool was built")
	}
	// The first release, named: nothing before it, and no tool built.
	run = check([]string{"RELEASE_API_REPORT=" + report}, "v0.0.1")
	if run.exit != 0 || run.stdout != releaseVerified || run.stderr != "" || reported() != apiFirst {
		t.Errorf("the first release: exit %d\n%s\n%s\nand the report\n%s\nwant\n%s", run.exit, quoted(run.stdout), quoted(run.stderr), quoted(reported()), quoted(apiFirst))
	}
	if _, err := os.Stat(built); err == nil {
		t.Errorf("for a first release, the API tool was built")
	}

	// The second: each module at the first release's version and at this
	// one's. The tool says nothing of two that are the same.
	tooled(reads + `case "$module" in
*/core/go)
  echo 'Incompatible changes:'
  echo "- Was: $old, read $how"
  echo 'Compatible changes:'
  echo "- Is: $new"
  echo '- Another: added' ;;
*/cmd/go)
  echo 'Compatible changes:'
  echo "- Command: $old and then $new" ;;
esac
`)
	run = check([]string{"RELEASE_API_REPORT=" + report})
	want := apiAgainst("v0.0.1") +
		"| `core/go` | `v0.0.1` | `v0.3.0` | 1 incompatible, 2 compatible |\n" +
		"| `lang/go` | `v0.0.1` | `v0.0.2` | nothing |\n" +
		"| `cmd/go` | `v0.0.1` | `v0.0.2` | 0 incompatible, 1 compatible |\n" +
		"\n`core/go`, v0.0.1 to v0.3.0:\n\n" +
		"    Incompatible changes:\n" +
		"    - Was: v0.0.1, read with GOFLAGS=-modcacherw -mod=mod -trimpath GOWORK=off\n" +
		"    Compatible changes:\n" +
		"    - Is: v0.3.0\n" +
		"    - Another: added\n" +
		"\n`cmd/go`, v0.0.1 to v0.0.2:\n\n" +
		"    Compatible changes:\n" +
		"    - Command: v0.0.1 and then v0.0.2\n"
	if run.exit != 0 || run.stdout != checked || run.stderr != "" || reported() != want {
		t.Errorf("the second release: exit %d\n%s\n%s\nand the report\n%s\nwant\n%s", run.exit, quoted(run.stdout), quoted(run.stderr), quoted(reported()), quoted(want))
	}
	// The tool is built once, into the run's own directory, by a module
	// there that requires the tool's module at the version named.
	if got, _ := os.ReadFile(built); string(got) != "-trimpath -o bin/apidiff in tool, which requires "+tool+" "+version+"\n" {
		t.Errorf("the API tool was built\n%s", quoted(string(got)))
	}

	// What cannot be read or compared: the first release's kernel is not
	// fetched; the library's new version is not read; and of the command's
	// two versions the tool says what is no list of changes.
	if err := os.WriteFile(unfetched, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tooled(`if [ "$2" = -w ] && [ "$4 $(sed -n 's/^require .* //p' go.mod)" = '` + releasePath + `/lang/go v0.0.2' ]; then
  echo 'apidiff: the library of today is not read' >&2
  exit 1
fi
` + reads + `echo 'Incompatible changes:'
echo '- Command: removed'
echo 'and a line that is no change'
`)
	run = check([]string{"RELEASE_API_REPORT=" + report})
	want = apiAgainst("v0.0.1") +
		"| `core/go` | `v0.0.1` | `v0.3.0` | not read: see below |\n" +
		"| `lang/go` | `v0.0.1` | `v0.0.2` | not read: see below |\n" +
		"| `cmd/go` | `v0.0.1` | `v0.0.2` | not read: see below |\n" +
		"\n`core/go` v0.0.1 could not be read:\n\n" +
		"    {\n    \t\"Error\": \"no kernel of the first release is fetched today\"\n    }\n" +
		"\n`lang/go` v0.0.2 could not be read:\n\n" +
		"    apidiff: the library of today is not read\n" +
		"\n`cmd/go`, v0.0.1 and v0.0.2, could not be compared:\n\n" +
		"    Incompatible changes:\n    - Command: removed\n    and a line that is no change\n"
	said := "{\n\t\"Error\": \"no kernel of the first release is fetched today\"\n}\n" +
		"release-verify: the API of core/go v0.0.1 could not be read, and is not compared. The check does not depend on it\n" +
		"apidiff: the library of today is not read\n" +
		"release-verify: the API of lang/go v0.0.2 could not be read, and is not compared. The check does not depend on it\n" +
		"Incompatible changes:\n- Command: removed\nand a line that is no change\n" +
		"release-verify: the API of cmd/go v0.0.1 and v0.0.2 could not be compared. The check does not depend on it\n"
	if run.exit != 0 || run.stdout != checked || run.stderr != said || reported() != want {
		t.Errorf("what cannot be read or compared: exit %d\n%s\n%s\nwant\n%s\nand the report\n%s\nwant\n%s",
			run.exit, quoted(run.stdout), quoted(run.stderr), quoted(said), quoted(reported()), quoted(want))
	}

	// A tool that fails: reading the kernel of the first release, and
	// comparing the command's two versions, with half a list said. And of
	// the library's two it says a change under no heading.
	if err := os.Remove(unfetched); err != nil {
		t.Fatal(err)
	}
	tooled(`if [ "$2" = -w ] && [ "$4 $(sed -n 's/^require .* //p' go.mod)" = '` + releasePath + `/core/go v0.0.1' ]; then
  echo 'apidiff: the kernel of the first release is not read' >&2
  exit 1
fi
` + reads + `case "$module" in
*/lang/go)
  echo '- Says: changed' ;;
*/cmd/go)
  echo 'Compatible changes:'
  echo 'apidiff: the two are not compared' >&2
  exit 3 ;;
esac
`)
	run = check([]string{"RELEASE_API_REPORT=" + report})
	want = apiAgainst("v0.0.1") +
		"| `core/go` | `v0.0.1` | `v0.3.0` | not read: see below |\n" +
		"| `lang/go` | `v0.0.1` | `v0.0.2` | not read: see below |\n" +
		"| `cmd/go` | `v0.0.1` | `v0.0.2` | not read: see below |\n" +
		"\n`core/go` v0.0.1 could not be read:\n\n" +
		"    apidiff: the kernel of the first release is not read\n" +
		"\n`lang/go`, v0.0.1 and v0.0.2, could not be compared:\n\n" +
		"    - Says: changed\n" +
		"\n`cmd/go`, v0.0.1 and v0.0.2, could not be compared:\n\n" +
		"    apidiff: the two are not compared\n    Compatible changes:\n"
	said = "apidiff: the kernel of the first release is not read\n" +
		"release-verify: the API of core/go v0.0.1 could not be read, and is not compared. The check does not depend on it\n" +
		"- Says: changed\n" +
		"release-verify: the API of lang/go v0.0.1 and v0.0.2 could not be compared. The check does not depend on it\n" +
		"apidiff: the two are not compared\nCompatible changes:\n" +
		"release-verify: the API of cmd/go v0.0.1 and v0.0.2 could not be compared. The check does not depend on it\n"
	if run.exit != 0 || run.stdout != checked || run.stderr != said || reported() != want {
		t.Errorf("a tool that fails: exit %d\n%s\n%s\nwant\n%s\nand the report\n%s\nwant\n%s",
			run.exit, quoted(run.stdout), quoted(run.stderr), quoted(said), quoted(reported()), quoted(want))
	}

	// The steps of the report say that they still run, as the check's do:
	// the build of the tool, and a read that takes its time. Each waits
	// here until the run has said so.
	r.says = says
	tooled(`if [ "$2" = -w ] && [ "$4 $(sed -n 's/^require .* //p' go.mod)" = '` + releasePath + `/core/go v0.0.1' ]; then
` + until("reading the API of core/go v0.0.1: still running, ") + `fi
` + reads)
	run = check([]string{"RELEASE_API_REPORT=" + report, "HEARTBEAT=1"})
	if run.exit != 0 || run.stdout != checked {
		t.Fatalf("with a heartbeat: exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
	}
	for _, step := range []string{"building the API tool", "reading the API of core/go v0.0.1"} {
		if !regexp.MustCompile(`(?m)^==> release-verify: ` + regexp.QuoteMeta(step) + `: still running, [1-9][0-9]*s elapsed$`).MatchString(run.stderr) {
			t.Errorf("the check does not say that %s still runs\n%s", quoted(step), quoted(run.stderr))
		}
	}
	for _, line := range strings.Split(strings.TrimSuffix(run.stderr, "\n"), "\n") {
		if !strings.HasPrefix(line, "==> release-verify: ") || !strings.Contains(line, ": still running, ") {
			t.Errorf("a report that went well says on the error stream: %s", quoted(line))
		}
	}
	r.nothingLeft(t)
}

// The release is built beside the remote's tags of its modules, which come
// into the checkout under names of the run's own and go again. Names that
// a run which was killed left there are not the remote's tags of today:
// one of them, were it taken for the command's, would be the release the
// check looks at.
//
// And a lower version of the command on history this release is not made
// of is no release it follows: there is nothing to compare its API with,
// and the report says which kind of nothing.
func TestReleaseBesideTheTagsOfTheRemote(t *testing.T) {
	t.Parallel()
	r := newReleaseRig(t)
	commit := r.git(t, r.checkout, "rev-parse", "HEAD")
	r.git(t, r.checkout, "checkout", "--quiet", "--orphan", "elsewhere")
	r.git(t, r.checkout, "commit", "--quiet", "-m", "a line of history of its own")
	r.git(t, r.checkout, "tag", "cmd/go/v0.0.0")
	r.git(t, r.checkout, "push", "--quiet", "origin", "cmd/go/v0.0.0")
	r.git(t, r.checkout, "tag", "-d", "cmd/go/v0.0.0")
	r.git(t, r.checkout, "checkout", "--quiet", "main")
	r.git(t, r.checkout, "branch", "--quiet", "-D", "elsewhere")
	r.git(t, r.checkout, "update-ref", "refs/release-in/tags/cmd/go/v9.9.9", commit)
	r.git(t, r.checkout, "update-ref", "refs/release-in/tags/once/go/v1.0.0", commit)

	run := r.run(t, "release.sh", nil)
	want := releaseVerified + "### The API\n\nNot compared: the command has lower versions tagged, and none is among the commits of boru v0.0.1 " +
		"that this repository holds — another line of history, or a checkout that has part of it.\n==> release: pushed to origin"
	if run.exit != 0 || run.stderr != "" || !strings.Contains(run.stdout, want) {
		t.Fatalf("exit %d\n%s\n%s\nwant in it\n%s", run.exit, quoted(run.stdout), quoted(run.stderr), quoted(want))
	}
	if got, want := r.refs(t, r.checkout), "refs/heads/main "+commit; got != want {
		t.Errorf("the checkout's branches and tags are\n%s\nwant\n%s", got, want)
	}
	r.nothingLeft(t)
}
