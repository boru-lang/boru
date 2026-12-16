package modules

import (
	"strconv"
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/pure/go/formatter"
)

// boru:fmt is pure's, and its words are tested where it lives
// (pure/go/modules). These are formatters written in the whole language
// over its words — they bind names with def and render with canon — so
// they run on the whole language's registry.

// TestFmtDeclarativeFormatter proves the whole point of the rule vocabulary:
// a complete formatter written as a declarative boru rule table + a one-line
// apply driver, dispatching by Fmt.kind, recursing through Fmt.children, and
// laying the result out with the Fmt.render document algebra. The program
// formats a nested value {a:1 b:{c:2}}; the `b` entry's Map value recurses,
// so the nested `c` appears — end-to-end dispatch + recursion + layout.
//
// It runs via NewTop(reg).Run (no static pre-flight): the driver applies a
// fn fetched from the rule table, a dynamic dispatch.
func TestFmtDeclarativeFormatter(t *testing.T) {
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	reg.SetParseFunc(parser.Parse)
	InstallResolver(reg)

	const prog = `import "boru:fmt"
def fmtapply fn [nd:Any Any [nd (rules get (Fmt.kind nd)) apply]]
def rules {
  scalar: (nd:Any => (canon nd))
  entry:  (nd:Any => ({fmt:'concat' parts:[nd.key ':' (fmtapply nd.value)]}))
  map:    (nd:Any => ({fmt:'group' body:{fmt:'concat' parts:((Fmt.children nd) each [fmtapply])}}))
}
Fmt.render 72 (fmtapply {a:1 b:{c:2}})`

	values, perr := parser.Parse(prog)
	if perr != nil {
		t.Fatalf("parse: %v", perr)
	}
	stack, rerr := native.NewTop(reg).Run(values)
	if rerr != nil {
		t.Fatalf("run: %v", rerr)
	}
	if len(stack) != 1 {
		t.Fatalf("run: stack depth %d, want 1", len(stack))
	}
	got, cerr := stack[0].AsConcreteString()
	if cerr != nil {
		t.Fatalf("result not a concrete string: %v", cerr)
	}
	// Flat layout (fits 72): entries joined, the nested map recursed into.
	if want := "a:1b:c:2"; got != want {
		t.Errorf("declarative format = %q, want %q", got, want)
	}
}

// TestFmtTreeDeclarativeFormatter is the Phase-3 payoff: a formatter for boru
// SOURCE written as a declarative boru rule table over Fmt.tree, dispatching by
// Fmt.kind and recursing through `node.children`. For attachment-free
// statements (no `:`/`.`/`,` gluing) inline rendering is a plain space-join,
// so the declarative output equals the built-in Fmt.format byte-for-byte —
// proving the vocabulary reaches and formats real source, not just data.
func TestFmtTreeDeclarativeFormatter(t *testing.T) {
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	reg.SetParseFunc(parser.Parse)
	InstallResolver(reg)

	// The declarative source formatter, written entirely in boru over Fmt.tree:
	//   - `apply` dispatches a node to its rule via Fmt.kind;
	//   - `attaches` reproduces the emitter's token-adjacency rule (a comma /
	//     colon / dot / question glues to the previous token; a token after a
	//     colon / dot glues; a word ending in `.` glues its successor);
	//   - `sepfor` chooses "" (glue) or " " (space) between adjacent children;
	//   - `foldstep` folds the children into the inline string, threading the
	//     previous node so `sepfor` can consult it;
	//   - `rules` maps every node kind to its layout.
	// This is the emitter's inline layer expressed as boru data + a fold — it
	// reproduces Fmt.format byte-for-byte for every statement that fits on one
	// line (the wrapping strategies are the remaining, fork-gated piece).
	const rules = `import "boru:fmt"
def fmtapply fn [nd:Any Any [nd (rules get (Fmt.kind nd)) apply]]
def ends-dot fn [nd:Any Any [
  def t (nd.text)
  all [(eq (Fmt.kind nd) word/q) (gt 0 (size t)) (eq (slice ((size t) sub 1) (size t) t) ".")]
]]
def attaches fn [[cur:Any prev:Any] Any [
  def ck (Fmt.kind cur)
  def pk (Fmt.kind prev)
  any [(eq ck comma/q) (eq ck colon/q) (eq ck question/q) (eq ck dot/q)
       (eq pk colon/q) (eq pk dot/q) (ends-dot prev)]
]]
def sepfor fn [[elem:Any prev:Any] Any [
  if (eq prev none) [""] [if (attaches elem prev) [""] [" "]]
]]
def foldstep fn [[elem:Any accm:Any] Any [
  def news (join "" [accm.s (sepfor elem accm.p) (fmtapply elem)])
  {s:news p:elem}
]]
def inline fn [nd:Any Any [
  def r ({s:"" p:none} fold [foldstep] (nd.children))
  r.s
]]
def rules {
  root:(nd:Any => (inline nd)) word:(nd:Any => (nd.text)) string:(nd:Any => (nd.text))
  number:(nd:Any => (nd.text)) comment:(nd:Any => (nd.text)) comma:(nd:Any => (nd.text))
  colon:(nd:Any => (nd.text)) dot:(nd:Any => (nd.text)) question:(nd:Any => (nd.text))
  bang:(nd:Any => (nd.text)) pipe:(nd:Any => (nd.text)) semicolon:(nd:Any => (nd.text))
  list:(nd:Any => (join "" ["[" (inline nd) "]"])) map:(nd:Any => (join "" ["{" (inline nd) "}"]))
  paren:(nd:Any => (join "" ["(" (inline nd) ")"]))
}
`

	// Every case is a single statement that fits on one line, spanning the
	// attachment rule (colon / dot / question / word-dot), nesting, and
	// multi-param sigs; the declarative formatter reproduces Fmt.format exactly.
	cases := []string{
		"def x 1",
		"x:Integer",
		"m . k",
		"[1 2 3]",
		"(add 1 2)",
		"{a:1 b:2}",
		"x ? y",
		"a | b",
		"[1 [2 3] 4]",
		"foo.bar",
		"input.(baz)",
		"(f (g 1) 2)",
		"x:Integer y:String",
	}
	for _, src := range cases {
		prog := rules + "fmtapply (Fmt.tree " + strconv.Quote(src) + ")"
		values, perr := parser.Parse(prog)
		if perr != nil {
			t.Fatalf("parse %q: %v", src, perr)
		}
		stack, rerr := native.NewTop(reg).Run(values)
		if rerr != nil {
			t.Fatalf("run %q: %v", src, rerr)
		}
		if len(stack) != 1 {
			t.Fatalf("%q: stack depth %d, want 1", src, len(stack))
		}
		got, cerr := stack[0].AsConcreteString()
		if cerr != nil {
			t.Fatalf("%q: result not a concrete string: %v", src, cerr)
		}
		// The built-in emitter is the oracle. Attachment-free statements fit
		// on one line, so Format has no trailing-newline-only differences
		// beyond the final "\n" the declarative single-node render omits.
		want := formatter.Format(src)
		if want[len(want)-1] == '\n' {
			want = want[:len(want)-1]
		}
		if got != want {
			t.Errorf("declarative source format of %q = %q, want %q", src, got, want)
		}
	}
}
