package host_test

import (
	"context"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

// per divides, and fails as it runs when its second argument is 0: the
// static check does not look inside a call.
const per = `def per fn [[total:Integer n:Integer] [Integer] [total div n]]`

// drawn is the report of the error src ends with on s.
func drawn(t *testing.T, s *host.Session, src string) (*core.BoruError, string) {
	t.Helper()
	be := undone(t, s, src)
	return be, be.Error()
}

// An error in a function an earlier line defined is drawn on that line,
// where the word that failed is, and not on the line that called it.
func TestAnErrorInAnEarlierLinesFunctionIsDrawnThere(t *testing.T) {
	for _, check := range []bool{false, true} {
		s, _ := conversation(t, check, false)
		// The line defines a second function, whose text is the same
		// source: one text, found once.
		line(t, s, per+`  def same fn [[n:Integer] [Integer] [n]]`)
		// The line that fails defines a function too, in a source the
		// position is known not to be in.
		be, report := drawn(t, s, `def other fn [[n:Integer] [Integer] [n]]  per 10 0`)
		want := "[boru/arith_error]: division by zero\n" +
			"  --> 1:56\n" +
			"  1 | " + per + "  def same fn [[n:Integer] [Integer] [n]]\n" +
			"    " + strings.Repeat(" ", 57) + "^^^ division by zero"
		if report != want {
			t.Errorf("check=%v: the report is\n%s\nwant\n%s", check, report, want)
		}
		if len(be.Notes) != 0 {
			t.Errorf("check=%v: the error has the notes %q", check, be.Notes)
		}
	}
}

// Engine.Eval does the same for a function an earlier source defined.
func TestAnErrorInAnEarlierSourcesFunctionIsDrawnThere(t *testing.T) {
	e := engine(t, host.Options{})
	if _, err := e.Eval(context.Background(), per); err != nil {
		t.Fatal(err)
	}
	_, err := e.Eval(context.Background(), `per 10 0`)
	if be := coded(t, err); be.FullSource != per {
		t.Errorf("the error's text is %q, want the source that defined the function", be.FullSource)
	}
}

// A position is a row too: a function a source of several lines defined
// is drawn on the line of that source its word is on.
func TestAnErrorIsDrawnOnItsRow(t *testing.T) {
	s, _ := conversation(t, false, false)
	line(t, s, "def a 1\n\ndef per fn [[total:Integer n:Integer] [Integer] [\n  total div n\n]]")
	// A source of one line that has no row 4, and one of five lines that
	// has another word there.
	for _, src := range []string{`per 10 0`, "1\n2\n3\n   4567 drop\n per 10 0"} {
		_, report := drawn(t, s, src)
		if !strings.Contains(report, "  --> 4:9\n") || !strings.Contains(report, "  4 |   total div n\n              ^^^ division by zero") {
			t.Errorf("after %q the report is\n%s", src, report)
		}
	}
}

// Characters before the word are counted as the parser counts them: an
// error in the running source is left on it, whatever the line holds.
func TestAnErrorInTheRunningSourceStaysOnIt(t *testing.T) {
	s, _ := conversation(t, false, false)
	for _, src := range []string{
		per + `  per 10 0`,
		`'日本語 éé→' drop  ` + per + `  per 10 0`,
	} {
		be, _ := drawn(t, s, src)
		if be.FullSource != src || len(be.Notes) != 0 {
			t.Errorf("the error of %q has the text %q and the notes %q", src, be.FullSource, be.Notes)
		}
	}
}

// Where two texts have the word at the position, the report draws
// neither, and says why. The position stays.
func TestAnErrorWithTwoTextsToChooseFromDrawsNone(t *testing.T) {
	s, _ := conversation(t, false, false)
	line(t, s, `def pera fn [[total:Integer n:Integer] [Integer] [total div n]]`)
	line(t, s, `def perb fn [[total:Integer n:Integer] [Integer] [total div n]]`)
	be, report := drawn(t, s, `perb 10 0`)
	want := "[boru/arith_error]: division by zero\n" +
		"  --> 1:57\n" +
		"  = note: the word that failed is in a source evaluated before this one, which the report cannot show"
	if report != want || be.FullSource != "" {
		t.Errorf("the report is\n%s\nwant\n%s", report, want)
	}
}

// A host's word may return an error it placed itself. One whose text is
// not the running source's is the word's own to place, and is left as it
// is. One placed in the running source where its word is not, with no
// function's text to find, keeps its position and loses the text; and a
// span with no text of its own keeps the running source when it stands
// in it.
func TestAnErrorAHostsWordPlaced(t *testing.T) {
	const src = `1 2 placed`
	for _, tc := range []struct {
		name string
		made core.BoruError
		text string
		note bool
	}{
		{"another text", core.BoruError{Row: 1, Col: 9, Src: "zzz", FullSource: "a text of the word's own"}, "a text of the word's own", false},
		{"the word where it says", core.BoruError{Row: 1, Col: 5, Src: "placed", FullSource: src}, src, false},
		{"no row", core.BoruError{Col: 2, Src: "zzz", FullSource: src}, src, false},
		{"no word", core.BoruError{Row: 9, Col: 2, FullSource: src}, src, false},
		{"another word there", core.BoruError{Row: 1, Col: 3, Src: "zzz", FullSource: src}, "", true},
		{"past the line's end", core.BoruError{Row: 1, Col: 40, Src: "zzz", FullSource: src}, "", true},
		{"past the last row", core.BoruError{Row: 2, Col: 1, Src: "1", FullSource: src}, "", true},
	} {
		e := engine(t, host.Options{})
		made := tc.made
		made.Code, made.Detail = "host_error", "placed by the host"
		made.Notes = []string{"the word's own note"}
		made.Spans = []core.DiagSpan{
			{Pos: core.SrcPos{Row: 1, Col: 3, Src: "2"}, Label: "in the running source"},
			{Pos: core.SrcPos{Row: 1, Col: 3, Src: "zzz"}, Label: "nowhere known"},
			{Pos: core.SrcPos{Row: 1, Col: 1, Src: "its"}, Label: "in a text of its own", Source: "its own"},
			{Label: "with no position"},
		}
		must(t, e.Command("placed", host.Args(), func(*host.Call) error { return &made }))
		_, err := e.Eval(context.Background(), src)
		be := coded(t, err)
		if be.FullSource != tc.text {
			t.Errorf("%s: the error's text is %q, want %q", tc.name, be.FullSource, tc.text)
		}
		if !tc.note {
			if be != &made {
				t.Errorf("%s: the error is not the one the word returned", tc.name)
			}
			continue
		}
		if len(be.Notes) != 2 || be.Notes[0] != "the word's own note" || !strings.Contains(be.Notes[1], "evaluated before this one") {
			t.Errorf("%s: the notes are %q", tc.name, be.Notes)
		}
		if got := []string{be.Spans[0].Source, be.Spans[1].Source, be.Spans[2].Source, be.Spans[3].Source}; strings.Join(got, "|") != src+"||its own|" {
			t.Errorf("%s: the spans' texts are %q", tc.name, got)
		}
		// The word's own error is as it made it.
		if len(made.Notes) != 1 || made.Spans[0].Source != "" || made.FullSource != src {
			t.Errorf("%s: the word's own error was changed: %+v", tc.name, made)
		}
	}
}
