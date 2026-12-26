package praxis

import (
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// The accessors over a registry's capability slots. A registry here is the
// kernel's alone (core.NewRegistry): the accessors need nothing a language
// layer installs.

func newRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func inlinePolicy(t *testing.T, src string) policy.Policy {
	t.Helper()
	p, err := policy.LoadInline(src)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// uninstalledPolicy takes away every capability these accessors honour a
// policy for.
func uninstalledPolicy(t *testing.T) policy.Policy {
	return inlinePolicy(t, `{name: "off", scopes: {fileops: {install: false}, env: {install: false}, terminal: {install: false}}}`)
}

// stubHTTPOps hands out a fixed transport.
type stubHTTPOps struct{ rt http.RoundTripper }

func (s stubHTTPOps) Transport(capabilities.TLSProfile, capabilities.ClientIdentity) (http.RoundTripper, error) {
	return s.rt, nil
}

// With no HTTPOps installed the default is served, and it yields
// http.DefaultTransport — the transport an *http.Client with a nil
// Transport field would itself have used. An installed one displaces it;
// a nil registry or nil ops installs nothing.
func TestEffectiveHTTPOps(t *testing.T) {
	r := newRegistry(t)
	ops := EffectiveHTTPOps(r)
	if _, isDefault := ops.(capabilities.DefaultHTTPOps); !isDefault {
		t.Fatalf("with none installed: %T, want DefaultHTTPOps", ops)
	}
	if rt, err := ops.Transport(capabilities.TLSProfile{}, nil); err != nil || rt != http.DefaultTransport {
		t.Errorf("default Transport = %v, %v; want http.DefaultTransport", rt, err)
	}

	SetHostHTTPOps(nil, stubHTTPOps{}) // must not panic
	SetHostHTTPOps(r, nil)
	if _, isDefault := EffectiveHTTPOps(r).(capabilities.DefaultHTTPOps); !isDefault {
		t.Error("nil ops must leave the default in place")
	}
	SetHostHTTPOps(r, stubHTTPOps{})
	if _, ok := EffectiveHTTPOps(r).(stubHTTPOps); !ok {
		t.Errorf("installed: %T, want the host's", EffectiveHTTPOps(r))
	}
}

// scriptedDebugOps is a minimal DebugOps stand-in.
type scriptedDebugOps struct{ capabilities.DebugOps }

func TestDebugOpsInstallAndRemove(t *testing.T) {
	SetHostDebugOps(nil, scriptedDebugOps{}) // must not panic
	RemoveHostDebugOps(nil)                  // must not panic
	r := newRegistry(t)
	SetHostDebugOps(r, nil)
	if _, ok := EffectiveDebugOps(r); ok {
		t.Fatal("nil DebugOps must not install anything")
	}
	SetHostDebugOps(r, scriptedDebugOps{})
	if _, ok := EffectiveDebugOps(r); !ok {
		t.Fatal("expected DebugOps to be installed")
	}
	RemoveHostDebugOps(r)
	if _, ok := EffectiveDebugOps(r); ok {
		t.Fatal("RemoveHostDebugOps must empty the slot")
	}
}

// With no clock installed the wall clock answers; an installed one is
// honoured, so time is the host's to say.
func TestEffectiveClock(t *testing.T) {
	r := newRegistry(t)
	if d := time.Since(EffectiveClock(r).Now()); d < -time.Minute || d > time.Minute {
		t.Errorf("default clock not near wall time: now=%v", EffectiveClock(r).Now())
	}
	SetHostClock(nil, capabilities.WallClock{}) // must not panic
	fixed := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	SetHostClock(r, capabilities.FixedClock{T: fixed})
	if got := EffectiveClock(r).Now(); !got.Equal(fixed) {
		t.Errorf("EffectiveClock.Now() = %v, want %v", got, fixed)
	}
}

func TestPolicyInstall(t *testing.T) {
	r := newRegistry(t)
	SetHostPolicy(r, nil)
	if HostPolicy(r) != nil {
		t.Fatal("nil policy must not be installed")
	}
	p := inlinePolicy(t, `{name: "p"}`)
	SetHostPolicy(r, p)
	if HostPolicy(r) != p {
		t.Fatal("installed policy not returned")
	}
}

// SetHostFileOps installs the file system as it is with no policy, behind
// the policy's checks under one, and not at all when the policy uninstalls
// the scope, where HostFileOps answers the stub. A nil registry has no file
// system.
func TestSetHostFileOps(t *testing.T) {
	if ops := HostFileOps(nil); ops != nil {
		t.Fatalf("HostFileOps(nil) = %T, want nil", ops)
	}
	r := newRegistry(t)
	if _, ok := HostFileOps(r).(NotInstalledFileOps); !ok {
		t.Fatalf("nothing installed: %T, want NotInstalledFileOps", HostFileOps(r))
	}
	mem := capabilities.NewMem()
	SetHostFileOps(r, mem)
	if HostFileOps(r) != mem {
		t.Fatalf("no policy: %T, want the file system unwrapped", HostFileOps(r))
	}

	gated := newRegistry(t)
	SetHostPolicy(gated, inlinePolicy(t, `{name: "no-writes", scopes: {fileops: {words: {default: "allow", rules: [{deny: ["write"]}]}}}}`))
	SetHostFileOps(gated, mem)
	if _, ok := HostFileOps(gated).(*permissionedFileOps); !ok {
		t.Fatalf("under a policy: %T, want the policy's wrapper", HostFileOps(gated))
	}
	var d *policy.Denied
	if err := HostFileOps(gated).WriteFile("f", nil, 0o600); !errors.As(err, &d) {
		t.Errorf("a write the policy denies: %v, want a *policy.Denied", err)
	}

	off := newRegistry(t)
	SetHostPolicy(off, uninstalledPolicy(t))
	SetHostFileOps(off, mem)
	if _, ok := HostFileOps(off).(NotInstalledFileOps); !ok {
		t.Fatalf("scope uninstalled: %T, want NotInstalledFileOps", HostFileOps(off))
	}
}

func TestScriptArgs(t *testing.T) {
	r := newRegistry(t)
	if HostScriptArgs(r) != nil {
		t.Fatal("no args installed must read as nil")
	}
	SetHostScriptArgs(r, []string{"a", "b"})
	if got := HostScriptArgs(r); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("args = %q", got)
	}
	SetHostScriptArgs(r, nil)
	if HostScriptArgs(r) != nil {
		t.Fatal("nil must clear the slot")
	}
}

// pushContext installs si as the top context store for the test's duration.
func pushContext(t *testing.T, r *core.Registry, si *core.StoreInstanceInfo) {
	t.Helper()
	r.Contexts.PushExisting(si)
	t.Cleanup(func() { r.Contexts.Pop() })
}

func newStore(entries map[string]core.Value) *core.StoreInstanceInfo {
	si := &core.StoreInstanceInfo{TypeName: "Ideal/Store", Data: map[string]core.Value{}}
	for k, v := range entries {
		si.Set(k, v)
	}
	return si
}

func storeValue(si *core.StoreInstanceInfo) core.Value { return core.NewStoreValue(nil, si) }

// sysFs is a context whose __sys.fs holds flags.
func sysFs(flags map[string]core.Value) *core.StoreInstanceInfo {
	return newStore(map[string]core.Value{
		"__sys": storeValue(newStore(map[string]core.Value{"fs": storeValue(newStore(flags))})),
	})
}

// Every hop of __sys.fs that is absent or not a store, and a flag that is
// absent, false or not a Boolean, leaves the host's file system in place.
func TestEffectiveFileOpsFallsBackToTheHost(t *testing.T) {
	if ops := EffectiveFileOps(nil); ops != nil {
		t.Fatalf("EffectiveFileOps(nil) = %T, want nil", ops)
	}
	r := newRegistry(t)
	host := capabilities.NewMem()
	SetHostFileOps(r, host)
	if got := EffectiveFileOps(r); got != host {
		t.Fatalf("no context: %T, want the host's", got)
	}
	for _, c := range []struct {
		name string
		top  *core.StoreInstanceInfo
	}{
		{"no __sys", newStore(nil)},
		{"__sys not a store", newStore(map[string]core.Value{"__sys": core.NewInteger(1)})},
		{"no fs", newStore(map[string]core.Value{"__sys": storeValue(newStore(nil))})},
		{"fs not a store", newStore(map[string]core.Value{
			"__sys": storeValue(newStore(map[string]core.Value{"fs": core.NewString("x")})),
		})},
		{"no flag", sysFs(nil)},
		{"mem false", sysFs(map[string]core.Value{"mem": core.NewBoolean(false)})},
		{"mem not a Boolean", sysFs(map[string]core.Value{"mem": core.NewString("true")})},
	} {
		t.Run(c.name, func(t *testing.T) {
			pushContext(t, r, c.top)
			if got := EffectiveFileOps(r); got != host {
				t.Errorf("%T, want the host's file system", got)
			}
		})
	}
}

// __sys.fs mem gives a file system in memory, and overlay one over the
// host's; each is made once and kept, and mem wins when both are set.
func TestEffectiveFileOpsFollowsTheProgramsSwitch(t *testing.T) {
	r := newRegistry(t)
	host := capabilities.NewMem()
	SetHostFileOps(r, host)

	pushContext(t, r, sysFs(map[string]core.Value{"mem": core.NewBoolean(true), "overlay": core.NewBoolean(true)}))
	mem := EffectiveFileOps(r)
	if _, ok := mem.(*capabilities.MemFileOps); !ok || mem == capabilities.FileOps(host) {
		t.Fatalf("mem: %T, want a file system in memory of its own", mem)
	}
	if EffectiveFileOps(r) != mem {
		t.Fatal("mem: not kept after first use")
	}

	pushContext(t, r, sysFs(map[string]core.Value{"overlay": core.NewBoolean(true)}))
	ov, ok := EffectiveFileOps(r).(*capabilities.OverlayFileOps)
	if !ok || ov.Lower != capabilities.FileOps(host) {
		t.Fatalf("overlay: %T, want an overlay over the host's file system", EffectiveFileOps(r))
	}
	if EffectiveFileOps(r) != capabilities.FileOps(ov) {
		t.Fatal("overlay: not kept after first use")
	}
}

// A registry that models its effects (a module body under `boru check`)
// writes into an overlay over the host's file system, made once and kept,
// whose upper layer resolves a relative path where the host does.
func TestEffectiveFileOpsModelsAChecksWrites(t *testing.T) {
	r := newRegistry(t)
	host := capabilities.NewMem()
	host.Cwd = "/work"
	SetHostFileOps(r, host)
	r.Check.ModelEffects = true

	ov, ok := EffectiveFileOps(r).(*capabilities.OverlayFileOps)
	if !ok || ov.Lower != capabilities.FileOps(host) {
		t.Fatalf("modelled: %T, want an overlay over the host's file system", EffectiveFileOps(r))
	}
	// Where the host does, which is the host's to say: its file system
	// writes the directory it was given the platform's way (`\work` on
	// Windows), and the test compared it with the text "/work" until
	// 2026-12-26, so it failed there and nowhere else.
	upper, _ := ov.Upper.(*capabilities.MemFileOps)
	if upper == nil {
		t.Fatalf("the upper layer is %T, want a file system in memory", ov.Upper)
	}
	for _, rel := range []string{".", "f", "d/f"} {
		got, gerr := upper.ResolvePath(rel)
		want, werr := host.ResolvePath(rel)
		if gerr != nil || werr != nil || got != want {
			t.Errorf("the upper layer resolves %q to %q (%v), the host to %q (%v)", rel, got, gerr, want, werr)
		}
	}
	// A file system in memory with no directory of its own resolves the
	// path elsewhere, so the agreement above is the seeding's doing.
	fresh, _ := capabilities.NewMem().ResolvePath("f")
	if at, _ := host.ResolvePath("f"); fresh == at {
		t.Fatalf("a fresh file system in memory resolves f as the host does (%q): the comparison proves nothing", fresh)
	}
	if EffectiveFileOps(r) != capabilities.FileOps(ov) {
		t.Fatal("modelled: not kept after first use")
	}
	if err := EffectiveFileOps(r).WriteFile("/work/f", []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := host.ReadFile("/work/f"); err == nil {
		t.Error("a modelled write reached the host's file system")
	}
}

// File access is unrestricted only when reads go to the operating system's
// file system with nothing between: not under a policy, not with the
// host's own file system, not with none, and not with the program's
// in-memory switches.
func TestFileAccessUnrestricted(t *testing.T) {
	osFS := func(t *testing.T) *core.Registry {
		r := newRegistry(t)
		SetHostFileOps(r, &capabilities.OSFileOps{})
		return r
	}
	if !FileAccessUnrestricted(osFS(t)) {
		t.Error("the operating system's file system: restricted, want unrestricted")
	}
	modelled := osFS(t)
	modelled.Check.ModelEffects = true
	if !FileAccessUnrestricted(modelled) {
		t.Error("a check's model: restricted, want unrestricted (its reads go to the host)")
	}
	for _, flag := range []string{"mem", "overlay"} {
		r := osFS(t)
		pushContext(t, r, sysFs(map[string]core.Value{flag: core.NewBoolean(true)}))
		if FileAccessUnrestricted(r) {
			t.Errorf("__sys.fs %s: unrestricted, want restricted", flag)
		}
	}
	gated := newRegistry(t)
	SetHostPolicy(gated, inlinePolicy(t, `{name: "p"}`))
	SetHostFileOps(gated, &capabilities.OSFileOps{})
	if FileAccessUnrestricted(gated) {
		t.Error("under a policy: unrestricted, want restricted")
	}
	own := newRegistry(t)
	SetHostFileOps(own, capabilities.NewMem())
	if FileAccessUnrestricted(own) {
		t.Error("the host's own file system: unrestricted, want restricted")
	}
	if FileAccessUnrestricted(newRegistry(t)) {
		t.Error("no file system: unrestricted, want restricted")
	}
}

// The environment is the host's to show: none by default, the whole of it
// with no policy, the names the policy's env scope allows under one — a
// refused name reads as unset — and none when the policy uninstalls it.
func TestEnvOps(t *testing.T) {
	SetHostEnvOps(nil, capabilities.MapEnvOps{}) // must not panic
	vars := capabilities.MapEnvOps{Vars: map[string]string{"LANG": "C", "BORU_X": "1", "SECRET": "s"}}

	r := newRegistry(t)
	if HostEnvOps(r) != nil {
		t.Fatal("no environment installed must read as nil")
	}
	SetHostEnvOps(r, vars)
	if v, ok := HostEnvOps(r).Get("SECRET"); !ok || v != "s" {
		t.Errorf("no policy: SECRET = %q, %v; want the whole environment", v, ok)
	}
	SetHostEnvOps(r, nil)
	if HostEnvOps(r) != nil {
		t.Fatal("nil must clear the slot")
	}

	gated := newRegistry(t)
	ro, err := policy.Load("read-only") // env: read LANG, TZ and BORU_*
	if err != nil {
		t.Fatal(err)
	}
	SetHostPolicy(gated, ro)
	SetHostEnvOps(gated, vars)
	env := HostEnvOps(gated)
	if v, ok := env.Get("LANG"); !ok || v != "C" {
		t.Errorf("allowed LANG = %q, %v", v, ok)
	}
	if v, ok := env.Get("SECRET"); ok || v != "" {
		t.Errorf("refused SECRET = %q, %v; want unset", v, ok)
	}
	all := env.All()
	slices.Sort(all)
	if !slices.Equal(all, []string{"BORU_X", "LANG"}) {
		t.Errorf("All = %q, want only the names the policy allows", all)
	}

	off := newRegistry(t)
	SetHostPolicy(off, uninstalledPolicy(t))
	SetHostEnvOps(off, vars)
	if HostEnvOps(off) != nil {
		t.Error("env uninstalled: the environment is still installed")
	}
}

// The terminal probe likewise: none by default, the host's when it gives
// one, and none when the policy uninstalls the terminal scope.
func TestStreamProbe(t *testing.T) {
	SetHostStreamProbe(nil, capabilities.FixedStreamProbe{}) // must not panic
	probe := capabilities.FixedStreamProbe{Terminal: map[string]bool{"stdout": true}}

	r := newRegistry(t)
	if HostStreamProbe(r) != nil {
		t.Fatal("no probe installed must read as nil")
	}
	SetHostStreamProbe(r, probe)
	if p := HostStreamProbe(r); p == nil || !p.IsTerminal("stdout", nil) {
		t.Fatal("installed probe not returned")
	}
	SetHostStreamProbe(r, nil)
	if HostStreamProbe(r) != nil {
		t.Fatal("nil must clear the slot")
	}

	off := newRegistry(t)
	SetHostPolicy(off, uninstalledPolicy(t))
	SetHostStreamProbe(off, probe)
	if HostStreamProbe(off) != nil {
		t.Error("terminal uninstalled: the probe is still installed")
	}
}
