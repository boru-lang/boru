package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Tests for the core `walk` word (walk.go), which moved here from
// lang/go/native. A hook is a quotation, or a Function value built as `fn`
// builds one (fnParams): this package holds no `=>` sugar. A hook that
// records what it sees appends to a flex list bound as `seen`.

// recorder binds a new flex list as seen on r and returns a hook that
// appends the text body evaluates to, with the payload bound as p, and a
// function that answers what was recorded, clearing it.
func recorder(t *testing.T, r *core.Registry, body string) (core.Value, func() []string) {
	t.Helper()
	seen := core.NewFlexList(nil)
	r.Defs.Push("seen", seen)
	hook := fnParams(t, []core.FnParam{{Name: "p", Type: core.TAny}}, nil, "seen append "+body)
	return hook, func() []string {
		fd, _ := core.AsFlexList(seen)
		out := make([]string, len(fd.Elems))
		for i, v := range fd.Elems {
			out[i] = core.Canon([]core.Value{v})
		}
		fd.Elems = nil
		return out
	}
}

// walkOver runs walk over data in mode with the hooks given (one or two).
func walkOver(r *core.Registry, mode string, data core.Value, hooks ...core.Value) ([]core.Value, error) {
	return walkCoreHandler(append([]core.Value{mapOf("mode", core.NewString(mode)), data}, hooks...), nil, nil, r)
}

// walk visits every node, descend in pre-order and ascend in post-order,
// depth-first or level by level, and answers its data unchanged. Each hook
// is handed {key value path parent depth}: the root's key and parent are
// none, its path "" and its depth 0.
func TestWalkOrder(t *testing.T) {
	data := mapOf("a", listOf(core.NewInteger(1), core.NewInteger(2)), "b", core.NewInteger(3))
	for _, c := range []struct {
		mode, descend, ascend string
	}{
		{"depth", `'' 'a' 'a.0' 'a.1' 'b'`, `'a.0' 'a.1' 'a' 'b' ''`},
		{"breadth", `'' 'a' 'b' 'a.0' 'a.1'`, `'a.1' 'a.0' 'b' 'a' ''`},
	} {
		r := opsReg(t)
		down, downSeen := recorder(t, r, "p.path")
		up := fnParams(t, []core.FnParam{{Name: "p", Type: core.TAny}}, nil, "seen2 append p.path")
		seen2 := core.NewFlexList(nil)
		r.Defs.Push("seen2", seen2)
		out, err := walkOver(r, c.mode, data, down, up)
		if err != nil || len(out) != 1 || core.IDOf(&out[0]) != core.IDOf(&data) {
			t.Fatalf("%s walk = %v, %v; want its data", c.mode, out, err)
		}
		if got := strings.Join(downSeen(), " "); got != c.descend {
			t.Errorf("%s walk descends %s, want %s", c.mode, got, c.descend)
		}
		fd, _ := core.AsFlexList(seen2)
		if got := core.Canon(fd.Elems); got != c.ascend {
			t.Errorf("%s walk ascends %s, want %s", c.mode, got, c.ascend)
		}
	}

	r := opsReg(t)
	hook, seen := recorder(t, r, "[p.key p.parent p.depth]")
	if _, err := walkOver(r, "depth", listOf(core.NewInteger(7)), hook); err != nil {
		t.Fatal(err)
	}
	// append adds a list's elements, so each payload's key, parent and depth
	// arrive one after another (the parent copied into flex, as append
	// copies).
	if got := strings.Join(seen(), " "); got != `none none 0 '0' (flex [7]) 1` {
		t.Errorf("the payloads' key, parent and depth = %s", got)
	}
}

// The mode is "depth" (the default) or "breadth", as a String or an Atom;
// a hook is a quotation or a Function. Anything else is walk's refusal.
func TestWalkRefusals(t *testing.T) {
	wantAnswers(t, dropReg(t), [][2]string{
		{`walk {} [1 [2]] [drop]`, `[1 [2]]`},
		{`walk {mode: breadth/q} {a:1} [drop]`, `{a:1}`},
		{`walk {} [1] [drop] [drop]`, `[1]`},
		{`walk {mode: 'x'} [1] [drop]`, `ERROR:walk: mode must be "depth" or "breadth", got "x"`},
		{`walk {mode: 5} [1] [drop]`, `ERROR:walk: options 'mode' must be "depth" or "breadth"`},
		{`walk {} [1] Integer`, `ERROR:walk: hook must be a quotation list or a lambda`},
		{`walk {} [1] 5`, `ERROR:walk: hook must be a quotation list or a lambda`},
		{`walk {} [1] [drop] 5`, `ERROR:walk: hook must be a quotation list or a lambda`},
	})
	r := opsReg(t)
	if _, err := walkClassifyHook(r, core.NewTypeLiteral(core.TList)); err == nil {
		t.Error("a hook that is no concrete value: want the refusal")
	}
	two := fnParams(t, []core.FnParam{{Name: "a", Type: core.TAny}, {Name: "b", Type: core.TAny}}, nil, "1")
	if _, err := walkOver(r, "depth", listOf(core.NewInteger(1)), two); err == nil {
		t.Error("a hook with no signature for the payload: want the refusal")
	}
}

// A hook that fails ends the walk with its error: descend or ascend,
// depth-first or level by level.
func TestWalkHookErrors(t *testing.T) {
	r := opsReg(t)
	ok := fnParams(t, []core.FnParam{{Name: "p", Type: core.TAny}}, nil, "1")
	bad := fnParams(t, []core.FnParam{{Name: "p", Type: core.TAny}}, nil, "nosuchword")
	data := listOf(core.NewInteger(1), core.NewInteger(2))
	for _, mode := range []string{"depth", "breadth"} {
		if _, err := walkOver(r, mode, data, bad); err == nil {
			t.Errorf("%s walk whose descend hook fails: want its error", mode)
		}
		if _, err := walkOver(r, mode, data, ok, bad); err == nil {
			t.Errorf("%s walk whose ascend hook fails: want its error", mode)
		}
	}
	// An absent (optional) ascend hook is a no-op.
	if err := callWalkHook(r, walkHook{present: false}, core.NewInteger(1)); err != nil {
		t.Fatalf("callWalkHook of an absent hook should be a no-op, got %v", err)
	}
}

// walk reads the value to its end before a hook runs: a value nested past
// the bound, or a flex map that holds itself, is refused and no hook has
// run (before, the walk never returned; breadth-first, a map that holds
// itself twice doubles the queue at every level).
func TestWalkDepth(t *testing.T) {
	r := opsReg(t)
	hook, seen := recorder(t, r, "1")
	twice := func() core.Value {
		om := core.NewOrderedMap()
		m := core.NewFlexMap(om)
		om.Set("a", m)
		om.Set("b", m)
		return m
	}()
	for _, mode := range []string{"depth", "breadth"} {
		run := func(v core.Value) error {
			_, err := walkOver(r, mode, v, hook)
			return err
		}
		if err := run(depthList(core.MaxValueDepth)); err != nil || len(seen()) != core.MaxValueDepth+1 {
			t.Errorf("%s walk at the bound: %v", mode, err)
		}
		for name, v := range map[string]core.Value{
			"one past the bound":         depthList(core.MaxValueDepth + 1),
			"a flex map holding itself":  selfMap(),
			"a map holding itself twice": twice,
		} {
			if !refusedWith(func() error { return run(v) }) {
				t.Errorf("%s walk of %s: want the refusal, counted once", mode, name)
			}
			if n := len(seen()); n != 0 {
				t.Errorf("%s walk of %s ran its hook %d times before the refusal, want none", mode, name, n)
			}
		}
	}
}

// A hook that makes the value deeper while it is walked: the traversal
// counts the levels it reaches and refuses the first one past the bound.
func TestWalkHookDeepens(t *testing.T) {
	for _, mode := range []string{"depth", "breadth"} {
		r := opsReg(t)
		om := core.NewOrderedMap()
		om.Set("a", core.NewInteger(1))
		m := core.NewFlexMap(om)
		r.Defs.Push("m", m)
		hook := fnParams(t, []core.FnParam{{Name: "x", Type: core.TAny}}, nil, "m set 'z' m")
		if !refusedWith(func() error {
			_, err := walkOver(r, mode, m, hook)
			return err
		}) {
			t.Errorf("%s walk whose hook makes the map hold itself: want the refusal, counted once", mode)
		}
	}
}

// walkModeValue takes the mode as a String or an Atom.
func TestWalkModeValue(t *testing.T) {
	for _, v := range []core.Value{core.NewString("depth"), core.NewAtom("depth")} {
		if s, ok := walkModeValue(v); !ok || s != "depth" {
			t.Errorf("walkModeValue(%s) = (%q, %v), want (depth, true)", v, s, ok)
		}
	}
	if s, ok := walkModeValue(core.NewInteger(1)); ok {
		t.Errorf("walkModeValue(1) = (%q, true), want a refusal", s)
	}
}

// ChildrenOf is what walk visits below a node, and what lang's emit words
// write: a list's elements and an XML element's children by index, a map's
// entries by key, a table's rows by index and an Ideal's fields by name.
// Anything else, and an empty container, is a leaf.
func TestChildrenOf(t *testing.T) {
	keys := func(es []WalkEntry) string {
		s := ""
		for _, e := range es {
			s += e.Key + "=" + core.Canon([]core.Value{e.Val}) + " "
		}
		return s
	}
	table := core.NewValueRaw(core.TTable, core.TableData{Rows: []core.Value{core.NewInteger(5), core.NewInteger(6)}})
	for _, c := range []struct {
		name string
		v    core.Value
		want string
	}{
		{"a list", listOf(core.NewInteger(1), core.NewInteger(2)), "0=1 1=2 "},
		{"a map", mapOf("b", core.NewInteger(1), "a", core.NewInteger(2)), "b=1 a=2 "},
		{"an XML element", core.NewXmlElement("root", nil, []core.Value{core.NewXmlElement("child", nil, nil)}), "0=<child/> "},
		{"a table", table, "0=5 1=6 "},
		{"an instance", entityInst(), "kind='api' spec='fakespec' entity='planet' "},
	} {
		es, ok := ChildrenOf(c.v)
		if got := keys(es); !ok || got != c.want {
			t.Errorf("ChildrenOf(%s) = %q, %v; want %q", c.name, got, ok, c.want)
		}
	}
	for name, v := range map[string]core.Value{
		"an empty list":        listOf(),
		"an empty map":         mapOf(),
		"a typed empty map":    core.NewTypedMap(core.NewTypeLiteral(core.TString)),
		"an empty XML element": core.NewXmlElement("e", nil, nil),
		"a scalar":             core.NewInteger(1),
		"a type literal":       core.NewTypeLiteral(core.TList),
	} {
		if es, ok := ChildrenOf(v); ok || len(es) != 0 {
			t.Errorf("ChildrenOf(%s) = %v, %v; want a leaf", name, es, ok)
		}
	}
	if es, ok := listChildren(core.NewInteger(1)); ok || es != nil {
		t.Errorf("listChildren of a scalar = %v, %v; want none", es, ok)
	}
}
