package parser

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	core "github.com/boru-lang/boru/core/go"
	jsonic "github.com/tabnas/jsonic/go"
)

// xmlElemVal carries an embedded XML literal from the xml_literal lex
// matcher to the converter. The matcher builds the immutable Node/Xml
// value (V) directly — one parse, in the lexer — so the converter just
// hands V through. A build failure rides in Err so the converter can
// surface a clean error rather than a generic jsonic parse error. Depth is
// how far the literal nests below the level its parse began at — its
// elements, its holes and their programs — which the converter adds to the
// containers around it (parseDepth.xml).
type xmlElemVal struct {
	V     core.Value
	Err   error
	Depth int
}

// setupXmlGrammar wires the embedded XML literal rule. The val.Open `<`
// alternate (setupValRule) pushes "xml"; this rule's BO arms the
// xml_literal matcher, whose single #XML token carries the whole
// element. Generics' angle sugar consumes `<` only as a val.Close
// suffix after a capitalised name, so the two never compete for `<`.
// See design/XML-LITERAL.0.md §3.
func setupXmlGrammar(j *jsonic.Jsonic, t parserTokens) {
	j.Rule("xml", func(rs *jsonic.RuleSpec, _ *jsonic.Parser) {
		setBO(rs, []jsonic.StateAction{
			func(r *jsonic.Rule, ctx *jsonic.Context) {
				// Arm the matcher for the next token (the element body).
				r.EnsureK()["boru_xml"] = true
			},
		})
		setOpen(rs, []*jsonic.AltSpec{
			{S: [][]jsonic.Tin{{t.XML}}, A: func(r *jsonic.Rule, ctx *jsonic.Context) {
				// Disarm immediately: the lookahead token the Close
				// alternate lexes must not scan a following sibling
				// `<…>` as part of this element.
				delete(r.K, "boru_xml")
				r.Node = r.O0.Val
			}},
		})
		setClose(rs, []*jsonic.AltSpec{
			// The #XML token already consumed the entire element; close
			// without consuming the lookahead (the dotchain technique).
			{B: 1},
		})
	})
}

// xmlFaults is where an XML literal's matcher records its refusal in the
// parse it runs in. A refused literal takes the rest of the source into its
// token (setupXmlMatcher), so a parse refuses one literal at most, and a
// grammar that then refuses the source — a list around the literal never
// closed, as the grammar sees it — refuses it for the literal's doing; the
// parse reports the literal's own refusal instead (boruParser.parse).
type xmlFaults struct{ err error }

// setupXmlMatcher registers the lex matcher that, when armed by the xml
// rule's BO (rule.K["boru_xml"]), scans the whole balanced element that
// follows the already-consumed `<` and emits one #XML token carrying the
// built Node/Xml value. It runs ONLY when armed, so it never touches the
// generics `<` (which is lexed outside the xml rule) or any other `<`. It
// answers where the matcher records the literal it refuses.
func setupXmlMatcher(j *jsonic.Jsonic, t parserTokens) *xmlFaults {
	faults := &xmlFaults{}
	addMatcher(j, "xml_literal", 1000003, func(lex *jsonic.Lex, rule *jsonic.Rule) *jsonic.Token {
		if rule == nil {
			return nil
		}
		if armed, _ := rule.K["boru_xml"].(bool); !armed {
			return nil
		}
		cursor := lex.Cursor()
		s := lex.Src
		afterLA := cursor.SI // position just past the `<` the val.Open alt consumed
		base := xmlBaseDepth(lex)
		deep := base
		tmpl, end, err := buildXmlTmpl(s, afterLA, base+1, &deep)
		if err != nil {
			// Absorb the rest of the source so leftover tokens don't
			// trigger a confusing jsonic error before conversion surfaces
			// this (more specific) one.
			end = len(s)
		}
		if end <= afterLA {
			// No progress (`<` at end of source): decline and let normal
			// lexing report the unexpected character.
			return nil
		}
		if err != nil {
			err = xmlRefusal(s, err)
			faults.err = err
		}
		// No interpolation anywhere → freeze to a constant Node/Xml (the
		// Increment-1 path). Otherwise emit the skeleton; the engine
		// evaluates it to a Node/Xml at runtime. See evalXmlInterp.
		var v core.Value
		if err == nil {
			if cv, ok := freezeXmlTmpl(tmpl); ok {
				v = cv
			} else {
				v = core.NewXmlInterp(*tmpl)
			}
		}
		la := afterLA - 1
		if la < 0 {
			la = 0
		}
		raw := s[la:end]
		tkn := lex.Token("#XML", t.XML, xmlElemVal{V: v, Err: err, Depth: deep - base}, raw)
		for _, ch := range s[afterLA:end] {
			if ch == '\n' {
				cursor.RI++
				cursor.CI = 1
			} else {
				cursor.CI++
			}
		}
		cursor.SI = end
		return tkn
	})
	return faults
}

// xmlFault is a refusal of an XML literal's scan: msg at byte offset at of
// the source the scan walks, where the text src stands. unfinished marks a
// scan that ran out of source inside the literal — an element, a tag, an
// attribute's value, a comment or a `${…}` hole never closed — which is
// unfinished input, not a syntax error (NUR530). The matcher turns it into
// a *core.BoruError at that offset (xmlRefusal).
type xmlFault struct {
	at         int
	src        string
	msg        string
	unfinished bool
}

func (f *xmlFault) Error() string { return f.msg }

// xmlRefusal is the *core.BoruError an XML literal's scan refuses s with:
// an xmlFault at its row and column — an unfinished_input refusal where the
// scan ran out of source, a syntax_error otherwise. Any other error is a
// *core.BoruError already (the nesting bound's, a hole program's) and stays
// as it is.
func xmlRefusal(s string, err error) error {
	var f *xmlFault
	if !errors.As(err, &f) {
		return err
	}
	row, col := srcPosAt(s, f.at)
	pos := core.SrcPos{Row: row, Col: col, Src: f.src}
	if f.unfinished {
		return withNoteHelp(core.MakeBoruErrorAt("unfinished_input", f.msg, f.src, s, "", pos),
			"the source ends inside the XML literal", "")
	}
	return core.MakeBoruErrorAt("syntax_error", f.msg, f.src, s, "", pos)
}

// holeRefusal is the refusal of the program in an XML literal's `${…}` hole
// that opens at byte offset at of s: the program's own refusal — its code,
// its detail after where it stands — at the hole. The hole closes, and the
// source goes on after it, so a program the source would end inside is
// malformed here, not unfinished: its `unfinished_input` is a syntax_error
// at the hole.
func holeRefusal(s string, at int, err error) error {
	be := &core.BoruError{Code: "syntax_error", Detail: err.Error()}
	errors.As(err, &be)
	code := be.Code
	if code == "unfinished_input" {
		code = "syntax_error"
	}
	row, col := srcPosAt(s, at)
	return core.MakeBoruErrorAt(code, "xml: in ${...}: "+be.Detail, "${", s, "",
		core.SrcPos{Row: row, Col: col, Src: "${"})
}

// xmlNestingWhat names what nests too deeply when an XML literal's scan
// refuses (nestingRefusal).
const xmlNestingWhat = "XML elements and their ${…} holes"

// xmlBaseDepth is the depth the parse the matcher runs in starts at
// (parseAt): 0 for a whole source, and for the program in a `${…}` hole,
// the depth of the hole. The literal's outermost element is one level
// below it.
func xmlBaseDepth(lex *jsonic.Lex) int {
	if lex.Ctx == nil {
		return 0
	}
	d, _ := lex.Ctx.Meta[xmlDepthKey].(int)
	return d
}

func isXmlNameStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func isXmlNameChar(c byte) bool {
	return isXmlNameStart(c) || (c >= '0' && c <= '9') || c == '-' || c == '.' || c == ':'
}

func isXmlSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// buildXmlTmpl parses one element from s starting at i (the index just
// after the element's opening `<`) and returns its skeleton (XmlTmpl), the
// index just past the element's final `>`, and any error. The skeleton
// captures literal text and `${expr}` holes uniformly; the matcher then
// either freezes a hole-free skeleton to a constant Node/Xml or emits it
// for runtime evaluation (see freezeXmlTmpl / evalXmlInterp). On a
// well-formedness error it returns a usable stop index (> i where possible)
// so the matcher can still advance the cursor and surface the error through
// conversion. When the very first character is not a tag name, it returns
// end == i so the matcher declines.
//
// depth is the element's nesting depth, its parents and the parse's base
// (xmlBaseDepth) counted: an element past maxParseNestingDepth is refused,
// as a list that deep is, and the scan stops there. Each level of the scan
// is a Go frame, and a hole a parse of its own on top of it, so before the
// count a deep enough literal overflowed the stack and ended the process
// (NUR547). deep keeps the deepest level the scan reached, its holes'
// programs among it.
func buildXmlTmpl(s string, i, depth int, deep *int) (*core.XmlTmpl, int, error) {
	n := len(s)
	open := max(i-1, 0) // the element's `<` (a matcher driven at the source's start has none)
	if i >= n || !isXmlNameStart(s[i]) {
		return nil, i, &xmlFault{at: open, src: "<", msg: "xml: expected a tag name after '<'", unfinished: i >= n}
	}
	if depth > maxParseNestingDepth {
		return nil, n, nestingRefusal(s, xmlNestingWhat)
	}
	*deep = max(*deep, depth)
	nameStart := i
	for i < n && isXmlNameChar(s[i]) {
		i++
	}
	t := &core.XmlTmpl{Tag: s[nameStart:i]}
	opener := s[open:i]
	seenAttr := map[string]bool{}

	// Opening-tag attributes, up to `>` or `/>`.
	for {
		for i < n && isXmlSpace(s[i]) {
			i++
		}
		if i >= n {
			return nil, n, &xmlFault{at: open, src: opener, msg: "xml: unterminated opening tag <" + t.Tag + ">", unfinished: true}
		}
		if s[i] == '/' {
			if i+1 < n && s[i+1] == '>' {
				return t, i + 2, nil
			}
			return nil, i + 1, &xmlFault{at: i, src: "/", msg: "xml: expected '/>' to close <" + t.Tag + ">", unfinished: i+1 >= n}
		}
		if s[i] == '>' {
			i++
			break
		}
		if !isXmlNameStart(s[i]) {
			_, w := utf8.DecodeRuneInString(s[i:])
			return nil, i + 1, &xmlFault{at: i, src: s[i : i+w], msg: "xml: invalid attribute name in <" + t.Tag + ">"}
		}
		anStart := i
		for i < n && isXmlNameChar(s[i]) {
			i++
		}
		aname := s[anStart:i]
		if seenAttr[aname] {
			return nil, i, &xmlFault{at: anStart, src: aname, msg: "xml: duplicate attribute " + strconv.Quote(aname) + " in <" + t.Tag + ">"}
		}
		seenAttr[aname] = true
		for i < n && isXmlSpace(s[i]) {
			i++
		}
		// Default (valueless) attribute → empty string, like strict XML.
		parts := []core.InterpPart{{Lit: ""}}
		if i < n && s[i] == '=' {
			i++
			for i < n && isXmlSpace(s[i]) {
				i++
			}
			if i < n && s[i] == '$' && i+1 < n && s[i+1] == '{' {
				// Bare interpolation as the whole value: `name=${expr}`.
				toks, end, err := scanInterp(s, i, depth, deep)
				if err != nil {
					return nil, end, err
				}
				parts = []core.InterpPart{{Expr: toks}}
				i = end
			} else if i < n && (s[i] == '"' || s[i] == '\'') {
				vparts, end, err := scanAttrValue(s, i+1, s[i], aname, t.Tag, depth, deep)
				if err != nil {
					return nil, end, err
				}
				parts = vparts
				i = end
			} else {
				return nil, i, &xmlFault{at: anStart, src: aname,
					msg: "xml: attribute " + strconv.Quote(aname) + " in <" + t.Tag + "> must have a quoted value", unfinished: i >= n}
			}
		}
		t.Attr = append(t.Attr, core.XmlAttrTmpl{Name: aname, Parts: parts})
	}

	// Element content, up to the matching `</tag>`.
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			t.Cren = append(t.Cren, core.XmlCren{Kind: core.XmlCrenLit, Lit: unescapeXml(text.String())})
			text.Reset()
		}
	}
	for {
		if i >= n {
			return nil, n, &xmlFault{at: open, src: opener, msg: "xml: unterminated element <" + t.Tag + ">", unfinished: true}
		}
		// ${expr} interpolation hole in content (child position).
		if s[i] == '$' && i+1 < n && s[i+1] == '{' {
			flush()
			toks, end, err := scanInterp(s, i, depth, deep)
			if err != nil {
				return nil, end, err
			}
			t.Cren = append(t.Cren, core.XmlCren{Kind: core.XmlCrenExpr, Expr: toks})
			i = end
			continue
		}
		if s[i] != '<' {
			text.WriteByte(s[i])
			i++
			continue
		}
		// s[i] == '<'
		if i+1 < n && s[i+1] == '/' {
			flush()
			j := i + 2
			for j < n && isXmlSpace(s[j]) {
				j++
			}
			cnStart := j
			for j < n && isXmlNameChar(s[j]) {
				j++
			}
			cname := s[cnStart:j]
			for j < n && isXmlSpace(s[j]) {
				j++
			}
			if j >= n || s[j] != '>' {
				stop := j + 1
				if stop > n {
					stop = n
				}
				return nil, stop, &xmlFault{at: i, src: "</", msg: "xml: malformed closing tag for <" + t.Tag + ">", unfinished: j >= n}
			}
			if cname != t.Tag {
				return nil, j + 1, &xmlFault{at: i, src: s[i : j+1], msg: "xml: mismatched closing tag </" + cname + "> for <" + t.Tag + ">"}
			}
			return t, j + 1, nil
		}
		if rest := s[i:]; strings.HasPrefix(rest, "<!--") || (len(rest) > 1 && strings.HasPrefix("<!--", rest)) {
			// A comment — or the source ends partway through its `<!--`.
			flush()
			k := i + 4
			for k+2 < n && !(s[k] == '-' && s[k+1] == '-' && s[k+2] == '>') {
				k++
			}
			if k+2 >= n {
				return nil, n, &xmlFault{at: i, src: "<!--", msg: "xml: unterminated comment in <" + t.Tag + ">", unfinished: true}
			}
			i = k + 3
			continue
		}
		// Child element.
		flush()
		child, ni, err := buildXmlTmpl(s, i+1, depth+1, deep)
		if err != nil {
			return nil, ni, err
		}
		t.Cren = append(t.Cren, core.XmlCren{Kind: core.XmlCrenChild, Child: child})
		i = ni
	}
}

// scanAttrValue parses a quoted attribute value beginning at i (just past
// the opening quote q) into InterpParts — literal segments plus `${expr}`
// holes — returning the index just past the closing quote. depth is the
// depth of the element the attribute is on, and deep the scan's deepest
// level (buildXmlTmpl).
func scanAttrValue(s string, i int, q byte, aname, tag string, depth int, deep *int) ([]core.InterpPart, int, error) {
	n := len(s)
	open := i - 1 // the value's opening quote
	var parts []core.InterpPart
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			parts = append(parts, core.InterpPart{Lit: unescapeXml(lit.String())})
			lit.Reset()
		}
	}
	for i < n {
		if s[i] == q {
			flush()
			if len(parts) == 0 {
				parts = []core.InterpPart{{Lit: ""}}
			}
			return parts, i + 1, nil
		}
		if s[i] == '$' && i+1 < n && s[i+1] == '{' {
			flush()
			toks, end, err := scanInterp(s, i, depth, deep)
			if err != nil {
				return nil, end, err
			}
			parts = append(parts, core.InterpPart{Expr: toks})
			i = end
			continue
		}
		lit.WriteByte(s[i])
		i++
	}
	return nil, n, &xmlFault{at: open, src: s[open : open+1],
		msg: "xml: unterminated value for attribute " + strconv.Quote(aname) + " in <" + tag + ">", unfinished: true}
}

// scanInterp consumes a `${ … }` interpolation beginning at i (where
// s[i:i+2] == "${"), returning the parsed expression tokens, the index
// just past the closing `}`, and any error. The matching brace is found by
// counting braces, skipping over quoted strings (', ", `), so a `}` inside
// a string does not close the hole early.
//
// depth is the depth of the element the hole is in. The hole is a level
// below it — its program is values inside the element, as a list's
// elements are inside the list, and every walk of the literal counts them
// so — and the program is parsed as nested that deep (parseAt): its lists
// and its own XML elements count on from the hole. The deepest level the
// program reached is the scan's (deep).
func scanInterp(s string, i, depth int, deep *int) ([]core.Value, int, error) {
	n := len(s)
	if depth >= maxParseNestingDepth {
		return nil, n, nestingRefusal(s, xmlNestingWhat)
	}
	j := i + 2
	braces := 1
	for j < n {
		switch s[j] {
		case '\'', '"', '`':
			q := s[j]
			j++
			for j < n {
				if s[j] == '\\' && j+1 < n {
					j += 2
					continue
				}
				if s[j] == q {
					j++
					break
				}
				j++
			}
		case '{':
			braces++
			j++
		case '}':
			braces--
			if braces == 0 {
				inner := strings.TrimSpace(s[i+2 : j])
				toks, reached, err := parseAt(inner, depth+1)
				if err != nil {
					return nil, j + 1, holeRefusal(s, i, err)
				}
				*deep = max(*deep, reached)
				return toks, j + 1, nil
			}
			j++
		default:
			j++
		}
	}
	return nil, n, &xmlFault{at: i, src: "${", msg: "xml: unterminated ${...} interpolation", unfinished: true}
}

// freezeXmlTmpl returns a constant Node/Xml value for a skeleton with no
// `${expr}` holes anywhere (ok == true), or ok == false when any hole is
// present — in which case the matcher emits the skeleton for runtime
// evaluation. The frozen value is byte-identical to the Increment-1
// constant build.
func freezeXmlTmpl(t *core.XmlTmpl) (core.Value, bool) {
	attr := core.NewOrderedMap()
	for _, a := range t.Attr {
		s, ok := staticParts(a.Parts)
		if !ok {
			return core.Value{}, false
		}
		attr.Set(a.Name, core.NewString(s))
	}
	var cren []core.Value
	for _, c := range t.Cren {
		switch c.Kind {
		case core.XmlCrenLit:
			cren = append(cren, core.NewString(c.Lit))
		case core.XmlCrenChild:
			cv, ok := freezeXmlTmpl(c.Child)
			if !ok {
				return core.Value{}, false
			}
			cren = append(cren, cv)
		case core.XmlCrenExpr:
			return core.Value{}, false
		}
	}
	return core.NewXmlElement(t.Tag, attr, cren), true
}

// staticParts concatenates InterpParts when none is an expression hole.
func staticParts(parts []core.InterpPart) (string, bool) {
	var b strings.Builder
	for _, p := range parts {
		if p.Expr != nil {
			return "", false
		}
		b.WriteString(p.Lit)
	}
	return b.String(), true
}

var xmlUnescaper = strings.NewReplacer(
	"&lt;", "<",
	"&gt;", ">",
	"&quot;", `"`,
	"&apos;", "'",
	"&amp;", "&",
)

func unescapeXml(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	return xmlUnescaper.Replace(s)
}
