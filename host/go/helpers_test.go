package host_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// language is the sets of a tier-2 host: the base language and the pure
// words.
var language = []host.Set{basic.Register, pure.Register, pure.InstallMacro}

// engine builds an engine with the pure tier's words under o's other
// options; the sets o lists come after them.
func engine(t *testing.T, o host.Options) *host.Engine {
	t.Helper()
	o.Install = append(append([]host.Set{}, language...), o.Install...)
	e, err := host.New(o)
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	return e
}

// eval runs src and returns its results rendered, one after another.
func eval(t *testing.T, e *host.Engine, src string) string {
	t.Helper()
	out, err := e.Eval(context.Background(), src)
	if err != nil {
		t.Fatalf("Eval(%q): %v", src, err)
	}
	return render(out)
}

func render(values []core.Value) string {
	parts := make([]string, len(values))
	for i := range values {
		parts[i] = values[i].String()
	}
	return strings.Join(parts, " ")
}

// fails runs src, which must fail, and returns the error as the one type
// every failure is.
func fails(t *testing.T, e *host.Engine, src string) *core.BoruError {
	t.Helper()
	out, err := e.Eval(context.Background(), src)
	if err == nil {
		t.Fatalf("Eval(%q) = %s, want an error", src, render(out))
	}
	return coded(t, err)
}

// coded is err as a *core.BoruError, which every error of the package is.
func coded(t *testing.T, err error) *core.BoruError {
	t.Helper()
	var be *core.BoruError
	if !errors.As(err, &be) {
		t.Fatalf("error %T (%v) is not a *core.BoruError", err, err)
	}
	if be != err {
		t.Fatalf("error %T (%v) wraps a *core.BoruError; it is to be one", err, err)
	}
	return be
}

// must fails the test on a declaration that could not be made.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// codes lists the codes of diags, each with its severity.
func codes(diags []core.CheckDiagnostic) string {
	parts := make([]string, len(diags))
	for i := range diags {
		parts[i] = string(diags[i].Severity) + ":" + diags[i].Code
	}
	return strings.Join(parts, " ")
}
