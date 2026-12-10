// Package pure holds boru's pure words: the words that compute an answer
// from their arguments and change nothing outside the run.
//
// That is the package's rule, and it holds for every word it will ever
// have. A word here computes from its arguments and the engine's state
// only. It touches no file, environment variable, clock, source of
// randomness, socket, process, terminal or stream, and no state shared
// across the Go process. A word that has to act on the world — print,
// read a file, ask the time — belongs to the language's effectful words,
// not here. `make purity-gate` holds the module to the rule: what it
// requires, what its packages import and link, and what they call.
//
// The words come in sets, which a host may install alone, together or in
// any order; [Register] installs them all, and each is installed once per
// registry:
//
//   - [InstallBoolean]: not, and, or, otherwise, xor, any and all;
//   - [InstallComparison]: lt, gt, lte, gte, cmp, tcmp, eq, neq, deq and
//     between.
//
// The package is filled by slices, and these are the first two. The other
// words that compute — arithmetic, strings, lists, maps, access, types
// and conversion, sorting — are in the whole language,
// github.com/boru-lang/boru/lang/go, until their slices move them here.
// The whole language installs these sets among its own.
//
// # Use
//
//	r, err := core.NewRegistry()
//	if err != nil {
//		return err
//	}
//	if err := pure.Register(r); err != nil {
//		return err
//	}
//	// …the host's own words…
//	r.InitRootContext()
//	r.MarkReady()
//	program, err := parser.Parse(`(3 lt 5) and ("b" gt "a")`)
//	if err != nil {
//		return err
//	}
//	out, err := core.NewTop(r).Run(program)
//
// # Dependencies
//
// The package depends on the kernel (github.com/boru-lang/boru/core/go)
// and on the static checker (github.com/boru-lang/boru/check/go), which
// gives the ordering words their checked result types, and its tests on
// the parser. It requires no third-party module the kernel does not, and
// links no network code: a binary built on the kernel, the parser and
// these words is statically linked even when cgo is on.
//
// # Concurrency
//
// A registry is not safe for concurrent use. Give each goroutine a
// registry of its own, as with the kernel alone: two registries share
// nothing a run writes.
package pure
