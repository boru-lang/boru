package langspec

// Running programs in child processes of this test binary, for the sweeps
// whose programs may kill the process that runs them: a Go stack overflow
// is fatal, and no recover() catches it. The parent writes the programs to
// a file and starts a child that re-enters the sweep's test with the file
// and a range named in its environment; the child runs the programs in
// turn and says where it is on its standard output, and the parent starts
// the next child after the program a child died or stopped answering in.
// The deep-value sweep (deep_value_sweep_test.go) and the survival lane
// (survival_test.go) run this way.

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
)

const (
	childSweepEnvFile = "BORU_CHILD_SWEEP_FILE"
	childSweepEnvFrom = "BORU_CHILD_SWEEP_FROM"
	childSweepEnvTo   = "BORU_CHILD_SWEEP_TO"
)

// isSweepChild reports whether this process is a sweep's child.
func isSweepChild() bool { return os.Getenv(childSweepEnvFile) != "" }

// childSweepTick is how often a sweep says how far it has come: it runs
// for minutes, and a transient task reports progress at least every 30
// seconds (AGENTS.md, "Transient tasks report progress").
const childSweepTick = 20 * time.Second

// sweepChild is the child's side: it runs the programs in its range one
// after another, each with run, and prints `B i` before each and `E i
// outcome` after it — the error's code, "ok", or "goerr:" and the text of
// an error that is no boru error. An internal error's message follows its
// code after a tab.
func sweepChild(t *testing.T, run func(prog string) error) {
	data, err := os.ReadFile(os.Getenv(childSweepEnvFile))
	if err != nil {
		t.Fatal(err)
	}
	progs := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	from, _ := strconv.Atoi(os.Getenv(childSweepEnvFrom))
	to, _ := strconv.Atoi(os.Getenv(childSweepEnvTo))
	out := bufio.NewWriter(os.Stdout)
	for i := from; i < to; i++ {
		fmt.Fprintf(out, "B %d\n", i)
		_ = out.Flush()
		rerr := run(unescapeSweepProgram(progs[i]))
		outcome := "ok"
		var be *core.BoruError
		switch {
		case errors.As(rerr, &be) && be.Code == "internal_error":
			outcome = be.Code + "\t" + oneLine(be.Error())
		case errors.As(rerr, &be):
			outcome = be.Code
		case rerr != nil:
			outcome = "goerr:" + oneLine(rerr.Error())
		}
		fmt.Fprintf(out, "E %d %s\n", i, outcome)
		_ = out.Flush()
	}
}

// oneLine is s with its line breaks turned to spaces.
func oneLine(s string) string { return strings.ReplaceAll(s, "\n", " ") }

// escapeSweepProgram puts a program on one line of the programs file (a
// program of several lines has its breaks and backslashes escaped), and
// unescapeSweepProgram takes it back.
func escapeSweepProgram(p string) string {
	return strings.ReplaceAll(strings.ReplaceAll(p, `\`, `\\`), "\n", `\n`)
}

func unescapeSweepProgram(p string) string {
	var sb strings.Builder
	for i := 0; i < len(p); i++ {
		if p[i] == '\\' && i+1 < len(p) {
			i++
			if p[i] == 'n' {
				sb.WriteByte('\n')
				continue
			}
		}
		sb.WriteByte(p[i])
	}
	return sb.String()
}

// sweepResult is what a sweep learnt of one program: its outcome — the
// child's; "crash" for a program a child died in, "killed" for one whose
// child the system killed, and "hang" for one that gave no answer in time
// — a detail for those and for an internal error, and how long the program
// ran.
type sweepResult struct {
	outcome, detail string
	took            time.Duration
}

// isSweepFinding reports whether a program's outcome is a finding: its
// child died (a crash, or killed by the system), it gave no answer in
// time, or its run ended in an internal error.
func isSweepFinding(outcome string) bool {
	switch outcome {
	case "crash", "killed", "hang", "internal_error":
		return true
	}
	return false
}

// sweepInChildren runs progs in children that re-enter test, up to workers
// at a time, and returns what it learnt of each; a program that gives no
// answer in hang is a hang. label names the sweep in its progress lines.
// each, when it is not nil, is told of every program as the program ends,
// from the worker that ran it: what it records is kept though the sweep
// never returns, as when the test binary's timeout ends it.
func sweepInChildren(t *testing.T, label, test string, hang time.Duration, workers int, progs []string, each func(i int, r sweepResult)) []sweepResult {
	file := t.TempDir() + "/programs.txt"
	lines := make([]string, len(progs))
	for i, p := range progs {
		lines[i] = escapeSweepProgram(p)
	}
	if err := os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	workers = min(workers, runtime.GOMAXPROCS(0), len(progs))
	var (
		mu   sync.Mutex
		done int
	)
	results := make([]sweepResult, len(progs))
	report := func(i int, r sweepResult) {
		mu.Lock()
		if results[i].outcome == "" {
			done++
		}
		results[i] = r
		mu.Unlock()
		if each != nil {
			each(i, r)
		}
	}
	// The progress line: the programs that have ended of all of them, every
	// childSweepTick whether or not one ended since the last.
	start := time.Now()
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		tick := time.NewTicker(childSweepTick)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				mu.Lock()
				n := done
				mu.Unlock()
				t.Logf("%s: %d of %d programs (%d%%) in %s",
					label, n, len(progs), 100*n/len(progs), time.Since(start).Round(time.Second))
			}
		}
	}()
	var wg sync.WaitGroup
	for k := range workers {
		lo, hi := k*len(progs)/workers, (k+1)*len(progs)/workers
		wg.Add(1)
		go func() {
			defer wg.Done()
			sweepRun(t, test, hang, file, lo, hi, report)
		}()
	}
	wg.Wait()
	close(stop)
	<-stopped
	return results
}

// sweepRun runs programs [lo, hi) in children, one after another,
// starting the next child after the program a child died in. It reports
// each program's outcome, and a crash or a hang as one.
func sweepRun(t *testing.T, test string, hang time.Duration, file string, lo, hi int, report func(i int, r sweepResult)) {
	i := lo
	for i < hi {
		cmd := exec.Command(os.Args[0], "-test.run=^"+test+"$")
		cmd.Env = append(os.Environ(),
			childSweepEnvFile+"="+file,
			childSweepEnvFrom+"="+strconv.Itoa(i),
			childSweepEnvTo+"="+strconv.Itoa(hi))
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Error(err)
			return
		}
		var stderr strings.Builder
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Error(err)
			return
		}
		lines := make(chan string)
		go func() {
			sc := bufio.NewScanner(stdout)
			sc.Buffer(make([]byte, 1<<20), 1<<20)
			for sc.Scan() {
				lines <- sc.Text()
			}
			close(lines)
		}()
		begun, ended, hung := -1, -1, false
		var began time.Time
		timer := time.NewTimer(hang)
	read:
		for {
			select {
			case ln, open := <-lines:
				if !open {
					break read
				}
				fs := strings.SplitN(ln, " ", 3)
				switch {
				case len(fs) == 2 && fs[0] == "B":
					begun, _ = strconv.Atoi(fs[1])
					began = time.Now()
					timer.Reset(hang)
				case len(fs) == 3 && fs[0] == "E":
					ended, _ = strconv.Atoi(fs[1])
					outcome, detail, _ := strings.Cut(fs[2], "\t")
					report(ended, sweepResult{outcome, detail, time.Since(began)})
				}
			case <-timer.C:
				hung = true
				_ = cmd.Process.Kill()
				for range lines {
				}
				break read
			}
		}
		timer.Stop()
		werr := cmd.Wait()
		switch {
		case begun > ended && hung:
			report(begun, sweepResult{"hang", "no answer in " + hang.String(), time.Since(began)})
		case begun > ended:
			outcome, msg := "crash", stderr.String()
			var ee *exec.ExitError
			if k := strings.Index(msg, "fatal error"); k >= 0 {
				msg = msg[k:]
			} else if errors.As(werr, &ee) && ee.ExitCode() == -1 {
				// A signal the child did not raise, with no report of the
				// runtime's, and not the parent's, which is a hang's: the
				// system's — most often the out-of-memory killer's.
				outcome, msg = "killed", "not by the sweep, so by the system: most often for its memory"
			}
			if len(msg) > 300 {
				msg = msg[:300]
			}
			report(begun, sweepResult{outcome, fmt.Sprintf("%v: %s", werr, msg), time.Since(began)})
		case ended < hi-1:
			// The child ended between programs: a fault of the harness.
			t.Errorf("%s: a child ended after program %d of [%d, %d): %v\n%s", test, ended, lo, hi, werr, stderr.String())
			return
		}
		if begun > ended {
			i = begun + 1
		} else {
			i = hi
		}
	}
}
