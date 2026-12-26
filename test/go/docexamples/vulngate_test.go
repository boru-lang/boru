// vulngate_test.go runs scripts/vuln.sh — the vulnerability gate — against
// recorded scans.
//
// The gate reads its verdict out of govulncheck's JSON stream with a jq
// program and a shell loop, and what they have to get right is what a real
// scan seldom shows: a finding no release fixes, one whose trace holds no
// frame of this repository's code, two in one module fixed in different
// versions, a scan that did not run. Here a stand-in govulncheck on PATH
// replays a stream written for the case, so each of those is a test and
// not something learned on the day a real one turns up.
package docexamples

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// standInScanner is the govulncheck the gate finds on PATH under test. It
// ignores its arguments and replays what the environment names: a stream
// for the ordinary scan, another for the js/wasm scan the gate adds for the
// playground, a pause before answering, or a failure. Asked to, it notes
// the directory it was run in — the directory itself, behind any link the
// script came to it through (pwd -P).
const standInScanner = `#!/bin/sh
[ -z "$VULN_TEST_WHERE" ] || pwd -P >> "$VULN_TEST_WHERE"
[ -z "$VULN_TEST_PAUSE" ] || sleep "$VULN_TEST_PAUSE"
if [ -n "$VULN_TEST_FAIL" ]; then
  echo "$VULN_TEST_FAIL" >&2
  exit 3
fi
if [ "$GOOS" = js ] && [ -n "$VULN_TEST_WASM_STREAM" ]; then
  cat "$VULN_TEST_WASM_STREAM"
else
  cat "$VULN_TEST_STREAM"
fi
`

// A scan's stream, one JSON message per line as govulncheck writes it. The
// trace of a finding runs from the vulnerable function (frame 0) out to the
// entry point.
const (
	osvLine = `{"osv":{"id":"%ID%","summary":"%SUMMARY%"}}`

	// Reached in a dependency, and nothing else known about it: no release
	// fixes it, and no frame of the trace is this repository's code.
	depUnfixed = `{"finding":{"osv":"GO-2099-0001","trace":[{"module":"example.org/dep","version":"v1.2.3","package":"example.org/dep","function":"Unsafe"}]}}`
	// Reached in the same dependency through a method, from the kernel.
	depFixed = `{"finding":{"osv":"GO-2099-0002","fixed_version":"v1.3.0","trace":[{"module":"example.org/dep","version":"v1.2.3","package":"example.org/dep","receiver":"Reader","function":"Read"},{"module":"github.com/boru-lang/boru/core/go","package":"github.com/boru-lang/boru/core/go","function":"Run","position":{"filename":"core/go/x.go","line":12}}]}}`
	// A third, fixed LATER: v1.10.0 sorts below v1.3.0 as text.
	depFixedLater = `{"finding":{"osv":"GO-2099-0005","fixed_version":"v1.10.0","trace":[{"module":"example.org/dep","version":"v1.2.3","package":"example.org/dep","function":"Parse"}]}}`
	// Required, and its package imported, with no vulnerable function
	// reached: govulncheck places it in a package and stops there.
	depNotReached = `{"finding":{"osv":"GO-2099-0006","fixed_version":"v9.9.9","trace":[{"module":"example.org/quiet","version":"v0.1.0","package":"example.org/quiet"}]}}`
	stdUnfixed    = `{"finding":{"osv":"GO-2099-0003","trace":[{"module":"stdlib","version":"v1.27.0","package":"net/http","function":"Serve"}]}}`
	stdFixed      = `{"finding":{"osv":"GO-2099-0004","fixed_version":"v1.27.9","trace":[{"module":"stdlib","version":"v1.27.0","package":"crypto/tls","receiver":"Conn","function":"Handshake"}]}}`
)

func osv(id, summary string) string {
	return strings.NewReplacer("%ID%", id, "%SUMMARY%", summary).Replace(osvLine)
}

var scanSummaries = strings.Join([]string{
	`{"config":{"protocol_version":"v1.0.0","scanner_name":"govulncheck"}}`,
	osv("GO-2099-0001", "Unfixed in the dependency"),
	osv("GO-2099-0002", "Fixed in the dependency"),
	osv("GO-2099-0003", "Unfixed in the standard library"),
	osv("GO-2099-0004", "Fixed in the standard library"),
	osv("GO-2099-0005", "Fixed later in the dependency"),
	osv("GO-2099-0006", "Never reached"),
}, "\n")

func scanStream(findings ...string) string {
	return scanSummaries + "\n" + strings.Join(findings, "\n") + "\n"
}

// gateRun is one run of the gate: its report, its progress, its exit status.
type gateRun struct {
	stdout, stderr string
	exit           int
}

// runVulnGate runs scripts/vuln.sh over the named modules — or, for "", over
// the ones the scanned tree's Makefile lists — with the stand-in scanner
// first on PATH and env (KEY=value) added to the environment.
// scannerOnPath puts the stand-in scanner first on PATH: the PATH= entry
// for a command's environment.
func scannerOnPath(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "govulncheck"), []byte(standInScanner), 0o755); err != nil {
		t.Fatal(err)
	}
	return "PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")
}

// anotherTree is a tree that is not this repository: a Makefile naming two
// modules, and their directories. It returns the tree and, in the order the
// Makefile names them, the directories themselves: with their links
// resolved, as the stand-in scanner notes where it ran. A temporary
// directory is behind a link on macOS (/var is /private/var), and a
// script that is handed the tree by its linked name works under that name.
func anotherTree(t *testing.T) (tree string, moduleDirs []string) {
	t.Helper()
	tree = t.TempDir()
	if err := os.WriteFile(filepath.Join(tree, "Makefile"), []byte("MODULES := one two/go\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(tree)
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"one", filepath.Join("two", "go")} {
		if err := os.MkdirAll(filepath.Join(tree, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		moduleDirs = append(moduleDirs, filepath.Join(resolved, dir))
	}
	return tree, moduleDirs
}

// scannedDirs is where the stand-in scanner ran, sorted: the directories
// it noted in the file VULN_TEST_WHERE named.
func scannedDirs(t *testing.T, where string) []string {
	t.Helper()
	noted, err := os.ReadFile(where)
	if err != nil {
		t.Fatalf("the scanner noted no directory: %v", err)
	}
	dirs := strings.Fields(string(noted))
	sort.Strings(dirs)
	return dirs
}

func runVulnGate(t *testing.T, modules string, env ...string) gateRun {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("scripts/vuln.sh is a bash script and its stand-in scanner a #! one: not a Windows run")
	}
	for _, tool := range []string{"bash", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			// CI's image carries both, and the gate itself needs them
			// there: missing is a failure, not a quiet skip.
			if os.Getenv("GITHUB_ACTIONS") != "" {
				t.Fatalf("%s is not on PATH: the vulnerability gate cannot run", tool)
			}
			t.Skipf("%s is not on PATH", tool)
		}
	}
	root, err := filepath.Abs(docRoot())
	if err != nil {
		t.Fatal(err)
	}
	args := []string{filepath.Join(root, "scripts", "vuln.sh")}
	if modules != "" {
		args = append(args, "-m", modules)
	}
	cmd := exec.Command("bash", args...)
	// Outside GitHub's eyes unless the case asks: under GITHUB_ACTIONS the
	// gate writes annotations, and CI runs this test with it set.
	cmd.Env = append(os.Environ(), "GITHUB_ACTIONS=", "VULNDB=", "VULN_ROOT=", scannerOnPath(t))
	cmd.Env = append(cmd.Env, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	run := gateRun{}
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("running scripts/vuln.sh: %v", err)
		}
		run.exit = exitErr.ExitCode()
	}
	run.stdout, run.stderr = stdout.String(), stderr.String()
	return run
}

// streamFile writes a scan's stream where the stand-in scanner will read it.
func streamFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "scan.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// quoted indents a run's output for a failure message, so that a line of it
// can never start with the `::` GitHub reads as a workflow command.
func quoted(s string) string {
	return "    | " + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n    | ")
}

// wantLines checks that each of want is, whole, a line of got.
func wantLines(t *testing.T, what, got string, want ...string) {
	t.Helper()
	have := map[string]bool{}
	for _, line := range strings.Split(got, "\n") {
		have[line] = true
	}
	for _, w := range want {
		if !have[w] {
			t.Errorf("%s has no line\n    %q\nin\n%s", what, w, quoted(got))
		}
	}
}

// TestVulnGateReadsEveryField: a finding with no fixed version and no frame
// of our own keeps its other fields in place. Read with tabs as the
// separator, bash folds the two empty fields away and prints the vulnerable
// function as the version the finding is fixed in.
func TestVulnGateReadsEveryField(t *testing.T) {
	stream := streamFile(t, scanStream(depUnfixed, depFixed, depFixedLater, depNotReached, stdUnfixed, stdFixed))
	run := runVulnGate(t, "core/go", "VULN_TEST_STREAM="+stream)
	if run.exit != 1 {
		t.Errorf("exit status %d, want 1: a dependency finding is reached\n%s", run.exit, quoted(run.stdout))
	}
	wantLines(t, "the report", run.stdout,
		"==> vuln core/go: 3 reached in a dependency, 2 in the standard library",
		// No fix, no frame of ours: neither clause is printed.
		"    FAIL GO-2099-0001  example.org/dep v1.2.3 — Unfixed in the dependency",
		"         example.org/dep.Unsafe",
		"    FAIL GO-2099-0002  example.org/dep v1.2.3, fixed in v1.3.0 — Fixed in the dependency",
		"         example.org/dep.Reader.Read, reached from github.com/boru-lang/boru/core/go.Run (core/go/x.go:12)",
		"    FAIL GO-2099-0005  example.org/dep v1.2.3, fixed in v1.10.0 — Fixed later in the dependency",
		"==> vuln: 2 reached in the standard library of go1.27.0 — not a failure: the fix is the Go release a binary is built with (go1.27.9 clears every one that has a fix)",
		"    note GO-2099-0003  no fix released — Unfixed in the standard library",
		"    note GO-2099-0004  fixed in go1.27.9 — Fixed in the standard library",
		"==> vuln: FAILED — reached in a dependency: GO-2099-0001 GO-2099-0002 GO-2099-0005. Raise the requirement in each go.mod that carries it:",
		// The highest fixed version, by version order, once per module …
		"    go get example.org/dep@v1.10.0",
		// … and no `go get` for what no release fixes.
		"    example.org/dep: no release fixes GO-2099-0001 — stop reaching it, or replace the dependency",
	)
	for _, unwanted := range []string{"GO-2099-0006", "example.org/quiet", "@latest", "go get example.org/dep@v1.3.0"} {
		if strings.Contains(run.stdout, unwanted) {
			t.Errorf("the report mentions %q:\n%s", unwanted, quoted(run.stdout))
		}
	}
	if strings.Contains(run.stdout, "::") {
		t.Errorf("the report carries a GitHub annotation outside GitHub Actions:\n%s", quoted(run.stdout))
	}
}

// TestVulnGateAnnotatesInCI: under GitHub Actions a dependency finding is an
// error annotation and the standard library's list one warning.
func TestVulnGateAnnotatesInCI(t *testing.T) {
	stream := streamFile(t, scanStream(depUnfixed, depFixed, stdFixed))
	run := runVulnGate(t, "core/go", "VULN_TEST_STREAM="+stream, "GITHUB_ACTIONS=true")
	if run.exit != 1 {
		t.Errorf("exit status %d, want 1", run.exit)
	}
	wantLines(t, "the report", run.stdout,
		"::error title=vuln::core/go reaches GO-2099-0001 in example.org/dep v1.2.3: Unfixed in the dependency",
		"::error title=vuln::core/go reaches GO-2099-0002 in example.org/dep v1.2.3 (fixed in v1.3.0): Fixed in the dependency",
		"::warning title=vuln::1 vulnerabilities reached in the standard library of go1.27.0; go1.27.9 clears every one that has a fix",
	)
}

// TestVulnGatePassesOnTheStandardLibraryAlone: what the toolchain carries is
// listed and does not fail the gate — its fix is the Go release a binary is
// built with, and no file in this repository.
func TestVulnGatePassesOnTheStandardLibraryAlone(t *testing.T) {
	stream := streamFile(t, scanStream(stdUnfixed, depNotReached))
	run := runVulnGate(t, "core/go check/go", "VULN_TEST_STREAM="+stream)
	if run.exit != 0 {
		t.Errorf("exit status %d, want 0\n%s", run.exit, quoted(run.stdout))
	}
	wantLines(t, "the report", run.stdout,
		"==> vuln core/go: 0 reached in a dependency, 1 in the standard library",
		"==> vuln check/go: 0 reached in a dependency, 1 in the standard library",
		// One list for the run, not one per module — and no fix to point at.
		"==> vuln: 1 reached in the standard library of go1.27.0 — not a failure: the fix is the Go release a binary is built with",
		"    note GO-2099-0003  no fix released — Unfixed in the standard library",
		"==> vuln: no module reaches a known vulnerability in a dependency",
	)
	if n := strings.Count(run.stdout, "note GO-2099-0003"); n != 1 {
		t.Errorf("the standard library's finding is listed %d times, want once:\n%s", n, quoted(run.stdout))
	}
}

// TestVulnGateScansThePlaygroundForWasm: the playground's entry point builds
// only for js/wasm, so the gate scans wpg a second time for that target; a
// finding only that scan reports still fails the gate.
func TestVulnGateScansThePlaygroundForWasm(t *testing.T) {
	clean := streamFile(t, scanStream())
	wasm := streamFile(t, scanStream(depFixed))
	run := runVulnGate(t, "wpg", "VULN_TEST_STREAM="+clean, "VULN_TEST_WASM_STREAM="+wasm)
	if run.exit != 1 {
		t.Errorf("exit status %d, want 1: the js/wasm scan reaches a dependency finding\n%s", run.exit, quoted(run.stdout))
	}
	wantLines(t, "the report", run.stdout,
		"==> vuln wpg: 1 reached in a dependency, 0 in the standard library",
		"    go get example.org/dep@v1.3.0",
	)
}

// TestVulnGateFailsWhenAScanDoesNotRun: an unscanned module is not a clean
// one — a scan that exits non-zero, or whose output is not the stream, fails
// the gate and shows why.
func TestVulnGateFailsWhenAScanDoesNotRun(t *testing.T) {
	stream := streamFile(t, scanStream())
	run := runVulnGate(t, "core/go check/go", "VULN_TEST_STREAM="+stream,
		"VULN_TEST_FAIL=packages do not load")
	if run.exit != 1 {
		t.Errorf("exit status %d, want 1\n%s", run.exit, quoted(run.stdout))
	}
	wantLines(t, "the report", run.stdout,
		"==> vuln core/go: THE SCAN DID NOT RUN (govulncheck exit 3)",
		"    packages do not load",
		"==> vuln: FAILED — a scan did not run",
	)

	garbled := streamFile(t, "this is not a JSON stream {\n")
	run = runVulnGate(t, "core/go", "VULN_TEST_STREAM="+garbled)
	if run.exit != 1 {
		t.Errorf("exit status %d on unreadable output, want 1\n%s", run.exit, quoted(run.stdout))
	}
	wantLines(t, "the report", run.stdout,
		"==> vuln core/go: THE SCAN'S OUTPUT DID NOT PARSE",
		"==> vuln: FAILED — a scan did not run",
	)
}

// TestVulnGateReportsProgress: the scans run side by side and report only
// when all are in, so the gate says where it is meanwhile — a line as each
// module's scan ends, and a heartbeat while none does (AGENTS.md, "Transient
// tasks report progress"). Progress is on stderr; the report stays clean.
func TestVulnGateReportsProgress(t *testing.T) {
	stream := streamFile(t, scanStream())
	run := runVulnGate(t, "core/go check/go", "VULN_TEST_STREAM="+stream,
		"VULN_TEST_PAUSE=1", "VULN_HEARTBEAT=0.2")
	if run.exit != 0 {
		t.Errorf("exit status %d, want 0\n%s", run.exit, quoted(run.stdout))
	}
	for _, want := range []string{
		"==> vuln: scanning [",
		"==> vuln: core/go done [",
		"==> vuln: check/go done [",
		"[2/2 modules scanned, 100%, ",
	} {
		if !strings.Contains(run.stderr, want) {
			t.Errorf("progress has no %q:\n%s", want, quoted(run.stderr))
		}
	}
	if strings.Contains(run.stdout, "modules scanned") {
		t.Errorf("progress is on stdout, where the report is:\n%s", quoted(run.stdout))
	}
}

// TestVulnGateUsage: an argument the gate does not know is refused, not
// read as a module list.
// TestVulnGateScansAnotherTree: VULN_ROOT names the tree — the release
// watch's checkout of the last release — and the gate scans THAT tree's
// modules, the ones its own Makefile lists, each in its own directory
// there. Scanning this repository under another's name would report the
// last release clean on the strength of main.
func TestVulnGateScansAnotherTree(t *testing.T) {
	tree, moduleDirs := anotherTree(t)
	where := filepath.Join(t.TempDir(), "where")
	stream := streamFile(t, scanStream(depFixed))
	run := runVulnGate(t, "", "VULN_ROOT="+tree, "VULN_TEST_STREAM="+stream, "VULN_TEST_WHERE="+where)
	if run.exit != 1 {
		t.Errorf("exit status %d, want 1: each module of the tree reaches the finding\n%s", run.exit, quoted(run.stdout))
	}
	// Those two modules and no other: none of this repository's.
	var scanned []string
	for _, line := range strings.Split(run.stdout, "\n") {
		if strings.HasPrefix(line, "==> vuln ") && strings.HasSuffix(line, "in the standard library") {
			scanned = append(scanned, line)
		}
	}
	if want := []string{
		"==> vuln one: 1 reached in a dependency, 0 in the standard library",
		"==> vuln two/go: 1 reached in a dependency, 0 in the standard library",
	}; strings.Join(scanned, "\n") != strings.Join(want, "\n") {
		t.Errorf("the modules reported are\n%s\nwant\n%s", quoted(strings.Join(scanned, "\n")), quoted(strings.Join(want, "\n")))
	}
	if got := scannedDirs(t, where); strings.Join(got, "\n") != strings.Join(moduleDirs, "\n") {
		t.Errorf("the scans ran in\n%s\nwant\n%s", quoted(strings.Join(got, "\n")), quoted(strings.Join(moduleDirs, "\n")))
	}
}

func TestVulnGateUsage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("scripts/vuln.sh is a bash script")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not on PATH")
	}
	root, err := filepath.Abs(docRoot())
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("bash", filepath.Join(root, "scripts", "vuln.sh"), "--all").CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 || !strings.Contains(string(out), "usage: scripts/vuln.sh") {
		t.Errorf("`scripts/vuln.sh --all`: err %v, output %q; want exit 2 and the usage line", err, out)
	}
}
