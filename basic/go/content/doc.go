// Package content is the boru base language's predefined content types and
// their logic: the time family (Date, DateTime and Instant under
// Scalar/Time, with the TimeOfDay, duration, Timezone and timer types that
// boru:time-util mints per import), the structured scalars (e-mail
// addresses, URLs, IP addresses, hosts, versions, colours and the rest of
// the Micron family, with the currency table), Bytes, the Patrun, Pid and
// Service handles, and Resource and Entity.
//
// The global types join the process's type table when a binary links this
// package, as the kernel's builtins do: the time family's root and its
// three leaves, Bytes, and the three handles. The Micron family's
// identities are the kernel's, and linking this package gives them their
// Behaviors (how a value prints, compares and orders) and lets the Go
// bridge (core's FromNative and ToNative) carry a []byte as Bytes. What a
// registry holds of the types, the Resource and Entity definitions and the
// Micron family's Ideal, is a set, installed by [Install] once per
// registry.
//
// The words over the types are not here. basic's words
// (github.com/boru-lang/boru/basic/go) type a function's parameters with
// them; the whole language (github.com/boru-lang/boru/lang/go) adds make,
// convert and each family's words, and installs this set among its own. A
// host word makes a value from Go with the constructors here:
// [MicronFromString], [NewDate], [NewBytes] and the rest.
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
//	if err := content.Install(r); err != nil {
//		return err
//	}
//	// …the host's own words…
//	r.InitRootContext()
//	r.MarkReady()
//
// # Dependencies
//
// The package depends on the kernel (github.com/boru-lang/boru/core/go),
// on basic, whose init-time accumulator records a type that failed to
// register, and on the tabnas parser (github.com/tabnas/parser/go) for the
// structured scalars' literal grammar. The structured scalars import net,
// net/mail and net/url to validate what they hold (they only parse:
// nothing here opens a connection), so a binary that links this package is
// dynamically linked when cgo is on; build with CGO_ENABLED=0 for a static
// one. A host that wants basic's words without these types leaves this
// package out, and links no network code.
//
// # Concurrency
//
// A registry is not safe for concurrent use: give each goroutine a
// registry of its own, as with the kernel alone. The structured scalars'
// literal grammar is one per process, and a parse takes its lock.
package content
