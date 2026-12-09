package core

import (
	"errors"
	"strings"
	"testing"
)

func nopSet(*Registry) error { return nil }

func nopStep(*Registry, map[string]bool) error { return nil }

func TestInstallRunsASetOnce(t *testing.T) {
	var none *Registry
	if none.Installed("t/a") {
		t.Fatal("a nil registry has no set installed")
	}
	r := newTestRegistry(t)
	if r.Installed("t/a") {
		t.Fatal("a set not installed is not recorded")
	}
	runs := 0
	set := func(*Registry) error { runs++; return nil }
	for range 2 {
		if err := r.Install("t/a", set); err != nil {
			t.Fatal(err)
		}
	}
	if runs != 1 || !r.Installed("t/a") {
		t.Fatalf("a set installed twice runs once: %d runs", runs)
	}

	// Two sets that install each other end: each name is recorded before
	// its set runs.
	var a, b func(*Registry) error
	a = func(r *Registry) error { return r.Install("t/b", b) }
	b = func(r *Registry) error { return r.Install("t/c", a) }
	if err := r.Install("t/c", a); err != nil {
		t.Fatal(err)
	}
	if !r.Installed("t/b") || !r.Installed("t/c") {
		t.Fatal("both sets are installed")
	}
}

func TestInstallRecordsASetsFailure(t *testing.T) {
	r := newTestRegistry(t)
	boom := errors.New("boom")
	err := r.Install("t/bad", func(*Registry) error { return boom })
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "install t/bad") {
		t.Fatalf("the failure is returned with the set's name, got %v", err)
	}
	if !errors.Is(r.Err(), boom) {
		t.Fatalf("the failure is recorded with the registration errors, got %v", r.Err())
	}
	// The name was recorded before the set ran, so it is not run again:
	// the failure stays where it was recorded.
	if err := r.Install("t/bad", func(*Registry) error { return errors.New("again") }); err != nil {
		t.Fatalf("a set is run once, failed or not: %v", err)
	}
	if len(r.errs) != 1 {
		t.Fatalf("one failure recorded, got %v", r.errs)
	}
}

func TestFinishingStepsRunAtReadyAndAfterLaterSets(t *testing.T) {
	r := newTestRegistry(t)
	var seen []string
	step := func(name string) func(*Registry, map[string]bool) error {
		return func(*Registry, map[string]bool) error { seen = append(seen, name); return nil }
	}
	r.AddFinisher("t/f", step("f"))
	r.AddFinisher("t/f", step("f again"))
	if err := r.Install("t/before", nopSet); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 0 {
		t.Fatalf("no step runs before the registry is ready: %v", seen)
	}
	r.MarkReady()
	r.MarkReady()
	if strings.Join(seen, ",") != "f" {
		t.Fatalf("the step runs once when the registry is marked ready, and a name added twice is one step: %v", seen)
	}
	if err := r.Install("t/after", nopSet); err != nil {
		t.Fatal(err)
	}
	if err := r.Install("t/after", nopSet); err != nil {
		t.Fatal(err)
	}
	if strings.Join(seen, ",") != "f,f" {
		t.Fatalf("a set installed after ready is followed by the steps, once: %v", seen)
	}
	r.AddFinisher("t/g", step("g"))
	if strings.Join(seen, ",") != "f,f,g" {
		t.Fatalf("a step added after ready runs at once: %v", seen)
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestFinishingStepFailures(t *testing.T) {
	r := newTestRegistry(t)
	first, second := errors.New("first"), errors.New("second")
	runs := 0
	r.AddFinisher("t/one", func(*Registry, map[string]bool) error { runs++; return first })
	r.AddFinisher("t/two", func(*Registry, map[string]bool) error { runs++; return second })
	r.MarkReady()
	if runs != 2 || len(r.errs) != 2 {
		t.Fatalf("every step runs and each failure is recorded: %d runs, %v", runs, r.errs)
	}
	if got := r.errs[1].Error(); got != "finish t/two: second" {
		t.Fatalf("a failure is recorded with its step's name, got %q", got)
	}
	err := r.Install("t/later", nopSet)
	if !errors.Is(err, first) || runs != 4 {
		t.Fatalf("an install after ready returns the steps' first failure: %v after %d runs", err, runs)
	}
	r.AddFinisher("t/three", func(*Registry, map[string]bool) error { return errors.New("third") })
	if got := r.errs[len(r.errs)-1].Error(); got != "finish t/three: third" {
		t.Fatalf("a step added after ready runs at once, and its failure is recorded, got %q", got)
	}
}

// A finishing step is handed its record on the registry: the same map at
// every run, which the registry keeps, so a later run sees what an earlier
// one marked and does only what is new.
func TestFinishingStepKeepsItsRecordOnTheRegistry(t *testing.T) {
	r := newTestRegistry(t)
	var made []string
	// The step makes each word it finds new, as def's keyword forms do.
	r.AddFinisher("t/make", func(r *Registry, done map[string]bool) error {
		for _, w := range []string{"t-a", "t-b"} {
			if !done[w] && r.Installed(w) {
				done[w] = true
				made = append(made, w)
			}
		}
		return nil
	})
	if err := r.Install("t-a", nopSet); err != nil {
		t.Fatal(err)
	}
	r.MarkReady()
	if err := r.Install("t-b", nopSet); err != nil {
		t.Fatal(err)
	}
	if err := r.Install("t/other", nopSet); err != nil {
		t.Fatal(err)
	}
	if strings.Join(made, ",") != "t-a,t-b" {
		t.Fatalf("each word is made once, at the run that finds it: %v", made)
	}
	if done := r.finishers[0].done; !done["t-a"] || !done["t-b"] || len(done) != 2 {
		t.Fatalf("the registry keeps the step's record: %v", done)
	}
}

// A fork keeps its own record of the sets and steps: an Install or a step
// added on either side is not the other's, and a step's record is copied,
// so what a step does on one side is not done on the other.
func TestForkKeepsItsOwnSetsAndSteps(t *testing.T) {
	r := newTestRegistry(t)
	if err := r.Install("t/shared", nopSet); err != nil {
		t.Fatal(err)
	}
	// The step marks each set it finds installed, as a step marks what it
	// has done.
	r.AddFinisher("t/one", func(r *Registry, done map[string]bool) error {
		for _, name := range []string{"t/shared", "t/fork", "t/parent"} {
			if r.Installed(name) {
				done[name] = true
			}
		}
		return nil
	})
	r.MarkReady()
	fork := r.ForkConcurrent()
	if !fork.Installed("t/shared") || len(fork.finishers) != 1 {
		t.Fatal("a fork starts with its parent's sets and steps")
	}
	if !fork.finishers[0].done["t/shared"] {
		t.Fatal("a fork starts with what its parent's steps had done")
	}
	if err := fork.Install("t/fork", nopSet); err != nil {
		t.Fatal(err)
	}
	if err := r.Install("t/parent", nopSet); err != nil {
		t.Fatal(err)
	}
	if mine, its := r.finishers[0].done, fork.finishers[0].done; mine["t/fork"] || its["t/parent"] ||
		!mine["t/parent"] || !its["t/fork"] {
		t.Fatalf("what a step does on one side is that side's: parent %v, fork %v", mine, its)
	}
	fork.AddFinisher("t/fork-step", nopStep)
	r.AddFinisher("t/parent-step", nopStep)
	if r.Installed("t/fork") || fork.Installed("t/missing") {
		t.Fatal("a set installed on the fork is the fork's")
	}
	if len(r.finishers) != 2 || r.finishers[1].name != "t/parent-step" {
		t.Fatalf("the parent's steps are its own: %v", r.finishers)
	}
	if len(fork.finishers) != 2 || fork.finishers[1].name != "t/fork-step" {
		t.Fatalf("the fork's steps are its own: %v", fork.finishers)
	}
}

func TestRegisterCoreDefaultRecordsAnUnregisteredWord(t *testing.T) {
	r := newTestRegistry(t)
	r.RegisterCoreDefault("t-never", Signature{Args: []*Type{TInteger}})
	if r.Lookup("t-never") != nil {
		t.Fatal("defaults for a word never registered install nothing")
	}
	if err := r.Err(); err == nil || !strings.Contains(err.Error(), `"t-never"`) {
		t.Fatalf("the refusal is recorded and names the word, got %v", err)
	}
	var none *Registry
	none.RegisterCoreDefault("t-never") // a nil registry ignores it
}

func TestRegisterNativeFuncRefusesOneSignature(t *testing.T) {
	r := newTestRegistry(t)
	tooMany := make([]*Type, MaxArgs+1)
	for i := range tooMany {
		tooMany[i] = TAny
	}
	r.RegisterNativeFunc(NativeFunc{Name: "t-mixed", Signatures: []Signature{
		{Args: tooMany, BarrierPos: -1},
		{Args: []*Type{TInteger}, BarrierPos: -1},
	}})
	fn := r.Lookup("t-mixed")
	if fn == nil || len(fn.Signatures) != 1 || SigArgType(&fn.Signatures[0], 0) != TInteger {
		t.Fatalf("the signature with too many arguments is refused and the other registers: %v", fn)
	}
	if err := r.Err(); err == nil || !strings.Contains(err.Error(), `signature for "t-mixed" has`) {
		t.Fatalf("the refusal is recorded, got %v", err)
	}
	r.RegisterNativeFunc(NativeFunc{Name: "t-none", Signatures: []Signature{{Args: tooMany, BarrierPos: -1}}})
	if r.Lookup("t-none") != nil || r.IsBuiltinWord("t-none") {
		t.Fatal("a word whose every signature is refused is not registered")
	}
}

// A word's list is put in order as its signatures arrive. The arrays the
// author passed, and the lists earlier holders were handed, are not
// written.
func TestRegisterOrdersAndKeepsEarlierLists(t *testing.T) {
	r := newTestRegistry(t)
	table := []Signature{
		{Args: []*Type{TAny}, Returns: []*Type{TInteger}, BarrierPos: -1},
		{Args: []*Type{TInteger}, BarrierPos: -1},
		{Args: []*Type{TInteger, TInteger}, BarrierPos: -1},
	}
	r.RegisterNativeFunc(NativeFunc{Name: "t-word", Signatures: table})
	if SigArgType(&table[0], 0) != TAny || table[2].TotalArgs() != 2 {
		t.Fatal("the author's table keeps its order")
	}
	held := r.Lookup("t-word").Signatures
	if held[0].TotalArgs() != 2 || SigArgType(&held[1], 0) != TInteger || SigArgType(&held[2], 0) != TAny {
		t.Fatalf("the word's list is in signature order: %v", held)
	}

	own := []Signature{
		{Args: []*Type{TAny}, Returns: []*Type{TString}, BarrierPos: -1},
		{Args: []*Type{TString}, BarrierPos: -1},
	}
	r.Register("t-word", own...)
	if SigArgType(&own[0], 0) != TAny {
		t.Fatal("the caller's signatures keep their order")
	}
	if len(held) != 3 || SigArgType(&held[2], 0) != TAny {
		t.Fatal("an earlier holder's list is not written")
	}
	now := r.Lookup("t-word").Signatures
	if len(now) != 5 || SigArgType(&now[3], 0) != TAny || SigArgType(&now[4], 0) != TAny {
		t.Fatalf("the new signatures are placed in order: %v", now)
	}
	// The two Any signatures compare equal: the one registered first stays
	// first.
	if now[3].Returns[0] != TInteger || now[4].Returns[0] != TString {
		t.Fatal("signatures that compare equal keep their order")
	}

	r.Register("t-fresh", own...)
	if SigArgType(&own[0], 0) != TAny || SigArgType(&r.Lookup("t-fresh").Signatures[0], 0) != TString {
		t.Fatal("a new word's list is a copy of the caller's, in order")
	}
}
