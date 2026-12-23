package describe

import (
	"bytes"
	"io"
	"strings"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/loader"
	iomod "github.com/boru-lang/boru/praxis/go/modules/io"
	"github.com/boru-lang/boru/praxis/go/output"
	format "github.com/boru-lang/boru/pure/format/go"
	pure "github.com/boru-lang/boru/pure/go"
	"github.com/boru-lang/boru/pure/go/modules"
)

// buildRegistry is a registry built as a host builds one for a program, as
// far as describe reads it: the kernel's words, basic's with content's
// kinds, pure's (the module words among them), praxis's print and this
// package's help and describe; the format registry's defaults and the
// extensions that name them; the parser; file access through ops; pure's
// native modules offered by name (boru:math-util, boru:type-util, …); and
// the loader, whose module bodies run on a registry built the same way with
// no file access of its own (a body takes its importer's). It writes and
// reads nothing of the process's.
func buildRegistry(ops capabilities.FileOps) (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	r.Output, r.ErrOutput, r.Input = io.Discard, io.Discard, strings.NewReader("")
	praxis.SetHostFileOps(r, ops)
	iomod.SetHostFormats(r, format.DefaultFormats())
	iomod.SetHostExtensions(r, format.DefaultExtensions())
	for _, install := range []func(*core.Registry) error{
		basic.Register, content.Install, pure.Register, output.InstallPrint, Install,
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
	r.Modules.Resolver = pure.NativeResolver(modules.All()...)
	loader.Install(r, loader.Host{NewRegistry: func() (*core.Registry, error) {
		return buildRegistry(praxis.NotInstalledFileOps{})
	}})
	r.MarkReady()
	if err := r.Err(); err != nil {
		return nil, err
	}
	r.InitRootContext()
	return r, nil
}

// newRegistry is buildRegistry with file access through ops; a failure
// fails the test.
func newRegistry(t *testing.T, ops capabilities.FileOps) *core.Registry {
	t.Helper()
	r, err := buildRegistry(ops)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// reg is newRegistry with no file access.
func reg(t *testing.T) *core.Registry {
	t.Helper()
	return newRegistry(t, praxis.NotInstalledFileOps{})
}

// memRegistry is newRegistry whose file access is an in-memory file system
// with its working directory at /proj, holding files.
func memRegistry(t *testing.T, files map[string]string) *core.Registry {
	t.Helper()
	mem := capabilities.NewMem()
	mem.Cwd = "/proj"
	for path, body := range files {
		if err := mem.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return newRegistry(t, mem)
}

// runSrc parses src and runs it on r, answering the result stack and the
// parse's or the run's error.
func runSrc(r *core.Registry, src string) ([]core.Value, error) {
	toks, err := parser.Parse(src)
	if err != nil {
		return nil, err
	}
	r.Source = src
	e := core.NewTop(r)
	e.SetSource(src)
	return e.Run(toks)
}

// run runs src on r as runSrc does, answering the result stack in
// canonical form, what the run wrote to r's Output, and the error.
func run(r *core.Registry, src string) (string, string, error) {
	var out bytes.Buffer
	saved := r.Output
	r.Output = &out
	defer func() { r.Output = saved }()
	res, err := runSrc(r, src)
	return core.Canon(res), out.String(), err
}

// described is what Name writes for name on r.
func described(r *core.Registry, name string) string {
	var b strings.Builder
	Name(r, &b, name)
	return b.String()
}
