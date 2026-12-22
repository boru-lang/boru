package rand

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// rand-int refuses a lo, then a hi, that is no concrete Integer.
func TestIntArgErrors(t *testing.T) {
	r := randRegistry(t)
	h := handler(t, "rand-int")
	litI := core.NewTypeLiteral(core.TInteger)
	if _, err := h([]core.Value{litI, core.NewInteger(5)}, nil, nil, r); err == nil {
		t.Error("rand-int: non-concrete lo should error")
	}
	if _, err := h([]core.Value{core.NewInteger(0), litI}, nil, nil, r); err == nil {
		t.Error("rand-int: non-concrete hi should error")
	}
}

// rand-string refuses a charset or a length that is not concrete, a
// negative length, and an empty charset for a length past zero; an empty
// charset makes the empty string.
func TestStringArgErrors(t *testing.T) {
	r := randRegistry(t)
	h := handler(t, "rand-string")
	litS := core.NewTypeLiteral(core.TString)
	litI := core.NewTypeLiteral(core.TInteger)
	if _, err := h([]core.Value{litS, core.NewInteger(3)}, nil, nil, r); err == nil {
		t.Error("rand-string: non-concrete charset should error")
	}
	if _, err := h([]core.Value{core.NewString("abc"), litI}, nil, nil, r); err == nil {
		t.Error("rand-string: non-concrete length should error")
	}
	if _, err := h([]core.Value{core.NewString("abc"), core.NewInteger(-1)}, nil, nil, r); err == nil {
		t.Error("rand-string: negative length should error")
	}
	if _, err := h([]core.Value{core.NewString(""), core.NewInteger(5)}, nil, nil, r); err == nil {
		t.Error("rand-string: empty charset with length>0 should error")
	}
	out, err := h([]core.Value{core.NewString(""), core.NewInteger(0)}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("rand-string empty/zero = %v, %v", out, err)
	}
	if s, _ := out[0].AsConcreteString(); s != "" {
		t.Errorf("rand-string empty/zero = %q, want empty", s)
	}
}

// rand-one-of refuses a list that is not concrete, and an empty one.
func TestOneOfErrors(t *testing.T) {
	r := randRegistry(t)
	h := handler(t, "rand-one-of")
	if _, err := h([]core.Value{core.NewTypeLiteral(core.TList)}, nil, nil, r); err == nil {
		t.Error("rand-one-of: non-concrete list should error")
	}
	if _, err := h([]core.Value{core.NewList([]core.Value{})}, nil, nil, r); err == nil {
		t.Error("rand-one-of: empty list should error")
	}
}

// rand-list-of refuses a count that is not concrete or is negative, a
// body that is not concrete, a body that raises, and a body that leaves
// no value — on the stepless lane and on the lane that runs the body.
func TestListOfInterpreterArms(t *testing.T) {
	r := randRegistry(t)
	h := handler(t, "rand-list-of")
	body := core.NewList([]core.Value{core.NewInteger(1)})
	if _, err := h([]core.Value{body, core.NewTypeLiteral(core.TInteger)}, nil, nil, r); err == nil {
		t.Error("rand-list-of: non-concrete n should error")
	}
	if _, err := h([]core.Value{body, core.NewInteger(-1)}, nil, nil, r); err == nil {
		t.Error("rand-list-of: negative n should error")
	}
	if _, err := h([]core.Value{core.NewTypeLiteral(core.TList), core.NewInteger(2)}, nil, nil, r); err == nil {
		t.Error("rand-list-of: non-concrete body should error")
	}
	badBody := core.NewList([]core.Value{core.NewWord("rand-test-undefined-word")})
	if _, err := h([]core.Value{badBody, core.NewInteger(2)}, nil, nil, r); err == nil {
		t.Error("rand-list-of: erroring body should propagate")
	}
	emptyBody := core.NewList([]core.Value{})
	if _, err := h([]core.Value{emptyBody, core.NewInteger(2)}, nil, nil, r); err == nil {
		t.Error("rand-list-of: body producing no value should error")
	}
	// The same refusal one lane over. The handler forks on
	// IsSteplessWindow, and the empty body above is stepless, so it stops
	// at that fork's own guard. `[1 drop]` holds a word, so it is not
	// stepless: it runs a sub-engine per iteration and nets nothing, the
	// only shape that reaches the loop's guard. A corpus row cannot reach
	// it: rand-list-of declares one value out, so a closure compiled for a
	// zero-net body is refused before it runs.
	dropBody := core.NewList([]core.Value{core.NewInteger(1), core.NewWord("drop")})
	if _, err := h([]core.Value{dropBody, core.NewInteger(2)}, nil, nil, r); err == nil {
		t.Error("rand-list-of: a non-stepless body producing no value should error")
	}
}

// rand-map-from refuses a schema that is not concrete, a value that is no
// body, a body that raises, and a body that leaves no value.
func TestMapFromArms(t *testing.T) {
	r := randRegistry(t)
	h := handler(t, "rand-map-from")
	if _, err := h([]core.Value{core.NewTypeLiteral(core.TMap)}, nil, nil, r); err == nil {
		t.Error("rand-map-from: non-concrete schema should error")
	}
	m1 := core.NewOrderedMap()
	m1.Set("a", core.NewInteger(5))
	if _, err := h([]core.Value{core.NewMap(m1)}, nil, nil, r); err == nil {
		t.Error("rand-map-from: non-list schema value should error")
	}
	m2 := core.NewOrderedMap()
	m2.Set("a", core.NewList([]core.Value{core.NewWord("rand-test-undefined-word")}))
	if _, err := h([]core.Value{core.NewMap(m2)}, nil, nil, r); err == nil {
		t.Error("rand-map-from: erroring body should propagate")
	}
	m3 := core.NewOrderedMap()
	m3.Set("a", core.NewList([]core.Value{}))
	if _, err := h([]core.Value{core.NewMap(m3)}, nil, nil, r); err == nil {
		t.Error("rand-map-from: body producing no value should error")
	}
}

// rand-with-seed refuses a seed that is no concrete Integer.
func TestWithSeedArgError(t *testing.T) {
	r := randRegistry(t)
	h := handler(t, "rand-with-seed")
	if _, err := h([]core.Value{core.NewTypeLiteral(core.TInteger)}, nil, nil, r); err == nil {
		t.Error("rand-with-seed: a seed that is no concrete Integer should error")
	}
}

// A module whose home cannot be made does not build: its import answers
// the failure.
func TestBuildRefusesWhenItsHomeFails(t *testing.T) {
	r := testRegistry(t)
	failHome(t, 0)
	if _, err := Module().Build(r); !errors.Is(err, errHome) {
		t.Errorf("Build = %v, want errHome", err)
	}
	if _, err := run(r, `import "boru:rand"`); err == nil || !strings.Contains(err.Error(), errHome.Error()) {
		t.Errorf("import = %v, want the home's failure", err)
	}
}

// `Rand.with-seed N` answers the failure of the home its instance needs,
// and so does Instance.
func TestWithSeedRefusesWhenItsHomeFails(t *testing.T) {
	r := randRegistry(t)
	failHome(t, 0)
	if _, err := run(r, `Rand.with-seed 5`); err == nil || !strings.Contains(err.Error(), errHome.Error()) {
		t.Errorf("Rand.with-seed 5 = %v, want the home's failure", err)
	}
	if _, err := Instance(5); !errors.Is(err, errHome) {
		t.Errorf("Instance = %v, want errHome", err)
	}
}

// When the model instance cannot be made, the check-mode shape of
// `Rand.with-seed N` falls back to a bare Map carrier.
func TestWithSeedReturnsFallback(t *testing.T) {
	failHome(t, 0)
	out := withSeedReturns(nil, nil)
	if len(out) != 1 {
		t.Fatalf("withSeedReturns fallback: got %d values, want 1", len(out))
	}
	if core.IsConcrete(&out[0]) || !out[0].Parent().Equal(core.TMap) {
		t.Errorf("fallback = %s, want a Map carrier", core.Canon([]core.Value{out[0]}))
	}
}
