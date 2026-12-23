package core

import (
	"io"
	"maps"
	"sync"
)

// Concurrency model for forked registries.
//
// The interpreter's Registry is single-threaded shared state: the step
// loop constantly pushes and pops the def table, the context stack, and
// the args stack. Running two engines that share one Registry on
// separate goroutines is therefore a data race (concurrent map / slice
// mutation = undefined behaviour in Go).
//
// The concurrent words (`await`, `timeout`, `interval`) need real
// parallelism, so each concurrent execution gets its OWN registry via
// ForkConcurrent: an isolated copy that shares the read-mostly
// infrastructure (the builtin lattice, ideals, capabilities, modules,
// native registrations, parser, host hooks) but gives the goroutine its
// own value-binding, context, args, and flow-control scopes. Concurrent
// branches then never touch each other's mutable stacks.
//
// Of the shared pieces, the capability store is the one a word writes
// while its forks run — IO.mount replaces the file access, a first fetch
// caches its transport — and the engine reads it at every step, so the
// store is safe for concurrent use (CapabilityRegistry). A slot's value
// that a word changes in place is its owner's to guard with a lock.
//
// Caller contract: ForkConcurrent reads the parent's def table, context
// stack, and dynamic type table to seed the clone, so it must be called
// while the parent is NOT concurrently mutating those — i.e. on the
// goroutine that owns the parent registry. `await` forks up-front on the
// dispatching goroutine before spawning branches; the timer words fork
// at schedule time (also on the owning goroutine), not when the timer
// fires. Output/ErrOutput remain shared, so callers running several
// forks at once should wrap the writer in a SyncWriter first.

// ForkConcurrent returns an isolated registry safe to run on its own
// goroutine concurrently with the parent and with sibling forks. It
// shares the parent's read-only infrastructure but isolates every
// mutable execution scope. The fork observes the parent's bindings and
// context as of the fork call; its later writes stay private.
func (r *Registry) ForkConcurrent() *Registry {
	fork := *r // shallow copy inherits the shared read-only pointers
	fork.Defs = r.Defs.Clone()
	fork.Types = r.Types.CloneDynamic()
	// builtinWords is read-MOSTLY, not read-only: a host Register call
	// on the parent ((*Boru).Register) writes it while a fork's failure
	// path may be ITERATING it for did-you-mean candidates
	// (RegisteredWordNames via SuggestionCandidates) — a fatal
	// concurrent map fault. Snapshot it here (on the parent-owning
	// goroutine, like the Defs clone) so the fork's view is immutable;
	// words the host registers after the fork simply don't appear in
	// the fork's suggestions.
	bw := make(map[string]bool, len(r.builtinWords))
	for name := range r.builtinWords {
		bw[name] = true
	}
	fork.builtinWords = bw
	// sugarWords is read-only after registration, but snapshot it like
	// builtinWords so a parent Register call can never race a fork read.
	sw := make(map[SugarKind]string, len(r.sugarWords))
	for k, v := range r.sugarWords {
		sw[k] = v
	}
	fork.sugarWords = sw
	// The sets installed and the finishing steps are setup state, read when
	// a set is installed. The fork takes a copy of the record of sets, and
	// of each step with its record (cloneFinishers): an Install on either
	// side never writes what the other reads, and a step run on one side
	// does not count as done on the other.
	inst := make(map[string]bool, len(r.installed))
	for name := range r.installed {
		inst[name] = true
	}
	fork.installed = inst
	fork.finishers = cloneFinishers(r.finishers)
	fork.Contexts = NewContextStack()
	// A private child layer over the inherited context chain: reads walk
	// down into the (parked) parent's stores, writes land in the child.
	fork.Contexts.Push(r.Contexts.Top())
	fork.Args = NewArgsStack()
	fork.FnBaselines = nil
	// debugEngines is the live-engine stack for on-demand Debug.stack
	// introspection (registry.go). It is mutable per-Run state, so the fork
	// must start with an empty stack of its own. Without this reset the shallow
	// copy inherits the parent's slice header — and because the parent is
	// mid-Run at fork time (its backing array has live entries and spare
	// capacity), sibling forks would each append into the SHARED backing array,
	// a data race. Reset alongside Args/FnBaselines for the same reason.
	fork.debugEngines = nil
	// The fork runs on a goroutine of its own, so its nested evaluations
	// hold a stack of its own: a fresh count, under the limits the parent
	// was given (evalstack.go). Inheriting the pointer would charge two
	// stacks to one count, from two goroutines. The limits are READ: a
	// parent that has not counted yet must not be made a count here, where
	// a sibling fork may be reading it. A fork its maker waits for is
	// nested in the maker's besides (ForkNested).
	fork.evalStack = newEvalStack(r.nestingLimits())
	// Its steps are its maker's run's, if one is in progress: the fork
	// charges that run's meter however long it outlives the call that made
	// it, so a run cannot pass its limit by forking (run_meter.go).
	fork.evalStack.inheritMeter(r.evalStack)
	// enginePool engines pin their creating registry (Engine.registry
	// points at the PARENT), so the fork must start with an empty pool of
	// its own — inheriting the slice would run fork work against the
	// parent's registry and race with it.
	fork.enginePool = nil
	fork.callLoops = nil
	// dispatchCache is keyed by name against the PARENT DefTable's
	// generation; the fork clones Defs (fresh generations), so sharing
	// the parent's holder would serve parent aggregates at mismatched
	// generations (and contend on its mutex). Give the fork a fresh,
	// empty holder of its own; the reassignment happens here, on the
	// parent-owning goroutine, before the fork is published.
	fork.dispatchCache = newDispatchCache()
	fork.TakeFlow()
	fork.pendingGen = nil
	fork.macroCache = nil
	// The help notes, and the example results computed for them, are the
	// registering registry's (EnableHelpNotes): the fork takes a copy, so a
	// word it defines is noted in its own, never in its parent's from the
	// fork's goroutine. A word's results are replaced whole, never written
	// in place, so the copy may share them.
	fork.helpWords = maps.Clone(r.helpWords)
	fork.helpExamples = maps.Clone(r.helpExamples)
	fork.errs = nil
	fork.SDKCache = make(map[string]any)
	// Check is a POINTER the shallow copy would alias, and a fork is a
	// RUNTIME instance — a timer or interval body, a connection handler, a
	// model watcher's action, an await branch. It must neither count
	// against, race, nor inherit the ACTIVITY of the parent's check pass:
	// with the alias, a timer body firing while the parent's next
	// CompileCheck was mid-pass read and wrote the parent's step meter from
	// the timer goroutine (the data race lang/go's
	// TestTimeoutBodyAppliesParentFnOnItsFork pins under -race) and ran
	// under the parent's analysis mode. The fork starts with the fresh,
	// inactive state a new registry gets, keeping only the configured step
	// budget; a compile that runs ON a fork arms the fork's own state
	// (compiler's StampDetachedSig).
	fork.Check = NewCheckState()
	fork.Check.StepBudget = r.Check.StepBudget
	// The pass's table of computed-fn binds is the parent's pass's, so the
	// fork starts without one too (check_fncarrier.go).
	fork.checkFnCarriers = nil
	// The fork is an instance of the parent's module, never a module of its
	// own: a fn the parent minted runs on the fork when invoked there (FnHome).
	fork.home = r.Home()
	return &fork
}

// ForkNested is ForkConcurrent for a branch its maker WAITS for. `await`
// runs its branches on forks and takes no step of its own while it waits,
// so everything in progress on the maker's stack is still in progress while
// a branch runs: the branch is one more level of the same nesting, on a
// goroutine of its own. Its count is therefore its own — two goroutines
// never write one — and is nested in what the maker's holds
// (evalStack.continueFrom): the runs in progress, the imports in progress,
// the sandboxes. Its stack estimate starts empty, as its stack does.
//
// With a fresh count a function that called itself inside a branch was
// counted from nothing at every level and bounded by nothing: 5,000 levels
// held 725 MB, and it went on down until the host ended the process. The
// same held for an import cycle or a chain of sandboxes that went through
// a branch.
//
// The nesting lasts as long as the waiting does. A maker that goes on while
// a fork is still running — `await` in mode 'first or 'any, once it has its
// answer — calls ReleaseNested on each fork it leaves: what was in progress
// around the maker is ending, and the fork counts from nothing from then
// on.
//
// A fork that outlives the call that made it from the start — a timer's
// body, a process, a watcher, a connection handler — is nested in nothing
// by the time it runs, and takes ForkConcurrent's fresh count: a timer
// whose body sets the next timer is a loop, however long it goes on.
//
// The caller contract is ForkConcurrent's: call it on the goroutine that
// owns r.
func (r *Registry) ForkNested() *Registry {
	fork := r.ForkConcurrent()
	fork.evalStack.continueFrom(r.evalStack)
	return fork
}

// Home returns the canonical registry of the module r is an instance of —
// r itself unless r is a concurrent fork, in which case the registry it was
// forked from (transitively). Two registries with the same Home are the same
// module: a fn minted in one is at home in the other.
func (r *Registry) Home() *Registry {
	if r != nil && r.home != nil { //sentinel:home the one reading of a nil home: r is its own canonical registry
		return r.home
	}
	return r
}

// SameHome reports whether r and other are instances of the same module.
func (r *Registry) SameHome(other *Registry) bool {
	return r.Home() == other.Home()
}

// IsModule reports whether r is an instance of a MODULE — a registry a
// resolved import gave a stable, policy-addressable id (ModuleRef:
// "boru:time-util", "./lib.boru"), or a concurrent fork of one (the fork
// copies the id, and the per-export policy that keys on it applies on the
// fork exactly as on the module). The main program's registry, a fork of it,
// an inline `module […]` body (no stable id) and a sandbox all answer false.
// Nil-safe, because the VM reads it through a compiled unit's OWNING
// registry, which is nil for a unit that runs on the program's own.
func (r *Registry) IsModule() bool {
	return r != nil && r.ModuleRef != "" //sentinel:home the one reading of an empty ModuleRef: not a module
}

// SyncWriter serializes concurrent Write calls so that several forked
// registries sharing one underlying writer (e.g. os.Stdout, or a test
// buffer) do not race or interleave a single write. Wrap the parent's
// Output once and assign the wrapper to each fork before spawning.
type SyncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

// NewSyncWriter wraps w so concurrent writes are mutually excluded.
func NewSyncWriter(w io.Writer) *SyncWriter {
	return &SyncWriter{w: w}
}

// Write satisfies io.Writer under a mutex.
func (s *SyncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

// Unwrap returns the writer this SyncWriter serializes. A caller that must
// ASK something about the destination rather than write to it — is it a
// terminal? — needs the thing underneath, because the wrapper is an
// engine-side concurrency detail the program never chose. Without this a
// terminal probe answers "not a terminal" for a real terminal as soon as the
// program runs inside a fork, silently.
func (s *SyncWriter) Unwrap() io.Writer { return s.w }
