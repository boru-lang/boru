package repl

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
	"github.com/boru-lang/boru/praxis/go/bodymod"
	netmod "github.com/boru-lang/boru/praxis/go/modules/net"
	vmmod "github.com/boru-lang/boru/praxis/go/modules/vm"
	"github.com/boru-lang/boru/praxis/go/output"
	"github.com/boru-lang/boru/praxis/go/policy"
	"github.com/boru-lang/boru/praxis/go/process"
	pure "github.com/boru-lang/boru/pure/go"
)

// languageUnder is a registry of the language as far as boru:repl's body
// and these tests need it, under pol (nil for none), installed first as a
// host installs it: the kernel's words, basic's with content's kinds,
// pure's (the module words among them), praxis's print and the process,
// service and patrun words a server runs with (praxis/go/process), the
// sugars bound to their words, and the parser. It writes and reads nothing
// of the process's.
func languageUnder(pol policy.Policy) (*core.Registry, error) {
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
		process.InstallPatrun, process.InstallProcess, process.InstallService,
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
	r.SetParseFunc(parser.Parse)
	r.MarkReady()
	if err := r.Err(); err != nil {
		return nil, err
	}
	r.InitRootContext()
	return r, nil
}

// language is languageUnder no policy.
func language() (*core.Registry, error) { return languageUnder(nil) }

// host lends language to the module's home.
func host() bodymod.Host {
	return bodymod.Host{NewRegistry: language}
}

// vmHost lends boru:vm, which the body imports, a sandbox of the language
// under the sandbox's policy.
var vmHost = vmmod.Host{Sandbox: languageUnder}

// newParent is a program's registry of the language, offering boru:repl
// on h and the modules its body imports, boru:net and boru:vm.
func newParent(t *testing.T, h bodymod.Host) *core.Registry {
	t.Helper()
	r, err := language()
	if err != nil {
		t.Fatal(err)
	}
	r.Modules.Resolver = pure.NativeResolver(Module(h), netmod.Module(), vmmod.Module(vmHost))
	return r
}

// runSteps runs each step in turn on one engine over a new parent,
// answering the last step's stack or the first error.
func runSteps(t *testing.T, steps ...string) ([]core.Value, error) {
	t.Helper()
	engine := core.NewTop(newParent(t, host()))
	var out []core.Value
	for _, step := range steps {
		program, err := parser.Parse(step)
		if err != nil {
			return nil, err
		}
		if out, err = engine.Run(program); err != nil {
			return nil, err
		}
	}
	return out, nil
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
