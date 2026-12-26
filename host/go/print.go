package host

import (
	"io"
	"strings"

	core "github.com/boru-lang/boru/core/go"
)

// Print writes each of values to w on a line of its own, as a result is
// shown: a string in quotes, a list and a map as they are written, and
// every character a terminal would act on escaped, so that no value a
// program made — from text it was given, say — can drive the terminal it
// is shown on. It is how a command prints what its program gave:
//
//	out, err := eng.Eval(ctx, src)
//	host.Print(os.Stdout, out...)
//	os.Exit(host.Report(os.Stderr, err))
//
// The text of a value is the kernel's own (core.Value.String), which
// reads back as the value where the value has a spelling. A value nested
// deeper than core.MaxValueDepth has none, and is shown as the kernel's
// marker for one. For values as data another program reads, there is
// ToJSON.
//
// The lines are written in one piece, and nothing is written when there
// is no value. The error is a `host_error` that wraps w's own.
func Print(w io.Writer, values ...core.Value) error {
	if len(values) == 0 {
		return nil
	}
	var b strings.Builder
	for i := range values {
		b.WriteString(values[i].String())
		b.WriteByte('\n')
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return hostError("writing the values: "+err.Error(), err)
	}
	return nil
}
