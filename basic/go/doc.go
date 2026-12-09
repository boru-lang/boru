// Package basic is the boru base language: the fundamental words and the
// predefined types, installed on a kernel registry by [Register].
//
// The words are the language's own machinery: definitions (def, undef,
// var, const), functions (fn, afn, fnsig, args), type generics (gen,
// extends, default, of), control (do, if, case, for, while, break,
// continue, error) and the stack words (dup, swap, drop, over, rot, nip,
// tuck, pick, roll, depth and the pair forms). The types are the time
// family, the structured scalars (e-mail addresses, URLs, currencies and
// the rest of the Micron family), Bytes, and Resource and Entity.
//
// The words come in five sets — [InstallStack], [InstallDefinitions],
// [InstallGenerics], [InstallTypes] and [InstallControl] — which a host may
// install alone, together or in any order; [Register] installs all five.
// Each is installed once per registry. def's keyword forms (`def f fn
// […]`) are made from the constructors installed by the time the host
// marks the registry ready (core's MarkReady), and from those of a set
// installed after.
//
// There are no arithmetic, string or collection words here. A host adds
// the words its programs need beside these, registered as with the kernel
// alone, or takes the whole language from
// github.com/boru-lang/boru/lang/go.
//
// # Use
//
//	r, err := core.NewRegistry()
//	if err != nil {
//		return err
//	}
//	if err := basic.Register(r); err != nil {
//		return err
//	}
//	// …the host's own words…
//	r.InitRootContext()
//	r.MarkReady()
//	program, err := parser.Parse(src)
//	if err != nil {
//		return err
//	}
//	out, err := core.NewTop(r).Run(program)
//
// # Dependencies
//
// The package depends on the kernel (github.com/boru-lang/boru/core/go),
// and its tests on the parser, and on no other boru module: no checker,
// and no file, network or process access of its own. The structured
// scalars import net, net/mail and net/url to validate what they hold, so
// a binary that links this package is dynamically linked when cgo is on;
// build with CGO_ENABLED=0 for a static one.
//
// # Concurrency
//
// A registry is not safe for concurrent use. Give each goroutine a
// registry of its own, as with the kernel alone: two registries share
// nothing a run writes.
package basic
