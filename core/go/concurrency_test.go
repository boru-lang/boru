package core_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// TestOneRegistryPerGoroutine backs the package documentation's rule for
// concurrency: a Registry is one goroutine's at a time, and two registries
// share nothing a run writes, so a host runs one on each goroutine that
// runs programs. Each goroutine here builds its own registry and runs what
// a host's runs touch in the kernel — a host word, a list the run
// evaluates, a type and the unifier's test of it, the bridge both ways, a
// canon, an order, and a value nested past the bound, whose refusal every
// registry counts in one process-wide count. Under the race detector
// (make test-race) a write to state two registries share fails it.
func TestOneRegistryPerGoroutine(t *testing.T) {
	const workers, rounds = 4, 40
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() { errs[w] = registryRounds(w, rounds) })
	}
	wg.Wait()
	for w, err := range errs {
		if err != nil {
			t.Errorf("goroutine %d: %v", w, err)
		}
	}
}

func registryRounds(w, rounds int) error {
	r, err := core.NewRegistry()
	if err != nil {
		return err
	}
	r.RegisterNativeFunc(core.NativeFunc{
		Name: "tag",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString},
			Returns:    []*core.Type{core.TString},
			BarrierPos: -1,
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				s, err := args[0].AsConcreteString()
				if err != nil {
					return nil, err
				}
				return []core.Value{core.NewString(fmt.Sprintf("%s-%d", s, w))}, nil
			}),
		}},
	})
	if err := r.Err(); err != nil {
		return err
	}
	r.InitRootContext()
	r.MarkReady()
	mode, err := r.DefineEnum("Mode", core.NewAtom("fast"), core.NewAtom("slow"))
	if err != nil {
		return err
	}

	deep := core.NewList(nil)
	for range core.MaxValueDepth + 1 {
		deep = core.NewList([]core.Value{deep})
	}
	for i := range rounds {
		// [tag "a" tag "b"], evaluated when the run ends with it unconsumed.
		list := core.NewList([]core.Value{
			core.NewWord("tag"), core.NewString("a"), core.NewWord("tag"), core.NewString("b"),
		})
		core.SetEval(&list, true)
		out, err := core.NewTop(r).Run([]core.Value{list})
		if err != nil {
			return err
		}
		if got, want := core.CanonValue(out[0]), fmt.Sprintf("['a-%d' 'b-%d']", w, w); got != want {
			return fmt.Errorf("round %d: run gave %s, want %s", i, got, want)
		}

		fast, slow := core.NewAtom("fast"), core.NewAtom("medium")
		if !fast.Is(mode) || slow.Is(mode) {
			return fmt.Errorf("round %d: Mode admits fast %v, medium %v", i, fast.Is(mode), slow.Is(mode))
		}

		v := core.FromNative(map[string]any{"worker": w, "round": i, "tags": []string{"x", "y"}})
		back, ok := core.ToNative(v).(map[string]any)
		if !ok || back["worker"] != int64(w) || back["round"] != int64(i) {
			return fmt.Errorf("round %d: the bridge gave %v", i, back)
		}
		if c, err := core.CompareValues(v, core.FromNative(map[string]any{"worker": w, "round": i + 1, "tags": []string{"x", "y"}})); err != nil || c >= 0 {
			return fmt.Errorf("round %d: compare gave %d, %v; want below", i, c, err)
		}

		if _, err := core.CanonValueStrict(deep); err == nil || !strings.Contains(err.Error(), "levels") {
			return fmt.Errorf("round %d: canon of a value past the bound gave %v", i, err)
		}
	}
	return nil
}
