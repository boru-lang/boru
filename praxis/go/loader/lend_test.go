package loader

import (
	"bytes"
	"strings"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	iomod "github.com/boru-lang/boru/praxis/go/modules/io"
	"github.com/boru-lang/boru/praxis/go/policy"
	format "github.com/boru-lang/boru/pure/format/go"
)

// What a sandbox's registry takes from the registry that runs it (Lend).
// A host builds a sandbox's registry as it builds a program's, with file
// access, streams, a clock and a transport of its own; these tests build
// one so, give the registry that runs it others, and read which the
// sandbox's registry holds.

// hostsOwn is the file system a sandbox's registry is built over in these
// tests: the host's own, holding one file a caller's does not.
func hostsOwn(t *testing.T) *capabilities.MemFileOps {
	t.Helper()
	own := capabilities.NewMem()
	if err := own.WriteFile("/own.txt", []byte("the host's own"), 0o644); err != nil {
		t.Fatal(err)
	}
	return own
}

// sandboxOver is a registry built for a sandbox under pol (nil for none),
// its file access own.
func sandboxOver(t *testing.T, own capabilities.FileOps, pol policy.Policy) *core.Registry {
	t.Helper()
	sub, err := newRegistry(own, pol)
	if err != nil {
		t.Fatal(err)
	}
	return sub
}

// callerWith is a registry that runs a sandbox: its file access an
// in-memory file system holding /data.txt, under pol (nil for none).
func callerWith(t *testing.T, pol policy.Policy) (*core.Registry, *capabilities.MemFileOps) {
	t.Helper()
	mem := capabilities.NewMem()
	if err := mem.WriteFile("/data.txt", []byte("the caller's"), 0o644); err != nil {
		t.Fatal(err)
	}
	caller, err := newRegistry(mem, pol)
	if err != nil {
		t.Fatal(err)
	}
	return caller, mem
}

// A sandbox reads and writes the files of the registry that runs it, not
// the ones its own registry was built over.
func TestLendGivesASandboxItsCallersFiles(t *testing.T) {
	own := hostsOwn(t)
	sub := sandboxOver(t, own, nil)
	caller, mem := callerWith(t, nil)
	Lend(sub, caller)

	files := praxis.HostFileOps(sub)
	if got, err := files.ReadFile("/data.txt"); err != nil || string(got) != "the caller's" {
		t.Errorf("the sandbox read %q, %v, want its caller's file", got, err)
	}
	if _, err := files.ReadFile("/own.txt"); err == nil {
		t.Error("the sandbox read a file of the file system its registry was built over")
	}
	if err := files.WriteFile("/written.txt", []byte("by the sandbox"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := mem.ReadFile("/written.txt"); err != nil || string(got) != "by the sandbox" {
		t.Errorf("the caller's file system holds %q, %v, want the sandbox's write", got, err)
	}
	if _, err := own.ReadFile("/written.txt"); err == nil {
		t.Error("the sandbox wrote to the file system its registry was built over")
	}
}

// The files are the caller's, and the policy over them is the sandbox's
// and then the caller's: a file operation in the sandbox passes both.
func TestLendHoldsTheFilesToBothPolicies(t *testing.T) {
	readOnly := `{version: 1, name: "ro", scopes: {fileops: {words: {default: "deny", rules: [{allow: ["read"]}]}}}}`

	// The sandbox's policy refuses a write its caller may make.
	sub := sandboxOver(t, hostsOwn(t), loadPolicy(t, readOnly))
	caller, mem := callerWith(t, nil)
	Lend(sub, caller)
	files := praxis.HostFileOps(sub)
	if got, err := files.ReadFile("/data.txt"); err != nil || string(got) != "the caller's" {
		t.Errorf("under a policy that allows reads the sandbox read %q, %v", got, err)
	}
	err := files.WriteFile("/written.txt", []byte("x"), 0o644)
	if err == nil || !strings.Contains(err.Error(), `policy "ro"`) {
		t.Errorf("a write the sandbox's policy refuses: %v, want that policy's refusal", err)
	}
	if _, err := mem.ReadFile("/written.txt"); err == nil {
		t.Error("the refused write reached the caller's file system")
	}

	// The caller's policy refuses a write the sandbox's allows: the
	// caller's file access is the one its policy wraps.
	sub = sandboxOver(t, hostsOwn(t), nil)
	caller, mem = callerWith(t, loadPolicy(t, readOnly))
	Lend(sub, caller)
	err = praxis.HostFileOps(sub).WriteFile("/written.txt", []byte("x"), 0o644)
	if err == nil || !strings.Contains(err.Error(), `policy "ro"`) {
		t.Errorf("a write the caller's policy refuses: %v, want that policy's refusal", err)
	}
	if _, err := mem.ReadFile("/written.txt"); err == nil {
		t.Error("the refused write reached the caller's file system")
	}

	// A sandbox whose policy leaves file access out has none, whatever its
	// caller has.
	sub = sandboxOver(t, hostsOwn(t), loadPolicy(t, `{version: 1, name: "none", scopes: {fileops: {install: false}}}`))
	caller, _ = callerWith(t, nil)
	Lend(sub, caller)
	if _, none := praxis.HostFileOps(sub).(praxis.NotInstalledFileOps); !none {
		t.Errorf("a sandbox whose policy leaves file access out has %T", praxis.HostFileOps(sub))
	}

	// And a caller with no file access leaves the sandbox none.
	sub = sandboxOver(t, hostsOwn(t), nil)
	bare, err := newRegistry(praxis.NotInstalledFileOps{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	Lend(sub, bare)
	if _, err := praxis.HostFileOps(sub).ReadFile("/own.txt"); err == nil {
		t.Error("a sandbox whose caller has no file access read a file")
	}
}

// The file access lent is the caller's as it stands: a program that has
// switched itself to an in-memory file system (`__sys.fs`) runs its
// sandboxes in it.
func TestLendFollowsTheCallersFileSystemSwitch(t *testing.T) {
	sub := sandboxOver(t, hostsOwn(t), nil)
	caller, mem := callerWith(t, nil)
	if _, err := run(t, caller, `context.__sys.fs set mem true`); err != nil {
		t.Fatal(err)
	}
	inMemory := praxis.EffectiveFileOps(caller)
	if inMemory == praxis.HostFileOps(caller) {
		t.Fatal("the caller did not switch to an in-memory file system")
	}
	Lend(sub, caller)
	if err := praxis.HostFileOps(sub).WriteFile("/written.txt", []byte("by the sandbox"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := inMemory.ReadFile("/written.txt"); err != nil || string(got) != "by the sandbox" {
		t.Errorf("the caller's in-memory file system holds %q, %v, want the sandbox's write", got, err)
	}
	if _, err := mem.ReadFile("/written.txt"); err == nil {
		t.Error("the sandbox wrote past the caller's in-memory file system")
	}
}

// A sandbox takes its caller's clock, its HTTP transport and the one
// reader over its input, each by pointer; where the caller has none the
// sandbox has none, whatever its registry was built with.
func TestLendGivesASandboxItsCallersClockTransportAndReader(t *testing.T) {
	frozen := capabilities.FixedClock{T: time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)}
	transport := &hostTransport{}
	built := func() *core.Registry {
		sub := sandboxOver(t, hostsOwn(t), nil)
		praxis.SetHostClock(sub, capabilities.FixedClock{T: time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC)})
		praxis.SetHostHTTPOps(sub, &hostTransport{})
		iomod.InstallStdinLines(sub)
		return sub
	}

	sub := built()
	caller, _ := callerWith(t, nil)
	praxis.SetHostClock(caller, frozen)
	praxis.SetHostHTTPOps(caller, transport)
	iomod.InstallStdinLines(caller)
	Lend(sub, caller)
	if got := praxis.EffectiveClock(sub); got != capabilities.Clock(frozen) {
		t.Errorf("the sandbox's clock is %v, want its caller's", got)
	}
	if got := praxis.EffectiveHTTPOps(sub); got != capabilities.HTTPOps(transport) {
		t.Errorf("the sandbox's HTTP transport is %v, want its caller's", got)
	}
	want, _, _ := caller.Capabilities.Get(iomod.CapStdinLines)
	if got, _, _ := sub.Capabilities.Get(iomod.CapStdinLines); got != want {
		t.Error("the sandbox reads the input through a reader of its own, not its caller's")
	}

	sub = built()
	caller, _ = callerWith(t, nil)
	Lend(sub, caller)
	if _, ok := praxis.EffectiveClock(sub).(capabilities.WallClock); !ok {
		t.Errorf("the sandbox kept a clock its caller has not: %v", praxis.EffectiveClock(sub))
	}
	if _, ok := praxis.EffectiveHTTPOps(sub).(capabilities.DefaultHTTPOps); !ok {
		t.Errorf("the sandbox kept a transport its caller has not: %v", praxis.EffectiveHTTPOps(sub))
	}
	if _, kept, _ := sub.Capabilities.Get(iomod.CapStdinLines); kept {
		t.Error("the sandbox kept a reader over the input its caller has not")
	}
}

// A sandbox writes and reads where its caller does.
func TestLendGivesASandboxItsCallersStreams(t *testing.T) {
	sub := sandboxOver(t, hostsOwn(t), nil)
	caller, _ := callerWith(t, nil)
	var out, errOut bytes.Buffer
	in := strings.NewReader("a line\n")
	caller.Output, caller.ErrOutput, caller.Input = &out, &errOut, in
	Lend(sub, caller)
	if sub.Output != caller.Output || sub.ErrOutput != caller.ErrOutput || sub.Input != caller.Input {
		t.Error("the sandbox's streams are not its caller's")
	}
}

// A sandbox has the caller's formats over its own, and a table store of
// its own only where its caller has one; formats, extensions or a store
// its caller has not it has not either.
func TestLendLeavesASandboxNoFormatsOrStoreItsCallerHasNot(t *testing.T) {
	type store struct{ name string }
	own := &store{"the sandbox registry's own"}
	built := func() *core.Registry {
		sub := sandboxOver(t, hostsOwn(t), nil)
		if err := sub.Capabilities.Set(praxis.CapSQLite, own); err != nil {
			t.Fatal(err)
		}
		return sub
	}

	// A caller with a format of its own, an extension that names it, and a
	// store.
	sub := built()
	caller, _ := callerWith(t, nil)
	custom := iomod.HostFormats(caller)["json"]
	iomod.HostFormats(caller)["hostfmt"] = custom
	iomod.HostExtensions(caller)[".hostfmt"] = "hostfmt"
	if err := caller.Capabilities.Set(praxis.CapSQLite, &store{"the caller's"}); err != nil {
		t.Fatal(err)
	}
	Lend(sub, caller)
	if _, ok := iomod.HostFormats(sub)["hostfmt"]; !ok {
		t.Error("the sandbox has not its caller's format")
	}
	if iomod.HostExtensions(sub)[".hostfmt"] != "hostfmt" {
		t.Error("the sandbox has not its caller's extension")
	}
	if v, _, _ := sub.Capabilities.Get(praxis.CapSQLite); v != own {
		t.Errorf("the sandbox's store is %v, want its own", v)
	}

	// A caller with none of them.
	sub = built()
	caller, _ = callerWith(t, nil)
	for _, slot := range []string{iomod.CapFormats, iomod.CapExtensions} {
		if _, err := caller.Capabilities.Delete(slot); err != nil {
			t.Fatal(err)
		}
	}
	Lend(sub, caller)
	if iomod.HostFormats(sub) != nil || iomod.HostExtensions(sub) != nil {
		t.Error("the sandbox kept formats or extensions its caller has not")
	}
	if _, stored, _ := sub.Capabilities.Get(praxis.CapSQLite); stored {
		t.Error("the sandbox kept a table store its caller has not")
	}

	// A sandbox's registry built with no formats takes its caller's.
	sub = built()
	for _, slot := range []string{iomod.CapFormats, iomod.CapExtensions} {
		if _, err := sub.Capabilities.Delete(slot); err != nil {
			t.Fatal(err)
		}
	}
	caller, _ = callerWith(t, nil)
	Lend(sub, caller)
	if len(iomod.HostFormats(sub)) != len(format.DefaultFormats()) || iomod.HostExtensions(sub) == nil {
		t.Error("a sandbox built with no formats did not take its caller's")
	}
}

// The environment, the script's arguments and the terminal probe are not
// lent: a sandbox has the ones its registry was built with, which for a
// registry built as a program's is none.
func TestLendDoesNotLendTheEnvironmentArgumentsOrProbe(t *testing.T) {
	sub := sandboxOver(t, hostsOwn(t), nil)
	caller, _ := callerWith(t, nil)
	praxis.SetHostEnvOps(caller, capabilities.MapEnvOps{Vars: map[string]string{"SECRET": "the caller's"}})
	praxis.SetHostScriptArgs(caller, []string{"--token", "the caller's"})
	praxis.SetHostStreamProbe(caller, terminal{})
	Lend(sub, caller)
	if praxis.HostEnvOps(sub) != nil {
		t.Error("the sandbox has its caller's environment")
	}
	if praxis.HostScriptArgs(sub) != nil {
		t.Error("the sandbox has its caller's script arguments")
	}
	if praxis.HostStreamProbe(sub) != nil {
		t.Error("the sandbox has its caller's terminal probe")
	}
}

// terminal is a probe that calls every stream a terminal.
type terminal struct{}

func (terminal) IsTerminal(string, any) bool { return true }
