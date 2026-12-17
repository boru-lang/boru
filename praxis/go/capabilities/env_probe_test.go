package capabilities

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// OSEnvOps reads the real process environment: a set name answers its
// value, an unset one answers false, and All lists the names.
func TestOSEnvOps(t *testing.T) {
	const name = "PRAXIS_CAPABILITIES_TEST_VAR"
	t.Setenv(name, "set")
	env := OSEnvOps{}
	if v, ok := env.Get(name); !ok || v != "set" {
		t.Errorf("Get(%s) = (%q, %v), want (\"set\", true)", name, v, ok)
	}
	if _, ok := env.Get(name + "_UNSET"); ok {
		t.Error("an unset name must answer false")
	}
	if !slices.Contains(env.All(), name) {
		t.Errorf("All() lacks %s", name)
	}
}

// An empty value is a real value, distinct from unset.
func TestOSEnvOpsEmptyValueIsSet(t *testing.T) {
	const name = "PRAXIS_CAPABILITIES_TEST_EMPTY"
	t.Setenv(name, "")
	if v, ok := (OSEnvOps{}).Get(name); !ok || v != "" {
		t.Errorf("Get(%s) = (%q, %v), want (\"\", true)", name, v, ok)
	}
}

// MapEnvOps answers from its map alone, and lists the names sorted so a
// spec that prints them is deterministic.
func TestMapEnvOps(t *testing.T) {
	env := MapEnvOps{Vars: map[string]string{"B": "2", "A": "1", "EMPTY": ""}}
	if v, ok := env.Get("A"); !ok || v != "1" {
		t.Errorf("Get(A) = (%q, %v), want (\"1\", true)", v, ok)
	}
	if v, ok := env.Get("EMPTY"); !ok || v != "" {
		t.Errorf("Get(EMPTY) = (%q, %v), want (\"\", true)", v, ok)
	}
	if _, ok := env.Get("HOME"); ok {
		t.Error("a name outside the map must answer false, whatever the process holds")
	}
	if got := env.All(); !slices.Equal(got, []string{"A", "B", "EMPTY"}) {
		t.Errorf("All() = %v, want [A B EMPTY]", got)
	}
	if got := (MapEnvOps{}).All(); len(got) != 0 {
		t.Errorf("an empty map lists %v, want nothing", got)
	}
}

// OSStreamProbe answers false for an endpoint that is not a file (the
// host redirected the stream) and for a file that is not a terminal.
func TestOSStreamProbe(t *testing.T) {
	probe := OSStreamProbe{}
	if probe.IsTerminal("stdout", &bytes.Buffer{}) {
		t.Error("a buffer is not a terminal")
	}
	if probe.IsTerminal("stdout", nil) {
		t.Error("no endpoint is not a terminal")
	}
	f, err := os.Create(filepath.Join(t.TempDir(), "out.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if probe.IsTerminal("stdout", f) {
		t.Error("a regular file is not a terminal")
	}
}

// FixedStreamProbe answers from its map by stream name, ignoring the
// endpoint; a name absent from the map answers false.
func TestFixedStreamProbe(t *testing.T) {
	probe := FixedStreamProbe{Terminal: map[string]bool{"stdout": true, "stderr": false}}
	if !probe.IsTerminal("stdout", nil) {
		t.Error("stdout is scripted as a terminal")
	}
	if probe.IsTerminal("stderr", os.Stderr) {
		t.Error("stderr is scripted as not a terminal")
	}
	if probe.IsTerminal("stdin", os.Stdin) {
		t.Error("a stream absent from the map must answer false")
	}
	if (FixedStreamProbe{}).IsTerminal("stdout", nil) {
		t.Error("the zero probe answers false for every stream")
	}
}
