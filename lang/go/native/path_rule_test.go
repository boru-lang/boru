package native

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/boru-lang/boru/praxis/go/policy"
)

// NUR562: a rule over paths is matched against the path in clean form
// (policy.CleanPath), and the file operation is handed that same path. A
// rule used to be matched against the path as written, where `**` matches
// `..` as readily as a name: under `allow read where path ["allowed/**"]`,
// reading `allowed/../secret` read the file beside allowed/, and
// `./allowed/x` was refused. The wrapper's own tests are praxis's
// (praxis/go/permissioned_fileops_test.go); these are a program's reads
// and the key a file module has for the policy.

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
