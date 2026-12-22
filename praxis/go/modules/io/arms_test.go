package io

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
	format "github.com/boru-lang/boru/pure/format/go"
)

// The arms the corpus and the behaviour tests do not reach: the module's
// build and its natives, a file operation's two refusals that are not a
// failure of the file's, the exported Read, the host's stream probe and
// environment, the format slots under a policy, and the write words'
// remaining failures.

func TestNativesMintTheirTypesOnTheTable(t *testing.T) {
	ns := Natives(core.NewDynamicTypeTable())
	names := map[string]bool{}
	for _, n := range ns {
		names[n.Name] = true
	}
	// The module's words under their inner names: script-args keeps its
	// own (the module exports it as IO.args), and the list and remove
	// overloads are an import's, not natives.
	for _, want := range []string{"read", "write", "stat", "script-args", "env"} {
		if !names[want] {
			t.Errorf("Natives lacks %q", want)
		}
	}
	for _, not := range []string{"args", "list", "remove"} {
		if names[not] {
			t.Errorf("Natives has %q, which is not a native of the module's", not)
		}
	}
}

func TestBuildFailsWithItsHome(t *testing.T) {
	saved := newHome
	t.Cleanup(func() { newHome = saved })
	errHome := errors.New("no home")
	newHome = func(string, ...core.NativeFunc) (*core.Registry, error) { return nil, errHome }
	if _, err := Module().Build(testRegistry(t)); !errors.Is(err, errHome) {
		t.Fatalf("Build with a home that fails = %v, want its error", err)
	}
}

func TestFileOpErrorPassesRefusalsThrough(t *testing.T) {
	r := testRegistry(t)
	// A test of a mounted handler's signature refused past the depth bound
	// is no failure of the file's: it goes up as it is (NUR535).
	deep := core.ValueTooDeep("read")
	if err := fileOpError(r, "read_error", "read", "read: x", deep, core.SrcPos{}); err != deep {
		t.Errorf("a depth refusal came back as %v, want it as it is", err)
	}
	// A file capability the host did not install answers as that, not as
	// the operation's failure.
	missing := fmt.Errorf("open: %w", &praxis.NotInstalledError{})
	if got := refusalCode(t, fileOpError(r, "read_error", "read", "read: x", missing, core.SrcPos{})); got != "capability_not_installed" {
		t.Errorf("an uninstalled capability answered %q, want capability_not_installed", got)
	}
}

func TestReadDecodesThroughTheRegistrysFileAccess(t *testing.T) {
	r := testRegistry(t)
	mem := capabilities.NewMem()
	praxis.SetHostFileOps(r, mem)
	if err := mem.WriteFile("doc.json", []byte(`{"a": [1, 2]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := Read(r, "doc.json", "json")
	if err != nil || len(out) != 1 || core.Canon(out) != "{a:[1 2]}" {
		t.Fatalf("Read = %s, %v; want the decoded document", core.Canon(out), err)
	}
	// A format the registry does not hold is the read's error.
	if _, err := Read(r, "doc.json", "no-such-format"); err == nil ||
		!strings.Contains(err.Error(), "unknown format: no-such-format") {
		t.Fatalf("Read with an unknown format = %v, want the read's refusal", err)
	}
}

func TestDoReadNamesATableFromASlashPath(t *testing.T) {
	r := seam5Reg(t)
	mem := capabilities.NewMem()
	praxis.SetHostFileOps(r, mem)
	if err := mem.WriteFile("data/2024/planets.csv", []byte("a,b\n1,2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := &tableStoreFunc{}
	if err := r.Capabilities.Set(praxis.CapSQLite, store); err != nil {
		t.Fatal(err)
	}
	if _, err := doRead(r, "data/2024/planets.csv", "utf8", "csv", "lf", nil, core.SrcPos{}); err != nil {
		t.Fatal(err)
	}
	if len(store.names) != 1 || store.names[0] != "planets" {
		t.Fatalf("stored tables = %q, want [planets]", store.names)
	}
}

func TestReadLineSurfacesAStreamFailure(t *testing.T) {
	r := testRegistry(t)
	r.Input = failingReader{}
	_, err := readLineHandler([]core.Value{core.NewAtom("stdin")}, nil, nil, r)
	if got := refusalCode(t, err); got != "read_error" || !strings.Contains(err.Error(), "stdin broke") {
		t.Fatalf("read-line on a failing stdin = %v, want read_error with the cause", err)
	}
}

// recordingProbe answers is-terminal for one stream name and records the
// endpoint it was asked about for each.
type recordingProbe struct {
	terminal string
	asked    map[string]any
}

func (p *recordingProbe) IsTerminal(name string, endpoint any) bool {
	p.asked[name] = endpoint
	return name == p.terminal
}

func TestIsTTYAsksTheProbeAboutTheStreamsEndpoint(t *testing.T) {
	r := testRegistry(t)
	// With no probe installed every stream reads as not a terminal.
	praxis.SetHostStreamProbe(r, nil)
	if out, err := ttyHandler([]core.Value{core.NewAtom("stdout")}, nil, nil, r); err != nil || core.Canon(out) != "false" {
		t.Fatalf("is-tty with no probe = %s, %v; want false", core.Canon(out), err)
	}

	in, outW, errW := strings.NewReader(""), &strings.Builder{}, &strings.Builder{}
	r.Input, r.Output, r.ErrOutput = in, core.NewSyncWriter(outW), errW
	probe := &recordingProbe{terminal: "stderr", asked: map[string]any{}}
	praxis.SetHostStreamProbe(r, probe)
	for name, want := range map[string]string{"stdin": "false", "stdout": "false", "stderr": "true"} {
		out, err := ttyHandler([]core.Value{core.NewAtom(name)}, nil, nil, r)
		if err != nil || core.Canon(out) != want {
			t.Errorf("is-tty %s = %s, %v; want %s", name, core.Canon(out), err, want)
		}
	}
	// The probe is asked about what the program talks to: stdin's reader,
	// and each writer with the engine's serialising wrapper peeled off.
	if probe.asked["stdin"] != any(in) {
		t.Errorf("stdin's endpoint = %v, want the registry's reader", probe.asked["stdin"])
	}
	if probe.asked["stdout"] != any(outW) {
		t.Errorf("stdout's endpoint = %T, want the writer under the SyncWriter", probe.asked["stdout"])
	}
	if probe.asked["stderr"] != any(errW) {
		t.Errorf("stderr's endpoint = %T, want the registry's writer", probe.asked["stderr"])
	}
}

// fakeEnv is a host environment: vars are the visible variables, and
// ghost is a name All lists that Get then finds unset, as a variable
// unset between the two calls is.
type fakeEnv struct {
	vars  map[string]string
	ghost string
}

func (e fakeEnv) Get(name string) (string, bool) {
	v, ok := e.vars[name]
	return v, ok
}

func (e fakeEnv) All() []string {
	names := []string{e.ghost}
	for n := range e.vars {
		names = append(names, n)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	return names
}

func TestEnvAndArgsReadTheHost(t *testing.T) {
	r := testRegistry(t)
	praxis.SetHostScriptArgs(r, []string{"a", "b c"})
	if out, err := scriptArgsHandler(nil, nil, nil, r); err != nil || core.Canon(out) != "['a' 'b c']" {
		t.Fatalf("script-args = %s, %v; want the host's arguments", core.Canon(out), err)
	}

	praxis.SetHostEnvOps(r, fakeEnv{vars: map[string]string{"HOME": "/h", "EMPTY": ""}, ghost: "GONE"})
	for name, want := range map[string]string{"HOME": "'/h'", "EMPTY": "''", "NOPE": "None"} {
		out, err := envLookupHandler([]core.Value{core.NewString(name)}, nil, nil, r)
		if err != nil || core.Canon(out) != want {
			t.Errorf("env %s = %s, %v; want %s", name, core.Canon(out), err, want)
		}
	}
	// Every visible variable, sorted by name; a listed name that is unset
	// by the time it is read is left out.
	if out, err := envAllHandler(nil, nil, nil, r); err != nil || core.Canon(out) != "{EMPTY:'' HOME:'/h'}" {
		t.Fatalf("env-all = %s, %v; want the visible variables sorted", core.Canon(out), err)
	}
}

func TestFormatSlotsFollowTheFormatsScope(t *testing.T) {
	r := testRegistry(t)
	if HostFormats(r) == nil || HostExtensions(r) == nil {
		t.Fatal("the default registry has no format slots")
	}
	off, err := policy.LoadInline(`{name: "no-formats", scopes: {formats: {install: false}}}`)
	if err != nil {
		t.Fatal(err)
	}
	praxis.SetHostPolicy(r, off)
	SetHostFormats(r, format.DefaultFormats())
	SetHostExtensions(r, format.DefaultExtensions())
	if HostFormats(r) != nil || HostExtensions(r) != nil {
		t.Error("a policy that uninstalls formats left a format slot installed")
	}
}

// readOnlyFormatName is the name of a format r holds that is read-only.
func readOnlyFormatName(t *testing.T, r *core.Registry) string {
	t.Helper()
	names := make([]string, 0, len(HostFormats(r)))
	for name := range HostFormats(r) {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if ro, ok := HostFormats(r)[name].(format.ReadOnlyFormat); ok && ro.ReadOnly() {
			return name
		}
	}
	t.Fatal("the default formats hold no read-only format")
	return ""
}

func TestWriteMirrorRaisesTheHandlersRefusals(t *testing.T) {
	w := writeEncMirror(2)

	// A read-only {fmt:} is the handler's first refusal.
	r := mirrorReg(t)
	ro := readOnlyFormatName(t, r)
	w([]core.Value{modelPathon(t, r, "mem://o.txt"), core.NewString("x"), mapOfKV("fmt", core.NewString(ro))}, r)
	if len(r.Check.Diagnostics) != 1 || r.Check.Diagnostics[0].Code != "write_error" ||
		!strings.Contains(r.Check.Diagnostics[0].Detail, "read-only") {
		t.Fatalf("a read-only format must flag write_error, got %+v", r.Check.Diagnostics)
	}

	// {exclusive} with {atomic} is its second.
	r2 := mirrorReg(t)
	opts := core.NewOrderedMap()
	opts.Set("exclusive", core.NewBoolean(true))
	opts.Set("atomic", core.NewBoolean(true))
	w([]core.Value{modelPathon(t, r2, "mem://o.txt"), core.NewString("x"), core.NewMap(opts)}, r2)
	if len(r2.Check.Diagnostics) != 1 || !strings.Contains(r2.Check.Diagnostics[0].Detail, "exclusive") {
		t.Fatalf("exclusive with atomic must flag, got %+v", r2.Check.Diagnostics)
	}
}

func TestCheckWritableFormatPassesAWritableFormat(t *testing.T) {
	r := testRegistry(t)
	if err := checkWritableFormat(r, "json", true); err != nil {
		t.Errorf("an explicit writable format was refused: %v", err)
	}
}

func TestReadOptsRevHandlerTakesItsArgumentsReversed(t *testing.T) {
	r := testRegistry(t)
	mem := capabilities.NewMem()
	praxis.SetHostFileOps(r, mem)
	if err := mem.WriteFile("n.txt", []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := readOptsRevHandler([]core.Value{mapOfKV("fmt", core.NewString("text")), pathV("n.txt")}, nil, nil, r)
	if err != nil || core.Canon(out) != "'hello'" {
		t.Fatalf("read with its options first = %s, %v; want the file's text", core.Canon(out), err)
	}
}

func TestWriteHandlerSurfacesAWriteFailure(t *testing.T) {
	r := testRegistry(t)
	w9SetFileOps(t, r, w9FailMkdirOps{})
	if _, err := writeHandler([]core.Value{pathV("d/out.txt"), core.NewString("x")}, nil, nil, r); err == nil {
		t.Fatal("write through file operations that fail answered no error")
	}
}
