package core

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A wait on a mailbox ends with the context it was given: a receive with
// nothing to receive, with a deadline or without, and a send into a full
// mailbox under "block", each with the context's error. A receive with a
// deadline has no periodic wake, so it ends this soon only because the
// end wakes it.
func TestProcessWaitsEndWithTheContext(t *testing.T) {
	rt := NewProcessRuntime()
	defer rt.Shutdown()
	for name, wait := range map[string]func(ctx context.Context, p *Process) error{
		"receive": func(ctx context.Context, p *Process) error {
			_, _, err := p.PopFrontContext(ctx, 0, false)
			return err
		},
		"receive with a deadline": func(ctx context.Context, p *Process) error {
			_, _, err := p.PopFrontContext(ctx, time.Minute, true)
			return err
		},
		"send into a full mailbox": func(ctx context.Context, p *Process) error {
			if err := p.SendContext(ctx, NewInteger(1)); err != nil {
				return err
			}
			return p.SendContext(ctx, NewInteger(2))
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := NewProcess(rt, 1, OverflowBlock)
			defer p.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cancelled := make(chan time.Time, 1)
			go func() {
				time.Sleep(20 * time.Millisecond)
				cancelled <- time.Now()
				cancel()
			}()
			err := wait(ctx, p)
			after := time.Since(<-cancelled)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("err = %v, want context.Canceled", err)
			}
			// The bound is loose, for a loaded machine; the wait without a
			// periodic wake would run a minute.
			if after > 500*time.Millisecond {
				t.Fatalf("the wait ended %v after the cancel", after)
			}
		})
	}
}

// What need not wait is done whatever the context: a send with room is
// made, and a message already waiting is taken, so none is lost to an end
// that came while it waited. What must wait ends before it begins.
func TestProcessWaitsUnderAnEndedContext(t *testing.T) {
	rt := NewProcessRuntime()
	defer rt.Shutdown()
	p := NewProcess(rt, 1, OverflowBlock)
	defer p.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.SendContext(ctx, NewInteger(1)); err != nil {
		t.Fatalf("a send with room: %v", err)
	}
	if err := p.SendContext(ctx, NewInteger(2)); !errors.Is(err, context.Canceled) {
		t.Fatalf("a send into a full mailbox: %v", err)
	}
	msg, ok, err := p.PopFrontContext(ctx, 0, false)
	if n, _ := AsInteger(msg); err != nil || !ok || n != 1 {
		t.Fatalf("a message already waiting: %v / %v / %v", msg, ok, err)
	}
	if _, ok, err := p.PopFrontContext(ctx, time.Minute, true); ok || !errors.Is(err, context.Canceled) {
		t.Fatalf("a receive with nothing to take: %v / %v", ok, err)
	}
}
