package model

import (
	"os"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	pure "github.com/boru-lang/boru/pure/go"
)

// imp imports the module a test's program uses.
const imp = `import "boru:model"  `

// newRegistry is what this package's tests run on: a registry built the
// way the language builds its default one, as far as boru:model reads it.
// It reads and writes the process's streams; its file operations are the
// operating system's (capabilities.NewDefault), so its file access is
// unrestricted; it has the kernel's words, basic's with content's kinds,
// and pure's, with the surface sugars bound to the words the language
// binds them to; it parses; and its resolver offers boru:model.
func newRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r.Output, r.ErrOutput, r.Input = os.Stdout, os.Stderr, os.Stdin
	praxis.SetHostFileOps(r, capabilities.NewDefault())
	for _, install := range []func(*core.Registry) error{basic.Register, content.Install, pure.Register} {
		if err := install(r); err != nil {
			t.Fatal(err)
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
	r.Modules.Resolver = pure.NativeResolver(Module())
	r.MarkReady()
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	r.InitRootContext()
	return r
}

// memRegistry is newRegistry over an in-memory file system, so a model's
// whole pipeline (its inline scratch directory, its source reads, its
// model.json write) runs without touching the disk.
func memRegistry(t *testing.T) (*core.Registry, *capabilities.MemFileOps) {
	t.Helper()
	r := newRegistry(t)
	mem := capabilities.NewMem()
	praxis.SetHostFileOps(r, mem)
	return r, mem
}

// runErr parses and runs src on r, returning the residual stack and the
// run's error.
func runErr(t *testing.T, r *core.Registry, src string) ([]core.Value, error) {
	t.Helper()
	vals, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return core.NewTop(r).Run(vals)
}

// run runs src on r; an error fails the test.
func run(t *testing.T, r *core.Registry, src string) []core.Value {
	t.Helper()
	out, err := runErr(t, r, src)
	if err != nil {
		t.Fatalf("run: %v\n--- src ---\n%s", err, src)
	}
	return out
}

// errOf runs src on r and returns the run's error, nil if none.
func errOf(t *testing.T, r *core.Registry, src string) error {
	t.Helper()
	_, err := runErr(t, r, src)
	return err
}

// okFlag runs src and reads the Boolean it leaves on top.
func okFlag(t *testing.T, r *core.Registry, src string) bool {
	t.Helper()
	out := run(t, r, src)
	b, err := out[len(out)-1].AsConcreteBoolean()
	if err != nil {
		t.Fatalf("expected Boolean result, got %v (%v)", out, err)
	}
	return b
}

// runResult reads the {ok errs runlog model} Map a `Model.run m` program
// leaves on top: its ok flag and its errs, as text.
func runResult(t *testing.T, r *core.Registry, src string) (bool, []string) {
	t.Helper()
	out := run(t, r, src)
	res, err := core.AsMap(out[len(out)-1])
	if err != nil {
		t.Fatalf("run result not a Map: %v", err)
	}
	okV, _ := res.Get("ok")
	ok, _ := okV.AsConcreteBoolean()
	errsV, _ := res.Get("errs")
	lst, err := core.AsList(errsV)
	if err != nil {
		t.Fatalf("errs not a List: %v", err)
	}
	var errs []string
	for i := 0; i < lst.Len(); i++ {
		v := lst.Get(i)
		s, _ := v.AsConcreteString()
		errs = append(errs, s)
	}
	return ok, errs
}
