package core_test

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The capability store is safe for concurrent use: readers and writers on
// goroutines of their own neither race (the race lane runs this under the
// detector) nor lose a write. Each writer sets keys of its own and deletes
// every other one, while readers read and list the store; at the end every
// key a writer kept is there with its value, and no deleted key is.
func TestCapabilityStoreConcurrentUse(t *testing.T) {
	c := core.NewCapabilityRegistry()
	const writers, keys, readers = 4, 64, 4
	stop := make(chan struct{})
	var read sync.WaitGroup
	for range readers {
		read.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				for k := range keys {
					if v, ok, err := c.Get(key(0, k)); err != nil || (ok && v != k) {
						t.Errorf("Get(%s) = %v %v %v mid-write", key(0, k), v, ok, err)
					}
				}
				if _, err := c.Names(); err != nil {
					t.Error(err)
				}
			}
		})
	}
	var write sync.WaitGroup
	for w := range writers {
		write.Go(func() {
			for k := range keys {
				if err := c.Set(key(w, k), k); err != nil {
					t.Error(err)
				}
				if k%2 == 1 {
					if ok, err := c.Delete(key(w, k)); !ok || err != nil {
						t.Errorf("Delete(%s) = %v %v, want true nil", key(w, k), ok, err)
					}
				}
			}
		})
	}
	write.Wait()
	close(stop)
	read.Wait()

	names, err := c.Names()
	if err != nil || len(names) != writers*keys/2 {
		t.Fatalf("Names() has %d names (%v), want %d", len(names), err, writers*keys/2)
	}
	for w := range writers {
		for k := range keys {
			v, ok, _ := c.Get(key(w, k))
			if kept := k%2 == 0; ok != kept || (kept && v != k) {
				t.Errorf("Get(%s) = %v %v, want kept=%v", key(w, k), v, ok, kept)
			}
		}
	}
}

func key(w, k int) string { return fmt.Sprintf("w%d.k%d", w, k) }

// A fork shares its maker's capability store and reads it at every word
// step — the policy gate looks up the policy there — while its maker, or a
// word such as IO.mount, writes it. Here a fork runs words on a goroutine
// of its own while its maker writes the store: before the store was
// copy-on-write that was a concurrent map read and write, which a plain
// run meets as a fatal error that ends the process (NUR563) and the race
// lane meets as a race. The fork's words all run, and the maker's last
// write is what the fork's store holds.
func TestForkReadsTheStoreWhileItsMakerWrites(t *testing.T) {
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	steps := 0
	r.RegisterNativeFunc(core.NativeFunc{
		Name: "tick",
		Signatures: []core.Signature{{
			BarrierPos: -1,
			Impl: core.Go(func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
				steps++
				return nil, nil
			}),
		}},
	})
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	r.InitRootContext()
	r.MarkReady()

	const ticks, runs = 2000, 10
	program := make([]core.Value, ticks)
	for i := range program {
		program[i] = core.NewWord("tick")
	}
	fork := r.ForkConcurrent()
	done := make(chan error, 1)
	go func() {
		for range runs {
			if _, err := core.NewTop(fork).Run(program); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	writes := 0
	for running := true; running; writes++ {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			running = false
		default:
		}
		if err := r.Capabilities.Set("test.slot", writes); err != nil {
			t.Fatal(err)
		}
		if writes%2 == 1 {
			if _, err := r.Capabilities.Delete("test.other"); err != nil {
				t.Fatal(err)
			}
		} else if err := r.Capabilities.Set("test.other", writes); err != nil {
			t.Fatal(err)
		}
	}
	if steps != ticks*runs {
		t.Errorf("the fork ran %d ticks, want %d", steps, ticks*runs)
	}
	if v, ok, _ := fork.Capabilities.Get("test.slot"); !ok || v != writes-1 {
		t.Errorf("the fork's store holds test.slot = %v %v, want the maker's last write %d", v, ok, writes-1)
	}
}

// Callers that race on an empty slot with CapOrStore all get the one value
// stored, though each makes one: the holder a word makes on first use is
// one holder however many of a program's forks ask for it at once.
func TestCapOrStoreStoresOneValueForEveryCaller(t *testing.T) {
	r := newStoreRegistry(t)
	const callers = 16
	got := make([]*int, callers)
	var made atomic.Int32
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() {
			<-start
			v, err := core.CapOrStore(r, "test.holder", func() *int {
				made.Add(1)
				return new(int)
			})
			if err != nil {
				t.Error(err)
			}
			got[i] = v
		})
	}
	close(start)
	wg.Wait()
	stored, ok, _ := core.Cap[*int](r, "test.holder")
	if !ok || stored == nil {
		t.Fatal("nothing stored")
	}
	for i, v := range got {
		if v != stored {
			t.Errorf("caller %d got a value of its own, not the one stored", i)
		}
	}
	if n := made.Load(); n < 1 || n > callers {
		t.Errorf("mk ran %d times, want 1 to %d", n, callers)
	}
}

func TestCapOrStore(t *testing.T) {
	mkInt := func(n int) func() *int { return func() *int { return &n } }
	t.Run("a slot holding a T answers it, and mk does not run", func(t *testing.T) {
		r := newStoreRegistry(t)
		held := new(int)
		_ = r.Capabilities.Set("test.slot", held)
		v, err := core.CapOrStore(r, "test.slot", func() *int {
			t.Error("mk ran for a slot that holds a T")
			return nil
		})
		if err != nil || v != held {
			t.Errorf("got %v, %v; want the held value", v, err)
		}
	})
	t.Run("a slot holding another type is filled over", func(t *testing.T) {
		r := newStoreRegistry(t)
		_ = r.Capabilities.Set("test.slot", "not an *int")
		v, err := core.CapOrStore(r, "test.slot", mkInt(7))
		if err != nil || v == nil || *v != 7 {
			t.Fatalf("got %v, %v; want mk's value", v, err)
		}
		if stored, ok, _ := core.Cap[*int](r, "test.slot"); !ok || stored != v {
			t.Error("mk's value is not the one stored")
		}
	})
	t.Run("a slot holding T's nil is filled over, as a nil check would", func(t *testing.T) {
		r := newStoreRegistry(t)
		_ = r.Capabilities.Set("test.slot", (*int)(nil))
		v, err := core.CapOrStore(r, "test.slot", mkInt(5))
		if err != nil || v == nil || *v != 5 {
			t.Fatalf("got %v, %v; want mk's value", v, err)
		}
		if stored, _, _ := core.Cap[*int](r, "test.slot"); stored != v {
			t.Error("mk's value is not the one stored")
		}
		_ = r.Capabilities.Set("test.map", map[string]int(nil))
		m, err := core.CapOrStore(r, "test.map", func() map[string]int { return map[string]int{"k": 1} })
		if err != nil || m["k"] != 1 {
			t.Errorf("got %v, %v; want mk's map for a nil map", m, err)
		}
	})
	t.Run("an interface slot holding a nil pointer answers it, as a nil check would", func(t *testing.T) {
		r := newStoreRegistry(t)
		_ = r.Capabilities.Set("test.slot", (*nilStringer)(nil))
		v, err := core.CapOrStore(r, "test.slot", func() fmt.Stringer {
			t.Error("mk ran for an interface slot that holds a value")
			return nil
		})
		if err != nil || v == nil {
			t.Errorf("got %v, %v; want the held value", v, err)
		}
		if _, isNilPtr := v.(*nilStringer); !isNilPtr {
			t.Errorf("got %T, want the held *nilStringer", v)
		}
	})
	t.Run("a slot another caller fills with T's nil while mk runs takes mk's value", func(t *testing.T) {
		r := newStoreRegistry(t)
		v, err := core.CapOrStore(r, "test.slot", func() *int {
			_ = r.Capabilities.Set("test.slot", (*int)(nil))
			n := 9
			return &n
		})
		if err != nil || v == nil || *v != 9 {
			t.Fatalf("got %v, %v; want mk's value", v, err)
		}
		if stored, _, _ := core.Cap[*int](r, "test.slot"); stored != v {
			t.Error("the nil stored while mk ran was kept")
		}
	})
	t.Run("a slot another caller fills while mk runs keeps that caller's value", func(t *testing.T) {
		r := newStoreRegistry(t)
		first := new(int)
		v, err := core.CapOrStore(r, "test.slot", func() *int {
			// mk runs outside the lock, so it may write the store: here it
			// stands for a caller that stored between the test and the lock.
			_ = r.Capabilities.Set("test.slot", first)
			return new(int)
		})
		if err != nil || v != first {
			t.Errorf("got %v, %v; want the value stored first", v, err)
		}
		if stored, _, _ := core.Cap[*int](r, "test.slot"); stored != first {
			t.Error("the value stored first was filled over")
		}
	})
	t.Run("a registry without a store keeps nothing and says so", func(t *testing.T) {
		for _, r := range []*core.Registry{nil, {}} {
			v, err := core.CapOrStore(r, "test.slot", mkInt(3))
			if err == nil {
				t.Errorf("registry %p: no error", r)
			}
			if v == nil || *v != 3 {
				t.Errorf("registry %p: got %v, want mk's value", r, v)
			}
		}
	})
}

// nilStringer is a fmt.Stringer whose nil pointer is a value an
// interface slot can hold.
type nilStringer struct{}

func (*nilStringer) String() string { return "nilStringer" }

// newStoreRegistry is a kernel registry, for its capability store.
func newStoreRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return r
}
