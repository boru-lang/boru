package native

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// NUR560: aontu reads an include itself, past the run's file operations, so
// an include is refused unless the run's file access is unrestricted
// (ruling 17 of design/CLI-BASE-LAYER.0.md).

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

// fsModeStore builds a context top whose __sys.fs holds one flag set true.
func fsModeStore(flag string) *StoreInstanceInfo {
	newStore := func(entries map[string]Value) *StoreInstanceInfo {
		si := &StoreInstanceInfo{TypeName: "Ideal/Store", Data: map[string]Value{}}
		for k, v := range entries {
			si.Set(k, v)
		}
		return si
	}
	storeVal := func(si *StoreInstanceInfo) Value { return NewStoreValue(nil, si) }
	return newStore(map[string]Value{
		"__sys": storeVal(newStore(map[string]Value{
			"fs": storeVal(newStore(map[string]Value{flag: NewBoolean(true)})),
		})),
	})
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

// TestAontuIncludeRefusalMatrix pins which file access is unrestricted, and
// the code each restriction refuses an include with: the default (the
// operating system's own file operations) and a module body modelled during
// a check let it through; a policy, a host's own file operations (memory,
// a zip archive, a mount), `__sys.fs` mem or overlay, and a check pass
// refuse it with permission_denied; no file capability at all refuses it
// with capability_not_installed. A source with no include is never refused.
func TestAontuIncludeRefusalMatrix(t *testing.T) {
	const include = `x: @"inc.aontu"`
	cases := []struct {
		name  string
		setup func(t *testing.T) *Registry
		want  string // the refusal's code; "" when the include is let through
	}{
		{"default", func(t *testing.T) *Registry { return seam5Reg(t) }, ""},
		{"check-modelled module body", func(t *testing.T) *Registry {
			r := seam5Reg(t)
			r.Check.ModelEffects = true
			return r
		}, ""},
		{"a host's own OS file operations", func(t *testing.T) *Registry {
			r := seam5Reg(t)
			SetHostFileOps(r, &capabilities.OSFileOps{})
			return r
		}, ""},
		{"policy", func(t *testing.T) *Registry {
			r, err := DefaultRegistryWithPolicy(loadPolicy(t, "trusted"))
			if err != nil {
				t.Fatal(err)
			}
			return r
		}, "permission_denied"},
		{"memory", func(t *testing.T) *Registry {
			r := seam5Reg(t)
			SetHostFileOps(r, capabilities.NewMem())
			return r
		}, "permission_denied"},
		{"zip archive", func(t *testing.T) *Registry {
			r := seam5Reg(t)
			SetHostFileOps(r, zipOps(t))
			return r
		}, "permission_denied"},
		{"mount", func(t *testing.T) *Registry {
			r := seam5Reg(t)
			registerIOWords(r)
			if _, err := seam5Run(r, `mount {read: (p:Pathon => [""])}`); err != nil {
				t.Fatal(err)
			}
			return r
		}, "permission_denied"},
		{"__sys.fs mem", func(t *testing.T) *Registry {
			r := seam5Reg(t)
			pushCtx(t, r, fsModeStore("mem"))
			return r
		}, "permission_denied"},
		{"__sys.fs overlay", func(t *testing.T) *Registry {
			r := seam5Reg(t)
			pushCtx(t, r, fsModeStore("overlay"))
			return r
		}, "permission_denied"},
		{"check pass", func(t *testing.T) *Registry {
			r := seam5Reg(t)
			r.Check.Mode = true
			return r
		}, "permission_denied"},
		{"file capability not installed", func(t *testing.T) *Registry {
			r := seam5Reg(t)
			if _, err := r.Capabilities.Delete(CapFileOps); err != nil {
				t.Fatal(err)
			}
			return r
		}, "capability_not_installed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := c.setup(t)
			if got := refusalCode(t, AontuIncludeRefusal(r, include, "parse_aontu")); got != c.want {
				t.Errorf("include refused with %q, want %q", got, c.want)
			}
			// A check pass refuses every include, whatever the file access;
			// the access itself is the default's there.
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
// and why, and how to get past it.
func TestAontuIncludesRefusedText(t *testing.T) {
	r := seam5Reg(t)
	SetHostFileOps(r, capabilities.NewMem())
	err := AontuIncludesRefused(r, "parse_aontu")
	var be *BoruError
	if !errors.As(err, &be) {
		t.Fatalf("not a BoruError: %v", err)
	}
	if be.Code != "permission_denied" ||
		!strings.Contains(be.Detail, "contains @, the mark of a file include") ||
		!strings.Contains(be.Detail, "file access is restricted") ||
		!strings.Contains(be.Hint, `write an @ inside an aontu string as \u0040`) ||
		!strings.Contains(be.Hint, "unrestricted file access") {
		t.Errorf("refusal reads %q: %q / %q", be.Code, be.Detail, be.Hint)
	}
}

// TestAontuGenerateBase pins that AontuGenerate reads a relative include
// against the base it is given, not the process's working directory, and
// that AontuParse reads it against the working directory.
func TestAontuGenerateBase(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "inc.aontu"), []byte("b: 2"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := AontuGenerate(dir, `x: @"inc.aontu"`)
	if err != nil {
		t.Fatalf("AontuGenerate: %v", err)
	}
	m, _ := out.(map[string]any)
	x, _ := m["x"].(map[string]any)
	if fmt.Sprint(x["b"]) != "2" {
		t.Errorf("AontuGenerate: x = %#v", m["x"])
	}
	// The working directory holds no inc.aontu, so the same source read
	// against it finds nothing.
	t.Chdir(t.TempDir())
	if _, err := AontuParse(`x: @"inc.aontu"`, nil); err == nil {
		t.Error("AontuParse read the include against the base, not the working directory")
	}
}
