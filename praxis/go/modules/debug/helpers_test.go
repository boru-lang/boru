package debug

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/output"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// bare is a registry of the language as far as these tests need it,
// installed as a host installs it: the kernel's words, basic's with
// content's kinds, pure's (import among them) and praxis's print, and the
// sugars bound to their words. It writes and reads nothing of the
// process's. It is not yet ready to run: it has no parser, it is not
// marked ready and it has no root context — what a host lends
// Debug.disasm, which readies it (disasmRegistry).
func bare() (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	r.Output, r.ErrOutput, r.Input = io.Discard, io.Discard, strings.NewReader("")
	for _, install := range []func(*core.Registry) error{
		basic.Register, content.Install, pure.Register, output.InstallPrint,
	} {
		if err := install(r); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// language is bare, readied to run a program: the parser, marked ready,
// and its root context.
func language() (*core.Registry, error) {
	r, err := bare()
	if err != nil {
		return nil, err
	}
	r.SetParseFunc(parser.Parse)
	r.MarkReady()
	if err := r.Err(); err != nil {
		return nil, err
	}
	r.InitRootContext()
	return r, nil
}

// testModuleNames is what the test host says the language's native
// modules are (Debug.modules).
var testModuleNames = []string{"debug", "math-util"}

// forAnyParent is build as a Host's NewRegistry, for a test host whose
// registry is the same whichever registry runs the word: these hosts'
// programs hold no policy and reach nothing outside the run.
func forAnyParent(build func() (*core.Registry, error)) func(*core.Registry) (*core.Registry, error) {
	return func(*core.Registry) (*core.Registry, error) { return build() }
}

// host is a Host that lends both of its inputs: the module names
// (testModuleNames) and, for Debug.disasm, a registry built by bare.
func host() Host {
	return Host{
		ModuleNames: func() []string { return append([]string(nil), testModuleNames...) },
		NewRegistry: forAnyParent(bare),
	}
}

// languageOn is a registry of the language for t, offering boru:debug on h
// and boru:math-util to `import`.
func languageOn(t *testing.T, h Host) *core.Registry {
	t.Helper()
	r, err := language()
	if err != nil {
		t.Fatal(err)
	}
	r.Modules.Resolver = pure.NativeResolver(Module(h), puremods.MathUtil())
	return r
}

// newLanguage is languageOn the test host.
func newLanguage(t *testing.T) *core.Registry {
	t.Helper()
	return languageOn(t, host())
}

// bindExports builds m on r and binds each namespace it exports as a def
// of r, as a host installs a module's exports for a program that does not
// import it (the language's InstallDebugExports).
func bindExports(t *testing.T, r *core.Registry, m pure.NativeModule) {
	t.Helper()
	desc, err := m.Resolve(r)
	if err != nil {
		t.Fatal(err)
	}
	for name, exports := range desc.Exports {
		r.Defs.Push(name, core.NewMap(exports))
	}
}

// debugRegistry is a language with Debug bound on the test host and its
// output captured into the returned buffer, so that what the printing and
// tracing words write can be read back.
func debugRegistry(t *testing.T) (*core.Registry, *bytes.Buffer) {
	t.Helper()
	r := newLanguage(t)
	var buf bytes.Buffer
	r.Output = &buf
	bindExports(t, r, Module(host()))
	return r, &buf
}

// run parses src and runs it on r, answering the result stack and the
// run's error.
func run(t *testing.T, r *core.Registry, src string) ([]core.Value, error) {
	t.Helper()
	program, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	return core.NewTop(r).Run(program)
}

// runDebug is run, an error failing the test.
func runDebug(t *testing.T, r *core.Registry, src string) []core.Value {
	t.Helper()
	result, err := run(t, r, src)
	if err != nil {
		t.Fatalf("run error for %q: %v", src, err)
	}
	return result
}

// runDebugErr is run's error.
func runDebugErr(t *testing.T, r *core.Registry, src string) error {
	t.Helper()
	_, err := run(t, r, src)
	return err
}

// topInt is the Integer on top of res.
func topInt(t *testing.T, res []core.Value) int64 {
	t.Helper()
	if len(res) == 0 {
		t.Fatal("empty result, wanted an integer")
	}
	n, err := core.AsInteger(res[len(res)-1])
	if err != nil {
		t.Fatalf("top of stack not an integer: %v", err)
	}
	return n
}

// nativeNamed is the native the module builds on the test host under its
// internal name (debug-tap, debug-run-stepped, ...).
func nativeNamed(t *testing.T, name string) core.NativeFunc {
	t.Helper()
	for _, n := range natives(host()) {
		if n.Name == name {
			return n
		}
	}
	t.Fatalf("native %q not found", name)
	return core.NativeFunc{}
}

// callHandler calls the Go handler of n's signature idx with args on r,
// as dispatch would once the arguments matched, failing the test where the
// handler panics.
func callHandler(t *testing.T, n core.NativeFunc, idx int, r *core.Registry, args ...core.Value) ([]core.Value, error) {
	t.Helper()
	var out []core.Value
	var err error
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				t.Fatalf("%s sig %d panicked: %v", n.Name, idx, rec)
			}
		}()
		h := n.Signatures[idx].DispatchHandler()
		if h == nil {
			t.Fatalf("%s sig %d has no Go handler", n.Name, idx)
		}
		out, err = h(args, nil, nil, r)
	}()
	return out, err
}

// eachRow calls row with each data row of the .tsv file at path: its line
// number, its input and its expected column.
func eachRow(t *testing.T, path string, row func(line int, input, expected string)) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for line := 1; scanner.Scan(); line++ {
		text := strings.TrimRight(scanner.Text(), " \t")
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		input, rest, ok := strings.Cut(text, "\t")
		if !ok {
			t.Errorf("%s:%d: a row is input<TAB>expected, got %q", path, line, text)
			continue
		}
		expected, _, _ := strings.Cut(rest, "\t")
		row(line, strings.TrimSpace(input), strings.TrimSpace(expected))
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
}

// runRow runs input on a language of its own (newLanguage), in check mode
// when check is set.
func runRow(t *testing.T, input string, check bool) ([]core.Value, error) {
	t.Helper()
	program, err := parser.Parse(input)
	if err != nil {
		return nil, err
	}
	r := newLanguage(t)
	if check {
		defer r.Check.Begin()()
	}
	return core.NewTop(r).Run(program)
}

// rowPasses reports whether a row's outcome is the one its expected
// column states.
func rowPasses(out []core.Value, err error, expected string) bool {
	if want, ok := strings.CutPrefix(expected, "ERROR:"); ok {
		return err != nil && strings.Contains(err.Error(), want)
	}
	return err == nil && core.Canon(out) == expected
}

// outcome is a row's outcome as its expected column would state it.
func outcome(out []core.Value, err error) string {
	if err != nil {
		return "ERROR:" + err.Error()
	}
	return core.Canon(out)
}
