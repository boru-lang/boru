package host

import core "github.com/boru-lang/boru/core/go"

// Quote returns s as a boru string literal: source text that reads back as
// exactly s, whatever s holds — quotes of either kind, backslashes, line
// breaks, control characters, bytes that are not UTF-8.
//
// It is for the rare source a host has to assemble from text. Text from
// outside the program is better bound (Engine.Bind) than written into the
// source at all: a bound value is never read as source.
func Quote(s string) string {
	return core.CanonValue(core.NewString(s))
}
