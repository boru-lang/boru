// testcache_test.go holds every lane that runs the Go tests to running
// them: none may be answered from the go command's test cache.
//
// The go command keeps the result of a test that passed, and answers
// "(cached)" the next time if the test's binary, the environment it read
// and the files it opened are as they were. It looks at a file only if the
// file is inside the test's own module, and never at what a child process
// read. This repository keeps a module's spec corpus beside the module
// (core/spec beside core/go, lang/spec beside test/go), and its tests of
// documents, scripts and workflows read those from the root. So a spec
// row, a script or a document could change and the tests that read it
// answer "ok (cached)" — the result from before the change. It did: with
// a row of lang/spec/arithmetic.tsv made wrong, the corpus test passed
// from the cache, and failed when run. CI restores each job's build cache
// from the job's last run, results and all, so a job could pass that way
// too.
//
// A lane therefore passes -count=1, which is how the go command is told to
// run a test whatever it has kept. This file reads every Makefile, script,
// workflow and action the repository has, and fails the one that runs go
// test without it. `go test -v -run TestLanesNeverAnswerFromTheTestCache`
// lists every command it read.
package docexamples

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// goTestCall is where a command that runs go test begins: the two words —
// not the end of a longer name, as in `mygo test` or `my-go test` — then a
// flag, a package pattern, a variable or a quoted argument, on the same
// line or on the one it is continued on. Prose about go test ("a go test
// flag", "go test failed") has another word there.
var goTestCall = regexp.MustCompile(`(^|[^\w-])(go test)(?:\s|\\\n)+[-.$"']`)

// printsOnly is a line that begins by writing its words out: it is taken
// to run none of them.
var printsOnly = regexp.MustCompile(`^@?\s*(echo|printf|progress)(\s|$)`)

// countFlag is go test's -count with a number. Any number will do: the go
// command keeps no result of a run that passes the flag, and looks for
// none. -count=1 is how the lanes write it — the tests, run once.
var countFlag = regexp.MustCompile(`\s-count=[0-9]`)

// benchFlag is go test's -bench: benchmarks are run. -benchtime and
// -benchmem are other flags, and a run with them alone is kept.
var benchFlag = regexp.MustCompile(`\s-bench[=\s]`)

// compilesOnly is go test -c — the test binary built, no test run — with
// the flag first, as the one lane that builds a binary writes it.
var compilesOnly = regexp.MustCompile(`^go test\s+-c(\s|$)`)

// laneCall is one go test command in a file.
type laneCall struct {
	line int    // the line the command begins on, from 1
	text string // from its `go test` to the next one, or to the end of its line and of the lines that continue it
}

// goTestCalls is every go test command text runs, comments and lines that
// only print left out. A line may run several: each is a command of its
// own, so that one of them with the flag does not speak for the others.
func goTestCalls(text string) []laneCall {
	var calls []laneCall
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		start := i
		for strings.HasSuffix(lines[i], `\`) && i+1 < len(lines) {
			i++
		}
		command := strings.Join(lines[start:i+1], "\n")
		if code := strings.TrimSpace(command); strings.HasPrefix(code, "#") || printsOnly.MatchString(code) {
			continue
		}
		found := goTestCall.FindAllStringSubmatchIndex(command, -1)
		for n, at := range found {
			begin, end := at[4], len(command)
			if n+1 < len(found) {
				end = found[n+1][4]
			}
			calls = append(calls, laneCall{
				line: start + 1 + strings.Count(command[:begin], "\n"),
				text: command[begin:end],
			})
		}
	}
	return calls
}

// runsForReal says why the go command cannot answer a go test command
// from its test cache, or "" if it can: the command passes -count, it runs
// benchmarks (a result with -bench is never kept, and -count there is how
// often each benchmark runs), or it only builds the test binary.
func runsForReal(command string) string {
	switch {
	case countFlag.MatchString(command):
		return "passes -count"
	case benchFlag.MatchString(command):
		return "runs benchmarks"
	case compilesOnly.MatchString(command):
		return "only builds the test binary"
	}
	return ""
}

// readLanes reads the go test commands of files (path → text), and
// returns each one that is run for real as "path:line why", and what is
// wrong: a command that may be answered from the cache, and a path of
// lanes — one known to run go test — in which no command was read. A
// reader that found nothing would pass everything.
func readLanes(files map[string]string, lanes []string) (read, faults []string) {
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	commands := map[string]int{}
	for _, path := range paths {
		for _, call := range goTestCalls(files[path]) {
			commands[path]++
			at := fmt.Sprintf("%s:%d", path, call.line)
			if how := runsForReal(call.text); how != "" {
				read = append(read, at+" "+how)
				continue
			}
			faults = append(faults, at+" runs go test without -count=1, so the go command may answer it from its test cache — "+
				"by a result from before a spec file, a script or a document changed")
		}
	}
	for _, path := range lanes {
		if commands[path] == 0 {
			faults = append(faults, path+": no go test command read; it has some, and this test is to read them")
		}
	}
	return read, faults
}

// needGit skips a test that asks git for a repository's files where git
// is not on PATH — and fails it in CI, which has git: a quiet skip there
// would be the guard gone.
func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		if os.Getenv("GITHUB_ACTIONS") != "" {
			t.Fatalf("git is not on PATH: %v", err)
		}
		t.Skipf("git is not on PATH: %v", err)
	}
}

// laneFiles is the text of every Makefile, script, workflow and action
// the repository at root has, tracked or new, by path from root.
func laneFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	cmd := exec.Command("git", "ls-files", "--cached", "--others", "--exclude-standard", "--",
		"Makefile", "*/Makefile", "*.mk", "*.sh",
		".github/workflows/*.yml", ".github/workflows/*.yaml",
		".github/actions/*/action.yml", ".github/actions/*/action.yaml")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git ls-files in %s: %v", root, err)
	}
	files := map[string]string{}
	for _, path := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if os.IsNotExist(err) {
			continue // tracked, and removed in the working tree
		}
		if err != nil {
			t.Fatal(err)
		}
		files[path] = string(data)
	}
	return files
}

// Every lane runs the tests for real.
func TestLanesNeverAnswerFromTheTestCache(t *testing.T) {
	needGit(t)
	read, faults := readLanes(laneFiles(t, docRoot()), []string{
		"Makefile", "test/go/Makefile", "scripts/ci-steps.sh", "scripts/commit-gate.sh",
		"scripts/fuzz-daily.sh", "scripts/test-modcache.sh", ".github/workflows/platforms.yml",
	})
	for _, line := range read {
		t.Log(line)
	}
	for _, fault := range faults {
		t.Error(fault)
	}
}

// The reader tells a command from what only looks like one, a command
// that is run for real from one that may be answered from the cache, and
// reads every command of a line that has several.
func TestGoTestCallsAreRead(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		how        []string // per command read: why it is run for real, "" if it may be answered from the cache
	}{
		{"a bare run", "\tgo test ./...", []string{""}},
		{"a run with the flag", "\tgo test -count=1 ./...", []string{"passes -count"}},
		{"the flag after the packages", "        run: go test ./praxis/go/capabilities -count=1 -timeout=3m -v", []string{"passes -count"}},
		{"the flag last", "go test ./... -count=1", []string{"passes -count"}},
		{"the flag before a bracket", "( cd x && go test . -count=1)", []string{"passes -count"}},
		{"the tests run ten times", "go test -count=10 ./...", []string{"passes -count"}},
		{"in a recipe's subshell", "\t  ( cd $$m && go test -timeout 35m ./... ); \\\n\tdone", []string{""}},
		{"one package", "( cd core/go && run go test . -run 'TestOne' -race )", []string{""}},
		{"packages from a command", "go test $(go list ./... | grep -v /langspec)", []string{""}},
		{"packages from a variable", `go test "$pattern"`, []string{""}},
		{"a quoted pattern", `go test './...'`, []string{""}},
		{"flags from the caller", `( cd "$tmp/consumer" && go test -count=1 ${1+"$@"} "$pattern" ) || rc=$?`, []string{"passes -count"}},
		{"continued, the flag on the next line", "go test ./langspec/ -run '^TestSurvival$' \\\n    -count=1 -v", []string{"passes -count"}},
		{"continued, no flag", "go test ./langspec/ \\\n    -v", []string{""}},
		{"continued at once, the flag on the next line", "go test \\\n  -count=1 ./...", []string{"passes -count"}},
		{"continued at once, no flag", "go test \\\n  ./...", []string{""}},
		{"a count with no number", "go test -count= ./...", []string{""}},
		{"a count that is no number", "go test -count=x1 ./...", []string{""}},
		{"another flag that ends like -count", "go test -my-count=1 ./...", []string{""}},
		{"benchmarks", "cd core/go && go test -run '^$' -bench 'BenchmarkKernel' -benchmem .", []string{"runs benchmarks"}},
		{"benchmarks, the pattern after an equals sign", "go test -run=^$ -bench=. ./...", []string{"runs benchmarks"}},
		{"a benchmark's time and no benchmark", "go test -benchtime 1x -benchmem ./...", []string{""}},
		{"another flag that ends like -bench", "go test -my-bench=. ./...", []string{""}},
		{"the binary built", `( cd "$root/lang/go" && go test -c -o "$work/lang.test" . )`, []string{"only builds the test binary"}},
		{"a flag that starts like the build's", "go test -cover ./...", []string{""}},
		{"the build's flag, and not first", "go test ./... -c", []string{""}},

		{"two commands on two lines", "go test -count=1 ./a\ngo test ./b", []string{"passes -count", ""}},
		{"two commands on one line, the first with the flag", "go test -count=1 ./a && go test ./b", []string{"passes -count", ""}},
		{"two commands on one line, the second with the flag", "go test ./a && go test -count=1 ./b", []string{"", "passes -count"}},
		{"a case with three arms, the middle one without", "case $x in \\\n  a) go test -count=1 . ;; \\\n  b) go test ./... ;; \\\n  *) go test -count=1 ./... ;; \\\nesac",
			[]string{"passes -count", "", "passes -count"}},

		{"a comment", "# go test ./... is what the lane runs", nil},
		{"a recipe's comment", "\t# go test ./...", nil},
		{"a line that prints", `echo "==> [ci] go test $m"`, nil},
		{"a line that prints a command to copy", `    echo "cd test/go && X=1 go test ./langspec/ -run '^TestSurvival\$' -v"`, nil},
		{"a recipe that prints", "\t@echo \"go test ./...\"", nil},
		{"a recipe that prints, a space after the @", "\t@ echo \"go test ./...\"", nil},
		{"printf", `printf 'go test ./... %s\n' "$m"`, nil},
		{"a progress line", `progress "$m: go test $pattern"`, nil},
		{"a command whose name starts like echo", `echoes; go test ./...`, []string{""}},
		{"prose in a message", `fail "go test failed without a finding"`, nil},
		{"prose in a usage line", `usage: scripts/test-modcache.sh [-- <go test flag>…]`, nil},
		{"another command", "mygo test ./...", nil},
		{"another command, with a dash", "my-go test ./...", nil},
		{"a path that ends so", "./bin/go test ./...", []string{""}},
		{"after a file's name", "x.go test ./...", []string{""}},
		{"another word", "go testing ./...", nil},
	} {
		var how []string
		for _, call := range goTestCalls(tc.text) {
			how = append(how, runsForReal(call.text))
		}
		if !reflect.DeepEqual(how, tc.how) {
			t.Errorf("%s: commands read as %q, want %q\n    %s", tc.name, how, tc.how, tc.text)
		}
	}

	// A command is read with the line it begins on, and with its own text.
	calls := goTestCalls("one\n# two\ngo test \\\n  ./...\nfive\ncase x in \\\n  a) go test -count=1 . ;; \\\n  b) go test ./b ;; \\\nesac")
	want := []laneCall{
		{3, "go test \\\n  ./..."},
		{7, "go test -count=1 . ;; \\\n  b) "},
		{8, "go test ./b ;; \\\nesac"},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("commands read as %+v\nwant %+v", calls, want)
	}
}

// What the lanes of some files come to: each command that is run for real
// reported once, and a fault for each one that is not and for each lane
// file in which nothing was read.
func TestLanesAreJudged(t *testing.T) {
	const why = " runs go test without -count=1, so the go command may answer it from its test cache — " +
		"by a result from before a spec file, a script or a document changed"
	files := map[string]string{
		"b/Makefile":                "test:\n\tgo test ./...\nbench:\n\tgo test -run '^$' -bench . ./...\n",
		"Makefile":                  "# go test ./...\ntest:\n\tgo test -count=1 ./... && go test ./x\n",
		"scripts/none.sh":           "echo \"go test ./...\"\n",
		".github/workflows/one.yml": "      - run: go test ./... -count=1\n",
	}
	read, faults := readLanes(files, []string{"Makefile", "scripts/none.sh", "scripts/absent.sh", "b/Makefile"})
	wantRead := []string{
		".github/workflows/one.yml:1 passes -count",
		"Makefile:3 passes -count",
		"b/Makefile:4 runs benchmarks",
	}
	wantFaults := []string{
		"Makefile:3" + why,
		"b/Makefile:2" + why,
		"scripts/none.sh: no go test command read; it has some, and this test is to read them",
		"scripts/absent.sh: no go test command read; it has some, and this test is to read them",
	}
	if !reflect.DeepEqual(read, wantRead) {
		t.Errorf("run for real:\n%q\nwant\n%q", read, wantRead)
	}
	if !reflect.DeepEqual(faults, wantFaults) {
		t.Errorf("faults:\n%q\nwant\n%q", faults, wantFaults)
	}

	// Lanes that all pass the flag have no fault.
	read, faults = readLanes(map[string]string{"Makefile": "test:\n\tgo test -count=1 ./...\n"}, []string{"Makefile"})
	if !reflect.DeepEqual(read, []string{"Makefile:2 passes -count"}) || faults != nil {
		t.Errorf("a lane with the flag: run for real %q, faults %q", read, faults)
	}
}

// The files read are the repository's Makefiles, scripts, workflows and
// actions: the tracked ones and the ones not yet added, at any depth —
// and no other file, none that is ignored, none that is gone.
func TestLaneFilesAreTheRepositorysOwn(t *testing.T) {
	needGit(t)
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"Makefile":                          "top\n",
		"core/go/Makefile":                  "module\n",
		"rules/common.mk":                   "included\n",
		"scripts/run.sh":                    "script\n",
		"bench/deep/er/run.sh":              "deep script\n",
		".github/workflows/ci.yml":          "workflow\n",
		".github/workflows/daily.yaml":      "workflow, the long suffix\n",
		".github/actions/setup/action.yml":  "action\n",
		".github/actions/other/action.yaml": "action, the long suffix\n",
		"scripts/gone.sh":                   "tracked, then removed\n",
		"build/out.sh":                      "ignored\n",
		".gitignore":                        "build/\n",
		"README.md":                         "go test ./...\n",
		"core/go/core_test.go":              "package core\n",
		".github/dependabot.yml":            "not a workflow\n",
		".github/actions/setup/other.yml":   "not an action's file\n",
		"Makefile.md":                       "a document about the Makefile\n",
	})
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=test", "-c", "user.email=test@example.test",
			"-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "--quiet")
	git("add", "--all")
	git("commit", "--quiet", "-m", "files")
	if err := os.Remove(filepath.Join(root, "scripts", "gone.sh")); err != nil {
		t.Fatal(err)
	}
	writeTree(t, root, map[string]string{"scripts/new.sh": "not yet added\n"})

	want := map[string]string{
		"Makefile":                          "top\n",
		"core/go/Makefile":                  "module\n",
		"rules/common.mk":                   "included\n",
		"scripts/run.sh":                    "script\n",
		"bench/deep/er/run.sh":              "deep script\n",
		".github/workflows/ci.yml":          "workflow\n",
		".github/workflows/daily.yaml":      "workflow, the long suffix\n",
		".github/actions/setup/action.yml":  "action\n",
		".github/actions/other/action.yaml": "action, the long suffix\n",
		"scripts/new.sh":                    "not yet added\n",
	}
	if files := laneFiles(t, root); !reflect.DeepEqual(files, want) {
		t.Errorf("the files read are\n%q\nwant\n%q", files, want)
	}
}
