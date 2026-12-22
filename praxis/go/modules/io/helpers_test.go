package io

import (
	"bytes"
	"errors"
	"os"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/fileinfo"
	"github.com/boru-lang/boru/praxis/go/output"
	"github.com/boru-lang/boru/praxis/go/policy"
	format "github.com/boru-lang/boru/pure/format/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// defaultRegistry is what this package's tests run on: a registry built
// the way the language builds its default one, as far as boru:io reads
// it. It reads and writes the process's streams; its file operations are
// the process's (capabilities.NewDefault); it holds the format registry's
// defaults and the extensions that name them, and the shared stdin reader
// (InstallStdinLines); it has the kernel's words, basic's with content's
// kinds, pure's, and praxis's print and file-info words; and its resolver
// offers boru:io. It has no parser: a test that parses sets one, as
// seam5Reg does.
func defaultRegistry() (*core.Registry, error) {
	return defaultRegistryWithPolicy(nil)
}

// defaultRegistryWithPolicy is defaultRegistry under the policy p,
// installed first, as the language installs it, so the file operations
// the registry is given are wrapped by it. A nil p installs none.
func defaultRegistryWithPolicy(p policy.Policy) (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	r.Output, r.ErrOutput, r.Input = os.Stdout, os.Stderr, os.Stdin
	if p != nil {
		praxis.SetHostPolicy(r, p)
	}
	praxis.SetHostFileOps(r, capabilities.NewDefault())
	SetHostFormats(r, format.DefaultFormats())
	SetHostExtensions(r, format.DefaultExtensions())
	InstallStdinLines(r)
	for _, install := range []func(*core.Registry) error{
		basic.Register, content.Install, pure.Register, output.InstallPrint, fileinfo.Install,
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
	r.Modules.Resolver = pure.NativeResolver(Module())
	r.MarkReady()
	if err := r.Err(); err != nil {
		return nil, err
	}
	r.InitRootContext()
	return r, nil
}

// testRegistry is defaultRegistry, a failure failing the test.
func testRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// registerIOWords registers boru:io's words on r under their bare names,
// their types minted on r, and its Pathon overloads of list and remove:
// the behaviour tests call `read`, `list p`, … without an import, as the
// language's harnesses do. The language has list and remove words of its
// own (its SDK entity words), which an import of boru:io extends; this
// registry has none, so each is registered with the extension's
// signatures alone, what the extension adds to the language's. A no-op on
// a registry that has boru:io's words.
func registerIOWords(r *core.Registry) {
	if r == nil || r.Lookup("read") != nil {
		return
	}
	t := mintTypes(r.Types)
	for _, n := range natives(t) {
		r.RegisterNativeFunc(n)
	}
	for _, ext := range wordExtensions(t.fileType) {
		r.RegisterNativeFunc(core.NativeFunc{Name: ext.Extends, Signatures: ext.Signatures})
	}
}

// runBoru runs tokens on r through a top-level engine with boru:io's bare
// words registered (registerIOWords), a failure failing the test.
func runBoru(t *testing.T, r *core.Registry, tokens []core.Value) []core.Value {
	t.Helper()
	registerIOWords(r)
	result, err := core.NewTop(r).Run(tokens)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return result
}

// runBoruError is runBoru answering the run's error.
func runBoruError(t *testing.T, r *core.Registry, tokens []core.Value) error {
	t.Helper()
	registerIOWords(r)
	_, err := core.NewTop(r).Run(tokens)
	return err
}

// runMiscCovWith parses src and runs it on r with boru:io's bare words
// registered, answering the result stack in canonical form, what the run
// printed, and its error.
func runMiscCovWith(t *testing.T, r *core.Registry, src string) (string, string, error) {
	t.Helper()
	registerIOWords(r)
	var buf bytes.Buffer
	r.Output = &buf
	toks, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	out, runErr := core.NewTop(r).Run(toks)
	return core.Canon(out), buf.String(), runErr
}

// seam5Reg is a default registry with the parser wired.
func seam5Reg(t *testing.T) *core.Registry {
	t.Helper()
	r := testRegistry(t)
	r.SetParseFunc(parser.Parse)
	return r
}

// mirrorReg is a default registry in check mode for the rest of the test:
// a word's check-mode mirror runs in place of its handler.
func mirrorReg(t *testing.T) *core.Registry {
	t.Helper()
	r := testRegistry(t)
	t.Cleanup(r.Check.Begin())
	return r
}

// loadPolicy loads the built-in policy profile name, a failure failing the
// test.
func loadPolicy(t *testing.T, name string) policy.Policy {
	t.Helper()
	p, err := policy.Load(name)
	if err != nil {
		t.Fatalf("policy.Load(%q): %s", name, err)
	}
	return p
}

// setupMemFS gives r an in-memory file system and turns it on
// (`__sys.fs.mem`), answering it.
func setupMemFS(t *testing.T, r *core.Registry) *capabilities.MemFileOps {
	t.Helper()
	mem := capabilities.NewMem()
	if err := r.Capabilities.Set(praxis.CapMemFileOps, capabilities.FileOps(mem)); err != nil {
		t.Fatalf("set capability: %v", err)
	}
	_, err := core.New(r).Run([]core.Value{
		core.NewWord("context"), core.NewWord("dot"), core.NewWord("__sys"),
		core.NewWord("dot"), core.NewWord("fs"),
		core.NewWord("set"), core.NewWord("mem"), core.NewBoolean(true),
	})
	if err != nil {
		t.Fatalf("enable mem fs: %v", err)
	}
	return mem
}

// refusalCode is err's boru error code, "" for no error; an error that is
// not a *core.BoruError fails the test.
func refusalCode(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var be *core.BoruError
	if !errors.As(err, &be) {
		t.Fatalf("refusal is not a BoruError: %T %v", err, err)
	}
	return be.Code
}

// addrOf returns a pointer to a copy of v, so a test can call a
// pointer-receiver method (core.Value's accessors take *Value) on a value
// that is not addressable: a call's result, a map read, a tape cell.
func addrOf[T any](v T) *T { return &v }

// tableStoreFunc is a table store (praxis.CapSQLite) that answers err and
// records the name of each table a read stores.
type tableStoreFunc struct {
	err   error
	names []string
}

func (s *tableStoreFunc) StoreTable(name string, _ core.TableData) error {
	s.names = append(s.names, name)
	return s.err
}
