package format

// The format module's walks count their depth (NUR535): each tabnas kind's
// conversion of decoded data to a value, the options a decoder takes, and
// the emit encoders. Data read in is as deep as its text, and a flex
// container a program writes into itself has no end: a walk with a Go
// frame for each level ran the Go stack out, which ends the process. Each
// walk goes down to core.MaxValueDepth and refuses the next level with the
// `evaluation_limit` error, counted once, and answers nothing it made from
// part of the value. The conversions the walks take as steps are pure's,
// and are tested there (pure/go/godata_test.go).

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// depthList is 1 inside n lists: n levels for a walk to enter.
func depthList(n int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < n; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// depthAny is float64(1) inside levels Go slices: decoded data levels deep.
func depthAny(levels int) any {
	var v any = float64(1)
	for i := 0; i < levels; i++ {
		v = []any{v}
	}
	return v
}

// depthMapOf is the map {k: v}.
func depthMapOf(v core.Value) core.Value {
	m := core.NewOrderedMap()
	m.Set("k", v)
	return core.NewMap(m)
}

// depthMaps is 1 inside n maps, each holding the next under "k".
func depthMaps(n int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < n; i++ {
		v = depthMapOf(v)
	}
	return v
}

// depthJSONText is the JSON text of 1 inside levels arrays.
func depthJSONText(levels int) string {
	return strings.Repeat("[", levels) + "1" + strings.Repeat("]", levels)
}

// depthXMLElement is an empty element inside levels elements.
func depthXMLElement(levels int) core.Value {
	v := core.NewXmlElement("e", core.NewOrderedMap(), nil)
	for i := 0; i < levels; i++ {
		v = core.NewXmlElement("e", core.NewOrderedMap(), []core.Value{v})
	}
	return v
}

// xmlAround is child inside n elements.
func xmlAround(n int, child core.Value) core.Value {
	v := core.NewXmlElement("e", nil, []core.Value{child})
	for i := 1; i < n; i++ {
		v = core.NewXmlElement("e", nil, []core.Value{v})
	}
	return v
}

// printDeep is a value every encoder writes as a scalar — a union of two
// values — whose print reaches levels levels below it: one alternative is
// 1 inside levels-1 lists.
func printDeep(levels int) core.Value {
	return core.NewDisjunct([]core.Value{depthList(levels - 1), core.NewInteger(1)})
}

// selfMap is a flex map that holds itself under "self".
func selfMap() core.Value {
	om := core.NewOrderedMap()
	om.Set("a", core.NewInteger(1))
	m := core.NewFlexMap(om)
	om.Set("self", m)
	return m
}

// selfList is a flex list whose first element is itself.
func selfList() core.Value {
	l := core.NewFlexList([]core.Value{core.NewInteger(1)})
	fd, _ := core.AsFlexList(l)
	fd.Elems[0] = l
	return l
}

// selfXml is a flex element that holds itself as its last child.
func selfXml() core.Value {
	x := core.NewFlexXml("a", nil, []core.Value{core.NewXmlElement("b", nil, nil)})
	fd, _ := core.AsFlexXml(x)
	fd.Cren = append(fd.Cren, x)
	return x
}

// refusedOnce runs f and reports whether the process counted exactly one
// refusal while it ran.
func refusedOnce(f func()) bool {
	before := core.ValueDepthRefusals()
	f()
	return core.ValueDepthRefusals()-before == 1
}

// refusedWith runs f and reports whether it raised the refusal, counted
// once.
func refusedWith(f func() error) bool {
	var err error
	return refusedOnce(func() { err = f() }) && core.IsValueTooDeep(err)
}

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

// emitKind is the encoder of the emit kind named name.
func emitKind(t *testing.T, name string) func(core.Value, map[string]any) (string, error) {
	t.Helper()
	for _, k := range EmitKinds() {
		if k.Name == name {
			return k.Encode
		}
	}
	t.Fatalf("no emit kind %q", name)
	return nil
}

// Decoded data to a value: each tabnas kind's Convert answers for data at
// the bound and refuses data one level past it.
func TestTabnasConvertDepth(t *testing.T) {
	at, past := depthAny(core.MaxValueDepth), depthAny(core.MaxValueDepth+1)
	for _, name := range []string{"json", "xml"} {
		convert := tabnasConverter(name)
		if _, err := convert(at); err != nil {
			t.Errorf("%s Convert at the bound: %v", name, err)
		}
		if _, err := convert(past); !core.IsValueTooDeep(err) {
			t.Errorf("%s Convert one past the bound: %v; want the refusal", name, err)
		}
	}
}

// The XML decoder's element tree: a child element is a level below its
// parent, so the xml kind's Convert answers for a tree at the bound and
// refuses one a level past it, counted once.
func TestXMLDecodeDepth(t *testing.T) {
	element := func(levels int) any {
		var v any = map[string]any{"name": "e"}
		for i := 0; i < levels; i++ {
			v = map[string]any{"name": "e", "children": []any{"text", v}}
		}
		return v
	}
	convert := tabnasConverter("xml")
	if v, err := convert(element(core.MaxValueDepth)); err != nil || !v.Parent().ConformsTo(core.TXml) {
		t.Errorf("an element tree at the bound = %v; want the element", err)
	}
	var err error
	if !refusedOnce(func() { _, err = convert(element(core.MaxValueDepth + 1)) }) || !core.IsValueTooDeep(err) {
		t.Errorf("an element tree one past the bound: %v; want the refusal, counted once", err)
	}
}

// Options to the decoders: the kind's answer depends on them, so options
// nested past the bound are refused, not dropped.
func TestOptsToMapDepth(t *testing.T) {
	at := depthMapOf(depthList(core.MaxValueDepth - 1))
	past := depthMapOf(depthList(core.MaxValueDepth))
	if m, err := OptsToMap(at, "parse"); err != nil || len(m) != 1 {
		t.Errorf("OptsToMap at the bound = %v, %v", m, err)
	}
	if _, err := OptsToMap(past, "parse"); !core.IsValueTooDeep(err) {
		t.Errorf("OptsToMap one past the bound: %v; want the refusal", err)
	}
}

// The tabnas formats behind read: a document nested past the bound is
// refused by the kind's Convert, and DecodeOpts hands the refusal up.
func TestTabnasFormatDepth(t *testing.T) {
	for _, k := range TabnasKinds() {
		if k.Name != "json" {
			continue
		}
		f := &TabnasFormat{Kind: k}
		if _, err := f.DecodeOpts(depthJSONText(core.MaxValueDepth), nil); err != nil {
			t.Errorf("json at the bound: %v", err)
		}
		if _, err := f.DecodeOpts(depthJSONText(core.MaxValueDepth+1), nil); !core.IsValueTooDeep(err) {
			t.Errorf("json one past the bound: %v; want the refusal", err)
		}
		return
	}
	t.Fatal("no json kind")
}

// An encoder whose text is linear in the depth answers for a value at the
// bound and refuses one a level past it, with none of the text it wrote; a
// flex container that holds itself is refused, not walked for ever.
func TestEmitEncodersDepth(t *testing.T) {
	cases := []struct {
		name      string
		kind      string
		at, past  core.Value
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
			core.NewList([]core.Value{core.NewList([]core.Value{depthList(core.MaxValueDepth - 2)})}),
			core.NewList([]core.Value{core.NewList([]core.Value{depthList(core.MaxValueDepth - 1)})}), "[[1]]"},
		{"tsv record cell", "tsv",
			core.NewList([]core.Value{depthMapOf(depthList(core.MaxValueDepth - 2))}),
			core.NewList([]core.Value{depthMapOf(depthList(core.MaxValueDepth - 1))}), "[[1]]"},
		// A scalar entry is written as its print, from the entry's level.
		{"json scalar", "json", depthMapOf(printDeep(core.MaxValueDepth - 1)), depthMapOf(printDeep(core.MaxValueDepth)), "tor 1"},
		{"yaml scalar", "yaml", depthMapOf(printDeep(core.MaxValueDepth - 1)), depthMapOf(printDeep(core.MaxValueDepth)), "tor 1"},
		{"yaml top scalar", "yaml", printDeep(core.MaxValueDepth), printDeep(core.MaxValueDepth + 1), "tor 1"},
		// An element's text that is not a string is a level below it.
		{"xml pretty text", "xml",
			core.NewXmlElement("e", nil, []core.Value{printDeep(core.MaxValueDepth - 1)}),
			core.NewXmlElement("e", nil, []core.Value{printDeep(core.MaxValueDepth)}), "tor 1</e>"},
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
		v    core.Value
	}{
		{"json", "json", selfMap()},
		{"jsonic", "jsonic", core.NewList([]core.Value{selfList()})},
		{"csv", "csv", core.NewList([]core.Value{selfMap()})},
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
	entries := func(v core.Value) []pure.WalkEntry { _, e := classifyNode(v); return e }
	cases := []struct {
		name     string
		at, past core.Value
		self     func() core.Value // nil: no flex form
		run      func(w *valueWalk, v core.Value)
	}{
		{"yaml maps", depthMaps(3), depthMaps(4), selfMap,
			func(w *valueWalk, v core.Value) { w.yamlNode(&sb, v, 2, 0, true) }},
		{"yaml lists", depthList(3), depthList(4), selfList,
			func(w *valueWalk, v core.Value) { w.yamlNode(&sb, v, 2, 0, true) }},
		// A nested table is a level below the one that holds it; a scalar
		// entry is written in its table.
		{"toml tables", depthMaps(4), depthMaps(5), selfMap,
			func(w *valueWalk, v core.Value) { _ = w.tomlTable(&sb, entries(v), nil) }},
		{"xml pretty", depthXMLElement(3), depthXMLElement(4), selfXml,
			func(w *valueWalk, v core.Value) { w.xmlPretty(&sb, v, 2, 0) }},
		// An element's text that is not a string is a level below it.
		{"xml pretty text", xmlAround(3, core.NewInteger(5)), xmlAround(4, core.NewInteger(5)), nil,
			func(w *valueWalk, v core.Value) { w.xmlPretty(&sb, v, 2, 0) }},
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
	arr := core.NewList([]core.Value{core.NewInteger(1)})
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
	mixed := core.NewXmlElement("a", nil, []core.Value{core.NewXmlElement("b", nil, nil), core.NewInteger(5)})
	if out, err := encodeXML(mixed, pretty); err != nil || !strings.Contains(out, "5") || !strings.Contains(out, "<b/>") {
		t.Errorf("an element with an element and an integer child = %q, %v", out, err)
	}
	if out, err := encodeXML(xmlAround(3, core.NewInteger(5)), pretty); err != nil || !strings.Contains(out, ">5<") {
		t.Errorf("an element's integer text = %q, %v", out, err)
	}
}

// ini writes a scalar or one level of sections, so what nests is a
// scalar's print, a level below its key.
func TestEmitINIDepth(t *testing.T) {
	cases := []struct {
		name     string
		wrap     func(core.Value) core.Value
		at, past int
		prefix   string
	}{
		{"a key", depthMapOf, core.MaxValueDepth - 1, core.MaxValueDepth, "k="},
		// A section's keys are a level below it.
		{"a section's key", func(v core.Value) core.Value { return depthMapOf(depthMapOf(v)) },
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
