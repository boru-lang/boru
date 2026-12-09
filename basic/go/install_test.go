package basic

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// Each set installs alone: its own words, and none of the others'.
func TestSetsInstallAlone(t *testing.T) {
	cases := []struct {
		name    string
		install func(*Registry) error
		has     []string
		lacks   []string
	}{
		{"basic/stack", InstallStack, []string{"dup", "roll"}, []string{"def", "if"}},
		{"basic/definitions", InstallDefinitions, []string{"def", "fn", "const"}, []string{"dup", "gen"}},
		{"basic/generics", InstallGenerics, []string{"gen", "of"}, []string{"def", "fn"}},
		{"basic/types", InstallTypes, nil, []string{"def", "dup"}},
		{"basic/control", InstallControl, []string{"if", "for", "error"}, []string{"def", "dup"}},
	}
	for _, c := range cases {
		r := newTestRegistry(t)
		if err := c.install(r); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		r.MarkReady()
		if err := r.Err(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !r.Installed(c.name) {
			t.Fatalf("%s is recorded as installed", c.name)
		}
		for _, w := range c.has {
			if !r.IsBuiltinWord(w) {
				t.Fatalf("%s installs %s", c.name, w)
			}
		}
		for _, w := range c.lacks {
			if r.IsBuiltinWord(w) {
				t.Fatalf("%s does not install %s", c.name, w)
			}
		}
	}
}

// def's keyword forms are a finishing step over the constructors installed
// by then. A gen chain runs gen's handler first, so it waits for gen: a set
// installed on the ready registry runs the step again, which adds what the
// set made possible and repeats nothing.
func TestDefKeywordFormsFollowTheSets(t *testing.T) {
	r := newTestRegistry(t)
	r.SetParseFunc(parser.Parse)
	if err := InstallDefinitions(r); err != nil {
		t.Fatal(err)
	}
	// forms counts def's keyword forms by the keyword in their second
	// slot: a constructor's name, or gen for a chain.
	forms := func() (plain, chains int) {
		def := r.Lookup("def")
		for i := range def.Signatures {
			pat, ok := core.SigPattern(&def.Signatures[i], 1)
			if !ok {
				continue
			}
			if name, _ := pat.AsConcreteAtom(); name == "gen" {
				chains++
			} else {
				plain++
			}
		}
		return plain, chains
	}
	if plain, chains := forms(); plain+chains != 0 {
		t.Fatalf("no keyword form before the registry is ready: %d plain, %d chains", plain, chains)
	}
	r.MarkReady()
	plain, chains := forms()
	if plain == 0 || chains != 0 {
		t.Fatalf("the plain forms, and no gen chain without gen: %d plain, %d chains", plain, chains)
	}
	if err := InstallGenerics(r); err != nil {
		t.Fatal(err)
	}
	if again, chains := forms(); again != plain || chains == 0 {
		t.Fatalf("gen's set brings the chains and repeats no plain form: %d plain, then %d plain and %d chains",
			plain, again, chains)
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}

	if err := runOn(r, "def f gen [T] fn [[x:T] [T] [x]] f 1"); err != nil {
		t.Fatalf("a gen chain runs once gen is installed: %v", err)
	}
}

// runOn runs src on r and returns its error.
func runOn(r *Registry, src string) error {
	values, err := parser.Parse(src)
	if err != nil {
		return err
	}
	_, err = NewTop(r).Run(values)
	return err
}

// A fork's keyword forms are its own: generics installed on the fork make
// the gen chains there, and installed on the parent after, make them there
// too. The record of what the step had made was one map for both, and the
// parent's install found the chains made.
func TestDefKeywordFormsOnAForkAndItsParent(t *testing.T) {
	r := newTestRegistry(t)
	r.SetParseFunc(parser.Parse)
	if err := InstallDefinitions(r); err != nil {
		t.Fatal(err)
	}
	r.MarkReady()
	before := len(r.Lookup("def").Signatures)
	fork := r.ForkConcurrent()
	for _, reg := range []*Registry{fork, r} {
		if err := InstallGenerics(reg); err != nil {
			t.Fatal(err)
		}
	}
	mine, its := len(r.Lookup("def").Signatures), len(fork.Lookup("def").Signatures)
	if mine != its || mine <= before {
		t.Fatalf("both sides make the gen chains: %d forms before, then %d on the parent and %d on the fork",
			before, mine, its)
	}
	for _, reg := range []*Registry{fork, r} {
		if err := runOn(reg, "def f gen [T] fn [[x:T] [T] [x]] f 1"); err != nil {
			t.Fatalf("a gen chain runs on each side: %v", err)
		}
	}
}

// An overload a later set adds to a constructor def already mirrors gets
// its keyword forms, as it does from a set installed before the registry is
// ready, and no form is made twice.
func TestDefKeywordFormsForALaterOverload(t *testing.T) {
	overload := func(r *Registry) error {
		r.Register("fnsig", Signature{
			Args: []*Type{TInteger},
			Impl: Go(func([]Value, map[string]Value, []Value, *Registry) ([]Value, error) {
				return []Value{NewTypeLiteral(TInteger)}, nil
			}),
			BarrierPos: -1,
		})
		return nil
	}
	build := func(late bool) *Registry {
		r := newTestRegistry(t)
		r.SetParseFunc(parser.Parse)
		if err := InstallDefinitions(r); err != nil {
			t.Fatal(err)
		}
		if late {
			r.MarkReady()
		}
		if err := r.Install("test/fnsig-overload", overload); err != nil {
			t.Fatal(err)
		}
		r.MarkReady()
		return r
	}
	early, late := build(false), build(true)
	forms := len(late.Lookup("def").Signatures)
	if want := len(early.Lookup("def").Signatures); forms != want {
		t.Fatalf("a later overload gets the forms an earlier one does: %d, not %d", forms, want)
	}
	if err := runOn(late, "def T fnsig 7"); err != nil {
		t.Fatalf("the later overload's keyword form runs: %v", err)
	}
	if err := late.Install("test/nothing-new", func(*Registry) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if again := len(late.Lookup("def").Signatures); again != forms {
		t.Fatalf("a run with nothing new makes no form twice: %d forms, then %d", forms, again)
	}
}

// Register returns the first failure, and a set installed on a ready
// registry is followed by its finishing steps: one that fails makes the
// install fail.
func TestRegisterReturnsAFinishingStepsFailure(t *testing.T) {
	r := newTestRegistry(t)
	r.MarkReady()
	boom := errors.New("boom")
	r.AddFinisher("test/fails", func(*Registry, map[string]bool) error { return boom })
	if err := Register(r); !errors.Is(err, boom) {
		t.Fatalf("Register returns the finishing step's failure, got %v", err)
	}
	if err := r.Err(); err == nil || !strings.Contains(err.Error(), "finish test/fails") {
		t.Fatalf("the failure is recorded with the step's name, got %v", err)
	}
}
