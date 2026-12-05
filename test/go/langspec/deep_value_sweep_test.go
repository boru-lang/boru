package langspec

// The deep-value sweep (NUR535): every word — the kernel's, the base and
// language layers', and every export of every native module — over a value
// nested past core.MaxValueDepth and over flexible containers that hold
// themselves. Go code that walks a value with nothing counting its depth
// recurses until the Go stack overflows, and a stack overflow is fatal: no
// recover() catches it, and it would end this test binary with the program
// that caused it. So the programs run in child processes, a child that dies
// is a finding, and so is one that stops answering. Each program is held to
// an answer or an error; a crash, a hang or an internal error fails the
// test.
//
// What a word answers over such a value is the corpus's to pin (the
// edge-containers rows); this test asks only that it answers.

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	lang "github.com/boru-lang/boru/lang/go"
	"github.com/boru-lang/boru/lang/go/modules"
	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/lang/go/policy"
	parser "github.com/boru-lang/boru/parser/go"
)

// deepSweepPolicy lets a word run unless it would write to the disk, reach
// the network, start a process or read the environment or the host: those
// are refused, and the capabilities behind them are not installed.
const deepSweepPolicy = `{
  version: 1
  name: "deep-value-sweep"
  scopes: {
    global: { words: { default: "allow" rules: [ { deny: ["disk.write", "network", "process", "env", "system-info"] } ] } }
    engine: { words: { default: "allow" } }
    modules: { words: { default: "allow" } }
    fileops: { words: { default: "deny" rules: [] } }
    network: { install: false }
    sqlite:  { install: false }
    process: { install: false }
    terminal: { install: false }
    vault:   { install: false }
    formats: { words: { default: "allow" } }
    env:     { words: { default: "deny" } }
    clock:   { words: { default: "allow" } }
  }
}`

// deepSweepSetup runs before each program, on a fresh instance: it builds
// the flexible containers that hold themselves (m, l) and binds the fillers
// a source literal cannot spell in an argument position. x and y, the values
// nested past the bound, are bound from Go (deepSweepChild).
const deepSweepSetup = `def m (flex {a:1}) m set 'self' m drop
def l (flex [1]) l push l drop
def zp (make Pathon 'a/b')
def zfl (flex [1])
def zfm (flex {a:1})
def zfx (flex <a/>)
def zxml <a/>
def zb (convert Bytes 'ab')`

// deepSweepHostile are the values the sweep hands each word: a list and a
// map nested one level past the bound, and a flexible map and list that
// hold themselves. Each goes where a signature's parameter admits its type.
var deepSweepHostile = []struct {
	typ *core.Type
	src string
}{
	{core.TList, "x"},
	{core.TMap, "y"},
	{core.TFlexMap, "m"},
	{core.TFlexList, "l"},
}

// deepSweepFillers are well-typed operands for the other parameters: the
// first whose type conforms to the parameter's is used, so the more
// specific come first.
var deepSweepFillers = []struct {
	typ *core.Type
	src string
}{
	{core.TInteger, "1"},
	{core.TString, "'a'"},
	{core.TBoolean, "true"},
	{core.TFloat, "1.5"},
	{core.TAtom, "a/q"},
	{core.TNone, "None"},
	{core.TFunction, "(fn [[a:Any] [Any] [a] [a:Any b:Any] [Any] [a] [a:Any b:Any c:Any] [Any] [a]])"},
	{core.TFlexList, "zfl"},
	{core.TFlexMap, "zfm"},
	{core.TFlexXml, "zfx"},
	{core.TXml, "zxml"},
	{native.TBytes, "zb"},
	{core.TPathon, "zp"},
	{core.TMap, "{a:1}"},
	{core.TList, "[1]"},
}

// deepSweepFiller is the first filler whose type conforms to t, or "".
func deepSweepFiller(t *core.Type) string {
	for _, f := range deepSweepFillers {
		if f.typ != nil && f.typ.ConformsTo(t) {
			return f.src
		}
	}
	return ""
}

// deepSweepSigPrograms adds the programs for one signature of the word
// called as call: for each hostile value a parameter admits, a call with it
// in every parameter that admits it, and — where more than one does — a call
// with it in each of them alone, the others filled. Each call is written in
// forward form and in stack form, which reach the matcher by different
// paths. A signature with a parameter no filler fits is not run; it counts
// in skipped.
func deepSweepSigPrograms(prefix, call string, sig *core.Signature, add func(string), skipped *int) {
	n := sig.TotalArgs()
	if n == 0 {
		add(prefix + call)
		return
	}
	for _, h := range deepSweepHostile {
		admits := make([]bool, n)
		fill := make([]string, n)
		count, ok := 0, true
		for j := 0; j < n; j++ {
			pt := core.SigArgType(sig, j)
			if pt == nil || h.typ.ConformsTo(pt) {
				admits[j] = true
				count++
				if pt != nil {
					fill[j] = deepSweepFiller(pt)
				} else {
					fill[j] = "1"
				}
				continue
			}
			if fill[j] = deepSweepFiller(pt); fill[j] == "" {
				ok = false
			}
		}
		if count == 0 {
			continue
		}
		if !ok {
			*skipped++
			continue
		}
		emit := func(only int) {
			args := make([]string, n)
			for j := 0; j < n; j++ {
				if admits[j] && (only < 0 || only == j) {
					args[j] = h.src
				} else {
					args[j] = fill[j]
				}
			}
			add(prefix + call + " " + strings.Join(args, " "))
			rev := make([]string, n)
			for j := range args {
				rev[n-1-j] = args[j]
			}
			add(prefix + strings.Join(rev, " ") + " " + call)
		}
		emit(-1)
		if count > 1 {
			for j := 0; j < n; j++ {
				if admits[j] {
					emit(j)
				}
			}
		}
	}
}

// deepSweepPrograms is every program of the sweep, in a fixed order: the
// registry's words by name, then each module's exports by module, export
// and word.
func deepSweepPrograms(t *testing.T) (progs []string, skipped int) {
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	reg.SetParseFunc(parser.Parse)
	modules.InstallResolver(reg)
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			progs = append(progs, p)
		}
	}
	names := reg.RegisteredWordNames()
	sort.Strings(names)
	for _, name := range names {
		if !reg.IsBuiltinWord(name) {
			continue
		}
		fd := reg.Lookup(name)
		if fd == nil {
			continue
		}
		for i := range fd.Signatures {
			deepSweepSigPrograms("", name, &fd.Signatures[i], add, &skipped)
		}
	}
	mods := modules.Names()
	sort.Strings(mods)
	for _, mod := range mods {
		desc, err := modules.Resolve(mod, reg)
		if err != nil {
			t.Fatalf("module %s: %v", mod, err)
		}
		exps := make([]string, 0, len(desc.Exports))
		for e := range desc.Exports {
			exps = append(exps, e)
		}
		sort.Strings(exps)
		for _, e := range exps {
			om := desc.Exports[e]
			for _, w := range om.Keys() {
				v, _ := om.Get(w)
				fd, isFn := v.Data().(*native.FnDefInfo)
				if !isFn {
					continue // a type or a constant, not a word
				}
				for i := range fd.Signatures {
					deepSweepSigPrograms(`import "boru:`+mod+`" `, e+"."+w, &fd.Signatures[i], add, &skipped)
				}
			}
		}
	}
	return progs, skipped
}

// The child's side. It runs the programs [from, to) of the file, each on a
// fresh instance, and writes "B i" before program i and "E i <outcome>"
// after it: "ok", a boru error's code, or "goerr:" and the message of an
// error that is not a boru error.
const (
	deepSweepEnvFile = "BORU_DEEP_SWEEP_FILE"
	deepSweepEnvFrom = "BORU_DEEP_SWEEP_FROM"
	deepSweepEnvTo   = "BORU_DEEP_SWEEP_TO"
)

func deepSweepChild(t *testing.T) {
	data, err := os.ReadFile(os.Getenv(deepSweepEnvFile))
	if err != nil {
		t.Fatal(err)
	}
	progs := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	from, _ := strconv.Atoi(os.Getenv(deepSweepEnvFrom))
	to, _ := strconv.Atoi(os.Getenv(deepSweepEnvTo))
	pol, err := policy.LoadInline(deepSweepPolicy)
	if err != nil {
		t.Fatal(err)
	}
	x := native.NewInteger(1)
	y := native.NewInteger(1)
	for i := 0; i < core.MaxValueDepth+1; i++ {
		x = native.NewList([]native.Value{x})
		om := native.NewOrderedMap()
		om.Set("a", y)
		y = native.NewMap(om)
	}
	out := bufio.NewWriter(os.Stdout)
	for i := from; i < to; i++ {
		a, err := lang.New(lang.Options{Policy: pol})
		if err != nil {
			t.Fatal(err)
		}
		a.SetOutput(&strings.Builder{})
		if err := a.DefineValue("x", x); err != nil {
			t.Fatal(err)
		}
		if err := a.DefineValue("y", y); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Run(deepSweepSetup); err != nil {
			t.Fatalf("setup: %v", err)
		}
		fmt.Fprintf(out, "B %d\n", i)
		_ = out.Flush()
		_, rerr := a.Run(progs[i])
		outcome := "ok"
		var be *core.BoruError
		switch {
		case errors.As(rerr, &be):
			outcome = be.Code
		case rerr != nil:
			outcome = "goerr:" + strings.ReplaceAll(rerr.Error(), "\n", " ")
		}
		fmt.Fprintf(out, "E %d %s\n", i, outcome)
		_ = out.Flush()
	}
}

// deepSweepHang is how long a program may run before its child is taken to
// have stopped answering.
const deepSweepHang = 2 * time.Minute

// deepSweepTick is how often the sweep says how far it has come: it runs
// for minutes, and a transient task reports progress at least every 30
// seconds (AGENTS.md, "Transient tasks report progress").
const deepSweepTick = 20 * time.Second

// deepSweepRun runs programs [lo, hi) in children, one after another,
// starting the next child after the program a child died in. It reports
// each program's outcome, and a crash or a hang as one.
func deepSweepRun(t *testing.T, file string, progs []string, lo, hi int, report func(i int, outcome, detail string)) {
	i := lo
	for i < hi {
		cmd := exec.Command(os.Args[0], "-test.run=^TestEveryWordOverADeepValue$")
		cmd.Env = append(os.Environ(),
			deepSweepEnvFile+"="+file,
			deepSweepEnvFrom+"="+strconv.Itoa(i),
			deepSweepEnvTo+"="+strconv.Itoa(hi))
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
		timer := time.NewTimer(deepSweepHang)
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
					timer.Reset(deepSweepHang)
				case len(fs) == 3 && fs[0] == "E":
					ended, _ = strconv.Atoi(fs[1])
					report(ended, fs[2], "")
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
			report(begun, "hang", "no answer in "+deepSweepHang.String())
		case begun > ended:
			msg := stderr.String()
			if k := strings.Index(msg, "fatal error"); k >= 0 {
				msg = msg[k:]
			}
			if len(msg) > 300 {
				msg = msg[:300]
			}
			report(begun, "crash", fmt.Sprintf("%v: %s", werr, msg))
		case ended < hi-1:
			// The child ended between programs: a fault of the harness.
			t.Errorf("deep-value sweep: a child ended after program %d of [%d, %d): %v\n%s", ended, lo, hi, werr, stderr.String())
			return
		}
		if begun > ended {
			i = begun + 1
		} else {
			i = hi
		}
	}
}

func TestEveryWordOverADeepValue(t *testing.T) {
	if os.Getenv(deepSweepEnvFile) != "" {
		deepSweepChild(t)
		return
	}
	progs, skipped := deepSweepPrograms(t)
	if len(progs) == 0 {
		t.Fatal("deep-value sweep: no programs to run")
	}
	file := t.TempDir() + "/programs.txt"
	if err := os.WriteFile(file, []byte(strings.Join(progs, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	workers := runtime.GOMAXPROCS(0)
	if workers > 4 {
		workers = 4
	}
	var (
		mu       sync.Mutex
		outcomes = make([]string, len(progs))
		details  = make([]string, len(progs))
		done     int
	)
	report := func(i int, outcome, detail string) {
		mu.Lock()
		if outcomes[i] == "" {
			done++
		}
		outcomes[i], details[i] = outcome, detail
		mu.Unlock()
	}
	// The progress line: the programs that have ended of all of them, every
	// deepSweepTick whether or not one ended since the last.
	start := time.Now()
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		tick := time.NewTicker(deepSweepTick)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				mu.Lock()
				n := done
				mu.Unlock()
				t.Logf("deep-value sweep: %d of %d programs (%d%%) in %s",
					n, len(progs), 100*n/len(progs), time.Since(start).Round(time.Second))
			}
		}
	}()
	var wg sync.WaitGroup
	for k := 0; k < workers; k++ {
		lo, hi := k*len(progs)/workers, (k+1)*len(progs)/workers
		wg.Add(1)
		go func() {
			defer wg.Done()
			deepSweepRun(t, file, progs, lo, hi, report)
		}()
	}
	wg.Wait()
	close(stop)
	<-stopped

	counts := map[string]int{}
	for i, o := range outcomes {
		switch {
		case o == "":
			t.Errorf("no outcome for program %d: %s", i, progs[i])
		case o == "crash", o == "hang", o == "internal_error":
			t.Errorf("%s: %s\n  %s", o, progs[i], details[i])
		}
		if strings.HasPrefix(o, "goerr:") {
			o = "(not a boru error)"
		}
		counts[o]++
	}
	codes := make([]string, 0, len(counts))
	for c := range counts {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	var sb strings.Builder
	for _, c := range codes {
		fmt.Fprintf(&sb, " %s:%d", c, counts[c])
	}
	t.Logf("deep-value sweep: %d programs in %d children (%d signatures with a parameter no filler fits not run);%s",
		len(progs), workers, skipped, sb.String())
}
