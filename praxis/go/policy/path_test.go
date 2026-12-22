package policy

import (
	"errors"
	"reflect"
	"runtime"
	"testing"
)

// TestCleanPath pins the spelling a rule over paths is matched against
// (NUR562): `.` and `..` resolved, repeated separators collapsed, forward
// slashes; "" left as the literal it is.
func TestCleanPath(t *testing.T) {
	cases := map[string]string{
		"":                           "",
		"allowed/x":                  "allowed/x",
		"allowed/../secret":          "secret",
		"./allowed/x":                "allowed/x",
		"allowed//x/":                "allowed/x",
		"allowed/./x/..":             "allowed",
		"../x":                       "../x",
		".":                          ".",
		"a/..":                       ".",
		"/srv/data/../../etc/passwd": "/etc/passwd",
		"/srv//data/./x":             "/srv/data/x",
	}
	if runtime.GOOS == "windows" {
		// Either slash separates on Windows, so a backslash `..` is resolved
		// too, and the result is written with forward slashes.
		cases[`allowed\..\secret`] = "secret"
		cases[`C:\srv\data\..\x`] = "C:/srv/x"
	} else {
		// Elsewhere a backslash is a character of a name, not a separator.
		cases[`allowed\..\secret`] = `allowed\..\secret`
	}
	for in, want := range cases {
		if got := CleanPath(in); got != want {
			t.Errorf("CleanPath(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestCheckMatchesFileopsPathsInCleanForm pins the evaluator's half: a
// fileops check matches `path` and `to` in clean form, whoever asks — the
// rule `allowed/**` no longer admits allowed/../secret, and now admits
// ./allowed/x — and a refusal carries the clean form, while the caller's
// map is left as it was.
func TestCheckMatchesFileopsPathsInCleanForm(t *testing.T) {
	p, err := LoadInline(`{
  version: 1
  name: "allowed-only"
  scopes: {
    fileops: { words: { default: "deny", rules: [
      { allow: ["read"], where: { path: ["allowed/**"] } }
      { allow: ["rename"], where: { path: ["allowed/**"], to: ["allowed/**"] } }
    ] } }
    network: { words: { default: "deny", rules: [
      { allow: ["connect"], where: { path: ["allowed/**"] } }
    ] } }
  }
}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name      string
		op        string
		args      Args
		allowed   bool
		deniedArg string // the clean path a refusal carries
	}{
		{"a path under the rule", "read", Args{"path": "allowed/x"}, true, ""},
		{"a ./ path under the rule", "read", Args{"path": "./allowed/x"}, true, ""},
		{"a .. path that leaves the rule", "read", Args{"path": "allowed/../secret"}, false, "secret"},
		{"a rename to a .. path that leaves", "rename", Args{"path": "allowed/x", "to": "allowed/../out"}, false, "allowed/x"},
		{"a rename from a .. path that leaves", "rename", Args{"path": "allowed/../in", "to": "allowed/y"}, false, "in"},
		{"a rename with both paths written loosely", "rename", Args{"path": "./allowed/x", "to": "allowed//y/"}, true, ""},
		// A predicate on an argument the caller did not supply passes, as it
		// always has (whereKeyMatches); there is nothing to clean.
		{"no path argument at all", "read", Args{}, true, ""},
		{"a path that is not a string", "read", Args{"path": 7}, false, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := make(Args, len(c.args))
			for k, v := range c.args {
				before[k] = v
			}
			err := p.Check("fileops", c.op, c.args)
			if (err == nil) != c.allowed {
				t.Fatalf("Check = %v, want allowed=%v", err, c.allowed)
			}
			for k, v := range before {
				if c.args[k] != v {
					t.Errorf("the caller's args[%q] became %v, was %v", k, c.args[k], v)
				}
			}
			if c.deniedArg == "" {
				return
			}
			var d *Denied
			if !errors.As(err, &d) {
				t.Fatalf("want *Denied, got %T", err)
			}
			if d.Args["path"] != c.deniedArg {
				t.Errorf("refusal carries path %v, want %q", d.Args["path"], c.deniedArg)
			}
		})
	}
	// Only the fileops scope's paths are files: another scope's argument
	// named path is matched as it is written.
	if err := p.Check("network", "connect", Args{"path": "allowed/../x"}); err != nil {
		t.Errorf("a network argument is not a file path, and is matched as written: %v", err)
	}
}

// TestMatchedArgs pins the arguments a check matches: a fileops check's
// paths cleaned, another scope's arguments as given, even one named path.
func TestMatchedArgs(t *testing.T) {
	if got := MatchedArgs("fileops", Args{"path": "a/../b"}); got["path"] != "b" {
		t.Errorf("fileops path matched as %v, want b", got["path"])
	}
	other := Args{"path": "a/../b"}
	if got := MatchedArgs("network", other); reflect.ValueOf(got).Pointer() != reflect.ValueOf(other).Pointer() {
		t.Errorf("a network check's args were changed: %v", got)
	}
}

// TestCleanPathArgsCopiesOnWrite pins cleanPathArgs' map handling: a map
// whose paths are clean is returned as it is, and one with a path to clean
// is copied once, however many of its paths change.
func TestCleanPathArgsCopiesOnWrite(t *testing.T) {
	clean := Args{"path": "a/b", "to": "c"}
	if got := cleanPathArgs(clean); reflect.ValueOf(got).Pointer() != reflect.ValueOf(clean).Pointer() {
		t.Errorf("args already clean were copied: %v", got)
	}
	dirty := Args{"path": "a/./b", "to": "c/../d", "bytes": int64(3)}
	got := cleanPathArgs(dirty)
	if reflect.ValueOf(got).Pointer() == reflect.ValueOf(dirty).Pointer() {
		t.Fatal("args with a path to clean were not copied")
	}
	if got["path"] != "a/b" || got["to"] != "d" || got["bytes"] != int64(3) {
		t.Errorf("cleaned args %v", got)
	}
	if dirty["path"] != "a/./b" || dirty["to"] != "c/../d" {
		t.Errorf("the caller's args were written: %v", dirty)
	}
}
