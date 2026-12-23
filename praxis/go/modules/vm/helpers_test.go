package vm

import (
	"bufio"
	"io"
	"os"
	"strings"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/output"
	"github.com/boru-lang/boru/praxis/go/policy"
	pure "github.com/boru-lang/boru/pure/go"
)

// bare is a registry of the language as far as these tests need it, under
// pol (nil for none), installed first as a host installs it: the kernel's
// words, basic's with content's kinds, pure's (import among them) and
// praxis's print, and the sugars bound to their words. It writes and reads
// nothing of the process's. It is not yet ready to run: it has no parser,
// it is not marked ready and it has no root context — what boru:vm gives a
// sandbox's registry, which is why the test host lends this.
func bare(pol policy.Policy) (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	r.Output, r.ErrOutput, r.Input = io.Discard, io.Discard, strings.NewReader("")
	if pol != nil {
		praxis.SetHostPolicy(r, pol)
	}
	for _, install := range []func(*core.Registry) error{
		basic.Register, content.Install, pure.Register, output.InstallPrint,
	} {
		if err := install(r); err != nil {
			return nil, err
		}
	}
	for kind, word := range map[core.SugarKind]string{
		core.SugarUsurp: "usurp", core.SugarStackArgs: "stack-args",
		core.SugarForwardArgs: "forward-args", core.SugarForceArity: "force-arity",
		core.SugarLambda: "afn", core.SugarGenHead: "gen",
		core.SugarGenApply: "of", core.SugarGenDefault: "default",
	} {
		r.BindSugarWord(kind, word)
	}
	return r, nil
}

// language is bare, readied to run a program: the parser, marked ready,
// and its root context.
func language(pol policy.Policy) (*core.Registry, error) {
	r, err := bare(pol)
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

// hostWith lends a sandbox built by bare under the sandbox's policy, each
// extra install run on it, and offering boru:vm itself to `import`, so
// that a sandbox can run a program that runs a sandbox.
func hostWith(extra ...func(*core.Registry) error) Host {
	var h Host
	h.Sandbox = func(pol policy.Policy) (*core.Registry, error) {
		r, err := bare(pol)
		if err != nil {
			return nil, err
		}
		for _, install := range extra {
			if err := install(r); err != nil {
				return nil, err
			}
		}
		r.Modules.Resolver = pure.NativeResolver(Module(h))
		return r, nil
	}
	return h
}

// host is hostWith nothing extra.
func host() Host { return hostWith() }

// languageUnder is a registry of the language for t under pol, offering
// boru:vm on h to `import`.
func languageUnder(t *testing.T, h Host, pol policy.Policy) *core.Registry {
	t.Helper()
	r, err := language(pol)
	if err != nil {
		t.Fatal(err)
	}
	r.Modules.Resolver = pure.NativeResolver(Module(h))
	return r
}

// newLanguage is languageUnder with no policy, on host.
func newLanguage(t *testing.T) *core.Registry {
	t.Helper()
	return languageUnder(t, host(), nil)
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

// answers runs src on r and fails the test unless it answers want, the
// result stack in canonical form.
func answers(t *testing.T, r *core.Registry, src, want string) {
	t.Helper()
	out, err := run(t, r, src)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	if got := core.Canon(out); got != want {
		t.Errorf("%s: answered %s, want %s", src, got, want)
	}
}

// refuses runs src on r and fails the test unless the run's error holds
// want; it answers the error.
func refuses(t *testing.T, r *core.Registry, src, want string) error {
	t.Helper()
	out, err := run(t, r, src)
	if err == nil {
		t.Fatalf("%s: answered %s, want an error holding %q", src, core.Canon(out), want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("%s: %v, want an error holding %q", src, err, want)
	}
	return err
}

// loadPolicy is the inline policy src, a failure failing the test.
func loadPolicy(t *testing.T, src string) policy.Policy {
	t.Helper()
	p, err := policy.LoadInline(src)
	if err != nil {
		t.Fatalf("policy.LoadInline: %v", err)
	}
	return p
}

// selfMap is a flex map that holds itself under "self".
func selfMap() core.Value {
	om := core.NewOrderedMap()
	self := core.NewFlexMap(om)
	om.Set("self", self)
	return self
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
