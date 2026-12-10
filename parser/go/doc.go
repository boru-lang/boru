// Package parser turns boru source text into the values the kernel runs,
// github.com/boru-lang/boru/core/go: [Parse] returns a []core.Value for
// core.NewTop(r).Run, or a *core.BoruError with a code — syntax_error for
// text that is not boru, unfinished_input for text that ends inside a
// structure it opened ([IsUnfinished]), evaluation_limit for source nested
// past the kernel's bound on a value's depth — and, where it can tell, the
// line and column it refused at. Every error Parse returns is a
// *core.BoruError, so errors.As always finds one.
//
// The parser knows no vocabulary: what a word means — a host's word, a
// definition, a type's name — is for the registry to decide when the
// program runs. So a host's own words need nothing from this package.
//
// The grammar is built on the tabnas parser family
// (github.com/tabnas/jsonic/go). [Parse] is safe for concurrent use: each
// call takes a parser of its own from a pool, which
// TestParsePoolConcurrentParsesAgree checks under the race detector.
package parser
