package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// Helpers for the tests of the array and map words (array.go,
// map_iter.go, loop_drivers.go), which moved here from lang/go/native with
// the code they test. Their registry is arrayReg: every set of this
// package, the array module's words registered bare (lang registers them
// into boru:array-util's own registry instead), and the base language's
// drop and dup, which the bodies under test use.

// dupWord is the base language's `dup`, which this package does not hold:
// it answers its one value twice.
var dupWord = core.NativeFunc{
	Name: "dup",
	Signatures: []core.Signature{{
		Args: []*core.Type{core.TAny},
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			return []core.Value{args[0], args[0]}, nil
		}),
		ReturnsFn:  core.ReturnsIdentity(0, 0),
		BarrierPos: 0,
	}},
}

// arrayReg is opsReg with the array module's words registered bare, and
// dropWord and dupWord.
func arrayReg(t *testing.T) *core.Registry {
	t.Helper()
	r := opsReg(t)
	for _, n := range ArrayModuleNatives() {
		r.RegisterNativeFunc(n)
	}
	r.RegisterNativeFunc(dropWord)
	r.RegisterNativeFunc(dupWord)
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	return r
}

// mustI is v's integer, or 0 when v is not one.
func mustI(v core.Value) int64 {
	n, _ := core.AsInteger(v)
	return n
}

// runBoru runs tokens on r and answers the result stack; an error fails
// the test.
func runBoru(t *testing.T, r *core.Registry, tokens []core.Value) []core.Value {
	t.Helper()
	result, err := core.NewTop(r).Run(tokens)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return result
}

// runBoruError runs tokens on r and answers the error the run ends with.
func runBoruError(t *testing.T, r *core.Registry, tokens []core.Value) error {
	t.Helper()
	_, err := core.NewTop(r).Run(tokens)
	return err
}

// w9Run parses and runs src on r, returning the residual stack.
func w9Run(t *testing.T, r *core.Registry, src string) ([]core.Value, error) {
	t.Helper()
	toks, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	r.Source = src
	e := core.NewTop(r)
	e.SetSource(src)
	return e.Run(toks)
}

// w9Map builds a concrete Map value from alternating string keys and
// Value payloads.
func w9Map(pairs ...any) core.Value {
	om := core.NewOrderedMap()
	for i := 0; i+1 < len(pairs); i += 2 {
		om.Set(pairs[i].(string), pairs[i+1].(core.Value))
	}
	return core.NewMap(om)
}

// w9List wraps elements into a concrete list value.
func w9List(elems ...core.Value) core.Value { return core.NewList(elems) }

// w9Driven returns a runner for a direct handler call's result: a looping
// word's handler exits with its loop's first region (core loop.go), so a
// test that calls the handler itself steps that region to the loop's
// results on an engine over r, as the dispatching run would; plain results
// and errors pass through. Use as `drive(eachMapHandler(args, nil, nil, r))`.
func w9Driven(r *core.Registry) func([]core.Value, error) ([]core.Value, error) {
	return func(out []core.Value, err error) ([]core.Value, error) {
		if err != nil || !core.IsLoopRegion(out) {
			return out, err
		}
		return core.NewTop(r).Run(out)
	}
}

// w9wantErr fails the test unless err is an error whose text contains sub
// (any error, when sub is empty).
func w9wantErr(t *testing.T, err error, sub string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", sub)
	}
	if sub != "" && !strings.Contains(err.Error(), sub) {
		t.Fatalf("error %q does not contain %q", err.Error(), sub)
	}
}
