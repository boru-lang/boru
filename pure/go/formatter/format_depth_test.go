package formatter

import (
	"math"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

// The formatter bounds its work (NUR535). Source nested past MaxNesting is
// left as written, and so is source whose layout would build more text than
// its budget. The passes that canonicalise the tree take any depth. The
// pruning that keeps a layout's cost down changes no byte of its output.

// nest is source nested depth levels deep: open depth times, then leaf, then
// close depth times.
func nest(open, leaf, close string, depth int) string {
	return strings.Repeat(open, depth) + leaf + strings.Repeat(close, depth)
}

// nestShapes are the three containers the emitter descends through.
var nestShapes = []struct{ name, open, leaf, close string }{
	{"list", "[", "x", "]"},
	{"map", "{a:", "1", "}"},
	{"paren", "(f ", "x", ")"},
}

// allocated is the bytes the process allocates while f runs.
func allocated(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// withMaxStack runs f with each goroutine's stack limited to n bytes. A walk
// that recursed past the limit would end the process, which is the failure
// these tests exist to catch.
func withMaxStack(n int, f func()) {
	old := debug.SetMaxStack(n)
	defer debug.SetMaxStack(old)
	f()
}

// laidOut is src canonicalised and laid out under ru with no budget, so
// nothing is abandoned, and the renderer that laid it out.
func laidOut(src string, ru Rules) (string, *renderer) {
	tree := DefaultParse(src)
	canonicaliseTree(tree)
	r := newRenderer(ru)
	r.budget = math.MaxInt
	return r.emitRoot(tree, 0), r
}

// Source nested a level past MaxNesting is left as written by every entry
// point, whatever the container. The embedders leave its block as written
// and still format the others.
func TestFormatLeavesSourcePastMaxNesting(t *testing.T) {
	narrow := DefaultRules()
	narrow.Width = 20
	for _, sh := range nestShapes {
		src := nest(sh.open, sh.leaf, sh.close, MaxNesting+1)
		tree := ParseTree(src)
		if nestsWithin(tree, MaxNesting) || !nestsWithin(tree, MaxNesting+1) {
			t.Fatalf("%s: the tree is not nested exactly %d levels", sh.name, MaxNesting+1)
		}
		if got := Format(src); got != src {
			t.Errorf("%s: Format changed source nested %d levels", sh.name, MaxNesting+1)
		}
		if got := FormatWith(src, HandParse); got != src {
			t.Errorf("%s: FormatWith(HandParse) changed source nested %d levels", sh.name, MaxNesting+1)
		}
		if got := FormatRules(src, narrow); got != src {
			t.Errorf("%s: FormatRules changed source nested %d levels", sh.name, MaxNesting+1)
		}

		md := "```boru\n" + src + "\n```\n\n```boru\ndef  y  2\n```\n"
		if got, want := FormatMarkdown(md), "```boru\n"+src+"\n```\n\n```boru\ndef y 2\n```\n"; got != want {
			t.Errorf("%s: FormatMarkdown: the deep block is not as written, or the other not formatted", sh.name)
		}
		html := markerOpen + "\n" + src + "\n" + markerClose + "\n<p>x</p>\n" + markerOpen + "\ndef  z   3\n" + markerClose + "\n"
		want := markerOpen + "\n" + src + "\n" + markerClose + "\n<p>x</p>\n" + markerOpen + "\ndef z 3\n" + markerClose + "\n"
		if got := FormatHTML(html); got != want {
			t.Errorf("%s: FormatHTML: the deep region is not as written, or the other not formatted", sh.name)
		}
	}
}

// At MaxNesting the emitter descends every level, on a bounded stack: it
// needs between 8 and 16 MB at 10,000 levels, so 32 MB leaves room. A layout
// that deep builds text growing as the cube of the depth, so the budget
// leaves these shapes as written, at a bounded cost. Given the room, the
// emitter lays the list chain out to its last level.
func TestFormatAtMaxNesting(t *testing.T) {
	if testing.Short() {
		t.Skip("allocates a few hundred MB; skipped under -short (race lane)")
	}
	withMaxStack(32<<20, func() {
		for _, sh := range nestShapes {
			src := nest(sh.open, sh.leaf, sh.close, MaxNesting)
			if !nestsWithin(ParseTree(src), MaxNesting) {
				t.Fatalf("%s: the tree is nested past %d levels", sh.name, MaxNesting)
			}
			var out string
			if n := allocated(func() { out = Format(src) }); n > 1<<30 {
				t.Errorf("%s: formatting %d levels allocated %d MB, want under 1 GiB",
					sh.name, MaxNesting, n>>20)
			}
			if out != src {
				t.Errorf("%s: the layout of %d levels is over its budget, but the source was not left as written",
					sh.name, MaxNesting)
			}
		}

		wide := DefaultRules()
		wide.Width = 1 << 30
		src := nest("[", "", "]", MaxNesting)
		if got, _ := laidOut(src, wide); got != src+"\n" {
			t.Errorf("the list chain %d levels deep laid out as %d bytes, want it on one line",
				MaxNesting, len(got))
		}
	})
}

// nestsWithin counts the levels of containers, and of any other node that
// has children, and stops at the first path past the limit.
func TestNestsWithin(t *testing.T) {
	word := func(s string) *Node { return &Node{Kind: NdWord, Text: s} }
	node := func(k NodeKind, kids ...*Node) *Node { return &Node{Kind: k, Children: kids} }
	root := func(kids ...*Node) *Node { return node(NdRoot, kids...) }

	cases := []struct {
		name  string
		tree  *Node
		depth int // the deepest path, in levels
	}{
		{"an empty root", root(), 0},
		{"words alone", root(word("a"), word("b")), 0},
		{"one list", root(node(NdList, word("a"))), 1},
		{"empty containers count", root(node(NdList, node(NdMap, node(NdParen)))), 3},
		{"a word with children counts", root(node(NdWord, word("a"))), 1},
		{"the deepest sibling decides", root(
			node(NdList, word("a")),
			node(NdMap, node(NdList, node(NdParen, word("b")))),
			node(NdParen),
		), 3},
	}
	for _, c := range cases {
		if !nestsWithin(c.tree, c.depth) {
			t.Errorf("%s: not within %d levels, want within", c.name, c.depth)
		}
		if c.depth > 0 && nestsWithin(c.tree, c.depth-1) {
			t.Errorf("%s: within %d levels, want past them", c.name, c.depth-1)
		}
	}

	// A cyclic tree has no bottom: it reads as too deep, and the walk ends.
	cycle := node(NdList)
	cycle.Children = []*Node{cycle}
	if nestsWithin(root(cycle), MaxNesting) {
		t.Error("a cyclic tree reads as within MaxNesting")
	}
}

// A Parse that builds a cyclic tree (a faulty custom front end) leaves the
// source as written, where the canonicalising passes would have looped.
func TestFormatLeavesACyclicTreeAsWritten(t *testing.T) {
	cyclic := func(string) *Node {
		n := &Node{Kind: NdList}
		n.Children = []*Node{n}
		return &Node{Kind: NdRoot, Children: []*Node{n}}
	}
	if got := FormatWith("[x]", cyclic); got != "[x]" {
		t.Errorf("got %q, want the source as written", got)
	}
}

// The canonicalising passes hold no Go frame per level. Under a 4 MB stack,
// which main's recursive passes overflowed 30,000 levels down, ParseTree
// canonicalises source 100,000 levels deep down to the bottom. Format and
// the hand-written front end leave it as written.
func TestTreePassesTakeAnyDepth(t *testing.T) {
	const depth = 100000
	src := nest("[", "def f fn [[x:integer] [integer] [x]] integer end x", "]", depth)
	withMaxStack(4<<20, func() {
		n := ParseTree(src)
		for level := 0; level < depth; level++ {
			kids := nonTrivial(n.Children)
			if len(kids) != 1 || kids[0].Kind != NdList {
				t.Fatalf("level %d holds %d nodes, want the one list", level, len(kids))
			}
			n = kids[0]
		}
		// Capitalised, elided and respelled, as at the top level.
		got := newRenderer(DefaultRules()).renderInline(nonTrivial(n.Children), 0)
		if want := "def f fn x:Integer Integer [x] Integer ; x"; got != want {
			t.Errorf("the bottom canonicalised to %q, want %q", got, want)
		}
		if Format(src) != src {
			t.Error("Format changed source nested past MaxNesting")
		}
		if FormatWith(src, HandParse) != src {
			t.Error("FormatWith(HandParse) changed source nested past MaxNesting")
		}
	})
}

// floorSources exercise every node kind, the map entry forms, comments and
// the fn layouts.
var floorSources = []string{
	"def x 1\n",
	"[alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima]\n",
	"def m {a:1 b:[1 2 3] c:{d:(f x y)} e?:2 g? h/v 'k k':3}\n",
	"{a:1 # note\n b:2}\n",
	"{,}\n",
	"{:Integer}\n",
	"(f x # why\n y)\n",
	"[a # one\n b c]\n",
	"def f fn [[x:integer] [integer] [x mul 2]]\n",
	"def g fn [[a:Integer] [Integer] [a] [b:String] [String] [b]]\n",
	"def h fn [[x:Integer] [Integer] [x mul 2 add 1 sub 3 mul 7 add 100 sub 2 mul 3 add 4 sub 5 mul 6]]\n",
	"a, b; c\n",
	"x.y opts!.table m dot k | f ?\n",
	"'a string with spaces' \"another one\" `tmpl ${x}`\n",
	"if (x gt 999) [[some-fairly-long-word-here x \"a string literal to consume width\"]] [[]]\n",
	"# a comment alone\n",
	"def n 1 end n integer\n",
	deeplyNested(4),
}

// floorRules are rule tables that change every input to the layout: width,
// indent, glyphs (empty ones and ones holding spaces), attachment and the
// strategies.
func floorRules() map[string]Rules {
	d := DefaultRules()
	rs := map[string]Rules{"default": d}

	w20 := d
	w20.Width = 20
	rs["width 20"] = w20

	w0 := d
	w0.Width = 0
	rs["width 0"] = w0

	i0 := d
	i0.Indent = 0
	i0.Width = 30
	rs["indent 0"] = i0

	empty := d
	empty.ListOpen, empty.ListClose, empty.MapOpen, empty.MapClose, empty.ParenOpen, empty.ParenClose = "", "", "", "", "", ""
	empty.Glyphs = map[NodeKind]string{}
	empty.Width = 30
	rs["empty glyphs"] = empty

	spaced := d
	spaced.ListOpen, spaced.ListClose = " [ ", " ] "
	spaced.Width = 30
	rs["spaced glyphs"] = spaced

	loose := d
	loose.AttachPrev, loose.AttachNext, loose.AttachDotSuffix = nil, nil, false
	loose.Width = 25
	rs["no attachment"] = loose

	rev := d
	rev.Strategies = []string{"wrap", "trailing-container", "fn", "trailing-comment", "inline", "comment-only"}
	rs["reversed strategies"] = rev

	none := d
	none.Strategies = nil
	none.Width = 25
	rs["no strategies"] = none
	return rs
}

// minLen is a floor under every rendering of a node, which is what lets a
// template skip a one-line attempt whose floor overflows without changing a
// byte of the output. It is exact: the bytes of a rendering that are not
// spaces or newlines are the node's minLen, in every layout, at every
// indent, under every rule table.
func TestMinLenFloorsEveryRendering(t *testing.T) {
	for name, ru := range floorRules() {
		for _, src := range floorSources {
			tree := DefaultParse(src)
			canonicaliseTree(tree)
			r := newRenderer(ru)
			stack := []*Node{tree}
			for len(stack) > 0 {
				n := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				for _, c := range n.Children {
					stack = append(stack, c)
					if c.Kind == NdNewline {
						continue // never laid out: nonTrivial drops it
					}
					for _, indent := range []int{0, 3, 40, 100} {
						out := r.emitNode(c, indent)
						if got := solidLen(out); got != r.minLen(c) {
							t.Errorf("%s, %q: a %s at indent %d renders %d solid bytes, minLen %d: %q",
								name, src, NodeKindName(c.Kind), indent, got, r.minLen(c), out)
						}
					}
				}
			}
		}
	}
}

// solidLen counts what no layout adds or drops: not spaces, not newlines.
func TestSolidLen(t *testing.T) {
	for s, want := range map[string]int{"": 0, "ab": 2, " a b ": 2, "a\n b": 2, " \n ": 0} {
		if got := solidLen(s); got != want {
			t.Errorf("solidLen(%q) = %d, want %d", s, got, want)
		}
	}
}

// The memo keeps only the renders that could fit on their line. A node that
// cannot is rendered afresh each time it is asked for, and the same way.
func TestMemoKeepsOnlyRendersThatMayFit(t *testing.T) {
	narrow := DefaultRules()
	narrow.Width = 20
	for _, ru := range []Rules{DefaultRules(), narrow} {
		memoised := 0
		for _, src := range floorSources {
			_, r := laidOut(src, ru)
			memoised += len(r.memo)
			for k := range r.memo {
				if !r.mayFit(k.n, k.indent) {
					t.Errorf("width %d, %q: a %s at indent %d that cannot fit was memoised",
						ru.Width, src, NodeKindName(k.n.Kind), k.indent)
				}
			}
		}
		if memoised == 0 {
			t.Errorf("width %d: nothing was memoised", ru.Width)
		}
	}

	r := newRenderer(narrow)
	list := nonTrivial(DefaultParse("[alpha bravo charlie delta echo]").Children)[0]
	first := r.emitNode(list, 0)
	if _, kept := r.memo[emitKey{n: list, indent: 0}]; kept {
		t.Error("a list that cannot fit in 20 columns was memoised")
	}
	if again := r.emitNode(list, 0); again != first {
		t.Errorf("rendered afresh, the list changed: %q, then %q", first, again)
	}
	word := nonTrivial(list.Children)[0]
	r.emitNode(word, 0)
	if _, kept := r.memo[emitKey{n: word, indent: 0}]; !kept {
		t.Error("a word that fits was not memoised")
	}
}

// charge counts text against the budget until the layout is over it, and
// then nothing more.
func TestLayoutBudgetCharge(t *testing.T) {
	r := newRenderer(DefaultRules())
	r.budget = 10
	if !r.charge(4) || !r.charge(6) {
		t.Fatal("charging up to the budget went over it")
	}
	if r.charge(1) || !r.over {
		t.Fatal("charging past the budget stayed within it")
	}
	if r.charge(0) || r.spent != 11 {
		t.Errorf("after the layout is over: charge reports within, or spent moved to %d", r.spent)
	}
}

// spaces pads a line and charges the padding, clamped as pad clamps it; over
// budget it is empty.
func TestLayoutBudgetSpaces(t *testing.T) {
	r := newRenderer(DefaultRules())
	r.budget = maxPad + 3
	if got := r.spaces(-5); got != "" || r.spent != 0 {
		t.Errorf("spaces(-5) = %q, spent %d; want empty and nothing charged", got, r.spent)
	}
	if got := r.spaces(maxPad + 100); len(got) != maxPad || r.spent != maxPad {
		t.Errorf("an absurd pad gave %d spaces, spent %d; want both clamped to %d", len(got), r.spent, maxPad)
	}
	if got := r.spaces(3); got != "   " {
		t.Errorf("spaces(3) within the budget = %q", got)
	}
	if got := r.spaces(1); got != "" || !r.over {
		t.Errorf("spaces past the budget = %q, over %v; want empty and over", got, r.over)
	}
}

// Once a layout is over its budget every render is empty, nothing more is
// memoised, and the render that crossed the budget is dropped.
func TestLayoutBudgetAbandonsTheLayout(t *testing.T) {
	ru := DefaultRules()
	ru.Width = 20
	list := nonTrivial(DefaultParse("[alpha bravo charlie delta echo]").Children)[0]
	stmt := nonTrivial(DefaultParse("alpha bravo charlie delta echo foxtrot").Children)

	r := newRenderer(ru)
	r.budget = 5
	if got := r.emitNode(list, 0); got != "" || !r.over {
		t.Errorf("a render that crossed the budget gave %q, over %v; want it dropped", got, r.over)
	}
	memoised := len(r.memo)
	if got := r.emitNode(nonTrivial(list.Children)[0], 0); got != "" || len(r.memo) != memoised {
		t.Errorf("over budget: a word rendered %q, memo %d → %d; want nothing", got, memoised, len(r.memo))
	}
	if got := r.wrapStatement(stmt, 0); got != "" {
		t.Errorf("over budget: a wrapped statement gave %q", got)
	}

	// The budget a format runs under: a hostile table padding every line to
	// maxPad would build 120 MB of text for these 232 bytes, so they are left
	// as written; a few bytes are laid out under the same table.
	hostile := DefaultRules()
	hostile.Indent, hostile.Width = 4096, 1
	src := nest("[", strings.Repeat("a ", 100), "]", 16)
	if testing.Short() {
		return
	}
	var out string
	if n := allocated(func() { out = FormatRules(src, hostile) }); n > 1<<30 {
		t.Errorf("the hostile table allocated %d MB, want under 1 GiB", n>>20)
	}
	if out != src {
		t.Errorf("a layout over its budget gave %d bytes, want the source as written", len(out))
	}
	if got := FormatRules("[a b]", hostile); len(got) != 16391 {
		t.Errorf("the hostile table laid [a b] out in %d bytes, want 16391", len(got))
	}
}

// A layout's cost stays bounded as the nesting deepens: these shapes, which
// main laid out in 929 MB and 1,094 MB, take a few MB. The text a layout
// builds stays within a few hundred bytes per source byte even for a
// statement nested 14 deep.
func TestFormatNestingCostIsBounded(t *testing.T) {
	if testing.Short() {
		t.Skip("allocation assertion; skipped under -short (race lane)")
	}
	for _, c := range []struct {
		name string
		src  string
	}{
		{"128 lists", nest("[", "", "]", 128)},
		{"deeplyNested(32)", deeplyNested(32)},
	} {
		var out string
		if n := allocated(func() { out = Format(c.src) }); n > 64<<20 {
			t.Errorf("%s: allocated %d MB, want under 64 MB", c.name, n>>20)
		}
		if out == c.src {
			t.Errorf("%s: left as written, want it laid out", c.name)
		}
	}

	src := deeplyNested(14)
	if _, r := laidOut(src, DefaultRules()); r.spent > 500*len(src) {
		t.Errorf("deeplyNested(14) built %d bytes of text for %d of source", r.spent, len(src))
	}
}
