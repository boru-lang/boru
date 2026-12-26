package repl

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	host "github.com/boru-lang/boru/host/go"
)

// The session's construction-error arm, driven through the hostNew seam:
// an engine is not built only when one of the language's sets fails to
// install, which none does here. The REPL reports the failure and stops
// before reading a line; with the real constructor the same line
// evaluates.
func TestStartInstanceInitErrorReported(t *testing.T) {
	prev := hostNew
	t.Cleanup(func() { hostNew = prev })
	hostNew = func(host.Options) (*host.Engine, error) {
		return nil, errors.New("boom")
	}
	out := &bytes.Buffer{}
	Start(strings.NewReader("1 add 2\n"), out, Options{})
	if !strings.Contains(out.String(), "init error: boom") {
		t.Fatalf("expected the init-error arm, got %q", out.String())
	}

	hostNew = prev
	out.Reset()
	Start(strings.NewReader("1 add 2\n"), out, Options{})
	if strings.Contains(out.String(), "init error") || !strings.Contains(out.String(), "3") {
		t.Fatalf("the real constructor must evaluate the line, got %q", out.String())
	}
}
