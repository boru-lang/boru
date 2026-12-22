package native

import (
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

// argsRecorder is a policy that allows every check and records the
// arguments of each.
type argsRecorder struct {
	policy.Policy
	seen []policy.Args
}

func (a *argsRecorder) Check(_, _ string, args policy.Args) error {
	a.seen = append(a.seen, args)
	return nil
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

// TestPathRuleMatchesTheCleanPath is the bypass from a program: a run that
// may read only under allowed/ read the secret beside it by naming
// allowed/../secret.jsonic, directly, by an absolute path, or through a
// jsonic include; and ./allowed/y.jsonic, which is under allowed/, was
// refused, directly and through an include.
func TestPathRuleMatchesTheCleanPath(t *testing.T) {
	dir := t.TempDir()
	jincFiles(t, dir)
	for name, body := range map[string]string{
		"allowed/t.jsonic": `{ x: @"allowed/../secret.jsonic" }`,
		"allowed/u.jsonic": `{ x: @"./allowed/y.jsonic" }`,
	} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	slashDir := filepath.ToSlash(dir)
	pol, err := policy.LoadInline(`{version: 1, name: "allowed-only", scopes: {fileops: {words: {default: "deny", rules: [
  {allow: ["read", "stat", "list"], where: {path: ["allowed/**", "` + policy.CleanPath(dir) + `/allowed/**"]}}]}}}}`)
	if err != nil {
		t.Fatal(err)
	}
	r, err := DefaultRegistryWithPolicy(pol)
	if err != nil {
		t.Fatal(err)
	}

	for _, p := range []string{"allowed/../secret.jsonic", slashDir + "/allowed/../secret.jsonic"} {
		_, _, err = runMiscCovWith(t, r, `read (make Pathon "`+p+`")`)
		if got := refusalCode(t, err); got != "permission_denied" {
			t.Errorf("read %s: code %q, want permission_denied (err %v)", p, got, err)
		}
		if err != nil && strings.Contains(err.Error(), "TOP-SECRET") {
			t.Errorf("read %s: the refusal carries the secret: %v", p, err)
		}
	}
	_, _, err = runMiscCovWith(t, r, `read (make Pathon "allowed/t.jsonic")`)
	wantIncludeRefused(t, err, "secret.jsonic")

	for prog, want := range map[string]string{
		`read (make Pathon "./allowed/y.jsonic") get 'ok'`:       "7",
		`read (make Pathon "allowed/u.jsonic") get 'x' get 'ok'`: "7",
	} {
		if out, _, err := runMiscCovWith(t, r, prog); err != nil || out != want {
			t.Errorf("%s: %s, %v; want %s", prog, out, err, want)
		}
	}
}

// TestFileModuleKey pins the name a file module has for the policy: its
// ref cleaned as a path, keeping the `./` a ref relative to its importer
// starts with, so a ref already clean names the module it always did.
func TestFileModuleKey(t *testing.T) {
	cases := map[string]string{
		"./lib.boru":            "./lib.boru",
		"./vetted/lib.boru":     "./vetted/lib.boru",
		"./vetted/./lib.boru":   "./vetted/lib.boru",
		"./vetted/../evil.boru": "./evil.boru",
		"./vetted//lib.boru":    "./vetted/lib.boru",
		"./a/../../x.boru":      "../x.boru",
		"../shared/x.boru":      "../shared/x.boru",
		"../shared/../x.boru":   "../x.boru",
		"./x/..":                ".",
		"./..":                  "..",
		"/abs/./m/../x.boru":    "/abs/x.boru",
	}
	if runtime.GOOS == "windows" {
		cases[`.\lib.boru`] = "./lib.boru"
		cases[`.\vetted\..\evil.boru`] = "./evil.boru"
	}
	for ref, want := range cases {
		if got := fileModuleKey(ref); got != want {
			t.Errorf("fileModuleKey(%q) = %q, want %q", ref, got, want)
		}
	}
}
