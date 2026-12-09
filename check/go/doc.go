// Package check is boru's static check: a pass that runs a program over
// the types of its values instead of the values, and reports as
// diagnostics what would fail — a word no signature of which takes its
// arguments, a word nothing defines, a body that cannot return what its
// function declares — without running the words.
//
// Importing the package arms the pass: at init it fills the kernel's
// analysis slots (github.com/boru-lang/boru/core/go). A host checks a
// program by putting its registry in check mode around an ordinary run and
// reading the diagnostics:
//
//	import _ "github.com/boru-lang/boru/check/go"
//
//	end := r.Check.Begin()
//	_, err := core.NewTop(r).Run(program)
//	end()
//	for _, d := range r.Check.Diagnostics { /* d.Severity, d.Code, d.Row, d.Col */ }
//
// The kernel has check mode without this package, but no pass to run in
// it: a registry checked without it reports nothing a host can use.
//
// A word is checked by its signatures: its Returns stand for its results.
// The exported functions are what a word library uses to give its words
// more than that — a ReturnsFunc that computes a word's result type from
// its arguments' ([DryPassReturns], [MirrorReturns], [ReturnsDynUnion] and
// the rest), and the carriers that stand for values in the pass.
//
// The whole language, github.com/boru-lang/boru/lang/go, runs this pass
// for (*lang.Boru).Check.
package check
