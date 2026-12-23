package core

import (
	"errors"
	"maps"
	"reflect"
	"sync"
	"sync/atomic"
)

// Capabilities are an opaque plugin slot on the Registry. The engine
// itself doesn't know what capabilities mean — it just stores values
// keyed by name so word handlers can retrieve them at dispatch time.
//
// This is the integration seam between borueng (the pure execution
// engine) and the host package that supplies real-world services like
// file I/O, format encoders/decoders, or a SQL store. The host
// installs a service:
//
//	r.Capabilities.Set("engine.fileops", myFileOps)
//
// and a word handler retrieves it:
//
//	ops, ok, err := eng.Cap[capabilities.FileOps](r, "engine.fileops")
//	if err != nil { return nil, err }
//	if !ok { return nil, fmt.Errorf("read: no fileops capability") }
//
// Names are convention-only — pick stable strings the host package
// owns. Multiple capabilities (multiple file-ops backends, formats
// keyed by name, etc.) are typically grouped behind one capability
// whose value is a map.
//
// Set INSTALLS or REPLACES; Delete REMOVES. The two-method form
// removes the ambiguity of a single Set-with-nil overload, which made
// `Set("flag", aMaybeNilPointer)` a footgun: a typed-nil interface
// argument would silently become a delete instead of "store the nil
// value". Storing an explicit nil value is a real operation here.
//
// The store is safe for concurrent use. A program's forks share their
// maker's store (ForkConcurrent), the engine reads it at every word
// step (the policy gate), and a word may write it while the program
// runs — IO.mount replaces the file access, a first fetch caches its
// transport. So a write never changes the map a reader may hold: it
// copies the map, changes the copy and publishes it whole, and a read
// loads whichever map was published last. Writers take a lock, readers
// none. A holder made on first use is made with CapOrStore, which tests
// the slot and fills it in one step, so forks that ask at once share one.
// A slot's VALUE is its owner's to guard: a value a word changes in
// place, where a fork can reach it, needs a lock of its own.

// CapabilityRegistry is the kernel's plugin slot store. See package
// docs above.
type CapabilityRegistry struct {
	// mu serialises the writers: each copies the published map, so two
	// at once would each drop the other's change.
	mu sync.Mutex
	// store is the published map. Once published a map is never
	// written: a write publishes a changed copy (see the package docs).
	// Nil until the first write.
	store atomic.Pointer[map[string]any]
}

// errCapabilityNil is returned by every method when the receiver is
// nil. The production path constructs the registry through
// NewRegistry, so a nil receiver indicates a misconfigured
// (zero-initialised or partially built) Registry — a programming
// error that should surface rather than be silently ignored.
var errCapabilityNil = errors.New("capability: nil registry (registry was not initialised via NewRegistry)")

// NewCapabilityRegistry returns an empty capability registry.
func NewCapabilityRegistry() *CapabilityRegistry {
	return &CapabilityRegistry{}
}

// published returns the map published last, nil before the first write.
// The caller only reads it: a published map is never written.
func (c *CapabilityRegistry) published() map[string]any {
	if m := c.store.Load(); m != nil {
		return *m
	}
	return nil
}

// Get returns (value, true, nil) when name is bound,
// (nil, false, nil) when no capability is registered under that
// name, or (nil, false, error) when the receiver is nil.
func (c *CapabilityRegistry) Get(name string) (any, bool, error) {
	if c == nil {
		return nil, false, errCapabilityNil
	}
	v, ok := c.published()[name]
	return v, ok, nil
}

// Set installs (or replaces) the value under name. To remove a
// capability, call Delete — passing a nil value here STORES nil, it
// does not delete. Returns an error only when the receiver is nil.
func (c *CapabilityRegistry) Set(name string, value any) error {
	if c == nil {
		return errCapabilityNil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.publishWith(c.published(), name, value)
	return nil
}

// publishWith publishes a copy of cur, the map published last, with name
// bound to value. The caller holds mu.
func (c *CapabilityRegistry) publishWith(cur map[string]any, name string, value any) {
	next := make(map[string]any, len(cur)+1)
	maps.Copy(next, cur)
	next[name] = value
	c.store.Store(&next)
}

// Delete removes the entry for name. Returns (true, nil) if a
// capability was present and removed, (false, nil) if no capability
// existed, or (false, error) if the receiver is nil.
func (c *CapabilityRegistry) Delete(name string) (bool, error) {
	if c == nil {
		return false, errCapabilityNil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	cur := c.published()
	if _, ok := cur[name]; !ok {
		return false, nil
	}
	next := maps.Clone(cur)
	delete(next, name)
	c.store.Store(&next)
	return true, nil
}

// Names returns the set of registered capability names in arbitrary
// order. Useful for debugging and snapshot/restore. Returns an error
// only when the receiver is nil; an empty registry returns
// (nil-or-empty, nil).
func (c *CapabilityRegistry) Names() ([]string, error) {
	if c == nil {
		return nil, errCapabilityNil
	}
	cur := c.published()
	names := make([]string, 0, len(cur))
	for k := range cur {
		names = append(names, k)
	}
	return names, nil
}

// Cap is a typed convenience wrapper around r.Capabilities.Get. It
// returns (value, true, nil) on success, (zero, false, nil) when the
// capability is missing or stored under a different concrete type,
// or (zero, false, error) when r or r.Capabilities is nil (a
// misconfigured registry).
//
// This is a free function (not a method) because Go does not allow
// generic methods on an existing type.
func Cap[T any](r *Registry, name string) (T, bool, error) {
	var zero T
	if r == nil {
		return zero, false, errCapabilityNil
	}
	v, ok, err := r.Capabilities.Get(name)
	if err != nil {
		return zero, false, err
	}
	if !ok {
		return zero, false, nil
	}
	t, ok := v.(T)
	if !ok {
		return zero, false, nil
	}
	return t, true, nil
}

// CapOrStore returns the T in r's slot name, storing the T that mk makes
// first if the slot holds none: the way to make a holder on first use. A
// program's forks share the store (ForkConcurrent), so two of them may
// find a slot empty at once; the test that finds it empty and the store
// that fills it are one step under the writers' lock, so every caller gets
// the one value stored, whichever stored it. mk may run in more than one
// of them, the values not stored are dropped, and it runs outside the
// lock, so it may read or write the store. A slot holding a value of
// another type, or T's nil, is filled over, as a test with Cap, a nil
// check and a Set would: a nil holder is no holder, so a host that
// installs a nil pointer (SetHostSinks(r, nil), say) leaves the slot to be
// made on first use. A registry without a store (a misconfigured one)
// keeps nothing: the value mk makes is returned, with the error.
func CapOrStore[T any](r *Registry, name string, mk func() T) (T, error) {
	if r == nil || r.Capabilities == nil {
		return mk(), errCapabilityNil
	}
	c := r.Capabilities
	if v, ok := c.published()[name].(T); ok && !isNil(v) {
		return v, nil
	}
	made := mk()
	c.mu.Lock()
	defer c.mu.Unlock()
	cur := c.published()
	if v, ok := cur[name].(T); ok && !isNil(v) {
		return v, nil
	}
	c.publishWith(cur, name, made)
	return made, nil
}

// isNil reports whether v is T's nil, as v == nil would were T known to
// be a pointer, map, slice, channel or function. An interface T is never
// nil here: a slot's value asserted to one holds a dynamic value, which
// counts even if it is a nil pointer, as it does for v == nil.
func isNil[T any](v T) bool {
	switch reflect.TypeFor[T]().Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Chan, reflect.Func, reflect.UnsafePointer:
		return reflect.ValueOf(v).IsNil()
	}
	return false
}
