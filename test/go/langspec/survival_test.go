package langspec

// The survival lane (design/CLI-BASE-LAYER.0.md, item no-crash): programs
// generated to reach the shapes behind the crashes and the hangs found so
// far — recursion through a word that runs a body, a type whose Behavior
// runs an operation that runs it again, and a value a program nests past
// the bound — each run in a child process (child_sweep_test.go), so that a
// death is one finding and the run goes on. A program is held to an answer
// or an error within survivalHang, in a child that holds no more than
// survivalMemory: a crash, a kill by the system, memory past that ceiling,
// a hang or an internal error is a finding. Which answer or error a
// program ends in is not this lane's to pin.
//
// The children run under limits well inside the defaults (survivalSteps,
// survivalGrows), so a program whose cost grows with the work it does ends
// in seconds, and one that runs for survivalHang costs more than its work.
//
// The standard suite runs a lean deterministic set: seeds 1 and 2, twenty
// programs each, in under twenty seconds. The daily build moves the seeds
// with the property fuzzers' (BORU_FUZZ_SEED_BASE, BORU_FUZZ_SEEDS) and
// sets its own count of programs a seed (BORU_SURVIVAL_ITERS); its
// findings are filed as issues like theirs (scripts/fuzz-daily.sh). A
// program depends on its seed and iteration alone, so
// BORU_SURVIVAL_REPLAY=<seed>:<iter> runs one again.

import (
	"cmp"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	lang "github.com/boru-lang/boru/lang/go"
	"github.com/boru-lang/boru/praxis/go/policy"
)

const (
	// survivalSteps and survivalGrows bound a child's run: a fifth of the
	// default step limit, and a tape that may grow seven times (about a
	// million cells), past the default six so that a recursion reaches
	// the nesting count's limit too.
	survivalSteps = 2_000_000
	survivalGrows = 7
	// survivalHang is how long a program may run before its child is
	// taken to have stopped answering.
	survivalHang = 60 * time.Second
	// survivalWorkers is how many children run at once: a child may hold
	// a tape of a million cells and a recursion as deep as the nesting
	// count lets it go.
	survivalWorkers = 2
	// survivalMemory is the memory one child may hold: 4 GiB. A recursion
	// that goes as deep as the limits let it holds up to 2 GiB, most of it
	// the Go stack of the runs nested in it; the two children together
	// may hold half of a hosted runner's 16 GB.
	survivalMemory = 4 << 30
)

// survivalCall is the call a recursion makes of itself.
const survivalCall = "f (n add 1)"

// survivalWraps are words that run a body, each around %s. A recursion
// through one nests a body inside a body at every level; through two or
// three, each kind meets the others inside it.
//
// The template renders the call in its hole and drops the text: what the
// level answers is n. Answered, the text met a container among the wraps
// at every level — a list or a map written around it, or the list `each`
// answers — and the next level's template rendered that container: the
// text inside it quoted, and every quote and backslash already in it
// escaped. Each level doubled the text, by the words' own definitions:
// `${[f (n add 1)]}` answers 534 bytes at 10 levels, 524,330 at 20 and
// 33,554,486 at 26, so a gigabyte at 31. A `do` among the wraps turns the
// refusal that ends a recursion with no bottom into an answer, which the
// levels above it render the same way. Memory has no bound of its own
// (design/CLI-BASE-LAYER.0.md §6.3), so such a program asked for all the
// memory there was: three of one day's thousand, each holding 10 GB
// within seventeen seconds.
var survivalWraps = []string{
	"do [%s]",
	"if true [%s] [0]",
	"if (n gte 0) [%s] [0]",
	"if false [0] [%s]",
	"[1] each [%s]",
	"each (a:Any => [%s]) [1]",
	"for 1 [%s]",
	"while [true] [%s drop break] n",
	"case n [Integer [drop %s] 0]",
	"(%s)",
	"[%s]",
	"{a: (%s)}",
	"`${%s}` drop n",
	"def g (fn [[] [Any] [%s]]) g",
	"([] => [%s]) apply",
	"0 (a:Any => [%s]) apply",
	"filter [%s drop true] [1]",
	"filter (a:Any => [%s drop true]) [1]",
	"0 fold [drop2 %s] [1]",
	"[1] for-each [drop %s drop] n",
	"with-decimal {precision:5} [%s]",
}

// survivalBottoms end a bounded recursion: with an answer, an error, or a
// signal a loop among the wraps may take.
var survivalBottoms = []string{"n", `raise "bottom"`, "break", "continue"}

// survivalDepths are a bounded recursion's depths: shallow, deep, and past
// what the limits let a recursion reach.
var survivalDepths = []int{10, 1000, 30000}

// survivalTops call the recursion: plainly, under `do`, which traps what
// it raises, and under `print`, which renders what it answers.
var survivalTops = []string{"f 0", "do [f 0]", "print (f 0)"}

// survivalRecursion is a function that calls itself through one to three
// wraps, with no end or with a bottom at a depth.
func survivalRecursion(rng *rand.Rand) string {
	body := survivalCall
	for k := 1 + rng.IntN(3); k > 0; k-- {
		body = fmt.Sprintf(survivalWraps[rng.IntN(len(survivalWraps))], body)
	}
	if rng.IntN(3) > 0 {
		body = fmt.Sprintf("if (n lt %d) [ %s ] [ %s ]", survivalDepths[rng.IntN(len(survivalDepths))],
			body, survivalBottoms[rng.IntN(len(survivalBottoms))])
	}
	return "def f fn [[n:Integer] [Any] [ " + body + " ]]\n" + survivalTops[rng.IntN(len(survivalTops))]
}

// survivalBases are what the type refines, with two values of it.
var survivalBases = []struct{ base, v, w string }{
	{"Map", "{a:1}", "{a:2}"},
	{"List", "[1]", "[2]"},
	{"Integer", "1", "2"},
	{"String", "'x'", "'y'"},
}

// survivalSlots are the behave slots: the fn's parameters and result, and
// a value of the result for the body to end with.
var survivalSlots = []struct{ name, params, ret, tail string }{
	{"canon", "a:T", "String", "'c'"},
	{"compare", "a:T b:T", "Integer", "0"},
	{"deq", "a:T b:T", "Boolean", "true"},
	{"eq", "a:T b:T", "Boolean", "true"},
	{"size", "a:T", "Integer", "1"},
	{"truthy", "a:T", "Boolean", "true"},
	{"unify", "a:T b:T", "T", "a"},
	{"nodify", "a:T", "Any", "1"},
}

// survivalReentries are what a slot's body does with the value it was
// handed before it answers: an operation that may run a slot again, its
// own or another. Each is a list literal, so it leaves one value whatever
// the operation leaves.
var survivalReentries = []string{
	"[canon a]",
	"[size a]",
	"[if a [1] [0]]",
	"[a cmp a]",
	"[a lt a]",
	"[a deq a]",
	"[a eq a]",
	"[a unify a]",
	"[a is T]",
	"[`${a}`]",
	"[[a a] sort]",
	"[[a] canon]",
}

// survivalOps start an operation on the type's values.
var survivalOps = []string{
	"canon v",
	"size v",
	"if v [1] [0]",
	"v cmp w",
	"v lt w",
	"v deq w",
	"v eq w",
	"[v unify w]",
	"v is T",
	"`${v}`",
	"sort [v w]",
	"print v",
	"canon [v w]",
	"{k: v} deq {k: w}",
	"[v] eq [w]",
	"typeof v",
	"inspect v",
	"convert String v",
	"not v",
}

// survivalBehavior is a type with one or two slots whose bodies run an
// operation on the value they were handed, and an operation on its values.
func survivalBehavior(rng *rand.Rand) string {
	b := survivalBases[rng.IntN(len(survivalBases))]
	var sb strings.Builder
	fmt.Fprintf(&sb, "def T (refine %s)\n", b.base)
	for k := 1 + rng.IntN(2); k > 0; k-- {
		s := survivalSlots[rng.IntN(len(survivalSlots))]
		fmt.Fprintf(&sb, "behave %s/q (fn [[%s] [%s] [%s drop %s]])\n", s.name, s.params, s.ret,
			survivalReentries[rng.IntN(len(survivalReentries))], s.tail)
	}
	fmt.Fprintf(&sb, "def v:T %s def w:T %s\n", b.v, b.w)
	op := survivalOps[rng.IntN(len(survivalOps))]
	if rng.IntN(2) == 0 {
		op = "do [" + op + "]"
	}
	sb.WriteString(op)
	return sb.String()
}

// survivalNests are the ways a recursion nests the value it carries a
// level deeper. A flexible container is made empty and filled, since `set`
// and `append` keep a flexible value as it is: `flex` copies the whole of
// the value it is given (core.FlexDeepCopy), so `flex {a: v}` at every
// level copies every level beneath it, and every frame keeps its copy.
// That costs memory the square of the depth by the word's own definition —
// 4.4 GB at 4,000 levels — and the children that ran it 10,000 deep were
// killed for it.
var survivalNests = []string{"[v]", "{a: v}", "(append [v] (flex []))", "(set a v (flex {}))", "[1 v]", "{a: 1 b: v}"}

// survivalDeepOps run over the value the recursion built.
var survivalDeepOps = []string{
	"canon v",
	"print v",
	"size v",
	"v eq v",
	"v deq v",
	"v cmp v",
	"typeof v",
	"v is List",
	"convert String v",
	"[v unify v]",
	"flatten [v]",
	"sort [v v]",
	"`${v}`",
	"inspect v",
	"keys v",
	"[v] deq [v]",
	"flex v",
	"node v",
}

// survivalDeepDepths straddle the bound on a value's nesting.
var survivalDeepDepths = []int{100, core.MaxValueDepth - 1, core.MaxValueDepth + 1, 12000}

// survivalDeepValue nests a value a level deeper at every call and runs an
// operation over it, at the recursion's bottom or after it has returned.
func survivalDeepValue(rng *rand.Rand) string {
	nest := survivalNests[rng.IntN(len(survivalNests))]
	op := survivalDeepOps[rng.IntN(len(survivalDeepOps))]
	d := survivalDeepDepths[rng.IntN(len(survivalDeepDepths))]
	if rng.IntN(2) == 0 {
		return fmt.Sprintf("def f fn [[n:Integer v:Any] [Any] [ if (n lt %d) [ f (n add 1) %s ] [ %s ] ]]\nf 0 1", d, nest, op)
	}
	return fmt.Sprintf("def f fn [[n:Integer v:Any] [Any] [ if (n lt %d) [ f (n add 1) %s ] [ v ] ]]\ndef v (f 0 1)\n%s", d, nest, op)
}

// survivalProgram is program iter of seed: it depends on nothing else.
func survivalProgram(seed int64, iter int) string {
	rng := rand.New(rand.NewPCG(uint64(seed), uint64(iter)))
	switch k := rng.IntN(10); {
	case k < 5:
		return survivalRecursion(rng)
	case k < 8:
		return survivalBehavior(rng)
	default:
		return survivalDeepValue(rng)
	}
}

func survivalChild(t *testing.T) {
	pol, err := policy.LoadInline(deepSweepPolicy)
	if err != nil {
		t.Fatal(err)
	}
	sweepChild(t, func(prog string) error {
		a, err := lang.New(lang.Options{Policy: pol, Steps: survivalSteps, Tape: lang.TapeOptions{MaxGrows: survivalGrows}})
		if err != nil {
			t.Fatal(err)
		}
		a.SetOutput(io.Discard)
		_, err = a.Run(prog)
		return err
	})
}

// survivalAt is where a program came from: its seed and iteration.
type survivalAt struct {
	seed int64
	iter int
}

// survivalPrograms are the programs a run takes: the one BORU_SURVIVAL_REPLAY
// names, or iters of each of seeds seeds from base.
func survivalPrograms(t *testing.T, base int64, seeds, iters int) ([]string, []survivalAt) {
	if r := os.Getenv("BORU_SURVIVAL_REPLAY"); r != "" {
		s, i, ok := strings.Cut(r, ":")
		seed, serr := strconv.ParseInt(s, 10, 64)
		iter, ierr := strconv.Atoi(i)
		if !ok || serr != nil || ierr != nil || iter < 0 {
			t.Fatalf("BORU_SURVIVAL_REPLAY=%q: want <seed>:<iteration>", r)
		}
		return []string{survivalProgram(seed, iter)}, []survivalAt{{seed, iter}}
	}
	var progs []string
	var at []survivalAt
	for seed := base + 1; seed <= base+int64(seeds); seed++ {
		for iter := range iters {
			progs = append(progs, survivalProgram(seed, iter))
			at = append(at, survivalAt{seed, iter})
		}
	}
	return progs, at
}

func TestSurvival(t *testing.T) {
	if isSweepChild() {
		survivalChild(t)
		return
	}
	base, seeds, iters := fuzzSeedBase(), fuzzEnv("BORU_FUZZ_SEEDS", 2), fuzzEnv("BORU_SURVIVAL_ITERS", 20)
	progs, at := survivalPrograms(t, base, seeds, iters)
	// A finding is recorded as its program ends: a run the test binary's
	// timeout ends keeps the findings it had, and the report files them.
	var toldMu sync.Mutex
	told := make([]bool, len(progs))
	finding := func(i int, r sweepResult) {
		toldMu.Lock()
		told[i] = true
		toldMu.Unlock()
		if !isSweepFinding(r.outcome) {
			return
		}
		t.Errorf("%s: seed %d, iteration %d (BORU_SURVIVAL_REPLAY=%d:%d):\n%s\n  %s",
			r.outcome, at[i].seed, at[i].iter, at[i].seed, at[i].iter, progs[i], r.detail)
		recordFuzz(t, map[string]any{
			"kind": "internal_error", "outcome": r.outcome, "test": "TestSurvival",
			"seed": at[i].seed, "iter": at[i].iter,
			"program": progs[i], "min": progs[i], "error": r.outcome + ": " + r.detail,
		})
	}
	results := sweepInChildren(t, "survival lane", "TestSurvival", survivalHang, survivalWorkers, survivalMemory, progs, finding)

	failures := 0
	counts := map[string]int{}
	for i, r := range results {
		o := r.outcome
		switch {
		case o == "":
			t.Errorf("no outcome for seed %d, iteration %d:\n%s", at[i].seed, at[i].iter, progs[i])
		case !told[i]:
			// Every program that ended passed the lane its outcome as it
			// ended, or a finding would wait for the end of the sweep.
			t.Errorf("seed %d, iteration %d ended (%s) without the sweep telling the lane", at[i].seed, at[i].iter, o)
		case isSweepFinding(o):
			failures++
		}
		if strings.HasPrefix(o, "goerr:") {
			o = "(not a boru error)"
		}
		counts[o]++
	}
	recordFuzz(t, map[string]any{
		"kind": "summary", "test": "TestSurvival", "programs": len(progs), "failures": failures,
		"seedBase": base, "seeds": seeds, "iters": iters,
	})

	codes := make([]string, 0, len(counts))
	for c := range counts {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	var sb strings.Builder
	for _, c := range codes {
		fmt.Fprintf(&sb, " %s:%d", c, counts[c])
	}
	scope := fmt.Sprintf("seeds %d..%d", base+1, base+int64(seeds))
	if os.Getenv("BORU_SURVIVAL_REPLAY") != "" {
		scope = fmt.Sprintf("the replay of seed %d, iteration %d", at[0].seed, at[0].iter)
	}
	t.Logf("survival lane: %d programs, %s;%s", len(progs), scope, sb.String())
	// The slowest, which say first where a cost grows faster than its work.
	order := make([]int, len(results))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return cmp.Compare(results[b].took, results[a].took) })
	for _, i := range order[:min(3, len(order))] {
		t.Logf("  %s  seed %d, iteration %d, %s: %s", results[i].took.Round(time.Millisecond),
			at[i].seed, at[i].iter, results[i].outcome, strings.ReplaceAll(progs[i], "\n", " ; "))
	}
}
