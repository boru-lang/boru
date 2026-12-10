package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Tests for filter (filter.go) in its three forms: a Function value called
// on each element, a lens applied to each, and a quotation body run on
// each. A Function here is built as `fn` builds one (fnParams): this
// package holds no fn and no `=>` sugar.

// predicate is a one-parameter Function value, its parameter p of any
// type, whose body is body.
func predicate(t *testing.T, body string) core.Value {
	t.Helper()
	return fnParams(t, []core.FnParam{{Name: "p", Type: core.TAny}}, nil, body)
}

// filterWith runs the Function form of filter over data.
func filterWith(t *testing.T, r *core.Registry, cb, data core.Value) ([]core.Value, error) {
	t.Helper()
	return filterHandler([]core.Value{cb, data}, nil, nil, r)
}

// The Function form hands the callback, over a list, a {key value} pair (the
// index as a String) and keeps the elements it answers true for; over a map,
// a KeyVal {k v i n}, keeping the map's shape; over a class or Resource
// instance, a pair for each field in the fields' own order, answering the
// List of the values kept; and over any other value, the empty List. A
// result that is not a Boolean drops the element. The elements are kept as
// the values they are (before, the Function form went through Go data and
// back: an atom came back a String, a map with its keys sorted, an Integer
// past 2^53 rounded).
func TestFilterFunctionForm(t *testing.T) {
	r := opsReg(t)
	yes := predicate(t, "true")
	cases := []struct {
		name     string
		cb, data core.Value
		want     string
	}{
		{"a list, by value", predicate(t, "p.value gt 1"), listOf(core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)), `[2 3]`},
		{"a list, by key", predicate(t, "p.key eq '1'"), listOf(core.NewInteger(10), core.NewInteger(20), core.NewInteger(30)), `[20]`},
		{"a map", predicate(t, "p.v gt 1"), mapOf("a", core.NewInteger(1), "b", core.NewInteger(2)), `{b:2}`},
		{"an instance", yes, entityInst(), `['api' 'fakespec' 'planet']`},
		{"a scalar", yes, core.NewInteger(5), `[]`},
		{"a result that is no Boolean", predicate(t, "1"), listOf(core.NewInteger(1), core.NewInteger(2)), `[]`},
		{"values kept as they are", yes, listOf(core.NewAtom("a"), core.NewInteger(9007199254740993), mapOf("b", core.NewInteger(1), "a", core.NewInteger(2))),
			`[a/q 9007199254740993 {b:1 a:2}]`},
	}
	for _, c := range cases {
		out, err := filterWith(t, r, c.cb, c.data)
		if err != nil || core.Canon(out) != c.want {
			t.Errorf("filter over %s = %v, %v; want %s", c.name, core.Canon(out), err, c.want)
		}
	}
}

// The Function form's refusals: a callback that fails ends the filter with
// its error; one with no signature for the pair is filter's
// signature_error; over a map, a callback that answers nothing, or no
// Boolean, is refused, naming the key.
func TestFilterFunctionFormRefusals(t *testing.T) {
	r := opsReg(t)
	list := listOf(core.NewInteger(1))
	m := mapOf("a", core.NewInteger(1))
	raises := predicate(t, "nosuchword")
	if _, err := filterWith(t, r, raises, list); err == nil || !strings.Contains(err.Error(), "filter: callback error") {
		t.Errorf("a callback that fails, over a list: %v", err)
	}
	if _, err := filterWith(t, r, raises, m); err == nil || !strings.Contains(err.Error(), `filter: key "a"`) {
		t.Errorf("a callback that fails, over a map: %v", err)
	}
	ints := fnParams(t, []core.FnParam{{Name: "p", Type: core.TInteger}}, nil, "true")
	if _, err := filterWith(t, r, ints, list); err == nil {
		t.Error("a callback with no signature for the pair: want the refusal")
	}
	for body, want := range map[string]string{
		"":  `filter: key "a": predicate produced no result`,
		"1": `filter: key "a": predicate must produce a Boolean, got Integer`,
	} {
		_, err := filterWith(t, r, predicate(t, body), m)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("a map callback answering %q: %v; want %q", body, err, want)
		}
		wantCode(t, "a map callback answering "+body, err, "filter_error", "filter")
	}
}

// runFilterCallback refuses a callback with no signature for its operands
// as filter's signature_error.
func TestRunFilterCallbackNoSignature(t *testing.T) {
	r := opsReg(t)
	two := fnParams(t, []core.FnParam{{Name: "a", Type: core.TAny}, {Name: "b", Type: core.TAny}}, nil, "true")
	_, err := runFilterCallback(r, newFilterCallback(two), []core.Value{core.NewInteger(1)})
	if err == nil {
		t.Fatal("a two-parameter callback given one operand: want the refusal")
	}
}

// Every element is read before the first call, as a new List holds it: one
// with flex inside as its plain snapshot, and one nested past the depth
// bound refused — before any callback runs (this callback fails if it
// runs), counted once.
func TestFilterSnapshotsEachElement(t *testing.T) {
	r := opsReg(t)
	flex := core.NewFlexList([]core.Value{core.NewInteger(1)})
	out, err := filterWith(t, r, predicate(t, "true"), listOf(flex))
	if err != nil {
		t.Fatal(err)
	}
	kept := elemsOf(t, out[0])
	if _, err := core.AsFlexList(kept[0]); len(kept) != 1 || err == nil {
		t.Errorf("filter kept %v; want the flex list's plain snapshot", kept)
	}
	if _, err := filterWith(t, r, predicate(t, "true"), listOf(depthList(core.MaxValueDepth))); err != nil {
		t.Errorf("an element at the bound: %v", err)
	}
	past := func() error {
		_, err := filterWith(t, r, predicate(t, "nosuchword"), listOf(core.NewInteger(1), depthList(core.MaxValueDepth+1)))
		return err
	}
	if !refusedWith(past) {
		t.Errorf("an element past the bound: %v; want the refusal before any callback, counted once", past())
	}
	wantCode(t, "an element past the bound", past(), "evaluation_limit", "filter")
}

// The quotation form runs its body on each element, pushed first, and keeps
// those it answers true for; over a map, the entries by value. A body that
// answers nothing, or no Boolean, is refused, naming the element.
func TestFilterBodyForm(t *testing.T) {
	r := dropReg(t)
	wantAnswers(t, r, [][2]string{
		{`filter [2 gt] [1 2 3 4]`, `[3 4]`},
		{`filter [1 gt] {a:1 b:2}`, `{b:2}`},
		{`filter [true] []`, `[]`},
		{`filter [1] [1 2]`, `ERROR:filter: element 0: body must produce a Boolean, got Integer`},
		{`filter [drop] [1]`, `ERROR:filter: element 0: body produced no result`},
		{`filter [drop] {a:1}`, `ERROR:filter: key "a": body produced no result`},
		{`filter [nosuchword] [1]`, `ERROR:filter: element 0`},
	})
	if _, err := filterBodyHandler([]core.Value{core.NewTypeLiteral(core.TList), listOf(core.NewInteger(1))}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "concrete body") {
		t.Errorf("a body that is no concrete list: %v", err)
	}
	if _, err := filterBodyHandler([]core.Value{listOf(core.NewBoolean(true)), core.NewInteger(5)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "quotation form expects a concrete list or map") {
		t.Errorf("a quotation filter over a scalar: %v", err)
	}
	d := &filterDriver{reg: r, list: core.ReadList{}, out: nil}
	if got := d.Describe(); got != "filter 1/0" {
		t.Errorf("Describe = %q", got)
	}
}

// The lens form keeps the elements (the map entries) whose reach applies to
// true, reading the element itself. A reach that cannot apply is refused,
// naming the element or the key.
func TestFilterReachForm(t *testing.T) {
	r := opsReg(t)
	wantAnswers(t, r, [][2]string{
		{`filter $.a [{a:true} {a:false} {a:1}]`, `[{a:true}]`},
		{`filter $.a {x:{a:true} y:{a:1}}`, `{x:{a:true}}`},
		{`filter $.foo [1 2 3]`, `ERROR:filter: element 0:`},
		{`filter $.foo {x:1 y:2}`, `ERROR:filter: key "x":`},
	})
	if _, err := filterReachHandler([]core.Value{core.NewInteger(1), listOf(core.NewInteger(1))}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "filter:") {
		t.Errorf("a lens that is no reach: %v", err)
	}
	reach := valueOf(t, r, "$.a")
	if _, err := filterReachHandler([]core.Value{reach, core.NewInteger(5)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "lens form expects a concrete list or map") {
		t.Errorf("a lens filter over a scalar: %v", err)
	}
}

func TestFilterReturnsFn(t *testing.T) {
	r := opsReg(t)
	fn := listOf()
	if out := filterReturnsFn([]core.Value{fn}, r); len(out) != 1 || !core.IsDynamic(&out[0]) {
		t.Fatalf("short args = %v", out)
	}
	out := filterReturnsFn([]core.Value{fn, listOf(core.NewInteger(1))}, r)
	if len(out) != 1 || !out[0].Parent().ConformsTo(core.TList) {
		t.Errorf("list input should narrow to List, got %v", out)
	}
	out = filterReturnsFn([]core.Value{fn, mapOf()}, r)
	if len(out) != 1 || !out[0].Parent().ConformsTo(core.TMap) {
		t.Errorf("map input should narrow to Map, got %v", out)
	}
	out = filterReturnsFn([]core.Value{fn, core.NewInteger(5)}, r)
	if len(out) != 1 || !core.IsDynamic(&out[0]) {
		t.Errorf("scalar input = %v", out)
	}
}
