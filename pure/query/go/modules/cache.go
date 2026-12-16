package modules

import "sync"

// cacheCap is how many compiled sources one cache holds at most. A cache
// that is full empties before it takes the next, so a program that
// compiles ever-new sources — a pattern built from its input — holds no
// more than this many, where one source in a loop is compiled once.
const cacheCap = 512

// compiledCache memoizes what compiling a source answers, keyed by the
// source: a `mini` call in a loop compiles its pattern once per import of
// the module (each import builds caches of its own), not once per call.
// An error is not kept: the source is compiled again, and refused again,
// on its next call. It is safe for the runs of one import to share: its
// lock holds while a source compiles, so a source compiles once however
// many runs ask for it at the same time.
type compiledCache[T any] struct {
	mu      sync.Mutex
	entries map[string]T
	compile func(src string) (T, error)
}

// newCompiledCache returns an empty cache over compile.
func newCompiledCache[T any](compile func(src string) (T, error)) *compiledCache[T] {
	return &compiledCache[T]{entries: map[string]T{}, compile: compile}
}

// get answers src compiled: the cache's entry, or compile's answer, which
// it keeps when it is no error.
func (c *compiledCache[T]) get(src string) (T, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v, ok := c.entries[src]; ok {
		return v, nil
	}
	v, err := c.compile(src)
	if err != nil {
		return v, err
	}
	if len(c.entries) >= cacheCap {
		clear(c.entries)
	}
	c.entries[src] = v
	return v, nil
}
