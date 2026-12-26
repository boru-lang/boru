// heartbeat_test.go runs scripts/with-heartbeat.sh — the wrapper that says,
// for a command that prints nothing while it works, that it still runs.
//
// What it has to get right is easy to break and hard to see: the command's
// output, input and status pass through untouched; the heartbeat goes to
// stderr and ends with the command; and nothing of the wrapper keeps the
// caller's pipe open once the command has ended. A heartbeat asleep on an
// inherited pipe would hold whoever reads that pipe for the rest of its
// interval — a twenty-second stall after every wrapped command, with
// nothing wrong in any line of the output.
package docexamples

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// beatRun is one run of the wrapper: what it wrote, how it ended, how long
// the caller waited for it — to the end of both pipes, as a caller that
// captures output does.
type beatRun struct {
	stdout, stderr string
	exit           int
	took           time.Duration
}

// heartbeatScript is the wrapper's path, or a skip where it cannot run.
func heartbeatScript(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("scripts/with-heartbeat.sh is a bash script: not a Windows run")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not on PATH")
	}
	root, err := filepath.Abs(docRoot())
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(root, "scripts", "with-heartbeat.sh")
}

// runWithHeartbeat runs scripts/with-heartbeat.sh with args, env (KEY=value)
// added to the environment and stdin as its input.
func runWithHeartbeat(t *testing.T, stdin string, env []string, args ...string) beatRun {
	t.Helper()
	cmd := exec.Command("bash", append([]string{heartbeatScript(t)}, args...)...)
	cmd.Env = append(append(os.Environ(), "HEARTBEAT="), env...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// A wrapper that left something holding these pipes would keep Run
	// waiting for as long as that something lives — for good, if it is the
	// heartbeat itself. The delay turns that into a failure with a name.
	cmd.WaitDelay = 15 * time.Second
	run := beatRun{}
	start := time.Now()
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		switch {
		case errors.Is(err, exec.ErrWaitDelay):
			t.Fatalf("the command ended and its output stayed open for %v more: something the wrapper started holds the caller's pipe", cmd.WaitDelay)
		case errors.As(err, &exitErr):
			run.exit = exitErr.ExitCode()
		default:
			t.Fatalf("running scripts/with-heartbeat.sh: %v", err)
		}
	}
	run.took = time.Since(start)
	run.stdout, run.stderr = stdout.String(), stderr.String()
	return run
}

var beatLine = regexp.MustCompile(`^==> the graph: still running, [0-9]+s elapsed$`)

// A command quiet for longer than the interval gets the heartbeat on
// stderr, labelled and timed; what the command itself writes, on either
// stream, is all there and nothing is added to stdout.
func TestHeartbeatSpeaksForAQuietCommand(t *testing.T) {
	run := runWithHeartbeat(t, "", []string{"HEARTBEAT=1"},
		"the graph", "sh", "-c", "sleep 2.4; echo built; echo warned >&2")
	if run.exit != 0 {
		t.Fatalf("exit %d, want 0\nstderr:\n%s", run.exit, run.stderr)
	}
	if run.stdout != "built\n" {
		t.Errorf("stdout = %q, want the command's own line and nothing else", run.stdout)
	}
	beats, own := 0, 0
	for _, line := range strings.Split(strings.TrimRight(run.stderr, "\n"), "\n") {
		switch {
		case beatLine.MatchString(line):
			beats++
		case line == "warned":
			own++
		default:
			t.Errorf("stderr line %q is neither a heartbeat nor the command's", line)
		}
	}
	if beats < 1 {
		t.Errorf("no heartbeat in 2.4 s at one a second\nstderr:\n%s", run.stderr)
	}
	if own != 1 {
		t.Errorf("the command's stderr line shows %d times, want 1\nstderr:\n%s", own, run.stderr)
	}
}

// The command's status is the wrapper's, and a command that ends before
// the first interval gets no heartbeat at all.
func TestHeartbeatPassesTheStatusThrough(t *testing.T) {
	run := runWithHeartbeat(t, "", []string{"HEARTBEAT=30"}, "the graph", "sh", "-c", "echo partial; exit 7")
	if run.exit != 7 {
		t.Errorf("exit %d, want the command's 7", run.exit)
	}
	if run.stdout != "partial\n" || run.stderr != "" {
		t.Errorf("stdout %q stderr %q, want the command's line and no heartbeat", run.stdout, run.stderr)
	}
}

// The wrapper is done when the command is. Its heartbeat sleeps for the
// whole interval, and a sleep holding the caller's pipe would keep a
// caller that reads to the end of it waiting that long.
func TestHeartbeatHoldsNoPipeOpen(t *testing.T) {
	run := runWithHeartbeat(t, "", []string{"HEARTBEAT=30"}, "the graph", "sh", "-c", "echo quick")
	if run.stdout != "quick\n" {
		t.Errorf("stdout = %q", run.stdout)
	}
	// The stall this guards against is the interval, thirty seconds; ten
	// leaves a loaded machine its room.
	if run.took > 10*time.Second {
		t.Errorf("the caller waited %v for a command that ends at once: something of the wrapper kept its pipe", run.took)
	}
}

// A wrapper killed outright stops nothing: its heartbeat has to notice. It
// looks for the wrapper before every line and ends when there is none —
// otherwise "still running" is written every interval for good, after the
// wrapper is gone and whatever happens to what it ran.
func TestHeartbeatEndsWithAKilledWrapper(t *testing.T) {
	script := heartbeatScript(t)
	pidFile := filepath.Join(t.TempDir(), "pid")
	// The command leaves its pid where the test can end it, and keeps none
	// of the wrapper's stderr: once the wrapper is killed the heartbeat is
	// all that holds that pipe, so the pipe's end is the heartbeat's.
	cmd := exec.Command("bash", script, "the graph",
		"sh", "-c", `echo $$ > "$1"; exec sleep 60 > /dev/null 2>&1`, "sh", pidFile)
	cmd.Env = append(os.Environ(), "HEARTBEAT=1")
	stderr, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stderr.Close() }()
	cmd.Stderr = write
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting scripts/with-heartbeat.sh: %v", err)
	}
	// The test's own copy of the writing end: what the wrapper started
	// holds the others.
	_ = write.Close()
	t.Cleanup(func() {
		if text, err := os.ReadFile(pidFile); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(text))); err == nil {
				if command, err := os.FindProcess(pid); err == nil {
					_ = command.Kill()
				}
			}
		}
	})
	lines := bufio.NewReader(stderr)
	first, err := lines.ReadString('\n')
	if err != nil || !beatLine.MatchString(strings.TrimRight(first, "\n")) {
		t.Fatalf("the first line on stderr is %q (%v), want a heartbeat", first, err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	// Collected at once, as make and a shell collect what they ran: the
	// heartbeat looks for a process, and one killed and not yet collected
	// still has its entry.
	_ = cmd.Wait()
	ended := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, lines)
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(15 * time.Second):
		t.Error("fifteen intervals after the wrapper was killed its heartbeat still holds stderr: it runs on with nothing to stop it")
	}
}

// The command reads the wrapper's input.
func TestHeartbeatPassesInputThrough(t *testing.T) {
	run := runWithHeartbeat(t, "one\ntwo\n", []string{"HEARTBEAT=30"}, "the graph", "cat")
	if run.exit != 0 || run.stdout != "one\ntwo\n" {
		t.Errorf("exit %d stdout %q, want the input back", run.exit, run.stdout)
	}
}

// HEARTBEAT=0 runs the command with no heartbeat, whatever it takes.
func TestHeartbeatOff(t *testing.T) {
	run := runWithHeartbeat(t, "", []string{"HEARTBEAT=0"}, "the graph", "sh", "-c", "sleep 0.3; echo built; exit 3")
	if run.exit != 3 || run.stdout != "built\n" || run.stderr != "" {
		t.Errorf("exit %d stdout %q stderr %q, want the command alone", run.exit, run.stdout, run.stderr)
	}
}

// Misuse is refused before anything runs: no command, or an interval that
// is not a number of seconds (a typo would otherwise be sleep's error,
// printed every time round a loop that never sleeps).
func TestHeartbeatRefusesMisuse(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  []string
		args []string
		want string
	}{
		{"no command", nil, []string{"the graph"}, "usage: scripts/with-heartbeat.sh <label> <command>"},
		{"nothing at all", nil, nil, "usage: scripts/with-heartbeat.sh <label> <command>"},
		{"an interval that is no number", []string{"HEARTBEAT=soon"}, []string{"the graph", "sh", "-c", "echo ran"}, "HEARTBEAT is a whole number of seconds, not 'soon'"},
		{"a fraction", []string{"HEARTBEAT=0.5"}, []string{"the graph", "sh", "-c", "echo ran"}, "HEARTBEAT is a whole number of seconds, not '0.5'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := runWithHeartbeat(t, "", tc.env, tc.args...)
			if run.exit != 2 {
				t.Errorf("exit %d, want 2", run.exit)
			}
			if !strings.Contains(run.stderr, tc.want) {
				t.Errorf("stderr %q lacks %q", run.stderr, tc.want)
			}
			if run.stdout != "" {
				t.Errorf("stdout %q: the command ran", run.stdout)
			}
		})
	}
}
