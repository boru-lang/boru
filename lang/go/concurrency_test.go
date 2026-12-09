package lang_test

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"

	lang "github.com/boru-lang/boru/lang/go"
)

// TestOneInstancePerGoroutine backs the package documentation's rule for
// concurrency: a Boru instance is one goroutine's at a time, and two
// instances share nothing a run writes, so a host runs one on each
// goroutine that runs programs. Each goroutine here builds its own
// instance and runs a program that reaches across the language —
// recursion, a flexible map written in place, a driven loop over a lambda,
// a sort, an interpolation, a union type and a value tested against it, a
// raise trapped by do, a canon — with its output going to its own buffer.
// Under the race detector (make test-race) a write to state two instances
// share fails it.
func TestOneInstancePerGoroutine(t *testing.T) {
	const workers, rounds = 4, 5
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() { errs[w] = instanceRounds(w, rounds) })
	}
	wg.Wait()
	for w, err := range errs {
		if err != nil {
			t.Errorf("goroutine %d: %v", w, err)
		}
	}
}

const instanceProgram = `
def fact fn [[n:Integer] [Integer] [if (n lte 1) [1] [n mul (fact (n sub 1))]]]
def m (flex {})
set worker W m drop
set f (fact 10) m drop
def sq (each (x:Integer => [x mul x]) (sort [3 1 2]))
def name "boru"
print ` + "`hello ${name} W`" + `
def Mode ("fast" tor "slow")
def mode:Mode "fast"
def code (do [raise bad_input "boom"] error [dot code])
canon [m sq mode code]
`

func instanceRounds(w, rounds int) error {
	b, err := lang.New()
	if err != nil {
		return err
	}
	var out bytes.Buffer
	b.SetOutput(&out)
	src := strings.ReplaceAll(instanceProgram, "W", fmt.Sprint(w))
	want := fmt.Sprintf("[(flex {worker:%d f:3628800}) [1 4 9] 'fast' bad_input/q]", w)
	for i := range rounds {
		out.Reset()
		res, err := b.Run(src)
		if err != nil {
			return fmt.Errorf("round %d: %v", i, err)
		}
		if len(res) != 1 || res[0] != want {
			return fmt.Errorf("round %d: run gave %v, want [%s]", i, res, want)
		}
		if got, want := out.String(), fmt.Sprintf("hello boru %d\n", w); got != want {
			return fmt.Errorf("round %d: printed %q, want %q", i, got, want)
		}
	}
	return nil
}
