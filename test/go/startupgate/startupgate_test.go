// startupgate_test.go holds the kernel's start-up floor
// (design/CLI-BASE-LAYER.0.md §7, start-up): what core and the parser
// allocate while the process initialises, before main runs. Every boru
// process pays it, a one-word command as much as a long program, so it is
// held to a ceiling the way dispatch is held to its benchmark.
//
// The count is deterministic where a clock is not: the test runs its own
// binary again with GODEBUG=inittrace=1 and reads each package's line. This
// package imports core and the parser and nothing else of the repository's,
// and has no source of its own, so the lines are theirs alone — a test
// binary for core or the parser would count their test files' own
// initialisation as well.
//
// If it fails on a package you changed: a table built while the process
// starts is built by every process, whether it uses it or not. Build it
// the first time it is asked for (NewInteger's small integers are the
// model), or make it data the compiler lays out (the parser's grammar,
// grammar_gen.go). Raise a ceiling only for initialisation every process
// needs, and say why beside it.
//
// apd and tabnas are upstream (ADR-014): their lines are logged, not held.
package startupgate

import (
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// initAllocCeilings are the allocations each package's initialisation may
// make: half again core's 309 on linux/amd64 (296 on linux/386, 311 with
// coverage on, 325 under the race detector), and a few over the parser's
// 2. Core made 5,599 when it built all 5,120 of its small integers at
// init.
var initAllocCeilings = map[string]int{
	"github.com/boru-lang/boru/core/go":   480,
	"github.com/boru-lang/boru/parser/go": 8,
}

// The imports are the tier-0 process: the kernel and the parser.
var (
	_ = core.NewInteger
	_ = parser.Parse
)

var initLine = regexp.MustCompile(`(?m)^init (\S+) @\S+ ms, \S+ ms clock, (\d+) bytes, (\d+) allocs$`)

func TestStartupGate(t *testing.T) {
	godebug := "inittrace=1"
	if v := os.Getenv("GODEBUG"); v != "" {
		godebug = v + "," + godebug
	}
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "GODEBUG="+godebug)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("re-running the test binary: %v\n%s", err, out)
	}
	seen := map[string]bool{}
	for _, m := range initLine.FindAllStringSubmatch(string(out), -1) {
		pkg, size := m[1], m[2]
		allocs, err := strconv.Atoi(m[3])
		if err != nil {
			t.Fatalf("%s: allocs %q: %v", pkg, m[3], err)
		}
		if ceiling, held := initAllocCeilings[pkg]; held {
			seen[pkg] = true
			t.Logf("%s: %d allocs, %s bytes (ceiling %d)", pkg, allocs, size, ceiling)
			if allocs > ceiling {
				t.Errorf("%s allocates %d times while the process starts, past its ceiling of %d", pkg, allocs, ceiling)
			}
		} else if strings.HasPrefix(pkg, "github.com/cockroachdb/apd/") || strings.HasPrefix(pkg, "github.com/tabnas/") {
			t.Logf("%s (upstream): %d allocs, %s bytes", pkg, allocs, size)
		}
	}
	for pkg := range initAllocCeilings {
		if !seen[pkg] {
			t.Errorf("no initialisation line for %s in the trace:\n%s", pkg, out)
		}
	}
}
