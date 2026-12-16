package native

// The language layer's other walkers count their depth (NUR535): `write`,
// `xml-text`, the reach write, `send`'s and `await`'s tests of a value, and
// the query builder's clause lists and set operations. (The scalar ops over
// a Micron's fields, `unify`'s fold test, the array words and the generic
// `walk` are pure's, and so are their tests: pure/go/scalar_ops_test.go,
// unify_test.go, array_depth_test.go, walk_test.go; the emit encoders are
// the format module's, tested in pure/format/go/depth_test.go.) Before the
// count each recursed as deep as its input went, and a flex container
// written into itself has no end: one deep enough ran the Go stack out,
// which ends the process. A walk whose answer is the walk raises the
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

// leafList is leaf inside n lists.
func leafList(n int, leaf Value) Value {
	v := leaf
	for i := 0; i < n; i++ {
		v = NewList([]Value{v})
	}
	return v
}

// selfMap is a flex map that holds itself under "self".
func selfMap() Value {
	om := NewOrderedMap()
	om.Set("a", NewInteger(1))
	m := NewFlexMap(om)
	om.Set("self", m)
	return m
}

// refusedWith runs f and reports whether it raised the refusal, counted
// once.
func refusedWith(f func() error) bool {
	var err error
	return refusedOnce(func() { err = f() }) && core.IsValueTooDeep(err)
}

// ---- write ----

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

// ---- the reach write ----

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
