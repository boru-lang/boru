// scheduledissues_test.go runs the health half of
// scripts/scheduled-issues.sh — the one issue a scheduled workflow keeps
// open while it fails — against a stand-in for gh.
//
// The script's own self-test runs against the live repository, on demand.
// This is the part that can run on every pull request: which of open,
// comment, close or nothing a run's results call for, and what a new issue
// tells its reader to do — the daily build's advice by default, a
// workflow's own where its failure is not main's to fix (the release
// watch's).
package docexamples

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// standInGH answers what the script asks of gh from a file the test names
// (the open issues, a JSON object a line, as gh's --jq prints them), and
// notes every call; the body of an issue it is asked to open is kept.
const standInGH = `#!/bin/sh
printf '%s\n' "$*" >> "$GH_TEST_CALLS"
case "$1 $2" in
  "api --paginate") cat "$GH_TEST_OPEN" ;;
  "label create") ;;
  "issue create")
    while [ $# -gt 1 ]; do
      if [ "$1" = --body-file ]; then cat "$2" > "$GH_TEST_BODY"; fi
      shift
    done
    echo "https://github.com/example/repo/issues/41" ;;
  "issue comment"|"issue close") ;;
  *) echo "gh stand-in: not expected: $*" >&2; exit 1 ;;
esac
`

// healthRun is one `health` call: what the script printed, everything it
// asked gh for, the writes among that (its reads and the label left out),
// and the body of the issue it opened, if it opened one.
type healthRun struct {
	scriptRun
	asked  []string
	writes []string
	body   string
}

func runHealth(t *testing.T, title, needs, open string, env ...string) healthRun {
	t.Helper()
	dir := t.TempDir()
	calls, body, openFile := filepath.Join(dir, "calls"), filepath.Join(dir, "body"), filepath.Join(dir, "open")
	for path, content := range map[string]string{filepath.Join(dir, "gh"): standInGH, openFile: open} {
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	base := []string{
		"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"GH_REPO=example/repo", "GH_TEST_CALLS=" + calls, "GH_TEST_BODY=" + body, "GH_TEST_OPEN=" + openFile,
		"DRY_RUN=0", "HEALTH_LABEL=", "HEALTH_ADVICE=", "RUN_URL=https://example.test/run/7", "WORKFLOW=Release watch",
	}
	run := healthRun{scriptRun: runRepoScript(t, "scheduled-issues.sh", append(base, env...), "health", title, needs)}
	noted, _ := os.ReadFile(calls)
	for _, call := range strings.Split(strings.TrimSpace(string(noted)), "\n") {
		if call == "" {
			continue
		}
		run.asked = append(run.asked, call)
		if strings.HasPrefix(call, "issue ") {
			run.writes = append(run.writes, call)
		}
	}
	opened, _ := os.ReadFile(body)
	run.body = string(opened)
	return run
}

const (
	watchTitle  = "Release watch is failing"
	vulnFailed  = `{"vuln":{"result":"failure","outputs":{}}}`
	vulnPassed  = `{"vuln":{"result":"success","outputs":{}}}`
	watchIsOpen = `{"number":7,"title":"Release watch is failing","body":"…"}` + "\n"
	dailyIsOpen = `{"number":5,"title":"Daily build is failing","body":"…"}` + "\n"
	defaultHelp = "Look at the run's jobs and fix main like any red build."
	oneIssue    = " This is the workflow's one health issue: a later failure adds a comment here, and the next green run closes it."
)

func TestHealthIssueLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name, needs, open string
		report            string   // the script's last line
		writes            []string // the start of each write asked of gh
	}{
		{"failing, none open: opens", vulnFailed, "", "==> health: failing, opened #41",
			[]string{"issue create --label ci-health --title Release watch is failing --body-file "}},
		// Another workflow's issue is not this one's: a failure here opens
		// its own, and a pass here closes nothing.
		{"failing, another workflow's open: opens its own", vulnFailed, dailyIsOpen, "==> health: failing, opened #41",
			[]string{"issue create --label ci-health --title Release watch is failing --body-file "}},
		{"failing, already open: comments", vulnFailed, dailyIsOpen + watchIsOpen, "==> health: still failing, commented on #7",
			[]string{"issue comment 7 --body Failed again on "}},
		{"passing, open: closes", vulnPassed, watchIsOpen + dailyIsOpen, "==> health: green again, closed #7",
			[]string{"issue close 7 --comment Green again on "}},
		{"passing, none open: nothing", vulnPassed, dailyIsOpen, "==> health: green", nil},
		// A cancelled job did not pass; a skipped one did not fail.
		{"cancelled: opens", `{"vuln":{"result":"cancelled"}}`, "", "==> health: failing, opened #41",
			[]string{"issue create --label ci-health --title Release watch is failing --body-file "}},
		{"skipped: nothing", `{"vuln":{"result":"skipped"}}`, "", "==> health: green", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := runHealth(t, watchTitle, tc.needs, tc.open)
			if run.exit != 0 {
				t.Fatalf("exit %d\n%s\n%s", run.exit, quoted(run.stdout), quoted(run.stderr))
			}
			if lines := strings.Split(strings.TrimSpace(run.stdout), "\n"); lines[len(lines)-1] != tc.report {
				t.Errorf("the script reports %q, want %q", lines[len(lines)-1], tc.report)
			}
			if len(run.writes) != len(tc.writes) {
				t.Fatalf("writes asked of gh:\n%s\nwant %d", quoted(strings.Join(run.writes, "\n")), len(tc.writes))
			}
			for i, want := range tc.writes {
				if !strings.HasPrefix(run.writes[i], want) {
					t.Errorf("write %d is %q, want it to start %q", i, run.writes[i], want)
				}
			}
		})
	}
}

// What a new issue says: the workflow, the run, the jobs that failed, and
// what to do — the daily build's advice unless the workflow gives its own.
func TestHealthIssueBody(t *testing.T) {
	needs := `{"scan":{"result":"success"},"vuln":{"result":"failure"},"report":{"result":"cancelled"}}`
	run := runHealth(t, watchTitle, needs, "")
	for _, want := range []string{
		"**Release watch** failed on ", " ([run](https://example.test/run/7)).",
		"Failed: vuln (failure), report (cancelled).",
		defaultHelp + " A fuzz finding also has its own `fuzz` issue with the program and how to reproduce it." + oneIssue,
	} {
		if !strings.Contains(run.body, want) {
			t.Errorf("the issue's body has no %q:\n%s", want, quoted(run.body))
		}
	}
	if strings.Contains(run.body, "scan") {
		t.Errorf("the body names a job that passed:\n%s", quoted(run.body))
	}

	advice := "Cut a release that carries the fix."
	run = runHealth(t, watchTitle, vulnFailed, "", "HEALTH_ADVICE="+advice)
	if !strings.Contains(run.body, "\n"+advice+oneIssue) || strings.Contains(run.body, defaultHelp) {
		t.Errorf("with the workflow's own advice, the body is\n%s", quoted(run.body))
	}
}

// A dry run asks gh for no write, and says which it would have made.
func TestHealthIssueDryRun(t *testing.T) {
	run := runHealth(t, watchTitle, vulnFailed, "", "DRY_RUN=1")
	if run.exit != 0 || len(run.writes) != 0 || !strings.Contains(run.stderr, "[dry-run] open [ci-health] "+watchTitle) {
		t.Errorf("exit %d, writes %v\n%s", run.exit, run.writes, quoted(run.stderr))
	}
}

// DRY_RUN is 1 or 0. Any other value — an empty one with them — is refused
// with nothing asked of gh: taken for "not 1", DRY_RUN=true would open the
// issue.
func TestHealthIssueRefusesADryRunItDoesNotKnow(t *testing.T) {
	for _, value := range []string{"true", "", "10", "yes"} {
		run := runHealth(t, watchTitle, vulnFailed, "", "DRY_RUN="+value)
		says := "scheduled-issues: DRY_RUN is 1 or 0, not '" + value + "'\n"
		if run.exit != 2 || len(run.asked) != 0 || run.stdout != "" || run.stderr != says {
			t.Errorf("DRY_RUN=%s: exit %d, asked %v\n%s\n%s\nwant only\n%s",
				value, run.exit, run.asked, quoted(run.stdout), quoted(run.stderr), quoted(says))
		}
	}
}
