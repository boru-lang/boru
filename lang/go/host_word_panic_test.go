package lang_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	lang "github.com/boru-lang/boru/lang/go"
)

// A session survives a panicking host word (library manners,
// design/CLI-BASE-LAYER.0.md §6.5 and §11 `manners`). A host word with a bug
// panics; the run that called it answers internal_error, and the session
// is left as it is left by a host word that returns an error: the panic
// path unwinds as the error path does. Before, the next line of a REPL ran
// in the dead call's scope: the parameter of the function whose body the
// word panicked in stayed bound — `n` read 1 after `f 1` — a loop's index
// went on hiding the name it shadows — `i` read 0, not 9, after
// `for 3 [ trip i ]` — and a driven loop or a literal the word panicked in
// left its context layer on the registry's stack, under every later run.

// tripSession is a session with the host word `trip`, which takes an
// Integer and raises an error, or panics, as it is told, and counts its
// calls in *calls; and the functions the programs call it through.
func tripSession(t *testing.T, panics bool, calls *int) *lang.Boru {
	t.Helper()
	b, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	b.Register("trip", lang.Signature{
		Args:       []*lang.Type{lang.TInteger},
		Returns:    []*lang.Type{},
		BarrierPos: -1,
		Impl: core.Go(func([]lang.Value, map[string]lang.Value, []lang.Value, *core.Registry) ([]lang.Value, error) {
			*calls++
			if panics {
				panic("trip")
			}
			return nil, errors.New("trip")
		}),
	})
	setup := `def f fn [[n:Integer][Any][ trip n ]]
def g fn [[m:Integer][Any][ f m ]]
def h fn [[k:Integer][Any][ [1 2] each [ trip k ] ]]
def i 9`
	if _, err := b.Run(setup); err != nil {
		t.Fatal(err)
	}
	return b
}

// errCode is the code of a run's error, or "ok".
func errCode(err error) string {
	var be *core.BoruError
	switch {
	case err == nil:
		return "ok"
	case errors.As(err, &be):
		return be.Code
	default:
		return "plain: " + err.Error()
	}
}

func TestSessionSurvivesAPanickingHostWord(t *testing.T) {
	programs := []string{
		`f 1`,                        // in a function's body
		`g 2`,                        // in a function a function calls
		`h 3`,                        // in an each body inside a function
		`for 3 [ trip i ]`,           // in a loop's body
		`[1 2] each [ trip ]`,        // in an each body
		`size (f 5)`,                 // in an argument group
		`do [ f 6 ]`,                 // inside a do
		`1 add (2 add (f 7))`,        // in nested argument groups
		`for 2 [ [3] each [ f i ] ]`, // in a function, in an each, in a loop
		// In the regions a literal's elements are evaluated in, on the
		// tape of the run that holds the literal (a sealed region):
		`{a: (f 8)}`, // a map member
		"`v${f 9}`",  // a template string's hole
		`[(f 10)]`,   // a group in a list literal
		`[1, f 11]`,  // a list literal's elements
	}
	// What the session holds afterwards: the layers of the registry's
	// context stack (a driven loop's iteration pushes one, and so does a
	// literal's region), the names the calls and loops bound, the loop
	// index's binding before the loop, and a call that runs.
	probes := []string{
		`n`, `m`, `k`, `i`,
		`def q fn [[x:Integer][Integer][ x add 1 ]]  q 41`,
		`[10 20] each [ q ]`,
	}
	state := func(b *lang.Boru) []string {
		got := []string{fmt.Sprintf("context layers: %d", b.NativeRegistry().Contexts.Depth())}
		for _, p := range probes {
			out, err := b.Run(p)
			got = append(got, fmt.Sprintf("%s => %v %s", p, out, errCode(err)))
		}
		return got
	}
	for _, prog := range programs {
		t.Run(prog, func(t *testing.T) {
			var raises, panics int
			raised, panicked := tripSession(t, false, &raises), tripSession(t, true, &panics)
			// The error is the program's to handle (do answers it as a
			// value); the panic is a defect, and the run answers it.
			_, _ = raised.Run(prog)
			_, err := panicked.Run(prog)
			if raises == 0 || panics != 1 {
				t.Fatalf("trip must be reached in both sessions, and the panic must end the run: %d raised, %d panicked", raises, panics)
			}
			var be *core.BoruError
			if !errors.As(err, &be) || be.Code != "internal_error" {
				t.Fatalf("the panic must be contained as an internal_error, got %v", err)
			}
			if a, b := state(raised), state(panicked); !reflect.DeepEqual(a, b) {
				t.Errorf("the session after a panic differs from the session after an error:\nerror: %q\npanic: %q", a, b)
			}
		})
	}
}
