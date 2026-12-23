package modules_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	lang "github.com/boru-lang/boru/lang/go"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// boru:vm is praxis's (praxis/go/modules/vm), and its tests are there; the
// tests here are of lang's host for it, whose sandboxes import lang's
// modules: a sandbox that imports boru:io may still not write, and the
// importer's policy holds the IO words a sandbox's own policy opens.

// newBoru is lang's language under pol (nil for none).
func newBoru(t *testing.T, pol policy.Policy) *lang.Boru {
	t.Helper()
	a, err := lang.New(lang.Options{Policy: pol})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// inTempDir runs the rest of the test in a directory of its own, so a
// write a policy failed to refuse lands there, not in the source tree, and
// answers whether that directory holds name once the test has run.
func inTempDir(t *testing.T) (holds func(name string) bool) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	return func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, name))
		return !errors.Is(err, fs.ErrNotExist)
	}
}

func TestVMRunDefaultSandboxBlocksWrite(t *testing.T) {
	holds := inTempDir(t)
	a := newBoru(t, nil)
	// Default Vm.run uses sandbox. Sandbox allows importing boru:io but
	// still denies the disk.write capability, so IO.write is blocked.
	out, err := a.Run(`(import "boru:vm") "import \"boru:io\" IO.write (make Pathon 'data') 'written'" Vm.run`)
	if err == nil {
		t.Fatalf("expected sandbox denial, got %v", out)
	}
	if !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("expected permission-denied error, got: %v", err)
	}
	if holds("data") {
		t.Error("the sandbox wrote the file it was refused")
	}
}

func TestVMAttenuationParentDenyWinsOnGlobal(t *testing.T) {
	// Parent denies disk.write globally; child policy lifts the cap
	// (default-allow global). Composition enforces: parent's deny
	// always wins, regardless of how the child is structured.
	parentPol, err := policy.LoadInline(`{
		name: "parent-deny-write"
		scopes: {
			global: {
				words: {
					default: "allow"
					rules: [{ deny: ["disk.write"] }]
				}
			}
			modules: {
				words: {
					default: "deny"
					rules: [{ allow: ["import"], where: { module: ["boru:vm", "boru:io"] } }]
				}
			}
		}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	holds := inTempDir(t)
	a := newBoru(t, parentPol)
	// Sub-engine: tries to write a file. Child policy is fully
	// permissive (default-allow everything) but the parent's
	// global.disk.write deny still applies via the composed wrapper.
	_, err = a.Run(`
		(import "boru:vm")
		{ scopes: { global: { words: { default: "allow" } }, fileops: { words: { default: "allow" } } } }
		"import \"boru:io\" 'data' IO.write (make Pathon 'boru-attenuation-test')"
		Vm.run-with
	`)
	if err == nil {
		t.Fatal("expected parent's global.disk.write deny to apply in sub-engine")
	}
	if !strings.Contains(err.Error(), "permission denied") || !strings.Contains(err.Error(), "disk.write") {
		t.Errorf("expected disk.write denial bubbled from parent: %v", err)
	}
	if holds("boru-attenuation-test") {
		t.Error("the sandbox wrote the file its importer refused")
	}
}

func TestVMAttenuationParentDenyRuleSurvives(t *testing.T) {
	// Parent has default-allow but a SPECIFIC deny rule for
	// reading /secret/*. Child has default-allow with no rules.
	// The composed policy must still deny /secret/* reads — this
	// is the case the earlier RequireSubset failed to catch
	// (PR #99 review).
	parentPol, err := policy.LoadInline(`{
		name: "parent-secret-deny"
		scopes: {
			global: { words: { default: "allow" } }
			modules: {
				words: {
					default: "deny"
					rules: [{ allow: ["import"], where: { module: ["boru:vm", "boru:io"] } }]
				}
			}
			fileops: {
				words: {
					default: "allow"
					rules: [{ deny: ["read"], where: { path: ["/secret/**"] } }]
				}
			}
		}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	a := newBoru(t, parentPol)
	// Child opens fileops with no rules — under the old subset
	// check this slipped through. With Compose, parent's deny rule
	// is consulted on every check and the read is declined.
	_, err = a.Run(`
		(import "boru:vm")
		{ scopes: { fileops: { words: { default: "allow" } } } }
		"import \"boru:io\" IO.read (make Pathon '/secret/credentials.txt')"
		Vm.run-with
	`)
	if err == nil {
		t.Fatal("expected parent's path-specific deny to survive composition")
	}
	// A read the policy let through would fail too, the file being absent,
	// so only the policy's own refusal will do.
	if !strings.Contains(err.Error(), "permission denied") || !strings.Contains(err.Error(), "/secret") {
		t.Errorf("expected /secret deny bubbled from parent: %v", err)
	}
}
