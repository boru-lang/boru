package praxis

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// NUR560: aontu reads an include itself, past the run's file operations, so
// an include is refused unless the run's file access is unrestricted
// (ruling 17 of design/CLI-BASE-LAYER.0.md). The language's own tests run
// the refusal through `parse aontu` (lang/go/test,
// parselang_aontu_include_test.go) and boru:model's through the module
// (praxis/sdk/go/model).

// TestAontuIncludes pins the include test: any '@' byte counts, inside a
// string or a comment too, and a source with none never includes a file.
func TestAontuIncludes(t *testing.T) {
	cases := []struct {
		src  string
		want bool
	}{
		{``, false},
		{`a: 1 b: { c: "two" }`, false},
		{`x: @"inc.aontu"`, true},
		{`x: "mail@example.com"`, true},
		{"# a comment with @ in it\na: 1", true},
	}
	for _, c := range cases {
		if got := AontuIncludes(c.src); got != c.want {
			t.Errorf("AontuIncludes(%q) = %v, want %v", c.src, got, c.want)
		}
	}
}

// zipOps builds a FileOps over a one-file zip archive.
func zipOps(t *testing.T) capabilities.FileOps {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("inc.aontu")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("b: 2")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	ops, err := capabilities.NewZip(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return ops
}

// diskOps is file operations of a host's own that read the disk, as the
// operating system's do: what IO.mount installs, a program's handlers in
// front of the file operations it found. They are not the operating
// system's own, so they restrict file access though every read reaches
// the same disk.
type diskOps struct{ *capabilities.OSFileOps }

// refusalCode is the code of err's BoruError, or "" when err is nil.
func refusalCode(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var be *core.BoruError
	if !errors.As(err, &be) {
		t.Fatalf("refusal is not a BoruError: %T %v", err, err)
	}
	return be.Code
}

// TestAontuIncludeRefusalMatrix pins which file access is unrestricted, and
// the code each restriction refuses an include with: the operating
// system's own file operations, and a module body modelled during a check,
// let it through; a policy, even trusted, a host's own file operations
// (memory, a zip archive, file operations that read the disk as a mount's
// do), `__sys.fs` mem or overlay, and a check pass refuse it with
// permission_denied; no file capability at all — none installed, or a
// policy that uninstalls it — refuses it with capability_not_installed. A
// source with no include is never refused.
func TestAontuIncludeRefusalMatrix(t *testing.T) {
	const include = `x: @"inc.aontu"`
	osFS := func(t *testing.T) *core.Registry {
		r := newRegistry(t)
		SetHostFileOps(r, &capabilities.OSFileOps{})
		return r
	}
	underPolicy := func(t *testing.T, p policy.Policy) *core.Registry {
		r := newRegistry(t)
		SetHostPolicy(r, p)
		SetHostFileOps(r, &capabilities.OSFileOps{})
		return r
	}
	cases := []struct {
		name  string
		setup func(t *testing.T) *core.Registry
		want  string // the refusal's code; "" when the include is let through
	}{
		{"the operating system's file operations", osFS, ""},
		{"check-modelled module body", func(t *testing.T) *core.Registry {
			r := osFS(t)
			r.Check.ModelEffects = true
			return r
		}, ""},
		{"trusted policy", func(t *testing.T) *core.Registry {
			trusted, err := policy.Load("trusted")
			if err != nil {
				t.Fatal(err)
			}
			return underPolicy(t, trusted)
		}, "permission_denied"},
		{"memory", func(t *testing.T) *core.Registry {
			r := newRegistry(t)
			SetHostFileOps(r, capabilities.NewMem())
			return r
		}, "permission_denied"},
		{"zip archive", func(t *testing.T) *core.Registry {
			r := newRegistry(t)
			SetHostFileOps(r, zipOps(t))
			return r
		}, "permission_denied"},
		{"a host's own file operations over the disk", func(t *testing.T) *core.Registry {
			r := newRegistry(t)
			SetHostFileOps(r, diskOps{&capabilities.OSFileOps{}})
			return r
		}, "permission_denied"},
		{"__sys.fs mem", func(t *testing.T) *core.Registry {
			r := osFS(t)
			pushContext(t, r, sysFs(map[string]core.Value{"mem": core.NewBoolean(true)}))
			return r
		}, "permission_denied"},
		{"__sys.fs overlay", func(t *testing.T) *core.Registry {
			r := osFS(t)
			pushContext(t, r, sysFs(map[string]core.Value{"overlay": core.NewBoolean(true)}))
			return r
		}, "permission_denied"},
		{"check pass", func(t *testing.T) *core.Registry {
			r := osFS(t)
			r.Check.Mode = true
			return r
		}, "permission_denied"},
		{"no file capability", newRegistry, "capability_not_installed"},
		{"a policy that uninstalls the file capability", func(t *testing.T) *core.Registry {
			return underPolicy(t, uninstalledPolicy(t))
		}, "capability_not_installed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := c.setup(t)
			if got := refusalCode(t, AontuIncludeRefusal(r, include, "parse_aontu")); got != c.want {
				t.Errorf("include refused with %q, want %q", got, c.want)
			}
			// A check pass refuses every include, whatever the file access;
			// the access itself is the operating system's there.
			unrestricted := c.want == "" || c.name == "check pass"
			if got := FileAccessUnrestricted(r); got != unrestricted {
				t.Errorf("FileAccessUnrestricted = %v, want %v", got, unrestricted)
			}
			// A source with no include is never refused.
			if err := AontuIncludeRefusal(r, `a: 1`, "parse_aontu"); err != nil {
				t.Errorf("a source with no include was refused: %v", err)
			}
		})
	}
}

// TestAontuIncludesRefusedText pins what a refusal says: what was refused
// and why, which word refused it, and how to get past it.
func TestAontuIncludesRefusedText(t *testing.T) {
	r := newRegistry(t)
	SetHostFileOps(r, capabilities.NewMem())
	err := AontuIncludesRefused(r, "new")
	var be *core.BoruError
	if !errors.As(err, &be) {
		t.Fatalf("not a BoruError: %v", err)
	}
	if be.Code != "permission_denied" || be.Src != "new" ||
		!strings.Contains(be.Detail, "contains @, the mark of a file include") ||
		!strings.Contains(be.Detail, "file access is restricted") ||
		!strings.Contains(be.Hint, `write an @ inside an aontu string as \u0040`) ||
		!strings.Contains(be.Hint, "unrestricted file access") {
		t.Errorf("refusal reads %q (%s): %q / %q", be.Code, be.Src, be.Detail, be.Hint)
	}
}
