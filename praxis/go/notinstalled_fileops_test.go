package praxis

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// TestNotInstalledFileOpsDeclinesEveryOperation drives every operation of
// the stub an uninstalled file capability answers: each fails with a
// *NotInstalledError, which a caller finds with errors.As and which names
// the operation and the path, and none panics. ResolvePath reads nothing,
// so it answers its argument unchanged.
func TestNotInstalledFileOpsDeclinesEveryOperation(t *testing.T) {
	var ops capabilities.FileOps = NotInstalledFileOps{}
	for _, c := range []struct {
		name, op string
		call     func() error
	}{
		{"ReadFile", "read", func() error { _, err := ops.ReadFile("p"); return err }},
		{"WriteFile", "write", func() error { return ops.WriteFile("p", []byte("y"), 0) }},
		{"MkdirAll", "mkdir", func() error { return ops.MkdirAll("p", 0) }},
		{"Stat", "stat", func() error { _, err := ops.Stat("p", false); return err }},
		{"ReadDir", "list", func() error { _, err := ops.ReadDir("p"); return err }},
		{"Remove", "remove", func() error { return ops.Remove("p", false) }},
		{"Rename", "rename", func() error { return ops.Rename("p", "q") }},
		{"Symlink", "link", func() error { return ops.Symlink("q", "p") }},
		{"Link", "link", func() error { return ops.Link("q", "p") }},
		{"Chmod", "chmod", func() error { return ops.Chmod("p", 0o600) }},
		{"Chtimes", "chmod", func() error { return ops.Chtimes("p", time.Unix(1, 0), time.Unix(1, 0)) }},
		{"Chown", "chown", func() error { return ops.Chown("p", -1, -1, true) }},
		{"XattrGet", "xattr-get", func() error { _, err := ops.XattrGet("p", "user.k"); return err }},
		{"XattrSet", "xattr-set", func() error { return ops.XattrSet("p", "user.k", nil) }},
		{"XattrList", "xattr-list", func() error { _, err := ops.XattrList("p"); return err }},
		{"XattrRemove", "xattr-remove", func() error { return ops.XattrRemove("p", "user.k") }},
		{"TempFile", "temp", func() error { _, err := ops.TempFile("p", "x-*"); return err }},
		{"TempDir", "temp", func() error { _, err := ops.TempDir("p", "x-*"); return err }},
		{"Statfs", "statfs", func() error { _, err := ops.Statfs("p"); return err }},
		{"Truncate", "write", func() error { return ops.Truncate("p", 0) }},
		{"Watch", "watch", func() error { _, _, err := ops.Watch("p", capabilities.WatchOpts{}); return err }},
		{"Open", "open", func() error { _, err := ops.Open("p", capabilities.OpenOpts{Read: true}); return err }},
		{"Lock", "lock", func() error { _, err := ops.Lock("p", false, true); return err }},
		{"Mmap", "mmap", func() error { _, err := ops.Mmap("p", 0, 0, false); return err }},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := c.call()
			var missing *NotInstalledError
			if !errors.As(err, &missing) {
				t.Fatalf("answered %T (%v), want a *NotInstalledError", err, err)
			}
			msg := err.Error()
			if !strings.HasPrefix(msg, "fileops."+c.op+" denied: ") ||
				!strings.Contains(msg, "capability not installed") || !strings.Contains(msg, `path="p"`) {
				t.Errorf("message %q does not name fileops.%s, the refusal and the path", msg, c.op)
			}
		})
	}
	if p, err := ops.ResolvePath("/x"); err != nil || p != "/x" {
		t.Errorf("ResolvePath = %q, %v; want the path unchanged", p, err)
	}
}

// TestNotInstalledErrorNamesTheOperation pins the message's shape, which
// the CLI shows as the error's detail: the scope and operation refused,
// why, and the path.
func TestNotInstalledErrorNamesTheOperation(t *testing.T) {
	_, err := NotInstalledFileOps{}.ReadFile("a/b")
	const want = `fileops.read denied: fileops capability not installed (policy uninstalled it; path="a/b")`
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %s", err, want)
	}
}
