package io

import (
	"errors"
	"fmt"
	"io"
	"sync"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// lock.go — advisory file locks. IO.lock acquires a Lock resource (an
// io.Closer behind an ExtensionPayload, the Watcher/File pattern); a
// non-blocking {block:false} call on a held lock returns `none` rather
// than a Lock. IO.unlock releases it, and the polymorphic IO.close
// covers it too.

// lockInfo is the payload behind a Lock handle: a live advisory lock
// released exactly once.
type lockInfo struct {
	ID       string
	Path     string
	Shared   bool
	closer   io.Closer
	once     sync.Once
	closeErr error
}

// Release drops the lock exactly once and reports the release error.
func (li *lockInfo) Release() error {
	li.once.Do(func() { li.closeErr = li.closer.Close() })
	return li.closeErr
}

// lockFormatBehavior renders a Lock as "Lock(id,path)".
type lockFormatBehavior struct{}

func (lockFormatBehavior) Match(v core.Value, t *core.Type) bool {
	return core.DefaultBehavior.Match(v, t)
}
func (lockFormatBehavior) Equal(a, b core.Value) bool { return core.DefaultBehavior.Equal(a, b) }
func (lockFormatBehavior) Format(v core.Value) string {
	if li, ok := asLockInfo(v); ok {
		return fmt.Sprintf("Lock(%s,%s)", li.ID, li.Path)
	}
	return "Lock(nil)"
}

// mintLockType mints the module-scoped Lock resource type (per-import,
// like Watcher and File).
func mintLockType(tt *core.TypeTable) *core.Type {
	return tt.MintTypeWithBehavior("Lock", core.TIdeal, lockFormatBehavior{})
}

// asLockInfo unwraps a Lock handle's payload.
func asLockInfo(v core.Value) (*lockInfo, bool) {
	ext, ok := v.Data().(core.ExtensionPayload)
	if !ok {
		return nil, false
	}
	li, ok := ext.Body.(*lockInfo)
	return li, ok
}

// doLockWord implements IO.lock p {shared, block}: acquire an advisory
// lock. {shared:true} is a read lock (default exclusive); {block:false}
// returns `none` on contention rather than waiting (default blocking).
func doLockWord(args []core.Value, r *core.Registry, lockType *core.Type) ([]core.Value, error) {
	path := extractPath(args[0])
	shared, block := false, true
	if len(args) > 1 {
		shared = mapBoolOpt(args[1], "shared", false)
		block = mapBoolOpt(args[1], "block", true)
	}
	closer, err := praxis.EffectiveFileOps(r).Lock(path, shared, block)
	if err != nil {
		if errors.Is(err, capabilities.ErrLockBusy) {
			// Non-blocking contention → none, not an error.
			return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
		}
		return nil, r.BoruError("lock_error", fmt.Sprintf("lock: %v", err), "lock")
	}
	info := &lockInfo{ID: r.GenerateID("L_"), Path: path, Shared: shared, closer: closer}
	return []core.Value{core.NewValueRaw(lockType, core.ExtensionPayload{Body: info})}, nil
}

// doUnlockWord implements IO.unlock l: release an advisory lock.
func doUnlockWord(args []core.Value, r *core.Registry) ([]core.Value, error) {
	li, ok := asLockInfo(args[0])
	if !ok {
		return nil, r.BoruError("unlock_error", fmt.Sprintf("unlock: not a Lock handle (got %s)", args[0].Parent()), "unlock")
	}
	if err := li.Release(); err != nil {
		return nil, r.BoruError("unlock_error", fmt.Sprintf("unlock: %v", err), "unlock")
	}
	return nil, nil
}
