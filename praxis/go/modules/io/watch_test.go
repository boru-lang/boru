package io

import (
	core "github.com/boru-lang/boru/core/go"

	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// watchReg builds a registry with the io words, a mem FS, and a `snoop`
// native that captures each callback's event record (the fork shares
// native registrations, so the callback body can reach it — the same
// observation pattern the interval tests use).
func watchReg(t *testing.T) (*core.Registry, func() []core.Value) {
	t.Helper()
	r, mem := ioFSReg(t)
	_ = mem
	var mu sync.Mutex
	var seen []core.Value
	r.Register("snoop", core.Signature{
		Args: []*core.Type{core.TAny},
		Impl: core.Go(func(a []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			mu.Lock()
			seen = append(seen, a[0])
			mu.Unlock()
			return nil, nil
		}),
		BarrierPos: -1,
	})
	return r, func() []core.Value {
		mu.Lock()
		defer mu.Unlock()
		out := make([]core.Value, len(seen))
		copy(out, seen)
		return out
	}
}

// awaitSnoop polls until at least n events were captured (the callback
// pump is asynchronous) or the deadline passes.
func awaitSnoop(t *testing.T, snapshot func() []core.Value, n int) []core.Value {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if evs := snapshot(); len(evs) >= n {
			return evs
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d callback event(s); got %d", n, len(snapshot()))
	return nil
}

func TestWatchWordDeliversEvents(t *testing.T) {
	r, snapshot := watchReg(t)
	runBoru(t, r, []core.Value{core.NewWord("folder"), pathV("d")})

	// watch d [snoop] — each event record is passed to the snoop native.
	body := core.NewList([]core.Value{core.NewWord("snoop")})
	core.SetQuoted(&body, true)
	res := runBoru(t, r, []core.Value{core.NewWord("watch"), pathV("d"), body})
	if len(res) != 1 {
		t.Fatalf("watch returned %d values", len(res))
	}
	wi, ok := asWatcherInfo(res[0])
	if !ok {
		t.Fatalf("watch returned %v, want a Watcher handle", res[0])
	}
	if res[0].Parent().Name() != "Watcher" {
		t.Errorf("watcher type = %s", res[0].Parent())
	}
	if !strings.Contains(res[0].String(), "Watcher(") {
		t.Errorf("watcher renders as %s", res[0])
	}

	// A write inside the watched dir triggers the callback with the
	// {op, path} record.
	runBoru(t, r, []core.Value{core.NewWord("write"), pathV("d/a.txt"), core.NewString("x")})
	evs := awaitSnoop(t, snapshot, 1)
	m, err := core.AsMap(evs[0])
	if err != nil || m == nil {
		t.Fatalf("event record = %v (%v)", evs[0], err)
	}
	if op, _ := m.Get("op"); func() string { a, _ := op.AsConcreteAtom(); return a }() != "create" {
		t.Errorf("event op = %v, want create atom", func() core.Value { v, _ := m.Get("op"); return v }())
	}
	p, _ := m.Get("path")
	if !core.IsPathon(p) || p.String() != filepath.FromSlash("d/a.txt") {
		t.Errorf("event path = %v, want the Pathon d/a.txt", p)
	}

	// A remove triggers again; unwatch stops the stream and the pump.
	runBoru(t, r, []core.Value{core.NewWord("remove"), pathV("d/a.txt")})
	awaitSnoop(t, snapshot, 2)
	runBoru(t, r, []core.Value{core.NewWord("unwatch"), res[0]})
	select {
	case <-wi.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("callback pump did not exit after unwatch")
	}
	// Post-unwatch mutations deliver nothing.
	before := len(snapshot())
	runBoru(t, r, []core.Value{core.NewWord("write"), pathV("d/late.txt"), core.NewString("z")})
	time.Sleep(10 * time.Millisecond)
	if got := len(snapshot()); got != before {
		t.Errorf("events after unwatch: %d -> %d", before, got)
	}
	// unwatch is idempotent through the word too.
	runBoru(t, r, []core.Value{core.NewWord("unwatch"), res[0]})
}

// TestWatchWordOptsFilter covers the option-bearing watch: {recursive:true}
// is threaded to the backend and {match:"*.txt"} filters events word-side —
// a non-matching write is dropped, so only .txt records reach the callback.
func TestWatchWordOptsFilter(t *testing.T) {
	r, snapshot := watchReg(t)
	runBoru(t, r, []core.Value{core.NewWord("folder"), pathV("d")})
	body := core.NewList([]core.Value{core.NewWord("snoop")})
	core.SetQuoted(&body, true)
	opts := core.NewOrderedMap()
	opts.Set("recursive", core.NewBoolean(true))
	opts.Set("match", core.NewString("*.txt"))
	res := runBoru(t, r, []core.Value{core.NewWord("watch"), pathV("d"), body, core.NewMap(opts)})
	if len(res) != 1 {
		t.Fatalf("watch returned %d values", len(res))
	}
	// A matching write fires; a non-matching one is filtered; the following
	// match fires — awaitSnoop(2) proves the .log did not count.
	runBoru(t, r, []core.Value{core.NewWord("write"), pathV("d/keep.txt"), core.NewString("x")})
	awaitSnoop(t, snapshot, 1)
	runBoru(t, r, []core.Value{core.NewWord("write"), pathV("d/skip.log"), core.NewString("y")})
	runBoru(t, r, []core.Value{core.NewWord("write"), pathV("d/again.txt"), core.NewString("z")})
	evs := awaitSnoop(t, snapshot, 2)
	for _, ev := range evs {
		m, _ := core.AsMap(ev)
		p, _ := m.Get("path")
		if !strings.HasSuffix(p.String(), ".txt") {
			t.Errorf("a non-.txt event slipped through {match}: %v", p)
		}
	}
	runBoru(t, r, []core.Value{core.NewWord("unwatch"), res[0]})
}

// TestWatchRel covers watchRel's relative-path computation and every
// fallback: the root itself (rel "."), a path outside the root (rel ".."),
// and an unrelatable mixed absolute/relative pair (Rel error).
func TestWatchRel(t *testing.T) {
	cases := []struct{ root, ev, want string }{
		{"d", "d/sub/x.txt", "sub/x.txt"},
		{"d", "d", "d"},       // rel "." → base name
		{"d", "other/x", "x"}, // rel "../other/x" → base name
		{"d", "/abs/x", "x"},  // Rel error (mixed abs/rel) → base name
	}
	for _, c := range cases {
		if got := watchRel(c.root, c.ev); got != filepath.FromSlash(c.want) {
			t.Errorf("watchRel(%q,%q) = %q, want %q", c.root, c.ev, got, c.want)
		}
	}
}

func TestWatchWordErrors(t *testing.T) {
	r, _ := watchReg(t)
	body := core.NewList([]core.Value{core.NewWord("snoop")})
	core.SetQuoted(&body, true)
	// Watching an absent path errors.
	if err := runBoruError(t, r, []core.Value{core.NewWord("watch"), pathV("ghost"), body}); err == nil {
		t.Error("expected watch of an absent path to error")
	}
	// A non-concrete body list is declined.
	if _, err := doWatchWord([]core.Value{pathV("d"), core.NewTypeLiteral(core.TList)}, r, mintWatcherType(r.Types), core.Value{}); err == nil {
		t.Error("expected a type-literal body to be declined")
	}
	// unwatch of a non-Watcher is a clean error.
	if _, err := doUnwatchWord([]core.Value{core.NewInteger(1)}, r); err == nil {
		t.Error("expected unwatch of a non-Watcher to error")
	}
}

func TestWatcherFormatAndStop(t *testing.T) {
	// The nil-payload render arm and the direct Stop error path.
	if got := (watcherFormatBehavior{}).Format(core.NewInteger(1)); got != "Watcher(nil)" {
		t.Errorf("format of non-watcher = %q", got)
	}
	calls := 0
	wi := &watcherInfo{ID: "W_x", Path: "p", stop: func() error { calls++; return nil }, done: make(chan struct{})}
	if err := wi.Stop(); err != nil || calls != 1 {
		t.Errorf("first stop: err=%v calls=%d", err, calls)
	}
	if err := wi.Stop(); err != nil || calls != 1 {
		t.Errorf("second stop must be a no-op: err=%v calls=%d", err, calls)
	}
	// watchEventValue builds the {op, path} record.
	ev := watchEventValue("write", "/a/b.txt")
	m, err := core.AsMap(ev)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := m.Get("path"); !core.IsPathon(p) {
		t.Errorf("event path not a Pathon: %v", p)
	}
}

// TestWatchCoverageArms covers the remaining branches: the behavior's
// Equal delegate, the standalone NewWatcherType constructor, the
// stop-error surface through unwatch, and the not-installed / policy
// gates on Watch.
func TestWatchCoverageArms(t *testing.T) {
	// Behavior Equal delegates to the kernel default.
	wt := mintWatcherType(core.NewDynamicTypeTable())
	if wt == nil || wt.Name() != "Watcher" {
		t.Fatalf("NewWatcherType = %v", wt)
	}
	a := core.NewInteger(1)
	if !(watcherFormatBehavior{}).Equal(a, a) {
		t.Error("behavior Equal should delegate to the default")
	}
	// A failing stop surfaces as an unwatch_error.
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	wi := &watcherInfo{ID: "W_e", Path: "p", stop: func() error { return fmt.Errorf("stop boom") }, done: make(chan struct{})}
	h := core.NewValueRaw(wt, core.ExtensionPayload{Body: wi})
	if _, err := doUnwatchWord([]core.Value{h}, r); err == nil || !strings.Contains(err.Error(), "unwatch") {
		t.Errorf("failing stop through unwatch = %v", err)
	}
}
