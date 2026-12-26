package host_test

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

func TestPrintShowsEachValueOnALine(t *testing.T) {
	e := engine(t, host.Options{})
	for _, tc := range []struct{ src, want string }{
		{`1`, "1\n"},
		{`1 "two" [3 "four"] {five:5} none true 2.0`, "1\n'two'\n[3 'four']\n{five:5}\nnone\ntrue\n2.0\n"},
		// What a terminal would act on is escaped, in a string and in a
		// map's key alike.
		{`"\u001b[2J\u0007" {"k\u001b[0m":"\u009b1m"}`, "'\\u001b[2J\\u0007'\n{'k\\u001b[0m':'\\u009b1m'}\n"},
		// A string's line break is escaped: a value is one line.
		{`"a\nb"`, "'a\\nb'\n"},
	} {
		out, err := e.Eval(t.Context(), tc.src)
		must(t, err)
		var w writes
		must(t, host.Print(&w, out...))
		if got := w.String(); got != tc.want || w.n != 1 {
			t.Errorf("Print of `%s` wrote %q in %d writes, want %q in one", tc.src, got, w.n, tc.want)
		}
	}
}

// Nothing is written for no values; a value with no text is shown as the
// kernel's marker for one; a writer's error is the error.
func TestPrintEdges(t *testing.T) {
	var w writes
	must(t, host.Print(&w))
	must(t, host.Print(&w, []core.Value{}...))
	if w.n != 0 {
		t.Errorf("%d writes for no values", w.n)
	}

	deep := core.NewInteger(1)
	for range core.MaxValueDepth + 1 {
		deep = core.NewList([]core.Value{deep})
	}
	must(t, host.Print(&w, core.NewInteger(1), deep, core.NewInteger(2)))
	if got, want := w.String(), "1\n<a value nested deeper than 10000 levels>\n2\n"; got != want {
		t.Errorf("wrote %q, want %q", got, want)
	}

	closed := errors.New("the pipe is closed")
	err := host.Print(&writes{fail: closed}, core.NewInteger(1))
	if be := coded(t, err); be.Code != "host_error" || be.Detail != "writing the values: the pipe is closed" || !errors.Is(err, closed) {
		t.Errorf("a writer's error: %s: %s", be.Code, be.Detail)
	}
}
