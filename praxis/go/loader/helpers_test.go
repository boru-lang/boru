package loader

import (
	"errors"
	"io"
	"strings"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	iomod "github.com/boru-lang/boru/praxis/go/modules/io"
	"github.com/boru-lang/boru/praxis/go/output"
	"github.com/boru-lang/boru/praxis/go/policy"
	format "github.com/boru-lang/boru/pure/format/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// newRegistry is a registry built as a host builds one for a program, as
// far as the loader reads it: the kernel's words, basic's with content's
// kinds, pure's (the module words among them) and praxis's print; the
// format registry's defaults and the extensions that name them; the
// parser; and file access through ops, under the policy pol when pol is
// not nil (installed first, as a host installs it, so the file access is
// wrapped by it). It writes and reads nothing of the process's. It has no
// loader: testHost and Install give it one.
func newRegistry(ops capabilities.FileOps, pol policy.Policy) (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	r.Output, r.ErrOutput, r.Input = io.Discard, io.Discard, strings.NewReader("")
	if pol != nil {
		praxis.SetHostPolicy(r, pol)
	}
	praxis.SetHostFileOps(r, ops)
	iomod.SetHostFormats(r, format.DefaultFormats())
	iomod.SetHostExtensions(r, format.DefaultExtensions())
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

// testHost is the Host these tests install: a module body runs on a
// registry newRegistry builds, with no file access and no policy of its
// own (newBody gives it its importer's), and inherits the slots inherited
// names, read for each body.
func testHost(inherited ...string) Host {
	return Host{
		NewRegistry: func() (*core.Registry, error) { return newRegistry(praxis.NotInstalledFileOps{}, nil) },
		Inherited:   func() []string { return inherited },
	}
}

// memRegistry is a registry with the loader (testHost) whose file access is
// an in-memory file system with its working directory at /proj, holding
// files; a failure fails the test.
func memRegistry(t *testing.T, files map[string]string) (*core.Registry, *capabilities.MemFileOps) {
	t.Helper()
	mem := capabilities.NewMem()
	mem.Cwd = "/proj"
	for path, body := range files {
		if err := mem.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := newRegistry(mem, nil)
	if err != nil {
		t.Fatal(err)
	}
	Install(r, testHost())
	return r, mem
}

// run parses src and runs it on r, answering the result stack in canonical
// form and the run's error.
func run(t *testing.T, r *core.Registry, src string) (string, error) {
	t.Helper()
	toks, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	out, err := core.NewTop(r).Run(toks)
	return core.Canon(out), err
}

// wantRun runs src on r and wants want, in canonical form.
func wantRun(t *testing.T, r *core.Registry, src, want string) {
	t.Helper()
	got, err := run(t, r, src)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	if got != want {
		t.Fatalf("%s = %s, want %s", src, got, want)
	}
}

// code is err's boru error code, "" for no error; an error that is not a
// *core.BoruError fails the test.
func code(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var be *core.BoruError
	if !errors.As(err, &be) {
		t.Fatalf("not a boru error: %T %v", err, err)
	}
	return be.Code
}

// loadPolicy loads the inline policy profile src, a failure failing the
// test.
func loadPolicy(t *testing.T, src string) policy.Policy {
	t.Helper()
	p, err := policy.LoadInline(src)
	if err != nil {
		t.Fatalf("policy.LoadInline: %v", err)
	}
	return p
}

// loadPolicyOrNil is loadPolicy, and no policy for "".
func loadPolicyOrNil(t *testing.T, src string) policy.Policy {
	t.Helper()
	if src == "" {
		return nil
	}
	return loadPolicy(t, src)
}
