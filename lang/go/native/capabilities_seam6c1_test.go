package native

import (
	"testing"

	"github.com/boru-lang/boru/praxis/go/policy"
)

// The policy-uninstall arms of SetHostFormats / SetHostExtensions, the
// slots of boru:io (praxis/go/modules/io) that io_shim.go re-exports, on
// a registry the language builds. The accessors that moved to praxis are
// tested there (praxis/go/capabilities_test.go), and the log sinks' with
// boru:log (praxis/go/modules/log).

// formatsOffPolicy compiles a policy whose formats scope is
// structurally uninstalled (install: false).
func formatsOffPolicy(t *testing.T) policy.Policy {
	t.Helper()
	p, err := policy.LoadInline(`{
		name: "formats-off"
		scopes: { formats: { install: false } }
	}`)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSetHostFormatsPolicyUninstall(t *testing.T) {
	r, err := DefaultRegistryWithPolicy(formatsOffPolicy(t))
	if err != nil {
		t.Fatal(err)
	}
	SetHostFormats(r, map[string]Format{})
	if HostFormats(r) != nil {
		t.Fatal("formats install:false must leave the slot empty")
	}
}

func TestSetHostExtensionsPolicyUninstall(t *testing.T) {
	r, err := DefaultRegistryWithPolicy(formatsOffPolicy(t))
	if err != nil {
		t.Fatal(err)
	}
	SetHostExtensions(r, map[string]string{"txt": "text"})
	if HostExtensions(r) != nil {
		t.Fatal("formats install:false must leave the extensions slot empty")
	}
}

// pushCtx installs si as the top context store for the test's duration.
func pushCtx(t *testing.T, r *Registry, si *StoreInstanceInfo) {
	t.Helper()
	r.Contexts.PushExisting(si)
	t.Cleanup(func() { r.Contexts.Pop() })
}
