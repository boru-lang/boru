package repl

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/boru-lang/boru/parser/go"
)

// asked is the parser's answer for a text, a count of the times it was
// asked for one, and the length of each text it was asked for.
type asked struct {
	times int
	sizes []int
}

func (a *asked) unfinished(src string) bool {
	a.times++
	a.sizes = append(a.sizes, len(src))
	if _, err := parser.Parse(src); !parser.IsUnfinished(err) {
		return false
	}
	_, err := parser.Parse(src + "\n")
	return parser.IsUnfinished(err)
}

// feed gives p the lines, and returns how many it took before the program
// was whole or wrong: all of them, and true, for a program still open.
func feed(p *pending, a *asked, lines ...string) (taken int, open bool) {
	for i, line := range lines {
		p.add(line)
		if !p.more(a.unfinished) {
			return i + 1, false
		}
	}
	return len(lines), true
}

// items are n lines of a list's elements, each made with format from its
// number.
func items(n int, format string) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf(format, i)
	}
	return lines
}

// The first lines of a program are each put to the parser. Past them it
// is asked when the brackets have closed and, while they are open, each
// time the program has doubled: over a long program, a few times.
func TestTheCountSparesTheParser(t *testing.T) {
	for _, format := range []string{
		`  %d 'a text'`,                    // no bracket: nothing to lex
		`  {id: %d, tags: ['a' "b]"]}`,     // brackets that close on their line
		`  [%d (1 add 2)] // a note ) ] }`, // a closer in a comment is not one
	} {
		var p pending
		var a asked
		lines := append([]string{`def big [`}, items(2000, format)...)
		if taken, open := feed(&p, &a, lines...); !open || taken != len(lines) {
			t.Fatalf("%q: the list is to be open after its elements; %d lines taken", format, taken)
		}
		// Each of the first lines, then one for each doubling.
		later := a.sizes[probed-1:]
		if a.times < probed-1 || len(later) < 3 || len(later) > 8 {
			t.Fatalf("%q: the parser was asked %d times over %d lines, %d of them past the first %d", format, a.times, len(lines), len(later), probed-1)
		}
		last := a.sizes[probed-2]
		for _, size := range later {
			if size < 2*last {
				t.Errorf("%q: the parser was asked at %d bytes, after %d: sooner than the program had doubled", format, size, last)
			}
			last = size
		}
		if p.text.Len() >= 2*last {
			t.Errorf("%q: the program is %d bytes, and the parser was last asked at %d", format, p.text.Len(), last)
		}
		before := a.times
		if taken, open := feed(&p, &a, `]`); open || taken != 1 {
			t.Errorf("%q: the closing line is to end the program", format)
		}
		if a.times != before+1 {
			t.Errorf("%q: the parser was asked %d times for the line that closes the list, want once", format, a.times-before)
		}
		if _, err := parser.Parse(p.text.String()); err != nil {
			t.Errorf("%q: the program is whole, and the parser refuses it: %v", format, err)
		}
	}
}

// A program the parser refuses while the count has brackets open — one
// past a limit on its size, here — ends when the parser is next asked,
// which is before the program has doubled again.
func TestAnOpenProgramIsStillPutToTheParser(t *testing.T) {
	const limit = 4000
	var p pending
	var sizes []int
	within := func(src string) bool {
		sizes = append(sizes, len(src))
		return len(src) <= limit // unfinished, until it is too long to be read
	}
	p.add(`def big [`)
	p.more(within)
	taken := 1
	for ; taken < 100000; taken++ {
		p.add(`  'an element of the list'`)
		if !p.more(within) {
			break
		}
	}
	if got := p.text.Len(); got <= limit || got > 2*limit {
		t.Errorf("the program was read to %d bytes: it is to end past the limit of %d and before twice it", got, limit)
	}
	if p.mixed {
		t.Error("the count was given up, and it was not wrong")
	}
}

// A line that is not plain — one that could begin a structure the count
// does not follow, or that the lexer refuses — puts every line after it to
// the parser.
func TestALineThatIsNotPlainEndsTheCount(t *testing.T) {
	for _, tc := range []struct {
		odd   string
		taken int // the lines read, of the four from it
	}{
		{"`a template ${1}`", 4},   // a template string
		{`<a>x</a>`, 4},            // an XML literal
		{`/* a comment */`, 4},     // a comment that can go on over lines
		{`[ 'a text left open`, 1}, // the lexer refuses it, and so does the parser
	} {
		var p pending
		var a asked
		lines := append([]string{`def big [`}, items(probed+8, `  %d`)...)
		feed(&p, &a, lines...)
		before := a.times
		taken, open := feed(&p, &a, tc.odd, `1`, `2`, `3`)
		if !p.mixed {
			t.Errorf("%q: the line is not plain, and the count went on", tc.odd)
		}
		if taken != tc.taken || open != (tc.taken == 4) || a.times-before != tc.taken {
			t.Errorf("%q: %d lines were read from it, open=%v, and the parser was asked %d times; want it asked at each of %d", tc.odd, taken, open, a.times-before, tc.taken)
		}
	}
}

// A line that is not plain among the first lines is found when the count
// begins.
func TestTheCountBeginsWithTheLinesSoFar(t *testing.T) {
	var p pending
	var a asked
	feed(&p, &a, `def big [`, "`a template`")
	feed(&p, &a, items(probed+8, `  %d`)...)
	if !p.mixed || a.times != probed+10 {
		t.Errorf("a template string among the first lines: mixed=%v, the parser asked %d times over %d lines", p.mixed, a.times, probed+10)
	}
}

// When the count says the brackets have closed and the parser finds a
// structure open, the count has missed something, and is not used again.
// A closer of the wrong kind does it: the count takes `)` for the list's
// close, and the parser does not.
func TestTheParserOverrulesTheCount(t *testing.T) {
	var p pending
	var a asked
	lines := append([]string{`def big [`}, items(probed+8, `  %d`)...)
	feed(&p, &a, lines...)
	if _, open := feed(&p, &a, `1 )`); !open || !p.mixed {
		t.Fatalf("the parser has the list open after a `)`: open=%v mixed=%v", open, p.mixed)
	}
	before := a.times
	feed(&p, &a, `6`, `7`)
	if a.times-before != 2 {
		t.Errorf("after the parser overruled the count it is asked at every line; asked %d times over 2", a.times-before)
	}
}

// The count never passes over a line at which the program is whole: at
// every line it lets go by without asking, the parser refuses the program
// so far, as unfinished or as wrong. Each program opens a list, has
// enough plain lines for the count to begin, and goes on with lines of
// every kind — closers, openers, lines that are not plain, lines that are
// wrong — until it ends.
func TestTheCountNeverPassesAWholeProgram(t *testing.T) {
	whole := []string{
		`[1 2]`, `{k: 1}`, `(1 add 2)`, `1 2`, `'a [ text'`, `"a } text"`, `// a note ]`, `x ;# a note )`, `'it''s'`, `{a: [1 (2)]}`, ``,
	}
	any := append([]string{
		`[`, `]`, `{`, `}`, `(`, `)`, `k: [`, `] [`, `) (`, `]]`, `add`, `:atom`, `'left open`,
		"`a ${1} template`", "`open", `<a>x</a>`, `<a>`, `/* note */`, `/* open`, `*/`, `Map<String>`, `[1,2)`, `#{1}`, `%[1]`,
	}, whole...)
	rng := rand.New(rand.NewSource(20261226))
	line := func(parts []string) string {
		picked := make([]string, 1+rng.Intn(3))
		for i := range picked {
			picked[i] = parts[rng.Intn(len(parts))]
		}
		return strings.Join(picked, " ")
	}
	passed, ended := 0, 0
	for round := 0; round < 60; round++ {
		var p pending
		var a asked
		p.add(`def v [`)
		p.more(a.unfinished)
		for n := 0; n < probed+40; n++ {
			next := line(whole)
			if n >= probed {
				next = line(any)
			}
			before := a.times
			p.add(next)
			more := p.more(a.unfinished)
			if more && a.times == before {
				passed++
				if _, err := parser.Parse(p.text.String()); err == nil {
					t.Fatalf("round %d: the count passed over a whole program:\n%s", round, p.text.String())
				}
			}
			if !more {
				ended++
				break
			}
		}
	}
	if passed < 100 || ended < 20 {
		t.Errorf("the count let %d lines by and %d programs ended: too few for the test to say anything", passed, ended)
	}
}
