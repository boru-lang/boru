package core

import (
	"fmt"
	"sync"
	"testing"
)

// help_notes_test.go pins where the help notes, and the example results a
// describe computes for a noted word, live: in the registry that registers
// the word (EnableHelpNotes, NoteHelpExamples), which a fork copies. The
// language layer once bound NoteHelpWord as the OnRegisterHook, so a fork's
// registrations wrote its parent's notes from the fork's goroutine, and the
// results were kept in a package map every engine shared.

func helpNoteSig() Signature {
	return Signature{
		Args: []*Type{TInteger},
		Impl: Go(func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return args, nil
		}),
		Returns:    []*Type{TInteger},
		BarrierPos: -1,
	}
}

func TestHelpNotesAreTakenAfterReadyOnly(t *testing.T) {
	r := newTestRegistry(t)
	r.EnableHelpNotes()
	hooked := ""
	r.OnRegisterHook = func(name string) { hooked = name }
	r.Register("hn-early", helpNoteSig())
	if r.IsHelpWord("hn-early") || hooked != "" {
		t.Fatal("a word registered before MarkReady is neither noted nor hooked")
	}
	r.MarkReady()
	r.Register("hn-late", helpNoteSig())
	if !r.IsHelpWord("hn-late") {
		t.Fatal("a word registered after MarkReady must be noted")
	}
	if hooked != "hn-late" {
		t.Fatalf("the host's OnRegisterHook fired for %q, want hn-late", hooked)
	}

	// A registry that did not ask for notes takes none; the host's hook
	// still fires.
	q := newTestRegistry(t)
	q.MarkReady()
	q.OnRegisterHook = func(name string) { hooked = name }
	q.Register("hn-quiet", helpNoteSig())
	if q.IsHelpWord("hn-quiet") {
		t.Fatal("a registry that did not ask for notes noted a word")
	}
	if hooked != "hn-quiet" {
		t.Fatalf("OnRegisterHook fired for %q, want hn-quiet", hooked)
	}
}

func TestHelpExamplesAreTheRegistrysAndANewDefinitionDropsThem(t *testing.T) {
	r := newTestRegistry(t)
	r.EnableHelpNotes()
	r.MarkReady()
	r.Register("hn-w", helpNoteSig())
	if _, done := r.HelpExamples("hn-w"); done {
		t.Fatal("no results are recorded before a describe computes them")
	}
	computed := map[string]string{"hn-w 2": "2"}
	r.NoteHelpExamples("hn-w", computed)
	computed["hn-w 2"] = "changed by the caller"
	if got, done := r.HelpExamples("hn-w"); !done || got["hn-w 2"] != "2" {
		t.Fatalf("HelpExamples(hn-w) = %v, %v; want the registry's own copy", got, done)
	}
	// A describe that found nothing to evaluate records that it ran.
	r.NoteHelpExamples("hn-none", nil)
	if got, done := r.HelpExamples("hn-none"); !done || len(got) != 0 {
		t.Fatalf("HelpExamples(hn-none) = %v, %v; want none, recorded", got, done)
	}
	// A new definition of the word drops what the old one computed.
	r.Register("hn-w", helpNoteSig())
	if _, done := r.HelpExamples("hn-w"); done {
		t.Fatal("a new definition must drop the old definition's results")
	}
	// Another registry's results are its own.
	q := newTestRegistry(t)
	if _, done := q.HelpExamples("hn-none"); done {
		t.Fatal("results are per registry")
	}
}

func TestForkTakesACopyOfTheHelpNotes(t *testing.T) {
	r := newTestRegistry(t)
	r.EnableHelpNotes()
	r.MarkReady()
	r.Register("hn-parent", helpNoteSig())
	r.NoteHelpExamples("hn-parent", map[string]string{"hn-parent 2": "2"})

	fork := r.ForkConcurrent()
	if !fork.IsHelpWord("hn-parent") {
		t.Fatal("the fork starts with its parent's notes")
	}
	if got, done := fork.HelpExamples("hn-parent"); !done || got["hn-parent 2"] != "2" {
		t.Fatalf("the fork starts with its parent's results: %v, %v", got, done)
	}
	fork.Register("hn-fork", helpNoteSig())
	if !fork.IsHelpWord("hn-fork") || r.IsHelpWord("hn-fork") {
		t.Fatal("a word the fork defines is noted in the fork's copy, not its parent's")
	}
	fork.Register("hn-parent", helpNoteSig())
	if _, done := fork.HelpExamples("hn-parent"); done {
		t.Fatal("the fork's redefinition drops the fork's results")
	}
	if _, done := r.HelpExamples("hn-parent"); !done {
		t.Fatal("the fork's redefinition must not drop its parent's results")
	}
}

// Forks register words at once: each notes in its own copy, so the parent's
// notes are untouched and the race lane, which runs this package under
// -race, sees no shared write.
func TestForksNoteHelpWordsConcurrently(t *testing.T) {
	r := newTestRegistry(t)
	r.EnableHelpNotes()
	r.MarkReady()
	forks := make([]*Registry, 8)
	for i := range forks {
		forks[i] = r.ForkConcurrent()
	}
	var wg sync.WaitGroup
	for i, f := range forks {
		wg.Add(1)
		go func(i int, f *Registry) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				name := fmt.Sprintf("hn-f%d-%d", i, j)
				f.Register(name, helpNoteSig())
				f.NoteHelpExamples(name, map[string]string{name + " 2": "2"})
			}
		}(i, f)
	}
	wg.Wait()
	for i, f := range forks {
		name := fmt.Sprintf("hn-f%d-0", i)
		if !f.IsHelpWord(name) {
			t.Errorf("fork %d did not note %s", i, name)
		}
		if r.IsHelpWord(name) {
			t.Errorf("the parent noted %s, a word fork %d defined", name, i)
		}
		other := fmt.Sprintf("hn-f%d-0", (i+1)%len(forks))
		if f.IsHelpWord(other) {
			t.Errorf("fork %d noted %s, a word another fork defined", i, other)
		}
	}
}
