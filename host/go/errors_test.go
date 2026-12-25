package host_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

// leaving is an engine with a word that asks to leave with a status, as
// praxis's `IO.exit` does, and one that fails.
func leaving(t *testing.T) *host.Engine {
	t.Helper()
	e := engine(t, host.Options{})
	must(t, e.Command("leave", host.Args(core.TInteger), func(c *host.Call) error {
		status, err := core.AsInteger(c.Arg(0))
		if err != nil {
			return err
		}
		return core.NewExitError(status, "", core.SrcPos{})
	}))
	must(t, e.Command("fail", host.Args(), func(*host.Call) error {
		return errors.New("a failure with \x1b[2J in it")
	}))
	return e
}

func TestExitCode(t *testing.T) {
	e := leaving(t)
	if got := host.ExitCode(nil); got != 0 {
		t.Errorf("no error: %d, want 0", got)
	}
	if got := host.ExitCode(fails(t, e, `leave 3`)); got != 3 {
		t.Errorf("a request to leave with 3: %d", got)
	}
	if got := host.ExitCode(fails(t, e, `leave 0`)); got != 0 {
		t.Errorf("a request to leave with 0: %d", got)
	}
	if got := host.ExitCode(fails(t, e, `fail`)); got != 1 {
		t.Errorf("a failure: %d, want 1", got)
	}
	if got := host.ExitCode(errors.New("not the engine's")); got != 1 {
		t.Errorf("any other error: %d, want 1", got)
	}
}

func TestErrorText(t *testing.T) {
	e := leaving(t)
	if got := host.ErrorText(nil); got != "" {
		t.Errorf("no error: %q", got)
	}
	got := host.ErrorText(fails(t, e, `fail`))
	if !strings.HasPrefix(got, "[boru/host_error]: fail: a failure with \\u001b[2J in it\n  --> 1:1\n") {
		t.Errorf("a failure:\n%s", got)
	}
	// An error that is not the engine's is escaped as well.
	if got := host.ErrorText(errors.New("raw \x1b[0m")); got != `raw \u001b[0m` {
		t.Errorf("any other error: %q", got)
	}
}

func TestReport(t *testing.T) {
	e := leaving(t)
	var w bytes.Buffer
	if status := host.Report(&w, nil); status != 0 || w.Len() != 0 {
		t.Errorf("no error: status %d, wrote %q", status, w.String())
	}
	if status := host.Report(&w, fails(t, e, `leave 4`)); status != 4 || w.Len() != 0 {
		t.Errorf("a request to leave: status %d, wrote %q", status, w.String())
	}
	status := host.Report(&w, fails(t, e, `fail`))
	if status != 1 || !strings.HasPrefix(w.String(), "error: [boru/host_error]: fail: a failure with \\u001b[2J in it\n") || !strings.HasSuffix(w.String(), "\n") {
		t.Errorf("a failure: status %d, wrote %q", status, w.String())
	}
	if strings.ContainsRune(w.String(), '\x1b') {
		t.Errorf("the report holds a control character: %q", w.String())
	}
}

// The package's code is in the kernel's enumeration, under its own owner,
// from the moment the package is linked.
func TestTheHostsCodeIsRegistered(t *testing.T) {
	ec, ok := core.LookupErrorCode("host_error")
	if !ok || ec.Owner != "host" {
		t.Errorf("host_error: registered %v, owner %q", ok, ec.Owner)
	}
}
