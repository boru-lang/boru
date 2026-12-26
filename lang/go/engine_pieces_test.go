package lang

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
	"github.com/boru-lang/boru/lang/go/modules"
	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/praxis/go/policy"
	udk "github.com/voxgig/udk/go"
)

// The language as a host engine takes it (Sets, Grant, Modules), and New
// built from them: one way a registry of the language's is made, so what a
// host builds itself is what New builds.

// census lists r's words with the number of signatures each holds.
func census(r *native.Registry) string {
	names := r.Defs.Names()
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		if fn := r.Lookup(name); fn != nil {
			fmt.Fprintf(&b, "%s %d\n", name, len(fn.Signatures))
		}
	}
	return b.String()
}

// pieces builds a host engine from the language's three pieces, with
// what o adds, on a file system in memory.
func pieces(t *testing.T, files map[string]string, o host.Options) *host.Engine {
	t.Helper()
	mem := NewMemFileOps()
	for name, text := range files {
		mem.Files[name] = []byte(text)
	}
	o.Install = Sets()
	o.Grant = []host.Set{Grant(nil), func(r *native.Registry) error {
		native.SetHostFileOps(r, mem)
		return nil
	}}
	o.Modules = Modules
	e, err := host.New(o)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// double declares the host word `double` on e.
func double(t *testing.T, e *host.Engine) {
	t.Helper()
	err := e.Command("double", host.Args(core.TInteger).Returns(core.TInteger), func(c *host.Call) error {
		n, err := core.AsInteger(c.Arg(0))
		if err != nil {
			return err
		}
		c.Return(core.NewInteger(n * 2))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// An engine a host builds from the three pieces has the language New has:
// the same words with the same signatures, the same modules behind the
// same policy, and a word registered later noted for `describe`.
func TestThePiecesBuildTheLanguageNewBuilds(t *testing.T) {
	b, err := New()
	if err != nil {
		t.Fatal(err)
	}
	e := pieces(t, nil, host.Options{})
	if want, got := census(b.NativeRegistry()), census(e.Registry()); got != want {
		t.Fatalf("the engine's words are not New's:\nNew:\n%s\nthe engine:\n%s", want, got)
	}
	if !host.Built(b.NativeRegistry()) {
		t.Error("New's registry is not an engine's")
	}

	ctx := context.Background()
	for _, src := range []string{
		`import "boru:math-util"  MathUtil.clamp 5 1 3`, // a module written in Go
		`import "boru:test"  7`,                         // a module written in boru
	} {
		want, err := b.RunInterpValues(src)
		if err != nil {
			t.Fatalf("New: %s: %v", src, err)
		}
		got, err := e.Eval(ctx, src)
		if err != nil {
			t.Fatalf("the engine: %s: %v", src, err)
		}
		if native.Canon(got) != native.Canon(want) {
			t.Errorf("%s: the engine gave %s, New %s", src, native.Canon(got), native.Canon(want))
		}
	}
	for name, run := range map[string]func(string) error{
		"New":        func(src string) error { _, err := b.RunInterpValues(src); return err },
		"the engine": func(src string) error { _, err := e.Eval(ctx, src); return err },
	} {
		if err := run(`import "boru:no-such-module"`); err == nil || !strings.Contains(err.Error(), "unknown native module") {
			t.Errorf("%s: a module the language has not: %v", name, err)
		}
	}

	// A word registered once the registry is ready is noted, so `describe`
	// shows its examples run on the live engine.
	double(t, e)
	if !e.Registry().IsHelpWord("double") {
		t.Fatal("the engine did not note a word its host declared")
	}
	var out bytes.Buffer
	e.Registry().Output = &out
	if _, err := e.Eval(ctx, `describe double`); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "double 2   ;# 4") {
		t.Errorf("describe shows no example run on the engine:\n%s", out.String())
	}
}

// Modules resolves behind the policy of the registry that imports, and
// Grant installs that policy: a profile that allows no import refuses one.
func TestThePiecesHoldAProgramToItsPolicy(t *testing.T) {
	p, err := policy.Load("compute")
	if err != nil {
		t.Fatal(err)
	}
	e, err := host.New(host.Options{Install: Sets(), Grant: []host.Set{Grant(p)}, Modules: Modules})
	if err != nil {
		t.Fatal(err)
	}
	if native.HostPolicy(e.Registry()) != p {
		t.Fatal("Grant did not install the policy")
	}
	_, err = e.Eval(context.Background(), `import "boru:io"`)
	var be *core.BoruError
	if !errors.As(err, &be) || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("an import the policy refuses: %v", err)
	}
	if _, err := Modules("io", e.Registry()); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("Modules under the policy: %v", err)
	}
	if _, err := e.Eval(context.Background(), `1 add 2`); err != nil {
		t.Errorf("the language itself under the policy: %v", err)
	}
}

// A host's own word reaches a module body: the engine builds the registry
// the body runs on, from the same sets, with the words the host declared —
// run or checked first.
func TestAHostsWordReachesAModuleBody(t *testing.T) {
	files := map[string]string{
		"lib.boru": "def twice-up fn [[n:Integer] [Integer] [(double n) add 1]]\nexport \"Lib\" {up: twice-up/v}\n",
	}
	for _, check := range []bool{false, true} {
		e := pieces(t, files, host.Options{Check: check})
		double(t, e)
		got, err := e.Eval(context.Background(), `import "./lib.boru"  Lib.up 4`)
		if err != nil {
			t.Fatalf("check %v: %v", check, err)
		}
		if native.Canon(got) != "9" {
			t.Errorf("check %v: the module's function gave %s, want 9", check, native.Canon(got))
		}
	}

	// The static check on the engine reads the whole language: a program
	// it refuses is not run.
	e := pieces(t, files, host.Options{Check: true})
	double(t, e)
	_, err := e.Eval(context.Background(), `import "./lib.boru"  Lib.up "four"`)
	if !errors.Is(err, host.ErrRefused) {
		t.Fatalf("a call the check refuses: %v", err)
	}
}

// New hands its limits to the engine, so a module body is under them as
// the program is: the per-scope step limit holds in a module's file and in
// a function it exports, and a body's registry has the tape's bounds.
func TestNewBoundsAModuleBodyAsItBoundsTheProgram(t *testing.T) {
	flat := strings.Repeat("1 drop ", 600) // 1200 steps in one scope
	files := map[string]string{
		"fn.boru":  "def spin fn [[] [Integer] [" + flat + "7]]\nexport \"Fn\" {spin: spin/v}\n",
		"top.boru": flat + "\nexport \"Top\" {x: 1}\n",
	}
	build := func(o Options) *Boru {
		t.Helper()
		b, err := New(o)
		if err != nil {
			t.Fatal(err)
		}
		mem := NewMemFileOps()
		for name, text := range files {
			mem.Files[name] = []byte(text)
		}
		b.SetFileOps(mem)
		return b
	}
	programs := []string{
		`import "./fn.boru"  Fn.spin`,
		`import "./top.boru"  Top.x`,
		flat + "7",
	}

	free := build(Options{})
	for _, src := range programs {
		if _, err := free.RunInterpValues(src); err != nil {
			t.Errorf("with no limit: %.40s…: %v", src, err)
		}
	}

	bound := build(Options{Steps: 1000})
	for _, src := range programs {
		_, err := bound.RunInterpValues(src)
		var be *core.BoruError
		if !errors.As(err, &be) || be.Code != "evaluation_limit" || !strings.Contains(err.Error(), "the step limit of 1000") {
			t.Errorf("under a limit of 1000 steps a scope: %.40s…: %v", src, err)
		}
	}

	tape := TapeOptions{InitialSize: 64, MaxGrows: 2, GrowthFactor: 3}
	taped := build(Options{Steps: 1000, Tape: tape})
	body, err := native.ModuleBody(taped.NativeRegistry())
	if err != nil {
		t.Fatal(err)
	}
	if body.TapeConfig != tape || body.StepLimit != 1000 {
		t.Errorf("a module body's registry: tape %+v, scope steps %d; want the instance's %+v and 1000",
			body.TapeConfig, body.StepLimit, tape)
	}
	if taped.NativeRegistry().TapeConfig != tape || taped.NativeRegistry().StepLimit != 1000 {
		t.Errorf("the program's registry: tape %+v, scope steps %d",
			taped.NativeRegistry().TapeConfig, taped.NativeRegistry().StepLimit)
	}
}

// New builds its engine on the process's own streams, with the language's
// warning hook: a warning of the kernel's is a line on the error stream of
// the registry that warned, the program's or a module body's.
func TestNewIsOnTheProcessStreamsAndHearsWarnings(t *testing.T) {
	b, err := New()
	if err != nil {
		t.Fatal(err)
	}
	r := b.NativeRegistry()
	if r.Input != os.Stdin || r.Output != os.Stdout || r.ErrOutput != os.Stderr {
		t.Errorf("the instance's streams are not the process's: in %v, out %v, err %v", r.Input, r.Output, r.ErrOutput)
	}
	body, err := native.ModuleBody(r)
	if err != nil {
		t.Fatal(err)
	}
	for name, reg := range map[string]*native.Registry{"the program's registry": r, "a module body's": body} {
		if reg.Warn == nil {
			t.Errorf("%s has no warning hook", name)
			continue
		}
		var errOut bytes.Buffer
		reg.ErrOutput = &errOut
		reg.Warn(reg, "the tape is nearly spent")
		if got, want := errOut.String(), "boru: warning: the tape is nearly spent\n"; got != want {
			t.Errorf("%s wrote %q for a warning, want %q", name, got, want)
		}
	}
}

// New points the API words at the directory of models it is given.
func TestNewPointsTheAPIWordsAtItsRegistry(t *testing.T) {
	b, err := New(Options{Registry: "apis"})
	if err != nil {
		t.Fatal(err)
	}
	mgr, ok := b.NativeRegistry().Manager.(*udk.UniversalManager)
	if !ok || mgr == nil {
		t.Fatalf("the instance has no SDK manager: %T", b.NativeRegistry().Manager)
	}
	if got := mgr.Options()["registry"]; got != "apis" {
		t.Errorf("the API words read their models from %v, want the directory given", got)
	}
}

// ownProcess is set for the run of this test binary that
// TestASourceLimitIsNotForTheLanguagesOwnModules starts for itself.
const ownProcess = "BORU_LANG_TEST_OWN_PROCESS"

// An engine's limit on the size of a source is for what a program hands
// it, and not for the language's own text (NUR573): every module the
// language offers is imported under a limit that five of them are past —
// boru:cli, boru:repl, boru:sift, boru:test and boru:vault-tui are written
// in boru, in bodies of thousands of bytes — by the engine that has the
// limit, by one built after it that has none, and by New after both,
// while a source of the program's past the limit is refused.
//
// A module's body is parsed once for the process, so only a process whose
// first import of each module is the limited engine's shows which parser
// reads it: the test runs in a process of its own.
func TestASourceLimitIsNotForTheLanguagesOwnModules(t *testing.T) {
	if os.Getenv(ownProcess) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1")
		cmd.Env = append(os.Environ(), ownProcess+"=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("in a process of its own: %v\n%s", err, out)
		}
		return
	}
	const limit = 64
	ctx := context.Background()
	names := modules.Names()
	if len(names) == 0 {
		t.Fatal("the language offers no module")
	}
	limited := pieces(t, nil, host.Options{Limits: host.Limits{SourceBytes: limit}})
	free := pieces(t, nil, host.Options{})
	b, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		src := `import "boru:` + name + `"`
		if _, err := limited.Eval(ctx, src); err != nil {
			t.Errorf("under a source limit of %d bytes: %s: %v", limit, src, err)
		}
		if _, err := free.Eval(ctx, src); err != nil {
			t.Errorf("with no limit, after the engine that has one: %s: %v", src, err)
		}
		if _, err := b.Run(src); err != nil {
			t.Errorf("New, after the engine that has a limit: %s: %v", src, err)
		}
	}
	var refused *core.BoruError
	if _, err := limited.Eval(ctx, strings.Repeat("1 ", limit)); !errors.As(err, &refused) || refused.Code != "evaluation_limit" {
		t.Errorf("a program's source past the limit: %v, want evaluation_limit", err)
	}
}
