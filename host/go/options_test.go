package host_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

// flat is a program of n steps at its top level, which leaves nothing.
func flat(n int) string { return strings.Repeat("1 drop ", n/2) }

// ScopeSteps is the kernel's count of each scope, set by the host: a scope
// past it ends the run, and one within it does not. It holds on every
// registry of the engine — a module body's scope is counted against it, and
// so is the static check's pass over a program.
func TestScopeStepsBoundEachScope(t *testing.T) {
	ctx := context.Background()
	e := engine(t, host.Options{Limits: host.Limits{ScopeSteps: 1000}})
	if got := eval(t, e, flat(200)+`7`); got != "7" {
		t.Errorf("200 steps under a limit of 1000: %s, want 7", got)
	}
	be := fails(t, e, flat(1200))
	if be.Code != "evaluation_limit" || !strings.Contains(be.Detail, "the step limit of 1000") {
		t.Errorf("1200 steps under a limit of 1000: %v", be)
	}
	be = fails(t, e, `import module [`+flat(1200)+` export "M" {x: 1}]`)
	if be.Code != "evaluation_limit" || !strings.Contains(be.Detail, "the step limit of 1000") {
		t.Errorf("a module body of 1200 steps under a limit of 1000: %v", be)
	}
	if _, err := e.Check(ctx, flat(1200)); err == nil || coded(t, err).Code != "evaluation_limit" {
		t.Errorf("the check of 1200 steps under a limit of 1000: %v", err)
	}

	// With no limit set the kernel's own stands, far above these.
	free := engine(t, host.Options{})
	if got := eval(t, free, flat(1200)+`import module [`+flat(1200)+` export "M" {x: 1}]  M.x`); got != "1" {
		t.Errorf("with no limit: %s, want 1", got)
	}
	if _, err := free.Check(ctx, flat(1200)); err != nil {
		t.Errorf("the check with no limit: %v", err)
	}
}

// Stack is the room the runs nested at one moment may hold. Each level
// here calls the next from inside an error handler, which is a run of its
// own: five fit in 256 KiB and two hundred do not, though two hundred is
// far inside the count of runs (Depth) and the kernel's own room.
func TestStackBoundsTheRunsNestedAtOnce(t *testing.T) {
	const deep = `def f fn [[n:Integer][Any][ if (n gt 0) [ do [ raise 'x' ] error [ drop f (n sub 1) ] ] [ 0 ] ]] f %d`
	e := engine(t, host.Options{Limits: host.Limits{Stack: 256 << 10}})
	if got := eval(t, e, fmt.Sprintf(deep, 5)); got != "0" {
		t.Errorf("five levels: %s, want 0", got)
	}
	be := fails(t, e, fmt.Sprintf(deep, 200))
	if be.Code != "evaluation_limit" || !strings.Contains(be.Detail, "nested too deeply") {
		t.Errorf("two hundred levels: %v", be)
	}
	free := engine(t, host.Options{})
	if got := eval(t, free, fmt.Sprintf(deep, 200)); got != "0" {
		t.Errorf("two hundred levels with no limit: %s, want 0", got)
	}
}

// five declares the host word `five`, which leaves five values.
func five(t *testing.T, e *host.Engine) {
	t.Helper()
	ints := []*core.Type{core.TInteger, core.TInteger, core.TInteger, core.TInteger, core.TInteger}
	must(t, e.Command("five", host.Args().Returns(ints...), func(c *host.Call) error {
		for i := range len(ints) {
			c.Return(core.NewInteger(int64(i)))
		}
		return nil
	}))
}

// warned is one warning the kernel gave, and the registry it gave it for.
type warned struct {
	on  *host.Registry
	msg string
}

// Tape is the room a run's program and stack share: here eight entries
// that may double once. Ten values fit in sixteen, and the kernel warns as
// the tape nears its ceiling — at 90, 95 and 99 percent, to the host's
// hook, with the registry of the run that warned. Twenty do not fit, and
// the run ends. A module body's run is under the same tape, and its
// warnings reach the same hook with the body's registry.
func TestTapeBoundsARunsRoomAndWarnsTheHost(t *testing.T) {
	var got []warned
	e := engine(t, host.Options{
		Limits: host.Limits{Tape: core.TapeConfig{InitialSize: 8, MaxGrows: 1, GrowthFactor: 2}},
		Warn:   func(r *host.Registry, msg string) { got = append(got, warned{r, msg}) },
	})
	five(t, e)

	out, err := e.Eval(context.Background(), `five five`)
	if err != nil || len(out) != 10 {
		t.Fatalf("ten values on a tape of sixteen: %d values and %v", len(out), err)
	}
	if len(got) != 3 {
		t.Fatalf("want three warnings, at 90, 95 and 99 percent; got %v", got)
	}
	for i, pct := range []string{"90", "95", "99"} {
		if want := "tape at " + pct + "% of its 16-entry ceiling"; !strings.HasPrefix(got[i].msg, want) || got[i].on != e.Registry() {
			t.Errorf("warning %d: %q for the program's registry %v; want it to start %q, for the program's", i, got[i].msg, got[i].on == e.Registry(), want)
		}
	}

	if be := fails(t, e, `five five five five`); be.Code != "tape_exhausted" || !strings.Contains(be.Detail, "ceiling of 16 entries") {
		t.Errorf("twenty values on a tape of sixteen: %v", be)
	}

	got = nil
	if out := eval(t, e, `import module [five five export "M" {x: 1}]  M.x`); out != "1" {
		t.Errorf("a module body that fills its tape: %s, want 1", out)
	}
	// The body's run warns for the body's registry; the importing run, whose
	// own tape the import fills, warns for the program's as before.
	var body []string
	for _, w := range got {
		if w.on != e.Registry() {
			body = append(body, w.msg[:len("tape at 90%")])
		}
	}
	if fmt.Sprint(body) != "[tape at 90% tape at 95% tape at 99%]" {
		t.Errorf("a module body's warnings: %v of %v; want three, for the body's registry", body, got)
	}
	if be := fails(t, e, `import module [five five five five export "N" {x: 1}]`); be.Code != "tape_exhausted" {
		t.Errorf("a module body past its tape: %v", be)
	}

	// With no tape set the kernel's own stands, and nothing warns.
	got = nil
	free := engine(t, host.Options{Warn: func(r *host.Registry, msg string) { got = append(got, warned{r, msg}) }})
	five(t, free)
	if out, err := free.Eval(context.Background(), `five five five five`); err != nil || len(out) != 20 || len(got) != 0 {
		t.Errorf("twenty values with no tape set: %d values, %v, warnings %v", len(out), err, got)
	}
}

// minted is one ID the host word `mint` handed out, and whether the call
// was one the static check modelled.
type minted struct {
	modelled bool
	id       string
}

// mint declares the host word `mint`, which gives back an ID the kernel
// mints for the registry that runs the call, and returns the IDs it has
// handed out, in order.
func mint(t *testing.T, e *host.Engine) *[]minted {
	t.Helper()
	ids := new([]minted)
	must(t, e.Command("mint", host.Args().Returns(core.TString), func(c *host.Call) error {
		id := c.Registry().GenerateID("id-")
		*ids = append(*ids, minted{c.Modelled(), id})
		c.Return(core.NewString(id))
		return nil
	}))
	return ids
}

// A seed starts the engine's stream of IDs: the same program under the
// same seed is given the same IDs, and another seed gives others. A module
// body mints from its importer's stream, so its IDs are the run's next
// ones. The static check mints from a stream of its own started at the
// same seed, so a check takes none of the run's IDs: the run is given the
// same ones whether its sources were checked first or not.
func TestSeedGivesAProgramTheSameIDs(t *testing.T) {
	const viaModule = `import module [def a (mint)  export "M" {a: a}]  M.a`

	plain := engine(t, host.Options{Seed: 7})
	mint(t, plain)
	first, second := eval(t, plain, `mint`), eval(t, plain, `mint`)
	if first == second || !strings.HasPrefix(first, `'id-`) {
		t.Fatalf("two IDs of one stream: %s and %s", first, second)
	}

	again := engine(t, host.Options{Seed: 7})
	mint(t, again)
	if got := eval(t, again, viaModule); got != first {
		t.Errorf("a module body's ID under the same seed: %s, want the stream's first, %s", got, first)
	}
	if got := eval(t, again, `mint`); got != second {
		t.Errorf("the ID after a module body's: %s, want the stream's second, %s", got, second)
	}

	checked := engine(t, host.Options{Seed: 7, Check: true})
	ids := mint(t, checked)
	if got := eval(t, checked, viaModule); got != first {
		t.Errorf("a checked source's ID: %s, want the stream's first, %s", got, first)
	}
	if got := eval(t, checked, `mint`); got != second {
		t.Errorf("the next checked source's ID: %s, want the stream's second, %s", got, second)
	}
	// The module's body ran twice: as the check loaded it, on the check's
	// stream, and in the run, on the run's. Both streams start at the seed.
	want := []minted{{true, unquoted(first)}, {false, unquoted(first)}, {false, unquoted(second)}}
	if fmt.Sprint(*ids) != fmt.Sprint(want) {
		t.Errorf("the IDs handed out: %v, want %v", *ids, want)
	}

	// A body's registry as the engine builds one has no stream of its own:
	// whoever gives it to its importer hands it the importer's. One that
	// began the seed's stream again would mint the IDs the run already
	// holds.
	body, err := host.BodyBuilder(plain.Registry())()
	if err != nil {
		t.Fatalf("a body's registry: %v", err)
	}
	if id := body.GenerateID("id-"); id == unquoted(first) || id == unquoted(second) {
		t.Errorf("a body's registry began the seed's stream again: %s", id)
	}

	other := engine(t, host.Options{Seed: 8})
	mint(t, other)
	if got := eval(t, other, `mint`); got == first {
		t.Errorf("another seed gave the same ID, %s", got)
	}

	// With no seed an engine mints from the stream the process shares, so
	// two engines are given different IDs.
	a, b := engine(t, host.Options{}), engine(t, host.Options{})
	mint(t, a)
	mint(t, b)
	if x, y := eval(t, a, `mint`), eval(t, b, `mint`); x == y || x == first {
		t.Errorf("two unseeded engines: %s and %s (the seeded stream's first is %s)", x, y, first)
	}
}

// unquoted is a rendered string without its quotes.
func unquoted(s string) string { return strings.Trim(s, `'`) }
