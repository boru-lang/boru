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

	run := func(src string) error {
		values, err := parser.Parse(src)
		if err != nil {
			return err
		}
		_, err = NewTop(r).Run(values)
		return err
	}
	if err := run("def f gen [T] fn [[x:T] [T] [x]] f 1"); err != nil {
		t.Fatalf("a gen chain runs once gen is installed: %v", err)
	}
}

// Register returns the first failure, and a set installed on a ready
// registry is followed by its finishing steps: one that fails makes the
// install fail.
func TestRegisterReturnsAFinishingStepsFailure(t *testing.T) {
	r := newTestRegistry(t)
	r.MarkReady()
	boom := errors.New("boom")
	r.AddFinisher("test/fails", func(*Registry) error { return boom })
	if err := Register(r); !errors.Is(err, boom) {
		t.Fatalf("Register returns the finishing step's failure, got %v", err)
	}
	if err := r.Err(); err == nil || !strings.Contains(err.Error(), "finish test/fails") {
		t.Fatalf("the failure is recorded with the step's name, got %v", err)
	}
}
