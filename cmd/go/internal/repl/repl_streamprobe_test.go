package repl

import (
	"io"
	"strings"
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
)

// sessionRegistry is the registry a session's lines run on, as the REPL
// builds it.
func sessionRegistry(t *testing.T, o Options) *native.Registry {
	t.Helper()
	engine, err := newEngine(strings.NewReader(""), io.Discard, o)
	if err != nil {
		t.Fatal(err)
	}
	return engine.Registry()
}

// The REPL builds its engine from the language's pieces, whose grant has
// no terminal probe and no environment: a host that means a program to
// have one grants it itself. The REPL does, and this is the one place a
// real terminal genuinely exists: a prompt that answered IO.is-tty false
// would be the worst possible gap.
func TestReplRegistryInstallsStreamProbe(t *testing.T) {
	reg := sessionRegistry(t, Options{})
	if native.HostStreamProbe(reg) == nil {
		t.Error("the REPL registry has no StreamProbe: IO.is-tty would answer false at the prompt")
	}
	if native.HostEnvOps(reg) == nil {
		t.Error("the REPL registry has no EnvOps: IO.env would answer none for every name at the prompt")
	}
}
