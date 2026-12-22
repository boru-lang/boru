package native

import (
	"errors"
	"testing"
	"time"

	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// TestPermissionedFileOpsNewMethodsAllow exercises the delegate path of every
// new gated method under a policy that permits fileops.
func TestPermissionedFileOpsNewMethodsAllow(t *testing.T) {
	mem := capabilities.NewMem()
	if err := mem.WriteFile("f.txt", []byte("hi"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := mem.MkdirAll("d", 0755); err != nil {
		t.Fatal(err)
	}
	if err := mem.WriteFile("d/a.txt", []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	ops := NewPermissionedFileOps(mem, loadPolicy(t, "trusted"))

	if _, err := ops.Stat("f.txt", false); err != nil {
		t.Errorf("stat: %v", err)
	}
	if _, err := ops.ReadDir("d"); err != nil {
		t.Errorf("readdir: %v", err)
	}
	if err := ops.Rename("f.txt", "g.txt"); err != nil {
		t.Errorf("rename: %v", err)
	}
	if err := ops.Symlink("g.txt", "sl"); err != nil {
		t.Errorf("symlink: %v", err)
	}
	if err := ops.Link("g.txt", "hl"); err != nil {
		t.Errorf("link: %v", err)
	}
	if err := ops.Chmod("g.txt", 0600); err != nil {
		t.Errorf("chmod: %v", err)
	}
	if err := ops.Chtimes("g.txt", time.Unix(1, 0), time.Unix(1, 0)); err != nil {
		t.Errorf("chtimes: %v", err)
	}
	if err := ops.Truncate("g.txt", 1); err != nil {
		t.Errorf("truncate: %v", err)
	}
	if err := ops.Remove("d/a.txt", false); err != nil {
		t.Errorf("remove: %v", err)
	}
}

// TestPermissionedFileOpsNewMethodsDeny exercises the gate-compile failure branch of
// every new method under a policy that denies fileops.
func TestPermissionedFileOpsNewMethodsDeny(t *testing.T) {
	ops := NewPermissionedFileOps(capabilities.NewMem(), loadPolicy(t, "sandbox"))
	assertDenied := func(name string, err error) {
		t.Helper()
		var d *policy.Denied
		if !errors.As(err, &d) {
			t.Errorf("%s: expected *policy.Denied, got %T (%v)", name, err, err)
		}
	}
	_, sErr := ops.Stat("f.txt", false)
	assertDenied("stat", sErr)
	_, rdErr := ops.ReadDir("d")
	assertDenied("readdir", rdErr)
	assertDenied("remove", ops.Remove("f.txt", false))
	assertDenied("rename", ops.Rename("a", "b"))
	assertDenied("symlink", ops.Symlink("a", "b"))
	assertDenied("link", ops.Link("a", "b"))
	assertDenied("chmod", ops.Chmod("a", 0600))
	assertDenied("chtimes", ops.Chtimes("a", time.Unix(1, 0), time.Unix(1, 0)))
	assertDenied("truncate", ops.Truncate("a", 0))
}
