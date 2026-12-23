package vault

import (
	"os"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	netmod "github.com/boru-lang/boru/praxis/go/modules/net"
	"github.com/boru-lang/boru/praxis/go/output"
	"github.com/boru-lang/boru/praxis/go/policy"
	"github.com/boru-lang/boru/praxis/go/process"
	pure "github.com/boru-lang/boru/pure/go"
)

// defaultRegistry is what this package's tests run on: a registry built
// the way the language builds its default one, as far as boru:vault reads
// it. It reads and writes the process's streams; it has the kernel's
// words, basic's with content's kinds, pure's, praxis's print, and the
// process, service and patrun words (praxis/go/process); and its resolver
// offers boru:vault and boru:net, whose TLS options take the identity
// handle Vault.identity answers; a module body runs on another such
// registry. It has no parser and no vault backend: a test that parses
// sets one (parsingRegistry), and a test that reaches a vault registers a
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
	r.Modules.Resolver = pure.NativeResolver(Module(), netmod.Module())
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

// parsingRegistry is a default registry with the parser wired.
func parsingRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r.SetParseFunc(parser.Parse)
	return r
}

// lastString is the String a run left on top of its stack.
func lastString(t *testing.T, vals []core.Value) string {
	t.Helper()
	if len(vals) == 0 {
		t.Fatal("no result")
	}
	s, err := core.AsString(vals[len(vals)-1])
	if err != nil {
		t.Fatalf("expected String result, got %v", vals)
	}
	return s
}

// addrOf is a pointer to a copy of v, for the methods a Value has on its
// pointer.
func addrOf[T any](v T) *T { return &v }
