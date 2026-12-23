package native

// The query builder's walkers count their depth (NUR535): its clause
// lists and its set operations. (The other walkers that count their depth
// are tested where their words are: `write` in
// praxis/go/modules/io/depth_test.go; `send`'s test of a message in
// praxis/go/process/send_depth_test.go; `await`'s test of a value in
// praxis/go/modules/timeutil/await_depth_test.go; `xml-text` in
// pure/go/xml_test.go; the scalar ops over a Micron's fields, `unify`'s
// fold test, the array words and the generic `walk` in
// pure/go/scalar_ops_test.go, unify_test.go, array_depth_test.go and
// walk_test.go; the emit encoders in pure/format/go/depth_test.go.) Before
// the count each recursed as deep as its input went, and a flex container
// written into itself has no end: one deep enough ran the Go stack out,
// which ends the process. A walk whose answer is the walk raises the
// refusal, `evaluation_limit`, counted once, and answers nothing it made
// from part of the value.

import (
	core "github.com/boru-lang/boru/core/go"
)

// refusedOnce runs f and reports whether the process counted exactly one
// refusal while it ran.
func refusedOnce(f func()) bool {
	before := core.ValueDepthRefusals()
	f()
	return core.ValueDepthRefusals()-before == 1
}

// leafList is leaf inside n lists.
func leafList(n int, leaf Value) Value {
	v := leaf
	for i := 0; i < n; i++ {
		v = NewList([]Value{v})
	}
	return v
}

// refusedWith runs f and reports whether it raised the refusal, counted
// once.
func refusedWith(f func() error) bool {
	var err error
	return refusedOnce(func() { err = f() }) && core.IsValueTooDeep(err)
}
