package tui

import (
	"errors"
	"fmt"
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
	"github.com/boru-lang/boru/praxis/go/process"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// defaultRegistry is what this package's tests run on: a registry built
// the way the language builds its default one, as far as boru:tui reads
// it. It reads and writes the process's streams; it has the kernel's
// words, basic's with content's kinds, pure's, praxis's print, and the
// process, service and patrun words (praxis/go/process), since Tui.run
// drives a Service; and its resolver offers boru:tui and pure's
// boru:math-util, which the graduated todo app imports; a module body runs
// on another such registry. It has no parser and no terminal backend: a
// test that parses sets one, and a test that opens a terminal registers a
// backend (RegisterHost).
func defaultRegistry() (*core.Registry, error) {
	return defaultRegistryWithPolicy(nil)
}

// defaultRegistryWithPolicy is defaultRegistry under the policy p,
// installed first, as the language installs it. A nil p installs none.
func defaultRegistryWithPolicy(p policy.Policy) (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	r.Output, r.ErrOutput, r.Input = os.Stdout, os.Stderr, os.Stdin
	if p != nil {
		praxis.SetHostPolicy(r, p)
	}
	for _, install := range []func(*core.Registry) error{
		basic.Register, content.Install, pure.Register, output.InstallPrint,
		process.InstallPatrun, process.InstallProcess, process.InstallService,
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
	r.Modules.Resolver = pure.NativeResolver(Module(), puremods.MathUtil())
	// A module body runs on a registry of its own: another of these, as
	// the language makes one of the whole language.
	r.Modules.NewBody = func(*core.Registry) (*core.Registry, error) { return defaultRegistry() }
	r.MarkReady()
	if err := r.Err(); err != nil {
		return nil, err
	}
	r.InitRootContext()
	return r, nil
}

// mirrorRegistry is a default registry in check mode, for the usage
// mirrors, which flag a diagnostic on it rather than fail.
func mirrorRegistry(t *testing.T) *core.Registry {
	t.Helper()
	reg, err := defaultRegistry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	t.Cleanup(reg.Check.Begin())
	return reg
}

// fnDefOf is the function definition v holds, read in place, as the
// driver reads update's and view's (run.go).
func fnDefOf(v core.Value) (*core.FnDefInfo, bool) {
	return core.FnDefOf(v.Data())
}

// srcLoader is a module loader over sources in memory, by path: importing
// "/apps/x.boru" runs the source the map holds for that path as a module
// body (pure.RunModuleBody), as the language's file loader runs a file.
// It reads no data files and resolves no bare module names.
type srcLoader map[string]string

func (srcLoader) IsPath(ref string) bool { return strings.HasPrefix(ref, "/") }

func (srcLoader) IsData(*core.Registry, string) bool { return false }

func (srcLoader) Resolve(_ *core.Registry, name string) (string, error) {
	return "", fmt.Errorf("no module named %q", name)
}

func (l srcLoader) Load(r *core.Registry, path string) (core.ModuleDesc, error) {
	src, ok := l[path]
	if !ok {
		return core.ModuleDesc{}, fmt.Errorf("no module at %s", path)
	}
	body, err := parser.Parse(src)
	if err != nil {
		return core.ModuleDesc{}, err
	}
	return pure.RunModuleBody(r, body)
}

func (srcLoader) Read(*core.Registry, string) ([]core.Value, error) {
	return nil, errors.New("no data files")
}
