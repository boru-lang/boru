// Tests for the `boru repl` subcommand wrapper (cmd.go) plus the
// remaining meta.go edges the existing meta tests do not reach.

package repl

import (
	"bytes"
	"strings"
	"testing"

	host "github.com/boru-lang/boru/host/go"
)

func TestCmdMetadata(t *testing.T) {
	c := New()
	if c.Name() != "repl" {
		t.Errorf("Name() = %q, want repl", c.Name())
	}
	if c.Synopsis() == "" {
		t.Error("Synopsis() should not be empty")
	}
}

func TestCmdRunRejectsBadFlag(t *testing.T) {
	var out, stderr bytes.Buffer
	code := New().Run([]string{"-definitely-not-a-flag"}, strings.NewReader(""), &out, &stderr)
	if code != 1 {
		t.Errorf("Run with bad flag = %d, want 1", code)
	}
}

func TestCmdRunPrintsBannerAndEvaluates(t *testing.T) {
	var out, stderr bytes.Buffer
	code := New().Run(nil, strings.NewReader("1 add 2\n"), &out, &stderr)
	if code != 0 {
		t.Fatalf("Run = %d, want 0", code)
	}
	if !strings.Contains(out.String(), "boru repl") {
		t.Errorf("output = %q, want the boru repl banner", out.String())
	}
	if !strings.Contains(out.String(), "3") {
		t.Errorf("output = %q, want the evaluated result 3", out.String())
	}
}

// -r names the directory the SDK words of the session read their models
// from.
func TestCmdRunAcceptsRegistryFlag(t *testing.T) {
	orig := hostNew
	t.Cleanup(func() { hostNew = orig })
	var built *host.Engine
	hostNew = func(o host.Options) (*host.Engine, error) {
		engine, err := orig(o)
		built = engine
		return engine, err
	}
	models := t.TempDir()
	var out, stderr bytes.Buffer
	code := New().Run([]string{"-r", models}, strings.NewReader(""), &out, &stderr)
	if code != 0 || built == nil {
		t.Fatalf("Run with -r = %d (engine built: %v), want 0 and a session", code, built != nil)
	}
	manager, is := built.Registry().Manager.(interface{ Options() map[string]any })
	if !is {
		t.Fatalf("the session's registry has no SDK manager: %T", built.Registry().Manager)
	}
	if got := manager.Options()["registry"]; got != models {
		t.Errorf("the SDK words read their models from %v, want %v", got, models)
	}
}

// `boru repl` runs its lines under the policy its flags name, or the
// environment's, as a script `boru` runs does, and with the command's
// error stream. A policy that cannot be loaded ends the command before a
// line is read.
func TestCmdRunTakesAPolicy(t *testing.T) {
	t.Setenv("BORU_REPL_TEST_NAME", "seen")
	lines := "import \"boru:io\"\nIO.env \"BORU_REPL_TEST_NAME\"\nIO.write IO.stderr \"to the error stream\\n\"\n"
	repl := func(args ...string) (int, string, string) {
		var out, stderr bytes.Buffer
		code := New().Run(args, strings.NewReader(lines), &out, &stderr)
		return code, out.String(), stderr.String()
	}

	code, out, errOut := repl()
	if code != 0 || !strings.HasPrefix(out, "boru repl\n'seen'\n") || errOut != "to the error stream\n" {
		t.Errorf("with no policy: status %d, output %q, error stream %q; want the name's value, and the text on the error stream", code, out, errOut)
	}
	if code, out, _ := repl("--perms", "sandbox"); code != 0 || !strings.HasPrefix(out, "boru repl\nNone\n") {
		t.Errorf("under --perms sandbox: status %d, output %q; want no environment", code, out)
	}
	if code, out, _ := repl("--deny", "env.read"); code != 0 || !strings.HasPrefix(out, "boru repl\nNone\n") {
		t.Errorf("under --deny env.read: status %d, output %q; want no environment", code, out)
	}
	t.Setenv("BORU_POLICY", "sandbox")
	if code, out, _ := repl(); code != 0 || !strings.HasPrefix(out, "boru repl\nNone\n") {
		t.Errorf("under BORU_POLICY=sandbox: status %d, output %q; want no environment", code, out)
	}

	t.Setenv("BORU_POLICY", "")
	code, out, errOut = repl("--perms", "no-such-profile")
	if code != 1 || out != "" || !strings.HasPrefix(errOut, "error: policy: ") {
		t.Errorf("a policy that cannot be loaded: status %d, output %q, error stream %q; want status 1 and the refusal alone", code, out, errOut)
	}
}

// --- meta.go edges ---

func TestParseAndRunReportsArgParseError(t *testing.T) {
	mr := NewMetaRegistry()
	ctx := &MetaContext{Out: &bytes.Buffer{}}
	// An unterminated string is one of the few inputs jsonic rejects.
	handled, err := mr.ParseAndRun(`/stack "unterminated`, ctx)
	if !handled {
		t.Fatal("a /-prefixed line must be handled even when its args fail to parse")
	}
	if err == nil {
		t.Fatal("expected an arg parse error")
	}
	if !strings.Contains(err.Error(), "/stack") {
		t.Errorf("error = %q, want it to name the /stack command", err)
	}
}

func TestToInt(t *testing.T) {
	tests := []struct {
		name   string
		in     any
		want   int
		wantOK bool
	}{
		{"float64 whole", float64(4), 4, true},
		{"float64 fractional", 2.5, 0, false},
		{"int", 7, 7, true},
		{"string", "x", 0, false},
		{"nil", nil, 0, false},
	}
	for _, tc := range tests {
		got, ok := toInt(tc.in)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("%s: toInt(%v) = (%d, %v), want (%d, %v)", tc.name, tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}
