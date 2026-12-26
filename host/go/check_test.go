package host_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// checked is an engine that checks what it evaluates, with two words of
// the host's: `fire`, which gives nothing back, and `fetch`, which gives a
// string. calls records each call a handler receives, and whether it was
// part of a static check.
func checked(t *testing.T) (e *host.Engine, calls *[]string) {
	t.Helper()
	calls = new([]string)
	record := func(c *host.Call) {
		entry := c.Name()
		if c.Modelled() {
			entry += " (modelled)"
		}
		*calls = append(*calls, entry)
	}
	e = engine(t, host.Options{Check: true})
	must(t, e.Command("fire", host.Args(core.TString), func(c *host.Call) error {
		record(c)
		return nil
	}))
	must(t, e.Command("fetch", host.Args(core.TString).Returns(core.TString), func(c *host.Call) error {
		record(c)
		c.Return(core.NewString("fetched"))
		return nil
	}))
	must(t, e.Command("fail", host.Args(), func(*host.Call) error {
		return errors.New("failed while running")
	}))
	return e, calls
}

// A source the check refuses does not run: no word of it is called, and
// the error is the check's first, at its place in the source.
func TestCheckRefusesBeforeRunning(t *testing.T) {
	e, calls := checked(t)
	be := fails(t, e, `fire "now"  nosuch 1`)
	if be.Code != "undefined_word" || be.Row != 1 || be.Col != 13 {
		t.Errorf("refusal: [%s] at %d:%d, want undefined_word at 1:13", be.Code, be.Row, be.Col)
	}
	if !errors.Is(be, host.ErrRefused) {
		t.Error("the refusal is not marked ErrRefused")
	}
	if !strings.Contains(be.Error(), "^^^^^^ undefined word: nosuch") ||
		!strings.Contains(be.Error(), "= note: the static check refused the program; nothing was run") {
		t.Errorf("report:\n%s", be.Error())
	}
	if len(*calls) != 0 {
		t.Errorf("the refused program ran: %v", *calls)
	}
	if got := codes(e.Diagnostics()); got != "error:undefined_word" {
		t.Errorf("Diagnostics: %s", got)
	}

	// An error raised while running is not a refusal.
	be = fails(t, e, `fail`)
	if be.Code != "host_error" || errors.Is(be, host.ErrRefused) {
		t.Errorf("a runtime error: %v", be)
	}

	// And a source the check passes runs.
	if got := eval(t, e, `fire "now"  fetch "it"`); got != `'fetched'` || strings.Join(*calls, ",") != "fire,fetch" {
		t.Errorf("got %s after calls %v", got, *calls)
	}
}

func TestCheckCountsItsErrors(t *testing.T) {
	e, _ := checked(t)
	be := fails(t, e, `nosuch 1  fetch 2`)
	if be.Code != "undefined_word" {
		t.Errorf("first error: %s, want undefined_word", be.Code)
	}
	if want := "= note: the static check found 2 errors, of which this is the first; nothing was run"; !strings.Contains(be.Error(), want) {
		t.Errorf("report:\n%s\nwant the line %q", be.Error(), want)
	}
	if got := codes(e.Diagnostics()); got != "error:undefined_word error:no_signature" {
		t.Errorf("Diagnostics: %s", got)
	}
}

// A warning does not refuse a source: the program runs, and the host can
// read what the check said.
func TestCheckWarningsDoNotRefuse(t *testing.T) {
	e, _ := checked(t)
	if got := eval(t, e, `def spare 5  1`); got != "1" {
		t.Errorf("got %s", got)
	}
	if got := codes(e.Diagnostics()); got != "warning:unused_def" {
		t.Errorf("Diagnostics: %s", got)
	}
}

// What one source defines, the check of the next knows: the check's
// registry follows the program's.
func TestCheckFollowsWhatWasEvaluated(t *testing.T) {
	e, _ := checked(t)
	eval(t, e, `def x 1`)
	if got := eval(t, e, `x add 2`); got != "3" {
		t.Errorf("x add 2 = %s", got)
	}
	eval(t, e, `def twice fn [[n:Integer] [Integer] [n mul 2]]`)
	if got := eval(t, e, `twice 21`); got != "42" {
		t.Errorf("twice 21 = %s", got)
	}
	if be := fails(t, e, `twice "s"`); be.Code != "no_signature" || !errors.Is(be, host.ErrRefused) {
		t.Errorf("a call the definition does not take: %v", be)
	}
	eval(t, e, `import module [export "M" {x: 40}]`)
	if got := eval(t, e, `M.x add 2`); got != "42" {
		t.Errorf("M.x add 2 = %s", got)
	}
}

// A source the check refused never ran, so nothing it defined is known to
// the next check either.
func TestARefusedSourceLeavesNothingBehind(t *testing.T) {
	e, _ := checked(t)
	fails(t, e, `def y 1  nosuch`)
	if be := fails(t, e, `y`); be.Code != "undefined_word" || !errors.Is(be, host.ErrRefused) {
		t.Errorf("y after a refused definition of it: %v", be)
	}
}

// A type a refused source defined is gone with the source: its name is
// free for the source that defines it next. (Putting the definitions back
// without the types left the name taken, and refused the corrected source
// with "conflicts with an existing type name".)
func TestARefusedSourceLeavesNoTypeBehind(t *testing.T) {
	const types = `def Color (enum [ red green blue ])  def Pt (refine Record [ { x:Integer } { y:Integer } ])  def Uid Integer`
	e, _ := checked(t)
	if be := fails(t, e, types+`  nosuch`); !errors.Is(be, host.ErrRefused) {
		t.Fatalf("the source with an error in it: %v", be)
	}
	eval(t, e, types)
	if got := eval(t, e, `(make Uid 7) is Uid`); got != "true" {
		t.Errorf("a value of the type: %s", got)
	}

	// Nor does a check alone keep a type: the same source checks the same
	// way each time, and then runs.
	e, _ = checked(t)
	for range 3 {
		if diags, err := e.Check(context.Background(), types); err != nil || len(diags) != 0 {
			t.Fatalf("Check: %s / %v", codes(diags), err)
		}
	}
	eval(t, e, types)
}

// A value of a type a program defined can be bound back in: the check
// knows it as the program does.
func TestCheckKnowsABoundValueOfAProgramsType(t *testing.T) {
	e, _ := checked(t)
	eval(t, e, `def Uid Integer  def Pt (refine Record [ { x:Integer } { y:Integer } ])`)
	out, err := e.Eval(context.Background(), `make Uid 7`)
	if err != nil || len(out) != 1 {
		t.Fatalf("make Uid 7: %s / %v", render(out), err)
	}
	must(t, e.Bind("id", out[0]))
	if got := eval(t, e, `def f fn [[u:Uid] [Integer] [1]]  f id`); got != "1" {
		t.Errorf("f id = %s", got)
	}
	if be := fails(t, e, `def g fn [[p:Pt] [Integer] [1]]  g id`); !errors.Is(be, host.ErrRefused) {
		t.Errorf("g id: %v", be)
	}
}

// Data the host binds is known to the check as it is: none, the kernel's
// scalars and types, and lists and maps of them, typed or not, however
// deep. So the check refuses a program by what the data holds, before any
// of it runs.
func TestCheckKnowsBoundDataAsItIs(t *testing.T) {
	e, _ := checked(t)
	inner := core.NewOrderedMap()
	inner.Set("id", core.NewInteger(7))
	inner.Set("tags", core.NewList([]core.Value{core.NewString("a"), core.NewNone()}))
	cfg := core.NewOrderedMap()
	cfg.Set("name", core.NewString("x"))
	cfg.Set("age", core.NewInteger(3))
	cfg.Set("ratio", core.NewFloat(1.5))
	cfg.Set("on", core.NewBoolean(true))
	cfg.Set("items", core.NewList([]core.Value{core.NewMap(inner)}))
	// Bound before the first check and after it: the check's registry is
	// built at the first, with what was bound by then.
	must(t, e.Bind("cfg", core.NewMap(cfg)))
	eval(t, e, `def text fn [[s:String] [String] [s]]  def whole fn [[n:Integer] [Integer] [n]]`)
	whole := core.NewTypeLiteral(core.TInteger)
	must(t, e.Bind("kind", whole))
	must(t, e.Bind("ints", core.NewTypedListWithElements(whole, []core.Value{core.NewInteger(1), core.NewInteger(2)})))
	must(t, e.Bind("ages", core.NewTypedMapWithEntries(whole, []core.ChildEntry{{Key: "ann", Value: core.NewInteger(30)}})))
	must(t, e.Bind("nothing", core.NewNone()))
	// A list the kernel made from a typed one keeps the type of its elements.
	kept := core.NewList([]core.Value{core.NewInteger(4)})
	kept.SetElemConstraint(whole)
	must(t, e.Bind("kept", kept))
	const right = `text cfg.name  whole cfg.age  whole cfg.items.0.id  text cfg.items.0.tags.0  whole (make kind 5)  whole ints.1  whole ages.ann  nothing  whole kept.0`
	if got := eval(t, e, right); got != "'x' 3 7 'a' 5 2 30 none 4" {
		t.Errorf("the data read back = %s", got)
	}
	for _, src := range []string{
		`text cfg.age`, `whole cfg.name`, `whole cfg.ratio`, `text cfg`, `text cfg.items`,
		`text (make kind 5)`, `text ints`, `text ages`, `whole nothing`, `text kept`,
	} {
		if be := fails(t, e, src); be.Code != "no_signature" || !errors.Is(be, host.ErrRefused) {
			t.Errorf("%s: %v", src, be)
		}
	}
}

// outOfStep is a source after which the two registries of an engine give
// the next type a program defines different identities: the check reads
// the function's body and mints its type, and the run, which never calls
// the function, mints none. A test of what the check is given for a bound
// value starts with it, so that a value handed over as it is shows: the
// check takes its type for another's.
const outOfStep = `def clamp fn [[n:Integer] [Any] [make (refine Integer) n]]`

// elsewhere is what src gives on another engine, where Uid is a type that
// engine defined. An engine's types are its own: that Uid is no type of
// the engine a test binds the value on, whatever is named Uid there. The
// types defined before it keep its identity clear of the few a test's own
// engine mints, which the kernel would otherwise take it for.
func elsewhere(t *testing.T, src string) core.Value {
	t.Helper()
	other := engine(t, host.Options{})
	const before = `def P1 refine Integer  def P2 refine Integer  def P3 refine Integer  def P4 refine Integer
		def P5 refine Integer  def P6 refine Integer  def P7 refine Integer  def P8 refine Integer  def Uid refine Integer  `
	out, err := other.Eval(context.Background(), before+src)
	if err != nil || len(out) != 1 {
		t.Fatalf("the other engine's %s: %s / %v", src, render(out), err)
	}
	return out[0]
}

// What the check cannot be given as it is, it is told one thing of:
// whether it is a value or a type.
//
// A value is any value, and the check refuses no use of one as a value,
// right or wrong: the run decides. Such are a function, whose types may be
// a program's; a list or a map with a value of a program's type in it, or
// typed by one, or of a kind that is not the kernel's plain one; a value
// of a program's class, or of a type with no name; one the host built
// with no type the kernel knows, or ascribed a type; and a value from
// another engine, whose type's name is another type's here.
func TestCheckKnowsNothingOfOtherBoundValues(t *testing.T) {
	foreign := elsewhere(t, `make Uid 7`)

	e, _ := checked(t)
	eval(t, e, outOfStep)
	out, err := e.Eval(context.Background(), `def Uid refine String  def Tag refine Integer  def Point class {x:Integer}
		(fn [[n:Integer] [Integer] [n mul 2]])
		[(make Tag 1)]
		{t: (make Tag 1)}
		[:Tag (make Tag 1)]
		[:Integer (make Tag 1)]
		[:Tag]
		{:Tag a: (make Tag 1)}
		{:Integer a: (make Tag 1)}
		(make (refine Integer) 5)
		(flex {a: 1})
		(make Point {x: 1})
		Tag`)
	if err != nil || len(out) != 12 {
		t.Fatalf("the source that makes the values: %s / %v", render(out), err)
	}
	names := []string{"dbl", "tags", "tagged", "typed", "counted", "bare", "keyed", "priced", "nameless", "loose", "point"}
	for i, name := range names {
		must(t, e.Bind(name, out[i]))
	}
	must(t, e.Bind("foreign", foreign))
	must(t, e.Bind("odd", core.NewList([]core.Value{core.NewValueRaw(nil, core.NewInteger(1).Data())})))
	must(t, e.Bind("empty", core.NewMap(nil)))
	ascribed := core.NewInteger(3)
	ascribed.SetAscribed(core.NodeOf(&out[11]))
	must(t, e.Bind("ascribed", ascribed))
	constrained := core.NewList([]core.Value{core.NewInteger(4)})
	constrained.SetElemConstraint(out[11])
	must(t, e.Bind("constrained", constrained))
	eval(t, e, `def text fn [[s:String] [String] [s]]  def whole fn [[n:Integer] [Integer] [n]]
		def uid fn [[u:Uid] [Integer] [1]]  def tag fn [[v:Tag] [Integer] [2]]  def pt fn [[p:Point] [Integer] [3]]`)

	// Right uses run.
	const right = `whole (dbl 4)  tag tags.0  tag tagged.t  tag typed.0  tag counted.0  bare each [fn [[v:Tag] [Integer] [1]]]
		tag keyed.a  tag priced.a  (nameless add 1)  loose.a  pt point  point.x  whole constrained.0  (ascribed add 1)`
	if got := eval(t, e, right); got != "8 2 2 2 2 [] 2 2 6 1 3 1 4 4" {
		t.Errorf("the right uses = %s", got)
	}
	// Wrong ones are the run's to refuse, not the check's.
	for _, src := range []string{
		`dbl "a"`, `text (dbl 4)`, `text tags`, `uid tags.0`, `text tagged`, `text typed`, `uid counted.0`, `text bare`,
		`text keyed`, `uid priced.a`, `text nameless`, `text loose`, `text point`, `text point.x`,
		`uid foreign`, `tag foreign`, `text odd`, `text empty`, `text constrained`, `text ascribed`,
	} {
		diags, err := e.Check(context.Background(), src)
		if err != nil || strings.Contains(codes(diags), "error:") {
			t.Errorf("Check(%s) = %s / %v, want nothing found", src, codes(diags), err)
		}
		if be := fails(t, e, src); be.Code != "signature_error" || errors.Is(be, host.ErrRefused) {
			t.Errorf("%s: %v", src, be)
		}
	}
}

// A host word's Spec is known to the check as a bound value is: a type a
// program defined, by the type's name. The words are declared after the
// program that defines the type has run, on an engine whose two
// registries give that type different identities.
func TestCheckKnowsAHostWordsTypesByName(t *testing.T) {
	e, _ := checked(t)
	eval(t, e, outOfStep)
	out, err := e.Eval(context.Background(), `def Uid refine Integer  def Other refine Integer  Uid  (make Uid 3)  (refine Integer)`)
	if err != nil || len(out) != 3 {
		t.Fatalf("the source that defines the types: %s / %v", render(out), err)
	}
	uid, three, small := core.TypeNodeOf(out[0]), out[1], core.TypeNodeOf(out[2])
	must(t, e.Bind("small", out[2]))
	must(t, e.Command("save", host.Args(uid).Returns(core.TInteger), func(c *host.Call) error {
		c.Return(core.NewInteger(1))
		return nil
	}))
	must(t, e.Command("fresh", host.Args().Returns(uid), func(c *host.Call) error {
		c.Return(three)
		return nil
	}))
	must(t, e.Command("keep", host.Args(small).Returns(small), func(c *host.Call) error {
		c.Return(c.Arg(0))
		return nil
	}))
	eval(t, e, `def fu fn [[u:Uid] [Integer] [2]]  def fo fn [[u:Other] [Integer] [3]]  def text fn [[s:String] [String] [s]]`)

	if got := eval(t, e, `save (make Uid 7)  fu (fresh)  ((keep (make small 5)) add 1)`); got != "1 2 6" {
		t.Errorf("the right calls = %s", got)
	}
	// What the check knows by name, it refuses by name.
	for _, src := range []string{`save (make Other 7)`, `save 7`, `fo (fresh)`} {
		if be := fails(t, e, src); be.Code != "no_signature" || !errors.Is(be, host.ErrRefused) {
			t.Errorf("%s: %v", src, be)
		}
	}
	// A type with no name is any value to the check, taken and given.
	for _, src := range []string{`keep 7`, `text (keep (make small 5))`} {
		if be := fails(t, e, src); be.Code != "signature_error" || errors.Is(be, host.ErrRefused) {
			t.Errorf("%s: %v", src, be)
		}
	}
	// It is the check that is given any value. A module's body is held
	// to the word's own types, as the program is.
	be := fails(t, e, `import module [keep 7  export "M" {}]`)
	if be.Code != "signature_error" || !strings.Contains(be.Detail, "import module: cannot call `keep`") {
		t.Errorf("a module body that calls keep 7: %v", be)
	}
}

// The check's registry is built at the first check, with what the host
// had bound and declared by then, and each is given to it as one made
// later is. An engine that does not check what it evaluates has by then
// run programs the check never read, so their types are none the check
// can name: a value of one is any value, and a word that takes one takes
// any value, though the source being checked defines types that take the
// same identities.
func TestCheckIsGivenWhatWasMadeBeforeIt(t *testing.T) {
	e := engine(t, host.Options{})
	out, err := e.Eval(context.Background(), `def Uid refine Integer  make Uid 7`)
	if err != nil || len(out) != 1 {
		t.Fatalf("make Uid 7: %s / %v", render(out), err)
	}
	must(t, e.Bind("id", out[0]))
	must(t, e.Command("save", host.Args(out[0].Parent()), func(*host.Call) error { return nil }))
	for _, src := range []string{
		`def First refine String  def Second refine Integer  def second fn [[v:Second] [Integer] [1]]  second id`,
		`def First refine String  def Second refine Integer  save (make Second 1)`,
	} {
		if diags, err := e.Check(context.Background(), src); err != nil || strings.Contains(codes(diags), "error:") {
			t.Errorf("Check(%s) = %s / %v, want nothing found", src, codes(diags), err)
		}
	}
}

// A type the check cannot name is some type: one with no name, one made
// of others, and one of another engine. The check knows it for a type, so
// it takes it where make and is take one, and refuses no use of what is
// made of it.
//
// Where the check must know which type it is — in a function's signature —
// its pass fails, and the program is not run. A host that binds a type
// gives it a name in a program, and the check knows it by that.
func TestCheckTakesAnUnnamedBoundTypeForSomeType(t *testing.T) {
	foreign := elsewhere(t, `Uid`)

	e, _ := checked(t)
	eval(t, e, outOfStep)
	out, err := e.Eval(context.Background(), `def Uid refine String  def Box gen [T] refine Record [value:T]
		(refine Integer)
		(Box of [Integer])
		(class {x:Integer})
		(Type of [Integer])
		(Integer tor String)`)
	if err != nil || len(out) != 5 {
		t.Fatalf("the source that makes the types: %s / %v", render(out), err)
	}
	for i, name := range []string{"small", "boxed", "point", "bounded", "either"} {
		must(t, e.Bind(name, out[i]))
	}
	must(t, e.Bind("theirs", foreign))
	eval(t, e, `def text fn [[s:String] [String] [s]]`)

	const right = `((make small 5) add 1)  (make boxed {value: 1}).value  (make point {x: 2}).x  make theirs 3  5 is small  "a" is either  Integer is bounded`
	if got := eval(t, e, right); got != "6 1 2 3 false true true" {
		t.Errorf("the types used = %s", got)
	}
	// That it is a type is known, not supposed: the arm for what is no
	// type is never taken, and what stands in it refuses nothing.
	if got := eval(t, e, `if (small is Type) [make small 5] [small add 1]`); got != "5" {
		t.Errorf("the arm taken for a type = %s", got)
	}
	for _, src := range []string{`text (make small 5)`, `text (make theirs 3)`} {
		if be := fails(t, e, src); be.Code != "signature_error" || errors.Is(be, host.ErrRefused) {
			t.Errorf("%s: %v", src, be)
		}
	}
	// A type is no value, and the check refuses it at a value's slot.
	eval(t, e, `def whole fn [[n:Integer] [Integer] [n]]  def onto fn [[f:Function] [Integer] [1]]`)
	for _, src := range []string{`whole small`, `onto small`, `onto theirs`} {
		if be := fails(t, e, src); be.Code != "no_signature" || !errors.Is(be, host.ErrRefused) {
			t.Errorf("%s: %v", src, be)
		}
	}
	for _, name := range []string{"small", "boxed", "point", "bounded", "either", "theirs"} {
		be := fails(t, e, `def f fn [[v:`+name+`] [Integer] [1]]`)
		if be.Code != "runtime_error" || !strings.Contains(be.Detail, "invalid type") || errors.Is(be, host.ErrRefused) {
			t.Errorf("a signature over %s: %v", name, be)
		}
	}
}

// A check that is rolled back leaves no module loaded and no type kind
// registered, and leaves the registry the type table it had. The types go
// back with the rest, so a module left loaded would have its types out of
// the table and nothing to put them back: its next import finds it loaded
// and mints nothing. The table stays the registry's own because the
// modules it has loaded mint from that table's counter; the first version
// put the count back as well, and a module left loaded then had, for its
// types, identities the count gave out again. The program at the end
// hands a value of its own type where the module's tensor is asked for,
// and the check refuses it.
func TestARolledBackCheckLeavesNoModuleLoaded(t *testing.T) {
	const imports = `import "boru:matrix-util"`
	const mistaken = `def Celsius refine Integer  ` + imports +
		`  def norm fn [[t:MatrixUtil.Tensor] [Integer] [1]]  norm (make Celsius 21)`
	rolledBack := map[string]func(*testing.T, *host.Engine){
		"a check alone": func(t *testing.T, e *host.Engine) {
			if diags, err := e.Check(context.Background(), imports); err != nil || len(diags) != 0 {
				t.Fatalf("Check: %s / %v", codes(diags), err)
			}
		},
		"a source the check refuses": func(t *testing.T, e *host.Engine) {
			if be := fails(t, e, imports+`  nosuch`); !errors.Is(be, host.ErrRefused) {
				t.Fatalf("the source with an error in it: %v", be)
			}
		},
	}
	for name, rollBack := range rolledBack {
		t.Run(name, func(t *testing.T) {
			// A set is given every registry the engine builds: the
			// program's first, then the one the check runs on.
			var built []*host.Registry
			watch := func(r *host.Registry) error {
				built = append(built, r)
				return nil
			}
			e := engine(t, host.Options{
				Install: []host.Set{watch},
				Modules: pure.NativeResolver(puremods.All()...),
				Check:   true,
			})
			if _, err := e.Check(context.Background(), `1`); err != nil || len(built) != 2 {
				t.Fatalf("the first check: %v, with %d registries built", err, len(built))
			}
			twin := built[1]
			kinds, types := twin.Ideals.Names(), twin.Types

			rollBack(t, e)
			if twin.Modules.IsLoaded("matrix-util") {
				t.Error("the module the pass loaded is still loaded")
			}
			if twin.Types != types {
				t.Error("the rollback gave the registry another type table: the modules it has loaded count on the one it had")
			}
			if got := twin.Ideals.Names(); !slices.Equal(got, kinds) {
				t.Errorf("the type kinds are %v, want %v as before the pass", got, kinds)
			}
			if be := fails(t, e, mistaken); be.Code != "no_signature" || !errors.Is(be, host.ErrRefused) {
				t.Errorf("a value of the program's type where a tensor is asked for: %v", be)
			}

			// A source that runs leaves the module with the check.
			eval(t, e, imports)
			if !twin.Modules.IsLoaded("matrix-util") || slices.Equal(twin.Ideals.Names(), kinds) {
				t.Errorf("a source that ran left the check no module (kinds %v)", twin.Ideals.Names())
			}
		})
	}
}

// After a source that failed while it ran, the check knows the whole
// source: the definitions the run made, and those it did not reach.
func TestCheckAfterARunThatFailed(t *testing.T) {
	e, _ := checked(t)
	if be := fails(t, e, `def made 1  fail  def unreached 2`); be.Code != "host_error" {
		t.Fatalf("%v", be)
	}
	if got := eval(t, e, `made`); got != "1" {
		t.Errorf("made = %s", got)
	}
	// The check passes the name; the run finds it was never defined.
	if be := fails(t, e, `unreached`); be.Code != "undefined_word" || errors.Is(be, host.ErrRefused) {
		t.Errorf("unreached: %v", be)
	}
}

// A type a program defined is known to the check by its name, and data
// of such a type as that data under the type of that name, whatever
// identity each registry gave the type. The two differ after ordinary
// programs: the check reads a function's body where the function is
// defined and a run when it is called, the check reads both arms of a
// branch, and a run that fails stops where the check went on. Handed the
// value as it is, the check took its type for another's, or for none, and
// refused a correct program: "got (Later); nearest [Later]".
func TestCheckKnowsABoundValueByItsTypesName(t *testing.T) {
	const anonymous = `fn [[n:Integer] [Any] [make (refine Integer) n]]`
	for _, tc := range []struct {
		name, before, failsWith string
	}{
		{name: "nothing before"},
		{name: "a function that makes a type, not called", before: `def clamp ` + anonymous},
		{name: "a function that makes a type, called twice", before: `def clamp ` + anonymous + `  clamp 1  clamp 2`},
		{name: "a loop that makes a type", before: `[1 2 3] each [` + anonymous + `]`},
		{name: "a branch on what the run finds",
			before: `def choose fn [[n:Integer] [Any] [if (n gt 0) [make (refine Integer) n] [make (refine String) "a"]]]  choose 1`},
		{name: "a generic made in a function, not called",
			before: `def Box gen [T] refine Record [value:T]  def wrap fn [[n:Integer] [Any] [make (Box of [Integer]) {value: n}]]`},
		{name: "a run that failed before a type it defines",
			before: `def Made refine Integer  fail  def Unreached refine Integer`, failsWith: "host_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _ := checked(t)
			switch {
			case tc.failsWith != "":
				if be := fails(t, e, tc.before); be.Code != tc.failsWith {
					t.Fatalf("%v", be)
				}
			case tc.before != "":
				eval(t, e, tc.before)
			}
			out, err := e.Eval(context.Background(), `def Later refine Integer  def Other refine Integer  make Later 1  Later`)
			if err != nil || len(out) != 2 {
				t.Fatalf("the source that defines the types: %s / %v", render(out), err)
			}
			must(t, e.Bind("later", out[0]))
			must(t, e.Bind("kind", out[1]))
			if got := eval(t, e, `def f fn [[v:Later] [Integer] [1]]  f later`); got != "1" {
				t.Errorf("f later = %s", got)
			}
			// The type itself, bound, is the type the check has by that name.
			if got := eval(t, e, `f (make kind 2)`); got != "1" {
				t.Errorf("f (make kind 2) = %s", got)
			}
			// And the check still knows what the value is not.
			eval(t, e, `def g fn [[v:Other] [Integer] [1]]`)
			for _, src := range []string{`g later`, `g (make kind 2)`} {
				if be := fails(t, e, src); be.Code != "no_signature" || !errors.Is(be, host.ErrRefused) {
					t.Errorf("%s: %v", src, be)
				}
			}
		})
	}
}

// Data of a type a program named is, to the check, the data itself under
// its own type of that name — a number, a text, a list, a map. So the
// check decides of it what only the value decides: whether fifty is past
// ten. A stand-in for the value, known by its type alone, is refused at a
// slot the value itself fits.
func TestCheckReadsBoundDataOfANamedType(t *testing.T) {
	e, _ := checked(t)
	eval(t, e, outOfStep)
	out, err := e.Eval(context.Background(), `def Uid refine Integer  def Wide refine Uid  def Name refine String
		def Tags refine List  def Conf refine Map  def Big (Integer gt 10)  def Even fnpred n:Integer [eq 0 (mod 2 n)]
		def xs:Tags [1 2]  def cf:Conf {a: 1}  def held:Tags [(make Uid 1)]
		(make Uid 50)  (make Uid 5)  (make Name "ann")  xs  cf  held`)
	if err != nil || len(out) != 6 {
		t.Fatalf("the source that makes the values: %s / %v", render(out), err)
	}
	for i, name := range []string{"fifty", "five", "ann", "tags", "conf", "holder"} {
		must(t, e.Bind(name, out[i]))
	}
	eval(t, e, `def big fn [[n:Big] [Integer] [n]]  def even fn [[n:Even] [Integer] [n]]  def wide fn [[x:Wide] [Integer] [1]]
		def uid fn [[u:Uid] [Integer] [2]]  def text fn [[s:String] [String] [s]]  def whole fn [[n:Integer] [Integer] [n]]
		def ft fn [[v:Tags] [Integer] [3]]  def fc fn [[v:Conf] [Integer] [4]]`)

	const right = `big fifty  even fifty  uid five  whole fifty  text ann  ft tags  fc conf  whole tags.1  whole conf.a  ft holder  uid holder.0`
	if got := eval(t, e, right); got != "50 50 2 50 'ann' 3 4 2 1 3 2" {
		t.Errorf("the right uses = %s", got)
	}
	for _, src := range []string{
		`big five`, `even five`, `wide fifty`, `text fifty`, `whole ann`, `uid ann`,
		`fc tags`, `ft conf`, `text tags`, `text tags.1`, `text conf.a`,
	} {
		if be := fails(t, e, src); be.Code != "no_signature" || !errors.Is(be, host.ErrRefused) {
			t.Errorf("%s: %v", src, be)
		}
	}
	// A list of a named type that holds more than data is any value.
	if be := fails(t, e, `text holder.0`); be.Code != "signature_error" || errors.Is(be, host.ErrRefused) {
		t.Errorf("text holder.0: %v", be)
	}
}

// Check alone runs nothing and keeps nothing.
func TestCheckAlone(t *testing.T) {
	e, calls := checked(t)
	ctx := context.Background()

	diags, err := e.Check(ctx, `fire "now"  def z (fetch "it")  z`)
	if err != nil || len(diags) != 0 {
		t.Fatalf("a sound source: %s / %v", codes(diags), err)
	}
	if len(*calls) != 0 {
		t.Errorf("Check called a handler: %v", *calls)
	}

	diags, err = e.Check(ctx, `z`)
	if err != nil || codes(diags) != "error:undefined_word" {
		t.Errorf("z after a check that defined it: %s / %v", codes(diags), err)
	}
	if got := codes(e.Diagnostics()); got != "error:undefined_word" {
		t.Errorf("Diagnostics: %s", got)
	}

	// The diagnostics are the caller's: changing them changes no one else's.
	diags[0].Code = "changed"
	if got := codes(e.Diagnostics()); got != "error:undefined_word" {
		t.Errorf("Diagnostics after the caller wrote its copy: %s", got)
	}
}

// A source that cannot be read at all is an error of Check, and leaves no
// diagnostics from the check before it.
func TestCheckOfASourceThatDoesNotParse(t *testing.T) {
	e, _ := checked(t)
	ctx := context.Background()
	if _, err := e.Check(ctx, `nosuch`); err != nil {
		t.Fatal(err)
	}
	_, err := e.Check(ctx, `[1 2`)
	if err == nil || coded(t, err).Code != "unfinished_input" {
		t.Errorf("Check: %v", err)
	}
	if got := e.Diagnostics(); got != nil {
		t.Errorf("Diagnostics after a source that does not parse: %s", codes(got))
	}
	if be := fails(t, e, `[1 2`); be.Code != "unfinished_input" || errors.Is(be, host.ErrRefused) {
		t.Errorf("Eval: %v", be)
	}
}

// The check sees the host's binds and words, whenever they were made.
func TestCheckSeesBindsAndWordsMadeLater(t *testing.T) {
	e, _ := checked(t)
	must(t, e.Bind("early", core.NewInteger(40)))
	if got := eval(t, e, `early add 2`); got != "42" {
		t.Errorf("a bind before the first check: %s", got)
	}
	must(t, e.Bind("late", core.NewInteger(1)))
	must(t, e.Bind("early", core.NewString("now text")))
	must(t, e.Command("shout", host.Args(core.TString).Returns(core.TString), func(c *host.Call) error {
		s, _ := core.AsString(c.Arg(0))
		c.Return(core.NewString(strings.ToUpper(s)))
		return nil
	}))
	if got := eval(t, e, `late add 2  shout early`); got != `3 'NOW TEXT'` {
		t.Errorf("a bind and a word after the first check: %s", got)
	}
	// The check types a bound value as what it now is.
	if be := fails(t, e, `early sub 2`); !errors.Is(be, host.ErrRefused) {
		t.Errorf("text sub 2: %v", be)
	}
}

// The one place a check runs a program's code is a module body it has to
// load. There a word that gives nothing back is not called, and one that
// gives a value back is told the call is modelled.
func TestCheckLoadsAModuleBodyWithoutItsEffects(t *testing.T) {
	e, calls := checked(t)
	const src = `import module [fire "at load"  def k (fetch "key")  export "M" {name: k}]  M.name`
	diags, err := e.Check(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(diags); got != "info:module_body_executed_in_check" {
		t.Errorf("diagnostics: %s", got)
	}
	if got := strings.Join(*calls, ","); got != "fetch (modelled)" {
		t.Errorf("calls during the check: %s", got)
	}

	*calls = nil
	if got := eval(t, e, src); got != `'fetched'` {
		t.Errorf("got %s", got)
	}
	// Eval checks, then runs: the body is loaded twice, once each way.
	if got := strings.Join(*calls, ","); got != "fetch (modelled),fire,fetch" {
		t.Errorf("calls during a checked Eval: %s", got)
	}
}

// A module body that fails to load fails the check itself: the check
// cannot type what the module would have exported.
func TestCheckFailsWhenAModuleBodyFails(t *testing.T) {
	e, _ := checked(t)
	ctx := context.Background()
	_, err := e.Check(ctx, `def before 1  import module [nosuch 1]`)
	if err == nil || !strings.Contains(err.Error(), "undefined word: nosuch") {
		t.Fatalf("Check: %v", err)
	}
	coded(t, err)
	// Eval refuses on the same ground, and the check is whole afterwards.
	if be := fails(t, e, `def before 1  import module [nosuch 1]`); errors.Is(be, host.ErrRefused) {
		t.Errorf("a check that failed is not a refusal of the program: %v", be)
	}
	if diags, err := e.Check(ctx, `before`); err != nil || codes(diags) != "error:undefined_word" {
		t.Errorf("after a failed check: %s / %v", codes(diags), err)
	}
	if got := eval(t, e, `1 add 2`); got != "3" {
		t.Errorf("after a failed check: %s", got)
	}
}

// The context bounds the check as it bounds the run.
func TestCheckEndsWithItsContext(t *testing.T) {
	e, _ := checked(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := e.Check(ctx, `1 add 2`)
	if err == nil || coded(t, err).Code != "cancelled" || !errors.Is(err, context.Canceled) {
		t.Errorf("Check: %v", err)
	}
	if _, err := e.Eval(ctx, `1 add 2`); err == nil || coded(t, err).Code != "cancelled" {
		t.Errorf("Eval: %v", err)
	}
	if got := eval(t, e, `1 add 2`); got != "3" {
		t.Errorf("after a cancelled check: %s", got)
	}
}

// On an engine that does not check what it evaluates, Check knows the
// host's words and binds, and nothing an evaluated source defined.
func TestCheckOnAnEngineThatDoesNotCheck(t *testing.T) {
	e := engine(t, host.Options{})
	must(t, e.Bind("input", core.NewInteger(1)))
	eval(t, e, `def x 1`)
	if diags, err := e.Check(context.Background(), `input add 1`); err != nil || len(diags) != 0 {
		t.Errorf("Check of a bound name: %s / %v", codes(diags), err)
	}
	if diags, err := e.Check(context.Background(), `x`); err != nil || codes(diags) != "error:undefined_word" {
		t.Errorf("Check of a name an evaluated source defined: %s / %v", codes(diags), err)
	}
	if got := eval(t, e, `input add x`); got != "2" {
		t.Errorf("Eval: %s", got)
	}
}

// nesting gives e a word, `nest`, whose handler evaluates on its own
// engine by the way its argument names, whether or not the call is part
// of a static check, and gives back the Integer it got. got records the
// error of each such evaluation.
func nesting(t *testing.T, e *host.Engine) (got *[]error) {
	t.Helper()
	got = new([]error)
	s := e.Session(host.SessionOptions{})
	must(t, e.Command("nest", host.Args(core.TString).Returns(core.TInteger), func(c *host.Call) error {
		how, err := core.AsString(c.Arg(0))
		if err != nil {
			return err
		}
		var out []core.Value
		switch how {
		case "eval":
			out, err = e.Eval(c.Context(), `1 add 2`)
		case "session":
			out, err = s.Eval(c.Context(), `1 add 2`)
		default:
			_, err = e.Check(c.Context(), `1 add 2`)
			out = []core.Value{core.NewInteger(3)}
		}
		*got = append(*got, err)
		if err != nil {
			return err
		}
		c.Return(out[0])
		return nil
	}))
	return got
}

// A static check runs nothing, and an engine in one evaluates nothing. A
// host word that a module calls as the check loads it is told the call is
// modelled; one that evaluates on its engine all the same is refused, by
// Eval, by Check and by a session alike. A second pass begun inside the
// first would end the first, and the rest of the program would be run
// where it was to be checked: the host's `fire`, here, for real.
func TestAnEngineInACheckEvaluatesNothing(t *testing.T) {
	ctx := context.Background()
	for _, how := range []string{"eval", "session", "check"} {
		for _, checks := range []bool{true, false} {
			calls := new([]string)
			e := engine(t, host.Options{Check: checks})
			must(t, e.Command("fire", host.Args(core.TString), func(c *host.Call) error {
				*calls = append(*calls, "fire")
				return nil
			}))
			got := nesting(t, e)
			src := `import module [def k (nest '` + how + `')  export "M" {k: k}]  fire "now"  M.k`

			_, err := e.Check(ctx, src)
			if len(*got) != 1 || (*got)[0] == nil {
				t.Fatalf("%s, Check=%v: the evaluations asked for during the check ended with %v, want one, refused", how, checks, *got)
			}
			refusal := coded(t, (*got)[0])
			if refusal.Code != "host_error" || !strings.Contains(refusal.Detail, "the engine is in a static check") {
				t.Errorf("%s, Check=%v: the evaluation was refused with %v", how, checks, refusal)
			}
			if err == nil || !strings.Contains(err.Error(), "the engine is in a static check") {
				t.Errorf("%s, Check=%v: the check ended with %v, want the failure of the module it could not load", how, checks, err)
			}
			if len(*calls) != 0 {
				t.Errorf("%s, Check=%v: the check ran the program: %v", how, checks, *calls)
			}

			// The engine is whole: it checks, and it evaluates.
			if diags, err := e.Check(ctx, `fire "x"  nosuch`); err != nil || codes(diags) != "error:undefined_word" || len(*calls) != 0 {
				t.Errorf("%s, Check=%v: the next check gave %s / %v, and ran %v", how, checks, codes(diags), err, *calls)
			}
			if out := eval(t, e, `1 add 2`); out != "3" {
				t.Errorf("%s, Check=%v: the next evaluation gave %s, want 3", how, checks, out)
			}
		}
	}
}

// As a program runs, a host word may evaluate on its engine: the check
// has ended by then. A module's body is loaded twice by a checked Eval,
// once each way, and a handler that looks at Call.Modelled evaluates in
// the run alone.
func TestAHostWordEvaluatesAsTheProgramRuns(t *testing.T) {
	e := engine(t, host.Options{Check: true})
	var asked, refused int
	must(t, e.Command("nest", host.Args().Returns(core.TInteger), func(c *host.Call) error {
		if c.Modelled() {
			c.Return(core.NewInteger(0))
			return nil
		}
		asked++
		out, err := e.Eval(c.Context(), `def within 3  within`)
		if err != nil {
			refused++
			return err
		}
		c.Return(out[0])
		return nil
	}))
	if got := eval(t, e, `import module [def k (nest)  export "M" {k: k}]  M.k add (nest)`); got != "6" {
		t.Errorf("got %s, want 6", got)
	}
	if asked != 2 || refused != 0 {
		t.Errorf("the host's word evaluated %d times as the program ran, %d of them refused; want 2 and 0", asked, refused)
	}
	// What the nested source defined is the engine's, for the run and for
	// the check alike.
	if got := eval(t, e, `within add 1`); got != "4" {
		t.Errorf("within add 1 = %s, want 4", got)
	}

	// What the check found is the outer source's, once it has run: here
	// the definition nothing uses, which the nested source does not have.
	eval(t, e, `def spare 1  (nest)`)
	if got := codes(e.Diagnostics()); got != "warning:unused_def" {
		t.Errorf("after the source ran, the diagnostics are %q, want its own unused definition", got)
	}
}

// An evaluation a host word asks for runs inside the run in progress, and
// the engine's limits bound the two as one: the steps are one count, and
// an evaluation that asks for itself is stopped by the limit on nesting.
func TestANestedEvaluationIsBoundedWithTheRunItIsIn(t *testing.T) {
	spin := `def spin fn [[n:Integer] [Integer] [(nest) drop  spin (n add 1)]]  spin 0`
	calls := func(nested bool) (int, *core.BoruError) {
		e := engine(t, host.Options{Limits: host.Limits{Steps: 20_000}})
		n := 0
		must(t, e.Command("nest", host.Args().Returns(core.TInteger), func(c *host.Call) error {
			n++
			if !nested {
				c.Return(core.NewInteger(3))
				return nil
			}
			out, err := e.Eval(c.Context(), `1 add 2 add 3 add 4`)
			if err != nil {
				return err
			}
			c.Return(out[0])
			return nil
		}))
		return n, fails(t, e, spin)
	}
	plain, be := calls(false)
	if be.Code != "evaluation_limit" {
		t.Fatalf("the loop ended with %v, want the step limit", be)
	}
	nested, be := calls(true)
	if be.Code != "evaluation_limit" || !strings.Contains(be.Detail, "step limit of 20000") {
		t.Fatalf("the loop that evaluates at every turn ended with %v, want the step limit", be)
	}
	if nested >= plain {
		t.Errorf("the loop turned %d times with an evaluation at every turn and %d without: the evaluations are to count against the one limit", nested, plain)
	}

	e := engine(t, host.Options{Limits: host.Limits{Depth: 40}})
	depth := 0
	must(t, e.Command("again", host.Args(), func(c *host.Call) error {
		depth++
		_, err := e.Eval(c.Context(), `again`)
		return err
	}))
	be = fails(t, e, `again`)
	if be.Code != "evaluation_limit" || !strings.Contains(be.Detail, "nested too deeply") {
		t.Fatalf("the evaluation that asks for itself ended with %v, want the limit on nesting", be)
	}
	if depth < 2 || depth > 40 {
		t.Errorf("it was asked for %d times under a limit of 40 runs", depth)
	}
}
