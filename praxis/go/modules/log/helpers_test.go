package log

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/policy"
	pure "github.com/boru-lang/boru/pure/go"
)

// specClock is the instant the language's spec runners fix the clock at
// (test/go/langspec runs under a FixedClock there), so the records this
// package's tests stamp carry the timestamp the spec rows read.
var specClock = time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)

// newTestRegistry is what this package's tests run on: the kernel's words,
// basic's and pure's, with the parser wired and a resolver over mods,
// ready to run. It has no module of its own unless a test names one.
func newTestRegistry(mods ...pure.NativeModule) (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	if err := basic.Register(r); err != nil {
		return nil, err
	}
	if err := pure.Register(r); err != nil {
		return nil, err
	}
	r.SetParseFunc(parser.Parse)
	r.Modules.Resolver = pure.NativeResolver(mods...)
	r.InitRootContext()
	r.MarkReady()
	return r, r.Err()
}

// specRegistry is newTestRegistry offering boru:log with its records
// stamped from the spec clock.
func specRegistry() (*core.Registry, error) {
	return newTestRegistry(ModuleWith(fixedAt(specClock)))
}

// testRegistry is specRegistry, a failure failing the test.
func testRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := specRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// newLogReg is testRegistry with its error stream, where the console sink
// writes, in the buffer it returns.
func newLogReg(t *testing.T) (*core.Registry, *bytes.Buffer) {
	t.Helper()
	r := testRegistry(t)
	var buf bytes.Buffer
	r.ErrOutput = &buf
	return r, &buf
}

// run parses src and runs it on r through a top-level engine (core.NewTop
// — the CLI / spec-runner shape), answering its values or its error.
func run(r *core.Registry, src string) ([]core.Value, error) {
	values, err := parser.Parse(src)
	if err != nil {
		return nil, err
	}
	return core.NewTop(r).Run(values)
}

// runLog is run, a failure failing the test.
func runLog(t *testing.T, r *core.Registry, src string) []core.Value {
	t.Helper()
	out, err := run(r, src)
	if err != nil {
		t.Fatalf("run %q: %v", src, err)
	}
	return out
}

// canonRun is run answering the result stack in canonical form, a source
// that does not parse failing the test.
func canonRun(t *testing.T, r *core.Registry, src string) (string, error) {
	t.Helper()
	values, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	out, err := core.NewTop(r).Run(values)
	return core.Canon(out), err
}

// setPolicy installs pol as the host's policy in the kernel's slot
// (core.CapPolicy), as praxis.SetHostPolicy does, without linking praxis's
// root.
func setPolicy(r *core.Registry, pol policy.Policy) {
	_ = r.Capabilities.Set(core.CapPolicy, pol)
}

// mustPolicy compiles an inline policy, a failure failing the test.
func mustPolicy(t *testing.T, src string) policy.Policy {
	t.Helper()
	pol, err := policy.LoadInline(src)
	if err != nil {
		t.Fatalf("policy: %v", err)
	}
	return pol
}

// newState is a build's state over a fresh sink registry, its records
// stamped from the spec clock.
func newState() *state {
	return &state{SinkRegistry: NewSinkRegistry(), now: fixedAt(specClock)}
}

// fixedAt is a clock for ModuleWith that always answers at.
func fixedAt(at time.Time) func(*core.Registry) time.Time {
	return func(*core.Registry) time.Time { return at }
}

// codeOf is err's boru error code, "" when it carries none.
func codeOf(err error) string {
	var be *core.BoruError
	if errors.As(err, &be) {
		return be.Code
	}
	return ""
}

// errHome is the error failHomes makes every home answer.
var errHome = errors.New("home boom")

// refusedByHome reports whether err is a word's log_error carrying the
// refusal failHomes made.
func refusedByHome(err error) bool {
	return codeOf(err) == "log_error" && strings.Contains(err.Error(), errHome.Error())
}

// failHomes makes newHome refuse for the rest of the test: the module's
// home, and each logger's, span's and instrument's, answer errHome.
func failHomes(t *testing.T) {
	t.Helper()
	saved := newHome
	t.Cleanup(func() { newHome = saved })
	newHome = func(string, ...core.NativeFunc) (*core.Registry, error) { return nil, errHome }
}
