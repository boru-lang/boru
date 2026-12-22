package io

import (
	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"

	"strings"
	"testing"

	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// io_env_exit_cov_test.go — the hard edges of the env / exit handlers,
// reached directly because the language surface cannot produce them: a
// signature slot admits a DepScalar CONSTRAINT (`Integer gt 3`) where the
// handler expects a concrete value, and the AsConcreteX accessors are the
// guard that turns that into a clean error instead of a zero value.

// A DepScalar arriving in the name slot is declined, not silently read as
// the empty string.
func TestEnvLookupRejectsDepScalar(t *testing.T) {
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	dep := core.NewDepScalar(core.DepLT, core.NewString("z"))
	_, herr := envLookupHandler([]core.Value{dep}, nil, nil, r)
	if herr == nil {
		t.Fatal("a String CONSTRAINT was accepted as an environment name")
	}
	if !strings.Contains(herr.Error(), "must be a String") {
		t.Errorf("error = %v, want the name-type compile failure", herr)
	}
}

// The same for the exit code: a numeric constraint is not a status.
func TestExitRejectsDepScalar(t *testing.T) {
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	dep := core.NewDepScalar(core.DepGTE, core.NewInteger(1))
	_, herr := exitHandler([]core.Value{dep}, nil, nil, r)
	if herr == nil {
		t.Fatal("an Integer CONSTRAINT was accepted as an exit code")
	}
	if !strings.Contains(herr.Error(), "must be an Integer") {
		t.Errorf("error = %v, want the code-type compile failure", herr)
	}
}

// SetHostEnvOps tolerates a nil registry, like every other host installer:
// an embedding host that has not built one yet must get a no-op, not a
// panic (ADR-005).
func TestSetHostEnvOpsNilRegistry(t *testing.T) {
	praxis.SetHostEnvOps(nil, capabilities.MapEnvOps{Vars: map[string]string{"A": "1"}})
	if ops := praxis.HostEnvOps(nil); ops != nil {
		t.Errorf("HostEnvOps(nil) = %T, want nil", ops)
	}
}
