package repl

import (
	"strings"

	"github.com/boru-lang/boru/parser/go"
)

// probed is how many lines of a program are each put to the parser, which
// says whether the program is whole. A program longer than that is put to
// it when the count of its brackets says it may be.
const probed = 32

// pending is the program the lines read so far opened and have not closed.
//
// Whether a program is whole is the parser's to say (host.Session.
// Unfinished), and saying it reads the program from its start. Asked at
// every line, a structure that stays open over n lines is read n times: a
// list of two thousand lines took the loop half a minute. So past the
// first lines the loop counts brackets, a line at a time with the kernel's
// own lexer, and asks the parser when the count says the brackets have
// closed. The count spares the parser a question whose answer it knows; it
// never answers for it.
//
// The count is the parser's own for lines that are plain: lines with no
// backtick, no `<` and no `/*`. Those begin the structures that are not
// brackets and can stay open over a line — a template string, an XML
// literal, a type's arguments, a comment — inside which a bracket is not
// one. Every other token ends with its line, so in a program of plain
// lines the brackets the lexer finds a line at a time are the brackets
// the parser finds, and while some are open the parser would say so, or
// say the program is wrong. A program with a line that is not plain is
// put to the parser at every line, as the first lines are.
//
// While the count has brackets open the parser is still asked each time
// the program has doubled in length, which costs no more than reading the
// program twice. That is where the engine's limit on a source's size is
// met: a program that never closes is refused once it is past the limit,
// and is not read on to the end of the input.
//
// What the count costs is the moment a mistake is reported. A program
// that is wrong inside a structure it has open is refused when the
// structure closes, when the program has next doubled, or when the lines
// run out — not at the line that is wrong, as it is within the first
// lines.
type pending struct {
	text  strings.Builder
	lines int
	// depth is the brackets opened and not closed, counted while plain.
	depth int
	// mixed says a line was not plain, or that the parser found open
	// what the count did not: the count is not used from there on.
	mixed bool
	// asked is the length the program had when the parser was last put
	// it.
	asked int
}

// add takes the next line of the program.
func (p *pending) add(line string) {
	if p.lines > 0 {
		p.text.WriteByte('\n')
	}
	p.text.WriteString(line)
	p.lines++
	switch {
	case p.lines == probed:
		for _, each := range strings.Split(p.text.String(), "\n") {
			p.count(each)
		}
	case p.lines > probed:
		p.count(line)
	}
}

// count adds line's brackets to the count.
func (p *pending) count(line string) {
	if p.mixed {
		return
	}
	if strings.ContainsAny(line, "`<") || strings.Contains(line, "/*") {
		p.mixed = true
		return
	}
	if !strings.ContainsAny(line, "[]{}()") {
		return
	}
	tokens, ok := parser.LexTokens(line)
	if !ok {
		p.mixed = true
		return
	}
	for _, t := range tokens {
		switch t.Src {
		case "[", "{", "(":
			p.depth++
		case "]", "}", ")":
			p.depth--
		}
	}
}

// more reports whether the program is to go on: unfinished is the parser's
// answer for a text, asked when the count cannot say, and each time the
// program has doubled since it was last asked.
func (p *pending) more(unfinished func(string) bool) bool {
	counted := p.lines >= probed && !p.mixed
	if counted && p.depth > 0 && p.text.Len() < 2*p.asked {
		return true
	}
	p.asked = p.text.Len()
	if !unfinished(p.text.String()) {
		return false
	}
	if counted && p.depth <= 0 {
		// The parser has a structure open that the count has not.
		p.mixed = true
	}
	return true
}
