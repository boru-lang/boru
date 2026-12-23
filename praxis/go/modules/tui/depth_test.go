package tui

// boru:tui meets values nested past core.MaxValueDepth, or that hold
// themselves, three ways, and stops at each (NUR535):
//
//   - It applies an app's update and view as a call would apply them: a
//     test of a signature tried before the first that admits the
//     arguments, refused past the bound, is run's error. Before, the
//     refusal read as no, and a catch-all after the refused signature took
//     the value.
//   - Tui.focusable reads a widget tree a child at a time, on the kernel's
//     count (core.ValueWalk): a word whose answer is the walk refuses a
//     tree past the bound (`evaluation_limit`). Before the count a tree
//     that held itself ran the walk until the Go stack ran out, which ends
//     the process.
//   - A frame is handed to Go code as Go data, to lay it out or to send it
//     on the wire, with the form that refuses such a value: the lenient
//     form gives one marker in the value's place, and the paint would have
//     drawn the marker.
//
// Each callback test declares a predicate type, Deep, whose body
// canonicalizes x, a list nested to the depth the registry was built with:
// at the bound a member test of Deep admits every value, and past it the
// test is refused. So a callback whose first signature is over Deep
// answers by that signature at the bound and is refused past it.

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/tuikit"
)

// cbdLevels are the depths each callback test runs at: at the bound, where
// the signature over Deep answers, and past it, where its test is refused.
var cbdLevels = []int{core.MaxValueDepth - 1, core.MaxValueDepth + 1}

// nestList is the integer 1 inside levels lists: a value whose integer is
// levels deep.
func nestList(levels int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < levels; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// cbdSetup gives r x, a list levels deep, and Deep, the predicate type
// over it.
func cbdSetup(t *testing.T, r *core.Registry, levels int) *core.Registry {
	t.Helper()
	r.Defs.Push("x", nestList(levels))
	if _, err := runTuiStepsOn(t, r, []string{`def Deep fnpred v:Any [canon x drop v]`}); err != nil {
		t.Fatal(err)
	}
	return r
}

// selfMap is a flex map that holds itself under "self".
func selfMap() core.Value {
	om := core.NewOrderedMap()
	self := core.NewFlexMap(om)
	om.Set("self", self)
	return self
}

// mapOf is the map that holds v under k.
func mapOf(k string, v core.Value) core.Value {
	m := core.NewOrderedMap()
	m.Set(k, v)
	return core.NewMap(m)
}

// widgetChain is a widget with the id "w" at the end of a chain of levels
// widgets, each the child of the one above it.
func widgetChain(levels int) core.Value {
	v := mapOf("id", core.NewString("w"))
	for i := 0; i < levels; i++ {
		v = mapOf("child", v)
	}
	return v
}

// isRefusal reports err is the refusal of a value past the bound, as the
// walk raised it or as a word's evaluation_limit.
func isRefusal(err error) bool {
	return err != nil && (core.IsValueTooDeep(err) || strings.Contains(err.Error(), "evaluation_limit"))
}

// refusedOnce asserts err is the refusal of a value past the bound,
// unwrapped, and that the walk that met it counted it once since before.
func refusedOnce(t *testing.T, what string, err error, before uint64) {
	t.Helper()
	if !core.IsValueTooDeep(err) {
		t.Fatalf("%s: %v, want the refusal, unwrapped", what, err)
	}
	if n := core.ValueDepthRefusals() - before; n != 1 {
		t.Fatalf("%s: the refusal is counted once, counted %d", what, n)
	}
}

// A TUI app's update and view are applied as a call would apply them: a
// refused test is run's error.
func TestTuiCallbackRefusesPastBound(t *testing.T) {
	for _, c := range []struct {
		name, src string
		atBound   int64
	}{
		{"update", `Tui.run {init: 0  view: ([s:Any] => [Tui.spacer])  ` +
			`update: (fn [[s:Deep e:Map] [Any] [Tui.quit 1] [s:Any e:Map] [Any] [Tui.quit 2]])}`, 1},
		{"view", `Tui.run {init: 5  update: ([s:Any e:Map] => [ case e.key [ "q" [ drop Tui.quit s ] s ] ])  ` +
			`view: (fn [[s:Deep] [Any] [Tui.spacer] [s:Any] [Any] [raise "the catch-all"]])}`, 5},
	} {
		for _, levels := range cbdLevels {
			vb := tuikit.NewVirtualBackend(4, 2)
			vb.Inject(tuikit.Event{Tag: "key", Key: "q", Char: "q"})
			reg := cbdSetup(t, trcRegWithBackend(t, vb), levels)
			out, err := runTuiStepsOn(t, reg, []string{`import "boru:tui"`, c.src})
			if levels > core.MaxValueDepth {
				if !core.IsValueTooDeep(err) {
					t.Errorf("%s past the bound: %v, %v; want the refusal", c.name, out, err)
				}
				continue
			}
			if err != nil || len(out) == 0 {
				t.Errorf("%s at the bound: %v, %v", c.name, out, err)
				continue
			}
			if n, nErr := out[len(out)-1].AsConcreteInteger(); nErr != nil || n != c.atBound {
				t.Errorf("%s at the bound: %v; want %d", c.name, out, c.atBound)
			}
		}
	}
}

// Tui.focusable reads a widget tree a child at a time: a widget at the end
// of a chain that ends at the bound is found; one a level deeper, and a
// widget that is its own child or one of its own children, are refused.
func TestTuiFocusableDepth(t *testing.T) {
	r := tcReg(t)
	out, err := tuiFocusableHandler([]core.Value{widgetChain(core.MaxValueDepth)}, nil, nil, r)
	if err != nil || len(out) != 1 || out[0].String() != "['w']" {
		t.Fatalf("a chain that ends at the bound: %v, %v", out, err)
	}
	child := core.NewOrderedMap()
	selfChild := core.NewFlexMap(child)
	child.Set("child", selfChild)
	children := core.NewOrderedMap()
	selfChildren := core.NewFlexMap(children)
	children.Set("children", core.NewList([]core.Value{selfChildren}))
	for name, tree := range map[string]core.Value{
		"a chain a level past the bound":       widgetChain(core.MaxValueDepth + 1),
		"a widget that is its own child":       selfChild,
		"a widget that is one of its children": selfChildren,
	} {
		before := core.ValueDepthRefusals()
		_, err := tuiFocusableHandler([]core.Value{tree}, nil, nil, r)
		refusedOnce(t, name, err, before)
	}
	src := `import "boru:tui" def w (flex {}) w set 'child' w drop Tui.focusable w`
	if _, err := runTuiStepsOn(t, tcReg(t), []string{src}); !isRefusal(err) {
		t.Fatalf("%s\n: %v, want the refusal", src, err)
	}
}

// A view tree that holds itself is refused, by the local paint and by the
// wire's, before it is laid out or sent.
func TestTuiPaintsRefuseATreePastTheBound(t *testing.T) {
	r := tcReg(t)
	if err := localPaint(r, "run", tuikit.NewVirtualBackend(20, 4))(selfMap(), 20, 4); !core.IsValueTooDeep(err) {
		t.Errorf("the local paint of a tree that holds itself: %v, want the refusal", err)
	}
	if err := tuiWirePaint(r, nil)(selfMap(), 20, 4); !core.IsValueTooDeep(err) {
		t.Errorf("the wire's paint of a tree that holds itself: %v, want the refusal", err)
	}
}
