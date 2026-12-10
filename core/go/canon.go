package core

import (
	"strconv"
	"strings"
	"unicode"
)

// canonString renders a String payload as parseable boru source — the
// round-trip half of the canon contract (ADR-015). The plain
// single-quoted form is kept verbatim for ordinary content (the form
// every spec row and doc example pins); content containing a single
// quote switches to double quotes; content with both quote kinds, a
// backslash or a control character falls back to single quotes with
// backslash escapes (writeStringBody). Whatever is emitted re-parses to
// the same string — previously `it's` rendered as 'it's', which
// re-parsed wrongly — and holds no control character for a terminal to
// act on (NUR531).
func canonString(s string) string {
	hasSingle := strings.ContainsRune(s, '\'')
	hasEscape := needsStringEscape(s)
	switch {
	case !hasSingle && !hasEscape:
		return "'" + s + "'"
	case !strings.ContainsRune(s, '"') && !hasEscape:
		return `"` + s + `"`
	default:
		var b strings.Builder
		b.Grow(len(s) + 8)
		b.WriteByte('\'')
		writeStringBody(&b, s)
		b.WriteByte('\'')
		return b.String()
	}
}

// needsStringEscape reports whether s holds a character a quoted string
// spells with an escape: a backslash, or a control character — C0, DEL
// or C1 (isC1At).
func needsStringEscape(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c == '\\' || c < 0x20 || c == 0x7f || isC1At(s, i) {
			return true
		}
	}
	return false
}

// writeStringBody writes s as the body of a single-quoted string: the
// backslash and the quote escaped, newline, tab and carriage return as
// \n \t \r, and every other control character as \u00XX. The parser
// refuses the other C0 characters raw inside a string; DEL and the C1
// controls (U+0080–U+009F) it reads raw, but a terminal may act on them,
// so they are escaped too (NUR531). A byte that is not UTF-8 is written
// as it is: the parser reads it back as itself, and no escape spells it
// (`\xNN` is the rune U+00NN, in a quoted string and a template alike).
func writeStringBody(b *strings.Builder, s string) {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' || c == '\'':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c == '\n':
			b.WriteString(`\n`)
		case c == '\t':
			b.WriteString(`\t`)
		case c == '\r':
			b.WriteString(`\r`)
		case c < 0x20 || c == 0x7f:
			writeControlEscape(b, c)
		case isC1At(s, i):
			i++
			writeControlEscape(b, s[i])
		default:
			b.WriteByte(c)
		}
	}
}

// isC1At reports whether s holds a C1 control (U+0080–U+009F) at byte i:
// in UTF-8 each is 0xC2 then 0x80–0x9F, and that pair is never part of
// another character.
func isC1At(s string, i int) bool {
	return s[i] == 0xc2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9f
}

// writeControlEscape spells the control character c (C0, DEL or the
// last byte of a C1) as \u00XX, which means the same rune in a quoted
// string, a template and both parsers. A diagnostic writes a control
// character the same way (DiagText).
func writeControlEscape(b *strings.Builder, c byte) {
	const hex = "0123456789abcdef"
	b.WriteString(`\u00`)
	b.WriteByte(hex[c>>4])
	b.WriteByte(hex[c&0xf])
}

// escapeControls is the text a display writes for what it shows bare — an
// atom's name, a path, an Error value's message: each control character as
// a quoted string spells it (\n \t \r, and \u00XX for the rest of C0, DEL
// and the C1 controls), and every other character as it is, a backslash
// and a byte that is not UTF-8 among them. A display is not source, so
// nothing is quoted; text that holds no control is returned as it is
// (NUR531).
func escapeControls(s string) string {
	i := 0
	for i < len(s) && !isControlAt(s, i) {
		i++
	}
	if i == len(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	b.WriteString(s[:i])
	for ; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\n':
			b.WriteString(`\n`)
		case c == '\t':
			b.WriteString(`\t`)
		case c == '\r':
			b.WriteString(`\r`)
		case c < 0x20 || c == 0x7f:
			writeControlEscape(&b, c)
		case isC1At(s, i):
			i++
			writeControlEscape(&b, s[i])
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// isControlAt reports whether s holds a control character at byte i: C0,
// DEL, or a C1 control (isC1At).
func isControlAt(s string, i int) bool {
	c := s[i]
	return c < 0x20 || c == 0x7f || isC1At(s, i)
}

// canonAtom spells an atom. Where its name is a word (atomNameIsWord),
// `name/q` reads back as the atom; any other name is written as the call
// that makes the atom, `(make Atom '…')`, the name quoted as a string is.
// That covers a name with a control character in it, which no word holds
// and no escape in a word spells (NUR531), and a name no word carries: an
// empty one, a space, a mark the lexer splits on (`a.b`, `a:b`).
func canonAtom(name string) string {
	if atomNameIsWord(name) {
		return name + "/q"
	}
	return "(make Atom " + canonString(name) + ")"
}

// atomNameIsWord reports whether `name/q` reads back as the atom name: a
// name of letters, digits, `_`, `$`, `-` and `@` — the characters a map key
// is written bare in (canonKey) — that does not start as a big number's
// `0d` literal, which the lexer reads as the number (`0d5/q`). The
// parser's tests hold the rule to the parser (TestCanonAtomReadsBack).
func atomNameIsWord(name string) bool {
	if name == "" || bigNumberStart(name) {
		return false
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '$' && r != '-' && r != '@' {
			return false
		}
	}
	return true
}

// bigNumberStart reports whether a name of atomNameIsWord's characters is
// one the parser reads as a big number's `0d` literal, or refuses as a
// malformed one: an optional `-`, then `0d` or `0D`, then anything at all
// (parser/go parse.go, isBigNumberLiteral) — `0d5/q` is the number, and
// `0dx/q` an error.
func bigNumberStart(s string) bool {
	s = strings.TrimPrefix(s, "-")
	return len(s) > 2 && s[0] == '0' && (s[1] == 'd' || s[1] == 'D')
}

// Canon renders a stack of values as canonical boru source — a string
// that, when parsed and evaluated, reproduces the input stack. Where it
// diverges from Value.String:
//
//   - atoms render as `name/q` (bare `name` would parse as a word
//     lookup, not as an atom value; the /q suffix is the preferred
//     short form over `(quote name)`), and an atom whose name is not a
//     word as `(make Atom '…')` (canonAtom)
//   - quoted lists render as `(quote [...])` so the Quoted flag survives
//     a round-trip (the /q suffix is only defined for words)
//
// Lists and maps are space-separated in both Canon and Value.String
// (commas are optional in boru source and the default render omits
// them); the atom and quoted-list rules above are what keep Canon
// distinct from Value.String.
//
// Values without a known canonical form (runtime markers, errors,
// foreign types) fall back to Value.String.
func Canon(stack []Value) string {
	var w render
	return w.end(w.canonStack(stack))
}

// CanonStrict is Canon for a caller that must know: a value nested past
// MaxValueDepth is an `evaluation_limit` error, where Canon gives the one
// marker for the whole stack (value_depth.go).
func CanonStrict(stack []Value) (string, error) {
	var w render
	return w.endStrict(w.canonStack(stack))
}

func (w *render) canonStack(stack []Value) string {
	parts := make([]string, len(stack))
	for i, v := range stack {
		parts[i] = w.canonBody(v)
	}
	return strings.Join(parts, " ")
}

// CanonValue renders one value as canonical boru source. See Canon.
//
// It has no error to return: a value nested past MaxValueDepth renders as
// one marker, which is not source. CanonValueStrict returns the error.
func CanonValue(v Value) string {
	var w render
	return w.end(w.canonBody(v))
}

// CanonValueStrict is CanonValue for a caller that must know — the `canon`
// word, whose answer is source that reads back as the value or is an error.
func CanonValueStrict(v Value) (string, error) {
	var w render
	return w.endStrict(w.canonBody(v))
}

// sameCanon reports whether two values have the same canon: the test of
// every place that tells two values apart by their source form. A value
// nested past MaxValueDepth has no canon, only the marker every such value
// shares, so it is the same as nothing — and each caller's false is its
// careful answer: a binding that changed, a fold that is declined, two
// signatures kept apart.
func sameCanon(a, b Value) bool {
	var w render
	as, bs := w.canonBody(a), w.canonBody(b)
	return !w.over && as == bs
}

// canon renders a value one level down, as CanonValue does (render.str is
// its twin).
func (w *render) canon(v Value) string {
	if !w.enter() {
		return ""
	}
	s := w.canonBody(v)
	w.leave()
	return w.kept(s)
}

// canonBody renders v, which the walk is already at.
func (w *render) canonBody(v Value) string {
	// Behavior-driven dispatch for user-defined types: if a non-
	// builtin type in v.Parent's parent chain has a non-default
	// Behavior, route through it. This is how user-installed canon
	// bodies (`behave canon/q (fn [[T] [String] [body]])`) flow
	// into eng.Canon.
	//
	// Built-in Behaviors (listFormatBehavior, mapFormatBehavior,
	// dateFormatBehavior, …) are deliberately skipped here — they
	// produce Value.String's debug form (e.g. time-domain renderings,
	// bare atoms) which doesn't match Canon's source-shape conventions
	// (e.g. `name/q` atoms, quoted strings). CanonValue's own switch
	// below preserves those.
	if v.Data() != nil && v.Parent() != nil {
		for t := v.Parent(); t != nil; t = t.Parent() {
			if t.Origin() == OriginBuiltin {
				continue
			}
			if t.Behavior() == nil || t.Behavior() == DefaultBehavior {
				continue
			}
			if delegatesFormat(t.Behavior()) {
				continue
			}
			return w.strBy(t.Behavior(), v)
		}
	}
	switch {
	case IsNone(&v):
		return "none"
	case IsOpenParen(&v):
		// The open-paren MARKER as data — inside a list or a map value,
		// where nothing steps it. Like the stray `)` below it had no arm
		// and fell through to the payload-less case, which rendered it as
		// the empty string: `[( )]` came back as `[ )]`, and the source no
		// longer read back the same. core/spec/divergent.tsv adjudicated
		// the nine rows against this renderer; they are in canon.tsv and
		// data.tsv now.
		return "("
	case IsCloseParen(&v):
		// A STRAY `)` — one the parser could not pair, so it survives as a
		// value rather than closing a group. Canon had no arm, so the
		// payload-less fallthrough rendered it as the empty string and
		// `1 )` canon'd to `1 `, dropping the token silently. Value.String
		// has always rendered it `)`. Same defect the End marker had; an
		// unmatched OPENING paren never reaches here, because that is a
		// parse error rather than a value.
		return ")"
	case IsDispatchMod(&v):
		// The `/v` / `/q` group modifier the parser emits AFTER a paren or
		// dotted-path group. Canon had no arm for it, so each engine fell
		// through to a DIFFERENT debug spelling — Go to
		// `word()({false true})` (the word arm reading a DispatchModInfo as
		// a WordInfo) and TS to `word(undefined)`. Neither is source, and
		// they disagreed, which is what the parity probe caught on `m.k/q`.
		if info, ok := AsDispatchMod(v); ok {
			if info.Val {
				return "/v"
			}
			return "/q"
		}
		return "/q" //covergate:allow IsDispatchMod is exactly `Parent == TDispatchMod`, and NewDispatchMod is the only constructor of that type — the payload is always a DispatchModInfo
	case IsEnd(&v):
		// `end` is the WORD and `;` is its synonym (REFERENCE.md:415), so
		// the canonical source for either is `end`. This arm was missing,
		// and the payload-less fallthrough below rendered the marker as the
		// empty string — canon of `1 ;` came out `1 ` and reparsed as a bare
		// `1`, silently dropping the collection barrier. Value.String has
		// always rendered it `end` (value.go); only canon disagreed.
		return "end"
	case v.Data() == nil:
		if t := TypeNodeOf(v); t != nil {
			if name := TypeNameByID(IDOf(t)); name != "" {
				return name
			}
			return t.Leaf()
		}
		return "none"
	case v.IsDepScalar():
		return w.strBody(v)
	case v.Parent().ConformsTo(TBigInteger):
		n, _ := AsBigInteger(v)
		return FormatBigInteger(n)
	case v.Parent().ConformsTo(TBigDecimal):
		d, _ := AsBigDecimal(v)
		return FormatBigDecimal(d)
	case v.Parent().ConformsTo(TInteger):
		n, _ := AsInteger(v)
		return strconv.FormatInt(n, 10)
	case v.Parent().ConformsTo(TFloat):
		f, _ := AsFloat(v)
		return FormatFloat(f)
	case v.Parent().ConformsTo(TString):
		s, _ := AsString(v)
		return canonString(s)
	case v.Parent().ConformsTo(TBoolean):
		b, _ := AsBoolean(v)
		if b {
			return "true"
		}
		return "false"
	case v.Parent().ConformsTo(TAtom):
		s, _ := AsAtom(v)
		return canonAtom(s)
	case IsBoundedType(v):
		// `Type of [B]` canons as the suffix sugar B/t (the shortest
		// round-trippable spelling — the /q-for-atoms convention).
		if n, err := AsBoundedType(v); err == nil {
			return n.Leaf() + "/t"
		}
		return w.strBody(v)
	case IsWeakFlexMap(v):
		// STABLE SNAPSHOT RENDER, not a semantic round-trip: re-parsing
		// stores literal entries whose referents are dead on arrival.
		// The Node column's first descriptive canon, declared as such
		// (design/FLEX-ATTRS.1.md §4.7).
		m, err := AsMap(v)
		if err != nil || m == nil { //covergate:allow shared-assertion / gate-guaranteed kernel guard (§kernel)
			return w.strBody(v)
		}
		return "(make WeakFlexMap {" + joinEntries(m, w.canonChild) + "})"
	case IsWeakFlexList(v):
		lst, _ := AsList(v)
		parts := make([]string, lst.Len())
		for i := 0; i < lst.Len(); i++ {
			parts[i] = w.canonChild(lst.Get(i))
		}
		return "(make WeakFlexList [" + strings.Join(parts, " ") + "])"
	case IsWeakFlexXml(v):
		return "(make WeakFlexXml " + w.strBody(v) + ")"
	case IsFlexList(v):
		// Round-trippable source form — a plain `[...]` would parse
		// back as an immutable List and lose the flexness.
		lst, _ := AsList(v)
		parts := make([]string, lst.Len())
		for i := 0; i < lst.Len(); i++ {
			parts[i] = w.canonChild(lst.Get(i))
		}
		return "(flex [" + strings.Join(parts, " ") + "])"
	case IsFlexMap(v):
		m, err := AsMap(v)
		if err != nil || m == nil { //covergate:allow shared-assertion / gate-guaranteed kernel guard (§kernel)
			return w.strBody(v)
		}
		return "(flex {" + joinEntries(m, w.canonChild) + "})"
	case v.Parent().ConformsTo(TList) && v.Data() != nil:
		lst, _ := AsList(v)
		parts := make([]string, 0, lst.Len()+1)
		// A TYPED list keeps its element-type tag: `[:Integer 1 2]` is the
		// source syntax (REFERENCE.md:228) and the tag is part of the value
		// — `deq` ignoring it (REFERENCE.md:1224) is only meaningful because
		// it is there. AsList returns the ELEMENTS alone, so canon used to
		// render `[1 2]` and `[:Integer]` collapsed to `[]`: a canonical
		// render that does not parse back as the same value.
		if ct, ok := v.Data().(ChildTypeInfo); ok {
			parts = append(parts, ":"+w.canonTypeTag(ct.Child))
		}
		parts = append(parts, canonSeqParts(lst.Elems(), w.canonChild)...)
		body := "[" + joinCanonParts(parts) + "]"
		if IsQuoted(&v) {
			return "(quote " + body + ")"
		}
		return body
	case v.Parent().Equal(TMap) && v.Data() != nil:
		// A typed MAP keeps its value-type tag, for the same reason a typed
		// list keeps its element tag. Canon was inconsistent in both
		// directions here: a bare `{:String}` fell past the AsMap guard to
		// Value.String and leaked the debug spelling `{:word(String)}`,
		// while `{:Integer a:1}` reached joinEntries and lost the tag
		// entirely as `{a:1}`.
		if ct, ok := v.Data().(ChildTypeInfo); ok {
			parts := make([]string, 0, len(ct.Entries)+1)
			parts = append(parts, ":"+w.canonTypeTag(ct.Child))
			for _, e := range ct.Entries {
				parts = append(parts, canonKey(e.Key)+":"+w.canonChild(e.Value))
			}
			return "{" + strings.Join(parts, " ") + "}"
		}
		m, err := AsMap(v)
		if err != nil || m == nil {
			return w.strBody(v)
		}
		return "{" + joinEntries(m, w.canonChild) + "}"
	case IsReach(&v):
		return w.canonReach(v)
	case IsWord(&v):
		// A word renders as its NAME plus any `/`-modifier suffix — the
		// source that re-parses to this word value (ADR-015). The modifiers
		// ride in the payload, and dropping them made canon say something
		// the source did not (NUR059): `foo/v` and `foo/2` both rendered
		// `word(foo)`.
		//
		// A plain word used to keep that `word(foo)` spelling, on the
		// argument that it "denotes a word VALUE while bare `foo` re-parses
		// as a word that will be DISPATCHED". It denotes nothing: `word(foo)`
		// re-parses as the `word` splice applied to the group `(foo)`, so it
		// was the debug spelling ADR-015 calls a defect, and bare `foo`
		// re-parses to exactly this Word — whether it is later dispatched is
		// evaluation, which canon does not model (a paren body and a type
		// tag already spelled their words bare). Decided with NUR072.
		w, _ := AsWord(&v)
		return w.Name + canonWordModifiers(w)
	case IsSugar(&v):
		// Sugar markers have a surface spelling of their own; without one
		// they fell through to the debug dump `sugar(angle Box [word(…)])`
		// (NUR059).
		if info, ok := AsSugar(v); ok {
			if out, handled := w.canonSugar(info); handled {
				return out
			}
		}
		return w.strBody(v)
	case IsParenExpr(&v):
		// `(1 add 2)` rather than `paren([1 word(add) 2])` (NUR059). The
		// body renders through canonReachTokens, which keeps words bare —
		// inside a group they are CODE, not atom data.
		toks, _ := AsParenExpr(&v)
		return w.canonParen(toks)
	case IsDisjunct(&v):
		// Alternatives joined by ` tor ` — the word form, so the rendering
		// re-reads as source. Each alternative renders through CANON: an
		// atom bare, a type literal as its leaf name, anything else as its
		// own canon — the TS twin's rule (core/ts canon.ts). This arm was
		// missing, so a disjunct fell through to Value.String and spelled
		// its alternatives in the debug form (`word(Integer) tor None`),
		// which the TS canon never did — the two ports split on
		// `{a?:Integer}` the moment a plain word stopped canoning as
		// `word(…)` (NUR072).
		di, _ := AsDisjunct(v)
		parts := make([]string, len(di.Alternatives))
		for i, alt := range di.Alternatives {
			switch {
			case alt.Parent() != nil && alt.Parent().Equal(TAtom) && alt.Data() != nil:
				// A name that is not a word takes the call that makes it,
				// as canonAtom writes it: its text is never written raw.
				name, _ := AsAtom(alt)
				parts[i] = name
				if !atomNameIsWord(name) {
					parts[i] = canonAtom(name)
				}
			case alt.Data() == nil:
				parts[i] = TypeNodeOf(alt).Leaf()
			default:
				parts[i] = w.canon(alt)
			}
		}
		return strings.Join(parts, " tor ")
	case IsInterpString(&v):
		parts, _ := AsInterpString(v)
		return w.canonTemplate(parts)
	case IsXmlInterp(&v):
		tmpl, _ := AsXmlInterp(v)
		return w.canonXmlTmpl(tmpl)
	case isFnDefValue(v):
		// A function value participates in the total order (cmp/sort),
		// so its canon form must DISCRIMINATE between distinct fns —
		// two same-shaped-but-different-body predicates must not collapse
		// to one string. Render the name plus each sig's params, returns,
		// and body. Deliberately excludes Registry and Captured: a fn's
		// closure environment is not part of its identity for ordering,
		// and dumping it would spill the module exports map (the leak
		// formatFnDef fixed for String()). See canonFnDef.
		fd, _ := FnDefOf(v.Data())
		return w.canonFnDef(*fd)
	default:
		return w.strBody(v)
	}
}

// canonChild renders a value that sits INSIDE a composite canon (a map value,
// a list element, a record/childtype field). A disjunct's `A tor B` renders
// with whitespace, so concatenated into a container it fragments into extra
// word-separated tokens (`{x:Integer tor String}` reads as broken map syntax)
// and breaks the source round-trip; grouping it in parens keeps the compound
// canon re-parseable (`{x:(Integer tor String)}`). A TOP-LEVEL disjunct canon
// is left ungrouped — it re-parses as-is AND it is a comparison ordering key
// (compareStructural), so a leading `(` there would silently reorder unions.
// The TS engine mirrors this (eng/ts/src/canon.ts::canonChild).
func (w *render) canonChild(v Value) string {
	if IsDisjunct(&v) {
		return "(" + w.canon(v) + ")"
	}
	return w.canon(v)
}

// canonTypeTag renders a container's element-type tag in SOURCE form. The
// parser is type-name-opaque (ADR-012 rule 4), so the tag on an unevaluated
// literal is still a bare Word — `[:Integer]` holds word(Integer), not the
// Integer type node — and rendering it through the generic value path would
// leak the debug spelling `word(Integer)` into what is meant to be source.
func (w *render) canonTypeTag(v Value) string {
	if IsWord(&v) {
		// The modifier suffix rides along (NUR059): an angle argument can
		// be a modifier-bearing word (`Box<a/v>`, `Box<a/2>`), and emitting
		// the bare name would drop it — the same silent loss this record
		// exists to remove, reintroduced one level down. A tag that carries
		// no modifier renders exactly as before.
		wi, _ := AsWord(&v)
		return wi.Name + canonWordModifiers(wi)
	}
	return w.canonChild(v)
}

// canonReachToken renders one receiver/key token of a Reach as source:
// a Word as its bare name (m.a, not m.a/q), a ParenExpr / nested Reach
// recursively, anything else via CanonValue.
func (w *render) canonReachToken(v Value) string {
	if !w.enter() {
		return ""
	}
	defer w.leave()
	switch {
	case IsWord(&v):
		// Bare NAME plus any modifier suffix (NUR059). A reach SEGMENT
		// never carries one — the parser peels a trailing `/mod` off the
		// final key and applies it to the whole reach — so segments render
		// exactly as before (`m.a`, not `m.a/q`). A word inside a PAREN
		// body can carry one, and `(x/v)` losing its `/v` would be the
		// same defect this record removes.
		wi, _ := AsWord(&v)
		return wi.Name + canonWordModifiers(wi)
	case IsParenExpr(&v):
		toks, _ := AsParenExpr(&v)
		return w.canonParen(toks)
	case IsReach(&v):
		return w.canonReach(v)
	case IsEnd(&v):
		// The end marker renders as `;` inside a reach, never as `end`.
		// A bare `end` in reach-token position is a WORD — a field name in
		// a segment, an ordinary word in a paren body (NUR066) — so
		// spelling the marker `end` here would re-parse as that word and
		// silently change the program. `;` re-parses to this marker.
		return ";"
	default:
		return w.canonBody(v)
	}
}

// canonReachTokens renders a token sequence (receiver / computed-key / paren
// body) as source, each token via canonReachToken so words stay bare.
func (w *render) canonReachTokens(toks []Value) string {
	return joinCanonParts(canonSeqParts(toks, w.canonReachToken))
}

// canonParen renders a paren group's tokens as source. A group of exactly
// `A => B` — three tokens, the lambda marker between — is the arrow's FOLD
// (the parser wraps every `A => B` in a group so the arrow binds tighter
// than an enclosing word's collection), and renders without parens: `A =>
// B` re-folds into this same group wherever it is re-read, where `(A =>
// B)` re-reads as an explicit group AROUND a fold — one level deeper
// (NUR072). An explicit paren the user wrote around a lambda holds the
// fold as its one token, so it keeps its parens and the fold inside
// renders bare: `(x => [1])` round-trips.
func (w *render) canonParen(toks []Value) string {
	if isLambdaFold(toks) {
		return w.canonReachTokens(toks)
	}
	return "(" + w.canonReachTokens(toks) + ")"
}

// isLambdaFold reports whether a paren group's tokens are an arrow fold,
// `A => B`.
func isLambdaFold(toks []Value) bool {
	if len(toks) != 3 {
		return false
	}
	info, ok := AsSugar(toks[1])
	return ok && IsSugar(&toks[1]) && info.Kind == SugarLambda
}

// canonSeqParts renders a value SEQUENCE — a list's elements, a paren body,
// a parsed stream — one part per written unit, with the one rule no single
// value can apply: a GROUP-MODIFIER marker (`/u /s /f /N` written on a paren
// or reach group) precedes the group it modifies in the stream, and is
// spelled as the standalone modifier token AFTER that group — `(1 2) /s`,
// `a.b /2` — which re-parses to the same marker-then-group pair (NUR072).
// A marker with nothing after it renders alone, as the value it is.
func canonSeqParts(vals []Value, render func(Value) string) []string {
	parts := make([]string, 0, len(vals))
	for i := 0; i < len(vals); i++ {
		if mod, ok := groupModifierText(vals[i]); ok && i+1 < len(vals) {
			parts = append(parts, render(vals[i+1])+" /"+mod)
			i++
			continue
		}
		parts = append(parts, render(vals[i]))
	}
	return parts
}

// groupModifierText is the suffix letter(s) a group-modifier marker was
// written as, or !ok for any other value.
func groupModifierText(v Value) (string, bool) {
	if !IsSugar(&v) {
		return "", false
	}
	info, _ := AsSugar(v)
	switch info.Kind {
	case SugarUsurp:
		return "u", true
	case SugarStackArgs:
		return "s", true
	case SugarForwardArgs:
		return "f", true
	case SugarForceArity:
		return strconv.FormatInt(info.N, 10), true
	}
	return "", false
}

// CanonValues renders a value sequence — a parsed stream, a body's tokens —
// as the source that re-parses to it: each value's canon, space-joined,
// with a group-modifier marker spelled after its group (canonSeqParts).
func CanonValues(vals []Value) string {
	var w render
	return w.end(joinCanonParts(canonSeqParts(vals, w.canonBody)))
}

// canonValues is CanonValues for a sequence inside the value being rendered
// — a template hole's tokens, a function's body — each a level down.
func (w *render) canonValues(vals []Value) string {
	return joinCanonParts(canonSeqParts(vals, w.canon))
}

// joinCanonParts joins a sequence's parts with a space — and with a COMMA
// where a space would not separate them: the angle-sugar gate opens on a `<`
// that follows ANY bare capitalised token, whitespace or not, so a tag or a
// word `A` before an XML literal `<a/>` re-lexes as `A<a/>` (NUR304). The
// comma is the list/paren separator every sequence accepts, and it parses
// to nothing.
func joinCanonParts(parts []string) string {
	var b strings.Builder
	for i, p := range parts {
		if i > 0 {
			if strings.HasPrefix(p, "<") && endsWithCapitalisedToken(parts[i-1]) {
				b.WriteByte(',')
			}
			b.WriteByte(' ')
		}
		b.WriteString(p)
	}
	return b.String()
}

// endsWithCapitalisedToken reports whether a rendered part ends in a bare
// token that starts with an uppercase letter — the angle-sugar gate's
// receiver. The token is the run after the last space or structural mark.
func endsWithCapitalisedToken(p string) bool {
	i := strings.LastIndexAny(p, " \t\n[](){}:,;'\"`")
	tok := p[i+1:]
	return tok != "" && tok[0] >= 'A' && tok[0] <= 'Z'
}

// canonKey spells a map key: bare when it lexes back as the same key —
// letters, digits, `_`, `$`, `-` and `@` — and as a quoted string otherwise, so
// `{'q k':2}` keeps its one key instead of re-reading as two entries, and a
// key that is a structural character (`?`, `.`, `:`) keeps its text
// (NUR303).
func canonKey(k string) string {
	if k == "" {
		return canonString(k)
	}
	for _, r := range k {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '$' && r != '-' && r != '@' {
			return canonString(k)
		}
	}
	return k
}

// canonTemplate renders a template string as the backtick source it came
// from (NUR302) — it used to fall to the debug `interp('a ' ${word(x)})`,
// which re-parses as a syntax error. Literal text takes the template's own
// escapes (writeTemplateLit); each hole renders `${…}` over its tokens'
// canon.
func (w *render) canonTemplate(parts []InterpPart) string {
	var b strings.Builder
	b.WriteByte('`')
	for _, p := range parts {
		if len(p.Expr) > 0 {
			b.WriteString("${" + w.canonValues(p.Expr) + "}")
			continue
		}
		writeTemplateLit(&b, p.Lit)
	}
	b.WriteByte('`')
	return b.String()
}

// writeTemplateLit spells template literal text: a backslash, a backtick and
// a `$` before `{` are escaped (the template lexer reads `\X` as X), and the
// control characters take the escapes writeStringBody gives them — the
// template lexer reads a raw one, but a terminal acts on it (NUR531). A
// byte that is not UTF-8 is written as it is, as writeStringBody writes it.
func writeTemplateLit(b *strings.Builder, s string) {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\':
			b.WriteString(`\\`)
		case c == '`':
			b.WriteString("\\`")
		case c == '$' && i+1 < len(s) && s[i+1] == '{':
			b.WriteString(`\$`)
		case c == '\n':
			b.WriteString(`\n`)
		case c == '\t':
			b.WriteString(`\t`)
		case c == '\r':
			b.WriteString(`\r`)
		case c < 0x20 || c == 0x7f:
			writeControlEscape(b, c)
		case isC1At(s, i):
			i++
			writeControlEscape(b, s[i])
		default:
			b.WriteByte(c)
		}
	}
}

// canonXmlTmpl renders an XML literal with `${…}` holes as its source
// (NUR302) — it used to fall to the debug `interp-xml(…)` wrapper, whose
// holes spelled their tokens in the debug form. Literal text and attribute
// text are escaped as a plain XML element's are (escapeXmlText /
// escapeXmlAttr); a hole renders `${…}` over its tokens' canon.
func (w *render) canonXmlTmpl(t XmlTmpl) string {
	// Counted like a value inside a value: see render.renderXmlTmplSrc.
	if !w.enter() {
		return ""
	}
	defer w.leave()
	var b strings.Builder
	b.WriteString("<" + t.Tag)
	for _, a := range t.Attr {
		b.WriteString(" " + a.Name + "=\"")
		for _, p := range a.Parts {
			if len(p.Expr) > 0 {
				b.WriteString("${" + w.canonValues(p.Expr) + "}")
			} else {
				b.WriteString(escapeXmlAttr(p.Lit))
			}
		}
		b.WriteString("\"")
	}
	if len(t.Cren) == 0 {
		b.WriteString("/>")
		return b.String()
	}
	b.WriteString(">")
	for _, c := range t.Cren {
		switch c.Kind {
		case XmlCrenLit:
			b.WriteString(escapeXmlText(c.Lit))
		case XmlCrenExpr:
			b.WriteString("${" + w.canonValues(c.Expr) + "}")
		case XmlCrenChild:
			if c.Child != nil {
				b.WriteString(w.canonXmlTmpl(*c.Child))
			}
		}
	}
	b.WriteString("</" + t.Tag + ">")
	return b.String()
}

// canonReach renders a Reach back to its dotted surface — m.a.b, m!.x,
// m.'k', m.(expr), (expr).k — the read∘print round-trip (design/REACH.10.md
// §6). A Quoted (codequote-captured) reach wraps in (codequote …) so it
// round-trips, mirroring the list quote convention.
func canonReach(v Value) string {
	var w render
	return w.end(w.canonReach(v))
}

// canonReach is the reach renderer inside a walk: v is where the walk is,
// and its tokens are a level down.
//
// A value of a Reach type with no reach payload — a Reach type's own node,
// or a payload Go code put there — renders by the kernel's switch, as
// strBody renders a value with no Behavior of its own: strBody would route
// it back here, by its Behavior, for ever. A dynamic one keeps the wrapper
// strBody gives it.
func (w *render) canonReach(v Value) string {
	info, err := AsReach(&v)
	if err != nil {
		if IsDynamic(&v) {
			inner := v
			SetDynamic(&inner, false)
			return "dynamic(" + w.strDefault(inner) + ")"
		}
		return w.strDefault(v)
	}
	var b strings.Builder
	switch len(info.Receiver) {
	case 0:
		// receiverless reach (a lens): the reserved `$` sentinel receiver,
		// so `read ∘ print` round-trips ($.name parses back to a lens).
		b.WriteString("$")
	case 1:
		b.WriteString(w.canonReachToken(info.Receiver[0]))
	default:
		b.WriteString("(" + w.canonReachTokens(info.Receiver) + ")")
	}
	for _, seg := range info.Segments {
		if seg.Getr {
			b.WriteString("!.")
		} else {
			b.WriteString(".")
		}
		if seg.Computed {
			b.WriteString("(" + w.canonReachTokens(seg.KeyExpr) + ")")
		} else {
			b.WriteString(w.canonReachToken(seg.KeyLit))
		}
	}
	if IsQuoted(&v) {
		return "(codequote " + b.String() + ")"
	}
	return b.String()
}

// canonFnDefKey is a function's canon as a KEY — what deep equality
// compares two functions by, and the bucket `unique` files one under —
// rendered from depth, the level the caller's walk has reached. ok is false
// for a function whose body nests past MaxValueDepth: it has no key, and
// the marker a render gives for it must not be taken for one — two such
// functions would then read as the same function.
func canonFnDefKey(fd FnDefInfo, depth int) (key string, ok bool) {
	w := render{depthWalk{depth: depth}}
	key = w.canonFnDef(fd)
	return key, !w.over
}

// canonFnDef renders a function value's discriminating canonical form:
// its name plus the params / returns / body of each authored signature.
// Used only by CanonValue (the ordering / structural-compare surface),
// so unlike formatFnDef it must distinguish fns that String() renders
// identically. It never touches FnDefInfo.Registry or .Captured.
func (w *render) canonFnDef(fd FnDefInfo) string {
	// NO NAME (NUR031). Canon used to render `fn NAME[…]` keyed on the
	// binding the function happened to be reached through, so `def a (f/v)`
	// and `def b (f/v)` — two bindings of ONE function — canon'd
	// differently. That made canon name-DEPENDENT, which ADR-015 cannot
	// live with: a canon keyed on a name cannot round-trip, because
	// re-parsing it under a different binding yields a different rendering
	// of the same function.
	//
	// The anonymous fn literal is already valid source, re-parses to a
	// structurally identical function, and is name-independent by
	// construction rather than by a naming scheme. With the structural deq
	// below, `parse(canon(f/v)) deq f/v` holds.
	var b strings.Builder
	b.WriteString("fn [")
	sigs := fd.OwnSigs()
	for i := range sigs {
		if i > 0 {
			b.WriteByte(' ')
		}
		sig := &sigs[i]
		b.WriteByte('[')
		for j, p := range sig.Params {
			if j > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(p.Name)
			if p.Type != nil {
				b.WriteByte(':')
				b.WriteString(w.str(*p.Type))
			}
		}
		b.WriteString("][")
		for j, r := range sig.Returns {
			if j > 0 {
				b.WriteByte(' ')
			}
			if r != nil {
				b.WriteString(w.str(*r))
			}
		}
		b.WriteString("][")
		b.WriteString(w.canonValues(sig.Body()))
		b.WriteString("]")
	}
	b.WriteByte(']')
	return b.String()
}

// canonWordModifiers renders the `/`-suffix a WordInfo carries, or "" when
// it carries none (NUR059).
//
// Canon's contract is that its output re-parses to the same value, and
// these modifiers used to break it SILENTLY rather than loudly: a word
// with a modifier fell through to `Value.String`'s debug form, which
// spells every word `word(foo)` — so `foo/v` and `foo/2` both canon'd as
// `word(foo)` and the modifier was not merely mis-spelled but DROPPED.
// Re-parsing that canon yields a different program.
//
// The letters may be written in any order at the call site, so canon picks
// one CANONICAL order — digits, then f|s, then u, then r — and emits it
// consistently. `scanWordModifier` accepts that order, so the render
// re-parses; a stable order also keeps canon a usable sort key, which the
// total order relies on.
//
// `/q` is not here: a quoted word is an ATOM by the time it is a value
// (parseWord returns one before the modifier switch is reached), and the
// Atom arm already renders `name/q`.
func canonWordModifiers(w WordInfo) string {
	var b strings.Builder
	if w.ArgCount >= 0 {
		b.WriteString(strconv.FormatInt(w.ArgCount, 10))
	}
	switch {
	case w.ForceForward:
		b.WriteByte('f')
	case w.ForceStack:
		b.WriteByte('s')
	}
	if w.ForceUsurp {
		b.WriteByte('u')
	}
	if w.ForceVal {
		b.WriteByte('v')
	}
	if b.Len() == 0 {
		return ""
	}
	return "/" + b.String()
}

// canonSugar renders a sugar marker back to the surface syntax it came
// from (NUR059, NUR072). Without this the marker fell through to
// `Value.String`, so `[:Box<Integer>]` canon'd as
// `[:sugar(angle Box [word(Integer)])]` — a debug dump no parser accepts.
//
// The modifier kinds (usurp / stack-args / forward-args / force-arity) have
// no spelling of their own: on a word the `/`-suffix rides on the word
// (canonWordModifiers), and on a group the marker precedes the group in the
// stream and is spelled AFTER it by the sequence rule (canonSeqParts,
// `(1 2) /s`), so a marker rendered alone keeps the fallback. The lambda,
// mini and type-bound kinds spell their source (NUR072) — each re-parses to
// the marker it came from:
//
//   - `=>`, the lambda marker;
//   - `+name'src'` for a mini literal, in ONE canonical delimiter (the
//     lexer takes any, closed by the same character, so the one the user
//     wrote is not part of the value) with the lexer's escapes
//     (canonMiniSrc). An earlier attempt rendered `+m<src>`, which failed
//     because `<` is closed by `<`, not `>` — the delimiter was never the
//     problem, the pairing was;
//   - `name/t` for the type bound, whose Items hold the bound as the list
//     `[name/q]` the desugaring feeds `of` — rendering Items gave
//     `[w/q]/t`, which does not parse.
//
// A marker no source can produce (a mini source holding a newline, a bound
// that is not one quoted name) keeps the fallback.
func (w *render) canonSugar(info SugarInfo) (string, bool) {
	switch info.Kind {
	case SugarAngle:
		parts := make([]string, len(info.Items))
		for i, it := range info.Items {
			parts[i] = w.canonTypeTag(it)
		}
		return info.Name + "<" + strings.Join(parts, " ") + ">", true
	case SugarLambda:
		return "=>", true
	case SugarMini:
		if !miniNameSpellable(info.Name) || strings.ContainsAny(info.Src, "\n\r") {
			return "", false
		}
		return "+" + info.Name + "'" + canonMiniSrc(info.Src) + "'", true
	case SugarTypeBound:
		if len(info.Items) == 1 {
			if l, err := AsList(info.Items[0]); err == nil && !l.IsNil() && l.Len() == 1 && IsAtom(l.Get(0)) {
				name, _ := AsAtom(l.Get(0))
				return name + "/t", true
			}
		}
	}
	return "", false
}

// miniNameSpellable reports whether name lexes as a mini literal's kind — a
// lowercase letter, then lowercase letters, digits and `-`, the lexer's own
// rule.
func miniNameSpellable(name string) bool {
	if name == "" || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for i := 1; i < len(name); i++ {
		c := name[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

// canonMiniSrc spells a mini literal's source between the canonical `'`
// delimiter with the lexer's own escapes: `\'` for the delimiter, `\ ` and
// `\<tab>` for whitespace (a literal is one whitespace-free span), and `\\`
// for a backslash wherever the lexer would otherwise read an escape — before
// the delimiter, a backslash, a space or a tab, or at the end, where the
// closing delimiter follows. Every other backslash is raw on both sides, so a
// regex source keeps its escapes as written (`+re'\d+'`).
func canonMiniSrc(src string) string {
	var b strings.Builder
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch c {
		case '\'', ' ', '\t':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\\':
			if i+1 == len(src) || strings.IndexByte("'\\ \t", src[i+1]) >= 0 {
				b.WriteString(`\\`)
			} else {
				b.WriteByte('\\')
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
