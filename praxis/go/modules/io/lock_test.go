package io

import (
	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"

	"errors"
	"io"
	"strings"
	"testing"

	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// io_lock_test.go — P5 word layer for advisory locks: IO.lock / IO.unlock,
// the none-on-contention path, the polymorphic close arm, and the
// permissioned / notinstalled / mount postures.

// failCloser is an io.Closer whose Close fails.
type failCloser struct{}

func (failCloser) Close() error { return errors.New("release boom") }

// lockCloserOps wraps a mem and returns a preset closer from Lock.
type lockCloserOps struct {
	*capabilities.MemFileOps
	closer io.Closer
}

func (o *lockCloserOps) Lock(string, bool, bool) (io.Closer, error) { return o.closer, nil }

func TestLockWord(t *testing.T) {
	r, mem := ioFSReg(t)
	if err := mem.WriteFile("f", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A lock is an IO.Lock; unlocking releases it.
	res := runBoru(t, r, []core.Value{core.NewWord("lock"), pathV("f")})
	if _, ok := asLockInfo(res[0]); !ok {
		t.Fatalf("lock returned %v, not a Lock", res[0])
	}
	runBoru(t, r, []core.Value{core.NewWord("unlock"), res[0]})

	// {shared} and {block} options parse.
	sh := runBoru(t, r, []core.Value{core.NewWord("lock"), pathV("f"),
		wrapMap(func(om *core.OrderedMap) { om.Set("shared", core.NewBoolean(true)) })})
	li, _ := asLockInfo(sh[0])
	if !li.Shared {
		t.Error("shared lock flag not set")
	}
	runBoru(t, r, []core.Value{core.NewWord("close"), sh[0]}) // polymorphic close over a Lock

	// Non-blocking contention returns none, not an error.
	held := runBoru(t, r, []core.Value{core.NewWord("lock"), pathV("f")})
	none := runBoru(t, r, []core.Value{core.NewWord("lock"), pathV("f"),
		wrapMap(func(om *core.OrderedMap) { om.Set("block", core.NewBoolean(false)) })})
	if !none[0].Is(core.TNone) {
		t.Errorf("contended non-block lock = %v, want none", none[0])
	}
	runBoru(t, r, []core.Value{core.NewWord("unlock"), held[0]})

	// Locking an absent path errors.
	if err := runBoruError(t, r, []core.Value{core.NewWord("lock"), pathV("ghost")}); err == nil {
		t.Error("lock of an absent path should error")
	}
}

func TestUnlockErrors(t *testing.T) {
	r, _ := ioFSReg(t)
	// unlock of a non-Lock errors (reached directly — the sig would reject).
	if _, err := doUnlockWord([]core.Value{core.NewInteger(1)}, r); err == nil {
		t.Error("unlock of a non-Lock should error")
	}
	// A release failure surfaces from unlock and from close.
	newReg := func() *core.Registry {
		rr, _ := defaultRegistry()
		registerIOWords(rr)
		mem := capabilities.NewMem()
		_ = mem.WriteFile("f", []byte("x"), 0o644)
		praxis.SetHostFileOps(rr, &lockCloserOps{MemFileOps: mem, closer: failCloser{}})
		return rr
	}
	r2 := newReg()
	l := runBoru(t, r2, []core.Value{core.NewWord("lock"), pathV("f")})
	if err := runBoruError(t, r2, []core.Value{core.NewWord("unlock"), l[0]}); err == nil {
		t.Error("a release failure should surface from unlock")
	}
	r3 := newReg()
	l3 := runBoru(t, r3, []core.Value{core.NewWord("lock"), pathV("f")})
	if _, err := doCloseWord([]core.Value{l3[0]}, r3); err == nil {
		t.Error("a release failure should surface from close")
	}
	// Release is idempotent: the underlying Close fires exactly once.
	cc := &countCloser{}
	li := &lockInfo{closer: cc}
	_ = li.Release()
	_ = li.Release()
	if cc.n != 1 {
		t.Errorf("Close fired %d times, want 1", cc.n)
	}
}

// countCloser counts Close calls.
type countCloser struct{ n int }

func (c *countCloser) Close() error { c.n++; return nil }

func TestLockTypeFormat(t *testing.T) {
	r, _ := defaultRegistry()
	lt := mintLockType(r.Types)
	if mintLockType(core.NewDynamicTypeTable()) == nil {
		t.Error("NewLockType nil")
	}
	live := core.NewValueRaw(lt, core.ExtensionPayload{Body: &lockInfo{ID: "L_1", Path: "p"}})
	if !strings.Contains(live.String(), "Lock(L_1,p)") {
		t.Errorf("live lock format = %q", live.String())
	}
	if (lockFormatBehavior{}).Format(core.NewInteger(1)) != "Lock(nil)" {
		t.Error("non-lock format")
	}
	if !(lockFormatBehavior{}).Match(core.NewTypeLiteral(lt), lt) || !(lockFormatBehavior{}).Equal(live, live) {
		t.Error("Match/Equal delegate to default")
	}
}

func TestPermissionedLockMmap(t *testing.T) {
	r, err := defaultRegistryWithPolicy(loadPolicy(t, "sandbox"))
	if err != nil {
		t.Fatal(err)
	}
	ops := praxis.HostFileOps(r)
	var d *policy.Denied
	if _, err := ops.Lock("/tmp/x", false, true); !errors.As(err, &d) {
		t.Errorf("lock gate: %v", err)
	}
	if _, err := ops.Mmap("/tmp/x", 0, 0, false); !errors.As(err, &d) {
		t.Errorf("read-mmap gate: %v", err)
	}
	if _, err := ops.Mmap("/tmp/x", 0, 0, true); !errors.As(err, &d) {
		t.Errorf("write-mmap gate: %v", err)
	}
	// Trusted passes through.
	mem := capabilities.NewMem()
	_ = mem.WriteFile("f", []byte("x"), 0o644)
	wrapped := praxis.NewPermissionedFileOps(mem, loadPolicy(t, "trusted"))
	l, lerr := wrapped.Lock("f", false, true)
	if lerr != nil {
		t.Errorf("trusted lock: %v", lerr)
	}
	_ = l.Close()
	m, merr := wrapped.Mmap("f", 0, 0, false)
	if merr != nil {
		t.Errorf("trusted mmap: %v", merr)
	} else {
		_ = m.Close()
	}
}

func TestMountLockMmapRefuse(t *testing.T) {
	ops := praxis.HostFileOps(mountFixture(t, `mount { read: (p:Pathon => ["seed"]) }`))
	if _, err := ops.Lock("x", false, true); err == nil {
		t.Error("mount Lock should refuse")
	}
	if _, err := ops.Mmap("x", 0, 0, false); err == nil {
		t.Error("mount Mmap should refuse")
	}
}
