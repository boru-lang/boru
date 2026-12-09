package core

import "sync/atomic"

// The levels a count of runs does not bound in time.
//
// A nested run holds an engine: some tens of kilobytes, and ten thousand of
// them are a few hundred megabytes (evalstack.go). Two kinds of level hold
// a REGISTRY besides, and were out of memory long before the ten-thousandth
// run:
//
//   - a file IMPORT builds a registry for the module and runs the file's
//     body on it, about 1.1 MB. Nothing knew an import was already in
//     progress, so a file that imported itself — or two that imported each
//     other — was loaded again at every level: ten gigabytes and a minute
//     before the run count refused it (NUR537);
//   - a SANDBOX builds a registry for the program it is given, about
//     1.6 MB. A policy declares how deep sandboxes may nest and nothing
//     read it: a program that ran itself in a sandbox was 2,366 deep and
//     held 5.9 GB when it was stopped by hand (NUR536).
//
// Each needs a bound of its own, and neither bound is the kernel's to
// state: what makes two imports the same file, how long a chain of them is
// too long, how deep a policy lets sandboxes go. What the kernel has is the
// thing both are measured on — the stack. An import is "in progress" on the
// stack that is running the file's body, and that is the count: every
// registry that runs nested in another shares it (NestUnder), a call into a
// module takes it along, and a goroutine of its own has its own. So the
// count carries the two for the language layer, which enters and leaves
// them around the level and decides what to refuse:
//
//	chain := r.ImportsInProgress()      // is file among them? how many?
//	r.EnterImport(file)
//	defer r.LeaveImport()
//
//	if r.SandboxDepth() >= limit { … }
//	r.EnterSandbox()
//	defer r.LeaveSandbox()
//
// Both are per stack, like the runs: a concurrent fork that outlives the
// call that made it starts with neither (a timer's body runs after the
// import that set the timer is done), and one its maker waits for is nested
// in its maker's for as long as the maker waits (ForkNested, nestedUnder).

// nestedUnder is what a fork is nested in while its maker waits for it: the
// runs, the imports and the sandboxes that were in progress on the maker's
// stack when the fork was made. They are in progress for the fork exactly
// as long as the maker is held where it made it, and that is not always
// until the fork is done: `await` in mode 'first has its answer when one
// branch has finished, and goes on. The import it stood in completes, the
// sandbox ends — and a branch it left running would go on counting them: a
// file it then imported, sound and long since loaded, was refused as a
// cycle. So a maker that stops waiting RELEASES the forks it leaves
// (ReleaseNested), and each counts from nothing from then on, as a fork
// that was never waited for does.
//
// What is kept is the maker's OWN count as the fork was made — exact for as
// long as the maker waits, since a maker that waits enters and leaves
// nothing — and a link to what the maker is itself nested in, which has a
// release of its own: a fork's fork goes on counting its maker when the
// maker is let go of, and stops counting what the maker was nested in.
//
// The maker and the fork are two goroutines. What is here is written once,
// before the fork runs, and only read after — but for the release, the one
// word the two share, which is atomic.
type nestedUnder struct {
	runs      int
	imports   []string
	sandboxes int
	outer     *nestedUnder
	released  atomic.Bool
}

// nestedIn is the innermost of what s is nested in now: nil for a count no
// maker waits for, and for one its maker has released. Its outer links are
// read the same way, each through its own release.
func (s *evalStack) nestedIn() *nestedUnder { return s.under.held() }

// held is u while its maker still waits, and nil once it has let go.
func (u *nestedUnder) held() *nestedUnder {
	if u == nil || u.released.Load() {
		return nil
	}
	return u
}

// runsUnder is the number of runs s is nested in.
func (s *evalStack) runsUnder() int {
	runs := 0
	for u := s.nestedIn(); u != nil; u = u.outer.held() {
		runs += u.runs
	}
	return runs
}

// sandboxesUnder is the number of sandboxes s is nested in.
func (s *evalStack) sandboxesUnder() int {
	depth := 0
	for u := s.nestedIn(); u != nil; u = u.outer.held() {
		depth += u.sandboxes
	}
	return depth
}

// importsUnder appends the imports s is nested in to chain, outermost
// first.
func (s *evalStack) importsUnder(chain []string) []string {
	var links []*nestedUnder
	for u := s.nestedIn(); u != nil; u = u.outer.held() {
		links = append(links, u)
	}
	for i := len(links) - 1; i >= 0; i-- {
		chain = append(chain, links[i].imports...)
	}
	return chain
}

// ImportsInProgress returns the files whose import is in progress on r's
// stack, outermost first, in a slice of the caller's own. It reads r and
// makes no count: a registry that has not counted yet has none in progress.
func (r *Registry) ImportsInProgress() []string {
	s := r.evalStack
	if s == nil {
		return nil
	}
	chain := append(s.importsUnder(nil), s.imports...)
	if len(chain) == 0 {
		return nil
	}
	return chain
}

// EnterImport records that file's import is in progress on r's stack, from
// now until the matching LeaveImport. The name is the caller's: the count
// compares nothing, so two spellings of one file are two names, and the
// caller hands in the one it resolved the import to.
func (r *Registry) EnterImport(file string) {
	s := r.nesting()
	s.imports = append(s.imports, file)
}

// LeaveImport ends the innermost import in progress on r's stack. With none
// in progress it does nothing.
func (r *Registry) LeaveImport() {
	s := r.nesting()
	if n := len(s.imports); n > 0 {
		s.imports = s.imports[:n-1]
	}
}

// SandboxDepth is the number of sandboxes in progress on r's stack, one
// inside another: 0 outside any, 1 for a program a sandbox is running. Like
// ImportsInProgress it reads r and makes no count.
func (r *Registry) SandboxDepth() int {
	s := r.evalStack
	if s == nil {
		return 0
	}
	return s.sandboxesUnder() + s.sandboxes
}

// EnterSandbox counts one more sandbox in progress on r's stack, until the
// matching LeaveSandbox.
func (r *Registry) EnterSandbox() { r.nesting().sandboxes++ }

// LeaveSandbox ends the innermost sandbox in progress on r's stack. With
// none in progress it does nothing.
func (r *Registry) LeaveSandbox() {
	if s := r.nesting(); s.sandboxes > 0 {
		s.sandboxes--
	}
}

// RefuseLevel is the error for a level of the language layer's own that
// has no room — an import past the longest chain the layer allows, a sandbox
// past the depth a policy does — made the count's refusal: an
// evaluation_limit, as the count's own is, with the layer's words for what
// was refused.
//
// Such a refusal is met where the count's own is, at the bottom of
// everything that nested, and travels out the same way: a hundred imports
// deep, each import on the way would put its file's name before it. The
// count's refusal is handed on as it was raised (refusalIn), and this one is
// the count's — until the count's next outermost run begins, or the count
// gives another. It is still an ordinary error: a `do` on the way traps it.
//
// With no run in progress there is nothing for a refusal to travel out
// through, and none is recorded.
func (r *Registry) RefuseLevel(detail, word, hint string) error {
	refusal := makeBoruError("evaluation_limit", detail, word, r.Source, hint)
	if s := r.nesting(); s.runs > 0 {
		s.refused = refusal
	}
	return refusal
}

// continueFrom nests s in what is in progress on maker's stack — the stack
// of the goroutine that made s's fork and waits for it: the runs, the
// imports and the sandboxes maker counts, and through maker what it is
// nested in itself. They are kept apart from what s counts for itself, so
// that they can be let go of when maker stops waiting (nestedUnder).
//
// The fork itself is counted as one run more: it holds a registry of its
// own, measured at 42 KB for the language layer's, about what a nested
// run's engine holds. A level of recursion through a fork holds more than a
// level through a body all the same — a goroutine and its stack besides —
// and the count is of levels, not of bytes. Measured through the language
// layer's `await` under the default limit: a function that calls itself
// from inside a branch is three runs a level and is refused 3,333 levels
// down, holding 640 MB, where one that calls itself inside `do` is one run
// a level and is refused 9,999 down, holding 335 MB. The stack estimate is
// not carried: s is the count of a goroutine with a stack of its own. A
// maker that has not counted yet has nothing in progress, and its fork is
// counted from nothing.
func (s *evalStack) continueFrom(maker *evalStack) {
	if maker == nil {
		return
	}
	s.under = &nestedUnder{
		runs:      maker.runs + 1,
		imports:   append([]string(nil), maker.imports...),
		sandboxes: maker.sandboxes,
		outer:     maker.nestedIn(),
	}
}

// ReleaseNested ends what r, a fork made by ForkNested, is nested in: the
// maker has stopped waiting for it. What r's own evaluations have in
// progress stays counted; the runs, imports and sandboxes of the maker's
// stack do not, from now on. It is the maker's to call, from its own
// goroutine, for every fork it leaves running when it goes on — and
// harmless for one that has finished, for one already released, and for a
// registry that is no such fork.
func (r *Registry) ReleaseNested() {
	if s := r.evalStack; s != nil && s.under != nil {
		s.under.released.Store(true)
	}
}
