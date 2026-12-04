package basic

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The base layer's body-running words against the kernel's nesting count
// (core's evalstack.go): `do` and an `error` handler each run their body in a
// run of its own, so a function that calls itself from inside one nests a
// run a level — and is refused with evaluation_limit at the limit, where it
// used to grow the host's stack until the process was gone (NUR528). `if`
// splices its arm where it stands and nests nothing.

// nestingRun runs src on a fresh basic registry that may hold `limit` runs
// at once.
func nestingRun(t *testing.T, limit int, src string) ([]Value, error) {
	t.Helper()
	r := merge519Registry(t)
	r.SetRunDepthLimit(limit)
	out, err := core.NewTop(r).Run(merge519Parse(t, src))
	if stack, runs := r.EvalNesting(); stack != 0 || runs != 0 {
		t.Fatalf("%q: the count holds %d bytes in %d runs after the run", src, stack, runs)
	}
	return out, err
}

// wantNestingError asserts v is the Error value a trapped refusal becomes.
func wantNestingError(t *testing.T, src string, out []Value, err error) {
	t.Helper()
	if err != nil || len(out) != 1 || !core.IsError(out[0]) {
		t.Fatalf("%q: want one trapped Error value, got %v / %v", src, out, err)
	}
	info, _ := core.AsError(out[0])
	if info.Code != "evaluation_limit" || !strings.Contains(info.Message, "nested too deeply") {
		t.Fatalf("%q: trapped [%s] %s, want evaluation_limit / nested too deeply", src, info.Code, info.Message)
	}
}

func TestDoRecursionIsRefusedNotFatal(t *testing.T) {
	// The program of NUR528. `do` traps what its body raises, so the refusal
	// at the bottom comes back up as an Error VALUE, as any error would.
	src := `def f fn [[n:Integer][Any][ do [ f n ] ]] f 1`
	out, err := nestingRun(t, 40, src)
	wantNestingError(t, src, out, err)

	// Nesting that fits is untouched: three bodies inside the program are
	// four runs.
	nested := `do [ do [ do [ 7 ] ] ]`
	out, err = nestingRun(t, 4, nested)
	if err != nil || len(out) != 1 {
		t.Fatalf("%q under a limit that fits it: %v / %v", nested, out, err)
	}
	if n, _ := core.AsInteger(out[0]); n != 7 {
		t.Fatalf("%q = %v, want 7", nested, out[0])
	}
	// One run fewer and the innermost body is the refused one.
	out, err = nestingRun(t, 3, nested)
	wantNestingError(t, nested, out, err)
}

func TestErrorHandlerRecursionIsRefused(t *testing.T) {
	// An `error` handler's body is a run too, and it traps nothing: the
	// refusal leaves the program, as itself, placed at a word of the source.
	src := `def f fn [[n:Integer][Any][ do [ raise 'x' ] error [ drop f n ] ]] f 1`
	out, err := nestingRun(t, 40, src)
	be, ok := err.(*core.BoruError)
	if !ok || out != nil {
		t.Fatalf("%q: want the refusal itself, got %v / %T %v", src, out, err, err)
	}
	if be.Code != "evaluation_limit" || !strings.Contains(be.Detail, "nested too deeply") {
		t.Fatalf("%q: [%s] %s", src, be.Code, be.Detail)
	}
	if be.Row != 1 || be.Col == 0 {
		t.Errorf("%q: refusal at %d:%d, want a position on line 1", src, be.Row, be.Col)
	}
}

func TestIfArmsNestNoRun(t *testing.T) {
	// One run is all the program gets — and all it needs: an arm is spliced
	// where the `if` stands.
	src := `if true [ if true [ if true [ 7 ] [ 0 ] ] [ 0 ] ] [ 0 ]`
	out, err := nestingRun(t, 1, src)
	if err != nil || len(out) != 1 {
		t.Fatalf("%q under a limit of one run: %v / %v", src, out, err)
	}
	if n, _ := core.AsInteger(out[0]); n != 7 {
		t.Fatalf("%q = %v, want 7", src, out[0])
	}
	// The same limit refuses the first body that IS a run.
	out, err = nestingRun(t, 1, `do [ 7 ]`)
	wantNestingError(t, `do [ 7 ]`, out, err)
}
