package lang

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// TestNUR562FileModuleRefIsMatchedClean pins NUR562's half for imports. A
// file module is named, for the policy, by its ref in clean form, keeping
// the `./` of a ref relative to its importer (praxis/go/loader's
// fileModuleKey): a rule over refs admitting `./vetted/**` used to admit
// `./vetted/../evil.boru`, which reads evil.boru beside vetted/. The import
// check, the module's own subscope and its per-export gates all take the
// clean ref, so one profile entry names a module however its import spells
// it.
func TestNUR562FileModuleRefIsMatchedClean(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"vetted/ok.boru": "def twice fn [[n:Integer] [Integer] [n mul 2]]\nexport \"Ok\" {twice: twice/v}\n",
		"evil.boru":      "export \"Evil\" {v: 666}\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	load := func(src string) policy.Policy {
		t.Helper()
		pol, err := policy.LoadAuto(src)
		if err != nil {
			t.Fatalf("policy %s: %v", src, err)
		}
		return pol
	}
	vettedOnly := load(`{version:1 name:"vetted" extends:"read-only" scopes:{modules:{words:{rules:[
  {deny:["import"] where:{kind:["file"]}}
  {allow:["import"] where:{kind:["file"] module:["./vetted/**"]}}]}}}}`)
	noCalls := load(`{version:1 name:"nocalls" extends:"read-only" scopes:{modules:{scopes:{"./vetted/ok.boru":{words:{default:"deny"}}}}}}`)
	pinned := load(`{version:1 name:"pin" extends:"read-only" scopes:{modules:{scopes:{"./vetted/ok.boru":{install:false}}}}}`)
	for _, c := range []struct {
		name, src string
		pol       policy.Policy
		want      string // a value, or the refusal's code
	}{
		{"a vetted module", `import "./vetted/ok.boru" Ok.twice 21`, vettedOnly, "[42]"},
		{"a vetted module, spelt loosely", `import "./vetted/./ok.boru" Ok.twice 21`, vettedOnly, "[42]"},
		{"an unvetted module", `import "./evil.boru" Evil.v`, vettedOnly, "permission_denied"},
		{"an unvetted module through vetted/..", `import "./vetted/../evil.boru" Evil.v`, vettedOnly, "permission_denied"},
		{"its export gate, spelt as the profile does", `import "./vetted/ok.boru" Ok.twice 21`, noCalls, "permission_denied"},
		{"its export gate, spelt loosely", `import "./vetted//ok.boru" Ok.twice 21`, noCalls, "permission_denied"},
		{"its subscope, spelt loosely", `import "./vetted/x/../ok.boru" 1`, pinned, "capability_not_installed"},
	} {
		a, err := New(Options{Policy: c.pol, BaseDir: dir})
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		out, err := a.Run(c.src)
		if err != nil {
			// A per-export gate answers the checker's *policy.Denied as it
			// is (core.policyGateModuleCallReg); every other refusal here is
			// a *core.BoruError. Both carry the code, the Denied's in its
			// namespaced spelling (policy.CodePermissionDenied).
			var be *core.BoruError
			var d *policy.Denied
			switch {
			case errors.As(err, &be):
				got = be.Code
			case errors.As(err, &d):
				got = strings.TrimPrefix(d.Code, "boru/")
			default:
				got = fmt.Sprintf("uncoded %v", err)
			}
		} else {
			got = fmt.Sprint(out)
		}
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
