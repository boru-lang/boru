package native

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boru-lang/boru/praxis/go/policy"
	format "github.com/boru-lang/boru/pure/format/go"
)

// NUR561: a jsonic @"path" include is read through the reading registry's
// own file access, for that read — its policy, its `__sys.fs` memory or
// overlay, a mount, a check pass's model — so a document cannot reach,
// through an include, a file its run may not read. boru:io's own tests
// (praxis/go/modules/io/jsonic_include_test.go) pin the read; this file
// pins the one case that is the language's: a module body, which shares
// its importer's format table.

// jincFiles writes the include fixtures under dir: a secret outside
// allowed/, a document inside allowed/ that includes the secret, and a
// document inside allowed/ that includes another file inside allowed/.
func jincFiles(t *testing.T, dir string) {
	t.Helper()
	files := map[string]string{
		"secret.jsonic":    `{ s: "TOP-SECRET" }`,
		"allowed/x.jsonic": `{ a: 1, inc: @"secret.jsonic" }`,
		"allowed/y.jsonic": `{ ok: 7 }`,
		"allowed/z.jsonic": `{ a: @"allowed/y.jsonic" }`,
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// allowedOnlyPolicy lets the run's file operations read under allowed/
// alone; every other scope is left at its default.
func allowedOnlyPolicy(t *testing.T) policy.Policy {
	t.Helper()
	p, err := policy.LoadInline(`{
  version: 1
  name: "allowed-only"
  scopes: {
    fileops: { words: { default: "deny", rules: [
      { allow: ["read", "stat", "list"], where: { path: ["allowed/**"] } }
    ] } }
  }
}`)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// refusalCode is the code of err's BoruError, or "" when err is nil.
func refusalCode(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var be *BoruError
	if !errors.As(err, &be) {
		t.Fatalf("refusal is not a BoruError: %T %v", err, err)
	}
	return be.Code
}

// wantIncludeRefused asserts that err is the refusal of an include of
// name: read_error, the include not found, and nothing of the secret.
func wantIncludeRefused(t *testing.T, err error, name string) {
	t.Helper()
	if got := refusalCode(t, err); got != "read_error" {
		t.Fatalf("include of %s: code %q, want read_error (err %v)", name, got, err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "not found") || !strings.Contains(msg, name) {
		t.Errorf("include of %s: refusal reads %q, want the include not found", name, msg)
	}
	if strings.Contains(msg, "TOP-SECRET") {
		t.Errorf("include of %s: the refusal carries the secret: %q", name, msg)
	}
}

// TestJsonicIncludeInModuleBodyFollowsPolicy pins a module body: it shares
// its importer's format table, pointer for pointer, and reads an include
// through its own file access, which carries the importer's policy.
func TestJsonicIncludeInModuleBodyFollowsPolicy(t *testing.T) {
	dir := t.TempDir()
	jincFiles(t, dir)
	t.Chdir(dir)
	parent, err := DefaultRegistryWithPolicy(allowedOnlyPolicy(t))
	if err != nil {
		t.Fatal(err)
	}
	body, err := parent.Modules.NewBody(parent)
	if err != nil {
		t.Fatal(err)
	}
	if HostFormats(body)["jsonic"] != HostFormats(parent)["jsonic"] {
		t.Fatal("the module body does not share its importer's jsonic format")
	}
	_, _, err = runMiscCovWith(t, body, `read (make Pathon "allowed/x.jsonic")`)
	wantIncludeRefused(t, err, "secret.jsonic")
	out, _, err := runMiscCovWith(t, body, `read (make Pathon "allowed/z.jsonic") get 'a' get 'ok'`)
	if err != nil || out != "7" {
		t.Errorf("allowed include in a module body: %s, %v", out, err)
	}
	// A read binds a resolver for itself alone: the shared format is
	// left as it was.
	if jf := HostFormats(parent)["jsonic"].(*format.JsonicFormat); jf.Resolver != nil {
		t.Error("a read left a resolver on the shared jsonic format")
	}
}
