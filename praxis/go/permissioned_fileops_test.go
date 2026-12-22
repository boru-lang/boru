package praxis

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// NUR562: a rule over paths is matched against the path in clean form
// (policy.CleanPath), and the file operation is handed that same path. A
// rule used to be matched against the path as written, where `**` matches
// `..` as readily as a name: under `allow read where path ["allowed/**"]`,
// reading `allowed/../secret` read the file beside allowed/, and
// `./allowed/x` was refused.

// pathRecorder is an inner FileOps that answers nothing and records each
// path it is handed, in call order.
type pathRecorder struct {
	capabilities.FileOps
	got []string
}

func (r *pathRecorder) rec(paths ...string) { r.got = append(r.got, paths...) }

func (r *pathRecorder) ReadFile(p string) ([]byte, error) { r.rec(p); return nil, nil }
func (r *pathRecorder) WriteFile(p string, _ []byte, _ os.FileMode) error {
	r.rec(p)
	return nil
}
func (r *pathRecorder) MkdirAll(p string, _ os.FileMode) error { r.rec(p); return nil }
func (r *pathRecorder) Stat(p string, _ bool) (capabilities.FileInfo, error) {
	r.rec(p)
	return capabilities.FileInfo{}, nil
}
func (r *pathRecorder) ReadDir(p string) ([]capabilities.FileInfo, error) { r.rec(p); return nil, nil }
func (r *pathRecorder) Remove(p string, _ bool) error                     { r.rec(p); return nil }
func (r *pathRecorder) Rename(a, b string) error                          { r.rec(a, b); return nil }
func (r *pathRecorder) Symlink(target, link string) error                 { r.rec(target, link); return nil }
func (r *pathRecorder) Link(target, link string) error                    { r.rec(target, link); return nil }
func (r *pathRecorder) Chmod(p string, _ os.FileMode) error               { r.rec(p); return nil }
func (r *pathRecorder) Chtimes(p string, _, _ time.Time) error            { r.rec(p); return nil }
func (r *pathRecorder) Truncate(p string, _ int64) error                  { r.rec(p); return nil }
func (r *pathRecorder) Chown(p string, _, _ int, _ bool) error            { r.rec(p); return nil }
func (r *pathRecorder) XattrGet(p, _ string) ([]byte, error)              { r.rec(p); return nil, nil }
func (r *pathRecorder) XattrSet(p, _ string, _ []byte) error              { r.rec(p); return nil }
func (r *pathRecorder) XattrList(p string) ([]string, error)              { r.rec(p); return nil, nil }
func (r *pathRecorder) XattrRemove(p, _ string) error                     { r.rec(p); return nil }
func (r *pathRecorder) TempFile(dir, _ string) (string, error)            { r.rec(dir); return "", nil }
func (r *pathRecorder) TempDir(dir, _ string) (string, error)             { r.rec(dir); return "", nil }
func (r *pathRecorder) Statfs(p string) (capabilities.FsInfo, error) {
	r.rec(p)
	return capabilities.FsInfo{}, nil
}
func (r *pathRecorder) Watch(p string, _ capabilities.WatchOpts) (<-chan capabilities.WatchEvent, func() error, error) {
	r.rec(p)
	return nil, nil, nil
}
func (r *pathRecorder) Open(p string, _ capabilities.OpenOpts) (capabilities.FileHandle, error) {
	r.rec(p)
	return nil, nil
}
func (r *pathRecorder) Lock(p string, _, _ bool) (io.Closer, error) { r.rec(p); return nil, nil }
func (r *pathRecorder) Mmap(p string, _ int64, _ int, _ bool) (capabilities.MmapRegion, error) {
	r.rec(p)
	return nil, nil
}

// argsRecorder is a policy that records the operation and the arguments
// of each check, and answers each with deny: nil allows every check.
type argsRecorder struct {
	policy.Policy
	deny error
	ops  []string
	seen []policy.Args
}

func (a *argsRecorder) Check(_, op string, args policy.Args) error {
	a.ops = append(a.ops, op)
	a.seen = append(a.seen, args)
	return a.deny
}

// TestPermissionedFileOpsChecksAndUsesTheCleanPath drives every gated
// method with a path that is not clean and pins both halves: the policy is
// asked about the clean path, and the inner operation is handed the clean
// path — the one the rule was matched against, not the one written.
func TestPermissionedFileOpsChecksAndUsesTheCleanPath(t *testing.T) {
	const dirty, clean = "d/./x/../f", "d/f"
	for _, c := range []struct {
		name string
		call func(capabilities.FileOps)
		to   string   // the `to` the policy should see, if any
		used []string // what the inner operation should be handed
	}{
		{"ReadFile", func(o capabilities.FileOps) { _, _ = o.ReadFile(dirty) }, "", []string{clean}},
		{"WriteFile", func(o capabilities.FileOps) { _ = o.WriteFile(dirty, nil, 0o600) }, "", []string{clean}},
		{"MkdirAll", func(o capabilities.FileOps) { _ = o.MkdirAll(dirty, 0o755) }, "", []string{clean}},
		{"Stat", func(o capabilities.FileOps) { _, _ = o.Stat(dirty, true) }, "", []string{clean}},
		{"ReadDir", func(o capabilities.FileOps) { _, _ = o.ReadDir(dirty) }, "", []string{clean}},
		{"Remove", func(o capabilities.FileOps) { _ = o.Remove(dirty, false) }, "", []string{clean}},
		{"Rename", func(o capabilities.FileOps) { _ = o.Rename(dirty, "e//g/.") }, "e/g", []string{clean, "e/g"}},
		{"Link", func(o capabilities.FileOps) { _ = o.Link("e//g/.", dirty) }, "e/g", []string{"e/g", clean}},
		{"Chmod", func(o capabilities.FileOps) { _ = o.Chmod(dirty, 0o600) }, "", []string{clean}},
		{"Chtimes", func(o capabilities.FileOps) { _ = o.Chtimes(dirty, time.Time{}, time.Time{}) }, "", []string{clean}},
		{"Truncate", func(o capabilities.FileOps) { _ = o.Truncate(dirty, 0) }, "", []string{clean}},
		{"Chown", func(o capabilities.FileOps) { _ = o.Chown(dirty, 0, 0, true) }, "", []string{clean}},
		{"XattrGet", func(o capabilities.FileOps) { _, _ = o.XattrGet(dirty, "user.k") }, "", []string{clean}},
		{"XattrSet", func(o capabilities.FileOps) { _ = o.XattrSet(dirty, "user.k", nil) }, "", []string{clean}},
		{"XattrList", func(o capabilities.FileOps) { _, _ = o.XattrList(dirty) }, "", []string{clean}},
		{"XattrRemove", func(o capabilities.FileOps) { _ = o.XattrRemove(dirty, "user.k") }, "", []string{clean}},
		{"TempFile", func(o capabilities.FileOps) { _, _ = o.TempFile(dirty, "t*") }, "", []string{clean}},
		{"TempDir", func(o capabilities.FileOps) { _, _ = o.TempDir(dirty, "t*") }, "", []string{clean}},
		{"Statfs", func(o capabilities.FileOps) { _, _ = o.Statfs(dirty) }, "", []string{clean}},
		{"Watch", func(o capabilities.FileOps) { _, _, _ = o.Watch(dirty, capabilities.WatchOpts{}) }, "", []string{clean}},
		{"Open", func(o capabilities.FileOps) { _, _ = o.Open(dirty, capabilities.OpenOpts{}) }, "", []string{clean}},
		{"Lock", func(o capabilities.FileOps) { _, _ = o.Lock(dirty, false, false) }, "", []string{clean}},
		{"Mmap", func(o capabilities.FileOps) { _, _ = o.Mmap(dirty, 0, 1, false) }, "", []string{clean}},
	} {
		t.Run(c.name, func(t *testing.T) {
			inner, pol := &pathRecorder{}, &argsRecorder{}
			c.call(NewPermissionedFileOps(inner, pol))
			if len(pol.seen) != 1 {
				t.Fatalf("%d checks, want 1", len(pol.seen))
			}
			if got := pol.seen[0]["path"]; got != clean {
				t.Errorf("checked path %v, want %q", got, clean)
			}
			if got, _ := pol.seen[0]["to"].(string); got != c.to {
				t.Errorf("checked to %q, want %q", got, c.to)
			}
			if strings.Join(inner.got, " | ") != strings.Join(c.used, " | ") {
				t.Errorf("inner operation handed %q, want %q", inner.got, c.used)
			}
		})
	}
}

// TestPermissionedTempKeepsTheBackendRoot pins the one path that is not
// cleaned: a temp entry with no directory goes where the backend puts it,
// and is gated as the literal "" (cleaning would make it ".").
func TestPermissionedTempKeepsTheBackendRoot(t *testing.T) {
	inner, pol := &pathRecorder{}, &argsRecorder{}
	ops := NewPermissionedFileOps(inner, pol)
	_, _ = ops.TempFile("", "t*")
	_, _ = ops.TempDir("", "t*")
	for i, args := range pol.seen {
		if args["path"] != "" {
			t.Errorf("check %d: path %v, want the literal \"\"", i, args["path"])
		}
	}
	if strings.Join(inner.got, ",") != "," {
		t.Errorf("inner operations handed %q, want two empty directories", inner.got)
	}
}

// TestPermissionedSymlinkToIsWhereTheLinkPoints pins a symlink's `to`: the
// target is what the link holds, read from the link's directory, so the
// policy is asked about the file it points at, from the working directory.
// The link holds the target cleaned, which points at the same file.
func TestPermissionedSymlinkToIsWhereTheLinkPoints(t *testing.T) {
	abs := t.TempDir() + "/x/../y" // not filepath.Join, which cleans
	for _, c := range []struct {
		name, target, link string
		wantTo, wantTarget string
	}{
		{"relative, from the link's directory", "../c/./d", "a/b//l", "a/c/d", filepath.FromSlash("../c/d")},
		{"relative, beside the link", "c", "a/l", "a/c", "c"},
		{"absolute, as it is", abs, "a/l", policy.CleanPath(abs), filepath.Clean(abs)},
		{"empty, as it is", "", "a/l", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			inner, pol := &pathRecorder{}, &argsRecorder{}
			_ = NewPermissionedFileOps(inner, pol).Symlink(c.target, c.link)
			wantLink := policy.CleanPath(c.link)
			if got := pol.seen[0]["path"]; got != wantLink {
				t.Errorf("checked path %v, want %q", got, wantLink)
			}
			if got := pol.seen[0]["to"]; got != c.wantTo {
				t.Errorf("checked to %v, want %q", got, c.wantTo)
			}
			if len(inner.got) != 2 || inner.got[0] != c.wantTarget || inner.got[1] != wantLink {
				t.Errorf("inner Symlink handed %q, want [%q %q]", inner.got, c.wantTarget, wantLink)
			}
		})
	}
}

// TestPermissionedFileOpsOpensThePathItChecked is why the clean path is the
// one opened, not only the one checked: past a symbolic link, the operating
// system walks `..` from where the link leads. allowed/lnk points outside
// allowed/; allowed/lnk/../secret2.jsonic is allowed/secret2.jsonic to the
// rule, and was the file beside the link's target to the operating system.
func TestPermissionedFileOpsOpensThePathItChecked(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a symbolic link needs a privilege on Windows")
	}
	dir := t.TempDir()
	root, elsewhere := filepath.Join(dir, "root"), filepath.Join(dir, "elsewhere")
	for _, d := range []string{filepath.Join(root, "allowed"), filepath.Join(elsewhere, "inner")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(elsewhere, "secret2.jsonic"), []byte("OUTSIDE"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(elsewhere, "inner"), filepath.Join(root, "allowed", "lnk")); err != nil {
		t.Fatal(err)
	}
	pol, err := policy.LoadInline(`{version: 1, name: "link", scopes: {fileops: {words: {default: "deny", rules: [
  {allow: ["read"], where: {path: ["` + root + `/allowed/**"]}}]}}}}`)
	if err != nil {
		t.Fatal(err)
	}
	ops := NewPermissionedFileOps(&capabilities.OSFileOps{}, pol)
	data, err := ops.ReadFile(root + "/allowed/lnk/../secret2.jsonic")
	if strings.Contains(string(data), "OUTSIDE") {
		t.Fatalf("the read left allowed/ through the link: %q", data)
	}
	if !os.IsNotExist(err) {
		t.Errorf("want allowed/secret2.jsonic not found, got %v", err)
	}
}

// TestNewPermissionedFileOpsWithoutAPolicy pins the no-policy answer: the
// file system as it was, not a wrapper that checks nothing.
func TestNewPermissionedFileOpsWithoutAPolicy(t *testing.T) {
	mem := capabilities.NewMem()
	if got := NewPermissionedFileOps(mem, nil); got != mem {
		t.Fatalf("no policy: %T, want the file system unwrapped", got)
	}
}

// TestPermissionedFileOpsAllowsThroughACompiledPolicy runs the wrapper over
// a profile the way a host builds one (policy.LoadInline): what the
// profile allows reaches the file system, and an uninstalled fileops
// scope refuses with the policy's own code.
func TestPermissionedFileOpsAllowsThroughACompiledPolicy(t *testing.T) {
	mem := capabilities.NewMem()
	allow, err := policy.LoadInline(`{name:"allow"}`)
	if err != nil {
		t.Fatal(err)
	}
	wrapped := NewPermissionedFileOps(mem, allow)
	if err := wrapped.WriteFile("/f", []byte("data"), 0o644); err != nil {
		t.Fatalf("WriteFile allow: %v", err)
	}
	if b, err := wrapped.ReadFile("/f"); err != nil || string(b) != "data" {
		t.Fatalf("ReadFile allow: %q / %v", b, err)
	}
	if err := wrapped.MkdirAll("/d", 0o755); err != nil {
		t.Fatalf("MkdirAll allow: %v", err)
	}
	if p, err := wrapped.ResolvePath("/f"); err != nil || p == "" {
		t.Fatalf("ResolvePath: %q / %v", p, err)
	}

	deny, err := policy.LoadInline(`{name:"deny" scopes:{fileops:{install:false}}}`)
	if err != nil {
		t.Fatal(err)
	}
	err = NewPermissionedFileOps(mem, deny).MkdirAll("/d2", 0o755)
	var d *policy.Denied
	if !errors.As(err, &d) || d.Code != policy.CodeCapabilityNotInstalled {
		t.Fatalf("mkdir under an uninstalled fileops scope: %v, want %s", err, policy.CodeCapabilityNotInstalled)
	}
}

// TestPermissionedFileOpsRefusesBeforeTheFileSystem drives every gated
// method under a policy that refuses: each answers the refusal itself, as
// it is, and the file system is never reached. ResolvePath is the one
// operation with no check (it reads nothing), and goes through.
func TestPermissionedFileOpsRefusesBeforeTheFileSystem(t *testing.T) {
	refusal := &policy.Denied{Code: policy.CodePermissionDenied, Scope: "fileops"}
	for _, c := range []struct {
		name string
		call func(capabilities.FileOps) error
	}{
		{"ReadFile", func(o capabilities.FileOps) error { _, err := o.ReadFile("f"); return err }},
		{"WriteFile", func(o capabilities.FileOps) error { return o.WriteFile("f", nil, 0o600) }},
		{"MkdirAll", func(o capabilities.FileOps) error { return o.MkdirAll("f", 0o755) }},
		{"Stat", func(o capabilities.FileOps) error { _, err := o.Stat("f", true); return err }},
		{"ReadDir", func(o capabilities.FileOps) error { _, err := o.ReadDir("f"); return err }},
		{"Remove", func(o capabilities.FileOps) error { return o.Remove("f", false) }},
		{"Rename", func(o capabilities.FileOps) error { return o.Rename("f", "g") }},
		{"Symlink", func(o capabilities.FileOps) error { return o.Symlink("f", "g") }},
		{"Link", func(o capabilities.FileOps) error { return o.Link("f", "g") }},
		{"Chmod", func(o capabilities.FileOps) error { return o.Chmod("f", 0o600) }},
		{"Chtimes", func(o capabilities.FileOps) error { return o.Chtimes("f", time.Time{}, time.Time{}) }},
		{"Truncate", func(o capabilities.FileOps) error { return o.Truncate("f", 0) }},
		{"Chown", func(o capabilities.FileOps) error { return o.Chown("f", 0, 0, true) }},
		{"XattrGet", func(o capabilities.FileOps) error { _, err := o.XattrGet("f", "user.k"); return err }},
		{"XattrSet", func(o capabilities.FileOps) error { return o.XattrSet("f", "user.k", nil) }},
		{"XattrList", func(o capabilities.FileOps) error { _, err := o.XattrList("f"); return err }},
		{"XattrRemove", func(o capabilities.FileOps) error { return o.XattrRemove("f", "user.k") }},
		{"TempFile", func(o capabilities.FileOps) error { _, err := o.TempFile("f", "t*"); return err }},
		{"TempDir", func(o capabilities.FileOps) error { _, err := o.TempDir("f", "t*"); return err }},
		{"Statfs", func(o capabilities.FileOps) error { _, err := o.Statfs("f"); return err }},
		{"Watch", func(o capabilities.FileOps) error {
			_, _, err := o.Watch("f", capabilities.WatchOpts{})
			return err
		}},
		{"Open", func(o capabilities.FileOps) error { _, err := o.Open("f", capabilities.OpenOpts{}); return err }},
		{"Lock", func(o capabilities.FileOps) error { _, err := o.Lock("f", false, false); return err }},
		{"Mmap", func(o capabilities.FileOps) error { _, err := o.Mmap("f", 0, 1, false); return err }},
	} {
		t.Run(c.name, func(t *testing.T) {
			inner, pol := &pathRecorder{}, &argsRecorder{deny: refusal}
			if err := c.call(NewPermissionedFileOps(inner, pol)); err != refusal {
				t.Errorf("answered %v, want the policy's refusal as it is", err)
			}
			if len(inner.got) != 0 {
				t.Errorf("the file system was reached with %q", inner.got)
			}
		})
	}
	inner := &pathRecorder{FileOps: capabilities.NewMem()}
	if _, err := NewPermissionedFileOps(inner, &argsRecorder{deny: refusal}).ResolvePath("f"); err != nil {
		t.Errorf("ResolvePath checks nothing, got %v", err)
	}
}

// TestPermissionedFileOpsChecksTheOperationItWillDo pins which operation
// the policy is asked about where a call can do either: an Open that can
// change the file (write, append, create or truncate) and a writable
// memory map are writes, and the rest are reads; every metadata change is
// a chmod; a temporary entry and a lock are writes, and a link is a link.
func TestPermissionedFileOpsChecksTheOperationItWillDo(t *testing.T) {
	for _, c := range []struct {
		name string
		call func(capabilities.FileOps)
		op   string
	}{
		{"Open to read", func(o capabilities.FileOps) { _, _ = o.Open("f", capabilities.OpenOpts{Read: true}) }, "read"},
		{"Open to write", func(o capabilities.FileOps) { _, _ = o.Open("f", capabilities.OpenOpts{Write: true}) }, "write"},
		{"Open to append", func(o capabilities.FileOps) { _, _ = o.Open("f", capabilities.OpenOpts{Append: true}) }, "write"},
		{"Open to create", func(o capabilities.FileOps) { _, _ = o.Open("f", capabilities.OpenOpts{Create: true}) }, "write"},
		{"Open to truncate", func(o capabilities.FileOps) { _, _ = o.Open("f", capabilities.OpenOpts{Truncate: true}) }, "write"},
		{"Mmap to read", func(o capabilities.FileOps) { _, _ = o.Mmap("f", 0, 1, false) }, "read"},
		{"Mmap to write", func(o capabilities.FileOps) { _, _ = o.Mmap("f", 0, 1, true) }, "write"},
		{"Chtimes", func(o capabilities.FileOps) { _ = o.Chtimes("f", time.Time{}, time.Time{}) }, "chmod"},
		{"Chown", func(o capabilities.FileOps) { _ = o.Chown("f", 0, 0, true) }, "chmod"},
		{"XattrSet", func(o capabilities.FileOps) { _ = o.XattrSet("f", "user.k", nil) }, "chmod"},
		{"XattrRemove", func(o capabilities.FileOps) { _ = o.XattrRemove("f", "user.k") }, "chmod"},
		{"XattrGet", func(o capabilities.FileOps) { _, _ = o.XattrGet("f", "user.k") }, "stat"},
		{"Truncate", func(o capabilities.FileOps) { _ = o.Truncate("f", 0) }, "write"},
		{"TempDir", func(o capabilities.FileOps) { _, _ = o.TempDir("", "t*") }, "write"},
		{"Lock", func(o capabilities.FileOps) { _, _ = o.Lock("f", true, false) }, "write"},
		{"Symlink", func(o capabilities.FileOps) { _ = o.Symlink("f", "g") }, "link"},
		{"Link", func(o capabilities.FileOps) { _ = o.Link("f", "g") }, "link"},
	} {
		t.Run(c.name, func(t *testing.T) {
			pol := &argsRecorder{}
			c.call(NewPermissionedFileOps(&pathRecorder{}, pol))
			if len(pol.ops) != 1 || pol.ops[0] != c.op {
				t.Errorf("checked %q, want %q", pol.ops, c.op)
			}
		})
	}
}
