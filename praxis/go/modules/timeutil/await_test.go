package timeutil

import (
	core "github.com/boru-lang/boru/core/go"

	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// =============================================================================
// await mode:'all (default) tests
// =============================================================================

func TestAwaitAllDefault(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	// await [[1 add 2] [3 add 4]]
	// Both branches succeed → [3, 7]
	inner := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewWord("add"), core.NewInteger(2)}),
		core.NewList([]core.Value{core.NewInteger(3), core.NewWord("add"), core.NewInteger(4)}),
	})
	core.SetQuoted(&inner, true)

	result, err := e.Run([]core.Value{core.NewWord("await"), inner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 value, got %d: %v", len(result), result)
	}
	list, _ := core.AsList(result[0])
	if list.IsNil() || list.Len() != 2 {
		t.Fatalf("expected list of 2, got %v", result[0])
	}
	v0 := list.Get(0)
	v1 := list.Get(1)
	i0, _ := core.AsInteger(v0)
	i1, _ := core.AsInteger(v1)
	if i0 != 3 || i1 != 7 {
		t.Errorf("expected [3, 7], got [%d, %d]", i0, i1)
	}
}

func TestAwaitAllWithError(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	// await [[1 add 2] [1 div 0]]
	// Second branch errors → result is the error
	inner := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewWord("add"), core.NewInteger(2)}),
		core.NewList([]core.Value{core.NewInteger(1), core.NewWord("div"), core.NewInteger(0)}),
	})
	core.SetQuoted(&inner, true)

	result, err := e.Run([]core.Value{core.NewWord("await"), inner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 value, got %d: %v", len(result), result)
	}
	if !core.IsError(result[0]) {
		t.Fatalf("expected error value, got %s", result[0].String())
	}
}

func TestAwaitAllRunsInParallel(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	// Each branch sleeps 50ms. If parallel, total should be ~50ms, not ~150ms.
	inner := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewWord("sleep"), core.NewInteger(50), core.NewInteger(1)}),
		core.NewList([]core.Value{core.NewWord("sleep"), core.NewInteger(50), core.NewInteger(2)}),
		core.NewList([]core.Value{core.NewWord("sleep"), core.NewInteger(50), core.NewInteger(3)}),
	})
	core.SetQuoted(&inner, true)

	start := time.Now()
	result, err := e.Run([]core.Value{core.NewWord("await"), inner})
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 value, got %d", len(result))
	}
	list, _ := core.AsList(result[0])
	if list.IsNil() || list.Len() != 3 {
		t.Fatalf("expected list of 3, got %v", result[0])
	}
	// Should complete in roughly 50ms, not 150ms.
	if elapsed > 120*time.Millisecond {
		t.Errorf("expected parallel execution (~50ms), took %v", elapsed)
	}
}

func TestAwaitAllEmpty(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	inner := core.NewList([]core.Value{})
	core.SetQuoted(&inner, true)
	result, err := e.Run([]core.Value{core.NewWord("await"), inner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 value, got %d", len(result))
	}
	list, _ := core.AsList(result[0])
	if list.Len() != 0 {
		t.Fatalf("expected empty list, got %v", result[0])
	}
}

// =============================================================================
// await mode:'full tests
// =============================================================================

func TestAwaitFull(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	// Build options: make Options {mode:'full}
	optsFields := core.NewOrderedMap()
	optsFields.Set("mode", core.NewAtom("full"))
	optsVal := core.NewOptionsType(optsFields)

	inner := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewWord("add"), core.NewInteger(2)}),
		core.NewList([]core.Value{core.NewInteger(1), core.NewWord("div"), core.NewInteger(0)}),
	})
	core.SetQuoted(&inner, true)

	result, err := e.Run([]core.Value{core.NewWord("await"), optsVal, inner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 value, got %d: %v", len(result), result)
	}

	list, _ := core.AsList(result[0])
	if list.IsNil() || list.Len() != 2 {
		t.Fatalf("expected list of 2 results, got %v", result[0])
	}

	// First result: {status:ok, value:3}
	r0 := list.Get(0)
	m0, _ := core.AsMap(r0)
	if m0 == nil {
		t.Fatalf("expected map for result[0], got %v", r0)
	}
	status0, _ := m0.Get("status")
	s0, _ := core.AsAtom(status0)
	if s0 != "ok" {
		t.Errorf("expected status 'ok', got %q", s0)
	}
	val0, _ := m0.Get("value")
	iv0, _ := core.AsInteger(val0)
	if iv0 != 3 {
		t.Errorf("expected value 3, got %d", iv0)
	}

	// Second result: {status:error, value:error(...)}
	r1 := list.Get(1)
	m1, _ := core.AsMap(r1)
	if m1 == nil {
		t.Fatalf("expected map for result[1], got %v", r1)
	}
	status1, _ := m1.Get("status")
	s1, _ := core.AsAtom(status1)
	if s1 != "error" {
		t.Errorf("expected status 'error', got %q", s1)
	}
	val1, _ := m1.Get("value")
	if !core.IsError(val1) {
		t.Errorf("expected error value, got %v", val1)
	}
}

// =============================================================================
// await mode:'first tests
// =============================================================================

func TestAwaitFirst(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)

	// Register a word that records call order.
	var order atomic.Int32
	reg.Register("testorder", core.Signature{
		Args: []*core.Type{},
		Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			return []core.Value{core.NewInteger(int64(order.Add(1)))}, nil
		}), BarrierPos: 0,
	})

	e := core.NewTop(reg)

	optsFields := core.NewOrderedMap()
	optsFields.Set("mode", core.NewAtom("first"))
	optsVal := core.NewOptionsType(optsFields)

	// First branch is fast (no sleep), second is slow.
	inner := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(42)}),
		core.NewList([]core.Value{core.NewWord("sleep"), core.NewInteger(100), core.NewInteger(99)}),
	})
	core.SetQuoted(&inner, true)

	result, err := e.Run([]core.Value{core.NewWord("await"), optsVal, inner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 value, got %d: %v", len(result), result)
	}
	// The fast branch (42) should win.
	v, _ := core.AsInteger(result[0])
	if v != 42 {
		t.Errorf("expected 42, got %d", v)
	}
}

func TestAwaitFirstWithError(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	optsFields := core.NewOrderedMap()
	optsFields.Set("mode", core.NewAtom("first"))
	optsVal := core.NewOptionsType(optsFields)

	// First branch errors immediately, second succeeds but slowly.
	inner := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewWord("div"), core.NewInteger(0)}),
		core.NewList([]core.Value{core.NewWord("sleep"), core.NewInteger(50), core.NewInteger(99)}),
	})
	core.SetQuoted(&inner, true)

	result, err := e.Run([]core.Value{core.NewWord("await"), optsVal, inner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// First (the error) should win since it finishes first.
	if len(result) != 1 || !core.IsError(result[0]) {
		t.Fatalf("expected error value from first-to-finish, got %v", result)
	}
}

// =============================================================================
// await mode:'any tests
// =============================================================================

func TestAwaitAny(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	optsFields := core.NewOrderedMap()
	optsFields.Set("mode", core.NewAtom("any"))
	optsVal := core.NewOptionsType(optsFields)

	// First branch errors, second succeeds.
	inner := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewWord("div"), core.NewInteger(0)}),
		core.NewList([]core.Value{core.NewInteger(42)}),
	})
	core.SetQuoted(&inner, true)

	result, err := e.Run([]core.Value{core.NewWord("await"), optsVal, inner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 value, got %d: %v", len(result), result)
	}
	// Should get the successful result (42), not the error.
	v, _ := core.AsInteger(result[0])
	if v != 42 {
		t.Errorf("expected 42, got %d", v)
	}
}

func TestAwaitAnyAllReject(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	optsFields := core.NewOrderedMap()
	optsFields.Set("mode", core.NewAtom("any"))
	optsVal := core.NewOptionsType(optsFields)

	// All branches error.
	inner := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewWord("div"), core.NewInteger(0)}),
		core.NewList([]core.Value{core.NewInteger(2), core.NewWord("div"), core.NewInteger(0)}),
	})
	core.SetQuoted(&inner, true)

	result, err := e.Run([]core.Value{core.NewWord("await"), optsVal, inner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 || !core.IsError(result[0]) {
		t.Fatalf("expected error when all reject, got %v", result)
	}
}

func TestAwaitAnyFirstSuccess(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	optsFields := core.NewOrderedMap()
	optsFields.Set("mode", core.NewAtom("any"))
	optsVal := core.NewOptionsType(optsFields)

	// First branch is slow error, second is fast success.
	inner := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewWord("sleep"), core.NewInteger(100), core.NewInteger(1), core.NewWord("div"), core.NewInteger(0)}),
		core.NewList([]core.Value{core.NewInteger(7)}),
	})
	core.SetQuoted(&inner, true)

	result, err := e.Run([]core.Value{core.NewWord("await"), optsVal, inner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	v, _ := core.AsInteger(result[0])
	if v != 7 {
		t.Errorf("expected 7, got %d", v)
	}
}

// =============================================================================
// await with sleep for timing tests
// =============================================================================

func TestAwaitWithSleep(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	// Two branches that sleep then return a value.
	// sleep 20 consumes 20 as forward arg. Then 1 remains on stack.
	inner := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewWord("sleep"), core.NewInteger(20), core.NewInteger(1)}),
		core.NewList([]core.Value{core.NewWord("sleep"), core.NewInteger(40), core.NewInteger(2)}),
	})
	core.SetQuoted(&inner, true)

	result, err := e.Run([]core.Value{core.NewWord("await"), inner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	list, _ := core.AsList(result[0])
	v0 := list.Get(0)
	v1 := list.Get(1)
	i0, _ := core.AsInteger(v0)
	i1, _ := core.AsInteger(v1)
	if i0 != 1 || i1 != 2 {
		t.Errorf("expected [1, 2], got [%d, %d]", i0, i1)
	}
}

// =============================================================================
// await error handling edge cases
// =============================================================================

func TestAwaitAllMultipleErrors(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	// All branches error — should return the first error in order.
	inner := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewWord("div"), core.NewInteger(0)}),
		core.NewList([]core.Value{core.NewInteger(2), core.NewWord("div"), core.NewInteger(0)}),
	})
	core.SetQuoted(&inner, true)

	result, err := e.Run([]core.Value{core.NewWord("await"), inner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 || !core.IsError(result[0]) {
		t.Fatalf("expected error, got %v", result)
	}
}

func TestAwaitFullAllSucceed(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	optsFields := core.NewOrderedMap()
	optsFields.Set("mode", core.NewAtom("full"))
	optsVal := core.NewOptionsType(optsFields)

	inner := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(10)}),
		core.NewList([]core.Value{core.NewInteger(20)}),
	})
	core.SetQuoted(&inner, true)

	result, err := e.Run([]core.Value{core.NewWord("await"), optsVal, inner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	list, _ := core.AsList(result[0])
	for i := 0; i < list.Len(); i++ {
		v := list.Get(i)
		m, _ := core.AsMap(v)
		if m == nil {
			t.Fatalf("expected map at [%d], got %v", i, v)
		}
		st, _ := m.Get("status")
		s, _ := core.AsAtom(st)
		if s != "ok" {
			t.Errorf("expected status ok at [%d], got %q", i, s)
		}
	}
}

// =============================================================================
// await invalid mode
// =============================================================================

func TestAwaitInvalidMode(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	optsFields := core.NewOrderedMap()
	optsFields.Set("mode", core.NewAtom("bogus"))
	optsVal := core.NewOptionsType(optsFields)

	inner := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1)}),
	})
	core.SetQuoted(&inner, true)

	_, err := e.Run([]core.Value{core.NewWord("await"), optsVal, inner})
	if err == nil {
		t.Fatal("expected error for invalid mode")
	}
	if !strings.Contains(err.Error(), "bogus") {
		t.Errorf("error should mention invalid mode, got: %v", err)
	}
}

// =============================================================================
// await type literal no-panic
// =============================================================================

func TestAwaitTypeLiteralNoPanic(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic: %v", r)
		}
	}()
	e := core.NewTop(reg)
	// Pass a type literal (Data==nil) — should error, not panic.
	_, _ = e.Run([]core.Value{core.NewTypeLiteral(core.TList), core.NewWord("await")})
}

// =============================================================================
// await non-list elements
// =============================================================================

func TestAwaitNonListElement(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	// Non-list elements are returned as-is.
	inner := core.NewList([]core.Value{
		core.NewInteger(42),
		core.NewString("hello"),
	})
	core.SetQuoted(&inner, true)

	result, err := e.Run([]core.Value{core.NewWord("await"), inner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	list, _ := core.AsList(result[0])
	if list.IsNil() || list.Len() != 2 {
		t.Fatalf("expected list of 2, got %v", result[0])
	}
	v0 := list.Get(0)
	i0, _ := core.AsInteger(v0)
	if i0 != 42 {
		t.Errorf("expected 42, got %d", i0)
	}
	v1 := list.Get(1)
	s1, _ := core.AsString(v1)
	if s1 != "hello" {
		t.Errorf("expected 'hello', got %q", s1)
	}
}

// =============================================================================
// await with multi-value branch results
// =============================================================================

func TestAwaitMultiValueBranch(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	e := core.NewTop(reg)

	// Branch that leaves multiple values on the stack: [1 2 3]
	inner := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)}),
		core.NewList([]core.Value{core.NewInteger(42)}),
	})
	core.SetQuoted(&inner, true)

	result, err := e.Run([]core.Value{core.NewWord("await"), inner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	list, _ := core.AsList(result[0])
	if list.IsNil() || list.Len() != 2 {
		t.Fatalf("expected list of 2, got %v", result[0])
	}

	// First result: multi-value → wrapped in a list [1,2,3]
	v0 := list.Get(0)
	sublist, _ := core.AsList(v0)
	if sublist.IsNil() || sublist.Len() != 3 {
		t.Fatalf("expected sub-list of 3 for multi-value branch, got %v", v0)
	}

	// Second result: single value → unwrapped
	v1 := list.Get(1)
	i1, _ := core.AsInteger(v1)
	if i1 != 42 {
		t.Errorf("expected 42, got %d", i1)
	}
}
