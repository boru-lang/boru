package native

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// NUR561: a jsonic @"path" include is read through the reading registry's
// own file access, for that read (readingFormat) — its policy, its
// `__sys.fs` memory or overlay, a mount, a check pass's model — so a
// document cannot reach, through an include, a file its run may not read.
// The registry used to give its jsonic format one resolver over the
// operating system's file operations, installed before the policy wrapped
// them, so an include read past every restriction the run had.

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

// TestJsonicIncludeFollowsPathPolicy is the bypass: a run that may read
// only under allowed/ read allowed/x.jsonic, whose include of secret.jsonic
// came back with the secret, though reading secret.jsonic itself was
// refused. The include is now read as the document was.
func TestJsonicIncludeFollowsPathPolicy(t *testing.T) {
	dir := t.TempDir()
	jincFiles(t, dir)
	t.Chdir(dir)

	// With no policy the run's file access is the operating system's, and
	// the include reads the file from disk, as it always has.
	open := seam5Reg(t)
	out, _, err := runMiscCovWith(t, open, `read (make Pathon "allowed/x.jsonic") get 'inc' get 's'`)
	if err != nil || out != "'TOP-SECRET'" {
		t.Fatalf("unrestricted include: %s, %v", out, err)
	}

	r, err := DefaultRegistryWithPolicy(allowedOnlyPolicy(t))
	if err != nil {
		t.Fatal(err)
	}
	// The policy is live: the secret itself is refused.
	_, _, err = runMiscCovWith(t, r, `read (make Pathon "secret.jsonic")`)
	if got := refusalCode(t, err); got != "permission_denied" {
		t.Fatalf("direct read of the secret: code %q, want permission_denied (err %v)", got, err)
	}
	// So is the include of it.
	_, _, err = runMiscCovWith(t, r, `read (make Pathon "allowed/x.jsonic")`)
	wantIncludeRefused(t, err, "secret.jsonic")
	// An include the policy lets the run read resolves.
	out, _, err = runMiscCovWith(t, r, `read (make Pathon "allowed/z.jsonic") get 'a' get 'ok'`)
	if err != nil || out != "7" {
		t.Errorf("allowed include: %s, %v", out, err)
	}
}

// TestJsonicIncludeOnStdinFollowsProfile pins the include in a document
// read from standard input: a profile that refuses the run file access —
// sandbox's file operations deny every read, compute installs none —
// refuses the include too.
func TestJsonicIncludeOnStdinFollowsProfile(t *testing.T) {
	dir := t.TempDir()
	jincFiles(t, dir)
	t.Chdir(dir)
	for _, profile := range []string{"sandbox", "compute"} {
		t.Run(profile, func(t *testing.T) {
			r, err := DefaultRegistryWithPolicy(loadPolicy(t, profile))
			if err != nil {
				t.Fatal(err)
			}
			r.Input = strings.NewReader(`{ x: @"secret.jsonic" }`)
			_, _, err = runMiscCovWith(t, r, `read (stdin) {fmt: "jsonic"}`)
			wantIncludeRefused(t, err, "secret.jsonic")
		})
	}
}

// TestJsonicIncludeFollowsSysFsMem pins an include under `__sys.fs` mem:
// it reads the run's in-memory files, and never the disk under them.
func TestJsonicIncludeFollowsSysFsMem(t *testing.T) {
	dir := t.TempDir()
	jincFiles(t, dir)
	t.Chdir(dir)
	r := seam5Reg(t)
	enableFsFlag(t, r, "mem")
	mem := EffectiveFileOps(r)
	for name, body := range map[string]string{
		"inc.jsonic":  `{ inmem: true }`,
		"doc.jsonic":  `{ x: @"inc.jsonic" }`,
		"disk.jsonic": `{ x: @"secret.jsonic" }`,
	} {
		if err := mem.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, _, err := runMiscCovWith(t, r, `read (make Pathon "doc.jsonic") get 'x' get 'inmem'`)
	if err != nil || out != "true" {
		t.Errorf("in-memory include: %s, %v", out, err)
	}
	// secret.jsonic is on the disk, not in memory: the include finds nothing.
	_, _, err = runMiscCovWith(t, r, `read (make Pathon "disk.jsonic")`)
	wantIncludeRefused(t, err, "secret.jsonic")
}

// TestJsonicIncludeFollowsSysFsOverlay pins an include under `__sys.fs`
// overlay: it reads the in-memory upper layer first and falls through to
// the host's file operations under it.
func TestJsonicIncludeFollowsSysFsOverlay(t *testing.T) {
	r := seam5Reg(t)
	host := capabilities.NewMem()
	if err := host.WriteFile("lower.jsonic", []byte(`{ v: "lower" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	SetHostFileOps(r, host)
	enableFsFlag(t, r, "overlay")
	ov := EffectiveFileOps(r)
	for name, body := range map[string]string{
		"upper.jsonic": `{ v: "upper" }`,
		"doc.jsonic":   `{ a: @"upper.jsonic", b: @"lower.jsonic" }`,
	} {
		if err := ov.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, _, err := runMiscCovWith(t, r, `read (make Pathon "doc.jsonic") dup get 'a' get 'v' swap get 'b' get 'v'`)
	if err != nil || out != "'upper' 'lower'" {
		t.Errorf("overlay includes: %s, %v", out, err)
	}
	if _, err := host.ReadFile("upper.jsonic"); err == nil {
		t.Error("the overlay's upper file reached the host's file operations")
	}
}

// TestJsonicIncludeKeepsHostResolver pins that a host's own jsonic
// format, given a resolver of its own, keeps it: the binding is made only
// for a jsonic format that has none.
func TestJsonicIncludeKeepsHostResolver(t *testing.T) {
	r := seam5Reg(t)
	own := capabilities.NewMem()
	if err := own.WriteFile("inc.jsonic", []byte(`{ v: "host" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RegisterFormat(r, "jsonic", &JsonicFormat{Resolver: MakeFileOpsResolver(own)}, "jsonic"); err != nil {
		t.Fatal(err)
	}
	// The run's own file access holds the document but not the include.
	run := capabilities.NewMem()
	if err := run.WriteFile("doc.jsonic", []byte(`{ x: @"inc.jsonic" }`), 0o644); err != nil {
		t.Fatal(err)
	}
	SetHostFileOps(r, run)
	out, _, err := runMiscCovWith(t, r, `read (make Pathon "doc.jsonic") get 'x' get 'v'`)
	if err != nil || out != "'host'" {
		t.Errorf("host resolver: %s, %v", out, err)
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
	body, err := newModuleBody(parent)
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
	if jf := HostFormats(parent)["jsonic"].(*JsonicFormat); jf.Resolver != nil {
		t.Error("a read left a resolver on the shared jsonic format")
	}
}

// TestReadingFormat pins the binding itself: a format other than jsonic,
// and a jsonic format with a resolver of its own, are read with as they
// are; a jsonic format with none is read with a new one, whose resolver
// reads through the registry's effective file access, and is not changed.
func TestReadingFormat(t *testing.T) {
	r := seam5Reg(t)
	mem := capabilities.NewMem()
	if err := mem.WriteFile("inc.jsonic", []byte(`{ v: 1 }`), 0o644); err != nil {
		t.Fatal(err)
	}
	SetHostFileOps(r, mem)

	if json := HostFormats(r)["json"]; readingFormat(r, json) != json {
		t.Error("a json format was not read with as it is")
	}
	held := &JsonicFormat{Resolver: MakeFileOpsResolver(capabilities.NewMem())}
	if readingFormat(r, held) != held {
		t.Error("a jsonic format with a resolver of its own was not read with as it is")
	}
	bare := &JsonicFormat{}
	got, ok := readingFormat(r, bare).(*JsonicFormat)
	if !ok || got == bare || got.Resolver == nil {
		t.Fatalf("a jsonic format with no resolver was read with %#v", got)
	}
	if bare.Resolver != nil {
		t.Error("the binding changed the jsonic format it was given")
	}
	vals, err := got.Decode(`{ @"inc.jsonic", w: 2 }`)
	if err != nil {
		t.Fatalf("the bound resolver did not read the registry's file access: %v", err)
	}
	m, _ := AsMap(vals[0])
	if v, ok := m.Get("v"); !ok {
		t.Errorf("the included key is missing: %v", vals[0])
	} else if iv, _ := AsInteger(v); iv != 1 {
		t.Errorf("included v = %v, want 1", v)
	}
}
