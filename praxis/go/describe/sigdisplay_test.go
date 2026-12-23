package describe

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// How describe renders a signature slot a pattern constrains
// (sigArgDisplay, sigDisplayPattern), and fn's three signatures as describe
// lists them.

func TestSigArgDisplayNegationPattern(t *testing.T) {
	neg := core.NewNegation(core.NewTypeLiteral(core.TList))
	sig := core.Signature{
		Args:     []*core.Type{core.TAny, core.TAny},
		Patterns: map[int]core.Value{0: neg},
	}
	if got := sigArgDisplay(&sig, 0, core.TAny); got != "(tnot List)" {
		t.Fatalf("negation pattern slot: want (tnot List), got %q", got)
	}
	if got := sigArgDisplay(&sig, 1, core.TAny); got != core.TAny.String() {
		t.Fatalf("pattern-free slot: want %q, got %q", core.TAny.String(), got)
	}
}

func TestSigArgDisplayNonNegationPatternKeepsType(t *testing.T) {
	sig := core.Signature{
		Args:     []*core.Type{core.TInteger},
		Patterns: map[int]core.Value{0: core.NewInteger(0)},
	}
	if got := sigArgDisplay(&sig, 0, core.TInteger); got != core.TInteger.String() {
		t.Fatalf("literal pattern keeps the historical type rendering: want %q, got %q", core.TInteger.String(), got)
	}
}

func TestSigArgDisplayNegationOfNonBareInner(t *testing.T) {
	// A negation of a concrete value renders through the value's own
	// String (no bare lattice leaf to name).
	sig := core.Signature{
		Args:     []*core.Type{core.TAny},
		Patterns: map[int]core.Value{0: core.NewNegation(core.NewInteger(5))},
	}
	if got := sigArgDisplay(&sig, 0, core.TAny); got != "(tnot 5)" {
		t.Fatalf("negation of concrete inner: want (tnot 5), got %q", got)
	}
}

func TestSigDisplayPatternFromParams(t *testing.T) {
	// After normalizeSig, Params carry the Pattern; the display helper
	// must read that store too (not just the positional mirror).
	neg := core.NewNegation(core.NewTypeLiteral(core.TList))
	sig := core.Signature{
		Params: []core.FnParam{{Type: core.TAny, Pattern: &neg}, {Type: core.TAny}},
	}
	if got := sigArgDisplay(&sig, 0, core.TAny); got != "(tnot List)" {
		t.Fatalf("params-stored pattern: want (tnot List), got %q", got)
	}
	if _, ok := sigDisplayPattern(&sig, 1); ok {
		t.Fatal("params-stored: position 1 declares no pattern")
	}
}

func TestDescribeFnShowsTripleSig(t *testing.T) {
	r := reg(t)
	info := BuildFuncInfo(r, "fn")
	if info == nil {
		t.Fatal("no FuncInfo for fn")
	}
	if len(info.Sigs) != 3 {
		t.Fatalf("fn: want 3 sigs in describe data, got %d", len(info.Sigs))
	}
	// Match order: the 3-arg triple sig sorts first (arity), the
	// spec-list sig second, and the 0-argument refusal last (NUR091: a
	// bare `fn` raises through a declared signature of its own).
	if len(info.Sigs[0].Args) != 3 || info.Sigs[0].Args[0] != "(tnot List)" {
		t.Fatalf("fn sig 0: want triple form with (tnot List) input, got %v", info.Sigs[0].Args)
	}
	if info.Sigs[0].Args[2] != core.TList.String() {
		t.Fatalf("fn sig 0: want a List-typed body slot, got %v", info.Sigs[0].Args)
	}
	if len(info.Sigs[1].Args) != 1 {
		t.Fatalf("fn sig 1: want the 1-arg spec-list form, got %v", info.Sigs[1].Args)
	}
	if len(info.Sigs[2].Args) != 0 {
		t.Fatalf("fn sig 2: want the 0-argument refusal, got %v", info.Sigs[2].Args)
	}
}
