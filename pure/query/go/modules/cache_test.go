package modules

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

// A cache compiles a source once and answers what it kept after; an error
// is not kept, so the source is compiled, and refused, again; and a full
// cache empties before it takes the next source, so a held source is
// compiled again only after that.
func TestCompiledCache(t *testing.T) {
	compiles := 0
	c := newCompiledCache(func(src string) (int, error) {
		compiles++
		if src == "bad" {
			return 0, errors.New("refused")
		}
		return len(src), nil
	})
	for range 2 {
		if v, err := c.get("abc"); v != 3 || err != nil {
			t.Fatalf("get abc = %d (%v), want 3", v, err)
		}
	}
	if compiles != 1 {
		t.Errorf("abc compiled %d times, want once", compiles)
	}
	for range 2 {
		if _, err := c.get("bad"); err == nil || err.Error() != "refused" {
			t.Fatalf("get bad: %v, want the compiler's refusal", err)
		}
	}
	if compiles != 3 {
		t.Errorf("%d compiles after a refused source was asked for twice, want 3: an error is not kept", compiles)
	}

	for i := 0; len(c.entries) < cacheCap; i++ {
		if _, err := c.get(fmt.Sprintf("s%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	held := compiles
	if _, err := c.get("abc"); err != nil || compiles != held {
		t.Errorf("abc in a full cache: %d compiles (%v), want it held", compiles-held, err)
	}
	if _, err := c.get("next"); err != nil || len(c.entries) != 1 {
		t.Errorf("a source past the cap: the cache holds %d (%v), want it emptied then holding the one", len(c.entries), err)
	}
	if _, err := c.get("abc"); err != nil || compiles != held+2 {
		t.Errorf("abc after the cache emptied: %d compiles (%v), want it compiled again", compiles-held, err)
	}
}

// The runs of one import share its caches: a source asked for by many at
// once compiles once, and each is answered what that compile answered.
func TestCompiledCacheShared(t *testing.T) {
	var compiles atomic.Int32
	c := newCompiledCache(func(src string) (*string, error) {
		compiles.Add(1)
		return &src, nil
	})
	var wg sync.WaitGroup
	got := make([]*string, 16)
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got[i], _ = c.get("x")
		}()
	}
	wg.Wait()
	if n := compiles.Load(); n != 1 {
		t.Errorf("x compiled %d times, want once", n)
	}
	for i, p := range got {
		if p != got[0] || *p != "x" {
			t.Errorf("run %d was answered %p, want the one compile's %p", i, p, got[0])
		}
	}
}
