package core

import (
	"sync"
	"sync/atomic"
	"testing"
)

// ValueOf is a handle on the datum it is handed; the zero Value reads as
// the zero datum through every accessor.
func TestValueOfAndTheZeroDatum(t *testing.T) {
	d := &Datum{Parent: TInteger, Data: IntPayload{N: 7}, Origin: OriginUserDef}
	v := ValueOf(d)
	if v.d != d || v.Origin() != OriginUserDef {
		t.Fatal("ValueOf must hand back a handle on d")
	}
	var zero Value
	if zero.Data() != nil || zero.Parent() != nil || zero.IsInternal() || zero.Carrier() || zero.Origin() != 0 {
		t.Fatal("the zero Value reads as the zero datum")
	}
	if zero.In() != 0 || zero.Out() != 0 || zero.Depth() != 0 || zero.Rank() != 0 || zero.Name() != "" {
		t.Fatal("the zero Value has no labels, depth or type metadata")
	}
}

// A body write through one handle reaches that handle alone: the datum
// the others share is not written.
func TestBodyWriteIsTheHoldersAlone(t *testing.T) {
	a := NewValueRaw(TInteger, IntPayload{N: 1})
	b := a
	b.SetOrigin(OriginUserDef)
	if a.Origin() == OriginUserDef || b.Origin() != OriginUserDef || a.d == b.d {
		t.Fatal("SetOrigin must give its holder a datum of its own")
	}
	if b.Data() != a.Data() {
		t.Fatal("the new datum keeps the old one's payload")
	}
}

// A small integer's handles share one datum, built the first time the
// integer is asked for: its slot is empty until then, and holds after it
// the datum every handle on the integer reads. An integer past either
// bound has a datum of its own per handle.
func TestSmallIntegersShareADatumBuiltOnFirstUse(t *testing.T) {
	const n = smallIntMax - 3
	slot := &smallIntDatums[n-smallIntMin]
	slot.Store(nil) // as at start-up: nothing built yet
	a := NewInteger(n)
	if slot.Load() != a.d {
		t.Fatal("the first ask builds the datum and publishes it in the slot")
	}
	if b := NewInteger(n); b.d != a.d {
		t.Fatal("a later ask answers the published datum")
	}
	if a.Parent() != TInteger || a.Data() != (IntPayload{N: n}) {
		t.Fatalf("the built datum is the integer %d: got %v %v", n, a.Parent(), a.Data())
	}
	for _, m := range []int64{smallIntMin, -1, 0, 255, 256, smallIntMax} {
		if x, y := NewInteger(m), NewInteger(m); x.d != y.d {
			t.Fatalf("%d is shared", m)
		}
	}
	for _, m := range []int64{smallIntMin - 1, smallIntMax + 1} {
		if x, y := NewInteger(m), NewInteger(m); x.d == y.d {
			t.Fatalf("%d is past the bounds and has a datum per handle", m)
		}
	}
}

// Goroutines that ask for a small integer at once may each build its
// datum; the first to publish it wins, and every one answers the winner's.
func TestPublishSharedFirstWriterWins(t *testing.T) {
	var slot atomic.Pointer[Datum]
	first := &Datum{Parent: TInteger, Data: IntPayload{N: 1}}
	second := &Datum{Parent: TInteger, Data: IntPayload{N: 1}}
	if publishShared(&slot, first) != first || slot.Load() != first {
		t.Fatal("a datum published into an empty slot is the slot's")
	}
	if publishShared(&slot, second) != first || slot.Load() != first {
		t.Fatal("a datum published after another answers the one the slot holds")
	}
}

// The first use of a small integer from many goroutines at once answers
// one datum in all of them (the race lane runs this under the detector).
func TestSmallIntegerFirstUseIsSafeConcurrently(t *testing.T) {
	const n = smallIntMax - 5
	smallIntDatums[n-smallIntMin].Store(nil)
	got := make([]*Datum, 16)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			got[i] = NewInteger(n).d
		}()
	}
	close(start)
	wg.Wait()
	for i, d := range got {
		if d != got[0] {
			t.Fatalf("goroutine %d answered a datum of its own", i)
		}
	}
}
