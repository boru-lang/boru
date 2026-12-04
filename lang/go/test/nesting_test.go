package test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go"
	"github.com/boru-lang/boru/lang/go/capabilities"
	"github.com/boru-lang/boru/lang/go/native"
)

// The language layer against the kernel's nesting count (core's
// evalstack.go). Every word that runs a body for itself — `do`, an `error`
// handler, a `=>` callback, a `case` predicate — nests a run a level when a
// function calls itself from inside the body, and so does a call that
// crosses into a module. Past the limit the next is refused with
// evaluation_limit: where a function calling itself inside `do` grew the
// host's stack until the process was gone (NUR528), and one calling itself
// from a `=>` callback ran it out of memory first.
//
// Each program recurses to the depth it is given, so the same source is the
// positive case (a depth that fits) and the negative one (a depth that does
// not), under a limit small enough to reach in a test.

const nestingTestLimit = 60

// nestingRun runs src on a fresh interpreter that may hold `limit` runs at
// once, and checks the count is back at nothing afterwards.
func nestingRun(t *testing.T, limit int, src string) ([]native.Value, error) {
	t.Helper()
	a, err := lang.New()
	if err != nil {
		t.Fatalf("lang.New: %v", err)
	}
	a.NativeRegistry().SetRunDepthLimit(limit)
	out, err := a.RunInterpValues(src)
	if stack, runs := a.NativeRegistry().EvalNesting(); stack != 0 || runs != 0 {
		t.Fatalf("%q: the count holds %d bytes in %d runs after the run", src, stack, runs)
	}
	return out, err
}

func rendered(vals []native.Value) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = v.String()
	}
	return strings.Join(parts, " ")
}

// wantBareRefusal asserts err is the refusal itself, placed in the source.
func wantBareRefusal(t *testing.T, what string, err error) {
	t.Helper()
	be, ok := err.(*core.BoruError)
	if !ok {
		t.Fatalf("%s: err = %T %v, want the refusal, unwrapped", what, err, err)
	}
	if be.Code != "evaluation_limit" || !strings.Contains(be.Detail, "nested too deeply") {
		t.Fatalf("%s: [%s] %s, want evaluation_limit / nested too deeply", what, be.Code, be.Detail)
	}
	if be.Row != 1 || be.Col == 0 {
		t.Errorf("%s: refusal at %d:%d, want a position on line 1", what, be.Row, be.Col)
	}
}

// wantTrappedRefusal asserts out is the one Error value a trapped refusal
// becomes.
func wantTrappedRefusal(t *testing.T, what string, out []native.Value, err error) {
	t.Helper()
	if err != nil || len(out) != 1 || !core.IsError(out[0]) {
		t.Fatalf("%s: want one trapped Error value, got %s / %v", what, rendered(out), err)
	}
	info, _ := core.AsError(out[0])
	if info.Code != "evaluation_limit" || !strings.Contains(info.Message, "nested too deeply") {
		t.Fatalf("%s: trapped [%s] %s, want evaluation_limit / nested too deeply", what, info.Code, info.Message)
	}
}

func TestBodyRecursionIsRefusedAsOneError(t *testing.T) {
	cases := []struct {
		name, src, shallow string
	}{
		{"a filter callback",
			`def f fn [[n:Integer][Any][ if (n gt 0) [ filter ([p:Any] => [ (f (n sub 1)) drop true ]) [1] ] [ [] ] ]] f %d`,
			`[1]`},
		{"an each callback over a map",
			`def f fn [[n:Integer][Any][ if (n gt 0) [ each ([kv:Any] => [ f (n sub 1) ]) {a:1} ] [ 0 ] ]] f %d`,
			`{a:{a:{a:{a:{a:0}}}}}`},
		{"a walk callback",
			`import "boru:struct-util" def f fn [[n:Integer][Any][ if (n gt 0) [ StructUtil.walk {mode: "depth"} {} (m:Any => [ (f (n sub 1)) drop ]) ] [ 0 ] ]] f %d`,
			`{}`},
		{"an error handler",
			`def f fn [[n:Integer][Any][ if (n gt 0) [ do [ raise 'x' ] error [ drop f (n sub 1) ] ] [ 0 ] ]] f %d`,
			`0`},
		{"a case predicate",
			`def f fn [[n:Integer][Any][ if (n gt 0) [ case n [ [ (f (n sub 1)) drop true ] 'y' 'z' ] ] [ 0 ] ]] f %d`,
			`'y'`},
		// Out to a module's function and back in through the function it
		// was handed: two registries, one recursion, one count.
		{"a call through a module and back",
			`import module [ def relay fn [[g:Function n:Integer][Any][ g n ]] export "M" {relay: relay/v} ] end def f fn [[n:Integer][Any][ if (n gt 0) [ M.relay f/v (n sub 1) ] [ 0 ] ]] f %d`,
			`0`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := nestingRun(t, nestingTestLimit, fmt.Sprintf(c.src, 5))
			if err != nil || rendered(out) != c.shallow {
				t.Fatalf("five levels: %s / %v, want %s", rendered(out), err, c.shallow)
			}
			_, err = nestingRun(t, nestingTestLimit, fmt.Sprintf(c.src, 200))
			wantBareRefusal(t, "two hundred levels", err)
		})
	}

	// What the refusal sheds on its way out is the attribution a word gives
	// the error of ITS body — and an ordinary error keeps that.
	_, err := nestingRun(t, nestingTestLimit, `filter ([p:Any] => [ raise 'boom' ]) [1]`)
	if err == nil || !strings.Contains(err.Error(), "filter: callback error: ") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("an ordinary callback error lost its attribution: %v", err)
	}
}

func TestTrappedRefusalIsAnErrorValue(t *testing.T) {
	// `do` traps what its body raises: the refusal at the bottom comes back
	// up as an Error value — the program of NUR528 ends, with an answer.
	cases := []struct {
		name, src, shallow string
	}{
		{"do",
			`def f fn [[n:Integer][Any][ if (n gt 0) [ do [ f (n sub 1) ] ] [ 0 ] ]] f %d`, `0`},
		// A module's function nests on the module's registry, which counts
		// where its caller counts…
		{"do, inside a module's function",
			`import module [ def deep fn [[n:Integer][Any][ if (n gt 0) [ do [ deep (n sub 1) ] ] [ 0 ] ]] export "M" {deep: deep/v} ] end M.deep %d`, `0`},
		// …and so does its body while it is imported…
		{"do, in a module's body",
			`import module [ def f fn [[n:Integer][Any][ if (n gt 0) [ do [ f (n sub 1) ] ] [ 0 ] ]] export "M" {v: (f %d)} ] end M.v`, `0`},
		// …and a sub-engine's program.
		{"do, in a sandbox",
			`import "boru:vm" Vm.run "def f fn [[n:Integer][Any][ if (n gt 0) [ do [ f (n sub 1) ] ] [ 0 ] ]] f %d"`, `0`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := nestingRun(t, nestingTestLimit, fmt.Sprintf(c.src, 5))
			if err != nil || rendered(out) != c.shallow {
				t.Fatalf("five levels: %s / %v, want %s", rendered(out), err, c.shallow)
			}
			out, err = nestingRun(t, nestingTestLimit, fmt.Sprintf(c.src, 200))
			wantTrappedRefusal(t, "two hundred levels", out, err)
		})
	}
}

func TestNestingThatIsNoRun(t *testing.T) {
	// A literal, an interpolation hole and an argument group are stepped
	// where they stand: they nest no run, so the run count does not see
	// them however deep they go…
	cases := []struct {
		name, src string
		check     func(string) bool
	}{
		{"a literal",
			`def f fn [[n:Integer][Any][ if (n gt 0) [ [ (f (n sub 1)) ] ] [ 0 ] ]] f 200`,
			func(s string) bool { return strings.HasPrefix(s, "[[[[") && strings.Count(s, "[") == 200 }},
		{"an interpolation",
			"def f fn [[n:Integer][Any][ if (n gt 0) [ `${f (n sub 1)}` ] [ 0 ] ]] f 200",
			func(s string) bool { return s == `'0'` }},
		{"an argument group",
			`def f fn [[n:Integer][Any][ if (n gt 0) [ 1 add (f (n sub 1)) ] [ 0 ] ]] f 200`,
			func(s string) bool { return s == `200` }},
	}
	for _, c := range cases {
		out, err := nestingRun(t, nestingTestLimit, c.src)
		if err != nil || !c.check(rendered(out)) {
			t.Errorf("%s, two hundred deep under a limit of %d runs: %.80s / %v", c.name, nestingTestLimit, rendered(out), err)
		}
	}

	// …and the stack they do hold is the other limit's to count: the same
	// literal recursion, under a stack limit a dozen levels fill.
	run := func(n int) ([]native.Value, error) {
		a, err := lang.New()
		if err != nil {
			t.Fatalf("lang.New: %v", err)
		}
		a.NativeRegistry().SetEvalStackLimit(64 << 10)
		return a.RunInterpValues(fmt.Sprintf(`def f fn [[n:Integer][Any][ if (n gt 0) [ [ (f (n sub 1)) ] ] [ 0 ] ]] f %d`, n))
	}
	if out, err := run(3); err != nil || rendered(out) != `[[[0]]]` {
		t.Fatalf("three literals deep under a 64 KiB stack limit: %s / %v", rendered(out), err)
	}
	_, err := run(200)
	wantBareRefusal(t, "two hundred literals deep under a 64 KiB stack limit", err)
}

func TestSubEnginesCountWithTheirCaller(t *testing.T) {
	// Vm.check analyses a program in a sub-engine, and the analysis runs a
	// literal's elements in a run of their own: twelve literals deep is
	// refused under a caller's limit of five runs, and fits under two
	// hundred.
	check := `import "boru:vm" (Vm.check "[[[[[[[[[[[[ 1 add 2 ]]]]]]]]]]]]") dot ok`
	if out, err := nestingRun(t, 5, check); err != nil || rendered(out) != `false` {
		t.Fatalf("Vm.check under a limit of five runs: %s / %v, want false", rendered(out), err)
	}
	if out, err := nestingRun(t, 200, check); err != nil || rendered(out) != `true` {
		t.Fatalf("Vm.check under a limit of two hundred runs: %s / %v, want true", rendered(out), err)
	}

	// Debug.disasm records its body on a registry of its own, in one run
	// beside the caller's.
	disasm := `import "boru:debug" Debug.disasm [ 1 add 2 ]`
	if out, err := nestingRun(t, 2, disasm); err != nil || rendered(out) != `'1 2 add'` {
		t.Fatalf("Debug.disasm under a limit of two runs: %s / %v", rendered(out), err)
	}
	_, err := nestingRun(t, 1, disasm)
	if err == nil || !strings.Contains(err.Error(), "Debug.disasm") || !strings.Contains(err.Error(), "nested too deeply") {
		t.Fatalf("Debug.disasm under a limit of one run: %v, want it refused", err)
	}
}

// sandboxDive is a program that runs itself in a sandbox `depth` times over
// and answers 7 from the innermost: `d` holds the program's text from the
// import on, and each level hands the next that text with one level fewer.
func sandboxDive(depth int) string {
	body := `import "boru:vm" { scopes: { engine: { words: { default: "allow" } } modules: { words: { default: "allow" } } } } ` +
		"(if (n gt 0) [ `def n ${n sub 1} def d ${canon d} ${d}` ] [ \"7\" ]) Vm.run-with"
	return fmt.Sprintf("def n %d def d '%s' %s", depth, body, body)
}

// importChain runs `import "./m0.boru" M0.a` over files m0 … m<depth>, each
// importing the next, under a limit of nestingTestLimit runs; with cycle,
// the last file imports the first instead of ending the chain.
func importChain(t *testing.T, depth int, cycle bool) ([]native.Value, error) {
	t.Helper()
	mem := capabilities.NewMem()
	for i := 0; i <= depth; i++ {
		next := fmt.Sprintf("import \"./m%d.boru\"\n", i+1)
		if i == depth {
			next = ""
			if cycle {
				next = "import \"./m0.boru\"\n"
			}
		}
		// The model keys a file by its resolved, OS-native path.
		mem.Files[filepath.Clean(fmt.Sprintf("m%d.boru", i))] = []byte(fmt.Sprintf("%sexport \"M%d\" { a: %d }\n", next, i, i))
	}
	a, err := lang.New()
	if err != nil {
		t.Fatalf("lang.New: %v", err)
	}
	a.SetFileOps(mem)
	a.NativeRegistry().SetRunDepthLimit(nestingTestLimit)
	out, err := a.RunInterpValues(`import "./m0.boru" M0.a`)
	if stack, runs := a.NativeRegistry().EvalNesting(); stack != 0 || runs != 0 {
		t.Fatalf("the count holds %d bytes in %d runs after the run", stack, runs)
	}
	return out, err
}

func TestRegistriesNestedWithoutEndAreRefused(t *testing.T) {
	// A sandbox and a file module each run on a registry of their own, one
	// run a level, counted with the caller's: nested past the limit, the
	// next is refused — as the one error, whatever each level's word would
	// have put before it. Nothing else stops either today, and at the
	// count's default the refusal is gigabytes away (NUR536, NUR537: each
	// wants a bound of its own); the limit here is one a test reaches.
	t.Run("a sandbox that runs itself", func(t *testing.T) {
		out, err := nestingRun(t, nestingTestLimit, sandboxDive(5))
		if err != nil || rendered(out) != `7` {
			t.Fatalf("five sandboxes deep: %s / %v, want 7", rendered(out), err)
		}
		_, err = nestingRun(t, nestingTestLimit, sandboxDive(200))
		wantBareRefusal(t, "two hundred sandboxes deep", err)
	})

	t.Run("a file that imports the next", func(t *testing.T) {
		out, err := importChain(t, 5, false)
		if err != nil || rendered(out) != `0` {
			t.Fatalf("a chain of five imports: %s / %v, want 0", rendered(out), err)
		}
		_, err = importChain(t, 200, false)
		wantBareRefusal(t, "a chain of two hundred imports", err)
	})

	t.Run("files that import each other", func(t *testing.T) {
		// One file that imports itself, and five in a ring.
		for _, ring := range []int{0, 4} {
			_, err := importChain(t, ring, true)
			wantBareRefusal(t, fmt.Sprintf("a ring of %d files", ring+1), err)
		}
	})
}
