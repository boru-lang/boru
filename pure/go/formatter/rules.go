package formatter

import (
	"strings"
	"sync"
)

// Rules is the declarative layout rule table the formatter interprets — the
// stylesheet of the XSLT-style split the design settled on
// (design/legacy/fmt-module-and-xslt.0.ignore, Phase 3): the RULES are data (this
// table, exposed to boru as `Fmt.rules` and consumed by `Fmt.format-with`),
// and the emitter is the generic PROCESSOR that interprets them, exactly as
// an XSLT processor interprets templates. Every layout decision the
// formatter makes — where whitespace goes, what glues to what, how overflow
// wraps — reads from this table; none is hardcoded in the walk. DefaultRules
// reproduces the canonical boru style byte-for-byte.
//
// Whitespace is owned BY the rules, not by an output algebra: attach classes
// say which tokens glue (no space), Indent says how container bodies and
// continuations shift, Width drives the fit checks, and Strategies names the
// overflow templates in the order they are tried. That is how the XSLT-style
// algorithm reproduces the exact current output — templates emit text,
// including its whitespace.
type Rules struct {
	// Width is the maximum line width; layout templates try to fit within
	// it and wrap when they cannot.
	Width int

	// Indent is the indentation step for container bodies, fn bodies, and
	// wrap continuations.
	Indent int

	// StmtStartWords are the words that open a new logical group inside a
	// multi-line list or fn body — each group starts a fresh line.
	StmtStartWords []string

	// FnWord is the function-definition trigger: a statement ending with
	// `<FnWord> [wrapper]` is eligible for the fn layout template.
	FnWord string

	// AttachPrev lists node kinds that glue to the PREVIOUS token (no space
	// before them): by default comma, colon, question, dot.
	AttachPrev []NodeKind

	// AttachNext lists node kinds the FOLLOWING token glues to (no space
	// after them): by default colon and dot.
	AttachNext []NodeKind

	// AttachDotSuffix glues the next token to a word ending in `.`
	// (`input.(foo)` stays solid).
	AttachDotSuffix bool

	// Container brackets — the COMPILED form of the container templates
	// (`list:['[' apply/q ']']` etc. in the stylesheet's `templates`
	// section): the literals before the recursion op become Open, the
	// literals after it become Close.
	ListOpen, ListClose   string
	MapOpen, MapClose     string
	ParenOpen, ParenClose string

	// Glyphs is the compiled form of the punctuation templates
	// (`comma:[',']` etc.): the literal each punctuation kind emits. A
	// missing kind emits nothing.
	Glyphs map[NodeKind]string

	// Strategies is the ordered list of statement layout templates tried
	// for an overflowing statement. Known names (see StrategyNames):
	//
	//	comment-only      — a lone comment renders as itself
	//	inline            — keep the statement on one line when it fits
	//	trailing-comment  — a statement ending in a line comment stays on
	//	                    one line even when it overflows (the comment
	//	                    annotates the whole statement)
	//	fn                — the fn-definition multi-line template
	//	trailing-container— a trailing map/list opens on the header line
	//	wrap              — greedy fill-wrap with a hanging continuation
	//
	// An unknown name is inert (skipped). If no strategy claims the
	// statement it stays inline regardless of width.
	Strategies []string
}

// The canonical rule table is NOT defined here: it is EXPRESSED IN boru in
// fmt-rules.boru (the stylesheet, embedded and parsed at first use — see
// rules_boru.go::DefaultRules). This Go struct is the stylesheet's compiled
// form; the processor below interprets whichever table it is given.

// StrategyNames lists the statement layout templates the processor knows,
// in the canonical order. `Fmt.format-with` validates a rule table's
// `strategies` entries against this set.
func StrategyNames() []string {
	return []string{
		"comment-only", "inline", "trailing-comment",
		"fn", "trailing-container", "wrap",
	}
}

// KindByName resolves a node-kind dispatch name (the NodeKindName
// vocabulary: `word`, `list`, `comma`, …) back to its NodeKind. It is the
// boundary a data-expressed rule table (attach classes keyed by kind name)
// crosses into the processor.
func KindByName(name string) (NodeKind, bool) {
	for k := NdRoot; k <= NdNewline; k++ {
		if NodeKindName(k) == name {
			return k, true
		}
	}
	return 0, false
}

// renderer is the compiled form of a Rules table: the lookup sets the
// processor consults on every node. Built once per FormatRules call.
type renderer struct {
	ru         Rules
	stmtStart  map[string]bool
	attachPrev map[NodeKind]bool
	attachNext map[NodeKind]bool
	// memo caches emitNode by (node, indent). Rendering is a pure function
	// of that pair — the rules are fixed once the renderer is built, and the
	// node tree is not mutated after parsing — and caching it is what keeps
	// a layout from rendering a level once for every attempt above it. See
	// emitNode for why it is load-bearing rather than an optimisation, and
	// for the renders it does not keep.
	memo map[emitKey]string
	// mins caches minLen by node.
	mins map[*Node]int
	// spent is the text this layout has built so far: every node's render
	// and every line's padding (charge). Past budget the layout is over: it
	// builds nothing more, and FormatRulesWith returns the source as written.
	spent, budget int
	over          bool
}

// emitKey identifies one memoised render: a node laid out at one indent.
// The indent is part of the key because a container's broken form embeds
// its own indentation.
type emitKey struct {
	n      *Node
	indent int
}

// glyph returns the punctuation template's compiled literal for kind — the
// text the kind emits. A kind absent from the table emits nothing (total on
// a zero-value Rules).
func (r *renderer) glyph(k NodeKind) string {
	return r.ru.Glyphs[k]
}

func newRenderer(ru Rules) *renderer {
	r := &renderer{
		ru:         ru,
		stmtStart:  map[string]bool{},
		attachPrev: map[NodeKind]bool{},
		attachNext: map[NodeKind]bool{},
		memo:       map[emitKey]string{},
		mins:       map[*Node]int{},
		budget:     layoutAllowance,
	}
	for _, w := range ru.StmtStartWords {
		r.stmtStart[w] = true
	}
	for _, k := range ru.AttachPrev {
		r.attachPrev[k] = true
	}
	for _, k := range ru.AttachNext {
		r.attachNext[k] = true
	}
	return r
}

// charge counts n bytes of text built against the layout's budget, and
// reports whether the layout is still within it.
func (r *renderer) charge(n int) bool {
	if !r.over {
		r.spent += n
		r.over = r.spent > r.budget
	}
	return !r.over
}

// spaces is the padding for a line indented n columns, charged to the
// layout's budget: once the layout is over budget it is empty. Every line
// the emitter builds is padded through here, a line at a time, so a rule
// table whose indent is huge spends the budget on its padding instead of
// building it without end.
func (r *renderer) spaces(n int) string {
	if !r.charge(padLen(n)) {
		return ""
	}
	return pad(n)
}

// The layout budget: a layout may build layoutPerByte bytes of text for
// each byte of its source, and layoutAllowance besides. A layout that would
// build more is abandoned, and FormatRulesWith returns the source as
// written.
//
// A layout builds far more text than it emits. Each level of a broken
// layout copies the text of the levels below it, so a nest n levels deep
// builds text growing as n³; and a rule table with a huge indent pads each
// line with up to maxPad spaces. The budget bounds that work by the size of
// the source, and what a format allocates stays within a few times the
// budget. The files of this repository build 2.5 bytes of text per source
// byte on average, and 8 at most (kg/validate.boru).
const (
	layoutPerByte   = 64
	layoutAllowance = 64 << 20
)

// maxPad caps a single padding run. Indentation deeper than this is
// nonsensical for source layout; the cap keeps a hostile rule table (a
// huge Indent reaching pad via Fmt.format-with) from forcing an absurd
// allocation. The boru boundary additionally range-validates width/indent.
const maxPad = 1 << 16

// blanksRun holds the longest padding run, built on the first pad.
//
//puritygate:cache the run is maxPad spaces whenever it is built
var blanksRun struct {
	once sync.Once
	run  string
}

// blanks is the longest padding run; every pad is a prefix of it. It is
// built on the first pad, not at init: a host that imports the package and
// never formats — one that offers other modules of pure/go/modules —
// builds nothing for it.
func blanks() string {
	blanksRun.once.Do(func() { blanksRun.run = strings.Repeat(" ", maxPad) })
	return blanksRun.run
}

// pad returns n spaces, clamping a negative n to zero and an absurd n to
// maxPad, so no rule table — hostile, zero-value, or buggy — can panic
// the processor or force an unbounded allocation. It slices one shared run
// of spaces (blanks), so a pad costs no allocation of its own.
func pad(n int) string {
	return blanks()[:padLen(n)]
}

// padLen is the length of pad(n).
func padLen(n int) int {
	return min(max(n, 0), maxPad)
}
