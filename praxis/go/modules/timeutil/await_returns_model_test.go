package timeutil

// The await RESULT MODEL, exercised directly. The shapes it can prove come
// from doAwait's own statement order, and the two declines (a non-concrete
// parallels list, a mode whose residual is the winning branch's whole
// residual) are not reachable through the spec corpus — a run always has a
// concrete list, and `first` / `any` are non-deterministic. So they are
// driven here, against the same functions the handler dispatches through.

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// wantResidual asserts a one-value residual whose carrier node is want.
func wantResidual(t *testing.T, label string, got []core.Value, want *core.Type) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("%s: got %d residual values, want 1", label, len(got))
	}
	if got[0].Parent() != want {
		t.Errorf("%s: residual %v, want %v", label, got[0].Parent(), want)
	}
}

func TestAwaitResidualDeclines(t *testing.T) {
	// A non-concrete parallels list: doAwait raises before it reads a mode,
	// so there is no residual to model.
	wantResidual(t, "carrier parallels", awaitResidual(nil, "all", core.NewCarrier(core.TList)), core.TAny)

	// An unknown mode raises — not modellable.
	wantResidual(t, "mode bogus",
		awaitResidual(nil, "bogus", core.NewList([]core.Value{core.NewList(nil)})), core.TAny)
}

// first / any hand back the WINNING branch's whole residual — any type at
// ANY ARITY, including zero — so the model is the variadic spread, not a
// one-seat Any (NUR067). The element is the deliberate Any of an unbounded
// winner (the SpreadPayload contract note).
func TestAwaitResidualWinnerModesAreVariadic(t *testing.T) {
	nonEmpty := core.NewList([]core.Value{core.NewList(nil)})
	for _, mode := range []string{"first", "any"} {
		got := awaitResidual(nil, mode, nonEmpty)
		if len(got) != 1 {
			t.Fatalf("%s: got %d residual values, want the one spread", mode, len(got))
		}
		elem, ok := core.IsVariadicSpread(got[0])
		if !ok {
			t.Fatalf("%s: residual %+v, want a variadic-spread carrier", mode, got[0])
		}
		if !core.ValueType(elem).Equal(core.TAny) {
			t.Errorf("%s: spread element %v, want the deliberate Any", mode, elem)
		}
		// A NON-CONCRETE parallels list is variadic too: the runtime list
		// could be empty (one List) or not (the winner's residual), so only
		// the spread covers both counts.
		carrier := awaitResidual(nil, mode, core.NewCarrier(core.TList))
		if _, ok := core.IsVariadicSpread(carrier[0]); !ok {
			t.Errorf("%s: carrier parallels must model variadic, got %+v", mode, carrier[0])
		}
	}
}

func TestAwaitResidualEmptyListPrecedesTheMode(t *testing.T) {
	// doAwait returns the empty List BEFORE the mode switch, so an empty
	// parallels list models as a List for every mode — including one with
	// no runner at all. This is the ordering the mirror has to honour.
	for _, mode := range []string{"all", "full", "first", "any", "bogus"} {
		wantResidual(t, "empty/"+mode, awaitResidual(nil, mode, core.NewList(nil)), core.TList)
	}
}

// The emptiness predicate is shared by the mirror and the result model, and
// this is the test that keeps them shared: two copies of it drifted once
// already, and in the MIRROR the drift flags an error-severity diagnostic on
// a program doAwait runs to completion.
func TestAwaitParallelsEmptyMatchesTheHandler(t *testing.T) {
	// A NIL payload is empty, exactly as doAwait's len(Slice()) reads it.
	if !awaitParallelsEmpty(core.NewList(nil)) {
		t.Error("nil-backed list: not empty, but doAwait returns the empty List for it")
	}
	if !awaitParallelsEmpty(core.NewList([]core.Value{})) {
		t.Error("zero-length list: not empty")
	}
	if awaitParallelsEmpty(core.NewList([]core.Value{core.NewList(nil)})) {
		t.Error("one-branch list reads as empty — the mode switch would be skipped")
	}
	// A non-list cannot be asked for a length; the gate keeps it out, and the
	// predicate must not claim emptiness for it either.
	if awaitParallelsEmpty(core.NewInteger(5)) {
		t.Error("non-list reads as empty")
	}
}

func TestAwaitResidualKnownModes(t *testing.T) {
	nonEmpty := core.NewList([]core.Value{core.NewList(nil)})

	// full has no error escape: always a List, and a list of MAPS.
	full := awaitResidual(nil, "full", nonEmpty)
	wantResidual(t, "full", full, core.TList)
	ci, ok := full[0].Data().(core.ChildTypeInfo)
	if !ok || ci.Child.Parent() != core.TMap {
		t.Errorf("full: element carrier %+v (typed=%v), want a Map", full[0].Data(), ok)
	}

	// all is List-or-Error, named as a dynamic union so the claim does not
	// distribute over dispatch (a strict disjunct declines `… get 0`).
	all := awaitResidual(nil, "all", nonEmpty)
	if len(all) != 1 {
		t.Fatalf("all: got %d residual values, want 1", len(all))
	}
	if !core.IsDynamic(&all[0]) {
		t.Errorf("all: residual is strict; a strict disjunct false-positives on list consumers")
	}
	di, err := core.AsDisjunct(all[0])
	if err != nil {
		t.Fatalf("all: residual is not a disjunct: %v", err)
	}
	// The alternatives are bare type NODES, so the node is ValueType, not
	// Parent — the same discrimination typeCovered makes before it decomposes
	// a disjunct. Compared with Equal, not pointer identity: ValueType hands
	// back the address of a by-value type literal, which is exactly the
	// non-canonical pointer NodeOf resolves.
	if len(di.Alternatives) != 2 ||
		!core.ValueType(di.Alternatives[0]).Equal(core.TList) ||
		!core.ValueType(di.Alternatives[1]).Equal(core.TError) {
		t.Errorf("all: alternatives %v, want [List Error]", di.Alternatives)
	}
}

func TestAwaitOptsReturnsDeclinesUnreadableOptions(t *testing.T) {
	// The mode has to be READ before it can select a shape: an options
	// carrier resolves nothing — including the ARITY, since a runtime
	// first/any mode is reachable, so the model is the variadic spread
	// (NUR067), never the one-seat "all" default (that default belongs to a
	// map that is present and simply missing a mode key).
	unread := awaitOptsReturns([]core.Value{core.NewCarrier(core.TOptions), core.NewList(nil)}, nil)
	if len(unread) != 1 {
		t.Fatalf("options carrier: got %d residual values, want the one spread", len(unread))
	}
	if _, ok := core.IsVariadicSpread(unread[0]); !ok {
		t.Errorf("options carrier: residual %+v, want a variadic-spread carrier", unread[0])
	}

	// Short args cannot reach the reader either. A ReturnsFn is called with
	// the matched operands, so this is defensive — but the rule is that a
	// handler-side index is guarded, not that it is provably safe.
	short := awaitOptsReturns(nil, nil)
	if len(short) != 1 {
		t.Fatalf("short args: got %d residual values, want the one spread", len(short))
	}
	if _, ok := core.IsVariadicSpread(short[0]); !ok {
		t.Errorf("short args: residual %+v, want a variadic-spread carrier", short[0])
	}
	wantResidual(t, "short args (1-arg form)", awaitDefaultReturns(nil, nil), core.TAny)
}

func TestAwaitModeNameFallsBackToDefault(t *testing.T) {
	if got := awaitModeName(core.NewString("full"), "all"); got != "full" {
		t.Errorf("String mode: %q, want full", got)
	}
	if got := awaitModeName(core.NewAtom("first"), "all"); got != "first" {
		t.Errorf("Atom mode: %q, want first", got)
	}
	// Neither String nor Atom: the handler keeps its default rather than
	// raising, and the model has to inherit that.
	if got := awaitModeName(core.NewInteger(5), "all"); got != "all" {
		t.Errorf("Integer mode: %q, want the default all", got)
	}
}

func TestAwaitRunnerTableMatchesTheMirror(t *testing.T) {
	for _, mode := range []string{"all", "full", "first", "any"} {
		if awaitRunner(mode) == nil {
			t.Errorf("awaitRunner(%q) is nil — the mirror would flag a mode that runs", mode)
		}
	}
	if awaitRunner("bogus") != nil {
		t.Error("awaitRunner(bogus) is non-nil — the mirror would miss a mode that raises")
	}
}

// optsMap is await's options map with the mode given.
func optsMap(mode string) core.Value {
	m := core.NewOrderedMap()
	m.Set("mode", core.NewString(mode))
	return core.NewMap(m)
}

// The two forms' models read concrete operands through awaitResidual,
// the 2-arg form at the mode its options name and the 1-arg form at all.
func TestAwaitReturnsModelsReadConcreteOperands(t *testing.T) {
	nonEmpty := core.NewList([]core.Value{core.NewList(nil)})
	full := awaitOptsReturns([]core.Value{optsMap("full"), nonEmpty}, nil)
	wantResidual(t, "{mode:'full'}", full, core.TList)
	if ci, ok := full[0].Data().(core.ChildTypeInfo); !ok || ci.Child.Parent() != core.TMap {
		t.Errorf("{mode:'full'}: element carrier %+v, want a Map", full[0].Data())
	}
	all := awaitDefaultReturns([]core.Value{nonEmpty}, nil)
	if len(all) != 1 || !core.IsDynamic(&all[0]) {
		t.Errorf("the 1-arg form: %v, want all's dynamic List-or-Error", all)
	}
	wantResidual(t, "the 1-arg form over []", awaitDefaultReturns([]core.Value{core.NewList(nil)}, nil), core.TList)
}

// awaitMirrorDiagnostics is the await_error diagnostics the mirror records
// on r for args, in check mode.
func awaitMirrorDiagnostics(t *testing.T, args ...core.Value) int {
	t.Helper()
	r := wordsRegistry(t)
	defer r.Check.Begin()()
	out := awaitModeMirror()(args, r)
	if len(out) != 1 {
		t.Fatalf("the mirror's residual: %v, want one value", out)
	}
	n := 0
	for _, d := range r.Check.Diagnostics {
		if d.Code == "await_error" && d.Word == "await" {
			n++
		}
	}
	return n
}

// The check pass flags an unknown mode await is sure to refuse — and only
// that: an empty parallels list returns before the mode is read, a known
// mode runs, and an operand the check cannot read (a carrier, a list
// missing) closes the gate.
func TestAwaitModeMirror(t *testing.T) {
	branches := core.NewList([]core.Value{core.NewList([]core.Value{core.NewInteger(1)})})
	for _, c := range []struct {
		name string
		args []core.Value
		want int
	}{
		{"an unknown mode", []core.Value{optsMap("bogus"), branches}, 1},
		{"an unknown mode over no branches", []core.Value{optsMap("bogus"), core.NewList(nil)}, 0},
		{"a known mode", []core.Value{optsMap("first"), branches}, 0},
		{"options the check cannot read", []core.Value{core.NewCarrier(core.TOptions), branches}, 0},
		{"branches the check cannot read", []core.Value{optsMap("bogus"), core.NewCarrier(core.TList)}, 0},
		{"one operand", []core.Value{optsMap("bogus")}, 0},
	} {
		if got := awaitMirrorDiagnostics(t, c.args...); got != c.want {
			t.Errorf("%s: %d diagnostics, want %d", c.name, got, c.want)
		}
	}
	// Outside check mode the mirror models the result and records nothing.
	r := wordsRegistry(t)
	if out := awaitModeMirror()([]core.Value{optsMap("bogus"), branches}, r); len(out) != 1 || len(r.Check.Diagnostics) != 0 {
		t.Errorf("outside check mode: %v, %v; want the residual alone", out, r.Check.Diagnostics)
	}
}
