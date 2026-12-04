package core

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// Pins for the levels the count carries for the language layer
// (nesting_levels.go): the imports and the sandboxes in progress are the
// STACK's — shared by the registries nested on it, absent from a fork that
// outlives the call that made it, and handed on, with the runs, to a fork
// its maker waits for.

func TestImportsAndSandboxesInProgress(t *testing.T) {
	// Nothing is in progress on a registry that has not counted, and asking
	// makes no count: a registry may be read from several goroutines.
	bare := &Registry{}
	if got := bare.ImportsInProgress(); got != nil {
		t.Fatalf("a bare registry's imports in progress = %v, want none", got)
	}
	if got := bare.SandboxDepth(); got != 0 {
		t.Fatalf("a bare registry's sandbox depth = %d, want 0", got)
	}
	if bare.evalStack != nil {
		t.Fatal("reading what is in progress made the registry's count")
	}

	// Leaving with nothing in progress does nothing — it is not a panic,
	// and it does not take the depth below none.
	r := nestReg(t)
	r.LeaveImport()
	r.LeaveSandbox()
	if got := r.ImportsInProgress(); got != nil {
		t.Fatalf("after leaving an import that was never entered: %v", got)
	}
	if got := r.SandboxDepth(); got != 0 {
		t.Fatalf("after leaving a sandbox that was never entered: depth %d", got)
	}

	// Imports are a chain, outermost first; the innermost leaves first.
	r.EnterImport("a.boru")
	r.EnterImport("lib/b.boru")
	if got, want := r.ImportsInProgress(), []string{"a.boru", "lib/b.boru"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("imports in progress = %v, want %v", got, want)
	}
	// The slice handed out is the caller's: writing it reaches nothing.
	mine := r.ImportsInProgress()
	mine[0] = "scribbled"
	_ = append(mine, "extra")
	if got, want := r.ImportsInProgress(), []string{"a.boru", "lib/b.boru"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a caller's write reached the chain: %v", got)
	}
	// The count compares no names: the same one may be entered twice, and
	// what refuses that is the layer that owns what a name means.
	r.EnterImport("a.boru")
	if got := r.ImportsInProgress(); len(got) != 3 || got[2] != "a.boru" {
		t.Fatalf("the same name entered again: %v", got)
	}
	r.LeaveImport()
	r.LeaveImport()
	if got, want := r.ImportsInProgress(), []string{"a.boru"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after the two inner imports left: %v, want %v", got, want)
	}

	// Sandboxes are a depth.
	r.EnterSandbox()
	r.EnterSandbox()
	if got := r.SandboxDepth(); got != 2 {
		t.Fatalf("two sandboxes in progress: depth %d", got)
	}
	r.LeaveSandbox()
	if got := r.SandboxDepth(); got != 1 {
		t.Fatalf("after the inner sandbox left: depth %d", got)
	}

	// A registry nested under another is on the same stack: one chain and
	// one depth, entered through either and read through either.
	mod := nestReg(t)
	mod.NestUnder(r)
	if got, want := mod.ImportsInProgress(), []string{"a.boru"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the nested registry sees imports %v, want its caller's %v", got, want)
	}
	if got := mod.SandboxDepth(); got != 1 {
		t.Fatalf("the nested registry sees sandbox depth %d, want its caller's 1", got)
	}
	mod.EnterImport("c.boru")
	mod.EnterSandbox()
	if got, want := r.ImportsInProgress(), []string{"a.boru", "c.boru"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("an import entered through the nested registry: the caller sees %v, want %v", got, want)
	}
	if got := r.SandboxDepth(); got != 2 {
		t.Fatalf("a sandbox entered through the nested registry: the caller sees depth %d, want 2", got)
	}
	// …and a registry that is not nested under it is on another stack.
	other := nestReg(t)
	if got := other.ImportsInProgress(); got != nil {
		t.Fatalf("an unrelated registry sees imports %v", got)
	}
	if got := other.SandboxDepth(); got != 0 {
		t.Fatalf("an unrelated registry sees sandbox depth %d", got)
	}

	mod.LeaveSandbox()
	mod.LeaveImport()
	r.LeaveSandbox()
	r.LeaveImport()
	if r.ImportsInProgress() != nil || r.SandboxDepth() != 0 {
		t.Fatalf("after everything left: %v / %d", r.ImportsInProgress(), r.SandboxDepth())
	}
}

func TestForkStartsWhereItsMakerStandsOnlyWhenTheMakerWaits(t *testing.T) {
	r := nestReg(t)
	r.SetRunDepthLimit(50)
	r.EnterImport("main/a.boru")
	r.EnterImport("main/b.boru")
	r.EnterSandbox()
	r.nesting().runs = 7 // seven runs in progress where the fork is made

	// A fork that outlives the call that made it is nested in nothing by
	// the time it runs: a fresh count under the same limits.
	detached := r.ForkConcurrent()
	if got := detached.ImportsInProgress(); got != nil {
		t.Fatalf("a detached fork starts with imports in progress: %v", got)
	}
	if got := detached.SandboxDepth(); got != 0 {
		t.Fatalf("a detached fork starts %d sandboxes deep", got)
	}
	if _, runs := detached.EvalNesting(); runs != 0 {
		t.Fatalf("a detached fork starts with %d runs in progress", runs)
	}
	if detached.RunDepthLimit() != 50 {
		t.Fatalf("a detached fork's run limit = %d, want its maker's 50", detached.RunDepthLimit())
	}

	// A fork its maker waits for is one more level of the maker's nesting:
	// the maker's imports and sandboxes, and its runs with one more for the
	// fork itself — on a count of its own.
	nested := r.ForkNested()
	if nested.nesting() == r.nesting() {
		t.Fatal("a nested fork shares its maker's count: two goroutines would write one")
	}
	if got, want := nested.ImportsInProgress(), []string{"main/a.boru", "main/b.boru"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a nested fork's imports in progress = %v, want its maker's %v", got, want)
	}
	if got := nested.SandboxDepth(); got != 1 {
		t.Fatalf("a nested fork's sandbox depth = %d, want its maker's 1", got)
	}
	if stack, runs := nested.EvalNesting(); stack != 0 || runs != 8 {
		t.Fatalf("a nested fork starts at %d bytes / %d runs, want an empty stack and the maker's 7 runs and one", stack, runs)
	}
	if nested.RunDepthLimit() != 50 {
		t.Fatalf("a nested fork's run limit = %d, want its maker's 50", nested.RunDepthLimit())
	}
	// What the fork enters and leaves afterwards is its own, and so is what
	// the maker does: the chain was copied, not shared.
	nested.EnterImport("main/c.boru")
	nested.EnterSandbox()
	r.LeaveImport()
	if got, want := r.ImportsInProgress(), []string{"main/a.boru"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the fork's import reached its maker, or the maker's leave did not take: %v", got)
	}
	if got, want := nested.ImportsInProgress(), []string{"main/a.boru", "main/b.boru", "main/c.boru"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the maker's leave reached the fork: %v, want %v", got, want)
	}
	if r.SandboxDepth() != 1 || nested.SandboxDepth() != 2 {
		t.Fatalf("sandbox depths after the fork entered one: maker %d, fork %d", r.SandboxDepth(), nested.SandboxDepth())
	}
	// A second fork made now starts from where the maker stands now.
	if got, want := r.ForkNested().ImportsInProgress(), []string{"main/a.boru"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a later fork's imports in progress = %v, want %v", got, want)
	}

	// A maker that has not counted yet has nothing in progress: its fork is
	// counted from nothing, and forking made the maker no count.
	unrun := nestReg(t)
	young := unrun.ForkNested()
	if unrun.evalStack != nil {
		t.Fatal("ForkNested made its maker's count")
	}
	if _, runs := young.EvalNesting(); runs != 0 || young.ImportsInProgress() != nil || young.SandboxDepth() != 0 {
		t.Fatalf("the nested fork of an unrun registry starts with something in progress: %d runs, %v, depth %d",
			runs, young.ImportsInProgress(), young.SandboxDepth())
	}
}

// branchReg is nestReg plus two words that run their body as `await` runs a
// branch: on a fork of the registry, on a goroutine of its own, waited for.
//
//	bdive   runs itself in a branch, for ever
//	bdiven  n bdiven — n branches one inside another, then 0
func branchReg(t *testing.T) *Registry {
	t.Helper()
	r := nestReg(t)
	branch := func(reg *Registry, toks ...Value) ([]Value, error) {
		fork := reg.ForkNested()
		type result struct {
			out []Value
			err error
		}
		done := make(chan result, 1)
		go func() {
			out, err := New(fork).Run(toks)
			done <- result{out, err}
		}()
		res := <-done
		return res.out, res.err
	}
	word := func(name string, impl func(args []Value, reg *Registry) ([]Value, error), args ...*Type) {
		r.RegisterNativeFunc(NativeFunc{Name: name, Signatures: []Signature{{
			Args: args,
			Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
				return impl(a, reg)
			}),
			Returns: []*Type{TAny}, BarrierPos: 0,
		}}})
	}
	word("bdive", func(_ []Value, reg *Registry) ([]Value, error) { return branch(reg, NewWord("bdive")) })
	word("bdiven", func(a []Value, reg *Registry) ([]Value, error) {
		n, _ := AsInteger(a[0])
		if n == 0 {
			return []Value{NewInteger(0)}, nil
		}
		return branch(reg, NewInteger(n-1), NewWord("bdiven"))
	}, TInteger)
	if err := r.Err(); err != nil {
		t.Fatalf("registration: %v", err)
	}
	return r
}

func TestRecursionThroughWaitedBranchesIsRefused(t *testing.T) {
	r := branchReg(t)
	r.SetRunDepthLimit(8)

	// A word that runs itself in a branch, for ever. Each branch counted
	// from nothing, this went down until the host ended the process; each
	// counts on from its maker, and the one with no room is refused.
	_, err := NewTop(r).Run([]Value{placed("bdive")})
	be, ok := err.(*BoruError)
	if !ok || be.Code != "evaluation_limit" {
		t.Fatalf("a word that runs itself in a branch for ever: err = %T %v, want evaluation_limit", err, err)
	}
	wantIdle(t, r)

	// A branch is two runs — its registry, counted as one, and the run of
	// its body — so under a limit of eight the top run and three branches
	// fit, and four do not.
	out, err := NewTop(r).Run([]Value{NewInteger(3), NewWord("bdiven")})
	if err != nil || renderAll(out) != "0" {
		t.Fatalf("three branches one inside another under a limit of eight: %v / %v", renderAll(out), err)
	}
	wantIdle(t, r)
	_, err = NewTop(r).Run([]Value{NewInteger(4), NewWord("bdiven")})
	if be, ok = err.(*BoruError); !ok || be.Code != "evaluation_limit" {
		t.Fatalf("four branches one inside another under a limit of eight: err = %T %v, want evaluation_limit", err, err)
	}
	wantIdle(t, r)

	// The limit is the host's to move, and a branch's is its maker's.
	r.SetRunDepthLimit(10)
	if out, err = NewTop(r).Run([]Value{NewInteger(4), NewWord("bdiven")}); err != nil || renderAll(out) != "0" {
		t.Fatalf("four branches one inside another under a limit of ten: %v / %v", renderAll(out), err)
	}
	wantIdle(t, r)
}

// levelReg is nestReg plus words that nest as an import does — each level
// puts its own name before what its body raises — over a level of the
// language layer's that has no room at the bottom:
//
//	leveln   n leveln — n levels, then the layer's refusal, made the count's
//	plainn   the same, and the refusal is left the ordinary error it is
//	trapn    n trapn — leveln n in a body, and its error answered as "trapped"
//
// *raised is the refusal the bottom level last built.
func levelReg(t *testing.T) (*Registry, **BoruError) {
	t.Helper()
	r := nestReg(t)
	raised := new(*BoruError)
	dive := func(name string, own bool) {
		r.RegisterNativeFunc(NativeFunc{Name: name, Signatures: []Signature{{
			Args: []*Type{TInteger},
			Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
				n, _ := AsInteger(a[0])
				if n == 0 {
					var err error
					if own {
						err = reg.RefuseLevel("a level with no room", name, "nest less")
					} else {
						err = reg.BoruErrorHint("evaluation_limit", "a level with no room", name, "nest less")
					}
					*raised, _ = err.(*BoruError)
					return nil, err
				}
				out, err := RunPooledSub(reg, []Value{NewInteger(n - 1), NewWord(name)}, false)
				if err != nil {
					return nil, fmt.Errorf("%s: level %d: %w", name, n, err)
				}
				return out, nil
			}),
			Returns: []*Type{TAny}, BarrierPos: 0,
		}}})
	}
	dive("leveln", true)
	dive("plainn", false)
	r.RegisterNativeFunc(NativeFunc{Name: "trapn", Signatures: []Signature{{
		Args: []*Type{TInteger},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			if _, err := RunPooledSub(reg, []Value{a[0], NewWord("leveln")}, false); err == nil {
				return nil, reg.BoruError("tl_error", "leveln came back", "trapn")
			}
			return []Value{NewString("trapped")}, nil
		}),
		Returns: []*Type{TAny}, BarrierPos: 0,
	}}})
	if err := r.Err(); err != nil {
		t.Fatalf("registration: %v", err)
	}
	return r, raised
}

func TestALayersRefusalTravelsOutAsTheCountsDoes(t *testing.T) {
	r, raised := levelReg(t)

	// Five levels down, the layer refuses a level of its own and makes the
	// refusal the count's: it leaves the run as the one error it was raised
	// as, with the position of the word that asked.
	_, err := NewTop(r).Run([]Value{NewInteger(5), placed("leveln")})
	be, ok := err.(*BoruError)
	if !ok || be != *raised {
		t.Fatalf("the layer's refusal, made the count's: err = %T %v, want the error the bottom level raised, unwrapped", err, err)
	}
	if strings.Contains(err.Error(), "level 1:") {
		t.Fatalf("a level's name went before the refusal: %v", err)
	}
	if be.Code != "evaluation_limit" || be.Detail != "a level with no room" || be.Hint != "nest less" {
		t.Fatalf("the refusal is not what the layer said: [%s] %s (%s)", be.Code, be.Detail, be.Hint)
	}
	if be.Row != 3 || be.Col != 5 {
		t.Fatalf("the refusal is placed at %d:%d, want the word that asked for the level, 3:5", be.Row, be.Col)
	}
	wantIdle(t, r)

	// Left an ordinary error, the same refusal comes out under the name of
	// every level it passed: the count knows only the refusal it was given.
	_, err = NewTop(r).Run([]Value{NewInteger(5), placed("plainn")})
	if _, bare := err.(*BoruError); bare || err == nil {
		t.Fatalf("an ordinary error from five levels down: err = %T %v, want it wrapped by each level", err, err)
	}
	for n := 1; n <= 5; n++ {
		if want := fmt.Sprintf("plainn: level %d: ", n); !strings.Contains(err.Error(), want) {
			t.Fatalf("an ordinary error from five levels down lost %q: %v", want, err)
		}
	}
	wantIdle(t, r)

	// It is an ordinary error to a trap: the word that traps its body's
	// error traps this one, and the run goes on.
	out, err := NewTop(r).Run([]Value{NewInteger(3), NewWord("trapn"), NewInteger(1), NewWord("one")})
	if err != nil || renderAll(out) != `'trapped' | 1 | 1` {
		t.Fatalf("a trapped refusal: %v / %v, want the trap's answer and the rest of the run", renderAll(out), err)
	}
	wantIdle(t, r)

	// With no run in progress there is nothing to travel out through: the
	// refusal is the error all the same, and the count remembers none.
	idle := nestReg(t)
	got, ok := idle.RefuseLevel("refused before anything ran", "host", "").(*BoruError)
	if !ok || got.Code != "evaluation_limit" || got.Detail != "refused before anything ran" {
		t.Fatalf("RefuseLevel with no run in progress: %v, want the evaluation_limit it was asked for", got)
	}
	if idle.nesting().refused != nil {
		t.Fatal("a refusal was recorded with no run for it to travel through")
	}
}
