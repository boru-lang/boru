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
//   - [InstallArithmetic]: add, sub, mul, div, mod, pow and with-decimal
//     over the numeric tower (Integer, BigInteger, BigDecimal, Float), and
//     add's String concatenation. Its finishing step, run when the
//     registry is marked ready, gives the six words their arithmetic
//     within a type: String and Atom, Bytes, two Microns of one kind
//     field by field, and Boolean's, which is a defined error;
//   - [InstallBoolean]: not, and, or, otherwise, xor, any and all;
//   - [InstallBytes]: convert between Bytes and a String (its UTF-8) or a
//     List of byte values, slice and add over Bytes, and the binary
//     frames — the types Binary and BinarySpec, convert Bytes over a
//     frame, unpack and unpack-prefix. A program defines a frame type with
//     the language's refine (`def Header (refine BinarySpec [layout])`)
//     and makes a frame with its make, which are not in this package yet;
//   - [InstallComparison]: lt, gt, lte, gte, cmp, tcmp, eq, neq, deq and
//     between.
//
// The package holds the Bytes type too ([TBytes], [NewBytes], [AsBytes]),
// which the bytes words make, slice and join, and on which the arithmetic
// words' finishing step computes within the type. Importing the package
// teaches the kernel's Go bridge the type: core.FromNative makes a []byte
// a Bytes value, and core.ToNative a Bytes value a []byte, each a copy.
//
// The package is filled by slices: so far the Boolean, comparison,
// arithmetic and bytes words. The other words that compute — strings,
// lists, maps, access, types and conversion, sorting — are in the whole
// language, github.com/boru-lang/boru/lang/go, until their slices move
// them here. The whole language installs these sets among its own, and
// its boru:time-util module adds calendar arithmetic to add, sub, div and
// mod.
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
// The package depends on the kernel (github.com/boru-lang/boru/core/go),
// on the static checker (github.com/boru-lang/boru/check/go), which gives
// the words their checked result types, and on the kernel's decimal
// library (github.com/cockroachdb/apd/v3), which BigDecimal arithmetic
// computes with; its tests use the parser. It requires no third-party
// module the kernel does not, and links no network code: a binary built
// on the kernel, the parser and these words is statically linked even
// when cgo is on.
//
// # Concurrency
//
// A registry is not safe for concurrent use. Give each goroutine a
// registry of its own, as with the kernel alone: two registries share
// nothing a run writes.
package pure
