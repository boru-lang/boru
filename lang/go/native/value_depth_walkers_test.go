package native

// The language layer's other walkers count their depth (NUR535): the emit
// encoders and `write`, `xml-text`, the array words, the reach write, the
// generic `walk`, `send`'s and `await`'s tests of a value, `unify`'s fold
// test, the query builder's clause lists and set operations, and the scalar
// ops over a Micron's fields. Before the count each recursed as deep as its
// input went, and a flex container written into itself has no end: one deep
// enough ran the Go stack out, which ends the process (the array words and
// `walk` never returned). A walk whose answer is the walk raises the
// refusal, `evaluation_limit`, counted once, and answers nothing it made
// from part of the value; a test that answers a yes or a no answers the
// careful way.

import (
	"os"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/capabilities"
)

// selfMap is a flex map that holds itself under "self".
func selfMap() Value {
	om := NewOrderedMap()
	om.Set("a", NewInteger(1))
	m := NewFlexMap(om)
	om.Set("self", m)
	return m
}

// selfList is a flex list whose first element is itself.
func selfList() Value {
	l := NewFlexList([]Value{NewInteger(1)})
	fd, _ := core.AsFlexList(l)
	fd.Elems[0] = l
	return l
}

// selfXml is a flex element that holds itself as its last child.
func selfXml() Value {
	x := core.NewFlexXml("a", nil, []Value{NewXmlElement("b", nil, nil)})
	fd, _ := core.AsFlexXml(x)
	fd.Cren = append(fd.Cren, x)
	return x
}

// depthMaps is 1 inside n maps, each holding the next under "k".
func depthMaps(n int) Value {
	v := NewInteger(1)
	for i := 0; i < n; i++ {
		v = depthMapOf(v)
	}
	return v
}

// xmlAround is child inside n elements.
func xmlAround(n int, child Value) Value {
	v := NewXmlElement("e", nil, []Value{child})
	for i := 1; i < n; i++ {
		v = NewXmlElement("e", nil, []Value{v})
	}
	return v
}

// refusedWith runs f and reports whether it raised the refusal, counted
// once.
func refusedWith(f func() error) bool {
	var err error
	return refusedOnce(func() { err = f() }) && core.IsValueTooDeep(err)
}

// ---- emit and write ----

// deepWalk is a walk already n levels down, as an encoder's walk is at a
// value nested n deep. The encoders whose text grows with the square of the
// depth — YAML's and pretty XML's indentation, TOML's table paths — are
// held to the bound on a walk that starts near it, with a value a few
// levels deep: at full depth their text alone runs to hundreds of
// megabytes.
func deepWalk(n int) *valueWalk {
	w := new(valueWalk)
	for i := 0; i < n; i++ {
		w.Enter()
	}
	return w
}

// printDeep is a value every encoder writes as a scalar — a union of two
// values — whose print reaches levels levels below it: one alternative is
// 1 inside levels-1 lists.
func printDeep(levels int) Value {
	return core.NewDisjunct([]Value{depthList(levels - 1), NewInteger(1)})
}

// emitKind is the encoder of the emit kind named name.
func emitKind(t *testing.T, name string) func(Value, map[string]any) (string, error) {
	t.Helper()
	for _, k := range EmitKinds() {
		if k.Name == name {
			return k.Encode
		}
	}
	t.Fatalf("no emit kind %q", name)
	return nil
}

// An encoder whose text is linear in the depth answers for a value at the
// bound and refuses one a level past it, with none of the text it wrote; a
// flex container that holds itself is refused, not walked for ever.
func TestEmitEncodersDepth(t *testing.T) {
	cases := []struct {
		name      string
		kind      string
		at, past  Value
		atContain string
	}{
		// A container's entries are a level below it, its scalar entries
		// among them.
		{"json lists", "json", depthList(core.MaxValueDepth), depthList(core.MaxValueDepth + 1), "[[1]]"},
		{"json maps", "json", depthMaps(core.MaxValueDepth), depthMaps(core.MaxValueDepth + 1), `{"k":1}`},
		{"jsonic lists", "jsonic", depthList(core.MaxValueDepth), depthList(core.MaxValueDepth + 1), "[[1]]"},
		// An element child is a level below its element.
		{"xml print", "xml", depthXMLElement(core.MaxValueDepth), depthXMLElement(core.MaxValueDepth + 1), "<e/>"},
		// A row is a level below the table and a cell below its row, and a
		// cell with no scalar form is written as its print from there.
		{"csv cell", "csv",
			NewList([]Value{NewList([]Value{depthList(core.MaxValueDepth - 2)})}),
			NewList([]Value{NewList([]Value{depthList(core.MaxValueDepth - 1)})}), "[[1]]"},
		{"tsv record cell", "tsv",
			NewList([]Value{depthMapOf(depthList(core.MaxValueDepth - 2))}),
			NewList([]Value{depthMapOf(depthList(core.MaxValueDepth - 1))}), "[[1]]"},
		// A scalar entry is written as its print, from the entry's level.
		{"json scalar", "json", depthMapOf(printDeep(core.MaxValueDepth - 1)), depthMapOf(printDeep(core.MaxValueDepth)), "tor 1"},
		{"yaml scalar", "yaml", depthMapOf(printDeep(core.MaxValueDepth - 1)), depthMapOf(printDeep(core.MaxValueDepth)), "tor 1"},
		{"yaml top scalar", "yaml", printDeep(core.MaxValueDepth), printDeep(core.MaxValueDepth + 1), "tor 1"},
		// An element's text that is not a string is a level below it.
		{"xml pretty text", "xml",
			NewXmlElement("e", nil, []Value{printDeep(core.MaxValueDepth - 1)}),
			NewXmlElement("e", nil, []Value{printDeep(core.MaxValueDepth)}), "tor 1</e>"},
	}
	pretty := map[string]any{"pretty": true}
	for _, c := range cases {
		enc := emitKind(t, c.kind)
		opts := map[string]any(nil)
		if c.name == "xml pretty text" {
			opts = pretty
		}
		out, err := enc(c.at, opts)
		if err != nil || !strings.Contains(out, c.atContain) {
			t.Errorf("%s at the bound = %.40q…, %v; want the text", c.name, out, err)
		}
		if !refusedWith(func() error { out, err = enc(c.past, opts); return err }) || out != "" {
			t.Errorf("%s one past the bound = %.40q, %v; want the refusal, counted once, and no text", c.name, out, err)
		}
	}

	self := []struct {
		name string
		kind string
		v    Value
	}{
		{"json", "json", selfMap()},
		{"jsonic", "jsonic", NewList([]Value{selfList()})},
		{"csv", "csv", NewList([]Value{selfMap()})},
		{"xml print", "xml", selfXml()},
	}
	for _, c := range self {
		if !refusedWith(func() error { _, err := emitKind(t, c.kind)(c.v, nil); return err }) {
			t.Errorf("%s of a flex value that holds itself: want the refusal, counted once", c.name)
		}
	}
}

// The indented encoders count a level for each container entry, nested
// table and element child, as the linear ones do: on a walk three levels
// short of the bound, a value three levels deep answers and one four deep
// is refused, and so is a flex container that holds itself.
func TestEmitIndentedDepth(t *testing.T) {
	const near = core.MaxValueDepth - 3
	var sb strings.Builder
	entries := func(v Value) []walkEntry { _, e := classifyNode(v); return e }
	cases := []struct {
		name     string
		at, past Value
		self     func() Value // nil: no flex form
		run      func(w *valueWalk, v Value)
	}{
		{"yaml maps", depthMaps(3), depthMaps(4), selfMap,
			func(w *valueWalk, v Value) { w.yamlNode(&sb, v, 2, 0, true) }},
		{"yaml lists", depthList(3), depthList(4), selfList,
			func(w *valueWalk, v Value) { w.yamlNode(&sb, v, 2, 0, true) }},
		// A nested table is a level below the one that holds it; a scalar
		// entry is written in its table.
		{"toml tables", depthMaps(4), depthMaps(5), selfMap,
			func(w *valueWalk, v Value) { _ = w.tomlTable(&sb, entries(v), nil) }},
		{"xml pretty", depthXMLElement(3), depthXMLElement(4), selfXml,
			func(w *valueWalk, v Value) { w.xmlPretty(&sb, v, 2, 0) }},
		// An element's text that is not a string is a level below it.
		{"xml pretty text", xmlAround(3, NewInteger(5)), xmlAround(4, NewInteger(5)), nil,
			func(w *valueWalk, v Value) { w.xmlPretty(&sb, v, 2, 0) }},
	}
	for _, c := range cases {
		sb.Reset()
		w := deepWalk(near)
		c.run(w, c.at)
		if w.Over() || sb.Len() == 0 {
			t.Errorf("%s at the bound: over %v, text %.60q", c.name, w.Over(), sb.String())
		}
		w = deepWalk(near)
		if !refusedOnce(func() { c.run(w, c.past) }) || !w.Over() {
			t.Errorf("%s one past the bound: want the walk over, counted once", c.name)
		}
		if c.self == nil {
			continue
		}
		w = deepWalk(near)
		if !refusedOnce(func() { c.run(w, c.self()) }) || !w.Over() {
			t.Errorf("%s of a flex value that holds itself: want the walk over, counted once", c.name)
		}
	}

	// A TOML array is a level below its table.
	arr := NewList([]Value{NewInteger(1)})
	if s, err := deepWalk(core.MaxValueDepth - 1).tomlArray(arr); err != nil || s != "[1]" {
		t.Errorf("a TOML array at the bound = %q, %v", s, err)
	}
	w := deepWalk(core.MaxValueDepth)
	if !refusedOnce(func() { _, _ = w.tomlArray(arr) }) || !w.Over() {
		t.Error("a TOML array past the bound: want the walk over, counted once")
	}

	// From the top, the wrapper raises its walk's refusal: TOML has no
	// spelling for a union, and its error quotes the value's print — at the
	// bound that is the error, past it the refusal.
	toml := emitKind(t, "toml")
	if _, err := toml(depthMapOf(printDeep(core.MaxValueDepth-1)), nil); err == nil || core.IsValueTooDeep(err) ||
		!strings.Contains(err.Error(), "cannot represent value") {
		t.Errorf("toml of a union at the bound: %v; want the encoder's own error", err)
	}
	if !refusedWith(func() error { _, err := toml(depthMapOf(printDeep(core.MaxValueDepth)), nil); return err }) {
		t.Error("toml of a union past the bound: want the refusal, counted once")
	}

	// Leaves well inside the bound are written.
	if out, err := toml(depthMapOf(arr), nil); err != nil || !strings.Contains(out, "k = [1]") {
		t.Errorf("a TOML array = %q, %v", out, err)
	}
	pretty := map[string]any{"pretty": true}
	mixed := NewXmlElement("a", nil, []Value{NewXmlElement("b", nil, nil), NewInteger(5)})
	if out, err := encodeXML(mixed, pretty); err != nil || !strings.Contains(out, "5") || !strings.Contains(out, "<b/>") {
		t.Errorf("an element with an element and an integer child = %q, %v", out, err)
	}
	if out, err := encodeXML(xmlAround(3, NewInteger(5)), pretty); err != nil || !strings.Contains(out, ">5<") {
		t.Errorf("an element's integer text = %q, %v", out, err)
	}
}

// ini writes a scalar or one level of sections, so what nests is a
// scalar's print, a level below its key.
func TestEmitINIDepth(t *testing.T) {
	cases := []struct {
		name     string
		wrap     func(Value) Value
		at, past int
		prefix   string
	}{
		{"a key", depthMapOf, core.MaxValueDepth - 1, core.MaxValueDepth, "k="},
		// A section's keys are a level below it.
		{"a section's key", func(v Value) Value { return depthMapOf(depthMapOf(v)) },
			core.MaxValueDepth - 2, core.MaxValueDepth - 1, "[k]\nk="},
	}
	for _, c := range cases {
		if out, err := encodeINI(c.wrap(printDeep(c.at)), nil); err != nil || !strings.HasPrefix(out, c.prefix) {
			t.Errorf("ini of %s at the bound = %.40q, %v", c.name, out, err)
		}
		if !refusedWith(func() error { _, err := encodeINI(c.wrap(printDeep(c.past)), nil); return err }) {
			t.Errorf("ini of %s past the bound: want the refusal, counted once", c.name)
		}
	}
}

// `write` of any value writes its jsonic text: a value nested past the
// bound is refused, and no file is written.
func TestWriteAnyDepth(t *testing.T) {
	if s, err := valueToJsonic(depthList(core.MaxValueDepth)); err != nil || !strings.HasSuffix(s, "[1]"+strings.Repeat("]", core.MaxValueDepth-1)) {
		t.Errorf("jsonic text at the bound = %.20q…, %v", s, err)
	}
	r, mem := ioFSReg(t)
	if !refusedWith(func() error {
		_, err := writeAnyHandler([]Value{pathV("deep.j"), depthList(core.MaxValueDepth + 1)}, nil, nil, r)
		return err
	}) {
		t.Error("write of a value past the bound: want the refusal")
	}
	if !refusedWith(func() error {
		_, err := writeAnyOptsHandler([]Value{pathV("self.j"), selfMap(), NewMap(NewOrderedMap())}, nil, nil, r)
		return err
	}) {
		t.Error("write of a flex map that holds itself: want the refusal")
	}
	for _, f := range []string{"deep.j", "self.j"} {
		if _, ok := mem.Files[f]; ok {
			t.Errorf("%s was written; want nothing written", f)
		}
	}
}

// xml-text collects an element's text, a level for each child: an element
// that holds itself is refused, not walked for ever.
func TestXmlTextDepth(t *testing.T) {
	r := seam5Reg(t)
	out, err := textHandler([]Value{xmlAround(core.MaxValueDepth, NewString("hi"))}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("xml-text at the bound = %v, %v", out, err)
	}
	if s, _ := AsString(out[0]); s != "hi" {
		t.Errorf("xml-text at the bound = %q, want hi", s)
	}
	for name, v := range map[string]Value{
		"one past the bound":               xmlAround(core.MaxValueDepth+1, NewString("hi")),
		"a flex element that holds itself": selfXml(),
	} {
		if !refusedWith(func() error { _, err := textHandler([]Value{v}, nil, nil, r); return err }) {
			t.Errorf("xml-text of %s: want the refusal, counted once", name)
		}
	}
}

// ---- the array words ----

// shape, rank and eachrank read a list down its first elements, and
// reshape reads its data's leaves: each step down is a level. Each answers
// for a list at the bound and refuses one past it, and a flex list that
// holds itself first is refused (before, shape and rank never returned).
func TestArrayWordsDepth(t *testing.T) {
	r := w9Reg(t)
	// A list holds its lists down to the bound; the integer inside the
	// last is not a level these words read.
	at, past := depthList(core.MaxValueDepth+1), depthList(core.MaxValueDepth+2)
	words := []struct {
		name string
		run  func(v Value) ([]Value, error)
	}{
		{"shape", func(v Value) ([]Value, error) { return shapeHandler([]Value{v}, nil, nil, r) }},
		{"rank", func(v Value) ([]Value, error) { return rankHandler([]Value{v}, nil, nil, r) }},
		{"reshape", func(v Value) ([]Value, error) {
			return reshapeHandler([]Value{NewList([]Value{NewInteger(1)}), v}, nil, nil, r)
		}},
	}
	for _, w := range words {
		if out, err := w.run(at); err != nil || len(out) != 1 {
			t.Errorf("%s at the bound = %v, %v", w.name, out, err)
		}
		if !refusedWith(func() error { _, err := w.run(past); return err }) {
			t.Errorf("%s one past the bound: want the refusal, counted once", w.name)
		}
		if !refusedWith(func() error { _, err := w.run(selfList()); return err }) {
			t.Errorf("%s of a flex list that holds itself: want the refusal, counted once", w.name)
		}
	}
	if out, _ := rankHandler([]Value{at}, nil, nil, r); len(out) != 1 || !out[0].Is(TInteger) {
		t.Errorf("rank at the bound = %v", out)
	} else if n, _ := AsInteger(out[0]); n != core.MaxValueDepth+1 {
		t.Errorf("rank at the bound = %d, want %d", n, core.MaxValueDepth+1)
	}
	if d, err := listDepth(at); err != nil || d != core.MaxValueDepth+1 {
		t.Errorf("eachrank's depth at the bound = %d, %v", d, err)
	}
	empty := NewList(nil)
	for name, v := range map[string]Value{"one past the bound": past, "a flex list that holds itself": selfList()} {
		if !refusedWith(func() error { _, err := eachrankHandler([]Value{NewInteger(0), empty, v}, nil, nil, r); return err }) {
			t.Errorf("eachrank of %s: want the refusal, counted once", name)
		}
	}
}

// reshape builds its result a level at a time from the innermost out: a
// shape as long as a program makes it is read by a loop, and the result
// nests as deep as the shape is long.
func TestReshapeLongShape(t *testing.T) {
	r := w9Reg(t)
	const n = 3 * core.MaxValueDepth
	dims := make([]Value, n)
	for i := range dims {
		dims[i] = NewInteger(1)
	}
	out, err := reshapeHandler([]Value{NewList(dims), NewList([]Value{NewInteger(7)})}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("reshape to %d ones = %v, %v", n, out, err)
	}
	v, levels := out[0], 0
	for v.Parent().ConformsTo(TList) {
		l, _ := AsList(v)
		if l.Len() != 1 {
			t.Fatalf("level %d holds %d elements, want 1", levels, l.Len())
		}
		v, levels = l.Get(0), levels+1
	}
	if levels != n || !v.Is(TInteger) {
		t.Errorf("reshape to %d ones nests %d deep around %v", n, levels, v)
	}
	// A zero dimension below others: lists of empty lists, as before.
	out, err = reshapeHandler([]Value{NewList([]Value{NewInteger(2), NewInteger(3), NewInteger(0)}), NewList(nil)}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("reshape [2 3 0] = %v, %v", out, err)
	}
	if got := out[0].String(); got != "[[[] [] []] [[] [] []]]" {
		t.Errorf("reshape [2 3 0] = %s", got)
	}
}

// ---- setpath ----

// The reach write goes down its path a level at a key: a path whose last
// key writes a level past the bound is refused, and one at the bound
// answers.
func TestSetpathDepth(t *testing.T) {
	r := w9Reg(t)
	path := func(keys int) Value { return NewString(strings.Repeat("a.", keys-1) + "a") }
	empty := NewMap(NewOrderedMap())
	out, err := setpathHandler([]Value{empty, path(core.MaxValueDepth + 1), NewInteger(1)}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("setpath of a path at the bound = %v, %v", out, err)
	}
	if !refusedWith(func() error {
		_, err := setpathHandler([]Value{empty, path(core.MaxValueDepth + 2), NewInteger(1)}, nil, nil, r)
		return err
	}) {
		t.Error("setpath of a path past the bound: want the refusal, counted once")
	}
	// Through lists, the write reads the element it replaces: a level.
	zeros := func(keys int) []Value {
		ks := make([]Value, keys)
		for i := range ks {
			ks[i] = NewInteger(0)
		}
		return ks
	}
	data := depthList(core.MaxValueDepth + 1)
	if _, err := setReachNative(data, zeros(core.MaxValueDepth), NewInteger(2), r); err != nil {
		t.Errorf("a list write at the bound: %v", err)
	}
	if !refusedWith(func() error {
		_, err := setReachNative(data, zeros(core.MaxValueDepth+1), NewInteger(2), r)
		return err
	}) {
		t.Error("a list write past the bound: want the refusal, counted once")
	}
}

// ---- walk ----

// walk reads the value to its end before a hook runs: a value nested past
// the bound, or a flex map that holds itself, is refused and no hook has
// run (before, the walk never returned; breadth-first, a map that holds
// itself twice doubles the queue at every level).
func TestWalkDepth(t *testing.T) {
	r := seam5Reg(t)
	seen := NewFlexList(nil)
	r.Defs.Push("seen", seen)
	res, err := seam5Run(r, `[x:Any] => [seen append 1]`)
	if err != nil || len(res) == 0 {
		t.Fatalf("hook: %v / %v", res, err)
	}
	hook := res[len(res)-1]
	count := func() int { fd, _ := core.AsFlexList(seen); n := len(fd.Elems); fd.Elems = nil; return n }

	twice := func() Value {
		om := NewOrderedMap()
		m := NewFlexMap(om)
		om.Set("a", m)
		om.Set("b", m)
		return m
	}()
	for _, mode := range []string{"depth", "breadth"} {
		opts := NewOrderedMap()
		opts.Set("mode", NewString(mode))
		run := func(v Value) error {
			_, err := walkCoreHandler([]Value{NewMap(opts), v, hook}, nil, nil, r)
			return err
		}
		if err := run(depthList(core.MaxValueDepth)); err != nil || count() != core.MaxValueDepth+1 {
			t.Errorf("%s walk at the bound: %v", mode, err)
		}
		for name, v := range map[string]Value{
			"one past the bound":         depthList(core.MaxValueDepth + 1),
			"a flex map holding itself":  selfMap(),
			"a map holding itself twice": twice,
		} {
			if !refusedWith(func() error { return run(v) }) {
				t.Errorf("%s walk of %s: want the refusal, counted once", mode, name)
			}
			if n := count(); n != 0 {
				t.Errorf("%s walk of %s ran its hook %d times before the refusal, want none", mode, name, n)
			}
		}
	}
}

// A hook that makes the value deeper while it is walked: the traversal
// counts the levels it reaches and refuses the first one past the bound.
func TestWalkHookDeepens(t *testing.T) {
	for _, mode := range []string{"depth", "breadth"} {
		r := seam5Reg(t)
		om := NewOrderedMap()
		om.Set("a", NewInteger(1))
		m := NewFlexMap(om)
		r.Defs.Push("m", m)
		res, err := seam5Run(r, `[x:Any] => [m set 'z' m]`)
		if err != nil || len(res) == 0 {
			t.Fatalf("hook: %v / %v", res, err)
		}
		opts := NewOrderedMap()
		opts.Set("mode", NewString(mode))
		if !refusedWith(func() error {
			_, err := walkCoreHandler([]Value{NewMap(opts), m, res[len(res)-1]}, nil, nil, r)
			return err
		}) {
			t.Errorf("%s walk whose hook makes the map hold itself: want the refusal, counted once", mode)
		}
	}
}

// ---- send, await, unify ----

// send's test of a message reads a flex map as a plain map (the copy at the
// boundary makes it safe), so a flex map that holds itself had no end: it
// is refused.
func TestSendSelfHoldingMap(t *testing.T) {
	r := seam5Reg(t)
	rt := core.NewProcessRuntime()
	defer rt.Shutdown()
	p := core.NewProcess(rt, 4, core.OverflowFail)
	if !refusedWith(func() error { _, err := sendHandler([]Value{selfMap(), NewPid(p)}, nil, nil, r); return err }) {
		t.Error("send of a flex map that holds itself: want the refusal, counted once")
	}
	if bad, err := sendableViolation(depthList(core.MaxValueDepth)); err != nil || bad != "" {
		t.Errorf("a plain list at the bound = %q, %v; want sendable", bad, err)
	}
}

// await reads a binding's value to its end or refuses: "nothing mutable" in
// the part it read would let a container below it be shared.
func TestAwaitSharingDepth(t *testing.T) {
	hidden := func(levels int) Value {
		v := NewFlexMap(NewOrderedMap())
		for i := 0; i < levels; i++ {
			v = NewList([]Value{v})
		}
		return v
	}
	if kind, err := sharedMutableKind(hidden(core.MaxValueDepth)); err != nil || kind != "FlexMap" {
		t.Errorf("a flex map at the bound = %q, %v; want FlexMap", kind, err)
	}
	if !refusedWith(func() error { _, err := sharedMutableKind(hidden(core.MaxValueDepth + 1)); return err }) {
		t.Error("a flex map past the bound: want the refusal, counted once")
	}
	// A flex map answers at its own level: one that holds itself is
	// declined before the walk goes into it.
	if kind, err := sharedMutableKind(NewList([]Value{selfMap()})); err != nil || kind != "FlexMap" {
		t.Errorf("a flex map that holds itself = %q, %v; want FlexMap", kind, err)
	}

	// A branch that names the binding.
	r := seam5Reg(t)
	r.Defs.Push("deep", hidden(core.MaxValueDepth+1))
	branch := NewList([]Value{NewWord("deep"), NewWord("drop")})
	if _, err := makeBranchForks(r, []Value{branch}); !core.IsValueTooDeep(err) {
		t.Errorf("a branch that names a binding past the bound: %v; want the refusal", err)
	}
	// A branch whose reference goes opaque falls back to the whole scope.
	opaque := NewList([]Value{NewWord("nowhere"), NewWord("drop")})
	if _, _, err := branchSharingViolation(r, []Value{opaque}); !core.IsValueTooDeep(err) {
		t.Errorf("an opaque branch over a scope with a binding past the bound: %v; want the refusal", err)
	}
	r.Defs.Pop("deep")
	r.Defs.Push("deep", hidden(core.MaxValueDepth))
	if name, kind, err := branchSharingViolation(r, []Value{opaque}); err != nil || name != "deep" || kind != "FlexMap" {
		t.Errorf("an opaque branch over a binding at the bound = %q, %q, %v; want deep, FlexMap", name, kind, err)
	}
}

// unify folds at check time only a value it read to its end: one nested
// past the bound, or a flex map that holds itself, is not foldable. A pair
// at the bound folds to the unifier's answer.
func TestUnifyFoldableDepth(t *testing.T) {
	if !unifyFoldable(depthList(core.MaxValueDepth)) {
		t.Error("a list at the bound: want foldable")
	}
	var ok bool
	if !refusedOnce(func() { ok = unifyFoldable(depthList(core.MaxValueDepth + 1)) }) || ok {
		t.Error("a list past the bound: want not foldable, counted once")
	}
	if !refusedOnce(func() { ok = unifyFoldable(selfMap()) }) || ok {
		t.Error("a flex map that holds itself: want not foldable, counted once")
	}
	r := w9Reg(t)
	at := depthList(core.MaxValueDepth)
	out := unifyFoldReturns([]Value{at, at}, r)
	if len(out) != 2 || out[0].Carrier() {
		t.Errorf("unify's fold of a pair at the bound = %v; want the unified value", out)
	}
}

// ---- the query builder ----

// The clause lists nest as deep as a program builds them: a condition
// group and a column list past the bound are refused, and the refusal goes
// up from the word as it is (a native's error is read as a boru error only
// unwrapped).
func TestQueryClauseDepth(t *testing.T) {
	r := w9Reg(t)
	cond := NewList([]Value{NewAtom("a"), NewAtom("eq"), NewInteger(1)})
	group := func(levels int) Value {
		v := cond
		for i := 0; i < levels; i++ {
			v = NewList([]Value{v})
		}
		return v
	}
	if clause, err := buildWhereClause(group(core.MaxValueDepth), "where"); err != nil || !strings.Contains(clause, "`a` = 1") {
		t.Errorf("a condition group at the bound = %.40q, %v", clause, err)
	}
	if !refusedWith(func() error { _, err := buildWhereClause(group(core.MaxValueDepth+1), "where"); return err }) {
		t.Error("a condition group past the bound: want the refusal, counted once")
	}
	negated := NewList([]Value{NewAtom("not"), group(core.MaxValueDepth)})
	if !refusedWith(func() error { _, err := buildWhereClause(negated, "where"); return err }) {
		t.Error("a negated group past the bound: want the refusal, counted once")
	}
	if _, err := resolveParenSubExprs(r, group(core.MaxValueDepth), "where"); err != nil {
		t.Errorf("resolving a group at the bound: %v", err)
	}
	if !refusedWith(func() error { _, err := resolveParenSubExprs(r, group(core.MaxValueDepth+1), "where"); return err }) {
		t.Error("resolving a group past the bound: want the refusal, counted once")
	}

	table := wrapQB(NewQueryBuilder(r, covTableNameAge().td))
	for name, run := range map[string]func() error{
		"where": func() error {
			_, err := queryWhereHandler([]Value{group(core.MaxValueDepth + 1), table}, nil, nil, r)
			return err
		},
		"having": func() error {
			_, err := queryHavingHandler([]Value{group(core.MaxValueDepth + 1), table}, nil, nil, r)
			return err
		},
		"select": func() error {
			_, err := selectColsHandler([]Value{group(core.MaxValueDepth + 1)}, nil, nil, r)
			return err
		},
	} {
		err := run()
		if be, ok := err.(*BoruError); !ok || !core.IsValueTooDeep(be) {
			t.Errorf("%s of a list past the bound: %v; want the refusal, unwrapped", name, err)
		}
	}
	// Any other failure keeps the word's name.
	_, err := queryWhereHandler([]Value{NewList([]Value{NewAtom("a"), NewAtom("eq")}), table}, nil, nil, r)
	if err == nil || !strings.HasPrefix(err.Error(), "where: ") {
		t.Errorf("an incomplete condition: %v; want the where error", err)
	}
}

// A set operation's right-hand side is a query, which may carry set
// operations of its own: a query whose set operations nest past the bound
// is refused when it runs, and one at the bound runs.
func TestQuerySetOpDepth(t *testing.T) {
	r := w9Reg(t)
	src := covTableNameAge().td
	nested := func(levels int) QueryBuilder {
		qb := NewQueryBuilder(r, src)
		for i := 0; i < levels; i++ {
			outer := NewQueryBuilder(r, src)
			outer.SetOps = []SetOp{{Op: "UNION", Right: qb}}
			qb = outer
		}
		return qb
	}
	var w valueWalk
	at := nested(core.MaxValueDepth)
	if sql := at.buildSQL(&w, "t", "*"); w.Over() || strings.Count(sql, "UNION") != core.MaxValueDepth {
		t.Errorf("set operations at the bound: over %v, %d unions", w.Over(), strings.Count(sql, "UNION"))
	}
	past := nested(core.MaxValueDepth + 1)
	if !refusedWith(func() error { _, err := past.materializeAll(); return err }) {
		t.Error("running set operations past the bound: want the refusal, counted once")
	}
	if !refusedWith(func() error { _, err := past.MaterializeWithColumns(nil); return err }) {
		t.Error("running set operations past the bound with columns: want the refusal, counted once")
	}
}

// ---- the scalar ops over a Micron's fields ----

// A Micron field typed Map or List holds any value — one nested deep, or a
// flex map that holds itself — and the field-wise op walks the pair: a pair
// past the bound is refused as it is, not as a field's type error.
func TestMicronFieldOpDepth(t *testing.T) {
	r := seam5Reg(t)
	if _, err := seam5Run(r, `def Baron refine Micron {foo:Map} def Listron refine Micron {xs:List}`); err != nil {
		t.Fatal(err)
	}
	mk := func(kind, field string, v Value) Value {
		r.Defs.Push("v", v)
		defer r.Defs.Pop("v")
		res, err := seam5Run(r, `make `+kind+` {`+field+`:v}`)
		if err != nil || len(res) == 0 {
			t.Fatalf("make %s: %v / %v", kind, res, err)
		}
		return res[len(res)-1]
	}
	// The field is a level, and each entry below it another.
	at := mk("Baron", "foo", depthMaps(core.MaxValueDepth-1))
	if out, err := micronBinaryOp(r, "add", at, at); err != nil || !out.Parent().ConformsTo(TMicron) {
		t.Errorf("add of a pair at the bound = %v, %v", out, err)
	}
	for name, v := range map[string]Value{
		"a map field past the bound":         mk("Baron", "foo", depthMaps(core.MaxValueDepth)),
		"a list field past the bound":        mk("Listron", "xs", depthList(core.MaxValueDepth)),
		"a flex map field that holds itself": mk("Baron", "foo", selfMap()),
	} {
		var err error
		if !refusedWith(func() error { _, err = micronBinaryOp(r, "add", v, v); return err }) {
			t.Errorf("add over %s: %v; want the refusal, counted once", name, err)
		}
		if be, ok := err.(*BoruError); !ok || be.Code != "evaluation_limit" {
			t.Errorf("add over %s: %v; want evaluation_limit as it is", name, err)
		}
	}
}

// ---- the directory walks ----

// endlessDirOps is a file system with no bottom: every path is a directory
// that holds one more, and making one costs nothing.
type endlessDirOps struct{ *capabilities.MemFileOps }

func (endlessDirOps) Stat(string, bool) (capabilities.FileInfo, error) {
	return capabilities.FileInfo{Name: "d", IsDir: true, UID: -1, GID: -1}, nil
}

func (endlessDirOps) ReadDir(string) ([]capabilities.FileInfo, error) {
	return []capabilities.FileInfo{{Name: "d", IsDir: true, UID: -1, GID: -1}}, nil
}

func (endlessDirOps) MkdirAll(string, os.FileMode) error { return nil }

// A recursive list and a recursive copy hold a Go frame for every level of
// the tree: one with no bottom is refused at the bound.
func TestDirectoryWalksDepth(t *testing.T) {
	r := seam5Reg(t)
	SetHostFileOps(r, endlessDirOps{capabilities.NewMem()})
	if _, err := collectEntries(r, "root", "", true, 0); err == nil || !strings.Contains(err.Error(), "nests deeper than") {
		t.Errorf("a recursive list with no bottom: %v; want the depth refusal", err)
	}
	if err := doCopy(r, "root", "out", true, 0); err == nil || !strings.Contains(err.Error(), "nests deeper than") {
		t.Errorf("a recursive copy with no bottom: %v; want the depth refusal", err)
	}
}
