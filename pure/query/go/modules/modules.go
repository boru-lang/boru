// Package modules holds the native modules of the query family: the
// modules a program imports by name, written in Go, that query a value or
// compute from a source text with the query languages and the
// mini-languages. It holds `boru:minilang`, the namespace of
// mini-languages behind the `mini` word: regular expressions (re), globs
// (gex), brainfuck (bf), maths formulas (math), hex and binary Bytes
// literals (hb, bb), Micron literals (micron, m), JSONPath (jp), jq (jq),
// and XPath over XML (xp) and over boru structure (sp).
//
// Each is a [pure.NativeModule], which the function of its namespace's
// name makes. A host offers them, with pure's or on their own, by
// installing a resolver over the ones it wants:
//
//	r.Modules.Resolver = pure.NativeResolver(modules.MiniLang())
//
// after which `import "boru:minilang"` binds the MiniLang namespace, and
// `"a1b2" mini re '\d'` matches. The `mini` word is pure's, in the macro
// set a host opts in to; it reaches the kinds through the namespace the
// import binds. The literal form `+re/\d/` is a sugar the host binds to
// that word, as it binds each sugar role:
//
//	r.BindSugarWord(core.SugarMini, "mini")
//
// What a pure module cannot know it asks its host for ([MiniLangWith],
// [MiniLangHost]): the grammar of the Micron literals, which links
// net/mail, and the machine's clock and time zone, which jq's now,
// localtime, strflocaltime and a zone-reading strptime read. A host that
// gives none of them has those refused, with capability_not_installed.
//
// A host links the modules it names and no others: a module's tables are
// built by the functions that make it, never at package initialisation.
// The modules hold no state between imports: every import builds the
// module afresh over its own home registry (see [pure.ModuleHome]), with
// caches of the patterns it compiles of its own.
package modules

import (
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// MiniLangHost is what a host gives boru:minilang: what a pure module
// cannot know. A field the host leaves nil withholds what it answers — the
// kind or the jq function that needs it is refused, with
// capability_not_installed — so a host gives one only when it means its
// programs to reach it.
type MiniLangHost struct {
	// Micron reads the source of a Micron literal — the micron and m
	// kinds, `+m:alice@example.com` — as a Micron value: an Emailon, an
	// Urlon or a Pathon. An error it answers is the kind's
	// mini_parse_error. lang gives the merged grammar of the builtin
	// Micron leaves (basic/go/content.MicronFromString), which links
	// net/mail, as no pure module may.
	Micron func(src string) (core.Value, error)

	// Jq answers the jq functions that read the machine.
	Jq JqHost
}

// JqHost answers the jq functions that read the machine: its clock and its
// time zone. Each takes its input and its argument as gojq
// (github.com/itchyny/gojq) gives a function them, and answers as gojq's
// own function of that name does: a value of gojq's (a number as an int
// or a float64, an array as an []any), or an error, which the filter
// raises. A nil one is refused: the filter raises an error that, unless
// the filter catches it with `try`, the kind answers as
// capability_not_installed.
//
// Every other jq function is pure, and gojq answers it as it always has:
// gmtime, mktime, strftime, todate, fromdate, and strptime with a format
// that names no time zone. A jq filter's env and $ENV are empty, and its
// input, inputs, import and include are refused, whatever its host gives.
type JqHost struct {
	// Now is `now`: the clock's time, in seconds since the Unix epoch.
	Now func() any
	// Localtime is `localtime`: its input, a time in seconds since the
	// epoch, broken down in the machine's time zone.
	Localtime func(input any) any
	// Strflocaltime is `strflocaltime(format)`: its input, a time in
	// seconds or broken down, formatted in the machine's time zone.
	Strflocaltime func(input, format any) any
	// Strptime is `strptime(format)` for a format that names a time zone
	// (%Z, or %+, which holds it), whose name gojq reads against the
	// machine's zone. A format that names none gojq answers itself.
	Strptime func(input, format any) any
}

// MiniLang returns boru:minilang with nothing from its host: the micron
// and m kinds, and jq's now, localtime, strflocaltime and a strptime that
// reads a time zone, are refused. MiniLangWith gives it what they read.
func MiniLang() pure.NativeModule { return MiniLangWith(MiniLangHost{}) }

// MiniLangWith returns boru:minilang, the MiniLang namespace, with what
// host gives it: one export per built-in kind (lang_re, lang_bf, lang_gex,
// lang_math, lang_hb, lang_bb, lang_micron, lang_m, lang_jp, lang_jq,
// lang_xp, lang_sp), the named types of the filter kinds' partials (Re,
// Gex, Jp, Jq, Xp, Sp), run-re, kinds, and the register,
// register-compiled and micron tombstones. Its docs say what a host that
// gives less refuses.
//
// A named type is what a parked filter — `+re/[a-z]+/`, or a name bound to
// one — is a member of, one per filter kind: Re a regexp matcher, Gex a
// glob-expression matcher, Jp a JSONPath query, Jq a jq filter, Xp an
// XPath query and Sp a structure-path query. typeof still reports
// Function, as a member type is a constraint, like a DepScalar's; `f/v is
// (MiniLang.Re)`, or a parameter typed `m:(MiniLang.Re)`, asks for a
// regexp matcher specifically.
func MiniLangWith(host MiniLangHost) pure.NativeModule {
	return pure.NativeModule{Name: "minilang", Build: miniBuild(host), Docs: miniDocs(host), Examples: miniExamples()}
}

// All returns the query family's native modules, in name order. Its
// boru:minilang is MiniLang(), which its host gives nothing; a host that
// has a Micron reader or a clock offers MiniLangWith's in its place.
func All() []pure.NativeModule {
	return []pure.NativeModule{MiniLang()}
}
