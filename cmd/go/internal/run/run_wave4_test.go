// Wave-4 coverage for the run subcommand: the Command wrapper and
// SetVersion, the -version flag, script-file execution and its read
// error, the permission-flag and --options error arms, and the no-
// source REPL drop-in.
package run

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boru-lang/boru/cmd/go/internal/repl"
)

func TestW4CommandMethodsAndSetVersion(t *testing.T) {
	orig := Version
	defer SetVersion(orig)
	SetVersion("7.7.7-w4")

	c := New()
	if c.Name() != "run" {
		t.Errorf("Name() = %q, want run", c.Name())
	}
	if c.Synopsis() == "" {
		t.Error("Synopsis() is empty")
	}

	var stdout, stderr bytes.Buffer
	code := c.Run([]string{"-version"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("Run(-version) = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "boru 7.7.7-w4") {
		t.Errorf("stdout = %q, want the injected version", stdout.String())
	}
}

func TestW4ExecuteUsageOnHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Execute([]string{"-h"}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("Execute(-h) = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "Usage: boru [options]") {
		t.Errorf("stderr = %q, want the usage text", stderr.String())
	}
}

func TestW4ExecuteScriptFile(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "w4.boru")
	if err := os.WriteFile(script, []byte("4 mul 10"), 0644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := Execute([]string{script}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("Execute(script) = %d, want 0; stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "40") {
		t.Errorf("stdout = %q, want 40", stdout.String())
	}
}

func TestW4ExecuteScriptFileMissing(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Execute([]string{filepath.Join(t.TempDir(), "zz-missing.boru")}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("Execute(missing script) = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "error:") {
		t.Errorf("stderr = %q, want a read error", stderr.String())
	}
}

func TestW4ExecutePermsConflict(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Execute([]string{"--perms", "none", "--perms-inline", "{}", "-e", "1 add 2"}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("Execute(perms conflict) = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "mutually exclusive") {
		t.Errorf("stderr = %q, want mutual-exclusion error", stderr.String())
	}
}

func TestW4ExecuteOptionsParseError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Execute([]string{"--options", "{{", "-e", "1"}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("Execute(bad --options) = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "error:") {
		t.Errorf("stderr = %q, want a parse error", stderr.String())
	}
}

func TestW4ExecuteOptionsApplyError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Execute([]string{"--options", "zz-unknown:1", "-e", "1"}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("Execute(unknown option) = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "unknown option") {
		t.Errorf("stderr = %q, want unknown-option error", stderr.String())
	}
}

func TestW4ExecuteOptionsValid(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Execute([]string{"--options", "tape:initial:1024", "-e", "1 add 2"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("Execute(valid --options) = %d, want 0; stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "3") {
		t.Errorf("stdout = %q, want 3", stdout.String())
	}
}

// With no source the command drops into the REPL under the policy the
// flags name, or the environment's — the one a script would run under —
// and with the command's error stream. A policy that cannot be loaded ends
// the command before a line is read.
func TestExecuteREPLDropInRunsUnderThePolicy(t *testing.T) {
	t.Setenv("BORU_RUN_TEST_NAME", "seen")
	lines := "import \"boru:io\"\nIO.env \"BORU_RUN_TEST_NAME\"\nIO.write IO.stderr \"to the error stream\\n\"\n"
	dropIn := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := Execute(args, strings.NewReader(lines), &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	code, out, errOut := dropIn()
	if code != 0 || !strings.Contains(out, "\n'seen'\n") || errOut != "to the error stream\n" {
		t.Errorf("with no policy: status %d, output %q, error stream %q; want the name's value, and the text on the error stream", code, out, errOut)
	}
	if code, out, _ := dropIn("--perms", "sandbox"); code != 0 || !strings.Contains(out, "\nNone\n") || strings.Contains(out, "seen") {
		t.Errorf("under --perms sandbox: status %d, output %q; want no environment", code, out)
	}
	t.Setenv("BORU_POLICY", "sandbox")
	if code, out, _ := dropIn(); code != 0 || !strings.Contains(out, "\nNone\n") || strings.Contains(out, "seen") {
		t.Errorf("under BORU_POLICY=sandbox: status %d, output %q; want no environment", code, out)
	}

	t.Setenv("BORU_POLICY", "")
	code, out, errOut = dropIn("--perms", "no-such-profile")
	if code != 1 || out != "" || !strings.HasPrefix(errOut, "error: policy: ") {
		t.Errorf("a policy that cannot be loaded: status %d, output %q, error stream %q; want status 1 and the refusal alone", code, out, errOut)
	}
}

// The REPL the command drops into is started with the command's streams,
// the directory -r names for the SDK words' models, and the policy.
func TestExecuteREPLDropInOptions(t *testing.T) {
	orig := replStart
	t.Cleanup(func() { replStart = orig })
	var got repl.Options
	var gotIn io.Reader
	var gotOut io.Writer
	replStart = func(in io.Reader, out io.Writer, o repl.Options) { gotIn, gotOut, got = in, out, o }

	stdin := strings.NewReader("")
	var stdout, stderr bytes.Buffer
	models := t.TempDir()
	if code := Execute([]string{"-r", models, "--perms", "sandbox"}, stdin, &stdout, &stderr); code != 0 {
		t.Fatalf("Execute(no source) = %d, want 0; stderr: %s", code, stderr.String())
	}
	if gotIn != io.Reader(stdin) || gotOut != io.Writer(&stdout) || got.Err != io.Writer(&stderr) {
		t.Errorf("the REPL was started with other streams than the command's")
	}
	if got.RegistryPath != models {
		t.Errorf("the REPL's model directory is %q, want %q", got.RegistryPath, models)
	}
	if got.Policy == nil || got.Policy.Name() != "sandbox" {
		t.Errorf("the REPL's policy is %v, want the sandbox profile", got.Policy)
	}
	if !strings.HasPrefix(stdout.String(), "boru ") {
		t.Errorf("stdout = %q, want the version banner before the REPL starts", stdout.String())
	}

	got = repl.Options{}
	if code := Execute(nil, stdin, &stdout, &stderr); code != 0 || got.Policy != nil || got.RegistryPath != "" {
		t.Errorf("with no flags: status %d, options %+v; want no policy and no directory", code, got)
	}
}

func TestW4ExecuteREPLDropIn(t *testing.T) {
	// No source at all: prints the banner and starts the REPL, which
	// exits immediately on stdin EOF.
	var stdout, stderr bytes.Buffer
	code := Execute(nil, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("Execute(no source) = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "boru ") {
		t.Errorf("stdout = %q, want the version banner", stdout.String())
	}
}
