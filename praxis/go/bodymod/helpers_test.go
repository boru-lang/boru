package bodymod

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/output"
	pure "github.com/boru-lang/boru/pure/go"
)

// language is a registry of the language as far as these tests need it:
// the kernel's words, basic's with content's kinds, pure's (the module
// words among them) and praxis's print, the sugars bound to their words,
// and the parser. It writes and reads nothing of the process's.
func language() (*core.Registry, error) {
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
	// The surface sugars lower to the words the language binds them to
	// (lang/go/native/register.go's bindSugarWords); mini's word is
	// boru:minilang's, which this registry has not got.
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

// lent is what testHost records of the language it lends: the homes it
// built and the registries its Install was given.
type lent struct {
	homes     []*core.Registry
	installed []*core.Registry
}

// testHost lends language, records what it built and installed in the
// lent it answers, and names inherited as the slots a home inherits.
func testHost(inherited ...string) (Host, *lent) {
	l := &lent{}
	return Host{
		NewRegistry: func() (*core.Registry, error) {
			r, err := language()
			if err == nil {
				l.homes = append(l.homes, r)
			}
			return r, err
		},
		Install:   func(r *core.Registry) { l.installed = append(l.installed, r) },
		Inherited: func() []string { return inherited },
	}, l
}

// failingHost lends no language: its NewRegistry fails with errNoHome.
var errNoHome = errors.New("no home today")

func failingHost() Host {
	return Host{NewRegistry: func() (*core.Registry, error) { return nil, errNoHome }}
}

// native is m as a native module of the language built on h, for a
// resolver to offer.
func native(m *Module, h Host) pure.NativeModule {
	return pure.NativeModule{
		Name:  m.Name,
		Build: func(parent *core.Registry) (core.ModuleDesc, error) { return m.Build(h, parent) },
	}
}

// newParent is a program's registry of the language, offering mods by
// name (`import "boru:<name>"`); a failure fails the test.
func newParent(t *testing.T, mods ...pure.NativeModule) *core.Registry {
	t.Helper()
	r, err := language()
	if err != nil {
		t.Fatal(err)
	}
	r.Modules.Resolver = pure.NativeResolver(mods...)
	return r
}

// run parses src and runs it on r, answering the result stack in canonical
// form, what the run wrote to r's Output, and the parse's or the run's
// error.
func run(r *core.Registry, src string) (string, string, error) {
	toks, err := parser.Parse(src)
	if err != nil {
		return "", "", err
	}
	var out bytes.Buffer
	saved := r.Output
	r.Output = &out
	defer func() { r.Output = saved }()
	res, err := core.NewTop(r).Run(toks)
	return core.Canon(res), out.String(), err
}

// mustRun is run, failing the test on an error, answering the result.
func mustRun(t *testing.T, r *core.Registry, src string) string {
	t.Helper()
	res, _, err := run(r, src)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	return res
}
